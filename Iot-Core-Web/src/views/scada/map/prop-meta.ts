/**
 * 日期 2026-12-20
 * 作者：范范zwf
 * 作用：覆盖物可绑定属性的元数据表（唯一事实源）。
 *
 * 这张表同时喂三处：编辑器的绑定面板下拉、保存前的本地校验、运行时的类型归一。
 * `prop` 必须与 runtime/overlay.ts 里 WRITERS 的键逐字相同，
 * 后端 handler/scada_map.go 的 mapOverlayProps 也是同一份白名单，三处改动必须同步。
 */
import type {
  MapBinding,
  MapOverlayIcon,
  MapOverlayOptions,
  MapOverlayStyle,
  MapOverlayType,
  MapTargetType
} from "./types";

/** 一条可绑定属性的元数据 */
export interface MapPropMeta {
  /** 属性名：绑定键 === 写入器键 === 后端白名单键 */
  prop: string;
  /** 面板显示的中文标签 */
  label: string;
  /** 目标值类型 */
  targetType: MapTargetType;
  /** 分组，面板按它折叠 */
  group: "几何" | "样式" | "显隐" | "图标" | "文本";
  /** 取值范围提示（number 用） */
  min?: number;
  max?: number;
  /** 枚举合法值（targetType === "enum" 时必填） */
  enumValues?: string[];
  /** 输入提示：几何类属性是 JSON/坐标文本，给个样例 */
  placeholder?: string;
}

/** 七类覆盖物的属性白名单（顺序即面板顺序） */
export const MAP_PROP_META: Record<MapOverlayType, MapPropMeta[]> = {
  Marker: [
    { prop: "lngLat", label: "坐标", targetType: "lnglat", group: "几何", placeholder: "[118.796, 32.058]" },
    { prop: "iconUrl", label: "图标地址", targetType: "string", group: "图标", placeholder: "媒体库图片或外链" },
    { prop: "iconSize", label: "图标尺寸", targetType: "point", group: "图标", placeholder: "[32, 32]" },
    { prop: "iconAnchor", label: "图标锚点", targetType: "point", group: "图标", placeholder: "[16, 32]" },
    { prop: "icon", label: "图标对象", targetType: "object", group: "图标", placeholder: '{"iconUrl":"…"}' },
    { prop: "zIndexOffset", label: "层级偏移", targetType: "number", group: "样式" },
    { prop: "opacity", label: "透明度", targetType: "number", group: "样式", min: 0, max: 1 },
    { prop: "visible", label: "是否显示", targetType: "boolean", group: "显隐" }
  ],
  Polyline: [
    {
      prop: "lngLats",
      label: "顶点串",
      targetType: "array",
      group: "几何",
      placeholder: "[[118.79,32.05],[118.80,32.06]]"
    },
    { prop: "color", label: "线色", targetType: "color", group: "样式" },
    { prop: "weight", label: "线宽", targetType: "number", group: "样式", min: 1, max: 32 },
    { prop: "opacity", label: "透明度", targetType: "number", group: "样式", min: 0, max: 1 },
    { prop: "lineStyle", label: "线型", targetType: "enum", group: "样式", enumValues: ["solid", "dashed"] },
    { prop: "visible", label: "是否显示", targetType: "boolean", group: "显隐" }
  ],
  Polygon: [
    {
      prop: "lngLats",
      label: "顶点串",
      targetType: "array",
      group: "几何",
      placeholder: "[[118.79,32.05],[118.80,32.06],[118.79,32.07]]"
    },
    { prop: "color", label: "描边色", targetType: "color", group: "样式" },
    { prop: "weight", label: "描边宽", targetType: "number", group: "样式", min: 1, max: 32 },
    { prop: "opacity", label: "透明度", targetType: "number", group: "样式", min: 0, max: 1 },
    { prop: "lineStyle", label: "线型", targetType: "enum", group: "样式", enumValues: ["solid", "dashed"] },
    { prop: "fillColor", label: "填充色", targetType: "color", group: "样式" },
    { prop: "fillOpacity", label: "填充透明度", targetType: "number", group: "样式", min: 0, max: 1 },
    { prop: "visible", label: "是否显示", targetType: "boolean", group: "显隐" }
  ],
  Circle: [
    { prop: "center", label: "圆心", targetType: "lnglat", group: "几何", placeholder: "[118.796, 32.058]" },
    { prop: "radius", label: "半径（米）", targetType: "number", group: "几何", min: 1 },
    { prop: "color", label: "描边色", targetType: "color", group: "样式" },
    { prop: "weight", label: "描边宽", targetType: "number", group: "样式", min: 1, max: 32 },
    { prop: "opacity", label: "透明度", targetType: "number", group: "样式", min: 0, max: 1 },
    { prop: "lineStyle", label: "线型", targetType: "enum", group: "样式", enumValues: ["solid", "dashed"] },
    { prop: "fillColor", label: "填充色", targetType: "color", group: "样式" },
    { prop: "fillOpacity", label: "填充透明度", targetType: "number", group: "样式", min: 0, max: 1 },
    { prop: "visible", label: "是否显示", targetType: "boolean", group: "显隐" }
  ],
  Label: [
    { prop: "label", label: "文本", targetType: "string", group: "文本" },
    { prop: "lngLat", label: "坐标", targetType: "lnglat", group: "几何", placeholder: "[118.796, 32.058]" },
    { prop: "offset", label: "文本偏移", targetType: "point", group: "文本", placeholder: "[0, -20]" },
    { prop: "fontSize", label: "字号", targetType: "number", group: "文本", min: 8, max: 72 },
    { prop: "fontColor", label: "字色", targetType: "color", group: "文本" },
    { prop: "backgroundColor", label: "背景色", targetType: "color", group: "文本" },
    { prop: "borderLine", label: "边框宽", targetType: "number", group: "文本", min: 0, max: 16 },
    { prop: "borderColor", label: "边框色", targetType: "color", group: "文本" },
    { prop: "opacity", label: "透明度", targetType: "number", group: "样式", min: 0, max: 1 },
    { prop: "visible", label: "是否显示", targetType: "boolean", group: "显隐" }
  ],
  ImageOverlay: [
    { prop: "imageUrl", label: "图片地址", targetType: "string", group: "图标", placeholder: "媒体库图片或外链" },
    {
      prop: "bounds",
      label: "地理范围",
      targetType: "bounds",
      group: "几何",
      placeholder: "[[w,s],[e,n]] 或 {west,south,east,north}"
    },
    { prop: "opacity", label: "透明度", targetType: "number", group: "样式", min: 0, max: 1 },
    { prop: "visible", label: "是否显示", targetType: "boolean", group: "显隐" }
  ],
  // 图片图元：与 2D 组态的图片一致，imageUrl 可绑定变量按值切图（媒体库 key → 302 预签名下载）
  Image: [
    { prop: "imageUrl", label: "图片地址", targetType: "string", group: "图标", placeholder: "媒体库图片或外链" },
    { prop: "lngLat", label: "坐标", targetType: "lnglat", group: "几何", placeholder: "[118.796, 32.058]" },
    { prop: "imageSize", label: "图片尺寸", targetType: "point", group: "图标", placeholder: "[48, 48]" },
    { prop: "imageAnchor", label: "图片锚点", targetType: "point", group: "图标", placeholder: "[24, 48]" },
    { prop: "zIndexOffset", label: "层级偏移", targetType: "number", group: "样式" },
    { prop: "opacity", label: "透明度", targetType: "number", group: "样式", min: 0, max: 1 },
    { prop: "visible", label: "是否显示", targetType: "boolean", group: "显隐" }
  ]
};

/** 某类覆盖物可绑定的属性清单（面板下拉与本地校验共用） */
export function mapPropsOf(type: MapOverlayType): MapPropMeta[] {
  return MAP_PROP_META[type] ?? [];
}

/** 按类型查属性元数据；未登记返回 undefined（保存前应先用它拒绝非法 prop） */
export function mapPropMetaOf(type: MapOverlayType, prop: string): MapPropMeta | undefined {
  return mapPropsOf(type).find(meta => meta.prop === prop);
}

/** 属性对应的目标类型；未登记返回 undefined */
export function mapTargetOf(type: MapOverlayType, prop: string): MapTargetType | undefined {
  return mapPropMetaOf(type, prop)?.targetType;
}

/**
 * 新建绑定时的兜底值初值：
 * 透明度给 1（不显式写 0 会把图元写成全透明）、显示给 true、线型给 solid、
 * 颜色给默认蓝、其余留空。留空值运行期不写，保持覆盖物当前样式。
 */
export function mapDefaultBindingValue(prop: string): unknown {
  switch (prop) {
    case "opacity":
    case "fillOpacity":
      return 1;
    case "weight":
      return 2;
    case "lineStyle":
      return "solid";
    case "color":
    case "fillColor":
    case "fontColor":
      return "#3388ff";
    case "backgroundColor":
      return "transparent";
    case "borderColor":
      return "#ffffff";
    case "borderLine":
      return 0;
    case "fontSize":
      return 14;
    case "visible":
      return true;
    case "zIndexOffset":
      return 0;
    default:
      return "";
  }
}

/** 新建一条属性绑定（tag 为空=不绑定，只输出默认值） */
export function emptyMapBinding(type: MapOverlayType, prop: string): MapBinding {
  const meta = mapPropMetaOf(type, prop);
  return {
    prop,
    targetType: meta?.targetType ?? "string",
    tag: "",
    conditions: [],
    default: mapDefaultBindingValue(prop),
    enabled: true,
    priority: 0
  };
}

/** 新建覆盖物的默认样式：线面蓝、点标记默认图标、标注黑字 */
export function mapDefaultStyle(type: MapOverlayType): MapOverlayStyle {
  if (type === "Polygon" || type === "Circle") {
    return { color: "#3388ff", weight: 2, opacity: 1, lineStyle: "solid", fillColor: "#3388ff", fillOpacity: 0.25 };
  }
  if (type === "Polyline") {
    return { color: "#3388ff", weight: 3, opacity: 1, lineStyle: "solid" };
  }
  return {};
}

/** 新建覆盖物的默认参数 */
export function mapDefaultOptions(type: MapOverlayType): MapOverlayOptions {
  if (type === "Label") {
    return {
      offset: [0, -16],
      fontSize: 14,
      fontColor: "#333333",
      backgroundColor: "transparent",
      borderLine: 0,
      borderColor: "#ffffff"
    };
  }
  if (type === "Marker") return { zIndexOffset: 0, opacity: 1 };
  if (type === "Image")
    return { imageUrl: "", imageSize: [48, 48], imageAnchor: [24, 48], zIndexOffset: 0, opacity: 1 };
  return { opacity: 1 };
}

/** 新建 Marker 的默认图标：尺寸与锚点显式给，避免各环境默认值不一致（后端也会为此告警） */
export function mapDefaultIcon(): MapOverlayIcon {
  return { iconUrl: "", iconSize: [32, 32], iconAnchor: [16, 32] };
}
