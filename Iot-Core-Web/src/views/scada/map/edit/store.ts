/**
 * 日期 2026-12-20
 * 作者：范范zwf
 * 作用：天地图编辑器的草稿状态（scene + overlays + 选中 + 脏标记）。
 *
 * 边界划清：
 *   · 天地图实例与绘制状态在 MapCanvas 里（vue 代理包住 T.Map 会拖慢每次 getCenter）；
 *   · 这里只放"要落库的 JSON"：地图配置一行、覆盖物若干行、哪些行改过；
 *   · 选中只存 overlayKey（覆盖物保存后 id 会变，key 不会，除非在已发布地图上改 key —— 后端禁止）。
 *
 * 脏标记只记「需要重新保存」的条目：新增/改属性/拖动几何都 touch 一次；
 * 删除的已落库条目进 deletedIds，保存成功后统一清空（见 edit/index.vue 的 save 流程）。
 */
import { computed, ref } from "vue";
import { defineStore } from "pinia";
import type {
  MapBinding,
  MapCheckResult,
  MapLngLat,
  MapOverlay,
  MapOverlaySavePayload,
  MapOverlayType,
  MapPointMeta,
  MapScene,
  MapSceneSavePayload
} from "../types";
import { MAP_OVERLAY_LABEL, MAP_OVERLAY_ZOOM_DEFAULTS } from "../types";
import { mapDefaultIcon, mapDefaultOptions, mapDefaultStyle } from "../prop-meta";
import { bareScadaTag } from "@/utils/scadaTag";

/** 新建地图的缺省配置（与后端 mapSaveRequest 的缺省值一致） */
function emptyScene(): MapScene {
  return {
    id: 0,
    mapCode: "",
    mapName: "",
    projectName: "",
    projection: "EPSG:900913",
    minZoom: 4,
    maxZoom: 18,
    initZoom: 12,
    center: { lng: 118.796, lat: 32.058 },
    maxBounds: null,
    baseMapType: "TMAP_NORMAL_MAP",
    mapStyle: "",
    config: {},
    thumbnailUrl: "",
    status: "draft",
    overlayCount: 0,
    publishedAt: "",
    remark: "",
    createTime: "",
    updateTime: ""
  };
}

/** 覆盖物类型 → key 前缀（overlayKey 只允许字母数字下划线中划线） */
function keyPrefix(type: MapOverlayType): string {
  return type.replace(/[^A-Za-z0-9]/g, "").toLowerCase();
}

export const useMapEditorStore = defineStore("scada-map-editor", () => {
  /* ------------------------------ 数据 ------------------------------ */

  /** 地图配置（保存时整行回写） */
  const scene = ref<MapScene>(emptyScene());
  /** 覆盖物草稿清单（顺序即 sortOrder 的直观顺序） */
  const overlays = ref<MapOverlay[]>([]);
  /** 已在库里、本次被删除的覆盖物 id（保存时调 overlay/del） */
  const deletedIds = ref<number[]>([]);
  /** 待保存的覆盖物 key（新增的也在这里） */
  const dirtyKeys = ref<string[]>([]);
  /** 地图配置是否有改动 */
  const sceneDirty = ref(false);
  /** 本地点位元信息（选点器回填，仅编辑器自用，不落库） */
  const points = ref<MapPointMeta[]>([]);

  /* ------------------------------ 界面 ------------------------------ */

  /** 当前选中的覆盖物 key（空串=未选中） */
  const selectionKey = ref("");
  /** 加载中/保存中开关 */
  const loading = ref(false);
  const saving = ref(false);
  /** 最近一次服务端校验结论（校验/发布前展示） */
  const check = ref<MapCheckResult | null>(null);

  /* ------------------------------ 派生 ------------------------------ */

  /** 当前选中的覆盖物 */
  const selected = computed<MapOverlay | null>(
    () => overlays.value.find(ov => ov.overlayKey === selectionKey.value) ?? null
  );

  /** 待保存的覆盖物对象 */
  const dirtyOverlays = computed<MapOverlay[]>(() =>
    overlays.value.filter(ov => dirtyKeys.value.includes(ov.overlayKey))
  );

  /** 未保存改动总数（场景算 1 条） */
  const dirtyCount = computed(() => dirtyKeys.value.length + deletedIds.value.length + (sceneDirty.value ? 1 : 0));

  const hasDirty = computed(() => dirtyCount.value > 0);

  /** 本地点位字典（绑定面板查数据类型用，key 为裸 tag） */
  const pointDict = computed<Record<string, MapPointMeta>>(() => {
    const dict: Record<string, MapPointMeta> = {};
    for (const item of points.value) {
      const bare = bareScadaTag(item.tag);
      if (bare && !dict[bare]) dict[bare] = item;
    }
    return dict;
  });

  /* ------------------------------ 地图 ------------------------------ */

  /** 载入服务端数据：清空全部草稿状态 */
  function loadState(row: MapScene, list: MapOverlay[]): void {
    // config_json 可能以字符串形式回来（JSON 列），统一成对象再交给页面
    const rawConfig: any = row.config;
    const config = rawConfig && typeof rawConfig === "object" ? rawConfig : {};
    scene.value = { ...emptyScene(), ...row, config };
    overlays.value = [...list].sort((a, b) => Number(a.sortOrder ?? 0) - Number(b.sortOrder ?? 0));
    deletedIds.value = [];
    dirtyKeys.value = [];
    sceneDirty.value = false;
    points.value = [];
    selectionKey.value = overlays.value[0]?.overlayKey ?? "";
    check.value = null;
  }

  /** 修改地图配置（保存按钮统一回写） */
  function patchScene(patch: Partial<MapScene>): void {
    scene.value = { ...scene.value, ...patch };
    sceneDirty.value = true;
  }

  /* ------------------------------ 覆盖物 ------------------------------ */

  /** 生成同图唯一的 overlayKey（已发布地图禁改 key，新增时避开已有） */
  function nextKey(type: MapOverlayType): string {
    const prefix = `ov_${keyPrefix(type)}_`;
    const used = new Set(overlays.value.map(ov => ov.overlayKey));
    for (let i = 1; i < 100000; i += 1) {
      const key = `${prefix}${i}`;
      if (!used.has(key)) return key;
    }
    return `${prefix}${Date.now()}`;
  }

  /** 新建一个覆盖物草稿并选中（geom 由绘制工具给出） */
  function addOverlay(type: MapOverlayType, geom: any): MapOverlay {
    const key = nextKey(type);
    const pointLike = type === "Marker" || type === "Label" || type === "Image";
    const lngLat = pointLike && Array.isArray(geom) ? (geom as MapLngLat) : null;
    const ov: MapOverlay = {
      id: 0,
      mapId: scene.value.id,
      overlayKey: key,
      overlayType: type,
      overlayName: `${MAP_OVERLAY_LABEL[type]}${overlays.value.length + 1}`,
      groupName: "",
      ...MAP_OVERLAY_ZOOM_DEFAULTS,
      minLng: 0,
      maxLng: 0,
      minLat: 0,
      maxLat: 0,
      lng: lngLat ? Number(lngLat[0]) : null,
      lat: lngLat ? Number(lngLat[1]) : null,
      geom,
      options: mapDefaultOptions(type),
      icon: type === "Marker" ? mapDefaultIcon() : null,
      style: mapDefaultStyle(type),
      // 信息窗不再是点击动作：窗内容有值即弹，动作默认无
      events: { click: "none", hoverCursor: "pointer" },
      infoWindow: { title: "", content: "" },
      bindings: [],
      tagList: "",
      bindingCount: 0,
      sortOrder: overlays.value.length,
      visible: true,
      remark: "",
      createTime: "",
      updateTime: ""
    };
    overlays.value.push(ov);
    touch(key);
    selectionKey.value = key;
    return ov;
  }

  /** 浅合并修改覆盖物；mark=false 用于输入过程中的连续修改（仍会 touch，只是不重复提示） */
  function patchOverlay(key: string, patch: Partial<MapOverlay>): void {
    const index = overlays.value.findIndex(ov => ov.overlayKey === key);
    if (index < 0) return;
    overlays.value[index] = { ...overlays.value[index], ...patch };
    touch(key);
  }

  /** 整体替换（几何拖动回写时用，避免合并残留旧点） */
  function replaceOverlay(ov: MapOverlay): void {
    const index = overlays.value.findIndex(item => item.overlayKey === ov.overlayKey);
    if (index < 0) return;
    overlays.value[index] = ov;
    touch(ov.overlayKey);
  }

  /** 删除覆盖物：已落库的记入 deletedIds，保存时一起提交 */
  function removeOverlay(key: string): void {
    const target = overlays.value.find(ov => ov.overlayKey === key);
    if (!target) return;
    if (target.id > 0 && !deletedIds.value.includes(target.id)) deletedIds.value.push(target.id);
    overlays.value = overlays.value.filter(ov => ov.overlayKey !== key);
    dirtyKeys.value = dirtyKeys.value.filter(item => item !== key);
    if (selectionKey.value === key) selectionKey.value = overlays.value[0]?.overlayKey ?? "";
    renumber();
  }

  /** 选中某个覆盖物；null 取消选中 */
  function select(key: string | null): void {
    selectionKey.value = key ?? "";
  }

  /** 上移/下移（决定同图层叠时的先挂后挂与面板顺序） */
  function moveOverlay(key: string, dir: -1 | 1): void {
    const index = overlays.value.findIndex(ov => ov.overlayKey === key);
    const target = index + dir;
    if (index < 0 || target < 0 || target >= overlays.value.length) return;
    const list = [...overlays.value];
    const [item] = list.splice(index, 1);
    list.splice(target, 0, item);
    overlays.value = list;
    renumber();
  }

  /** 拖拽排序：把 fromKey 放到 toKey 的位置 */
  function reorder(fromKey: string, toKey: string): void {
    if (!fromKey || !toKey || fromKey === toKey) return;
    const from = overlays.value.findIndex(ov => ov.overlayKey === fromKey);
    const to = overlays.value.findIndex(ov => ov.overlayKey === toKey);
    if (from < 0 || to < 0) return;
    const list = [...overlays.value];
    const [item] = list.splice(from, 1);
    list.splice(to, 0, item);
    overlays.value = list;
    renumber();
  }

  /** 重排 sortOrder（拖动/删除后调用；顺序变了就算脏） */
  function renumber(): void {
    overlays.value = overlays.value.map((ov, index) => {
      if (ov.sortOrder === index) return ov;
      touch(ov.overlayKey);
      return { ...ov, sortOrder: index };
    });
  }

  /* ------------------------------ 绑定 ------------------------------ */

  /** 写一条绑定（同 prop 覆盖，否则追加），同步本地 bindingCount/tagList 供列表显示 */
  function upsertBinding(key: string, binding: MapBinding): void {
    const ov = overlays.value.find(item => item.overlayKey === key);
    if (!ov) return;
    const list = [...(ov.bindings ?? [])];
    const index = list.findIndex(item => item.prop === binding.prop);
    if (index >= 0) list[index] = binding;
    else list.push(binding);
    patchOverlay(key, { bindings: list, ...bindingMeta(list) });
  }

  /** 删除某属性的绑定（即关闭该属性的数据驱动） */
  function removeBinding(key: string, prop: string): void {
    const ov = overlays.value.find(item => item.overlayKey === key);
    if (!ov) return;
    const list = (ov.bindings ?? []).filter(item => item.prop !== prop);
    patchOverlay(key, { bindings: list, ...bindingMeta(list) });
  }

  /** 本地派生 bindingCount / tagList（后端保存时会再算一遍，这里只为面板实时显示） */
  function bindingMeta(list: MapBinding[]): Pick<MapOverlay, "bindingCount" | "tagList"> {
    const tags: string[] = [];
    for (const binding of list) {
      const tag = String(binding.tag ?? "").trim();
      if (tag && !tags.includes(tag)) tags.push(tag);
    }
    return { bindingCount: list.length, tagList: tags.join(",").slice(0, 2000) };
  }

  /** 选点器回填：并入本地点位字典 */
  function upsertPointMeta(item: MapPointMeta): void {
    const bare = bareScadaTag(item.tag);
    if (!bare) return;
    points.value = points.value.filter(old => bareScadaTag(old.tag) !== bare);
    points.value.push(item);
  }

  /* ------------------------------ 脏标记与载荷 ------------------------------ */

  /** 标记某覆盖物需要保存 */
  function touch(key: string): void {
    if (!key) return;
    if (!dirtyKeys.value.includes(key)) dirtyKeys.value = [...dirtyKeys.value, key];
  }

  /** 保存成功后清空脏标记 */
  function clearDirty(): void {
    dirtyKeys.value = [];
    deletedIds.value = [];
    sceneDirty.value = false;
  }

  /** 覆盖物 → 保存入参（去掉后端派生字段） */
  function toPayload(ov: MapOverlay): MapOverlaySavePayload {
    return {
      id: ov.id > 0 ? ov.id : undefined,
      overlayKey: ov.overlayKey,
      overlayType: ov.overlayType,
      overlayName: ov.overlayName,
      groupName: ov.groupName,
      displayZoom: Number(ov.displayZoom ?? 0),
      minZoom: Number(ov.minZoom ?? 0),
      maxZoom: Number(ov.maxZoom ?? 22),
      geom: ov.geom,
      options: ov.options ?? null,
      icon: ov.icon ?? null,
      style: ov.style ?? null,
      events: ov.events ?? null,
      infoWindow: ov.infoWindow ?? null,
      bindings: ov.bindings ?? [],
      sortOrder: Number(ov.sortOrder ?? 0),
      visible: ov.visible !== false,
      remark: ov.remark ?? ""
    };
  }

  /** 地图配置 → 保存入参（maxBounds/config 传 null 表示清空） */
  function scenePayload(): MapSceneSavePayload {
    const row = scene.value;
    return {
      id: row.id > 0 ? row.id : undefined,
      mapCode: row.mapCode,
      mapName: row.mapName,
      projectName: row.projectName,
      projection: row.projection || "EPSG:900913",
      minZoom: Number(row.minZoom ?? 4),
      maxZoom: Number(row.maxZoom ?? 18),
      initZoom: Number(row.initZoom ?? 12),
      center: { lng: Number(row.center?.lng ?? 118.796), lat: Number(row.center?.lat ?? 32.058) },
      maxBounds: row.maxBounds ?? null,
      baseMapType: row.baseMapType || "TMAP_NORMAL_MAP",
      mapStyle: row.mapStyle ?? "",
      config: row.config ?? null,
      thumbnailUrl: row.thumbnailUrl ?? "",
      remark: row.remark ?? ""
    };
  }

  /** 整图替换覆盖物清单（删除后刷新用） */
  function setOverlays(list: MapOverlay[]): void {
    overlays.value = [...list].sort((a, b) => Number(a.sortOrder ?? 0) - Number(b.sortOrder ?? 0));
  }

  return {
    scene,
    overlays,
    deletedIds,
    dirtyKeys,
    sceneDirty,
    points,
    selectionKey,
    loading,
    saving,
    check,
    selected,
    dirtyOverlays,
    dirtyCount,
    hasDirty,
    pointDict,
    loadState,
    patchScene,
    nextKey,
    addOverlay,
    patchOverlay,
    replaceOverlay,
    removeOverlay,
    select,
    moveOverlay,
    reorder,
    upsertBinding,
    removeBinding,
    upsertPointMeta,
    touch,
    clearDirty,
    toPayload,
    scenePayload,
    setOverlays
  };
});
