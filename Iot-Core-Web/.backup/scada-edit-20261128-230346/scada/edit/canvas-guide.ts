/**
 * 画布边界辅助层。
 *
 * 编辑器自己没有画布尺寸这个概念：那块 canvas svg 固定 width/height=100%、没有 viewBox，
 * 图元全挂在 translate(svg.position_center + center_offset) scale(svg.scale) 的外层 g 上。
 * 本项目的约定是“设计坐标 = 像素坐标”：原点 (0,0) 就是画布左上角，x 向右、y 向下
 * 都是正数；"1920×1080" 是导出时写进 viewBox 的设计基准（规范 §4.1），编辑态里
 * 原本不可见，改尺寸就成了盲改。
 *
 * 这里把同一套变换换算成屏幕像素，得出两样东西：rect 是画板边框（pointer-events:none 的
 * 覆盖层，顺带标出 (0,0)），clip 是画板外的裁剪值（交给 CSS 变量贴到 ruler 内容区，让编辑区
 * 只显示这块尺寸，跟运行时 viewBox 的裁切行为对齐）：
 * 只读几何、不碰编辑器的 DOM，也不往 done_json 里塞辅助图元（那会被转换器当成图元导出，
 * 还会吞掉空白处的点击）。找不到画布 svg 就返回 null，页面直接把这一层省掉，绝不报错。
 */
import type { CanvasSize } from "./canvas-size";

export interface CanvasView {
  /** svg.scale */
  scale: number;
  /** position_center.x + center_offset.x，单位 px，相对 canvas svg 左上角 */
  ox: number;
  oy: number;
}

export interface GuideRect {
  left: number;
  top: number;
  width: number;
  height: number;
}

export interface CanvasGuide {
  /** 画板边框（host 坐标系） */
  rect: GuideRect;
  /** 画板外的 clip-path 值，参照物是 ruler 内容区盒子；上游结构里找不到它就为 null（只画边框不裁剪） */
  clip: string | null;
}

/**
 * 定位画布 svg。首选 vue3-ruler-tool 的内容区（dist 实测画布就挂在这里）；
 * 上游哪天改了结构就退回"容器里最大的那个 svg"——工具栏图标那些小 svg 面积不够看。
 */
function findCanvasSvg(host: HTMLElement): SVGSVGElement | null {
  const inRuler = host.querySelector<SVGSVGElement>(".vue-ruler-content > svg");
  if (inRuler) return inRuler;
  const all = Array.from(host.querySelectorAll<SVGSVGElement>("svg"));
  let best: SVGSVGElement | null = null;
  let bestArea = 0;
  for (const el of all) {
    const area = el.clientWidth * el.clientHeight;
    if (area > bestArea) {
      bestArea = area;
      best = el;
    }
  }
  return best;
}

/**
 * 画布可视区的尺寸（就是那块 canvas svg 自己的渲染尺寸）。fitCanvasView 要拿它算缩放。
 */
export function canvasViewport(host: HTMLElement | null): { width: number; height: number } | null {
  if (!host) return null;
  const svg = findCanvasSvg(host);
  if (!svg) return null;
  const box = svg.getBoundingClientRect();
  return box.width && box.height ? { width: box.width, height: box.height } : null;
}

/**
 * 画布 svg 左上角在 host 盒子坐标系里的偏移。多选虚线框要按它把设计坐标
 * 换算进 .canvas 的绝对定位层（svg 挂在带内边距的 ruler 内容区里，不能假设 0,0）。
 */
export function canvasOrigin(host: HTMLElement | null): { left: number; top: number } | null {
  if (!host) return null;
  const svg = findCanvasSvg(host);
  if (!svg) return null;
  const box = svg.getBoundingClientRect();
  const base = host.getBoundingClientRect();
  if (!box.width || !box.height) return null;
  return { left: box.left - base.left, top: box.top - base.top };
}

/**
 * 算出画布边框在 host 坐标系里的位置（host 是页面自己的那个相对定位容器），
 * 以及把画板外裁掉所需的 clip-path。
 * 偏移全用 getBoundingClientRect 现算，不去猜上游的 padding（ruler 内容区带 18px 内边距），
 * 这样标尺显隐、容器加边距都不需要跟着改这里。
 */
export function computeGuide(host: HTMLElement | null, size: CanvasSize, view: CanvasView | null): CanvasGuide | null {
  if (!host || !view) return null;
  const svg = findCanvasSvg(host);
  if (!svg) return null;
  const box = svg.getBoundingClientRect();
  if (!box.width || !box.height) return null;
  const base = host.getBoundingClientRect();
  const w = size.width * view.scale;
  const h = size.height * view.scale;
  // 设计 (0,0) 就是画布左上角，视口平移量直接把原点映射到屏幕上，不必再退半幅
  const rect: GuideRect = {
    left: box.left - base.left + view.ox,
    top: box.top - base.top + view.oy,
    width: w,
    height: h
  };
  return { rect, clip: clipOutside(host, base, rect) };
}

/**
 * 裁掉画板外：clip-path 加在 ruler 内容区那个盒子上，而不是加在 svg 上——
 * 那个盒子自己的底色会跟着一起被裁，画板外就露出页面容器的底色，看着就是“一张画板”，
 * 同时不会碰到同级的标尺。inset 的偏移量不能为负，画板超出容器的部分夹到 0 即可（本来就看不见）。
 */
function clipOutside(host: HTMLElement, base: DOMRect, rect: GuideRect): string | null {
  const content = host.querySelector<HTMLElement>(".vue-ruler-content");
  if (!content) return null;
  const cb = content.getBoundingClientRect();
  if (!cb.width || !cb.height) return null;
  const relLeft = cb.left - base.left;
  const relTop = cb.top - base.top;
  const clamp = (v: number) => Math.max(0, Math.round(v));
  const top = clamp(rect.top - relTop);
  const left = clamp(rect.left - relLeft);
  const right = clamp(cb.width - (rect.left - relLeft + rect.width));
  const bottom = clamp(cb.height - (rect.top - relTop + rect.height));
  return `inset(${top}px ${right}px ${bottom}px ${left}px)`;
}
