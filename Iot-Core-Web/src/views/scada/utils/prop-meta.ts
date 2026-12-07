/**
 * 属性元数据表（唯一事实源）。
 *
 * 这张表同时喂三处：编辑器属性面板的可绑定性、绑定面板的类型控件、运行时/保存前的类型校验。
 * 文档里写"属性名 = SVG 暴露名"，所以这里的 `prop` 必须与 `setAttribute` 的第一个参数逐字相同，
 * 不允许出现 strokeWidth / fontSize 这种驼峰别名。
 *
 * 新增属性只改这一个文件：面板、校验、运行时数值写入（NUMERIC_PROPS）会一起生效。
 */
import type { BindingValue, ElementType, PropValueType } from "../types/view-config";

/** SVG 参数类型（决定校验正则与写法） */
export type PropArgType =
  | "length"
  | "number"
  | "color"
  | "paint"
  | "enum"
  | "points"
  | "pathData"
  | "transformList"
  | "dasharray"
  | "url"
  | "text"
  | "string";

/** 一条属性的元数据：名字、中文标签、参数类型、可绑定的目标值类型、适用图元 */
export interface PropMeta {
  /** 配置里写的属性名，等于 SVG 属性名 */
  prop: string;
  /** 面板显示的中文标签 */
  label: string;
  /** SVG 参数类型 */
  type: PropArgType;
  /** 允许绑定的目标值类型 */
  targetType: PropValueType;
  /** 适用图元；缺省表示所有图元通用 */
  elements?: ElementType[];
  /** 枚举合法值（type === "enum" 时必填） */
  enumValues?: string[];
  /** 几何属性：拖拽/对齐会改写它 */
  geometry?: boolean;
}

/** 枚举全集（v2 文档 18.3）——这里存的是写进 SVG 的原值 */
export const ENUM_VALUES: Record<string, string[]> = {
  display: ["inline", "block", "none"],
  visibility: ["visible", "hidden", "collapse"],
  "font-weight": ["normal", "bold", "bolder", "lighter", "100", "200", "300", "400", "500", "600", "700", "800", "900"],
  "font-style": ["normal", "italic", "oblique"],
  "font-stretch": [
    "normal",
    "ultra-condensed",
    "extra-condensed",
    "condensed",
    "semi-condensed",
    "semi-expanded",
    "expanded",
    "extra-expanded",
    "ultra-expanded"
  ],
  "text-anchor": ["start", "middle", "end"],
  "text-decoration": ["none", "underline", "overline", "line-through"],
  "dominant-baseline": [
    "auto",
    "middle",
    "hanging",
    "central",
    "ideographic",
    "alphabetic",
    "mathematical",
    "text-top",
    "text-bottom"
  ],
  "alignment-baseline": [
    "baseline",
    "middle",
    "before-edge",
    "after-edge",
    "text-before-edge",
    "text-after-edge",
    "central",
    "hanging",
    "ideographic",
    "mathematical"
  ],
  "stroke-linecap": ["butt", "round", "square"],
  "stroke-linejoin": ["miter", "round", "bevel"],
  "fill-rule": ["nonzero", "evenodd"],
  "paint-order": ["normal", "stroke", "fill", "markers"],
  "pointer-events": [
    "auto",
    "none",
    "all",
    "visiblePainted",
    "visibleFill",
    "visibleStroke",
    "visible",
    "painted",
    "fill",
    "stroke"
  ],
  "mix-blend-mode": [
    "normal",
    "multiply",
    "screen",
    "overlay",
    "darken",
    "lighten",
    "color-dodge",
    "color-burn",
    "hard-light",
    "soft-light",
    "difference",
    "exclusion",
    "hue",
    "saturation",
    "color",
    "luminosity"
  ],
  "writing-mode": ["lr-tb", "rl-tb", "tb-rl", "lr", "rl", "tb", "horizontal-tb", "vertical-rl", "vertical-lr"],
  direction: ["ltr", "rtl"],
  "vector-effect": ["none", "non-scaling-stroke", "non-scaling-fill", "non-scaling-size"],
  lengthAdjust: ["spacing", "spacingAndGlyphs"],
  preserveAspectRatio: [
    "none",
    "xMinYMin",
    "xMidYMin",
    "xMaxYMin",
    "xMinYMid",
    "xMidYMid",
    "xMaxYMid",
    "xMinYMax",
    "xMidYMax",
    "xMaxYMax",
    "xMinYMin meet",
    "xMidYMid meet",
    "xMaxYMax meet",
    "xMinYMin slice",
    "xMidYMid slice",
    "xMaxYMax slice"
  ],
  cursor: ["default", "pointer", "move", "crosshair", "text", "wait", "help", "not-allowed"],
  overflow: ["visible", "hidden", "scroll", "auto"],
  isolation: ["auto", "isolate"]
};

/** 适用图元快捷清单：所有图元 / 矢量形状 / 带 x/y/宽高的盒子类 */
const ALL: ElementType[] = ["rect", "circle", "ellipse", "line", "polyline", "polygon", "path", "text", "image"];
const SHAPE: ElementType[] = ["rect", "circle", "ellipse", "line", "polyline", "polygon", "path"];
const BOXED: ElementType[] = ["rect", "text", "image"];

/** 属性表项的简写工厂：枚举类型自动从 ENUM_VALUES 取合法值 */
function meta(
  prop: string,
  label: string,
  type: PropArgType,
  targetType: PropValueType,
  extra?: Partial<PropMeta>
): PropMeta {
  const out: PropMeta = { prop, label, type, targetType };
  if (type === "enum") out.enumValues = ENUM_VALUES[prop] ?? [];
  return Object.assign(out, extra);
}

/** 属性全集：顺序即属性面板的分组顺序 */
export const PROP_META_LIST: PropMeta[] = [
  // ---------- 几何 ----------
  meta("x", "横坐标", "length", "number", { elements: BOXED, geometry: true }),
  meta("y", "纵坐标", "length", "number", { elements: BOXED, geometry: true }),
  meta("width", "宽度", "length", "number", { elements: ["rect", "image"], geometry: true }),
  meta("height", "高度", "length", "number", { elements: ["rect", "image"], geometry: true }),
  meta("cx", "圆心 X", "length", "number", { elements: ["circle", "ellipse"], geometry: true }),
  meta("cy", "圆心 Y", "length", "number", { elements: ["circle", "ellipse"], geometry: true }),
  meta("r", "半径", "length", "number", { elements: ["circle"], geometry: true }),
  meta("rx", "横向半径 / 圆角", "length", "number", { elements: ["ellipse", "rect"], geometry: true }),
  meta("ry", "纵向半径 / 圆角", "length", "number", { elements: ["ellipse", "rect"], geometry: true }),
  meta("x1", "起点 X", "length", "number", { elements: ["line"], geometry: true }),
  meta("y1", "起点 Y", "length", "number", { elements: ["line"], geometry: true }),
  meta("x2", "终点 X", "length", "number", { elements: ["line"], geometry: true }),
  meta("y2", "终点 Y", "length", "number", { elements: ["line"], geometry: true }),
  meta("points", "顶点列表", "points", "string", { elements: ["polyline", "polygon"] }),
  meta("d", "路径数据", "pathData", "string", { elements: ["path"] }),
  meta("pathLength", "路径长度", "number", "number", { elements: ["path", "line"] }),

  // ---------- 填充与描边 ----------
  meta("fill", "填充色", "paint", "color", { elements: ALL }),
  meta("fill-opacity", "填充透明度", "number", "number", { elements: SHAPE }),
  meta("fill-rule", "填充规则", "enum", "enum-svg", { elements: SHAPE }),
  meta("stroke", "描边色", "paint", "color", { elements: ALL }),
  meta("stroke-width", "线宽", "length", "number", { elements: ALL }),
  meta("stroke-opacity", "描边透明度", "number", "number", { elements: ALL }),
  meta("stroke-dasharray", "虚线样式", "dasharray", "string", { elements: ALL }),
  meta("stroke-dashoffset", "虚线偏移", "number", "number", { elements: ALL }),
  meta("stroke-linecap", "线端样式", "enum", "enum-svg", { elements: SHAPE }),
  meta("stroke-linejoin", "拐角样式", "enum", "enum-svg", { elements: SHAPE }),
  meta("stroke-miterlimit", "尖角限制", "number", "number", { elements: SHAPE }),
  meta("paint-order", "绘制顺序", "enum", "enum-svg", { elements: ALL }),

  // ---------- 透明度与特效 ----------
  meta("opacity", "透明度", "number", "number", { elements: ALL }),
  meta("mix-blend-mode", "混合模式", "enum", "enum-svg", { elements: ALL }),
  meta("filter", "滤镜", "url", "string", { elements: ALL }),
  meta("clip-path", "裁剪路径", "url", "string", { elements: ALL }),
  meta("mask", "遮罩", "url", "string", { elements: ALL }),

  // ---------- 显示与命中 ----------
  meta("display", "显示", "enum", "enum-svg", { elements: ALL }),
  meta("visibility", "可见性", "enum", "enum-svg", { elements: ALL }),
  meta("pointer-events", "鼠标响应", "enum", "enum-svg", { elements: ALL }),
  meta("cursor", "鼠标样式", "enum", "enum-svg", { elements: ALL }),
  meta("overflow", "溢出处理", "enum", "enum-svg", { elements: ALL }),

  // ---------- 变换 ----------
  meta("transform", "变换", "transformList", "string", { elements: ALL }),
  meta("transform-origin", "变换原点", "string", "string", { elements: ALL }),
  meta("vector-effect", "矢量效果", "enum", "enum-svg", { elements: SHAPE }),

  // ---------- 文本 ----------
  meta("text", "文本内容", "text", "string", { elements: ["text"] }),
  meta("font-family", "字体", "string", "string", { elements: ["text"] }),
  meta("font-size", "字号", "length", "number", { elements: ["text"] }),
  meta("font-weight", "字重", "enum", "enum-svg", { elements: ["text"] }),
  meta("font-style", "字体样式", "enum", "enum-svg", { elements: ["text"] }),
  meta("font-stretch", "字宽", "enum", "enum-svg", { elements: ["text"] }),
  meta("text-anchor", "水平对齐", "enum", "enum-svg", { elements: ["text"] }),
  meta("text-decoration", "文本装饰", "enum", "enum-svg", { elements: ["text"] }),
  meta("letter-spacing", "字间距", "length", "number", { elements: ["text"] }),
  meta("word-spacing", "词间距", "length", "number", { elements: ["text"] }),
  meta("line-height", "行高", "number", "number", { elements: ["text"] }),
  meta("dominant-baseline", "基线对齐", "enum", "enum-svg", { elements: ["text"] }),
  meta("alignment-baseline", "对齐基线", "enum", "enum-svg", { elements: ["text"] }),
  meta("baseline-shift", "基线偏移", "string", "string", { elements: ["text"] }),
  meta("direction", "文字方向", "enum", "enum-svg", { elements: ["text"] }),
  meta("writing-mode", "书写模式", "enum", "enum-svg", { elements: ["text"] }),
  meta("dx", "X 偏移", "length", "number", { elements: ["text"] }),
  meta("dy", "Y 偏移", "length", "number", { elements: ["text"] }),
  meta("textLength", "文本长度", "length", "number", { elements: ["text"] }),
  meta("lengthAdjust", "长度调整", "enum", "enum-svg", { elements: ["text"] }),

  // ---------- 图片 ----------
  meta("href", "图片地址", "url", "string", { elements: ["image"] }),
  meta("xlink:href", "图片地址（兼容）", "url", "string", { elements: ["image"] }),
  meta("preserveAspectRatio", "填充模式", "enum", "enum-svg", { elements: ["image"] })
];

/** prop → meta 索引 */
export const PROP_META: Record<string, PropMeta> = PROP_META_LIST.reduce<Record<string, PropMeta>>((acc, m) => {
  acc[m.prop] = m;
  return acc;
}, {});

/** 枚举下拉选项：label 是本地化文案，value 是写入 SVG 的原值 */
export interface EnumOption {
  label: string;
  value: string;
}

/**
 * 枚举取值的文案 key：`scada.propEnum.<属性名>.<取值>`。
 *
 * 按属性分组而不是按取值单层建 key，是因为同一个词在不同属性下语义不同
 * （如 `none` 在 display 是“不显示”、在 fill 是“无填充”）。
 * preserveAspectRatio 的 `xMinYMin meet` 这类带空格的组合值，空格转下划线，
 * 保证能作为 i18n 路径取到。
 */
export function enumLabelKey(prop: string, value: string): string {
  return `scada.propEnum.${prop}.${value.replace(/\s+/g, "_")}`;
}

/**
 * 新建绑定时兜底值的初值（让控件一开始就有像样的默认值）：
 *   · 枚举 → 第一个选项（如 display → inline、visibility → visible）
 *   · 数字 → 0；透明度类（opacity / fill-opacity / stroke-opacity）→ 1（SVG 默认不透明）
 *   · 逻辑值 → false（不预置 true，避免绑定一开就恒真）
 *   · 其余（字符串 / 颜色）→ 空
 */
export function defaultBindingValue(prop: string, targetType: PropValueType): BindingValue {
  if (targetType === "number") {
    // 透明度缺失时 SVG 默认 1（不透明）；预填 0 会让绑定一建立就把图元写没
    if (prop === "opacity" || prop === "fill-opacity" || prop === "stroke-opacity") return 1;
    return 0;
  }
  if (targetType === "boolean") return false;
  if (targetType === "enum-svg") return PROP_META[prop]?.enumValues?.[0] ?? "";
  return "";
}

/**
 * 需要按数字写入的属性（v2 文档 12.3）。
 * 写入时统一 String(Number(value))，避免 "12px" 这类字符串混进几何属性。
 */
export const NUMERIC_PROPS = new Set<string>([
  "x",
  "y",
  "width",
  "height",
  "cx",
  "cy",
  "r",
  "rx",
  "ry",
  "x1",
  "y1",
  "x2",
  "y2",
  "stroke-width",
  "stroke-opacity",
  "fill-opacity",
  "opacity",
  "font-size",
  "stroke-dashoffset",
  "stroke-miterlimit",
  "letter-spacing",
  "word-spacing",
  "line-height",
  "textLength",
  "pathLength",
  "dx",
  "dy"
]);

/** 属性是否登记在案（未登记一律拒绝，避免"配置写了 color 运行时不认识"） */
export function isValidProp(prop: string): boolean {
  return Object.prototype.hasOwnProperty.call(PROP_META, prop);
}

/** 图片地址属性：href 与 xlink:href 是同一个语义，面板只保留 href */
export function isImageHrefProp(prop: string): boolean {
  return prop === "href" || prop === "xlink:href";
}

/** 按属性名查元数据（未登记返回 undefined，写入前应先用 isValidProp 检查） */
export function propMetaOf(prop: string): PropMeta | undefined {
  return PROP_META[prop];
}

/** 某类图元可绑定的属性清单（属性面板/绑定面板的下拉数据源） */
export function bindablePropsOf(type: ElementType): PropMeta[] {
  return PROP_META_LIST.filter(m => m.prop !== "xlink:href" && (!m.elements || m.elements.includes(type)));
}

/** 某类图元的默认可绑定属性（面板首屏，少而常用） */
export function commonPropsOf(type: ElementType): PropMeta[] {
  const ORDER = [
    "fill",
    "stroke",
    "stroke-width",
    "opacity",
    "display",
    "visibility",
    "text",
    "font-size",
    "font-weight",
    "text-anchor"
  ];
  const allowed = bindablePropsOf(type);
  return ORDER.map(p => allowed.find(m => m.prop === p)).filter((m): m is PropMeta => !!m);
}

/** 面板字段名（中文）→ prop，属性面板按图元类型取用 */
export const PANEL_FIELDS: Record<ElementType, string[]> = {
  rect: ["x", "y", "width", "height", "rx", "fill", "stroke", "stroke-width", "opacity", "display"],
  circle: ["cx", "cy", "r", "fill", "stroke", "stroke-width", "opacity", "display"],
  ellipse: ["cx", "cy", "rx", "ry", "fill", "stroke", "stroke-width", "opacity", "display"],
  line: ["x1", "y1", "x2", "y2", "stroke", "stroke-width", "stroke-dasharray", "opacity", "display"],
  polyline: ["points", "fill", "stroke", "stroke-width", "stroke-dasharray", "opacity", "display"],
  polygon: ["points", "fill", "stroke", "stroke-width", "opacity", "display"],
  path: ["d", "fill", "stroke", "stroke-width", "opacity", "display"],
  text: [
    "text",
    "x",
    "y",
    "font-size",
    "font-weight",
    "font-style",
    "text-decoration",
    "fill",
    "text-anchor",
    "dominant-baseline",
    "opacity",
    "display"
  ],
  image: ["href", "x", "y", "width", "height", "preserveAspectRatio", "opacity", "display"],
  group: ["opacity", "display", "transform"]
};
