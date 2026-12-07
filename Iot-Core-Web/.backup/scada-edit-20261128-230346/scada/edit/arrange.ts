/**
 * 多选编排的几何算法：对齐、等尺寸、等间距、图层。
 *
 * 编辑器的几何模型是「外层 translate(item.x, item.y) + 内层绕 actual_bound 中心
 * 缩放」，所以包围盒左上角不等于 item.x —— scale≠1 时要补中心偏移。这里统一先
 * 换算成设计坐标下的 bbox 再运算，与属性面板 setGeo 用的是同一套公式。
 *
 * 全部是对 done_json 里实例对象的原地修改，不产生新对象：编辑器画布是响应式的，
 * 改完即刷新；调用方负责标脏与记录历史。
 */
import type { WebtopoDoneJsonItem } from "webtopo-svg-edit";

const BOX = 100;

export interface Geo {
  x: number;
  y: number;
  w: number;
  h: number;
}

function n(v: unknown, def: number): number {
  const x = Number(v);
  return Number.isFinite(x) ? x : def;
}

function localBox(item: WebtopoDoneJsonItem): Geo {
  const ab = item.actual_bound;
  return {
    x: n(ab?.x, 0),
    y: n(ab?.y, 0),
    w: n(ab?.width, BOX) || BOX,
    h: n(ab?.height, BOX) || BOX
  };
}

/** 实例在设计坐标下的包围盒（未旋转，左上角 + 宽高） */
export function geoOf(item: WebtopoDoneJsonItem): Geo {
  const b = localBox(item);
  const sx = n(item.scale_x, 1) || 1;
  const sy = n(item.scale_y, 1) || 1;
  return {
    x: n(item.x, 0) + b.x + (b.w / 2) * (1 - sx),
    y: n(item.y, 0) + b.y + (b.h / 2) * (1 - sy),
    w: b.w * sx,
    h: b.h * sy
  };
}

/** 平移：只改外层 translate，尺寸不变 */
export function offsetBy(item: WebtopoDoneJsonItem, dx: number, dy: number): void {
  if (!dx && !dy) return;
  item.x = n(item.x, 0) + dx;
  item.y = n(item.y, 0) + dy;
  const c = item.client as { x?: number; y?: number } | undefined;
  if (c && typeof c === "object") {
    c.x = n(c.x, 0) + dx;
    c.y = n(c.y, 0) + dy;
  }
}

/** 把包围盒左上角挪到 x（宽高不变） */
export function setGeoX(item: WebtopoDoneJsonItem, x: number): void {
  const b = localBox(item);
  const sx = n(item.scale_x, 1) || 1;
  item.x = x - b.x - (b.w / 2) * (1 - sx);
}

export function setGeoY(item: WebtopoDoneJsonItem, y: number): void {
  const b = localBox(item);
  const sy = n(item.scale_y, 1) || 1;
  item.y = y - b.y - (b.h / 2) * (1 - sy);
}

/** 改宽度，保持包围盒左上角不动（与拖右侧控制点一致） */
export function setGeoW(item: WebtopoDoneJsonItem, w: number): void {
  const b = localBox(item);
  const next = Math.max(1, w);
  const left = geoOf(item).x;
  item.scale_x = next / b.w;
  item.x = left - b.x - (b.w / 2) * (1 - item.scale_x);
}

export function setGeoH(item: WebtopoDoneJsonItem, h: number): void {
  const b = localBox(item);
  const next = Math.max(1, h);
  const top = geoOf(item).y;
  item.scale_y = next / b.h;
  item.y = top - b.y - (b.h / 2) * (1 - item.scale_y);
}

/** 整体等比缩放：以 pivot（左上角）为基准，位置与尺寸一起缩 */
export function scaleAbout(item: WebtopoDoneJsonItem, fx: number, fy: number, ox: number, oy: number): void {
  const g = geoOf(item);
  setGeoW(item, g.w * fx);
  setGeoH(item, g.h * fy);
  setGeoX(item, ox + (g.x - ox) * fx);
  setGeoY(item, oy + (g.y - oy) * fy);
}

// ---------------------------------------------------------------- 对齐

export type AlignKind = "left" | "hcenter" | "right" | "top" | "vcenter" | "bottom";

/** 以 base 为基准对齐，targets 里可以包含 base 自己（无副作用） */
export function alignItems(
  targets: WebtopoDoneJsonItem[],
  base: Geo,
  kind: AlignKind
): void {
  for (const it of targets) {
    const g = geoOf(it);
    switch (kind) {
      case "left":
        setGeoX(it, base.x);
        break;
      case "hcenter":
        setGeoX(it, base.x + (base.w - g.w) / 2);
        break;
      case "right":
        setGeoX(it, base.x + base.w - g.w);
        break;
      case "top":
        setGeoY(it, base.y);
        break;
      case "vcenter":
        setGeoY(it, base.y + (base.h - g.h) / 2);
        break;
      default:
        setGeoY(it, base.y + base.h - g.h);
    }
  }
}

// ---------------------------------------------------------------- 等尺寸

export type SizeKind = "width" | "height" | "both";

/** 把每个实例的宽/高改成与 base 一致，左上角保持不动 */
export function matchSize(targets: WebtopoDoneJsonItem[], base: Geo, kind: SizeKind): void {
  for (const it of targets) {
    if (kind !== "height") setGeoW(it, base.w);
    if (kind !== "width") setGeoH(it, base.h);
  }
}

// ---------------------------------------------------------------- 等间距

export type DistributeKind = "h" | "v";

/**
 * 首尾不动，中间按「边缘间距相等」重排。
 * 少于 3 个没有中间项可排，直接返回。
 */
export function distributeItems(targets: WebtopoDoneJsonItem[], kind: DistributeKind): void {
  if (targets.length < 3) return;
  const posKey = kind === "h" ? "x" : "y";
  const sizeKey = kind === "h" ? "w" : "h";
  const list = targets
    .map(it => ({ it, g: geoOf(it) }))
    .sort((a, b) => a.g[posKey] - b.g[posKey]);
  const first = list[0].g;
  const last = list[list.length - 1].g;
  const span = last[posKey] + last[sizeKey] - first[posKey];
  const used = list.reduce((sum, o) => sum + o.g[sizeKey], 0);
  const gap = (span - used) / (list.length - 1);
  let cursor = first[posKey] + first[sizeKey] + gap;
  for (let i = 1; i < list.length - 1; i += 1) {
    const o = list[i];
    if (kind === "h") setGeoX(o.it, cursor);
    else setGeoY(o.it, cursor);
    cursor += o.g[sizeKey] + gap;
  }
}

// ---------------------------------------------------------------- 图层

export type LayerKind = "up" | "down" | "top" | "bottom";

/**
 * 调整层叠顺序。SVG 后画的在上，所以 done_json 索引越大越靠上。
 * 多选时整块移动：同批元素互相跳过，保持它们的相对顺序。
 * 直接原地重排传入的数组（调用方传的通常是 store 里的响应式数组本体）。
 */
export function moveLayer(
  all: WebtopoDoneJsonItem[],
  moving: WebtopoDoneJsonItem[],
  kind: LayerKind
): void {
  const ids = new Set(moving.map(i => i.id));
  if (!ids.size || all.length < 2) return;
  if (kind === "top" || kind === "bottom") {
    const picked = all.filter(i => ids.has(i.id));
    const rest = all.filter(i => !ids.has(i.id));
    if (!picked.length || !rest.length) return;
    const next = kind === "top" ? [...rest, ...picked] : [...picked, ...rest];
    all.splice(0, all.length, ...next);
    return;
  }
  const step = kind === "up" ? 1 : -1;
  const idx = all.map((it, i) => (ids.has(it.id) ? i : -1)).filter(i => i >= 0);
  // 往上推要从顶部开始处理，往下推从底部开始，否则同批元素会互相顶替
  const order = kind === "up" ? [...idx].reverse() : idx;
  for (const i of order) {
    const j = i + step;
    if (j < 0 || j >= all.length) continue;
    if (ids.has(all[j].id)) continue;
    const tmp = all[i];
    all[i] = all[j];
    all[j] = tmp;
  }
}

// ---------------------------------------------------------------- 组合几何

/** 一组实例的并集包围盒；空列表返回 null */
export function unionGeo(items: WebtopoDoneJsonItem[]): Geo | null {
  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;
  for (const it of items) {
    const g = geoOf(it);
    minX = Math.min(minX, g.x);
    minY = Math.min(minY, g.y);
    maxX = Math.max(maxX, g.x + g.w);
    maxY = Math.max(maxY, g.y + g.h);
  }
  if (!Number.isFinite(minX) || !Number.isFinite(minY)) return null;
  return { x: minX, y: minY, w: maxX - minX, h: maxY - minY };
}

/** 整组平移：成员各走各的 translate，相对布局不变 */
export function moveGroup(items: WebtopoDoneJsonItem[], dx: number, dy: number): void {
  for (const it of items) offsetBy(it, dx, dy);
}

/** 整组缩放到目标宽/高，组左上角保持不动；不传某一维就不动它 */
export function resizeGroup(items: WebtopoDoneJsonItem[], w?: number | null, h?: number | null): void {
  const box = unionGeo(items);
  if (!box || !items.length) return;
  const fx = w && w > 0 ? w / (box.w || 1) : 1;
  const fy = h && h > 0 ? h / (box.h || 1) : 1;
  if (fx === 1 && fy === 1) return;
  for (const it of items) scaleAbout(it, fx, fy, box.x, box.y);
}

// ---------------------------------------------------------------- 组合

let groupSeq = 0;

/** 组 id：与实例 id 同风格，带随机后缀避免跨画面/重复组合撞名 */
export function newGroupId(): string {
  groupSeq += 1;
  return `grp-${Date.now().toString(36).slice(-4)}${groupSeq}`;
}