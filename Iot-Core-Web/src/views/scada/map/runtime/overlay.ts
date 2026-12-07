/**
 * 日期 2026-12-20
 * 作者：范范zwf
 * 作用：天地图覆盖物的构造、样式写入与几何归一（编辑器与运行页共用）。
 *
 * 这里是「属性名 → 天地图 setter」的唯一映射表（WRITERS），
 * 键名必须与 prop-meta.ts 的白名单、后端 handler 的 mapOverlayProps 三处一致。
 *
 * 天地图 4.0 的几个硬约束（踩过的坑，改之前先看运行页验收清单）：
 *   - 没有 `setVisible`：显隐只能 `addOverLay` / `removeOverLay`，靠 `__onMap` 去重；
 *   - 没有 `setStrokeXxx`：线色就是 `setColor`，面填充是 `setFillColor`；
 *   - `Label` 是单参构造（对象字面量），字号等只能 setter；
 *   - `ImageOverlay` 依赖额外脚本，缺失时构造会抛错，这里返回 null 让调用方降级；
 *   - 完全没有 setter 的属性（如 Marker 的 icon 对象整体替换）走「重建实例」兜底。
 */
import { loadMediaUrl, mediaKeyOf } from "../../utils/media-url";
import type { MapBounds, MapLngLat, MapOverlay, MapOverlayType } from "../types";

/** 已构建的覆盖物：实例 + 当前图标参数 + 是否已挂到地图上 */
export interface BuiltOverlay {
  key: string;
  type: MapOverlayType;
  /** 天地图覆盖物实例（类型随 overlayType 变化） */
  inst: any;
  /** 构造时的覆盖物快照（重建兜底要用） */
  ov: MapOverlay;
  /** true 表示当前在图上（addOverLay 过且未 removeOverLay） */
  onMap: boolean;
  /** 当前图标构造参数；iconUrl 已解析成可直接交给 T.Icon 的地址 */
  icon: { iconUrl: string; iconSize?: [number, number]; iconAnchor?: [number, number] } | null;
  /** 当前是否按下发值隐藏（visible 绑定） */
  hidden?: boolean;
}

/** 构造/写入依赖的外部环境 */
export interface OverlayCtx {
  /** window.T */
  T: Tianditu.Namespace;
  /** 图标/图片地址解析：媒体库 key → blob URL，外链原样返回 */
  resolveUrl?: (url: string) => Promise<string>;
}

/* ============================ 几何归一 ============================ */

/** 单点归一：[lng,lat] 或 {lng,lat}；非法返回 null */
export function normalizeLngLat(value: unknown): MapLngLat | null {
  if (Array.isArray(value) && value.length >= 2) {
    const lng = Number(value[0]);
    const lat = Number(value[1]);
    if (Number.isFinite(lng) && Number.isFinite(lat) && inRange(lng, lat)) return [lng, lat];
    return null;
  }
  if (value && typeof value === "object") {
    const any = value as Record<string, unknown>;
    const lng = Number(any.lng);
    const lat = Number(any.lat);
    if (Number.isFinite(lng) && Number.isFinite(lat) && inRange(lng, lat)) return [lng, lat];
  }
  return null;
}

/** 顶点串归一：[[lng,lat],...]；任一点非法返回 null */
export function normalizeLngLats(value: unknown): MapLngLat[] | null {
  const list = Array.isArray(value) ? value : [];
  const out: MapLngLat[] = [];
  for (const item of list) {
    const point = normalizeLngLat(item);
    if (!point) return null;
    out.push(point);
  }
  return out.length ? out : null;
}

/** 像素点归一：[x,y] 或 {x,y} */
export function normalizePoint(value: unknown): [number, number] | null {
  if (Array.isArray(value) && value.length >= 2) {
    const x = Number(value[0]);
    const y = Number(value[1]);
    if (Number.isFinite(x) && Number.isFinite(y)) return [x, y];
    return null;
  }
  if (value && typeof value === "object") {
    const any = value as Record<string, unknown>;
    const x = Number(any.x);
    const y = Number(any.y);
    if (Number.isFinite(x) && Number.isFinite(y)) return [x, y];
  }
  return null;
}

/** 矩形归一：{west,south,east,north} 或 [[w,s],[e,n]]，并保证 west<east、south<north */
export function normalizeBounds(value: unknown): MapBounds | null {
  let west = Number.NaN;
  let south = Number.NaN;
  let east = Number.NaN;
  let north = Number.NaN;

  if (Array.isArray(value) && value.length >= 2) {
    const sw = normalizeLngLat(value[0]);
    const ne = normalizeLngLat(value[1]);
    if (!sw || !ne) return null;
    [west, south] = sw;
    [east, north] = ne;
  } else if (value && typeof value === "object") {
    const any = value as Record<string, unknown>;
    west = Number(any.west);
    south = Number(any.south);
    east = Number(any.east);
    north = Number(any.north);
  }
  if (![west, south, east, north].every(Number.isFinite)) return null;
  return {
    west: Math.min(west, east),
    south: Math.min(south, north),
    east: Math.max(west, east),
    north: Math.max(south, north)
  };
}

/** 经纬度范围检查 */
function inRange(lng: number, lat: number): boolean {
  return lng >= -180 && lng <= 180 && lat >= -90 && lat <= 90;
}

/** 覆盖物几何里的全部坐标点（bbox 与「缩放选点」用） */
export function geomPoints(type: MapOverlayType, geom: any): MapLngLat[] {
  if (!geom) return [];
  if (type === "Marker" || type === "Label" || type === "Image") {
    const point = normalizeLngLat(geom);
    return point ? [point] : [];
  }
  if (type === "Polyline" || type === "Polygon") return normalizeLngLats(geom) ?? [];
  if (type === "Circle") {
    // 圆只取圆心，展开交给 bbox 计算（要按半径算弧度差）
    const center = normalizeLngLat(geom.center);
    return center ? [center] : [];
  }
  if (type === "ImageOverlay") {
    const bounds = normalizeBounds(geom.bounds);
    if (!bounds) return [];
    return [
      [bounds.west, bounds.south],
      [bounds.east, bounds.north]
    ];
  }
  return [];
}

/* ============================ 天地图构造 ============================ */

/** [lng,lat] → T.LngLat */
export function toLngLat(T: Tianditu.Namespace, value: unknown): Tianditu.LngLat | null {
  const point = normalizeLngLat(value);
  return point ? new T.LngLat(point[0], point[1]) : null;
}

/** [[lng,lat],...] → T.LngLat[] */
export function toLngLats(T: Tianditu.Namespace, value: unknown): Tianditu.LngLat[] | null {
  const points = normalizeLngLats(value);
  return points ? points.map(point => new T.LngLat(point[0], point[1])) : null;
}

/** [x,y] → T.Point */
export function toPoint(T: Tianditu.Namespace, value: unknown): Tianditu.Point | null {
  const point = normalizePoint(value);
  return point ? new T.Point(point[0], point[1]) : null;
}

/**
 * 矩形 → 天地图的 bounds 实例（西南角 + 东北角）。
 * 4.0 没有 `T.Bounds`（会抛 `T.Bounds is not a constructor`），
 * 内建的是 `T.LngLatBounds` / `T.Kq`，两者都接受 (T.LngLat, T.LngLat)。
 */
export function toBounds(T: Tianditu.Namespace, value: unknown): Tianditu.Bounds | null {
  const bounds = normalizeBounds(value);
  if (!bounds) return null;
  const api = T as any;
  const sw = new T.LngLat(bounds.west, bounds.south);
  const ne = new T.LngLat(bounds.east, bounds.north);
  if (typeof api.LngLatBounds === "function") return api.LngLatBounds(sw, ne);
  if (typeof api.Kq === "function") return new api.Kq(sw, ne);
  // 退路：Kq 的数组项走 T.fq([lat,lng])，纬度在前
  return [
    [bounds.south, bounds.west],
    [bounds.north, bounds.east]
  ] as any;
}

/** 图标地址解析：媒体库 key 换 blob URL（<img> / T.Icon 带不了自定义请求头），外链原样 */
export async function resolveOverlayUrl(url: string): Promise<string> {
  const value = (url ?? "").trim();
  if (!value) return "";
  const key = mediaKeyOf(value);
  if (!key) return value;
  try {
    return await loadMediaUrl(key);
  } catch {
    return "";
  }
}

/** 图标构造参数 → T.Icon；地址为空返回 null（天地图会用默认图标） */
export function buildIcon(T: Tianditu.Namespace, meta: BuiltOverlay["icon"]): Tianditu.Icon | null {
  if (!meta || !meta.iconUrl) return null;
  const size = normalizePoint(meta.iconSize);
  const anchor = normalizePoint(meta.iconAnchor);
  return new T.Icon({
    iconUrl: meta.iconUrl,
    ...(size ? { iconSize: new T.Point(size[0], size[1]) } : {}),
    ...(anchor ? { iconAnchor: new T.Point(anchor[0], anchor[1]) } : {})
  });
}

/**
 * 按覆盖物配置构造天地图实例。
 * 返回 null 表示无法构造（几何非法 / ImageOverlay 扩展缺失 / 该类型被禁用），
 * 调用方应记一条 issue 并跳过，不能中断整张地图。
 */
export async function buildOverlay(ov: MapOverlay, ctx: OverlayCtx): Promise<BuiltOverlay | null> {
  const { T } = ctx;
  const type = ov.overlayType;
  const style = ov.style ?? {};
  const options = ov.options ?? {};
  const resolveUrl = ctx.resolveUrl ?? resolveOverlayUrl;

  const base: BuiltOverlay = { key: ov.overlayKey, type, inst: null, ov, onMap: false, icon: null };

  switch (type) {
    case "Marker": {
      const position = toLngLat(T, ov.geom);
      if (!position) return null;
      const iconMeta = ov.icon ?? {};
      const iconUrl = await resolveUrl(iconMeta.iconUrl ?? "");
      base.icon = {
        iconUrl,
        iconSize: normalizePoint(iconMeta.iconSize) ?? undefined,
        iconAnchor: normalizePoint(iconMeta.iconAnchor) ?? undefined
      };
      const marker = new T.Marker(position);
      const icon = buildIcon(T, base.icon);
      if (icon) marker.setIcon(icon);
      marker.setOpacity(clamp(Number(options.opacity ?? 1), 0, 1));
      marker.setZIndexOffset(Number(options.zIndexOffset ?? 0) || 0);
      base.inst = marker;
      return base;
    }

    case "Polyline": {
      const points = toLngLats(T, ov.geom);
      if (!points || points.length < 2) return null;
      const line = new T.Polyline(points);
      line.setColor(style.color || "#3388ff");
      line.setWeight(Math.max(Number(style.weight ?? 3), 1));
      line.setOpacity(clamp(Number(style.opacity ?? 1), 0, 1));
      line.setLineStyle(style.lineStyle === "dashed" ? "dashed" : "solid");
      base.inst = line;
      return base;
    }

    case "Polygon": {
      const points = toLngLats(T, ov.geom);
      if (!points || points.length < 3) return null;
      const polygon = new T.Polygon(points);
      polygon.setColor(style.color || "#3388ff");
      polygon.setWeight(Math.max(Number(style.weight ?? 2), 1));
      polygon.setOpacity(clamp(Number(style.opacity ?? 1), 0, 1));
      polygon.setLineStyle(style.lineStyle === "dashed" ? "dashed" : "solid");
      polygon.setFillColor(style.fillColor || "#3388ff");
      polygon.setFillOpacity(clamp(Number(style.fillOpacity ?? 0.25), 0, 1));
      base.inst = polygon;
      return base;
    }

    case "Circle": {
      const center = toLngLat(T, ov.geom?.center);
      const radius = Number(ov.geom?.radius);
      if (!center || !Number.isFinite(radius) || radius <= 0) return null;
      const circle = new T.Circle(center, radius);
      circle.setColor(style.color || "#3388ff");
      circle.setWeight(Math.max(Number(style.weight ?? 2), 1));
      circle.setOpacity(clamp(Number(style.opacity ?? 1), 0, 1));
      circle.setLineStyle(style.lineStyle === "dashed" ? "dashed" : "solid");
      circle.setFillColor(style.fillColor || "#3388ff");
      circle.setFillOpacity(clamp(Number(style.fillOpacity ?? 0.25), 0, 1));
      base.inst = circle;
      return base;
    }

    case "Label": {
      const position = toLngLat(T, ov.geom);
      if (!position) return null;
      const offset = toPoint(T, options.offset ?? [0, 0]) ?? new T.Point(0, 0);
      const label = new T.Label({ text: options.text || ov.overlayName || "标注", position, offset });
      label.setFontSize(Number(options.fontSize ?? 14) || 14);
      label.setFontColor(options.fontColor || "#333333");
      label.setBackgroundColor(options.backgroundColor || "transparent");
      label.setBorderLine(Number(options.borderLine ?? 0) || 0);
      label.setBorderColor(options.borderColor || "#ffffff");
      label.setOpacity(clamp(Number(options.opacity ?? 1), 0, 1));
      base.inst = label;
      return base;
    }

    case "Image": {
      // 图片图元：用 Marker + T.Icon 承载（不依赖 imageoverlay 扩展），
      // 没选图时保留天地图默认图标做占位，方便先落点后选图
      const position = toLngLat(T, ov.geom);
      if (!position) return null;
      const imageUrl = await resolveUrl(options.imageUrl ?? "");
      base.icon = {
        iconUrl: imageUrl,
        iconSize: normalizePoint(options.imageSize) ?? [48, 48],
        iconAnchor: normalizePoint(options.imageAnchor) ?? [24, 48]
      };
      const marker = new T.Marker(position);
      const icon = buildIcon(T, base.icon);
      if (icon) marker.setIcon(icon);
      marker.setOpacity(clamp(Number(options.opacity ?? 1), 0, 1));
      marker.setZIndexOffset(Number(options.zIndexOffset ?? 0) || 0);
      base.inst = marker;
      return base;
    }

    case "ImageOverlay": {
      // 天地图 4.0 没有 T.ImageOverlay：跳过并让调用方提示，不影响其余类型
      if (typeof T.ImageOverlay !== "function") return null;
      const bounds = toBounds(T, ov.geom?.bounds);
      if (!bounds) return null;
      const url = await resolveUrl(options.imageUrl ?? "");
      if (!url) return null;
      const image = new T.ImageOverlay(url, bounds);
      image.setOpacity(clamp(Number(options.opacity ?? 1), 0, 1));
      base.inst = image;
      return base;
    }

    default:
      return null;
  }
}

/** 数值夹取 */
export function clamp(value: number, min: number, max: number): number {
  if (!Number.isFinite(value)) return min;
  return Math.min(Math.max(value, min), max);
}

/* ============================ 属性写入 ============================ */

/** 单属性写入器：返回 false 表示这个值写不进去（调用方记 issue，不重复刷屏） */
export type OverlayWriter = (built: BuiltOverlay, value: unknown, ctx: OverlayCtx) => Promise<boolean> | boolean;

/** 布尔归一：true/false、1/0、"true"/"false" */
function toBool(value: unknown): boolean | undefined {
  if (typeof value === "boolean") return value;
  if (typeof value === "number") return value === 1 ? true : value === 0 ? false : undefined;
  if (typeof value === "string") {
    const text = value.trim().toLowerCase();
    if (text === "true" || text === "1") return true;
    if (text === "false" || text === "0") return false;
  }
  return undefined;
}

/** 数字归一：数字或数字字符串 */
function toNumber(value: unknown): number | null {
  if (typeof value === "number") return Number.isFinite(value) ? value : null;
  const text = String(value ?? "").trim();
  if (!text) return null;
  const num = Number(text);
  return Number.isFinite(num) ? num : null;
}

/** 线型归一：只认 solid / dashed */
function toLineStyle(value: unknown): "solid" | "dashed" | null {
  const text = String(value ?? "")
    .trim()
    .toLowerCase();
  if (text === "solid" || text === "dashed") return text;
  return null;
}

/**
 * 重建图标：点类覆盖物（Marker / Image）的 icon 只认构造参数，没有逐项 setter。
 * 图片地址变化、尺寸/锚点变化、icon 对象整体替换都走这里。
 */
async function rewriteMarkerIcon(
  built: BuiltOverlay,
  ctx: OverlayCtx,
  patch?: Partial<BuiltOverlay["icon"]>
): Promise<boolean> {
  if (built.type !== "Marker" && built.type !== "Image") return false;
  const current = built.icon ?? { iconUrl: "" };
  const meta = { ...current, ...(patch ?? {}) };
  const url = await (ctx.resolveUrl ?? resolveOverlayUrl)(String(meta.iconUrl ?? ""));
  built.icon = {
    iconUrl: url,
    iconSize: normalizePoint(meta.iconSize) ?? undefined,
    iconAnchor: normalizePoint(meta.iconAnchor) ?? undefined
  };
  const icon = buildIcon(ctx.T, built.icon);
  if (!icon) return !url; // 没配图标属于合法状态（用默认图标）
  built.inst.setIcon(icon);
  return true;
}

/** 七类覆盖物的属性写入表；键必须与 prop-meta.ts 一致 */
export const WRITERS: Record<MapOverlayType, Record<string, OverlayWriter>> = {
  Marker: {
    lngLat: (built, value, ctx) => {
      const position = toLngLat(ctx.T, value);
      if (!position) return false;
      built.inst.setLngLat(position);
      return true;
    },
    iconUrl: (built, value, ctx) => rewriteMarkerIcon(built, ctx, { iconUrl: String(value ?? "") }),
    iconSize: async (built, value, ctx) => {
      const size = normalizePoint(value);
      if (!size) return false;
      return rewriteMarkerIcon(built, ctx, { iconSize: size });
    },
    iconAnchor: async (built, value, ctx) => {
      const anchor = normalizePoint(value);
      if (!anchor) return false;
      return rewriteMarkerIcon(built, ctx, { iconAnchor: anchor });
    },
    icon: (built, value, ctx) => {
      if (!value || typeof value !== "object") return false;
      return rewriteMarkerIcon(built, ctx, value as any);
    },
    zIndexOffset: (built, value) => {
      const num = toNumber(value);
      if (num === null) return false;
      built.inst.setZIndexOffset(num);
      return true;
    },
    opacity: (built, value) => {
      const num = toNumber(value);
      if (num === null) return false;
      built.inst.setOpacity(clamp(num, 0, 1));
      return true;
    },
    visible: (built, value) => {
      const flag = toBool(value);
      if (flag === undefined) return false;
      built.hidden = !flag;
      return true;
    }
  },
  Polyline: {
    lngLats: (built, value, ctx) => {
      const points = toLngLats(ctx.T, value);
      if (!points || points.length < 2) return false;
      built.inst.setLngLats(points);
      return true;
    },
    color: (built, value) => {
      const color = String(value ?? "").trim();
      if (!color) return false;
      built.inst.setColor(color);
      return true;
    },
    weight: (built, value) => {
      const num = toNumber(value);
      if (num === null || num < 1) return false;
      built.inst.setWeight(num);
      return true;
    },
    opacity: (built, value) => {
      const num = toNumber(value);
      if (num === null) return false;
      built.inst.setOpacity(clamp(num, 0, 1));
      return true;
    },
    lineStyle: (built, value) => {
      const style = toLineStyle(value);
      if (!style) return false;
      built.inst.setLineStyle(style);
      return true;
    },
    visible: (built, value) => {
      const flag = toBool(value);
      if (flag === undefined) return false;
      built.hidden = !flag;
      return true;
    }
  },
  Polygon: {
    lngLats: (built, value, ctx) => {
      const points = toLngLats(ctx.T, value);
      if (!points || points.length < 3) return false;
      built.inst.setLngLats(points);
      return true;
    },
    color: (built, value) => {
      const color = String(value ?? "").trim();
      if (!color) return false;
      built.inst.setColor(color);
      return true;
    },
    weight: (built, value) => {
      const num = toNumber(value);
      if (num === null || num < 1) return false;
      built.inst.setWeight(num);
      return true;
    },
    opacity: (built, value) => {
      const num = toNumber(value);
      if (num === null) return false;
      built.inst.setOpacity(clamp(num, 0, 1));
      return true;
    },
    lineStyle: (built, value) => {
      const style = toLineStyle(value);
      if (!style) return false;
      built.inst.setLineStyle(style);
      return true;
    },
    fillColor: (built, value) => {
      const color = String(value ?? "").trim();
      if (!color) return false;
      built.inst.setFillColor(color);
      return true;
    },
    fillOpacity: (built, value) => {
      const num = toNumber(value);
      if (num === null) return false;
      built.inst.setFillOpacity(clamp(num, 0, 1));
      return true;
    },
    visible: (built, value) => {
      const flag = toBool(value);
      if (flag === undefined) return false;
      built.hidden = !flag;
      return true;
    }
  },
  Circle: {
    center: (built, value, ctx) => {
      const center = toLngLat(ctx.T, value);
      if (!center) return false;
      built.inst.setCenter(center);
      return true;
    },
    radius: (built, value) => {
      const num = toNumber(value);
      if (num === null || num <= 0) return false;
      built.inst.setRadius(num);
      return true;
    },
    color: (built, value) => {
      const color = String(value ?? "").trim();
      if (!color) return false;
      built.inst.setColor(color);
      return true;
    },
    weight: (built, value) => {
      const num = toNumber(value);
      if (num === null || num < 1) return false;
      built.inst.setWeight(num);
      return true;
    },
    opacity: (built, value) => {
      const num = toNumber(value);
      if (num === null) return false;
      built.inst.setOpacity(clamp(num, 0, 1));
      return true;
    },
    lineStyle: (built, value) => {
      const style = toLineStyle(value);
      if (!style) return false;
      built.inst.setLineStyle(style);
      return true;
    },
    fillColor: (built, value) => {
      const color = String(value ?? "").trim();
      if (!color) return false;
      built.inst.setFillColor(color);
      return true;
    },
    fillOpacity: (built, value) => {
      const num = toNumber(value);
      if (num === null) return false;
      built.inst.setFillOpacity(clamp(num, 0, 1));
      return true;
    },
    visible: (built, value) => {
      const flag = toBool(value);
      if (flag === undefined) return false;
      built.hidden = !flag;
      return true;
    }
  },
  Label: {
    label: (built, value) => {
      built.inst.setText(String(value ?? ""));
      return true;
    },
    lngLat: (built, value, ctx) => {
      const position = toLngLat(ctx.T, value);
      if (!position) return false;
      built.inst.setPosition(position);
      return true;
    },
    offset: (built, value, ctx) => {
      const offset = toPoint(ctx.T, value);
      if (!offset) return false;
      built.inst.setOffset(offset);
      return true;
    },
    fontSize: (built, value) => {
      const num = toNumber(value);
      if (num === null || num <= 0) return false;
      built.inst.setFontSize(num);
      return true;
    },
    fontColor: (built, value) => {
      const color = String(value ?? "").trim();
      if (!color) return false;
      built.inst.setFontColor(color);
      return true;
    },
    backgroundColor: (built, value) => {
      const color = String(value ?? "").trim();
      if (!color) return false;
      built.inst.setBackgroundColor(color);
      return true;
    },
    borderLine: (built, value) => {
      const num = toNumber(value);
      if (num === null || num < 0) return false;
      built.inst.setBorderLine(num);
      return true;
    },
    borderColor: (built, value) => {
      const color = String(value ?? "").trim();
      if (!color) return false;
      built.inst.setBorderColor(color);
      return true;
    },
    opacity: (built, value) => {
      const num = toNumber(value);
      if (num === null) return false;
      built.inst.setOpacity(clamp(num, 0, 1));
      return true;
    },
    visible: (built, value) => {
      const flag = toBool(value);
      if (flag === undefined) return false;
      built.hidden = !flag;
      return true;
    }
  },
  // 图片与 Marker 同为点类，实例也是 T.Marker，写入器直接复用同一套 setter
  Image: {
    lngLat: (built, value, ctx) => {
      const position = toLngLat(ctx.T, value);
      if (!position) return false;
      built.inst.setLngLat(position);
      return true;
    },
    imageUrl: (built, value, ctx) => rewriteMarkerIcon(built, ctx, { iconUrl: String(value ?? "") }),
    imageSize: async (built, value, ctx) => {
      const size = normalizePoint(value);
      if (!size) return false;
      return rewriteMarkerIcon(built, ctx, { iconSize: size });
    },
    imageAnchor: async (built, value, ctx) => {
      const anchor = normalizePoint(value);
      if (!anchor) return false;
      return rewriteMarkerIcon(built, ctx, { iconAnchor: anchor });
    },
    zIndexOffset: (built, value) => {
      const num = toNumber(value);
      if (num === null) return false;
      built.inst.setZIndexOffset(num);
      return true;
    },
    opacity: (built, value) => {
      const num = toNumber(value);
      if (num === null) return false;
      built.inst.setOpacity(clamp(num, 0, 1));
      return true;
    },
    visible: (built, value) => {
      const flag = toBool(value);
      if (flag === undefined) return false;
      built.hidden = !flag;
      return true;
    }
  },
  ImageOverlay: {
    imageUrl: async (built, value, ctx) => {
      const url = await (ctx.resolveUrl ?? resolveOverlayUrl)(String(value ?? ""));
      if (!url) return false;
      built.inst.setUrl(url);
      return true;
    },
    bounds: (built, value, ctx) => {
      const bounds = toBounds(ctx.T, value);
      if (!bounds) return false;
      built.inst.setBounds(bounds);
      return true;
    },
    opacity: (built, value) => {
      const num = toNumber(value);
      if (num === null) return false;
      built.inst.setOpacity(clamp(num, 0, 1));
      return true;
    },
    visible: (built, value) => {
      const flag = toBool(value);
      if (flag === undefined) return false;
      built.hidden = !flag;
      return true;
    }
  }
};

/**
 * 写入单个属性。
 * 返回 false 表示属性未知或值不合规——调用方据此上报 issue（同 key 只报一次）。
 * visible 不在这里改地图，它只翻转 `built.hidden`，由 map-runtime 统一按需挂载/摘除。
 */
export async function writeOverlayProp(
  built: BuiltOverlay,
  prop: string,
  value: unknown,
  ctx: OverlayCtx
): Promise<boolean> {
  const writer = WRITERS[built.type]?.[prop];
  if (!writer) return false;
  try {
    return await writer(built, value, ctx);
  } catch {
    return false;
  }
}

/**
 * 显隐切换：天地图没有 setVisible，只能摘挂。
 * `__onMap` 是天地图内部的在图画标记，也是我们防重复 addOverLay 的唯一依据。
 */
export function toggleOverlay(map: any, built: BuiltOverlay, visible: boolean): void {
  if (!built?.inst) return;
  if (visible && !built.onMap) {
    // 先置位再挂：addOverLay 内部会同步触发事件（addoverlay / 视野回调），
    // 回调里若再次走到这里，必须看到「已在挂载中」，否则 addOverLay 会被递归重入
    built.onMap = true;
    try {
      map.addOverLay(built.inst);
      built.inst.__onMap = true;
    } catch (e) {
      built.onMap = false;
      throw e;
    }
    return;
  }
  if (!visible && built.onMap) {
    built.onMap = false;
    try {
      map.removeOverLay(built.inst);
      built.inst.__onMap = false;
    } catch (e) {
      built.onMap = true;
      throw e;
    }
  }
}

/**
 * 选中高亮：只加粗描边（线/面/圆），不碰持久化数据，取消选中时恢复原线宽。
 * 点类覆盖物没有描边可加粗，靠 zIndex 交给天地图默认行为，不做额外处理。
 */
export function highlightOverlay(built: BuiltOverlay, on: boolean): void {
  if (!built?.inst) return;
  if (built.type !== "Polyline" && built.type !== "Polygon" && built.type !== "Circle") return;
  const base = Math.max(Number(built.ov.style?.weight ?? (built.type === "Polyline" ? 3 : 2)), 1);
  built.inst.setWeight(on ? base + 2 : base);
}

/** 信息窗：把纯文本包成 T.InfoWindow（有 title 就带标题） */
export function openOverlayInfoWindow(built: BuiltOverlay, ctx: OverlayCtx, title: string, content: string): void {
  const T = ctx.T;
  if (typeof (T as any).InfoWindow !== "function") return;
  const html = `<div style="max-width:320px;line-height:1.7">${escapeHtml(content).replace(/\n/g, "<br/>")}</div>`;
  const win = new (T as any).InfoWindow(html, title ? { title: escapeHtml(title), autoPan: true } : { autoPan: true });
  built.inst.openInfoWindow?.(win);
}

/** 信息窗文本转义：内容来自用户配置 + 点位值，绝不能直接拼 HTML */
export function escapeHtml(text: string): string {
  return String(text ?? "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}
