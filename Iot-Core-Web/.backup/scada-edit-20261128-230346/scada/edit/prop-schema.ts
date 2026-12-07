/**
 * 图元属性元数据（唯一真源）。
 *
 * 设计文档：doce/组态图元库_属性与绑定设计.md §2/§3。
 *
 * 只做三件事，别的文件不许再抄一份枚举：
 *   1) 新建实例时按「引擎默认 + 图元覆盖」快照出一份 props（buildProps）；
 *   2) 保存时把语义键展开成 SVG 属性（svgAttrsOf）——lineType→stroke-dasharray、
 *      bold→font-weight 这类一个键变多个属性的转换只在这里写；
 *   3) 读取时做值校验与兜底（颜色/枚举/数值），脏数据不许把画面画崩。
 *
 * 两条硬约定：
 *   · props 的键是语义名（camelCase），不是 SVG 属性名；旧图元的「键即属性名」
 *     仍按原样透传（SVG 里找不到同名语义规格就走透传分支），保证已存画面零迁移。
 *   · 几何（x/y/w/h/rotate）不在这里：唯一真源是编辑器的 item 字段，属性面板里的
 *     几何项如果另存一份，拖拉图元和改坐标必然打架。
 */
import type { WebtopoPropItem } from "webtopo-svg-edit";

/** 与编辑器右侧面板的控件枚举逐字一致（dist 的 EConfigItemPropsType） */
export type PropType = "Input" | "Color" | "InputNumber" | "Switch" | "Select" | "JsonEdit";

/** 面板分组顺序：形状 → 图片 → 颜色 → 样式 → 字体 → 权限 */
export type PropGroup = "shape" | "image" | "color" | "style" | "font" | "perm";

export interface PropOption {
  value: string;
  /** i18n 键；字体名这类不用翻译的选项直接给 label */
  labelKey?: string;
  label?: string;
}

export interface PropSpec {
  key: string;
  /** scada.prop.xxx */
  labelKey: string;
  /** 文本图元的专用文案（fill→文字颜色、stroke→文字描边），缺省用 labelKey */
  labelKeyText?: string;
  type: PropType;
  default: unknown;
  /** 默认值本身要翻译时用它（静态文本的占位文案） */
  defaultKey?: string;
  group: PropGroup;
  /** 单属性直通：产出一个 SVG 属性 */
  attr?: string;
  /** 多属性/换算：产出一组 SVG 属性（与 attr 二选一） */
  expand?: (val: unknown) => Record<string, string>;
  options?: PropOption[];
  min?: number;
  max?: number;
  /** 控件后缀（透明度这种以百分比录入的项显示 %） */
  unit?: string;
  /** 控件下方的口径提示（scada.xxx），只给语义不直观的项用 */
  hintKey?: string;
  /** 不写进 SVG：由转换器按业务规则消费（points/diag/text/perm） */
  business?: boolean;
  /** 只有这些图元显示该属性 */
  appliesTo: string[];
  /** 已废弃：旧画面里可能还存着，面板不显示、导出时丢弃（不能当 SVG 属性透传） */
  retired?: boolean;
}

/** 7 个标准对象（与 library.ts 的 name 对齐） */
export const STANDARD_OBJECTS = [
  "scada-line",
  "scada-polyline",
  "scada-polygon",
  "scada-rect",
  "scada-circle",
  "scada-ellipse",
  "scada-text"
] as const;

const CLOSED = ["scada-polygon", "scada-rect", "scada-circle", "scada-ellipse"];
const BORDERED = ["scada-line", "scada-polyline", "scada-polygon", "scada-rect", "scada-circle", "scada-ellipse"];
const ALL = [...STANDARD_OBJECTS];
/** 图片图元：只关心来源/显示方式，颜色线条类属性都不适用 */
const IMAGE = ["scada-image"];
/** 通用但能落到 <image> 上的属性（透明度、权限） */
const WITH_IMAGE = [...ALL, ...IMAGE];

const LINE_TYPES: PropOption[] = [
  { value: "solid", labelKey: "scada.propOpt.lineSolid" },
  { value: "dashed", labelKey: "scada.propOpt.lineDashed" },
  { value: "dotted", labelKey: "scada.propOpt.lineDotted" },
  { value: "dashdot", labelKey: "scada.propOpt.lineDashDot" }
];

const CAPS: PropOption[] = [
  { value: "round", labelKey: "scada.propOpt.capRound" },
  { value: "butt", labelKey: "scada.propOpt.capButt" },
  { value: "square", labelKey: "scada.propOpt.capSquare" }
];

const ALIGN_X: PropOption[] = [
  { value: "start", labelKey: "scada.propOpt.alignLeft" },
  { value: "middle", labelKey: "scada.propOpt.alignCenter" },
  { value: "end", labelKey: "scada.propOpt.alignRight" }
];

const ALIGN_Y: PropOption[] = [
  { value: "hanging", labelKey: "scada.propOpt.alignTop" },
  { value: "central", labelKey: "scada.propOpt.alignMiddle" },
  { value: "auto", labelKey: "scada.propOpt.alignBottom" }
];

/** 线型 → dasharray。第一版 4 档，不开放任意值（自由值会让同一种线看起来不一样） */
const DASH: Record<string, string> = { dashed: "8 4", dotted: "2 3", dashdot: "10 4 2 4" };

export const PROP_SPECS: PropSpec[] = [
  // ---------- 形状 ----------
  {
    key: "diag",
    labelKey: "scada.prop.diag",
    type: "Select",
    default: "tl-br",
    group: "shape",
    business: true,
    appliesTo: ["scada-line"],
    options: [
      { value: "tl-br", labelKey: "scada.propOpt.diagTlBr" },
      { value: "tr-bl", labelKey: "scada.propOpt.diagTrBl" },
      { value: "bl-tr", labelKey: "scada.propOpt.diagBlTr" },
      { value: "br-tl", labelKey: "scada.propOpt.diagBrTl" }
    ]
  },
  {
    key: "points",
    labelKey: "scada.prop.points",
    type: "JsonEdit",
    default: [],
    group: "shape",
    business: true,
    appliesTo: ["scada-polyline", "scada-polygon"]
  },
  {
    key: "rx",
    labelKey: "scada.prop.rx",
    type: "InputNumber",
    default: 0,
    group: "shape",
    // 非继承属性：必须写在 <rect> 自己身上，转换器的 inline 分支消费
    business: true,
    min: 0,
    max: 50,
    appliesTo: ["scada-rect"]
  },
  // ---------- 图片 ----------
  {
    key: "src",
    labelKey: "scada.prop.src",
    type: "Input",
    // data URL 内联在 props 里，不写到 <g> 上；编辑期由 dist、导出由转换器读它画 <image>
    default: "",
    group: "image",
    business: true,
    appliesTo: IMAGE
  },
  {
    key: "fit",
    labelKey: "scada.prop.fit",
    type: "Select",
    default: "stretch",
    group: "image",
    business: true,
    options: [
      { value: "stretch", labelKey: "scada.propOpt.fitStretch" },
      { value: "meet", labelKey: "scada.propOpt.fitMeet" }
    ],
    appliesTo: IMAGE
  },
  // ---------- 颜色 ----------
  {
    key: "stroke",
    labelKey: "scada.prop.stroke",
    labelKeyText: "scada.prop.strokeText",
    type: "Color",
    default: "#303133",
    group: "color",
    attr: "stroke",
    appliesTo: ALL
  },
  {
    key: "fill",
    labelKey: "scada.prop.fill",
    labelKeyText: "scada.prop.fillText",
    type: "Color",
    default: "#409eff",
    group: "color",
    attr: "fill",
    appliesTo: ["scada-polyline", ...CLOSED, "scada-text"]
  },
  // ---------- 样式 ----------
  {
    key: "strokeWidth",
    labelKey: "scada.prop.strokeWidth",
    type: "InputNumber",
    default: 1,
    group: "style",
    attr: "stroke-width",
    min: 0,
    max: 20,
    appliesTo: ALL
  },
  {
    key: "lineType",
    labelKey: "scada.prop.lineType",
    type: "Select",
    default: "solid",
    group: "style",
    options: LINE_TYPES,
    appliesTo: BORDERED,
    expand: val => (val === "solid" ? {} : { "stroke-dasharray": DASH[String(val)] ?? "" })
  },
  {
    key: "strokeLinecap",
    labelKey: "scada.prop.strokeLinecap",
    type: "Select",
    default: "round",
    group: "style",
    attr: "stroke-linecap",
    options: CAPS,
    appliesTo: ["scada-line", "scada-polyline"]
  },
  {
    // 面板录 0–100 的“透明度”：0 不透明、100 全透明（与 SVG opacity 相反，
    // 输出时由 svgAttrsOf 换算成 1 - v/100；老画面的 0–1 值由 index.vue
    // 的 migrateOpacity 一次性折成百分比，config.scada_opacity 打标防二次换算）
    key: "opacity",
    labelKey: "scada.prop.opacity",
    type: "InputNumber",
    default: 0,
    group: "style",
    min: 0,
    max: 100,
    unit: "%",
    hintKey: "scada.propOpacityHint",
    appliesTo: WITH_IMAGE
  },
  // ---------- 字体（只对静态文本） ----------
  {
    key: "text",
    labelKey: "scada.prop.text",
    type: "Input",
    default: "文本",
    defaultKey: "scada.propTextDefault",
    group: "font",
    business: true,
    appliesTo: ["scada-text"]
  },
  {
    key: "fontSize",
    labelKey: "scada.prop.fontSize",
    type: "InputNumber",
    default: 14,
    group: "font",
    attr: "font-size",
    min: 8,
    max: 96,
    appliesTo: ["scada-text"]
  },
  {
    // 字体统一用浏览器默认（用户明确不要字体选择）：历史上存下的 fontFamily
    // 只作为旧数据存在，面板不展示、导出不落属性，下一版可整个删掉。
    key: "fontFamily",
    labelKey: "scada.prop.fontFamily",
    type: "Select",
    default: "Microsoft YaHei",
    group: "font",
    attr: "font-family",
    retired: true,
    appliesTo: ["scada-text"]
  },
  {
    key: "bold",
    labelKey: "scada.prop.bold",
    type: "Switch",
    default: false,
    group: "font",
    appliesTo: ["scada-text"],
    expand: val => ({ "font-weight": val ? "700" : "normal" })
  },
  {
    key: "italic",
    labelKey: "scada.prop.italic",
    type: "Switch",
    default: false,
    group: "font",
    appliesTo: ["scada-text"],
    expand: val => ({ "font-style": val ? "italic" : "normal" })
  },
  {
    key: "underline",
    labelKey: "scada.prop.underline",
    type: "Switch",
    default: false,
    group: "font",
    appliesTo: ["scada-text"],
    expand: val => ({ "text-decoration": val ? "underline" : "none" })
  },
  {
    key: "textDir",
    labelKey: "scada.prop.textDir",
    type: "Select",
    default: "h",
    group: "font",
    appliesTo: ["scada-text"],
    options: [
      { value: "h", labelKey: "scada.propOpt.dirH" },
      { value: "v", labelKey: "scada.propOpt.dirV" }
    ],
    expand: val => (val === "v" ? { "writing-mode": "vertical-rl" } : {})
  },
  {
    key: "alignX",
    labelKey: "scada.prop.alignX",
    type: "Select",
    default: "middle",
    group: "font",
    attr: "text-anchor",
    options: ALIGN_X,
    appliesTo: ["scada-text"]
  },
  {
    key: "alignY",
    labelKey: "scada.prop.alignY",
    type: "Select",
    default: "central",
    group: "font",
    // 不进 SVG 属性：垂直对齐由 converter 的 textMarkup 折算成基线坐标。
    // dominant-baseline 从父级继承在 Chrome 上不可靠，改了对齐看不出效果
    business: true,
    options: ALIGN_Y,
    appliesTo: ["scada-text"]
  },
  // ---------- 权限 ----------
  {
    key: "perm",
    labelKey: "scada.prop.perm",
    type: "Input",
    default: "",
    group: "perm",
    // 编辑器面板的 Select 不是多选；这里用逗号分隔的权限码，保存时转 data-perm
    business: true,
    appliesTo: WITH_IMAGE
  }
];

const PROP_BY_KEY = new Map(PROP_SPECS.map(s => [s.key, s]));
const GROUP_ORDER: PropGroup[] = ["shape", "image", "color", "style", "font", "perm"];

export function propSpecOf(key: string): PropSpec | undefined {
  return PROP_BY_KEY.get(key);
}

/**
 * 面板上显示的标签。文本图元没有“形状/边框”的概念：
 * fill 就是字色、stroke 就是字形描边，标签必须说人话，
 * 否则用户会拿边框色当字色用（1px 描边吃进笔画里，看着就像换了颜色）。
 */
export function labelKeyOf(spec: PropSpec, primitive?: string): string {
  const text = primitive === "scada-text" || primitive === "custom-svg-text";
  return text && spec.labelKeyText ? spec.labelKeyText : spec.labelKey;
}

/** 某图元可见的属性，按面板分组顺序排列（组的先后 = 面板里控件的先后） */
export function specsFor(primitive: string): PropSpec[] {
  // webtopo 自带的文本组件与图元库的 scada-text 是同一个东西，面板字段必须一致
  const name = primitive === "custom-svg-text" ? "scada-text" : primitive;
  return PROP_SPECS.filter(s => !s.retired && s.appliesTo.includes(name)).sort(
    (a, b) => GROUP_ORDER.indexOf(a.group) - GROUP_ORDER.indexOf(b.group)
  );
}

function clone<T>(v: T): T {
  return v === undefined ? v : JSON.parse(JSON.stringify(v));
}

function num(v: unknown, def: number): number {
  const n = typeof v === "number" ? v : Number(v);
  return Number.isFinite(n) ? n : def;
}

function clamp(n: number, min?: number, max?: number): number {
  if (min !== undefined && n < min) return min;
  if (max !== undefined && n > max) return max;
  return n;
}

const COLOR_RE = /^(#[0-9a-fA-F]{3,8}|none|transparent|[a-zA-Z]+)$/;

/**
 * 值校验：非法值回落默认（崩不如丑）。
 * 数值做二次 clamp —— 历史脏数据可能把线宽写成 -5 或 1e9。
 */
export function normalizePropValue(spec: PropSpec, raw: unknown): unknown {
  switch (spec.type) {
    case "InputNumber":
      return clamp(num(raw, num(spec.default, 0)), spec.min, spec.max);
    case "Switch":
      return typeof raw === "boolean" ? raw : raw === "true";
    case "Select": {
      const val = String(raw ?? "");
      const ok = !spec.options?.length || spec.options.some(o => o.value === val);
      return ok && val ? val : String(spec.default ?? "");
    }
    case "Color": {
      const val = String(raw ?? "").trim();
      return COLOR_RE.test(val) ? val : String(spec.default ?? "");
    }
    case "JsonEdit":
      // 顶点数组这类结构化值原样快照，不做字符串化
      return clone(raw);
    default:
      return raw === undefined || raw === null ? String(spec.default ?? "") : String(raw);
  }
}

/**
 * 规格的出厂默认值（含需要翻译的默认文案）。
 * 属性面板的"恢复默认"与建实例共用这一处，避免两边算出不同的默认值。
 */
export function defaultValueOf(spec: PropSpec, t: (key: string) => string = key => key): unknown {
  const base = spec.defaultKey ? t(spec.defaultKey) : spec.default;
  return normalizePropValue(spec, clone(base));
}

/**
 * 新建实例的快照：引擎默认 → 图元覆盖（→ 将来的工程主题）。
 * 为什么快照：库里改默认值不能把历史画面的配色/字号静默改掉。
 */
export function buildProps(
  primitive: string,
  overrides: Record<string, unknown> = {},
  t: (key: string) => string = key => key
): Record<string, WebtopoPropItem> {
  const out: Record<string, WebtopoPropItem> = {};
  for (const spec of specsFor(primitive)) {
    const hasOverride = Object.prototype.hasOwnProperty.call(overrides, spec.key);
    const item: WebtopoPropItem = {
      title: t(labelKeyOf(spec, primitive)),
      type: spec.type,
      val: hasOverride ? normalizePropValue(spec, clone(overrides[spec.key])) : defaultValueOf(spec, t)
    } as WebtopoPropItem;
    if (spec.options?.length) {
      item.options = spec.options.map(o => ({ value: o.value, label: o.label ?? t(o.labelKey ?? o.value) }));
    }
    if (spec.min !== undefined) item.min = spec.min;
    if (spec.max !== undefined) item.max = spec.max;
    out[spec.key] = item;
  }
  return out;
}

/**
 * 面板里的“透明度”存 0–100（0 不透明、100 全透明），SVG 的 opacity 正好相反
 * （0=全透明），输出时取反：(100 - v) / 100。用整数相减再除，避开 1 - 0.33
 * 这种浮点尾巴。
 */
export function opacityToSvg(v: unknown): string {
  return String((100 - clamp(num(v, 0), 0, 100)) / 100);
}

/**
 * props → SVG 属性列表。
 * 顺序即对象键顺序，重复键后写覆盖前写（展开属性可能覆盖直通属性）。
 * 旧图元（fill/stroke 这类没有语义规格的键）走透传，保持兼容。
 */
export function svgAttrsOf(props: Record<string, WebtopoPropItem> | undefined): Array<[string, string]> {
  const out: Array<[string, string]> = [];
  for (const [key, raw] of Object.entries(props ?? {})) {
    const p = raw as { val?: unknown } | undefined;
    if (!p || p.val === undefined || p.val === null) continue;
    const spec = PROP_BY_KEY.get(key);
    // 废弃键（旧画面里的 fontFamily）不透传，否则会以装不上的 camelCase 属性名进 SVG
    if (spec?.retired) continue;
    if (!spec) {
      out.push([key, String(p.val)]);
      continue;
    }
    if (key === "perm") {
      const list = Array.isArray(p.val) ? p.val : String(p.val ?? "").split(",");
      const codes = list.map(v => String(v).trim()).filter(v => /^[\w:.-]+$/.test(v));
      if (codes.length) out.push(["data-perm", codes.join(",")]);
      continue;
    }
    if (spec.business) continue;
    const val = normalizePropValue(spec, p.val);
    // 透明度要先换算成 SVG 的 opacity（面板 0–100 透明，SVG 0–1 不透明）
    if (key === "opacity") {
      out.push(["opacity", opacityToSvg(val)]);
      continue;
    }
    if (spec.expand) {
      for (const [k, v] of Object.entries(spec.expand(val))) {
        if (v !== "") out.push([k, v]);
      }
    } else if (spec.attr) {
      out.push([spec.attr, String(val)]);
    }
  }
  return out;
}

/** 转换器读业务属性时用：拿不到或非法就回落默认 */
export function readProp<T>(props: Record<string, WebtopoPropItem> | undefined, key: string, fallback: T): T {
  const spec = PROP_BY_KEY.get(key);
  const raw = props?.[key]?.val;
  if (raw === undefined || raw === null || !spec) {
    return (raw === undefined || raw === null ? fallback : (raw as unknown as T));
  }
  return normalizePropValue(spec, raw) as unknown as T;
}