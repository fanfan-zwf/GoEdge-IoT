/**
 * 侧边栏宽度拖拽调整
 * ------------------------------------------------------------------
 * 侧边栏是 `position: fixed` + 主体 `margin-left` 让位的传统布局，宽度由全局
 * CSS 变量 `--pure-side-bar-width` 统一驱动（见 src/style/sidebar.scss）。
 * 因此这里只做一件事：拖拽过程中改写该变量，所有依赖宽度的规则（侧栏宽度、
 * 主体左外边距、fixed-header 宽度、折叠弹层最小宽度）都会自动跟随。
 *
 * 相比把整个 app-wrapper 改造成 `el-splitter` 的 flex 容器，这种做法保留了
 * 折叠动画、移动端抽屉与 vertical/mix/horizontal 三套布局的全部既有逻辑，
 * 同时获得与 splitter 一致的拖拽手感。
 */

/** 全局宽度变量，sidebar.scss 中所有宽度规则都引用它 */
const CSS_VAR = "--pure-side-bar-width";
/** 默认宽度，与 sidebar.scss 中 :root 的初始值保持一致 */
const DEFAULT_WIDTH = 210;
/** 可拖拽范围（px）：低于 160 菜单文字会挤压，高于 420 会过度侵占内容区 */
const MIN_WIDTH = 160;
const MAX_WIDTH = 420;
/** 本地持久化 key，与框架的 responsive 存储隔离，避免主题切换时被覆盖 */
const STORAGE_KEY = "iot-core-sidebar-width";

let resizing = false;
let startX = 0;
let startWidth = 0;
/** 是否发生过真实位移，用于区分「点击」与「拖拽」 */
let moved = false;
/** 持久化宽度只需在首次调用时恢复一次 */
let restored = false;

function clamp(width: number) {
  return Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, width));
}

/** 读取当前生效宽度（兜底默认值，避免变量未初始化时拿到 NaN） */
function readWidth() {
  const raw = getComputedStyle(document.documentElement).getPropertyValue(CSS_VAR);
  return Number.parseInt(raw, 10) || DEFAULT_WIDTH;
}

function writeWidth(width: number) {
  document.documentElement.style.setProperty(CSS_VAR, `${clamp(width)}px`);
}

function onPointerMove(e: PointerEvent) {
  if (!resizing) return;
  const delta = e.clientX - startX;
  if (Math.abs(delta) > 2) moved = true;
  writeWidth(startWidth + delta);
}

function stopResize() {
  if (!resizing) return;
  resizing = false;
  window.removeEventListener("pointermove", onPointerMove);
  window.removeEventListener("pointerup", stopResize);
  window.removeEventListener("pointercancel", stopResize);
  // 移除 `sidebar-resizing` 后宽度过渡动画会恢复，双击/折叠仍保持顺滑
  document.body.classList.remove("sidebar-resizing");
  if (moved) localStorage.setItem(STORAGE_KEY, String(readWidth()));
}

/** 手柄按下：接管后续 pointermove，并临时关闭宽度过渡以保证跟手 */
function onResizeStart(e: PointerEvent) {
  // 仅响应鼠标左键（触摸/笔同样满足 button === 0）
  // 注意：这里不能调用 preventDefault()——它会阻断浏览器派发 mousedown，
  // 连带 dblclick 失效（双击恢复默认就打不开了），防选中改由
  // body.sidebar-resizing 上的 user-select: none 负责
  if (e.button !== 0) return;
  resizing = true;
  moved = false;
  startX = e.clientX;
  startWidth = readWidth();
  document.body.classList.add("sidebar-resizing");
  // 监听挂在 window 上，鼠标拖出侧栏或窗口外也能继续调整
  window.addEventListener("pointermove", onPointerMove);
  window.addEventListener("pointerup", stopResize);
  window.addEventListener("pointercancel", stopResize);
}

/** 双击手柄恢复默认宽度 */
function resetWidth() {
  writeWidth(DEFAULT_WIDTH);
  localStorage.removeItem(STORAGE_KEY);
}

export function useSidebarResize() {
  restoreSidebarWidth();

  return { onResizeStart, resetWidth };
}

/**
 * 从本地恢复上次拖拽的宽度。
 * 在 main.ts 中尽早调用，避免首屏先按默认宽度渲染再跳变成上次宽度。
 */
export function restoreSidebarWidth() {
  if (restored || typeof window === "undefined") return;
  restored = true;
  const saved = Number.parseInt(localStorage.getItem(STORAGE_KEY) ?? "", 10);
  if (saved) writeWidth(saved);
}
