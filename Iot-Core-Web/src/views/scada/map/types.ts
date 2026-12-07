/**
 * 日期 2026-12-20
 * 作者：范范zwf
 * 作用：天地图组态平台的共享数据模型（与后端 mysql/scada_map.go、handler/scada_map.go 同一口径）。
 *
 * 三条不变量，改这个文件前先确认没破坏：
 *
 * 1) 覆盖物的几何（geom）按类型固定形状，前后端都按同一套解析：
 *      Marker / Label / Image → [lng, lat]
 *      Polyline / Polygon    → [[lng, lat], ...]
 *      Circle                → { center: [lng, lat], radius: 米 }
 *      ImageOverlay          → { bounds: [[west, south], [east, north]] }
 * 2) 一条绑定只改一个属性。同一覆盖物改五个属性就写五条，各自求值、互不干扰。
 * 3) targetType 约束 result/default/invalid 的 JSON 值类型；类型不符运行期回退 default，
 *    绝不"猜着转"。几何类目标的归一化只在 runtime/binding-map.ts 里做。
 */
import type { ConditionOp, PointDataType } from "../types/view-config";

/* ============================ 覆盖物与地图 ============================ */

/**
 * 七种覆盖物类型。
 * 前六种与天地图类名一致；`Image` 是项目自建类型 —— 用 T.Marker + T.Icon 实现，
 * 不依赖 imageoverlay 扩展脚本，语义就是「图片图元」：单击落点、媒体库选图、
 * 可按变量切图（与 2D 组态的图片图元同一套 302 媒体链路）。
 */
export type MapOverlayType = "Marker" | "Polyline" | "Polygon" | "Circle" | "Label" | "Image" | "ImageOverlay";

/** 覆盖物类型清单：下拉、图例、保存顺序都走这一份 */
export const MAP_OVERLAY_TYPES: MapOverlayType[] = [
  "Marker",
  "Polyline",
  "Polygon",
  "Circle",
  "Label",
  "Image",
  "ImageOverlay"
];

/** 覆盖物类型 → 中文名（编辑器工具条与图层树共用） */
export const MAP_OVERLAY_LABEL: Record<MapOverlayType, string> = {
  Marker: "点标记",
  Polyline: "折线",
  Polygon: "多边形",
  Circle: "圆",
  Label: "标注",
  Image: "图片",
  ImageOverlay: "图片覆盖"
};

/** 地图状态：草稿（可编辑）/ 已发布（运行页可见）/ 已下线 */
export type MapStatus = "draft" | "published" | "offline";

/** 经纬度，固定顺序 [经度, 纬度]（与后端 geom_json 一致） */
export type MapLngLat = [number, number];

/** 矩形范围：ImageOverlay 的 bounds 与地图 maxBounds 都用它 */
export interface MapBounds {
  west: number;
  south: number;
  east: number;
  north: number;
}

/** 地图主配置（map_scene 一行，列表与编辑器整图共用） */
export interface MapScene {
  id: number;
  mapCode: string;
  mapName: string;
  projectName: string;
  projection: string;
  minZoom: number;
  maxZoom: number;
  initZoom: number;
  center: { lng: number; lat: number };
  maxBounds: MapBounds | null;
  baseMapType: string;
  mapStyle: string;
  /** 扩展配置：控件勾选、默认事件等前端自用字段，后端只透传 */
  config: Record<string, any> | null;
  thumbnailUrl: string;
  status: MapStatus;
  overlayCount: number;
  publishedAt: string;
  remark: string;
  createTime: string;
  updateTime: string;
}

/** 运行页下拉项：只含已发布地图 */
export interface MapPublished {
  id: number;
  mapCode: string;
  mapName: string;
  projectName: string;
  overlayCount: number;
  publishedAt: string;
}

/** 地图扩展配置（config_json）：控件开关与编辑器默认行为 */
export interface MapSceneConfig {
  /** 控件勾选：缩放条 / 比例尺 / 底图切换 / 缩略图 */
  controls?: { zoom?: boolean; scale?: boolean; mapType?: boolean; overview?: boolean };
  /** 编辑器是否开启「双击结束绘制」提示（运行期不用） */
  drawTip?: boolean;
}

/* ============================ 覆盖物 ============================ */

/** 图标参数（Marker） */
export interface MapOverlayIcon {
  /** 图标地址：媒体库 key 或外链，运行时统一转成可给 T.Icon 的地址 */
  iconUrl?: string;
  /** 图标尺寸 [宽, 高]（像素） */
  iconSize?: [number, number];
  /** 图标锚点 [x, y]（像素，左上角为原点） */
  iconAnchor?: [number, number];
}

/**
 * 覆盖物类型专属参数。
 * 只放「天地图构造/设置里不能通过统一样式表达」的项：
 * 线面的颜色线宽在 style 里，点标记的图标在 icon 里。
 */
export interface MapOverlayOptions {
  /** 整体不透明度（线面点通用） */
  opacity?: number;
  /** 鼠标悬停样式（事件面板用） */
  cursor?: string;
  /** Marker 的 zIndex 偏移 */
  zIndexOffset?: number;
  /** ImageOverlay：图片地址（媒体库 key 或外链） */
  imageUrl?: string;
  /** Image：图片尺寸 [宽, 高]（像素；缺省用图片原始尺寸） */
  imageSize?: [number, number];
  /** Image：图片锚点 [x, y]（像素，左上角为原点；缺省底部中心） */
  imageAnchor?: [number, number];
  /** Label：文本内容（绑定 prop=label 会覆盖它） */
  text?: string;
  /** Label：文本偏移与字体 */
  offset?: [number, number];
  fontSize?: number;
  fontColor?: string;
  backgroundColor?: string;
  borderLine?: number;
  borderColor?: string;
}

/** 线面样式（Polyline / Polygon / Circle 共用） */
export interface MapOverlayStyle {
  /** 线色 / 描边色 */
  color?: string;
  /** 线宽（≥1） */
  weight?: number;
  opacity?: number;
  /** solid | dashed */
  lineStyle?: "solid" | "dashed";
  /** 面填充色（Polygon / Circle） */
  fillColor?: string;
  /** 面填充不透明度 0~1 */
  fillOpacity?: number;
}

/**
 * 打开方式（仅 click=openScreen 用）：
 * self=打开画面（本标签替换）/ global=打开新画面（框架新标签；运行页是单例标签，与 self 等价）
 */
export type MapEventOpenMode = "self" | "global";

/** 跳转目标类型：2d/3d 画面共用一个 scene 编码空间，地图是独立的 mapCode 空间 */
export type MapEventTargetType = "2d" | "3d" | "map";

/**
 * 事件配置：点击动作 + 悬停光标 + 信息窗。
 * 点击动作：无动作 / 打开新画面 / 打开画面 / 弹窗画面；信息窗由「窗内容」独立触发（有值即弹）。
 */
export interface MapOverlayEvents {
  /**
   * none 不响应；openScreen 打开画面；popupPanel 弹窗画面（仅 2D/3D）。
   * infoWindow 是历史值：信息窗不再作为动作，改为「窗内容有值即弹」，保留仅为兼容旧数据。
   */
  click?: "none" | "infoWindow" | "openScreen" | "popupPanel";
  /** 悬停光标（空=不改） */
  hoverCursor?: string;
  /** click=openScreen/popupPanel：目标类型，缺省按 2d 处理；弹窗不支持 map */
  targetType?: MapEventTargetType;
  /** click=openScreen/popupPanel：目标编码（2d/3d 用 sceneCode，地图用 mapCode） */
  targetCode?: string;
  /** 目标是 3D 时打开后要聚焦的节点 ID（2D/地图、弹窗忽略） */
  focus?: string;
  /** click=openScreen：self=打开画面 / global=打开新画面，缺省按 self */
  openMode?: MapEventOpenMode;
}

/** 信息窗内容：纯文本，支持 {tag} 占位（运行期用当前值替换） */
export interface MapOverlayInfoWindow {
  title?: string;
  content?: string;
  /** 是否在覆盖物创建后自动打开 */
  autoOpen?: boolean;
}

/* ============================ 数据绑定 ============================ */

/**
 * 绑定目标值类型。
 * 前六种与 2D/3D 完全一致；后四种是地图专属的几何归一：
 *   lnglat → T.LngLat；point → T.Point；array → LngLat[]；bounds → T.Bounds。
 */
export type MapTargetType =
  "number" | "boolean" | "string" | "color" | "enum" | "lnglat" | "point" | "array" | "bounds" | "object";

/** 目标值类型清单（面板下拉与校验共用） */
export const MAP_TARGET_TYPES: MapTargetType[] = [
  "number",
  "boolean",
  "string",
  "color",
  "enum",
  "lnglat",
  "point",
  "array",
  "bounds",
  "object"
];

/** 条件规则：与 2D 同算子集，result 类型由 targetType 决定 */
export interface MapConditionRule {
  op: ConditionOp;
  /** between: [min,max]；in/nin: 数组；isNull/notNull/always 可省略；布尔点位存 boolean */
  val?: unknown;
  /** 命中后返回的值，类型必须匹配 targetType */
  result?: unknown;
}

/** 数字/字符串输出格式化 */
export interface MapBindingFormat {
  /** 小数位 0~4 */
  precision?: number;
  /** 单位后缀，如 " m" */
  unit?: string;
  prefix?: string;
  thousand?: boolean;
}

/** 一条属性绑定：只改一个属性 */
export interface MapBinding {
  /** 目标属性名，见 prop-meta.ts 的白名单 */
  prop: string;
  targetType: MapTargetType;
  /** 绑定点位 TAG（带 `[采集器]` 前缀）；为空表示不动态绑定 */
  tag?: string;
  /** 前置计算表达式，变量固定为 value */
  calc?: string;
  conditions: MapConditionRule[];
  /** 兜底值：全部未命中或数据无效时输出 */
  default?: unknown;
  /** 数据无效时输出；未配置则复用 default */
  invalid?: unknown;
  format?: MapBindingFormat;
  /** 默认 true */
  enabled?: boolean;
  /** 同属性多绑定时数值大者胜 */
  priority?: number;
  remark?: string;
}

/** 一个覆盖物（map_overlay 一行） */
export interface MapOverlay {
  id: number;
  mapId: number;
  overlayKey: string;
  overlayType: MapOverlayType;
  overlayName: string;
  groupName: string;
  /** 显示门槛：当前缩放 ≥ displayZoom 才显示 */
  displayZoom: number;
  minZoom: number;
  maxZoom: number;
  /** 后端派生的包围盒（只读，前端仅展示/调试） */
  minLng: number;
  maxLng: number;
  minLat: number;
  maxLat: number;
  lng: number | null;
  lat: number | null;
  geom: any;
  options: MapOverlayOptions | null;
  icon: MapOverlayIcon | null;
  style: MapOverlayStyle | null;
  events: MapOverlayEvents | null;
  infoWindow: MapOverlayInfoWindow | null;
  bindings: MapBinding[] | null;
  tagList: string;
  bindingCount: number;
  sortOrder: number;
  visible: boolean;
  remark: string;
  createTime: string;
  updateTime: string;
}

/** 保存覆盖物的入参：id 为 0/缺省表示新增 */
export interface MapOverlaySavePayload {
  id?: number;
  overlayKey: string;
  overlayType: MapOverlayType;
  overlayName?: string;
  groupName?: string;
  displayZoom?: number;
  minZoom?: number;
  maxZoom?: number;
  geom: any;
  options?: MapOverlayOptions | null;
  icon?: MapOverlayIcon | null;
  style?: MapOverlayStyle | null;
  events?: MapOverlayEvents | null;
  infoWindow?: MapOverlayInfoWindow | null;
  bindings?: MapBinding[] | null;
  sortOrder?: number;
  visible?: boolean;
  remark?: string;
}

/** 保存地图的入参：maxBounds/config 传 null 表示清空 */
export interface MapSceneSavePayload {
  id?: number;
  mapCode: string;
  mapName: string;
  projectName?: string;
  projection?: string;
  minZoom?: number;
  maxZoom?: number;
  initZoom?: number;
  center?: { lng: number; lat: number };
  maxBounds?: MapBounds | null;
  baseMapType?: string;
  mapStyle?: string;
  config?: Record<string, any> | null;
  thumbnailUrl?: string;
  remark?: string;
}

/* ============================ 接口响应 ============================ */

/** 单条校验问题：error 阻断发布，warn 只提示 */
export interface MapCheckIssue {
  level: "error" | "warn";
  field: string;
  index: number;
  msg: string;
}

/** 保存/发布/validate 的校验结论 */
export interface MapCheckResult {
  errors: MapCheckIssue[];
  warnings: MapCheckIssue[];
  overlays: number;
  bindings: number;
  tags: number;
}

/** 视口查询结果：truncated=true 表示命中数超过上限，需要缩放或裁剪 */
export interface MapViewportResponse {
  list: MapOverlay[];
  truncated: boolean;
}

/** map/token 下发：configured=false 表示部署方没填 tk，页面应给阻断提示 */
export interface MapToken {
  configured: boolean;
  tk: string;
  jsApiUrl: string;
  imageOverlayUrl: string;
  version: string;
}

/** 底图类型（天地图 4.0 的 setMapType 取值） */
export const MAP_BASE_TYPES: Array<{ label: string; value: string }> = [
  { label: "矢量底图", value: "TMAP_NORMAL_MAP" },
  { label: "影像底图", value: "TMAP_SATELLITE_MAP" },
  { label: "地形晕渲", value: "TMAP_TERRAIN_MAP" },
  { label: "影像混合", value: "TMAP_HYBRID_MAP" },
  { label: "地形混合", value: "TMAP_TERRAIN_HYBRID_MAP" }
];

/** 底图配色（4.0 的 setMapStyle 取值，空串=默认） */
export const MAP_STYLES: Array<{ label: string; value: string }> = [
  { label: "默认", value: "" },
  { label: "黑色", value: "black" },
  { label: "靛蓝", value: "indigo" }
];

/** 运行期的点位元信息（与 2D 的 binding.points 同形，供采集器订阅与条件归一） */
export interface MapPointMeta {
  tag: string;
  pointName?: string;
  dataType?: PointDataType;
  unit?: string;
  group?: string;
  collectorId?: string;
  accessMode?: "read" | "write" | "readwrite";
}

/** 由覆盖物清单 + 点位字典拼出的绑定文件（attachMapBinding 的入参） */
export interface MapBindingFile {
  version: string;
  mapCode: string;
  points: MapPointMeta[];
  /** 覆盖物标识 → 该覆盖物的绑定（运行器按它定位实例） */
  overlays: Array<{ overlayKey: string; bindings: MapBinding[] }>;
  runtime?: { staleTimeoutMs?: number; batchFlushMs?: number };
}

/** 空绑定文件 */
export function emptyMapBindingFile(mapCode = ""): MapBindingFile {
  return { version: "1.0", mapCode, points: [], overlays: [] };
}

/** 覆盖物默认缩放门槛：0/0/22 表示全程可见（后端同缺省） */
export const MAP_OVERLAY_ZOOM_DEFAULTS = { displayZoom: 0, minZoom: 0, maxZoom: 22 };
