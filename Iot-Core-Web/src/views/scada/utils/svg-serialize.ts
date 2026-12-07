/**
 * 画面 SVG 的序列化与解析（纯 DOM API，不依赖 svg.js）。
 *
 * 原则：存进数据库的 `svg_xml` 是一份**干净的标准 SVG**——
 * 没有编辑器辅助层、没有选中框、没有事件监听残留。这样：
 *   · 运行页可以直接 innerHTML 注入或用 DOMParser 解析，不需要 svg.js；
 *   · 编辑器下次打开时，重新挂载辅助层即可，不会出现"辅助层被存进文件"的脏数据。
 *
 * 辅助层约定：任何不想被导出的节点都打上 `data-helper` 属性（推荐再加 scada-helper 类）。
 */
import type { ElementType, StageConfig } from "../types/view-config";

/** 图元 id 前缀：只有带这个前缀的元素才允许被绑定 */
export const ELEMENT_ID_PREFIX = "elem_";

/** 辅助节点标记属性：导出时整棵子树移除 */
export const HELPER_ATTR = "data-helper";

/** 辅助节点类名（与 HELPER_ATTR 二选一，命中即移除） */
export const HELPER_CLASS = "scada-helper";

/** 图元标题属性（可选，仅编辑器展示用，不影响渲染） */
export const TITLE_ATTR = "data-title";

/** SVG / xlink 命名空间：序列化时补齐根标签声明用 */
const SVG_NS = "http://www.w3.org/2000/svg";
const XLINK_NS = "http://www.w3.org/1999/xlink";

/** 参与序列化清理的辅助选择器（含 svg.select.js 自己产生的手柄） */
const HELPER_SELECTORS = [
  `[${HELPER_ATTR}]`,
  `.${HELPER_CLASS}`,
  ".svg_select_points",
  ".svg_select_boundingRect",
  ".svg_select_handle"
];

/** 可直接从标签名得到的图元类型 */
const TYPE_BY_TAG: Record<string, ElementType> = {
  rect: "rect",
  circle: "circle",
  ellipse: "ellipse",
  line: "line",
  polyline: "polyline",
  polygon: "polygon",
  path: "path",
  text: "text",
  image: "image",
  g: "group"
};

/** 生成 `elem_xxxxxxxx` 形式的元素 id（绑定 JSON 的 key 与之一一对应） */
export function createElementId(): string {
  const cryptoObj = typeof crypto !== "undefined" ? crypto : undefined;
  let body = "";
  if (cryptoObj?.getRandomValues) {
    const buf = new Uint8Array(8);
    cryptoObj.getRandomValues(buf);
    body = Array.from(buf, b => b.toString(16).padStart(2, "0")).join("");
  } else {
    body = `${Date.now().toString(16)}${Math.random().toString(16).slice(2, 10)}`;
  }
  return `${ELEMENT_ID_PREFIX}${body}`;
}

/** 是否是可绑定图元 id */
export function isElementId(id: string | null | undefined): boolean {
  return !!id && id.startsWith(ELEMENT_ID_PREFIX);
}

/** 标签名 → 图元类型；不认识的返回 null（defs/linearGradient/tspan 等） */
export function elementType(el: Element): ElementType | null {
  return TYPE_BY_TAG[el.tagName?.toLowerCase()] ?? null;
}

/** 是否辅助节点（自身或任一祖先带 data-helper / scada-helper） */
export function isHelper(node: Element | null): boolean {
  let cur: Element | null = node;
  while (cur) {
    if (cur.hasAttribute?.(HELPER_ATTR)) return true;
    if (cur.classList?.contains(HELPER_CLASS)) return true;
    cur = cur.parentElement;
  }
  return false;
}

/** 遍历出所有可绑定图元（带 id 且非辅助节点） */
export function collectElements(root: ParentNode): Array<{ id: string; type: ElementType; el: Element }> {
  const out: Array<{ id: string; type: ElementType; el: Element }> = [];
  const all = root.querySelectorAll("*");
  all.forEach(el => {
    const id = el.getAttribute("id");
    if (!isElementId(id)) return;
    const type = elementType(el);
    if (!type) return;
    if (isHelper(el)) return;
    out.push({ id: id as string, type, el });
  });
  return out;
}

/** 只取 id 清单（校验绑定、比对删除用） */
export function collectElementIds(root: ParentNode): string[] {
  return collectElements(root).map(e => e.id);
}

/** 元素的显示标题：优先 data-title，其次 id 尾号 */
export function elementTitle(el: Element): string {
  const title = el.getAttribute(TITLE_ATTR);
  if (title) return title;
  const name = el.getAttribute("id") ?? "";
  return name ? name.slice(0, 12) : "未命名图元";
}

/** 解析 SVG 文本；失败返回 null（脏数据不进画布） */
export function parseSvg(raw: string): SVGSVGElement | null {
  const text = (raw ?? "").trim();
  if (!text) return null;
  const doc = new DOMParser().parseFromString(text, "image/svg+xml");
  if (doc.querySelector("parsererror")) return null;
  const root = doc.documentElement;
  if (!root || root.tagName.toLowerCase() !== "svg") return null;
  return root as unknown as SVGSVGElement;
}

/** 只有一份 XML 时快速拿 id 清单（不挂到 DOM） */
export function elementIdsOf(raw: string): string[] {
  const svg = parseSvg(raw);
  return svg ? collectElementIds(svg) : [];
}

/** 新建画面用的空 SVG 文本：只留根标签与 viewBox */
export function buildEmptySvgXml(stage: StageConfig): string {
  return [
    `<svg xmlns="${SVG_NS}" xmlns:xlink="${XLINK_NS}"`,
    ` width="${stage.width}" height="${stage.height}"`,
    ` viewBox="0 0 ${stage.width} ${stage.height}">`,
    `<rect id="${ELEMENT_ID_PREFIX}bg" data-title="背景" x="0" y="0"`,
    ` width="${stage.width}" height="${stage.height}" fill="${stage.bgColor}"/>`,
    `</svg>`
  ].join("");
}

/** 写入标题属性（空标题则删除） */
export function setElementTitle(el: Element, title: string): void {
  if (title) el.setAttribute(TITLE_ATTR, title);
  else el.removeAttribute(TITLE_ATTR);
}

/** 序列化选项：可覆盖根尺寸、可选缩进 */
export interface SerializeOptions {
  /** 覆盖根标签尺寸（画布改了大小而 svg.js 实例未重建时用） */
  stage?: StageConfig;
  /** 输出缩进美化，便于人工排查与 diff；默认压缩 */
  pretty?: boolean;
}

/**
 * 把 <text> 内 tspan 的定位属性归并到外层，让文字位置只由 <text x/y> 决定。
 *
 * svg.js 的 Text.rebuild() 会执行 `tspan.attr("x", text.attr("x"))`，把外层 x 抄成
 * tspan 的固定 x；而 tspan 的 x/y 优先级高于外层 <text>。一旦被写死，拖拽改外层 x
 * 就看不到任何效果（表现为「文字只能上下动、不能左右拖」）。
 *
 * 处理方式：先把 tspan 上合法的 x/y 提升到外层（tspan 才是浏览器实际渲染的位置，
 * 这样清掉后文字不会跳位置），再删掉 tspan 的 x/y；dx/dy 是相对偏移（行距），保留。
 * 编辑器只支持单行文本，多行内容的行间距语义另见 GUIDE 已知边界。
 */
export function relaxTextAnchors(root: ParentNode): void {
  const numeric = /^-?\d+(\.\d+)?$/;
  root.querySelectorAll("text").forEach(text => {
    const spans = Array.from(text.querySelectorAll("tspan"));
    if (!spans.length) return;
    for (const name of ["x", "y"] as const) {
      const value = spans
        .map(span => span.getAttribute(name))
        .find(item => !!item && numeric.test(item));
      if (value) text.setAttribute(name, value);
    }
    for (const span of spans) {
      span.removeAttribute("x");
      span.removeAttribute("y");
    }
  });
}

/**
 * 把画布根节点序列化成入库用的 svg_xml。
 *
 * 会做四件事：克隆（不动现场）、删辅助节点、规整根标签、序列化。
 */
export function serializeSvg(root: SVGSVGElement | Element, options: SerializeOptions = {}): string {
  const clone = root.cloneNode(true) as Element;
  // tspan 上的 x/y/dx 会覆盖外层 <text>，入库前统一清掉，避免下次加载后拖不动文字
  relaxTextAnchors(clone);

  for (const sel of HELPER_SELECTORS) {
    clone.querySelectorAll(sel).forEach(node => node.remove());
  }
  clone.querySelectorAll(`[${HELPER_ATTR}]`).forEach(node => node.remove());

  // 根标签兜底：xmlns 必须显式写上，否则单独打开文件会解析失败
  if (!clone.getAttribute("xmlns")) clone.setAttribute("xmlns", SVG_NS);
  if (clone.querySelector("image[*|href]") && !clone.getAttribute("xmlns:xlink")) {
    clone.setAttribute("xmlns:xlink", XLINK_NS);
  }

  const stage = options.stage;
  if (stage) {
    clone.setAttribute("width", String(stage.width));
    clone.setAttribute("height", String(stage.height));
    clone.setAttribute("viewBox", `0 0 ${stage.width} ${stage.height}`);
  }

  const text = new XMLSerializer().serializeToString(clone);
  return options.pretty ? prettySvg(text) : text;
}

/** 极简缩进美化：只在标签之间换行，不动文本内容 */
export function prettySvg(text: string): string {
  let depth = 0;
  return text
    .replace(/>\s*</g, "><")
    .replace(/(<[^>]+>)/g, tag => {
      if (/^<\//.test(tag)) depth = Math.max(depth - 1, 0);
      const line = `${"  ".repeat(depth)}${tag}`;
      const selfClosing = /\/>$/.test(tag);
      const isTextLike = /^<(text|tspan)\b/.test(tag);
      if (!selfClosing && !/^<\//.test(tag) && !/^<\?/.test(tag) && !isTextLike) depth += 1;
      return `\n${line}`;
    })
    .replace(/^\n/, "");
}

/**
 * 把序列化结果再包一层根尺寸（兼容历史数据里根标签缺 viewBox 的情况）。
 * 运行页拿到 svg_xml 后可直接用，不需要再算一遍。
 */
export function normalizeSvgRoot(raw: string, stage: StageConfig): string {
  const svg = parseSvg(raw);
  if (!svg) return raw;
  svg.setAttribute("width", String(stage.width));
  svg.setAttribute("height", String(stage.height));
  if (!svg.getAttribute("viewBox")) svg.setAttribute("viewBox", `0 0 ${stage.width} ${stage.height}`);
  return new XMLSerializer().serializeToString(svg);
}
