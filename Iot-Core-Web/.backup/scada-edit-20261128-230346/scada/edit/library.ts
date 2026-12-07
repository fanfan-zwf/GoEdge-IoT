/**
 * 内置图元库。
 *
 * 两类图元共用一套调色板与实例构造，差别只在属性和导出方式：
 *   · 复合图元（4 个）：props 静态声明、键即 SVG 属性名，导出 <use href="#svg-name">；
 *   · 标准对象（7 个）与图片：属性来自 prop-schema（语义键），导出原生元素
 *     （顶点/圆角/图片地址这类 per-instance 的东西塞不进共享 symbol）。
 *
 * 两条硬约束，改这里必须一起知道：
 *
 * 1) 运行时靠 DOM 触达的东西不能写进 <symbol>。
 *    <use> 引用 symbol 时内容在影子树里，querySelector('text') 取不到，
 *    所以 textMapping 需要的 <text> 一律由转换器实例化到 <g id=uid> 之下（见 texts 声明）。
 *
 * 2) 被数据驱动的着色不要写死 fill/stroke。
 *    styleMapping 是把属性设在实例 <g> 上、靠继承传进 symbol 内容的；
 *    子图形自己写了 fill 就永远盖不掉。所以每个组件只给"要动的那个"图形留空，
 *    其余结构件写死颜色。标准对象的 symbol 只画几何，颜色一律靠继承。
 *
 * 编辑器左侧面板的组件库是模块私有且 Object.seal（P0 实测），注册不进去，
 * 因此自研组件走两条腿：symbol 注入供 <use> 引用 + 本页自研调色板造实例。
 */
import type { WebtopoDoneJsonItem, WebtopoPropItem } from "webtopo-svg-edit";
import { instanceId } from "./store";
import { buildProps } from "./prop-schema";

/** 实例化到图元组里的文本（不是 symbol 内容，运行时可直接改 textContent） */
export interface LibraryText {
  /** 文本角色，转成 <text id="{uid}-{role}">，规则的 textMapping.target 可精确指向它 */
  role: string;
  x: number;
  y: number;
  /** 字号（100x100 组件坐标系内） */
  size: number;
  fill: string;
  /** 默认显示内容；没配规则时也让画布看得出这是什么 */
  content: string;
}

export interface ScadaComponent {
  /** 组件名，同时是 <symbol id="svg-{name}"> 与实例 item.name */
  name: string;
  /** uid 前缀（ASCII 小写）：新实例按 {slug}-{序号} 生成 uid，中文只放 title */
  slug: string;
  /** 调色板显示名（中文，页面按 key 翻译后再传） */
  title: string;
  /** 标题 i18n key */
  titleKey: string;
  /** symbol 内部标记，坐标系固定 0 0 100 100 */
  body: string;
  /** 调色板预览专用（几何类图元没有填充，靠 stroke 才看得见；不写死到 body 里以免盖掉运行时颜色） */
  preview?: string;
  /**
   * 交给编辑器的默认属性：键名就是最终写上的 SVG 属性名（dist 的 prosToVBind 原样取 props[key].val）。
   * 只放继承型呈现属性，运行时要刷的那个属性留一个初值即可。
   * schema=true 时本字段忽略，改由 prop-schema 生成。
   */
  props: Record<string, { title: string; type: string; val: string | number }>;
  /** 属性来自 prop-schema（标准对象） */
  schema?: boolean;
  /** 保存时输出原生 SVG 元素，而不是 <use>：顶点/圆角/基线是 per-instance 的 */
  inline?: boolean;
  /** 实例类型，默认 File；静态文本用 CustomSvg 才能编辑期实时预览文字 */
  itemType?: "File" | "CustomSvg";
  /** CustomSvg 的全局组件标签（dist 的 ComponentImport 闭合注册表里已有） */
  tag?: string;
  /** 覆盖 prop-schema 的默认值（快照时生效） */
  propDefaults?: Record<string, unknown>;
  texts?: LibraryText[];
}

export const SCADA_ICON_VIEWBOX = 100;

/** 图片图元的组件名（编辑期渲染、转换器分派都靠它） */
export const IMAGE_NAME = "scada-image";

export const SCADA_LIBRARY: ScadaComponent[] = [
  // ======== 标准对象（7 个）：插在复合图元前，属性由 prop-schema 生成 ========
  {
    name: "scada-line",
    slug: "line",
    title: "直线",
    titleKey: "scada.libLine",
    schema: true,
    inline: true,
    // symbol 只画默认对角线（tl-br），颜色靠 <use> 继承；diag 的其余三档只在保存后的 SVG 体现
    body: `<line x1="0" y1="0" x2="100" y2="100"/>`,
    preview: `<line x1="8" y1="8" x2="92" y2="92" stroke="currentColor" stroke-width="3" stroke-linecap="round"/>`,
    props: {},
    propDefaults: { strokeWidth: 2 }
  },
  {
    name: "scada-polyline",
    slug: "polyline",
    title: "折线",
    titleKey: "scada.libPolyline",
    schema: true,
    inline: true,
    body: `<polyline points="0,80 40,20 80,60 100,0"/>`,
    preview: `<polyline points="8,78 40,24 78,60 92,10" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round"/>`,
    props: {},
    propDefaults: {
      fill: "none",
      strokeWidth: 2,
      points: [
        [0, 80],
        [40, 20],
        [80, 60],
        [100, 0]
      ]
    }
  },
  {
    name: "scada-polygon",
    slug: "polygon",
    title: "多边形",
    titleKey: "scada.libPolygon",
    schema: true,
    inline: true,
    body: `<polygon points="0,20 100,20 50,100"/>`,
    props: {},
    propDefaults: {
      points: [
        [0, 20],
        [100, 20],
        [50, 100]
      ]
    }
  },
  {
    name: "scada-rect",
    slug: "rect",
    title: "矩形",
    titleKey: "scada.libRect",
    schema: true,
    inline: true,
    // 圆角在编辑态由编辑器画原生 <rect rx>（与导出同一份形状），symbol 只是兜底
    body: `<rect width="100" height="100"/>`,
    props: {}
  },
  {
    name: "scada-circle",
    slug: "circle",
    title: "圆",
    titleKey: "scada.libCircle",
    schema: true,
    inline: true,
    body: `<circle cx="50" cy="50" r="50"/>`,
    props: {}
  },
  {
    name: "scada-ellipse",
    slug: "ellipse",
    title: "椭圆",
    titleKey: "scada.libEllipse",
    schema: true,
    inline: true,
    body: `<ellipse cx="50" cy="50" rx="50" ry="50"/>`,
    props: {}
  },
  {
    name: "scada-text",
    slug: "text",
    title: "静态文本",
    titleKey: "scada.libText",
    schema: true,
    inline: true,
    // 内置 custom-svg-text 只读 text/fontSize/fill（fontFamily 已废弃，用浏览器默认字体），
    // 但编辑期能实时看到文字；bold/italic/对齐等只影响保存后的 SVG（设计文档 §7.3 已把这个取舍写死）
    itemType: "CustomSvg",
    tag: "custom-svg-text",
    body: `<text x="50" y="55" font-size="16">文本</text>`,
    props: {},
    // 默认无描边；线宽先给 3，配描边色时第一次就能看出立体感（1px 太细，看着像换了字色）
    propDefaults: { stroke: "none", fill: "#303133", fontSize: 16, strokeWidth: 3 }
  },
  {
    name: IMAGE_NAME,
    slug: "image",
    title: "图片",
    titleKey: "scada.libImage",
    schema: true,
    inline: true,
    // 图片本体是 per-instance 的 data URL（props.src），塞不进共享 symbol；
    // symbol 只做空图占位，选过图后编辑期与导出都画原生 <image>
    // （dist 的 scadaInlineMarkup + 转换器的 inline 分支）。
    body: `<rect x="10" y="18" width="80" height="64" rx="6" fill="#f5f7fa" stroke="#c0c4cc" stroke-width="2"/>
<circle cx="34" cy="40" r="6" fill="#c0c4cc"/>
<path d="M18 72 L40 50 L54 64 L66 54 L82 70" fill="none" stroke="#c0c4cc" stroke-width="3" stroke-linejoin="round"/>`,
    preview: `<rect x="10" y="18" width="80" height="64" rx="6" fill="none" stroke="currentColor" stroke-width="4"/>
<circle cx="34" cy="40" r="6" fill="currentColor"/>
<path d="M18 72 L40 50 L54 64 L66 54 L82 70" fill="none" stroke="currentColor" stroke-width="4" stroke-linejoin="round"/>`,
    props: {}
  },

  // ======== 复合图元（4 个，保持不变：已发布画面的 symbol id 不能改） ========
  {
    name: "scada-valve",
    slug: "valve",
    title: "阀门",
    titleKey: "scada.libValve",
    // 阀体（两个对顶三角）留空 fill：开=绿、关=红全靠 styleMapping 刷在组上
    body: `<path d="M14 22 L50 50 L14 78 Z"/><path d="M86 22 L50 50 L86 78 Z"/>
<rect x="46" y="46" width="8" height="8" fill="#606266"/>
<path d="M50 46 V18" stroke="#606266" stroke-width="5" fill="none"/>
<path d="M34 18 H66" stroke="#303133" stroke-width="7" stroke-linecap="round" fill="none"/>`,
    props: {
      fill: { title: "阀体颜色", type: "Color", val: "#909399" },
      stroke: { title: "描边", type: "Color", val: "none" },
      opacity: { title: "透明度", type: "InputNumber", val: 0 }
    }
  },
  {
    name: "scada-lamp",
    slug: "lamp",
    title: "指示灯",
    titleKey: "scada.libLamp",
    body: `<circle cx="50" cy="50" r="34" fill="none" stroke="#303133" stroke-width="4"/>
<circle cx="50" cy="50" r="27"/>
<circle cx="41" cy="41" r="7" fill="#ffffff" opacity="0.45"/>`,
    props: {
      fill: { title: "灯色", type: "Color", val: "#67c23a" },
      opacity: { title: "透明度", type: "InputNumber", val: 0 }
    },
    texts: [{ role: "label", x: 50, y: 94, size: 13, fill: "#303133", content: "" }]
  },
  {
    name: "scada-pipe",
    slug: "pipe",
    title: "管道",
    titleKey: "scada.libPipe",
    // 流体面留空 fill；外框写死，运行时只刷流体颜色表达通/断
    body: `<rect x="4" y="34" width="92" height="32" rx="6" fill="#303133"/>
<rect x="9" y="39" width="82" height="22" rx="4"/>
<path d="M26 50 H40 M50 50 H64" stroke="#ffffff" stroke-width="4" stroke-linecap="round" opacity="0.7" fill="none"/>`,
    props: {
      fill: { title: "介质色", type: "Color", val: "#409eff" },
      opacity: { title: "透明度", type: "InputNumber", val: 0 }
    }
  },
  {
    name: "scada-button",
    slug: "button",
    title: "按钮",
    titleKey: "scada.libButton",
    body: `<rect x="8" y="28" width="84" height="44" rx="8"/>
<rect x="8" y="28" width="84" height="14" rx="8" fill="#ffffff" opacity="0.22"/>`,
    props: {
      fill: { title: "底色", type: "Color", val: "#409eff" },
      opacity: { title: "透明度", type: "InputNumber", val: 0 }
    },
    texts: [{ role: "label", x: 50, y: 56, size: 16, fill: "#ffffff", content: "启动" }]
  }
];

/** 编辑器注入 symbol 的容器 id（dist 实测：模块初始化时写一次 innerHTML，之后追加安全） */
const ICON_HOST_ID = "__webtopo__svgedit__icons__dom__";

function symbolMarkup(c: ScadaComponent): string {
  return `<symbol viewBox="0 0 ${SCADA_ICON_VIEWBOX} ${SCADA_ICON_VIEWBOX}" id="svg-${c.name}">${c.body}</symbol>`;
}

/**
 * 把自研组件注册给编辑器：只要 <symbol> 在文档里，<use xlink:href="#svg-name"> 就能画出来。
 * 找不到容器（编辑器还没挂载）就返回 false，调用方在挂载完成后重试一次即可，不必轮询。
 */
export function injectEditorSymbols(): boolean {
  const host = document.getElementById(ICON_HOST_ID);
  if (!host) return false;
  const missing = SCADA_LIBRARY.filter(c => !host.querySelector(`#svg-${c.name}`));
  if (!missing.length) return true;
  // 用 insertAdjacentHTML 而不是重建 innerHTML：容器里是官方组件，覆盖掉就把左侧面板弄坏了
  host.insertAdjacentHTML("beforeend", missing.map(symbolMarkup).join(""));
  return true;
}

/** 转换器写进 screen.svg 的 defs：运行时不加载编辑器，图元定义必须自带 */
export function libraryDefs(): string {
  return `<defs>${SCADA_LIBRARY.map(symbolMarkup).join("")}</defs>`;
}

/** 图元库里静态文本的名字 */
export const TEXT_NAME = "scada-text";

/** 是否图片图元：属性面板的图片选择区、转换器告警都按它判断 */
export function isImageItem(item?: { name?: string } | null): boolean {
  return !!item && item.name === IMAGE_NAME;
}

/** webtopo 自带文本组件的名字（name 与 tag 都是它） */
export const CUSTOM_SVG_TEXT = "custom-svg-text";

/**
 * 是否静态文本图元。文本有两种来源：图元库拖出来的实例 name 是 scada-text；
 * 自带组件面板拖出来、或早期保存的画面，name/tag 会是 custom-svg-text。
 * 漏判会让文本落到 <use> + scale 分支，拖长宽时字形被拉伸。
 */
export function isTextItem(item?: { name?: string; tag?: string } | null): boolean {
  return (
    !!item &&
    (item.name === TEXT_NAME || item.name === CUSTOM_SVG_TEXT || item.tag === CUSTOM_SVG_TEXT)
  );
}

export function componentOf(name?: string): ScadaComponent | undefined {
  // custom-svg-text 是 webtopo 自带文本组件的叫法，和图元库的 scada-text 是同一个东西
  return SCADA_LIBRARY.find(c => c.name === (name === CUSTOM_SVG_TEXT ? TEXT_NAME : name));
}

/**
 * 编辑器渲染时必读的交互开关，缺 config 会让画布整块不重绘（P0 实测结论 4）。
 * have_anchor=false：选中框四条边中点的锚点圆点（拉连线用）关掉，那 4 个位置
 * 留给缩放控制点——上游这两个手柄在同一位置，锚点渲染在后、会抢走鼠标事件。
 * 本平台不画“图元到图元”的连线，图元之间的关系走数据绑定。
 */
const ITEM_CONFIG = { can_zoom: true, have_anchor: false, actual_rect: true };

const ZERO_POINT = { x: 0, y: 0 };

function zeroCoordinates(): WebtopoDoneJsonItem["point_coordinate"] {
  return {
    tl: { ...ZERO_POINT },
    tc: { ...ZERO_POINT },
    tr: { ...ZERO_POINT },
    l: { ...ZERO_POINT },
    r: { ...ZERO_POINT },
    bl: { ...ZERO_POINT },
    bc: { ...ZERO_POINT },
    br: { ...ZERO_POINT }
  };
}

/**
 * 复合图元的静态属性快照 + 画面默认值。
 * 只覆盖图元本来就有键（fill/stroke），外加通用的 perm —— 不能把 geoW/geoH
 * 这类不属于 props 的默认值塞进面板。
 */
function staticPropsOf(
  c: ScadaComponent,
  screenDefaults: Record<string, unknown>,
  t: (key: string) => string
): Record<string, WebtopoPropItem> {
  const base = JSON.parse(JSON.stringify(c.props ?? {})) as Record<string, WebtopoPropItem>;
  // 和标准对象同名的通用样式项（opacity）统一走 schema 的标题，两种图元的叫法才一致
  if (base.opacity) base.opacity.title = t("scada.prop.opacity");
  for (const [key, val] of Object.entries(screenDefaults)) {
    if (key === "perm") {
      base.perm = { title: t("scada.prop.perm"), type: "Input", val: String(val ?? "") } as WebtopoPropItem;
    } else if (base[key]) {
      base[key].val = val;
    }
  }
  return base;
}

/**
 * 图元默认属性：标准对象走 prop-schema，复合图元走静态声明 + 画面默认值。
 * 建实例与「恢复默认」共用，避免两边算出不同的结果。
 */
export function defaultPropsOf(
  c: ScadaComponent,
  screenDefaults: Record<string, unknown> = {},
  t: (key: string) => string = key => key
): Record<string, WebtopoPropItem> {
  return c.schema
    ? buildProps(c.name, { ...(c.propDefaults ?? {}), ...screenDefaults }, t)
    : staticPropsOf(c, screenDefaults, t);
}

/**
 * 造一个可直接交给 setGraphNodeJson 追加的实例。
 * 字段逐字照抄 dist 里左侧面板 dropEvent 的构造（2154968 附近）：几何骨架先写，
 * 再展开组件定义，actual_bound 全 0 没关系——store 的 setDoneJson 会在 nextTick
 * 跑一次 getBBox 回填。props 深拷一份，否则调色板默认值会被用户在右侧面板改脏。
 *
 * 标准对象在这里完成三次继承的快照（引擎默认 → 图元覆盖），之后库里改默认值
 * 不影响已存画面；t 用来把属性标题/占位文案落到创建时的界面语言。
 *
 * naming 由调色板按「同画面已有 uid/名称」算好传进来（见 naming.ts）：
 * uid 是 {slug}-{序号}，名称是 {中文类型}-{序号}，两者都保证画面内不重复。
 * 不传就退回随机 id + 纯类型名，只给一次性脚本/测试用。
 */
export function newInstance(
  c: ScadaComponent,
  x: number,
  y: number,
  t: (key: string) => string = key => key,
  screenDefaults: Record<string, unknown> = {},
  naming?: { id: string; title: string }
): WebtopoDoneJsonItem {
  const item: WebtopoDoneJsonItem = {
    id: naming?.id ?? instanceId(c.name),
    x,
    y,
    client: { x, y },
    scale_x: 1,
    scale_y: 1,
    rotate: 0,
    // 图元盒子是 <use width=100 height=100> 引用 viewBox="0 0 100 100" 的 symbol，
    // 包围盒恒为 100×100，直接写死。上游本想 nextTick 用 getBBox 回填，但它靠
    // querySelector('#'+id)，id 带中文/特殊字符时会抛错，actual_bound 留在全 0 ——
    // 这样 JSON 里没有宽高，缩放还会拿 0 当除数。
    actual_bound: { x: 0, y: 0, width: SCADA_ICON_VIEWBOX, height: SCADA_ICON_VIEWBOX },
    point_coordinate: zeroCoordinates(),
    name: c.name,
    title: naming?.title ?? t(c.titleKey),
    type: c.itemType ?? "File",
    display: true,
    config: { ...ITEM_CONFIG },
    props: defaultPropsOf(c, screenDefaults, t),
    common_animations: { val: "", delay: "delay-0s", speed: "slow", repeat: "infinite" }
  };
  // CustomSvg 的渲染靠 resolveDynamicComponent(item.tag)，缺了 tag 就是一张空白
  if (c.tag) item.tag = c.tag;
  return item;
}
