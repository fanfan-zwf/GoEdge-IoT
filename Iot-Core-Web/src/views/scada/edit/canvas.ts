/**
 * 画布内核：把一段 svg_xml 变成"能选、能拖、能拉、能对齐"的编辑画布。
 *
 * 为什么不用 svg.select.js / svg.resize.js / svg.draggable.js：
 *   · 三个插件都按自己的 bbox 与 transform 规则改写元素，而 v2 的绑定、对齐、撤销
 *     全部以「SVG 用户坐标 + 属性补丁」为准，两套模型对不上；
 *   · 插件生成的选择框会被序列化进 svg_xml，每次都得靠白名单清洗；
 *   · 八种图元的几何改写规则（rect 改宽高、circle 改 r、line 改端点、polygon 改 points）
 *     本来就是 utils/geometry 的活，插件反而绕远了。
 * 所以这里只用 svg.js 的两个能力：建图元（factory.ts）与持有根节点。
 *
 * 四条约定：
 *   1) 交互结果一律落成 SVG 属性，不写 style、不写私有属性；
 *   2) 辅助层（选框 / 手柄 / 网格 / 框选）全部带 data-helper，序列化时整棵剔除；
 *   3) 一次拖拽只在 pointerup 回调一次 onCommit，撤销栈一次操作只压一条；
 *   4) 图元坐标即画布坐标：viewBox 写死设计尺寸，根节点不加 translate。
 *
 * 已知边界：导入的图元若被包在带 transform 的 <g> 里，移动补丁写在局部坐标系，
 * 视觉位移会按父级缩放走样；工具箱新建的图元永远是根节点的直接子元素，不受影响。
 */
import { SVG } from "@svgdotjs/svg.js";
import type { Svg } from "@svgdotjs/svg.js";
import type { ElementType, StageConfig } from "../types/view-config";
import { DEFAULT_STAGE } from "../types/view-config";
import {
  alignRects,
  bboxOf,
  boxIntersects,
  canResize,
  distributeRects,
  movePatch,
  normalizeBox,
  sizeRects,
  snap,
  trimNum,
  unionBox
} from "../utils/geometry";
import type {
  AlignMode,
  AttrMap,
  AttrPatch,
  Box,
  DistributeMode,
  GeoRect,
  PatchResult,
  SizeMode
} from "../utils/geometry";
import { NUMERIC_PROPS } from "../utils/prop-meta";
import {
  HELPER_ATTR,
  TITLE_ATTR,
  buildEmptySvgXml,
  collectElements,
  createElementId,
  elementTitle,
  elementType,
  isElementId,
  isHelper,
  parseSvg,
  relaxTextAnchors,
  serializeSvg,
  setElementTitle
} from "../utils/svg-serialize";
import type { SerializeOptions } from "../utils/svg-serialize";
import {
  absolutizeMediaHrefs,
  displayHrefOf,
  loadMediaImages,
  MEDIA_KEY_ATTR,
  mediaHrefOf,
  mediaKeyOfElement,
  storeMediaHrefs,
  writeMediaHref
} from "../utils/media-url";
import { SHAPE_TITLES, createShape, type ShapeType } from "./factory";

/** SVG 命名空间：createElementNS 建辅助节点时用 */
const SVG_NS = "http://www.w3.org/2000/svg";
/** 老画面的图片常写成 xlink:href，改 href 时要连它一起清掉 */
const XLINK_NS = "http://www.w3.org/1999/xlink";

/** 背景图元 id：随画面一起保存，可选中、可改填充，但不参与移动/删除/对齐/层级 */
export const BACKGROUND_ID = "elem_bg";

/** 拉伸时的最小边长（画布单位） */
const MIN_SIZE = 8;

/** 手柄与选框在屏幕上的像素尺寸（会按 zoom 折回画布单位） */
const HANDLE_PX = 8;
const OUTLINE_PX = 1;

/** 吸附手感：鼠标/边距离格点这个屏幕像素数以内才吸附，否则自由移动 */
const SNAP_PX = 3;

/** 缩放区间：10% ~ 400% */
const MIN_ZOOM = 0.1;
const MAX_ZOOM = 4;

/** 八个缩放手柄方向 */
const HANDLE_DIRS = ["nw", "n", "ne", "e", "se", "s", "sw", "w"] as const;
export type HandleDir = (typeof HANDLE_DIRS)[number];

/** 每个手柄方向对应的鼠标指针样式（斜向手柄用对角箭头） */
const CURSOR_BY_HANDLE: Record<HandleDir, string> = {
  nw: "nwse-resize",
  n: "ns-resize",
  ne: "nesw-resize",
  e: "ew-resize",
  se: "nwse-resize",
  s: "ns-resize",
  sw: "nesw-resize",
  w: "ew-resize"
};

/** 对齐方式的操作名：撤销提示里显示「撤销：左对齐」 */
const ALIGN_LABEL: Record<AlignMode, string> = {
  left: "左对齐",
  hcenter: "水平居中",
  right: "右对齐",
  top: "顶对齐",
  vcenter: "垂直居中",
  bottom: "底对齐",
  center: "中心居中"
};

/** 等尺寸模式的操作名（等宽 / 等高 / 等高等宽） */
const SIZE_LABEL: Record<SizeMode, string> = {
  "equal-width": "等宽",
  "equal-height": "等高",
  "equal-size": "等高等宽"
};

/** 等距分布的操作名（水平等距 / 垂直等距） */
const DISTRIBUTE_LABEL: Record<DistributeMode, string> = {
  horizontal: "水平等距",
  vertical: "垂直等距"
};

/** 选中态快照：右侧面板与工具栏都吃这一份数据 */
export interface SelectionInfo {
  /** 选中 id 集合（含背景） */
  ids: string[];
  /** 最后一次点击的元素，作为对齐基准 */
  baseId: string;
  type: ElementType | null;
  title: string;
  attrs: AttrMap;
  box: Box | null;
  /** 背景图元：只能改属性，不能移动/删除/层级/对齐 */
  isBackground: boolean;
  movable: boolean;
  /** 单选且图元支持改宽高/半径时为 true */
  resizable: boolean;
}

export interface CanvasHooks {
  /** 选中集合变化（含清空） */
  onSelectionChange?: (info: SelectionInfo) => void;
  /** 一次操作结束：页面在这里压历史栈 */
  onCommit?: (label: string) => void;
  /** 有内容改动（页面据此置 dirty） */
  onChange?: () => void;
  onZoomChange?: (zoom: number) => void;
  /** 删除图元：页面据此清理绑定 */
  onRemove?: (ids: string[]) => void;
  /** 复制图元：页面据此按映射复制绑定 */
  onDuplicate?: (copies: Array<{ from: string; to: string }>) => void;
  /** 背景填充变化：页面据此同步 stage.bgColor */
  onBackgroundColor?: (color: string) => void;
}

/** 一次拖拽的种类：移动图元 / 拉手柄缩放 / 框选 / 点背景 / 平移画布 */
type DragKind = "move" | "resize" | "marquee" | "background" | "pan";

/** 拖拽参与图元的起始快照 */
interface DragItem {
  id: string;
  type: ElementType;
  /** 拖拽开始时的属性快照：每次移动都从它算补丁，避免累计误差 */
  attrs: AttrMap;
  box: Box;
}

/** 一次进行中的拖拽：从 pointerdown 记到 pointerup */
interface DragState {
  kind: DragKind;
  pointerId: number;
  /** 画布坐标下的起点（pan 用不上） */
  start: { x: number; y: number };
  /** 屏幕坐标下的起点（pan 用） */
  startClient: { x: number; y: number };
  moved: boolean;
  additive: boolean;
  items: DragItem[];
  handle?: HandleDir;
  originBox?: Box;
  originAttrs?: AttrMap;
  targetId?: string;
  scrollLeft?: number;
  scrollTop?: number;
  /** 多选里点中已选元素：抬起且没拖动时收敂为单选 */
  collapseTo?: string;
}

/** 读元素全部属性（只读快照，后续补丁都以它为基准） */
function attrMap(el: Element): AttrMap {
  const out: Record<string, string> = {};
  for (const attr of Array.from(el.attributes)) {
    // data-media-key 是图片加载时的临时映射，不是用户属性，不进面板与历史补丁
    if (attr.name === MEDIA_KEY_ATTR) continue;
    out[attr.name] = attr.value;
  }
  return out;
}

/**
 * 写补丁：text 是内容不是属性，单独处理。
 * href 统一过 `writeMediaHref`：媒体库地址就地规范成 /download 地址，
 * 已经是对应地址的保持原样。
 */
function applyPatch(el: Element, patch: AttrPatch): void {
  for (const [prop, value] of Object.entries(patch)) {
    if (prop === "text") el.textContent = value;
    else if (prop === "href" || prop === "xlink:href") writeMediaHref(el, prop, value);
    else el.setAttribute(prop, value);
  }
}

/** 数值夹到 [min, max] 区间（缩放比例用） */
function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), max);
}

/** 画布尺寸兜底：宽高必须是正数 */
function normalizeStage(stage: StageConfig): StageConfig {
  const width = Math.max(1, Math.round(Number(stage?.width) || DEFAULT_STAGE.width));
  const height = Math.max(1, Math.round(Number(stage?.height) || DEFAULT_STAGE.height));
  const bgColor = stage?.bgColor || DEFAULT_STAGE.bgColor;
  return { width, height, bgColor };
}

/** 元素是否为"可编辑图元"（排除背景与辅助层） */
function isDrawableNode(el: Element | null | undefined): boolean {
  if (!el || isHelper(el)) return false;
  return isElementId(el.getAttribute("id")) && el.getAttribute("id") !== BACKGROUND_ID;
}

export class ScadaCanvas {
  /* -------------------- DOM 引用 -------------------- */
  /** 外层滚动容器（画布比视口大时靠它滚动） */
  private readonly container: HTMLElement;
  /** svg.js 句柄：只在建图元时用，日常操作走原生 DOM */
  private readonly draw: Svg;
  /** 根 <svg> 节点：viewBox 固定为设计尺寸，所有图元是它的直接子元素 */
  private readonly root: SVGSVGElement;
  /** 网格 pattern 的 id（每个实例唯一，避免同页多个画布串样式） */
  private readonly gridId: string;

  /* -------------------- 画布参数 -------------------- */
  /** 设计尺寸与底色（导出时写回 svg_xml 的根节点） */
  private stage: StageConfig = { ...DEFAULT_STAGE };
  /** 缩放比例（1 = 100%，只影响显示尺寸，不影响坐标） */
  private zoom = 1;

  /* -------------------- 辅助层节点 -------------------- */
  /** 辅助层 <g data-helper="1">：选框、手柄、框选都画在这里 */
  private overlay: SVGGElement | null = null;
  /** 框选矩形（复用同一个节点） */
  private marquee: SVGRectElement | null = null;
  /** 网格的 defs/pattern 容器 */
  private gridDefs: SVGDefsElement | null = null;
  /** 网格填充矩形 */
  private gridRect: SVGRectElement | null = null;
  /** 网格线 path（缩放后改线宽用） */
  private gridPath: SVGPathElement | null = null;
  /** 网格是否显示（纯编辑辅助，永不入库） */
  private gridVisible = false;
  /** 网格间距（画布单位） */
  private gridSize = 20;

  /* -------------------- 交互状态 -------------------- */
  /** 当前选中的图元 id 列表（含背景） */
  private selected: string[] = [];
  /** 基准元素：对齐/移动吸附都以它为参照 */
  private baseId = "";
  /** 进行中的拖拽（null = 没在拖） */
  private drag: DragState | null = null;
  /** 平移模式：左键拖动变为拖滚动条 */
  private panMode = false;
  /** 内部剪贴板：存图元的 outerHTML 片段 */
  private clipboard: string[] = [];
  /** 页面注入的回调集合 */
  private hooks: CanvasHooks = {};
  /** 已销毁标记：异步回调里据此提前返回 */
  private destroyed = false;

  /** 挂到容器上：建根 <svg>、按设计尺寸定尺、绑事件 */
  constructor(container: HTMLElement) {
    this.container = container;
    this.gridId = `scada-grid-${Math.random().toString(36).slice(2, 8)}`;
    this.draw = SVG().addTo(container);
    this.root = this.draw.node;
    this.applySize();
    this.attach();
  }

  /* ============================ 生命周期 ============================ */

  /** 注入回调（页面挂载后一次性设置） */
  setHooks(hooks: CanvasHooks): void {
    this.hooks = hooks;
  }

  /**
   * 装画面：先清空根节点，再把 svg_xml 的子节点逐个导入。
   * 用"复制子节点"而不是替换整个 <svg>，保证 svg.js 实例与根节点引用始终有效。
   */
  load(stage: StageConfig, svgRaw: string): void {
    if (this.destroyed) return;
    this.stage = normalizeStage(stage);
    const { width, height } = this.stage;

    this.draw.clear();
    this.overlay = null;
    this.marquee = null;
    this.gridDefs = null;
    this.gridRect = null;
    this.gridPath = null;

    this.draw.viewbox(0, 0, width, height);
    this.applySize();

    const parsed = parseSvg(svgRaw) ?? parseSvg(buildEmptySvgXml(this.stage));
    if (parsed) {
      for (const child of Array.from(parsed.childNodes)) {
        if (child.nodeType !== Node.ELEMENT_NODE) continue;
        const node = document.importNode(child, true) as Element;
        this.root.appendChild(node);
      }
    }
    // 历史画面可能存有被 svg.js 写死 x 的 <tspan>（会导致文字左右拖不动），加载时清掉
    relaxTextAnchors(this.root);

    this.ensureBackground();
    this.ensureOverlay();
    this.applyGrid();

    this.selected = [];
    this.baseId = "";
    this.refreshOverlay();
    this.emitSelection();
    // 图片不把 /download 挂到 DOM（`<image>` 带不了令牌，原生请求必 401）：
    // loadMediaImages 先同步换透明占位，再用全局 axios 拉 blob 显示
    void loadMediaImages(this.root).catch(() => undefined);
  }

  /** 导出为入库用的 svg_xml（辅助层已被剔除，根尺寸覆盖为设计尺寸） */
  serialize(options?: SerializeOptions): string {
    // 入库前把地址统一成相对 `/download?Path=<key>`：库里不存域名、端口、令牌，
    // 浏览器拿到就能原生请求（同源部署无需任何 JS 改写）。
    // 必须 clone 后再改：跨主机时画布上是带 origin 的绝对地址，直接改会把画布打回相对路径。
    const clone = this.root.cloneNode(true) as Element;
    storeMediaHrefs(clone);
    return serializeSvg(clone, { stage: this.stage, ...options });
  }

  /**
   * 导出成可带走的 SVG 文件：先把相对地址换成带完整 origin 的直读地址，
   * 否则文件拿到别的环境打开时图片全是空白。
   */
  async exportXml(): Promise<string> {
    const clone = this.root.cloneNode(true) as Element;
    await absolutizeMediaHrefs(clone).catch(() => 0);
    return serializeSvg(clone, { stage: this.stage });
  }

  /** 画布上的图元 id（含背景） */
  getIds(): string[] {
    return collectElements(this.root).map(item => item.id);
  }

  /** 当前画布参数（宽高底色）的副本 */
  get stageConfig(): StageConfig {
    return { ...this.stage };
  }

  /** 当前缩放比例 */
  get zoomLevel(): number {
    return this.zoom;
  }

  /** 剪贴板里有内容才允许粘贴（工具栏按钮的禁用条件） */
  get canPaste(): boolean {
    return this.clipboard.length > 0;
  }

  /** 销毁：解绑事件并移除根 <svg>（页面卸载时调） */
  destroy(): void {
    if (this.destroyed) return;
    this.destroyed = true;
    this.detach();
    this.draw.remove();
  }

  /* ============================ 画布参数 ============================ */

  /** 改画布尺寸/底色：背景图元同步改，保证保存出来的根尺寸与底色一致 */
  setStage(stage: StageConfig): void {
    const next = normalizeStage(stage);
    const changed = next.width !== this.stage.width || next.height !== this.stage.height;
    this.stage = next;
    this.draw.viewbox(0, 0, next.width, next.height);
    this.applySize();

    const bg = this.findElement(BACKGROUND_ID);
    if (bg) {
      bg.setAttribute("width", String(next.width));
      bg.setAttribute("height", String(next.height));
      bg.setAttribute("fill", next.bgColor);
    }

    if (changed) {
      this.applyGrid();
      this.refreshOverlay();
    }
  }

  /** 设定缩放比例（工具条下拉/加减按钮）：保留两位小数，超出区间夹住 */
  setZoom(value: number): void {
    const next = clamp(Math.round(value * 100) / 100, MIN_ZOOM, MAX_ZOOM);
    if (next === this.zoom) return;
    this.zoom = next;
    this.applySize();
    this.updateGridStyle();
    this.refreshOverlay();
    this.hooks.onZoomChange?.(next);
  }

  /** 以屏幕点为中心缩放：滚轮缩放时保持指针下的画面不跑 */
  zoomAt(clientX: number, clientY: number, factor: number): void {
    const before = this.zoom;
    const next = clamp(before * factor, MIN_ZOOM, MAX_ZOOM);
    if (next === before) return;
    const rect = this.root.getBoundingClientRect();
    const ratioX = rect.width ? (clientX - rect.left) / rect.width : 0.5;
    const ratioY = rect.height ? (clientY - rect.top) / rect.height : 0.5;
    this.setZoom(next);
    const box = this.container.getBoundingClientRect();
    this.container.scrollLeft = ratioX * this.stage.width * this.zoom - (clientX - box.left);
    this.container.scrollTop = ratioY * this.stage.height * this.zoom - (clientY - box.top);
  }

  /** 适应窗口 */
  fit(): void {
    const cw = this.container.clientWidth;
    const ch = this.container.clientHeight;
    if (!cw || !ch) return;
    const scale = Math.min(cw / this.stage.width, ch / this.stage.height) * 0.98;
    this.setZoom(scale);
    this.container.scrollLeft = 0;
    this.container.scrollTop = 0;
  }

  /** 平移模式开关：开启后左键拖动变成拖滚动条（工具条「手形」按钮） */
  setPanMode(on: boolean): void {
    this.panMode = on;
    this.container.classList.toggle("is-pan", on);
  }

  /** 网格只是编辑辅助，永远不写入 svg_xml */
  setGrid(size: number, visible: boolean): void {
    this.gridSize = Math.max(2, Math.round(size) || 20);
    this.gridVisible = visible;
    this.applyGrid();
  }

  /* ============================ 图元 ============================ */

  /** 在画布坐标 (x, y) 处新建图元（x/y 为包围盒左上角），返回新 id */
  addShape(type: ShapeType, x: number, y: number): string {
    if (!this.overlay) return "";
    const { el, id } = createShape(this.draw, type, x, y);
    this.root.insertBefore(el.node, this.overlay);
    this.syncOverlay();
    this.setSelection([id], id);
    this.commit(`新增${SHAPE_TITLES[type]}`);
    return id;
  }

  /** 复制选中图元（向右下偏移 12px），返回新旧 id 映射 */
  duplicateSelected(): Array<{ from: string; to: string }> {
    const copies = this.cloneSelected(12);
    if (!copies.length) return [];
    this.setSelection(
      copies.map(item => item.to),
      copies[copies.length - 1].to
    );
    this.hooks.onDuplicate?.(copies);
    this.commit("复制图元");
    return copies;
  }

  /** 删除选中图元；背景不参与 */
  removeSelected(): void {
    const ids = this.selected.filter(id => id !== BACKGROUND_ID && this.findElement(id));
    if (!ids.length) return;
    for (const id of ids) this.findElement(id)?.remove();
    this.selected = [];
    this.baseId = "";
    this.refreshOverlay();
    this.emitSelection();
    this.hooks.onRemove?.(ids);
    this.commit("删除图元");
  }

  /** 复制选中图元到内部剪贴板（存 outerHTML 片段，粘贴时再换新 id） */
  copySelected(): void {
    const parts: string[] = [];
    for (const id of this.selected) {
      const el = this.findElement(id);
      if (!el || !isDrawableNode(el)) continue;
      parts.push(el.outerHTML);
    }
    if (parts.length) this.clipboard = parts;
  }

  /** 粘贴剪贴板内容：重编 id、右下偏移 12px、选中新图元并压历史，返回新 id 列表 */
  paste(): string[] {
    if (!this.clipboard.length || !this.overlay) return [];
    const xml = `<svg xmlns="${SVG_NS}" xmlns:xlink="http://www.w3.org/1999/xlink">${this.clipboard.join("")}</svg>`;
    const parsed = parseSvg(xml);
    if (!parsed) return [];

    const ids: string[] = [];
    for (const node of Array.from(parsed.children)) {
      const imported = document.importNode(node, true) as Element;
      const type = elementType(imported);
      if (!type) continue;
      const id = createElementId();
      imported.setAttribute("id", id);
      relaxTextAnchors(imported);
      applyPatch(imported, movePatch(type, attrMap(imported), 12, 12));
      this.root.insertBefore(imported, this.overlay);
      ids.push(id);
    }
    if (!ids.length) return [];
    this.syncOverlay();
    this.setSelection(ids, ids[ids.length - 1]);
    this.commit("粘贴图元");
    return ids;
  }

  /** 全选（不含背景） */
  selectAll(): void {
    const ids = collectElements(this.root)
      .map(item => item.id)
      .filter(id => id !== BACKGROUND_ID);
    this.setSelection(ids, ids[ids.length - 1] ?? "");
  }

  /**
   * 导入外部 SVG：只接根下可绘制的图元，嵌套分组（g）原样丢弃——
   * 带 transform 的分组会让属性补丁落在局部坐标系，移动/缩放会走样。
   * 缺 id 或 id 与画布已有图元冲突的，一律换新 id，否则绑定会串到别人身上。
   */
  importSvg(xml: string): string[] {
    if (!this.overlay) return [];
    const parsed = parseSvg(xml);
    if (!parsed) return [];

    const ids: string[] = [];
    for (const node of Array.from(parsed.children)) {
      const type = elementType(node);
      if (!type) continue;
      const imported = document.importNode(node, true) as Element;
      let id = imported.getAttribute("id");
      if (!isElementId(id) || this.findElement(id!)) {
        id = createElementId();
        imported.setAttribute("id", id);
      }
      if (!imported.getAttribute(TITLE_ATTR)) imported.setAttribute(TITLE_ATTR, `导入${type}`);
      // 外部 SVG 的 <text> 常带 <tspan x="...">，会让外层 x 失效，导入时就清掉
      relaxTextAnchors(imported);
      this.root.insertBefore(imported, this.overlay);
      ids.push(id!);
    }
    if (!ids.length) return [];
    // 导入文件里的图片同样不挂 /download，统一换 blob 显示
    void loadMediaImages(this.root).catch(() => undefined);
    this.syncOverlay();
    this.setSelection(ids, ids[ids.length - 1]);
    this.commit("导入图元");
    return ids;
  }

  /* ============================ 选择 ============================ */

  /** 当前选中的 id 列表（副本） */
  getSelection(): string[] {
    return [...this.selected];
  }

  /** 组装选中态快照：类型/标题/属性/包围盒/可移动可缩放，面板与工具栏都读这一份 */
  selectionInfo(): SelectionInfo {
    const base = this.baseId ? this.findElement(this.baseId) : null;
    const type = base ? elementType(base) : null;
    const attrs = base ? attrMap(base) : {};
    // 图片地址：画布上可能是占位 / blob，用元素记的 key 还原成媒体库地址供面板回显
    if (base && base.tagName.toLowerCase() === "image") {
      const key = mediaKeyOfElement(base);
      if (key) attrs.href = mediaHrefOf(key);
      // 老画面可能只有 xlink:href / 内联图片：没有 key 时也要把地址回给面板
      else if (attrs.href) attrs.href = displayHrefOf(attrs.href);
      else if (attrs["xlink:href"]) attrs.href = displayHrefOf(attrs["xlink:href"]);
    } else {
      // 其它元素上的 href（外链等）只做 blob 外壳剥离
      if (attrs.href) attrs.href = displayHrefOf(attrs.href);
      if (attrs["xlink:href"]) attrs["xlink:href"] = displayHrefOf(attrs["xlink:href"]);
    }
    // 文本内容不是 XML 属性，面板要知道它才能回显（attrOf/setAttr 走 textContent）
    if (base && type === "text") attrs.text = base.textContent ?? "";
    const isBackground = !!base && base.getAttribute("id") === BACKGROUND_ID;
    return {
      ids: [...this.selected],
      baseId: this.baseId,
      type,
      title: base ? elementTitle(base) : "",
      attrs,
      box: base && type ? this.boxOf(base, type) : null,
      isBackground,
      movable: !!base && !isBackground,
      resizable: !!base && !isBackground && this.selected.length === 1 && !!type && canResize(type)
    };
  }

  /** 设置选中集合：过滤不存在/重复的 id；baseId 不合法时退回最后一个 */
  setSelection(ids: string[], baseId?: string): void {
    const unique: string[] = [];
    for (const id of ids) {
      if (!id || unique.includes(id)) continue;
      if (!this.findElement(id)) continue;
      unique.push(id);
    }
    this.selected = unique;
    this.baseId = baseId && unique.includes(baseId) ? baseId : (unique[unique.length - 1] ?? "");
    this.refreshOverlay();
    this.emitSelection();
  }

  /** 清空选中（点空白处、按 Esc 时调） */
  clearSelection(): void {
    if (!this.selected.length) return;
    this.selected = [];
    this.baseId = "";
    this.refreshOverlay();
    this.emitSelection();
  }

  /** Ctrl/Shift 点击的加选 / 减选 */
  toggleSelection(id: string): void {
    if (this.selected.includes(id)) {
      this.setSelection(
        this.selected.filter(item => item !== id),
        this.baseId === id ? "" : this.baseId
      );
      return;
    }
    this.setSelection([...this.selected, id], id);
  }

  /** 某属性的当前静态值（面板回显用） */
  attrOf(id: string, prop: string): string {
    const el = this.findElement(id);
    if (!el) return "";
    if (prop === "text") return el.textContent ?? "";
    if ((prop === "href" || prop === "xlink:href") && el.tagName.toLowerCase() === "image") {
      // 图片加载后 href 是 blob / 占位，回显要用元素上暂存的媒体库 key
      const key = mediaKeyOfElement(el);
      if (key) return mediaHrefOf(key);
      // 老画面可能只有 xlink:href / 内联图片：落到对应的原属性上
      const raw = el.getAttribute(prop === "href" && el.hasAttribute("href") ? "href" : "xlink:href");
      if (raw) return displayHrefOf(raw);
    }
    const value = el.getAttribute(prop) ?? "";
    // 其余 href（如外链）也剥掉 blob 外壳，避免面板显示 `blob:http://…` 临时串
    if (prop === "href" || prop === "xlink:href") return displayHrefOf(value);
    return value;
  }

  /**
   * 写静态属性。
   * commit=false 用于输入框逐字预览：只改 DOM 不压历史，失焦时再调 commit() 压一条。
   */
  setAttr(id: string, prop: string, value: string, commit = true): void {
    const el = this.findElement(id);
    if (!el) return;

    if (prop === "text") {
      el.textContent = value;
    } else if (NUMERIC_PROPS.has(prop)) {
      const text = String(value ?? "").trim();
      if (!text) return;
      const num = Number(text);
      el.setAttribute(prop, Number.isFinite(num) ? trimNum(num) : text);
    } else if (prop === "href" && el.tagName.toLowerCase() === "image") {
      // 历史画面可能只有 xlink:href；统一写 SVG2 的 href，并把旧属性清掉，避免两份地址打架。
      // 选图回来的是 /download 地址，直接落 DOM；手输地址由 writeMediaHref 规范。
      const text = String(value ?? "");
      if (text) writeMediaHref(el, "href", text);
      else el.removeAttribute("href");
      el.removeAttribute("xlink:href");
      el.removeAttributeNS(XLINK_NS, "href");
    } else if (String(value ?? "") === "") {
      el.removeAttribute(prop);
    } else {
      el.setAttribute(prop, String(value));
    }

    if (id === BACKGROUND_ID && prop === "fill") this.hooks.onBackgroundColor?.(String(value));
    this.refreshOverlay();
    // 属性面板的预览（尤其图片缩略图）依赖 selection.attrs，改完立刻回传一份
    this.emitSelection();
    this.hooks.onChange?.();
    if (commit) this.commit(`修改属性 ${prop}`);
  }

  /** 改图元的显示名（data-title）：图层面板与校验提示都用它 */
  setTitle(id: string, title: string, commit = true): void {
    const el = this.findElement(id);
    if (!el) return;
    setElementTitle(el, title);
    this.emitSelection();
    this.hooks.onChange?.();
    if (commit) this.commit("重命名图元");
  }

  /* ============================ 几何操作 ============================ */

  /** 方向键微调（页面负责按键节流；commit=false 时抬起键再压历史） */
  nudge(dx: number, dy: number, commit = true): boolean {
    const items = this.selectedItems();
    if (!items.length) return false;
    for (const item of items) applyPatch(item.el, movePatch(item.type, item.attrs, dx, dy));
    this.refreshOverlay();
    this.hooks.onChange?.();
    if (commit) this.commit("微调位置");
    return true;
  }

  /** 对齐：以基准元素为参照，至少选两个才生效 */
  align(mode: AlignMode): boolean {
    const rects = this.selectedRects();
    if (rects.length < 2) return false;
    const patches = alignRects(rects, mode);
    return this.applyPatches(patches, ALIGN_LABEL[mode]);
  }

  /** 等宽 / 等高 / 等高等宽：向基准元素的尺寸靠齐，至少选两个 */
  equalSize(mode: SizeMode): boolean {
    const rects = this.selectedRects();
    if (rects.length < 2) return false;
    const patches = sizeRects(rects, mode);
    return this.applyPatches(patches, SIZE_LABEL[mode]);
  }

  /** 等距分布：把首尾之间的空隙均分，至少选三个 */
  distribute(mode: DistributeMode): boolean {
    const rects = this.selectedRects();
    if (rects.length < 3) return false;
    const patches = distributeRects(rects, mode);
    return this.applyPatches(patches, DISTRIBUTE_LABEL[mode]);
  }

  /** 层级：置顶/上移/下移/置底（背景永远在底层，不参与） */
  order(op: "front" | "forward" | "backward" | "back"): boolean {
    const nodes: Element[] = [];
    for (const id of this.selected) {
      const el = this.findElement(id);
      if (el && isDrawableNode(el)) nodes.push(el);
    }
    if (!nodes.length) return false;

    const domOrder = (a: Element, b: Element): number =>
      a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1;
    nodes.sort(domOrder);

    if (op === "front" || op === "back") {
      // 置顶/置底要保住选中集合内部的相对顺序：一个顺着挪，一个倒着挪
      const list = op === "front" ? nodes : [...nodes].reverse();
      for (const el of list) {
        if (op === "front") {
          this.root.insertBefore(el, this.overlay);
        } else {
          const anchor = this.gridRect ?? this.findElement(BACKGROUND_ID);
          this.root.insertBefore(el, anchor ? anchor.nextSibling : this.root.firstChild);
        }
      }
      this.syncOverlay();
    } else if (op === "forward") {
      for (const el of [...nodes].reverse()) {
        const next = this.nextDrawable(el);
        if (next) this.root.insertBefore(el, next.nextSibling);
      }
      this.syncOverlay();
    } else {
      for (const el of nodes) {
        const prev = this.previousDrawable(el);
        if (prev) this.root.insertBefore(el, prev);
      }
    }

    this.refreshOverlay();
    const label = { front: "置顶", forward: "上移一层", backward: "下移一层", back: "置底" }[op];
    this.commit(label);
    return true;
  }

  /** 页面在输入框失焦等时机手动压一条历史 */
  commit(label: string): void {
    this.hooks.onCommit?.(label);
  }

  /* ============================ 内部：DOM ============================ */

  /** 绑事件：pointerdown 挂根节点，move/up/cancel 挂 window（拖出画布也能收到） */
  private attach(): void {
    this.root.addEventListener("pointerdown", this.onPointerDown);
    this.container.addEventListener("wheel", this.onWheel, { passive: false });
    window.addEventListener("pointermove", this.onPointerMove);
    window.addEventListener("pointerup", this.onPointerUp);
    window.addEventListener("pointercancel", this.onPointerUp);
  }

  /** 解绑所有事件（destroy 前调用） */
  private detach(): void {
    this.root.removeEventListener("pointerdown", this.onPointerDown);
    this.container.removeEventListener("wheel", this.onWheel);
    window.removeEventListener("pointermove", this.onPointerMove);
    window.removeEventListener("pointerup", this.onPointerUp);
    window.removeEventListener("pointercancel", this.onPointerUp);
  }

  /** 按 zoom 算出根 <svg> 的像素尺寸（内部坐标仍是设计尺寸，只是显示缩放） */
  private applySize(): void {
    const width = Math.max(1, Math.round(this.stage.width * this.zoom));
    const height = Math.max(1, Math.round(this.stage.height * this.zoom));
    this.draw.size(width, height);
  }

  /** 按 id 找图元节点（id 格式已受控，不会带特殊字符） */
  private findElement(id: string | null | undefined): Element | null {
    if (!id) return null;
    return this.root.querySelector(`[id="${id}"]`);
  }

  /** 背景图元兜底：老画面里没有 elem_bg 时补一个，保证画布不透明、可点选 */
  private ensureBackground(): void {
    const existed = this.findElement(BACKGROUND_ID);
    if (existed) {
      // 背景铺满画布且永远在原点：历史数据里若被拖动过残留 offset，这里复位
      existed.setAttribute("x", "0");
      existed.setAttribute("y", "0");
      existed.setAttribute("width", String(this.stage.width));
      existed.setAttribute("height", String(this.stage.height));
      return;
    }
    const rect = document.createElementNS(SVG_NS, "rect");
    rect.setAttribute("id", BACKGROUND_ID);
    rect.setAttribute(TITLE_ATTR, "背景");
    rect.setAttribute("x", "0");
    rect.setAttribute("y", "0");
    rect.setAttribute("width", String(this.stage.width));
    rect.setAttribute("height", String(this.stage.height));
    rect.setAttribute("fill", this.stage.bgColor);
    this.root.insertBefore(rect, this.root.firstChild);
  }

  /** 建辅助层 <g data-helper="1">：选框、手柄、框选都往里画，序列化时整棵剔除 */
  private ensureOverlay(): void {
    const group = document.createElementNS(SVG_NS, "g");
    group.setAttribute(HELPER_ATTR, "1");
    this.root.appendChild(group);
    this.overlay = group;
  }

  /** 辅助层永远压在最后一个节点上，新图元才不会盖住手柄 */
  private syncOverlay(): void {
    if (!this.overlay) return;
    this.root.appendChild(this.overlay);
  }

  /** 找下一个可绘制的兄弟节点（跳过背景与辅助层，上移一层用） */
  private nextDrawable(el: Element): Element | null {
    let cur = el.nextElementSibling;
    while (cur && !isDrawableNode(cur)) cur = cur.nextElementSibling;
    return cur;
  }

  /** 找上一个可绘制的兄弟节点（跳过背景与辅助层，下移一层用） */
  private previousDrawable(el: Element): Element | null {
    let cur = el.previousElementSibling;
    while (cur && !isDrawableNode(cur)) cur = cur.previousElementSibling;
    return cur;
  }

  /** 重画网格：defs + pattern 画格线，网格始终垫在背景之上、所有图元之下；隐藏时不建任何节点 */
  private applyGrid(): void {
    this.gridDefs?.remove();
    this.gridRect?.remove();
    this.gridDefs = null;
    this.gridRect = null;
    this.gridPath = null;
    if (!this.gridVisible) return;

    const size = this.gridSize;
    const defs = document.createElementNS(SVG_NS, "defs");
    defs.setAttribute(HELPER_ATTR, "1");

    const pattern = document.createElementNS(SVG_NS, "pattern");
    pattern.setAttribute("id", this.gridId);
    pattern.setAttribute("width", String(size));
    pattern.setAttribute("height", String(size));
    pattern.setAttribute("patternUnits", "userSpaceOnUse");

    const path = document.createElementNS(SVG_NS, "path");
    path.setAttribute("d", `M ${size} 0 L 0 0 0 ${size}`);
    path.setAttribute("fill", "none");
    path.setAttribute("stroke", "#d5dce8");
    path.setAttribute("stroke-width", String(1 / this.zoom));

    pattern.appendChild(path);
    defs.appendChild(pattern);

    const rect = document.createElementNS(SVG_NS, "rect");
    rect.setAttribute(HELPER_ATTR, "1");
    rect.setAttribute("x", "0");
    rect.setAttribute("y", "0");
    rect.setAttribute("width", String(this.stage.width));
    rect.setAttribute("height", String(this.stage.height));
    rect.setAttribute("fill", `url(#${this.gridId})`);
    rect.setAttribute("pointer-events", "none");

    const bg = this.findElement(BACKGROUND_ID);
    const anchor = bg ?? this.root.firstChild;
    if (anchor) this.root.insertBefore(defs, anchor.nextSibling);
    else this.root.appendChild(defs);
    this.root.insertBefore(rect, defs.nextSibling);

    this.gridDefs = defs;
    this.gridRect = rect;
    this.gridPath = path;
  }

  /** 缩放后重算网格线宽，保证屏幕上永远是 1px */
  private updateGridStyle(): void {
    this.gridPath?.setAttribute("stroke-width", String(1 / this.zoom));
  }

  /** 图元包围盒：优先按属性推算（bboxOf），推不出再量屏幕矩形 */
  private boxOf(el: Element, type: ElementType): Box {
    const fromAttrs = bboxOf(type, attrMap(el));
    if (fromAttrs) return fromAttrs;
    return this.measure(el);
  }

  /** 兜底量法：屏幕矩形按 viewBox 比例折回画布坐标，兼容 transform */
  private measure(el: Element): Box {
    const rootRect = this.root.getBoundingClientRect();
    if (!rootRect.width || !rootRect.height) return { x: 0, y: 0, w: 0, h: 0 };
    const rect = el.getBoundingClientRect();
    const scaleX = this.stage.width / rootRect.width;
    const scaleY = this.stage.height / rootRect.height;
    return {
      x: (rect.left - rootRect.left) * scaleX,
      y: (rect.top - rootRect.top) * scaleY,
      w: rect.width * scaleX,
      h: rect.height * scaleY
    };
  }

  /** 选中图元的明细列表（跳过背景与已不存在的 id，拖拽/对齐/选框共用） */
  private selectedItems(): Array<{ id: string; el: Element; type: ElementType; attrs: AttrMap; box: Box }> {
    const out: Array<{ id: string; el: Element; type: ElementType; attrs: AttrMap; box: Box }> = [];
    for (const id of this.selected) {
      if (id === BACKGROUND_ID) continue;
      const el = this.findElement(id);
      if (!el) continue;
      const type = elementType(el);
      if (!type) continue;
      const attrs = attrMap(el);
      out.push({ id, el, type, attrs, box: this.boxOf(el, type) });
    }
    return out;
  }

  /** 选中图元的几何矩形列表（对齐/等尺寸/等距的入参） */
  private selectedRects(): GeoRect[] {
    return this.selectedItems().map(item => ({ id: item.id, type: item.type, attrs: item.attrs, box: item.box }));
  }

  /** 批量写属性补丁并压一条历史（对齐/等尺寸/等距共用） */
  private applyPatches(patches: PatchResult[], label: string): boolean {
    if (!patches.length) return false;
    for (const { id, patch } of patches) {
      const el = this.findElement(id);
      if (el) applyPatch(el, patch);
    }
    this.refreshOverlay();
    this.commit(label);
    return true;
  }

  /** 深拷贝选中图元：换新 id、清 tspan、右下偏移后插回画布，返回新旧 id 映射 */
  private cloneSelected(offset: number): Array<{ from: string; to: string }> {
    if (!this.overlay) return [];
    const copies: Array<{ from: string; to: string }> = [];
    for (const id of this.selected) {
      const el = this.findElement(id);
      if (!el || !isDrawableNode(el)) continue;
      const type = elementType(el);
      if (!type) continue;
      const clone = el.cloneNode(true) as Element;
      const nextId = createElementId();
      clone.setAttribute("id", nextId);
      relaxTextAnchors(clone);
      applyPatch(clone, movePatch(type, attrMap(el), offset, offset));
      this.root.insertBefore(clone, this.overlay);
      copies.push({ from: id, to: nextId });
    }
    this.syncOverlay();
    return copies;
  }

  /** 把选中态快照发给页面（选中/属性变化后都会调） */
  private emitSelection(): void {
    this.hooks.onSelectionChange?.(this.selectionInfo());
  }

  /* ============================ 内部：辅助层 ============================ */

  /**
   * 重画辅助层：每个选中元素一个虚线框（基准元素深蓝、其余浅蓝），
   * 多选再加外包围框，单选且可缩放时画八个手柄。
   */
  private refreshOverlay(): void {
    const overlay = this.overlay;
    if (!overlay) return;

    const marquee = this.marquee;
    while (overlay.firstChild) overlay.removeChild(overlay.firstChild);

    const rects = this.selectedRects();
    const lineWidth = OUTLINE_PX / this.zoom;

    for (const item of rects) {
      const rect = document.createElementNS(SVG_NS, "rect");
      rect.setAttribute("x", trimNum(item.box.x));
      rect.setAttribute("y", trimNum(item.box.y));
      rect.setAttribute("width", trimNum(item.box.w));
      rect.setAttribute("height", trimNum(item.box.h));
      rect.setAttribute("fill", "none");
      rect.setAttribute("stroke", item.id === this.baseId ? "#1677ff" : "#8ab4ff");
      rect.setAttribute("stroke-width", String(lineWidth));
      rect.setAttribute("stroke-dasharray", `${trimNum(4 / this.zoom)} ${trimNum(3 / this.zoom)}`);
      rect.setAttribute("pointer-events", "none");
      overlay.appendChild(rect);
    }

    if (rects.length > 1) {
      const union = unionBox(rects.map(item => item.box));
      const groupBox = document.createElementNS(SVG_NS, "rect");
      groupBox.setAttribute("x", trimNum(union.x - 3 / this.zoom));
      groupBox.setAttribute("y", trimNum(union.y - 3 / this.zoom));
      groupBox.setAttribute("width", trimNum(union.w + 6 / this.zoom));
      groupBox.setAttribute("height", trimNum(union.h + 6 / this.zoom));
      groupBox.setAttribute("fill", "none");
      groupBox.setAttribute("stroke", "#1677ff");
      groupBox.setAttribute("stroke-width", String(lineWidth));
      groupBox.setAttribute("stroke-opacity", "0.6");
      groupBox.setAttribute("pointer-events", "none");
      overlay.appendChild(groupBox);
    }

    if (rects.length === 1 && this.selected.length === 1 && canResize(rects[0].type)) {
      this.renderHandles(rects[0].box, overlay);
    }

    // 框选矩形要压在选框之上
    if (marquee) overlay.appendChild(marquee);
  }

  /** 画八个缩放手柄（白底蓝边小方块，尺寸固定按屏幕 8px 折回画布单位） */
  private renderHandles(box: Box, overlay: SVGGElement): void {
    const size = HANDLE_PX / this.zoom;
    const half = size / 2;
    for (const dir of HANDLE_DIRS) {
      const cx = dir.includes("w") ? box.x : dir.includes("e") ? box.x + box.w : box.x + box.w / 2;
      const cy = dir.includes("n") ? box.y : dir.includes("s") ? box.y + box.h : box.y + box.h / 2;
      const handle = document.createElementNS(SVG_NS, "rect");
      handle.setAttribute("data-handle", dir);
      handle.setAttribute("x", trimNum(cx - half));
      handle.setAttribute("y", trimNum(cy - half));
      handle.setAttribute("width", trimNum(size));
      handle.setAttribute("height", trimNum(size));
      handle.setAttribute("rx", trimNum(1 / this.zoom));
      handle.setAttribute("fill", "#ffffff");
      handle.setAttribute("stroke", "#1677ff");
      handle.setAttribute("stroke-width", String(1 / this.zoom));
      handle.setAttribute("style", `cursor:${CURSOR_BY_HANDLE[dir]}`);
      overlay.appendChild(handle);
    }
  }

  /** 惰性创建框选矩形：整个实例复用同一个节点，避免每次拖拽新建 */
  private ensureMarquee(): SVGRectElement | null {
    if (!this.overlay) return null;
    if (this.marquee) return this.marquee;
    const rect = document.createElementNS(SVG_NS, "rect");
    rect.setAttribute(HELPER_ATTR, "1");
    rect.setAttribute("fill", "rgba(22,119,255,0.10)");
    rect.setAttribute("stroke", "#1677ff");
    rect.setAttribute("stroke-width", String(1 / this.zoom));
    rect.setAttribute("stroke-dasharray", `${trimNum(4 / this.zoom)} ${trimNum(3 / this.zoom)}`);
    rect.setAttribute("pointer-events", "none");
    rect.setAttribute("visibility", "hidden");
    this.overlay.appendChild(rect);
    this.marquee = rect;
    return rect;
  }

  /** 显示框选矩形到指定包围盒 */
  private showMarquee(box: Box): void {
    const rect = this.ensureMarquee();
    if (!rect) return;
    rect.setAttribute("x", trimNum(box.x));
    rect.setAttribute("y", trimNum(box.y));
    rect.setAttribute("width", trimNum(box.w));
    rect.setAttribute("height", trimNum(box.h));
    rect.setAttribute("stroke-width", String(1 / this.zoom));
    rect.setAttribute("visibility", "visible");
  }

  /** 隐藏框选矩形（抬指后调） */
  private hideMarquee(): void {
    this.marquee?.setAttribute("visibility", "hidden");
  }

  /* ============================ 内部：坐标与命中 ============================ */

  /** 屏幕坐标 → 画布坐标（viewBox 缩放自动生效） */
  private stagePoint(evt: PointerEvent): { x: number; y: number } {
    const ctm = this.root.getScreenCTM();
    if (!ctm) return { x: 0, y: 0 };
    const point = this.root.createSVGPoint();
    point.x = evt.clientX;
    point.y = evt.clientY;
    const mapped = point.matrixTransform(ctm.inverse());
    return { x: mapped.x, y: mapped.y };
  }

  /** 判断事件目标是不是缩放手柄，是则返回方向 */
  private handleOf(target: Element | null): HandleDir | null {
    const node = target?.closest?.("[data-handle]");
    if (!node) return null;
    const dir = node.getAttribute("data-handle") as HandleDir | null;
    return dir && (HANDLE_DIRS as readonly string[]).includes(dir) ? dir : null;
  }

  /** 从事件目标往上找最近的可编辑图元（点到文字/图片内部也能命中外层） */
  private elementAt(target: Element | null): Element | null {
    let cur: Element | null = target;
    while (cur && cur !== this.root) {
      if (isElementId(cur.getAttribute("id")) && !isHelper(cur)) return cur;
      cur = cur.parentElement;
    }
    return null;
  }

  /** 框选命中：与框有交集的图元 id 列表（不含背景） */
  private elementsInBox(box: Box): string[] {
    const out: string[] = [];
    for (const item of collectElements(this.root)) {
      if (item.id === BACKGROUND_ID) continue;
      const itemBox = this.boxOf(item.el, item.type);
      if (itemBox.w <= 0 || itemBox.h <= 0) continue;
      if (boxIntersects(box, itemBox)) out.push(item.id);
    }
    return out;
  }

  /* ============================ 内部：交互 ============================ */

  /** 指针按下：按「中键/平移 → 手柄 → 图元 → 空白」的顺序分派 */
  private onPointerDown = (evt: PointerEvent): void => {
    if (this.destroyed || evt.button === 2) return;
    if (!this.overlay) return;

    // 中键 / 平移模式：拖滚动条，不碰图元
    if (evt.button === 1 || this.panMode) {
      evt.preventDefault();
      this.drag = {
        kind: "pan",
        pointerId: evt.pointerId,
        start: { x: 0, y: 0 },
        startClient: { x: evt.clientX, y: evt.clientY },
        moved: false,
        additive: false,
        items: [],
        scrollLeft: this.container.scrollLeft,
        scrollTop: this.container.scrollTop
      };
      this.container.classList.add("is-panning");
      return;
    }

    const point = this.stagePoint(evt);
    const handle = this.handleOf(evt.target as Element | null);
    if (handle) {
      evt.preventDefault();
      this.beginResize(evt, handle, point);
      return;
    }

    const el = this.elementAt(evt.target as Element | null);
    if (!el) {
      evt.preventDefault();
      this.beginMarquee(evt, point, evt.ctrlKey || evt.metaKey || evt.shiftKey);
      return;
    }

    const id = el.getAttribute("id") as string;
    const additive = evt.ctrlKey || evt.metaKey || evt.shiftKey;

    // 背景铺满画布：单击=选中背景，拖动=框选（背景本身永远不动）
    if (id === BACKGROUND_ID) {
      evt.preventDefault();
      this.drag = {
        kind: "background",
        pointerId: evt.pointerId,
        start: point,
        startClient: { x: evt.clientX, y: evt.clientY },
        moved: false,
        additive,
        items: []
      };
      return;
    }

    if (additive) {
      this.toggleSelection(id);
      if (!this.selected.includes(id)) return;
    } else if (!this.selected.includes(id)) {
      this.setSelection([id], id);
    }

    this.baseId = id;
    evt.preventDefault();
    this.beginMove(evt, point, id);
  };

  /** 指针移动：平移滚动、框选预览、移动图元、缩放图元各走一条分支 */
  private onPointerMove = (evt: PointerEvent): void => {
    const drag = this.drag;
    if (!drag || drag.pointerId !== evt.pointerId) return;

    if (drag.kind === "pan") {
      const dx = evt.clientX - drag.startClient.x;
      const dy = evt.clientY - drag.startClient.y;
      if (!drag.moved && Math.abs(dx) + Math.abs(dy) < 3) return;
      drag.moved = true;
      this.container.scrollLeft = (drag.scrollLeft ?? 0) - dx;
      this.container.scrollTop = (drag.scrollTop ?? 0) - dy;
      return;
    }

    const point = this.stagePoint(evt);
    const dx = point.x - drag.start.x;
    const dy = point.y - drag.start.y;
    if (!drag.moved) {
      const threshold = 3 / this.zoom;
      if (Math.abs(dx) < threshold && Math.abs(dy) < threshold) return;
      drag.moved = true;
    }

    if (drag.kind === "marquee" || drag.kind === "background") {
      this.showMarquee(this.marqueeFrom(drag, point));
      return;
    }

    if (drag.kind === "move") {
      const delta = this.snapDelta(drag, dx, dy);
      for (const item of drag.items) {
        const el = this.findElement(item.id);
        if (el) applyPatch(el, movePatch(item.type, item.attrs, delta.x, delta.y));
      }
      this.refreshOverlay();
      return;
    }

    if (drag.kind === "resize" && drag.targetId && drag.originBox) {
      const box = this.resizeBox(drag.originBox, drag.handle as HandleDir, dx, dy);
      const el = this.findElement(drag.targetId);
      if (!el) return;
      const type = drag.items[0]?.type;
      if (!type) return;
      applyPatch(el, this.resizePatch(type, box, drag.originBox, drag.handle as HandleDir));
      this.refreshOverlay();
    }
  };

  /** 指针抬起：收尾框选/背景选中/单击收窄，只有真正拖动过才压历史 */
  private onPointerUp = (evt: PointerEvent): void => {
    const drag = this.drag;
    if (!drag || drag.pointerId !== evt.pointerId) return;
    this.drag = null;
    this.container.classList.remove("is-panning");

    if (drag.kind === "pan") return;

    if (drag.kind === "marquee" || (drag.kind === "background" && drag.moved)) {
      this.hideMarquee();
      const point = this.stagePoint(evt);
      const box = this.marqueeFrom(drag, point);
      const hits = box.w > 0 && box.h > 0 ? this.elementsInBox(box) : [];
      if (drag.additive) {
        const merged = [...this.selected];
        for (const id of hits) if (!merged.includes(id)) merged.push(id);
        this.setSelection(merged, hits[hits.length - 1] ?? this.baseId);
      } else {
        this.setSelection(hits, hits[hits.length - 1] ?? "");
      }
      return;
    }

    if (drag.kind === "background") {
      // 背景单击：选中背景（Ctrl/Shift 点击取消）
      if (drag.additive) this.toggleSelection(BACKGROUND_ID);
      else this.setSelection([BACKGROUND_ID], BACKGROUND_ID);
      return;
    }

    if (drag.kind === "move" && !drag.moved && drag.collapseTo) {
      this.setSelection([drag.collapseTo], drag.collapseTo);
      return;
    }

    if (drag.moved) this.commit(drag.kind === "move" ? "移动图元" : "缩放图元");
  };

  private onWheel = (evt: WheelEvent): void => {
    // 只有 Ctrl/Meta + 滚轮才缩放；普通滚轮留给容器滚动
    if (!(evt.ctrlKey || evt.metaKey)) return;
    evt.preventDefault();
    const factor = evt.deltaY < 0 ? 1.1 : 1 / 1.1;
    this.zoomAt(evt.clientX, evt.clientY, factor);
  };

  /** 开始拖动：记下所有选中图元的起始属性，后续只按总位移算补丁 */
  private beginMove(evt: PointerEvent, point: { x: number; y: number }, clickedId: string): void {
    const items: DragItem[] = [];
    for (const id of this.selected) {
      if (id === BACKGROUND_ID) continue;
      const el = this.findElement(id);
      if (!el) continue;
      const type = elementType(el);
      if (!type) continue;
      items.push({ id, type, attrs: attrMap(el), box: this.boxOf(el, type) });
    }
    if (!items.length) return;
    this.drag = {
      kind: "move",
      pointerId: evt.pointerId,
      start: point,
      startClient: { x: evt.clientX, y: evt.clientY },
      moved: false,
      additive: false,
      items,
      // 多选里点已选图元：不拖动就收窄为单选。Ctrl/Shift/Meta 刚加进来的
      // 图元不能收窄，否则“点第二个矩形”的多选会立刻退回单选
      collapseTo: this.selected.length > 1 && !evt.ctrlKey && !evt.metaKey && !evt.shiftKey ? clickedId : undefined
    };
  }

  /** 开始缩放：只针对单选且支持改尺寸的图元（圆/椭圆/矩形/图片） */
  private beginResize(evt: PointerEvent, handle: HandleDir, point: { x: number; y: number }): void {
    const id = this.selected[0];
    const el = this.findElement(id);
    if (!el) return;
    const type = elementType(el);
    if (!type || !canResize(type)) return;
    const box = this.boxOf(el, type);
    this.drag = {
      kind: "resize",
      pointerId: evt.pointerId,
      start: point,
      startClient: { x: evt.clientX, y: evt.clientY },
      moved: false,
      additive: false,
      items: [{ id, type, attrs: attrMap(el), box }],
      handle,
      originBox: box,
      originAttrs: attrMap(el),
      targetId: id
    };
  }

  /** 开始框选（点中画布空白处时） */
  private beginMarquee(evt: PointerEvent, point: { x: number; y: number }, additive: boolean): void {
    this.drag = {
      kind: "marquee",
      pointerId: evt.pointerId,
      start: point,
      startClient: { x: evt.clientX, y: evt.clientY },
      moved: false,
      additive,
      items: []
    };
  }

  /** 起点到当前点的规范化矩形（往任意方向拖都能得到正宽高） */
  private marqueeFrom(drag: DragState, point: { x: number; y: number }): Box {
    return normalizeBox(drag.start.x, drag.start.y, point.x, point.y);
  }

  /**
   * 阈值吸附：只有离格点足够近（屏幕上 ≤ SNAP_PX）才吸过去，否则保留自由位置。
   *
   * 不能全量吸附：gridSize 默认 20，全量吸附会让 <10px 的拖动被吸回原位，
   * 表现为「图元拖不动」，而且非格点坐标（比如 851.9）往右拖会先向左跳。
   */
  private snapNear(value: number, grid: number): number {
    const target = snap(value, grid);
    return Math.abs(target - value) <= SNAP_PX / this.zoom ? target : value;
  }

  /**
   * 移动吸附：以基准元素的左上角对齐网格，而不是对齐鼠标位移，
   * 这样多选拖动时元素之间的相对位置不会被吸附改掉。
   */
  private snapDelta(drag: DragState, dx: number, dy: number): { x: number; y: number } {
    if (!this.gridVisible || this.gridSize <= 1) return { x: dx, y: dy };
    const base = drag.items.find(item => item.id === this.baseId) ?? drag.items[0];
    if (!base) return { x: dx, y: dy };
    return {
      x: this.snapNear(base.box.x + dx, this.gridSize) - base.box.x,
      y: this.snapNear(base.box.y + dy, this.gridSize) - base.box.y
    };
  }

  /** 按手柄方向算出新包围盒（含最小尺寸与阈值吸附） */
  private resizeBox(origin: Box, handle: HandleDir, dx: number, dy: number): Box {
    let x = origin.x;
    let y = origin.y;
    let w = origin.w;
    let h = origin.h;

    if (handle.includes("w")) {
      x = origin.x + dx;
      w = origin.w - dx;
    }
    if (handle.includes("e")) w = origin.w + dx;
    if (handle.includes("n")) {
      y = origin.y + dy;
      h = origin.h - dy;
    }
    if (handle.includes("s")) h = origin.h + dy;

    if (this.gridVisible && this.gridSize > 1) {
      if (handle.includes("w")) {
        const nextX = this.snapNear(x, this.gridSize);
        w += x - nextX;
        x = nextX;
      }
      if (handle.includes("e")) w = this.snapNear(x + w, this.gridSize) - x;
      if (handle.includes("n")) {
        const nextY = this.snapNear(y, this.gridSize);
        h += y - nextY;
        y = nextY;
      }
      if (handle.includes("s")) h = this.snapNear(y + h, this.gridSize) - y;
    }

    if (w < MIN_SIZE) {
      if (handle.includes("w")) x = origin.x + origin.w - MIN_SIZE;
      w = MIN_SIZE;
    }
    if (h < MIN_SIZE) {
      if (handle.includes("n")) y = origin.y + origin.h - MIN_SIZE;
      h = MIN_SIZE;
    }
    return { x, y, w, h };
  }

  /** 包围盒 → 各图元自己的几何属性补丁 */
  private resizePatch(type: ElementType, box: Box, origin: Box, handle: HandleDir): AttrPatch {
    switch (type) {
      case "rect":
      case "image":
        return {
          x: trimNum(box.x),
          y: trimNum(box.y),
          width: trimNum(box.w),
          height: trimNum(box.h)
        };
      case "circle": {
        // 圆保持正圆：以固定角为锚，边长取宽高较大者
        const side = Math.max(box.w, box.h, MIN_SIZE);
        const anchorRight = handle.includes("w");
        const anchorBottom = handle.includes("n");
        const anchorX = anchorRight ? origin.x + origin.w : origin.x;
        const anchorY = anchorBottom ? origin.y + origin.h : origin.y;
        const cx = anchorRight ? anchorX - side / 2 : anchorX + side / 2;
        const cy = anchorBottom ? anchorY - side / 2 : anchorY + side / 2;
        return { cx: trimNum(cx), cy: trimNum(cy), r: trimNum(side / 2) };
      }
      case "ellipse":
        return {
          cx: trimNum(box.x + box.w / 2),
          cy: trimNum(box.y + box.h / 2),
          rx: trimNum(Math.max(box.w / 2, 1)),
          ry: trimNum(Math.max(box.h / 2, 1))
        };
      default:
        return {};
    }
  }
}
