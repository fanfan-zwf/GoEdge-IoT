/**
 * 图元几何计算（纯函数，不碰 DOM、不碰 svg.js）。
 *
 * 编辑器需要三件事：拿到元素包围盒、把元素整体平移、把一组元素对齐/等宽等高/等距分布。
 * 全部实现成「输入属性表 → 输出属性补丁」，调用方只负责把补丁逐个 setAttribute，
 * 这样撤销栈只要记两头的属性快照，不需要理解 SVG DOM 结构。
 *
 * 坐标系是 SVG 原生坐标系：原点在左上角，y 轴向下（v2 第 9 章）。
 *
 * 能力边界：path / text / group 的真实包围盒必须由 DOM 量（getBBox），
 * 这里对它们返回 null，交由编辑器用 svg.js 的 `el.bbox()` 补齐后再回来算补丁。
 */
import type { ElementType } from "../types/view-config";

/** 轴对齐包围盒，单位与 SVG 用户坐标一致 */
export interface Box {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** 属性表：只取需要的键，缺失视为未设置 */
export type AttrMap = Record<string, string | undefined>;

/** 需要写回的属性补丁 */
export type AttrPatch = Record<string, string>;

/** 7 种对齐方式（水平 3 + 垂直 3 + 双向居中） */
export type AlignMode = "left" | "hcenter" | "right" | "top" | "vcenter" | "bottom" | "center";

/** 等宽 / 等高 / 等高等宽（宽高同时向基准元素靠齐） */
export type SizeMode = "equal-width" | "equal-height" | "equal-size";

/** 等距分布方向 */
export type DistributeMode = "horizontal" | "vertical";

/** 参与几何计算的图元快照 */
export interface GeoItem {
  id: string;
  type: ElementType;
  attrs: AttrMap;
}

/** 已量出包围盒的图元（path/text 由 DOM 量完再喂进来） */
export interface GeoRect extends GeoItem {
  box: Box;
}

/** 一个图元的属性补丁 */
export interface PatchResult {
  id: string;
  patch: AttrPatch;
}

/** 纯数字字面量（不带单位），快速判定用；带单位的走下面的前导数字回退 */
const NUM_RE = /^-?\d+(\.\d+)?$/;

/** 读数字属性，非法/缺失返回 fallback（SVG 里 "12px" 也按 12 处理） */
export function num(v: string | undefined | null, fallback = 0): number {
  if (v === undefined || v === null || v === "") return fallback;
  const t = String(v).trim();
  if (NUM_RE.test(t)) return Number(t);
  const lead = /^-?\d+(\.\d+)?/.exec(t);
  return lead ? Number(lead[0]) : fallback;
}

/** 解析 points 属性成扁平坐标数组 [x1,y1,x2,y2,…] */
export function parsePoints(raw: string | undefined): number[] {
  if (!raw) return [];
  return raw
    .trim()
    .split(/[\s,]+/)
    .map(Number)
    .filter(n => Number.isFinite(n));
}

/** 扁平坐标数组还原成 points 字符串，最多保留 2 位小数 */
export function formatPoints(list: number[]): string {
  return list.map(n => trimNum(n)).join(" ");
}

/** 数字转属性字符串：去掉浮点误差尾巴 */
export function trimNum(n: number): string {
  if (!Number.isFinite(n)) return "0";
  return String(Math.round(n * 100) / 100);
}

/**
 * 从属性推断包围盒。返回 null 表示这类图元光看属性算不出来（path/text/group），
 * 调用方改用 DOM 的 getBBox()。
 */
export function bboxOf(type: ElementType, attrs: AttrMap): Box | null {
  switch (type) {
    case "rect":
    case "image": {
      const w = num(attrs.width);
      const h = num(attrs.height);
      return { x: num(attrs.x), y: num(attrs.y), w: Math.max(w, 0), h: Math.max(h, 0) };
    }
    case "circle": {
      const r = Math.max(num(attrs.r), 0);
      const cx = num(attrs.cx);
      const cy = num(attrs.cy);
      return { x: cx - r, y: cy - r, w: r * 2, h: r * 2 };
    }
    case "ellipse": {
      const rx = Math.max(num(attrs.rx), 0);
      const ry = Math.max(num(attrs.ry), 0);
      const cx = num(attrs.cx);
      const cy = num(attrs.cy);
      return { x: cx - rx, y: cy - ry, w: rx * 2, h: ry * 2 };
    }
    case "line": {
      const x1 = num(attrs.x1);
      const y1 = num(attrs.y1);
      const x2 = num(attrs.x2);
      const y2 = num(attrs.y2);
      return { x: Math.min(x1, x2), y: Math.min(y1, y2), w: Math.abs(x2 - x1), h: Math.abs(y2 - y1) };
    }
    case "polyline":
    case "polygon": {
      const pts = parsePoints(attrs.points);
      if (pts.length < 2) return null;
      let minX = Infinity;
      let minY = Infinity;
      let maxX = -Infinity;
      let maxY = -Infinity;
      for (let i = 0; i + 1 < pts.length; i += 2) {
        minX = Math.min(minX, pts[i]);
        maxX = Math.max(maxX, pts[i]);
        minY = Math.min(minY, pts[i + 1]);
        maxY = Math.max(maxY, pts[i + 1]);
      }
      return { x: minX, y: minY, w: maxX - minX, h: maxY - minY };
    }
    default:
      return null;
  }
}

/** 多个包围盒求并集；空数组返回零盒 */
export function unionBox(boxes: Box[]): Box {
  if (!boxes.length) return { x: 0, y: 0, w: 0, h: 0 };
  let x = Infinity;
  let y = Infinity;
  let r = -Infinity;
  let b = -Infinity;
  for (const box of boxes) {
    x = Math.min(x, box.x);
    y = Math.min(y, box.y);
    r = Math.max(r, box.x + box.w);
    b = Math.max(b, box.y + box.h);
  }
  return { x, y, w: r - x, h: b - y };
}

/**
 * 生成整体平移补丁。
 *
 * path / group 不做坐标重算，改为在 transform 前拼 translate：左乘的 translate 在父坐标系生效，
 * 等价于"把已经画好的图形整体挪走"，对带旋转的路径同样正确。
 */
export function movePatch(type: ElementType, attrs: AttrMap, dx: number, dy: number): AttrPatch {
  if (!dx && !dy) return {};
  switch (type) {
    case "rect":
    case "image":
    case "text":
      return { x: trimNum(num(attrs.x) + dx), y: trimNum(num(attrs.y) + dy) };
    case "circle":
    case "ellipse":
      return { cx: trimNum(num(attrs.cx) + dx), cy: trimNum(num(attrs.cy) + dy) };
    case "line":
      return {
        x1: trimNum(num(attrs.x1) + dx),
        y1: trimNum(num(attrs.y1) + dy),
        x2: trimNum(num(attrs.x2) + dx),
        y2: trimNum(num(attrs.y2) + dy)
      };
    case "polyline":
    case "polygon": {
      const pts = parsePoints(attrs.points);
      if (pts.length < 2) return {};
      for (let i = 0; i + 1 < pts.length; i += 2) {
        pts[i] += dx;
        pts[i + 1] += dy;
      }
      return { points: formatPoints(pts) };
    }
    case "path":
    case "group":
      return { transform: prependTranslate(attrs.transform, dx, dy) };
    default:
      return {};
  }
}

/** 在 transform 最前面插入 translate（父坐标系平移） */
export function prependTranslate(current: string | undefined, dx: number, dy: number): string {
  const t = `translate(${trimNum(dx)},${trimNum(dy)})`;
  const rest = (current ?? "").trim();
  return rest ? `${t} ${rest}` : t;
}

/** 判断某图元能否做等宽/等高（矢量路径缩放会改线宽，不参与） */
export function canResize(type: ElementType): boolean {
  return type === "rect" || type === "image" || type === "circle" || type === "ellipse";
}

/**
 * 等宽 / 等高 / 等高等宽补丁：以基准元素的尺寸改写其余元素的几何属性。
 * 等高等宽需要同时给宽高两个目标值（targetHeight 缺省时与 target 相同）。
 * 不支持的图元返回空补丁（UI 层置灰）。
 */
export function sizePatch(item: GeoItem, mode: SizeMode, target: number, targetHeight = target): AttrPatch {
  const w = Math.max(target, 0);
  const h = Math.max(targetHeight, 0);
  switch (item.type) {
    case "rect":
    case "image": {
      if (mode === "equal-width") return { width: trimNum(w) };
      if (mode === "equal-height") return { height: trimNum(h) };
      return { width: trimNum(w), height: trimNum(h) };
    }
    case "circle":
      // 正圆的宽高永远相等：等高等宽取两边的较小值，保证不超出基准盒
      return { r: trimNum((mode === "equal-size" ? Math.min(w, h) : w) / 2) };
    case "ellipse": {
      if (mode === "equal-width") return { rx: trimNum(w / 2) };
      if (mode === "equal-height") return { ry: trimNum(h / 2) };
      return { rx: trimNum(w / 2), ry: trimNum(h / 2) };
    }
    default:
      return {};
  }
}

/** 对齐单个图元：算出它相对基准盒的偏移，再转成平移补丁 */
export function alignPatch(item: GeoItem, box: Box, mode: AlignMode, target: Box): AttrPatch {
  let dx = 0;
  let dy = 0;
  switch (mode) {
    case "left":
      dx = target.x - box.x;
      break;
    case "hcenter":
      dx = target.x + target.w / 2 - (box.x + box.w / 2);
      break;
    case "right":
      dx = target.x + target.w - (box.x + box.w);
      break;
    case "top":
      dy = target.y - box.y;
      break;
    case "vcenter":
      dy = target.y + target.h / 2 - (box.y + box.h / 2);
      break;
    case "bottom":
      dy = target.y + target.h - (box.y + box.h);
      break;
    case "center":
      // 双向居中：水平、垂直同时向基准盒中心靠齐
      dx = target.x + target.w / 2 - (box.x + box.w / 2);
      dy = target.y + target.h / 2 - (box.y + box.h / 2);
      break;
    default:
      break;
  }
  return movePatch(item.type, item.attrs, dx, dy);
}

/** 多选对齐：以整体包围盒为基准（单选时等于画布居中/贴边） */
export function alignRects(items: GeoRect[], mode: AlignMode): PatchResult[] {
  if (items.length < 2) return [];
  const target = unionBox(items.map(i => i.box));
  return items.map(i => ({ id: i.id, patch: alignPatch(i, i.box, mode, target) })).filter(r => Object.keys(r.patch).length > 0);
}

/** 多选等宽/等高/等高等宽：以第一个（最左/最上）元素的尺寸为基准 */
export function sizeRects(items: GeoRect[], mode: SizeMode): PatchResult[] {
  if (items.length < 2) return [];
  const sorted = [...items].sort((a, b) => (mode === "equal-height" ? a.box.y - b.box.y : a.box.x - b.box.x));
  const base = sorted[0];
  const out: PatchResult[] = [];
  for (const item of sorted.slice(1)) {
    if (!canResize(item.type)) continue;
    const patch =
      mode === "equal-size"
        ? sizePatch(item, mode, base.box.w, base.box.h)
        : sizePatch(item, mode, mode === "equal-width" ? base.box.w : base.box.h);
    if (Object.keys(patch).length) out.push({ id: item.id, patch });
  }
  return out;
}

/**
 * 等距分布：首尾不动，中间元素按"间隙相等"重排（不是按中心点等距）。
 * 元素少于 3 个时没有可分布的中间项，直接返回空。
 */
export function distributeRects(items: GeoRect[], mode: DistributeMode): PatchResult[] {
  if (items.length < 3) return [];
  const horizontal = mode === "horizontal";
  const sorted = [...items].sort((a, b) => (horizontal ? a.box.x - b.box.x : a.box.y - b.box.y));

  const first = sorted[0];
  const last = sorted[sorted.length - 1];
  const startEdge = horizontal ? first.box.x : first.box.y;
  const endEdge = horizontal ? last.box.x + last.box.w : last.box.y + last.box.h;
  const span = endEdge - startEdge;
  const occupied = sorted.reduce((sum, i) => sum + (horizontal ? i.box.w : i.box.h), 0);
  const gap = (span - occupied) / (sorted.length - 1);

  const out: PatchResult[] = [];
  let cursor = startEdge;
  sorted.forEach((item, index) => {
    if (index === 0 || index === sorted.length - 1) {
      cursor += (horizontal ? item.box.w : item.box.h) + gap;
      return;
    }
    const current = horizontal ? item.box.x : item.box.y;
    const delta = cursor - current;
    const patch = horizontal ? movePatch(item.type, item.attrs, delta, 0) : movePatch(item.type, item.attrs, 0, delta);
    if (Object.keys(patch).length) out.push({ id: item.id, patch });
    cursor += (horizontal ? item.box.w : item.box.h) + gap;
  });
  return out;
}

/** 判断点是否落在盒内（拖动命中、框选用） */
export function boxContains(box: Box, x: number, y: number): boolean {
  return x >= box.x && x <= box.x + box.w && y >= box.y && y <= box.y + box.h;
}

/** 两个盒是否相交（框选交集判定） */
export function boxIntersects(a: Box, b: Box): boolean {
  return !(a.x + a.w < b.x || b.x + b.w < a.x || a.y + a.h < b.y || b.y + b.h < a.y);
}

/** 把盒规整为从左上到右下（拖拽过程可能反向） */
export function normalizeBox(x1: number, y1: number, x2: number, y2: number): Box {
  return { x: Math.min(x1, x2), y: Math.min(y1, y2), w: Math.abs(x2 - x1), h: Math.abs(y2 - y1) };
}

/** 吸附到网格：网格关闭时 grid ≤ 1 直接原值返回 */
export function snap(value: number, grid = 1): number {
  if (!(grid > 1)) return value;
  return Math.round(value / grid) * grid;
}
