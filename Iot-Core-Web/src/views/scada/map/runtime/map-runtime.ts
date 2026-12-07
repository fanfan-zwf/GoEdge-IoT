/**
 * 日期 2026-12-20
 * 作者：范范zwf
 * 作用：天地图运行时（编辑器与运行页共用）：加载 tk → 建图 → 底图/控件/事件 →
 *       覆盖物注册表 → 视口增量拉取 → 缩放滞回显隐 → 销毁。
 *
 * 三条天地图 4.0 的硬约束（写在这里，改之前先看验收清单）：
 *   1) `centerAndZoom` 必须先调，否则地图不渲染，后续所有覆盖物操作都白费；
 *   2) 没有 `setVisible`，显隐只能 addOverLay / removeOverLay，靠 `__onMap` 去重；
 *   3) 覆盖物实例没有统一的 setter，写属性失败时只能重建（交给 overlay.ts 兜底）。
 *
 * 视口策略（运行页）：拖拽/缩放后防抖 250ms，用 0.3 的外扩范围查询，
 * 结果只增不删 —— 拖出视口不闪、拖回立刻恢复；命中超上限时由页面提示 truncated。
 */
import { mapApi } from "@/api/config";
import type { MapBounds, MapLngLat, MapOverlay, MapScene, MapSceneConfig, MapViewportResponse } from "../types";
import { loadTianditu, tiandituGlobal } from "../utils/tianditu-loader";
import type { BuiltOverlay, OverlayCtx } from "./overlay";
import { buildOverlay, highlightOverlay, openOverlayInfoWindow, resolveOverlayUrl, toggleOverlay } from "./overlay";

/** 视口查询范围（经纬度矩形 + 当前缩放） */
export interface MapViewport {
  zoom: number;
  minLng: number;
  minLat: number;
  maxLng: number;
  maxLat: number;
}

/** 视口外扩比例：0.3 表示四周各扩 30%，避免贴边覆盖物在拖动时反复进出 */
const VIEWPORT_PADDING = 0.3;
/** 视口查询防抖：天地图一次拖动会连发多个 moveend */
const VIEWPORT_DEBOUNCE_MS = 250;
/** 视口查询默认上限（后端 Map_Viewport_Max_Limit=3000，这里取小一点减小首屏压力） */
export const VIEWPORT_LIMIT = 1500;

/** 悬停光标样式表 id（全局只注入一份） */
const HOVER_STYLE_ID = "tdt-hover-cursor-style";

/**
 * 会话内每幅地图的最后视野（mapCode → 中心/缩放）。
 * 框架标签切走会销毁页面、切回来重新建图；有记录就按它建图，不跳回默认显示范围。
 * 存模块级内存：刷新浏览器后自然回到「默认显示范围」。
 */
const lastViews = new Map<string, { center: MapLngLat; zoom: number }>();

/** 读取某幅地图的会话内最后视野（没有 = 使用地图配置的默认显示范围） */
export function lastMapView(mapCode: string): { center: MapLngLat; zoom: number } | null {
  return lastViews.get(String(mapCode ?? "")) ?? null;
}

/**
 * 悬停光标覆盖样式：天地图 CSS 给 .tdt-marker-icon 硬编码了 cursor:pointer，
 * 只改容器 inline cursor 时图标上永远显示手型（配 crosshair/help 等值看起来就是「没用」）。
 * 悬停时给容器加 .tdt-hover-cursor 类，用 !important 把光标压到容器内所有元素。
 */
function ensureHoverCursorStyle(): void {
  if (typeof document === "undefined" || document.getElementById(HOVER_STYLE_ID)) return;
  const style = document.createElement("style");
  style.id = HOVER_STYLE_ID;
  style.textContent = ".tdt-hover-cursor, .tdt-hover-cursor * { cursor: var(--tdt-hover-cursor, pointer) !important; }";
  document.head.appendChild(style);
}

export interface MapRuntimeOptions {
  /** 非致命问题（单个覆盖物渲染失败、视口查询失败等），页面汇总到问题抽屉 */
  onIssue?: (message: string) => void;
  /** 地图视野变化（缩放/中心），编辑器标题栏与属性面板用 */
  onViewChange?: (zoom: number, center: MapLngLat) => void;
  /** 视口查询结果回来（运行页用来累计 truncated 提示） */
  onViewportList?: (res: MapViewportResponse) => void;
  /** 地图空白处点击（编辑器绘制落点用） */
  onMapClick?: (lngLat: MapLngLat) => void;
  /** 覆盖物点击（运行页弹信息窗、编辑器选中） */
  onOverlayClick?: (key: string) => void;
  /** 单个覆盖物构建完成（编辑器用它开启拖拽/节点编辑、做图标预热） */
  onOverlayBuilt?: (built: BuiltOverlay) => void;
}

/** 天地图运行时实例 */
export interface MapRuntime {
  /** window.T（覆盖物构造、编辑器绘制都要用） */
  readonly T: Tianditu.Namespace;
  /** 天地图 Map 实例 */
  readonly map: any;
  /** 图片覆盖扩展是否可用；false 时编辑器应禁用 ImageOverlay */
  readonly imageOverlayReady: boolean;
  /** 绑定层需要的上下文（T + 媒体地址解析） */
  readonly ctx: OverlayCtx;

  /** 当前视野（含外扩），传给 map/overlays 查询 */
  viewport(): MapViewport;
  getZoom(): number;
  getCenter(): MapLngLat;
  /** 定位到指定中心与缩放（编辑器「回到初始视野」） */
  setView(center: MapLngLat, zoom: number): void;
  /** 把矩形框进视野（工具栏「定位到数据」） */
  fitBounds(bounds: MapBounds): void;

  /** 全量替换覆盖物（编辑器） */
  setAll(list: MapOverlay[]): void;
  /** 增量合并覆盖物（运行页视口 diff）：按 overlayKey + updateTime 判重 */
  merge(list: MapOverlay[]): void;
  /** 单条重建（编辑器保存成功后刷新） */
  upsert(ov: MapOverlay): void;
  /** 单条移除（编辑器绘制预览草稿用）：摘掉并删注册表项 */
  drop(key: string): void;
  /** 取覆盖物实例（绑定层写入用） */
  overlayFor(key: string): BuiltOverlay | null;
  /** 当前全部覆盖物快照（编辑器保存/树面板用） */
  overlayKeys(): string[];

  /** 选中高亮（编辑器）：null 取消选中 */
  select(key: string | null): void;
  /** 按「hidden || 缩放门槛」重算摘挂；不传 key 表示全部 */
  refreshVisibility(key?: string): void;

  /** 挂视口增量加载：返回解绑函数 */
  bindViewport(loader: (vp: MapViewport, signal: AbortSignal) => Promise<MapViewportResponse>): () => void;
  /** 手动触发一次视口加载（运行页「刷新」按钮） */
  reloadViewport(): void;

  dispose(): void;
}

/**
 * 建图入口。失败一律抛错（页面用 el-empty + 重试按钮兜底），
 * 不在这里悄悄降级 —— 白屏比报错更难排查。
 */
export async function createMapRuntime(
  container: HTMLElement,
  scene: MapScene,
  options: MapRuntimeOptions = {}
): Promise<MapRuntime> {
  const onIssue = options.onIssue ?? (() => undefined);

  // 1) 取 tk（唯一出口）与脚本地址
  let token;
  try {
    const res = await mapApi.token({ mapId: scene.id, mapCode: scene.mapCode });
    token = res?.Data;
  } catch (e: any) {
    throw new Error(e?.message || "天地图密钥获取失败");
  }
  if (!token?.configured || !token.jsApiUrl) {
    throw new Error("天地图密钥未配置：请在 Iot-Core-Service/configs/config.yaml 的 TIANDITU.tk 填入后重启服务");
  }

  // 2) 加载核心脚本（已加载则复用）。图片覆盖在 4.0 里不存在（`&type=imageoverlay` 返回的仍是
  //    核心脚本，二次执行会替换 window.T 并打乱 MapType 引用），这里只探测 T.ImageOverlay
  const T = await loadTianditu(token.jsApiUrl);
  const imageOverlayReady = typeof T.ImageOverlay === "function";

  // 3) 建图：centerAndZoom 必须第一个调。
  //    会话内已有该地图的最后视野（切标签/重新进入）就按它建图，避免跳回默认显示范围
  const remembered = lastMapView(scene.mapCode);
  const startCenter = remembered?.center ?? [scene.center?.lng ?? 118.796, scene.center?.lat ?? 32.058];
  const startZoom = remembered?.zoom ?? (scene.initZoom || 12);
  const map: any = new T.Map(container);
  map.centerAndZoom(new T.LngLat(startCenter[0], startCenter[1]), startZoom);

  /**
   * 基础配置逐项应用：任何一项失败都只记一条 issue，不连累其余项。
   * 踩过的坑：四项共用一个 try 时，setMapType 传字符串会先把默认底图 clearMapType 掉、
   * 再在 addLayer 里抛 `reading 'type'` —— 结果就是底图消失、整张地图空白。
   */
  const applyBase = (name: string, apply: () => void): void => {
    try {
      apply();
    } catch (e: any) {
      onIssue(`地图基础配置「${name}」应用失败：${e?.message ?? e}`);
    }
  };
  applyBase("最小缩放", () => map.setMinZoom(scene.minZoom ?? 4));
  applyBase("最大缩放", () => map.setMaxZoom(scene.maxZoom ?? 18));
  if (scene.maxBounds) {
    const b = scene.maxBounds;
    // 4.0 没有 T.Bounds：setMaxBounds 内部 T.jq(t) 会 new T.Kq(t)，
    // 而 Kq 的数组项走 T.fq([lat,lng]) —— 顺序是「纬度在前」，与 T.LngLat(lng,lat) 相反
    applyBase("范围限制", () =>
      map.setMaxBounds([
        [b.south, b.west],
        [b.north, b.east]
      ])
    );
  }
  // 4.0 没有 setMapStyle（脚本里不存在该 API）：mapStyle 只保留字段兼容旧数据，不下发
  // setMapType 必须传 MapType 对象（window.TMAP_NORMAL_MAP 等），传字符串必抛 type 错误
  const mapType = scene.baseMapType ? (window as any)[scene.baseMapType] : null;
  if (mapType) applyBase("底图类型", () => map.setMapType(mapType));

  // 4) 控件：按地图 config.controls 勾选（缺省全开，与设计稿一致）
  const config = (scene.config ?? {}) as MapSceneConfig;
  const controls = config.controls ?? {};
  try {
    if (controls.zoom !== false && T.Control?.Zoom) map.addControl(new T.Control.Zoom());
    if (controls.scale !== false && T.Control?.Scale) map.addControl(new T.Control.Scale());
    if (controls.mapType !== false && T.Control?.MapType) map.addControl(new T.Control.MapType());
    if (controls.overview === true && T.Control?.OverviewMap) map.addControl(new T.Control.OverviewMap());
  } catch (e: any) {
    onIssue(`地图控件加载失败：${e?.message ?? e}`);
  }

  const ctx: OverlayCtx = { T, resolveUrl: resolveOverlayUrl };

  /** 覆盖物注册表：overlayKey → 实例 */
  const registry = new Map<string, BuiltOverlay>();
  /** 每次重建递增的构建序号，防止异步构建乱序覆盖新实例 */
  const buildSeq = new Map<string, number>();
  let selectedKey = "";

  /** 当前是否该显示：visible=false 或 visible 绑定隐藏 → 不显示 */
  function wantVisible(built: BuiltOverlay): boolean {
    if (!built.ov.visible || built.hidden) return false;
    const zoom = Number(map.getZoom?.() ?? 0);
    const threshold = Number(built.ov.displayZoom ?? 0);
    const maxZoom = Number(built.ov.maxZoom ?? 22);
    if (zoom > maxZoom) return false;
    // 一级滞回：上穿门槛显示，下穿门槛-1 才隐藏，中间保持现状，避免门槛附近抖动
    if (zoom >= threshold) return true;
    if (zoom < threshold - 1) return false;
    return built.onMap;
  }

  /** 按需挂载/摘除单个覆盖物 */
  function syncOne(built: BuiltOverlay): void {
    toggleOverlay(map, built, wantVisible(built));
    highlightOverlay(built, built.key === selectedKey);
  }

  /** 同步刷显隐时的重入锁：addOverLay/removeOverLay 会同步触发 move/zoom 事件，必须丢掉重入 */
  let syncing = false;

  function refreshVisibility(key?: string): void {
    if (syncing) return;
    syncing = true;
    try {
      if (key) {
        const built = registry.get(key);
        if (built) syncOne(built);
        return;
      }
      for (const built of registry.values()) syncOne(built);
    } finally {
      syncing = false;
    }
  }

  /** 摘掉一个覆盖物并解绑（不删注册表项，由调用方决定） */
  function unmount(built: BuiltOverlay): void {
    toggleOverlay(map, built, false);
    built.inst = null as any;
  }

  /** 覆盖物事件：点击弹信息窗（配置了才弹）/ 悬停光标 */
  function attachOverlayEvents(built: BuiltOverlay): void {
    const inst: any = built.inst;
    const events = built.ov.events ?? {};
    if (events.click === "infoWindow" || built.ov.infoWindow?.content) {
      inst.addEventListener?.("click", () => {
        if (options.onOverlayClick) {
          options.onOverlayClick(built.key);
          return;
        }
        const title = built.ov.infoWindow?.title || built.ov.overlayName || "详情";
        const content = built.ov.infoWindow?.content || built.ov.overlayName || built.key;
        openOverlayInfoWindow(built, ctx, title, content);
      });
    } else if (options.onOverlayClick) {
      inst.addEventListener?.("click", () => options.onOverlayClick?.(built.key));
    }
    if (events.hoverCursor) {
      ensureHoverCursorStyle();
      const cursor = String(events.hoverCursor);
      // 只改 .map-canvas 的 inline cursor 不够：图标上的天地图 CSS 会赢，必须加类强制覆盖
      const applyCursor = () => {
        container.style.setProperty("--tdt-hover-cursor", cursor);
        container.classList.add("tdt-hover-cursor");
      };
      const clearCursor = () => {
        container.classList.remove("tdt-hover-cursor");
        container.style.removeProperty("--tdt-hover-cursor");
        container.style.cursor = "";
      };
      inst.addEventListener?.("mouseover", applyCursor);
      inst.addEventListener?.("mouseout", clearCursor);
      inst.addEventListener?.("click", clearCursor);
    }
  }

  /** 异步构建并挂载；同一 key 的旧实例在新实例就绪后才摘，避免闪烁 */
  function mount(ov: MapOverlay): void {
    const seq = (buildSeq.get(ov.overlayKey) ?? 0) + 1;
    buildSeq.set(ov.overlayKey, seq);
    void buildOverlay(ov, ctx)
      .then(built => {
        if (buildSeq.get(ov.overlayKey) !== seq) return; // 有更新的构建在路上，丢弃这次
        if (!built) {
          onIssue(
            ov.overlayType === "ImageOverlay"
              ? `覆盖物 ${ov.overlayKey} 未能渲染：图片覆盖扩展不可用或几何非法`
              : `覆盖物 ${ov.overlayKey} 未能渲染：几何非法或缺少必填参数`
          );
          return;
        }
        const old = registry.get(ov.overlayKey);
        if (old) unmount(old);
        registry.set(ov.overlayKey, built);
        // 下面三步各自兜底：天地图内部异常（事件系统递归、只读属性）必须就地隔离，
        // 一个覆盖物出问题只记一条 issue，不能让整张图和其余覆盖物一起停摆
        try {
          attachOverlayEvents(built);
        } catch (e: any) {
          onIssue(`覆盖物 ${ov.overlayKey} 事件绑定失败：${e?.message ?? e}`);
        }
        try {
          syncOne(built);
        } catch (e: any) {
          onIssue(`覆盖物 ${ov.overlayKey} 挂载失败：${e?.message ?? e}`);
        }
        try {
          options.onOverlayBuilt?.(built);
        } catch (e: any) {
          onIssue(`覆盖物 ${ov.overlayKey} 编辑态初始化失败：${e?.message ?? e}`);
        }
      })
      .catch((e: any) => onIssue(`覆盖物 ${ov.overlayKey} 渲染失败：${e?.message ?? e}`));
  }

  /** 全量替换（编辑器每次载入/保存后调用） */
  function setAll(list: MapOverlay[]): void {
    const keep = new Set(list.map(ov => ov.overlayKey));
    for (const [key, built] of registry) {
      if (keep.has(key)) continue;
      unmount(built);
      registry.delete(key);
      buildSeq.delete(key);
    }
    for (const ov of list) mount(ov);
  }

  /** 增量合并：只加不删，按 updateTime 判重（同一份发布数据重复拉取不重建） */
  function merge(list: MapOverlay[]): void {
    for (const ov of list) {
      const built = registry.get(ov.overlayKey);
      if (built && built.ov.id === ov.id && built.ov.updateTime === ov.updateTime) continue;
      mount(ov);
    }
  }

  function upsert(ov: MapOverlay): void {
    mount(ov);
  }

  /** 摘掉并删除注册表项（绘制草稿不落库，不能留在 registry 里） */
  function drop(key: string): void {
    const built = registry.get(key);
    if (built) unmount(built);
    registry.delete(key);
    buildSeq.delete(key);
  }

  function overlayFor(key: string): BuiltOverlay | null {
    return registry.get(key) ?? null;
  }

  function overlayKeys(): string[] {
    return [...registry.keys()];
  }

  /** 选中：取消旧的高亮，给新的加粗 */
  function select(key: string | null): void {
    const next = key ?? "";
    if (selectedKey === next) return;
    const prev = registry.get(selectedKey);
    if (prev) highlightOverlay(prev, false);
    selectedKey = next;
    const built = registry.get(next);
    if (built) {
      highlightOverlay(built, true);
      // 选中即置顶：点类覆盖物（Marker / Image）没有描边，靠 zIndexOffset 保证不被压住
      if (built.type === "Marker" || built.type === "Image") built.inst?.setZIndexOffset?.(1000);
    }
  }

  /* ---------------- 视野 ---------------- */

  function getZoom(): number {
    const zoom = Number(map.getZoom?.() ?? scene.initZoom ?? 12);
    return Number.isFinite(zoom) ? zoom : scene.initZoom || 12;
  }

  function getCenter(): MapLngLat {
    const center = map.getCenter?.();
    const lng = Number(center?.getLng?.() ?? scene.center?.lng ?? 118.796);
    const lat = Number(center?.getLat?.() ?? scene.center?.lat ?? 32.058);
    return [Number.isFinite(lng) ? lng : 118.796, Number.isFinite(lat) ? lat : 32.058];
  }

  function viewport(): MapViewport {
    const zoom = getZoom();
    let west = -180;
    let east = 180;
    let south = -90;
    let north = 90;
    try {
      const bounds = map.getBounds?.();
      const sw = bounds?.getSouthWest?.();
      const ne = bounds?.getNorthEast?.();
      const swLng = Number(sw?.getLng?.());
      const swLat = Number(sw?.getLat?.());
      const neLng = Number(ne?.getLng?.());
      const neLat = Number(ne?.getLat?.());
      if ([swLng, swLat, neLng, neLat].every(Number.isFinite)) {
        west = swLng;
        south = swLat;
        east = neLng;
        north = neLat;
      }
    } catch {
      /* 极端情况下 getBounds 可能拿不到：退回全球范围 */
    }
    // 外扩：按跨度比例向四周伸展，再夹到经纬度边界
    const dLng = Math.abs(east - west) * VIEWPORT_PADDING || 0.01;
    const dLat = Math.abs(north - south) * VIEWPORT_PADDING || 0.01;
    return {
      zoom,
      minLng: Math.max(west - dLng, -180),
      minLat: Math.max(south - dLat, -90),
      maxLng: Math.min(east + dLng, 180),
      maxLat: Math.min(north + dLat, 90)
    };
  }

  function setView(center: MapLngLat, zoom: number): void {
    map.centerAndZoom(new T.LngLat(center[0], center[1]), zoom);
    setTimeout(() => {
      refreshVisibility();
      options.onViewChange?.(getZoom(), getCenter());
    }, 0);
  }

  /**
   * 把矩形框进视野：按跨度估算缩放级别（天地图没有 fitBounds 的稳定实现，
   * 直接算 centerAndZoom 在 4.0 上最可靠）。
   */
  function fitBounds(bounds: MapBounds): void {
    const center: MapLngLat = [(bounds.west + bounds.east) / 2, (bounds.south + bounds.north) / 2];
    const spanLng = Math.max(bounds.east - bounds.west, 1e-6);
    const spanLat = Math.max(bounds.north - bounds.south, 1e-6);
    const span = Math.max(spanLng, spanLat);
    const zoom = Math.min(Math.max(Math.floor(Math.log2(360 / span)) - 1, scene.minZoom ?? 4), scene.maxZoom ?? 18);
    setView(center, zoom);
  }

  /* ---------------- 事件与视口加载 ---------------- */

  let debounceTimer = 0;
  let inflight: AbortController | null = null;
  let loader: ((vp: MapViewport, signal: AbortSignal) => Promise<MapViewportResponse>) | null = null;
  let disposed = false;

  /** 视野变化：记录会话内最后视野，同步缩放/中心给页面，防抖后拉视口覆盖物 */
  function onViewEvent(): void {
    if (disposed) return;
    // 先记最后视野：切标签回来按它建图（「回到初始视野」也会走到这里，记录同步为准）
    const code = String(scene.mapCode ?? "");
    if (code) lastViews.set(code, { center: getCenter(), zoom: getZoom() });
    options.onViewChange?.(getZoom(), getCenter());
    refreshVisibility();
    if (!loader) return;
    if (debounceTimer) window.clearTimeout(debounceTimer);
    debounceTimer = window.setTimeout(() => {
      debounceTimer = 0;
      void runLoader();
    }, VIEWPORT_DEBOUNCE_MS);
  }

  /** 执行一次视口加载：中止上一次未完成的请求，失败只记 issue 不弹窗 */
  async function runLoader(): Promise<void> {
    if (disposed || !loader) return;
    inflight?.abort();
    const controller = new AbortController();
    inflight = controller;
    try {
      const res = await loader(viewport(), controller.signal);
      if (disposed || controller.signal.aborted) return;
      merge(res?.list ?? []);
      options.onViewportList?.({ list: res?.list ?? [], truncated: !!res?.truncated });
    } catch (e: any) {
      if (controller.signal.aborted) return; // 主动中止不算错误
      onIssue(`覆盖物视口查询失败：${e?.message ?? e}`);
    }
  }

  function bindViewport(next: typeof loader): () => void {
    loader = next;
    void runLoader();
    return () => {
      loader = null;
      inflight?.abort();
      inflight = null;
      if (debounceTimer) window.clearTimeout(debounceTimer);
      debounceTimer = 0;
    };
  }

  function reloadViewport(): void {
    void runLoader();
  }

  /**
   * 底图瓦片鉴权探测：tk 没放行当前访问域名时，瓦片全部 403（破图），地图看着像「白板」。
   * 首屏渲染后检查一次，把「配置问题」和「代码问题」区分开，避免用户对着空白地图猜。
   */
  window.setTimeout(() => {
    if (disposed) return;
    try {
      // 只统计瓦片（GetTile），marker-icon / logo 等图标是正常资源，不能计入
      const tiles = Array.from(container.querySelectorAll<HTMLImageElement>("img")).filter(img =>
        /GetTile/i.test(img.currentSrc || img.src)
      );
      if (!tiles.length) return;
      const broken = tiles.filter(img => img.complete && img.naturalWidth === 0).length;
      if (broken === tiles.length) {
        onIssue(
          "天地图底图瓦片全部加载失败（HTTP 403 域名不匹配）：请到天地图控制台把当前访问域名加入白名单，或在 Iot-Core-Service/configs/config.yaml 更换已授权的 TIANDITU.tk"
        );
      }
    } catch {
      /* 探测失败不影响主流程 */
    }
  }, 4000);

  /* ---------------- 装配事件 ---------------- */

  const onZoom = () => onViewEvent();
  const onMove = () => onViewEvent();
  const onClick = (event: any) => {
    const lngLat = event?.lnglat;
    const lng = Number(lngLat?.getLng?.());
    const lat = Number(lngLat?.getLat?.());
    if (options.onMapClick && Number.isFinite(lng) && Number.isFinite(lat)) options.onMapClick([lng, lat]);
  };
  map.addEventListener?.("zoomend", onZoom);
  map.addEventListener?.("moveend", onMove);
  map.addEventListener?.("click", onClick);

  function dispose(): void {
    if (disposed) return;
    disposed = true;
    if (debounceTimer) window.clearTimeout(debounceTimer);
    debounceTimer = 0;
    inflight?.abort();
    inflight = null;
    loader = null;
    try {
      map.removeEventListener?.("zoomend", onZoom);
      map.removeEventListener?.("moveend", onMove);
      map.removeEventListener?.("click", onClick);
    } catch {
      /* 实例已销毁时解绑会抛，忽略 */
    }
    for (const built of registry.values()) unmount(built);
    registry.clear();
    buildSeq.clear();
    try {
      map.clearOverLays?.();
      map.destroy?.();
    } catch {
      /* destroy 在部分版本不存在 */
    }
    container.innerHTML = "";
    container.style.cursor = "";
    container.classList.remove("tdt-hover-cursor");
    container.style.removeProperty("--tdt-hover-cursor");
  }

  return {
    T,
    map,
    imageOverlayReady,
    ctx,
    viewport,
    getZoom,
    getCenter,
    setView,
    fitBounds,
    setAll,
    merge,
    upsert,
    drop,
    overlayFor,
    overlayKeys,
    select,
    refreshVisibility,
    bindViewport,
    reloadViewport,
    dispose
  };
}

/** 天地图脚本是否已经就绪（页面判断能否建图，不必等 createMapRuntime 抛错） */
export function mapScriptReady(): boolean {
  return !!tiandituGlobal();
}
