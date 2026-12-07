/**
 * 编辑器载荷 → 规范 screen.svg 的转换器。
 *
 * 为什么不直接用编辑器导出的 SVG：它的画布底层是 ZRender，导出拿到的是展平后的图元、
 * id 是 zr 内部编号，规范要求的 <g id="valve-001"> 业务标识拿不回来。所以内容由
 * 「编辑器实例列表 + 自研组件原始 SVG 文本」由本文件重新拼装。
 *
 * 变换公式逐字照抄 dist 的预览渲染（webtopo-svg-edit.es.js 79670~79687），
 * P0 已实测与官方预览逐像素一致（含 30° 旋转 + 1.5 缩放）：
 *   实例外层 g : translate(item.x, item.y)
 *   旋转层 g   : translate(cx, cy) rotate(item.rotate) translate(-cx, -cy)
 *   use 元素   : translate(cx, cy) scale(scale_x, scale_y) translate(-cx, -cy)
 *   其中 cx/cy = actual_bound 的中心；use 自身几何固定 0,0,100,100
 * 画布外层那层 translate(position_center + layout_center) scale(config.scale) 是编辑器的
 * 平移缩放视口，属于编辑态而非设计内容，导出时丢掉；坐标基准改用可设置的设计尺寸
 * （规范 §4.1：viewBox 写死 1920×1080 这类基准值，不随屏幕分辨率变化）。设计坐标与
 * viewBox 同构：原点 (0,0) 就是画布左上角，x 向右、y 向下都是正数，与像素坐标一致，
 * 所以 scada-layer 不再包 translate(W/2, H/2)。
 */
import type { WebtopoDataModel, WebtopoDoneJsonItem } from "webtopo-svg-edit";
import { IMAGE_NAME, SCADA_ICON_VIEWBOX, TEXT_NAME, componentOf, isTextItem, libraryDefs } from "./library";
import { readProp, svgAttrsOf } from "./prop-schema";
import type { CanvasSize } from "./canvas-size";
import { DEFAULT_CANVAS_SIZE, normalizeCanvasSize, readCanvasSize } from "./canvas-size";
import type { BindRule } from "../runtime/bind-types";

export interface ConvertIssue {
  level: "error" | "warn";
  uid: string;
  msg: string;
}

export interface ConvertResult {
  svg: string;
  uids: string[];
  issues: ConvertIssue[];
  /** 实际落进 viewBox 的设计尺寸（不再等于内容包围盒） */
  width: number;
  height: number;
}

/** 仿射矩阵 [a b c d e f]，按 x' = a·x + c·y + e 的 SVG 约定 */
type Mat = [number, number, number, number, number, number];

const DEG = Math.PI / 180;

function mul(m: Mat, n: Mat): Mat {
  return [
    m[0] * n[0] + m[2] * n[1],
    m[1] * n[0] + m[3] * n[1],
    m[0] * n[2] + m[2] * n[3],
    m[1] * n[2] + m[3] * n[3],
    m[0] * n[4] + m[2] * n[5] + m[4],
    m[1] * n[4] + m[3] * n[5] + m[5]
  ];
}

function translate(x: number, y: number): Mat {
  return [1, 0, 0, 1, x, y];
}

function scale(x: number, y: number): Mat {
  return [x, 0, 0, y, 0, 0];
}

function rotate(deg: number): Mat {
  const r = (deg || 0) * DEG;
  return [Math.cos(r), Math.sin(r), -Math.sin(r), Math.cos(r), 0, 0];
}

function apply(m: Mat, x: number, y: number): [number, number] {
  return [m[0] * x + m[2] * y + m[4], m[1] * x + m[3] * y + m[5]];
}

function num(v: unknown, def = 0): number {
  const n = typeof v === "number" ? v : Number(v);
  return Number.isFinite(n) ? n : def;
}

/** 属性值里可能有用户输入的引号，转义后再拼字符串，否则一个引号就能改写结构 */
function attr(value: unknown): string {
  return String(value ?? "")
    .replace(/&/g, "&amp;")
    .replace(/"/g, "&quot;")
    .replace(/</g, "&lt;");
}

/** id 要同时当 SVG 标识与规则里的 uid 用，只留安全字符且不以数字开头 */
function safeId(raw: unknown, fallback: string): string {
  let s = String(raw ?? "").trim();
  s = s.replace(/[^A-Za-z0-9_-]/g, "-");
  if (!s || /^\d/.test(s)) s = s ? `n-${s}` : fallback;
  return s;
}

/**
 * 实例 id 落到规范 SVG 后叫什么。规则面板列 uid 候选时必须用它，
 * 否则面板里显示原 id、SVG 里是归一化后的 id，规则会整片判成"ID 断链"。
 */
export function toSpecUid(raw: unknown, fallback = "node"): string {
  return safeId(raw, fallback);
}

interface Box {
  minX: number;
  minY: number;
  maxX: number;
  maxY: number;
}

function grow(box: Box, m: Mat, w: number, h: number): void {
  growAt(box, m, 0, 0, w, h);
}

/** 局部坐标不是从 0,0 起时用这个（静态文本的 bbox 就是偏心的） */
function growAt(box: Box, m: Mat, x: number, y: number, w: number, h: number): void {
  for (const [px, py] of [
    [x, y],
    [x + w, y],
    [x + w, y + h],
    [x, y + h]
  ]) {
    const [ax, ay] = apply(m, px, py);
    box.minX = Math.min(box.minX, ax);
    box.minY = Math.min(box.minY, ay);
    box.maxX = Math.max(box.maxX, ax);
    box.maxY = Math.max(box.maxY, ay);
  }
}

interface Transforms {
  /** 实例外层：只平移到画布位置 */
  pos: string;
  /** 旋转层：绕 actual_bound 中心 */
  rot: string;
  /** 内容层：与 use 同款缩放，符号坐标系（0..100）内的东西都挂在它下面 */
  inner: string;
  /** 三层合成矩阵，仅用来算包围盒 */
  composed: Mat;
}

/** 实例的三层变换：外层平移 · 绕中心旋转 · 绕中心缩放，与渲染端逐项同构 */
function itemTransforms(item: WebtopoDoneJsonItem): Transforms {
  const ab = item.actual_bound ?? { x: 0, y: 0, width: SCADA_ICON_VIEWBOX, height: SCADA_ICON_VIEWBOX };
  const cx = num(ab.x) + num(ab.width) / 2;
  const cy = num(ab.y) + num(ab.height) / 2;
  const sx = num(item.scale_x, 1) || 1;
  const sy = num(item.scale_y, 1) || 1;

  let composed = translate(num(item.x), num(item.y));
  composed = mul(composed, translate(cx, cy));
  composed = mul(composed, rotate(num(item.rotate)));
  composed = mul(composed, translate(-cx, -cy));
  composed = mul(composed, translate(cx, cy));
  composed = mul(composed, scale(sx, sy));
  composed = mul(composed, translate(-cx, -cy));

  const f = (n: number) => Number(n.toFixed(3));
  return {
    pos: `translate(${f(num(item.x))},${f(num(item.y))})`,
    rot: `translate(${f(cx)},${f(cy)}) rotate(${f(num(item.rotate))}) translate(${f(-cx)},${f(-cy)})`,
    inner: `translate(${f(cx)},${f(cy)}) scale(${f(sx)},${f(sy)}) translate(${f(-cx)},${f(-cy)})`,
    composed
  };
}

/**
 * props → SVG 属性。语义键（lineType/bold/…）在这里展开，旧图元的透传键原样保留。
 * 只挂在实例 <g> 上：颜色/字体/线宽都是可继承属性，子元素不再重复一份，
 * 运行时 styleMapping 往同一个 <g> 上刷值就能覆盖。
 */
function propAttrs(item: WebtopoDoneJsonItem): string {
  return svgAttrsOf(item.props)
    .map(([key, value]) => ` ${key}="${attr(value)}"`)
    .join("");
}

/** 实例局部坐标系里的包围盒；编辑器还没量过（全 0）就按 100 盒兜底 */
interface LocalGeo {
  x: number;
  y: number;
  w: number;
  h: number;
}

function localGeo(item: WebtopoDoneJsonItem): LocalGeo {
  const ab = item.actual_bound;
  const w = num(ab?.width, SCADA_ICON_VIEWBOX) || SCADA_ICON_VIEWBOX;
  const h = num(ab?.height, SCADA_ICON_VIEWBOX) || SCADA_ICON_VIEWBOX;
  return { x: num(ab?.x, 0), y: num(ab?.y, 0), w, h };
}

type Pt = [number, number];

/** points 既接受 "0,80 40,20" 字符串，也接受 [[x,y]] / [{x,y}]（JsonEdit 里手改出来的两种写法） */
function parsePoints(raw: unknown): Pt[] | null {
  const out: Pt[] = [];
  const push = (x: unknown, y: unknown) => {
    const nx = Number(x);
    const ny = Number(y);
    if (Number.isFinite(nx) && Number.isFinite(ny)) out.push([nx, ny]);
  };
  if (typeof raw === "string") {
    for (const seg of raw.trim().split(/\s+/)) {
      const [a, b] = seg.split(",");
      if (a !== undefined && b !== undefined) push(a, b);
    }
  } else if (Array.isArray(raw)) {
    for (const p of raw) {
      if (Array.isArray(p)) push(p[0], p[1]);
      else if (p && typeof p === "object") push((p as { x?: unknown }).x, (p as { y?: unknown }).y);
    }
  }
  return out.length >= 2 ? out : null;
}

const f3 = (n: number): number => Number(n.toFixed(3));

/** 顶点是 0..100 的归一化坐标，映射到实例实际包围盒 */
function scalePoints(pts: Pt[], g: LocalGeo): Pt[] {
  return pts.map(([x, y]) => [g.x + (x / 100) * g.w, g.y + (y / 100) * g.h]);
}

const DEFAULT_POLYLINE: Pt[] = [
  [0, 80],
  [40, 20],
  [80, 60],
  [100, 0]
];
const DEFAULT_POLYGON: Pt[] = [
  [0, 20],
  [100, 20],
  [50, 100]
];

/**
 * 标准对象的原生元素。为什么不用 <use>：line/polyline/polygon 的顶点是 per-instance 的，
 * rect 的圆角、text 的基线/对齐也塞不进共享 symbol。
 */
function inlineMarkup(item: WebtopoDoneJsonItem, name: string, g: LocalGeo): string | null {
  switch (name) {
    case "scada-line": {
      const diag = readProp<string>(item.props, "diag", "tl-br");
      const corners: Record<string, Pt[]> = {
        "tl-br": [
          [g.x, g.y],
          [g.x + g.w, g.y + g.h]
        ],
        "tr-bl": [
          [g.x + g.w, g.y],
          [g.x, g.y + g.h]
        ],
        "bl-tr": [
          [g.x, g.y + g.h],
          [g.x + g.w, g.y]
        ],
        "br-tl": [
          [g.x + g.w, g.y + g.h],
          [g.x, g.y]
        ]
      };
      const [[x1, y1], [x2, y2]] = corners[diag] ?? corners["tl-br"];
      return `<line x1="${f3(x1)}" y1="${f3(y1)}" x2="${f3(x2)}" y2="${f3(y2)}"/>`;
    }
    case "scada-polyline":
    case "scada-polygon": {
      const pts = parsePoints(item.props?.points?.val) ?? (name === "scada-polyline" ? DEFAULT_POLYLINE : DEFAULT_POLYGON);
      const data = scalePoints(pts, g)
        .map(([x, y]) => `${f3(x)},${f3(y)}`)
        .join(" ");
      return name === "scada-polyline" ? `<polyline points="${data}"/>` : `<polygon points="${data}"/>`;
    }
    case "scada-rect": {
      const rx = num(readProp(item.props, "rx", 0), 0);
      const round = rx > 0 ? ` rx="${f3(rx)}"` : "";
      return `<rect x="${f3(g.x)}" y="${f3(g.y)}" width="${f3(g.w)}" height="${f3(g.h)}"${round}/>`;
    }
    case "scada-circle":
      return `<circle cx="${f3(g.x + g.w / 2)}" cy="${f3(g.y + g.h / 2)}" r="${f3(Math.min(g.w, g.h) / 2)}"/>`;
    case "scada-ellipse":
      return `<ellipse cx="${f3(g.x + g.w / 2)}" cy="${f3(g.y + g.h / 2)}" rx="${f3(g.w / 2)}" ry="${f3(g.h / 2)}"/>`;
    case "scada-image": {
      const src = String(item.props?.src?.val ?? "");
      if (!src) return null;
      // 图片地址是 data URL（也可能是外链）：走通用转义，引号/尖括号不能打断结构。
      // stretch 铺满控制框；meet 按原比例居中留白
      const fit = readProp<string>(item.props, "fit", "stretch");
      const par = fit === "meet" ? " preserveAspectRatio=\"xMidYMid meet\"" : " preserveAspectRatio=\"none\"";
      const href = attr(src);
      return (
        `<image x="${f3(g.x)}" y="${f3(g.y)}" width="${f3(g.w)}" height="${f3(g.h)}"${par}` +
        ` href="${href}" xlink:href="${href}"></image>`
      );
    }
    default:
      return null;
  }
}

/**
 * 静态文本：字号锁定不随缩放变化，只有位置按缩放后的 bbox 锚点走——
 * 拉大/拉宽框只是框变大，字的大小和字形始终保持在属性面板里设的值。
 * 编辑器渲染（scadaTextMarkup）用的是同一套公式，两边必须一起改。
 * 不给 y 写死 55：那个常量是内置 custom-svg-text 的渲染位置，换到运行时会偏。
 */
function textMarkup(item: WebtopoDoneJsonItem, uid: string, g: LocalGeo): string {
  const content = String(item.props?.text?.val ?? "");
  const ax = readProp<string>(item.props, "alignX", "middle");
  const ay = readProp<string>(item.props, "alignY", "central");
  const sx = Math.abs(num(item.scale_x, 1)) || 1;
  const sy = Math.abs(num(item.scale_y, 1)) || 1;
  // 编辑器绕 bbox 中心缩放：p' = c + s·(p - c)，锚点照这个映射才和画布上对齐
  const cx = g.x + g.w / 2;
  const cy = g.y + g.h / 2;
  const mapX = (p: number): number => cx + (p - cx) * sx;
  const mapY = (p: number): number => cy + (p - cy) * sy;
  const x = ax === "start" ? mapX(g.x) : ax === "end" ? mapX(g.x + g.w) : mapX(cx);
  const anchor = ax === "start" ? "start" : ax === "end" ? "end" : "middle";
  // 字号锁定：缩放只改框和锚点，字的大小/字体样式永远保持属性面板里填的值
  const size = num(readProp(item.props, "fontSize", 16), 16);
  // 垂直对齐自己算基线（dominant-baseline 从父级继承在 Chrome 上不可靠）：
  // 基线距字顶约 0.85em、距字底约 0.15em，居中时下移 0.36em
  const y =
    ay === "hanging" ? mapY(g.y) + size * 0.85 : ay === "auto" ? mapY(g.y + g.h) - size * 0.15 : mapY(cy) + size * 0.36;
  // paint-order=stroke：先描边再填字，边框色只往字形外侧扩，字身保持填充色。
  // 不写的话 1px 描边会吃进笔画里，看起来就像“文字颜色变成了边框色”。
  return `<text id="${attr(`${uid}-text`)}" x="${f3(x)}" y="${f3(y)}" text-anchor="${anchor}" font-size="${f3(size)}" paint-order="stroke" stroke-linejoin="round">${attr(content)}</text>`;
}

function textNode(uid: string, role: string, t: { x: number; y: number; size: number; fill: string }, content: string): string {
  return (
    `<text id="${attr(`${uid}-${role}`)}" x="${t.x}" y="${t.y}" font-size="${t.size}" ` +
    `fill="${attr(t.fill)}" text-anchor="middle" dominant-baseline="middle">${attr(content)}</text>`
  );
}

/**
 * 生成规范 SVG。
 * rules 用于给"配了文本映射、但组件本身没声明文本"的实例补一个 <text> 载体：
 * 运行时按 node.querySelector('text') 找落点，缺了它文本映射无处可写。
 * size 是设计尺寸（canvas-size.ts），不传就从工程里的 config.canvas_size 读，都拿不到才用默认值。
 */
export function toSpecSvg(
  model: WebtopoDataModel | null | undefined,
  rules: BindRule[] = [],
  size?: CanvasSize | null
): ConvertResult {
  const issues: ConvertIssue[] = [];
  const items = (model?.done_json ?? []).filter(Boolean);
  const ruleByUid = new Map<string, BindRule>();
  for (const r of rules ?? []) {
    const key = (r?.uid ?? "").trim() || (r?.selector ?? "").trim();
    if (key) ruleByUid.set(key, r);
  }

  const used = new Set<string>();
  const uidOf = (item: WebtopoDoneJsonItem, index: number): string => {
    let id = safeId(item.id, `node-${index + 1}`);
    if (used.has(id)) {
      const base = id;
      let n = 2;
      while (used.has(`${base}-${n}`)) n += 1;
      issues.push({
        level: "warn",
        uid: id,
        msg: `实例 id 重复，已改为 ${base}-${n}，规则里的旧 uid 需要重新指认`
      });
      id = `${base}-${n}`;
    }
    used.add(id);
    return id;
  };

  const box: Box = { minX: Infinity, minY: Infinity, maxX: -Infinity, maxY: -Infinity };
  /** 逐实例的 SVG 片段；带 gid 的会按组收进同一个外层 <g> */
  const entries: Array<{ gid: string; markup: string }> = [];
  const groupOf = (item: WebtopoDoneJsonItem): string => {
    const raw = item.group;
    return typeof raw === "string" ? raw.trim() : "";
  };

  for (const [index, item] of items.entries()) {
    // 隐藏的实例（display=false，含整组隐藏）不导出：运行时的画面里不该出现它
    if (item.display === false) continue;
    const uid = uidOf(item, index);
    const tf = itemTransforms(item);
    const comp = componentOf(item.name);
    const g = localGeo(item);
    if (comp?.inline) growAt(box, tf.composed, g.x, g.y, g.w, g.h);
    else grow(box, tf.composed, SCADA_ICON_VIEWBOX, SCADA_ICON_VIEWBOX);

    const kind = String(item.type ?? "File");
    // 文本有两种叫法（scada-text / custom-svg-text），判定不兼容易导致导出后套上
    // scale 层，运行时字被拉伸
    const isText = isTextItem(item) || comp?.name === TEXT_NAME;
    if (kind !== "File" && !(kind === "CustomSvg" && isText)) {
      // 连线与内嵌 Vue 组件是编辑器运行时画出来的，规范 SVG 里没有对应图元。
      // 宁可留一个空组 + 告警：直接丢掉会让规则面板里的这条规则变成"ID 断链"，更难查。
      issues.push({
        level: "warn",
        uid,
        msg: `实例类型 ${kind} 暂不能导出为静态 SVG，运行时只显示为空白，请改用内置图元`
      });
      entries.push({ gid: groupOf(item), markup: `<g id="${attr(uid)}" transform="${tf.pos}"/>` });
      continue;
    }

    if (!comp) {
      issues.push({ level: "error", uid, msg: `组件 ${item.name} 不在内置图元库内，导出的 SVG 无法自渲染` });
    }
    const texts = comp?.texts ?? [];
    const inner = texts.map(t => textNode(uid, t.role, t, t.content)).join("");
    // 配了文本映射却没有文本节点：补一个挂在实例中心，免得规则写了永远不生效。
    // 静态文本自己就是 <text>，再补一个反而多出一行字。
    const rule = ruleByUid.get(uid);
    const needFallback = !!rule?.textMapping && !texts.length && !isText;
    if (needFallback) {
      issues.push({ level: "warn", uid, msg: "该图元没有文本位，已自动补一个 <text> 承载文本映射" });
    }
    const extra = needFallback ? textNode(uid, "text", { x: 50, y: 50, size: 14, fill: "#303133" }, "") : "";

    // 样式属性写在实例 <g> 上而不是 <use> 上：运行时也是往 <g> 上刷，
    // 挂到 use 会让设计期颜色永远盖不住运行时的 styleMapping
    const open = `<g id="${attr(uid)}" transform="${tf.pos}"${propAttrs(item)}>` +
      `<g transform="${tf.rot}">` +
      `<g transform="${tf.inner}">`;
    const close = `</g></g></g>`;

    // 静态文本：直接输出页面里的那个 <text>，字体属性全在 <g> 上靠继承；
    // 缩放不走 scale 层（会拉伸字形），字号已经按缩放折算进 font-size
    if (isText) {
      entries.push({
        gid: groupOf(item),
        markup:
          `<g id="${attr(uid)}" transform="${tf.pos}"${propAttrs(item)}>` +
          `<g transform="${tf.rot}">` +
          textMarkup(item, uid, g) +
          extra +
          `</g></g>`
      });
      continue;
    }

    // 标准对象：原生元素，顶点/圆角/基线都是 per-instance 的
    if (comp?.inline) {
      const body = inlineMarkup(item, comp.name, g);
      if (!body) {
        issues.push({
          level: "warn",
          uid,
          msg:
            comp.name === IMAGE_NAME
              ? "图片图元还没有选择图片，导出后为空白"
              : `图元 ${comp.name} 缺少内联导出实现`
        });
      }
      entries.push({ gid: groupOf(item), markup: open + (body ?? "") + inner + extra + close });
      continue;
    }

    const ref = `#svg-${attr(item.name ?? "")}`;
    entries.push({
      gid: groupOf(item),
      markup:
        open +
        `<use href="${ref}" xlink:href="${ref}" width="${SCADA_ICON_VIEWBOX}" height="${SCADA_ICON_VIEWBOX}"/>` +
        inner +
        extra +
        close
    });
  }

  const canvas = normalizeCanvasSize(size) ?? readCanvasSize(model) ?? DEFAULT_CANVAS_SIZE;

  /*
   * 组合导出：同组成员包进 <g id="组">，成员自己的绝对变换不动，嵌套不影响渲染。
   * 不连续的成员也收到一起（编辑器允许后夹进别的图元），组内顺序就是画布顺序。
   * 组 id 与图元 uid 同池去重：CSS 的 #id 不能一笔命中两个元素。
   */
  const usedGroups = new Set<string>();
  const emittedGroups = new Set<string>();
  let layer = "";
  for (const e of entries) {
    if (!e.gid) {
      layer += e.markup;
      continue;
    }
    if (emittedGroups.has(e.gid)) continue;
    emittedGroups.add(e.gid);
    let gid = safeId(e.gid, "grp");
    if (used.has(gid) || usedGroups.has(gid)) {
      const base = gid;
      let n = 2;
      while (used.has(`${base}-${n}`) || usedGroups.has(`${base}-${n}`)) n += 1;
      gid = `${base}-${n}`;
    }
    usedGroups.add(gid);
    const members = entries
      .filter(x => x.gid === e.gid)
      .map(x => x.markup)
      .join("");
    layer += `<g id="${attr(gid)}" data-scada-group="1">${members}</g>`;
  }

  if (items.length && Number.isFinite(box.minX)) {
    // viewBox 写死后，超出画布的内容运行时会被裁掉，情同删了个图元，必须当场说
    const overL = Math.round(Math.max(0, -box.minX));
    const overT = Math.round(Math.max(0, -box.minY));
    const overR = Math.round(Math.max(0, box.maxX - canvas.width));
    const overB = Math.round(Math.max(0, box.maxY - canvas.height));
    if (overL || overR || overT || overB) {
      const dirs = [overL && `左 ${overL}`, overR && `右 ${overR}`, overT && `上 ${overT}`, overB && `下 ${overB}`].filter(Boolean);
      issues.push({
        level: "warn",
        uid: "",
        msg: `内容超出画布（${dirs.join(" / ")} px），超出部分运行时会被裁掉；要么把图元拖回画布，要么把画布尺寸改大`
      });
    }
  }

  const svg =
    `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" ` +
    `viewBox="0 0 ${canvas.width} ${canvas.height}" width="${canvas.width}" height="${canvas.height}" ` +
    `data-scada-screen="1">${libraryDefs()}` +
    `<g id="scada-layer">${layer}</g></svg>`;

  return { svg, uids: [...used], issues, width: canvas.width, height: canvas.height };
}

export interface NormalizeResult {
  svg: string;
  uids: string[];
  renamed: number;
}

/**
 * 外部 SVG 导入的 id 归一化（规范 §9.3 的导入通路，也是编辑侧的退路）。
 * 只处理根下一层的分组与图元：再往里就是设计者自己的图层结构，自动改名会打乱它。
 */
export function normalizeImportedSvg(raw: string): NormalizeResult {
  const doc = new DOMParser().parseFromString(raw, "image/svg+xml");
  const root = doc.documentElement;
  if (!root || root.tagName.toLowerCase() !== "svg" || doc.querySelector("parsererror")) {
    throw new Error("导入内容不是合法的 SVG 文档");
  }
  const used = new Set<string>();
  let renamed = 0;
  const uids: string[] = [];

  Array.from(root.children).forEach((el, i) => {
    if (el.nodeType !== 1) return;
    const keep = (el.getAttribute("id") ?? "").trim();
    const safe = safeId(keep, `imported-${i + 1}`);
    if (safe !== keep || !safe) {
      el.setAttribute("id", safe);
      renamed += 1;
    }
    if (used.has(safe)) {
      let n = 2;
      while (used.has(`${safe}-${n}`)) n += 1;
      el.setAttribute("id", `${safe}-${n}`);
      renamed += 1;
      used.add(`${safe}-${n}`);
      uids.push(`${safe}-${n}`);
      return;
    }
    used.add(safe);
    uids.push(safe);
  });

  // 导入的 SVG 常自带 <script>/on* 属性；清洗在运行时做，但入库前先落一份干净的，
  // 免得桶里躺着带脚本的原文，谁都可能有别的读法
  Array.from(root.querySelectorAll("script")).forEach(n => n.remove());
  const serializer = new XMLSerializer();
  return { svg: serializer.serializeToString(root), uids, renamed };
}
