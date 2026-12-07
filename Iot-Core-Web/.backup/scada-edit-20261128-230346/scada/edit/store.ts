/**
 * 编辑器状态桥接。
 *
 * webtopo-svg-edit 只公开了 setGraphNodeJson（整体替换画布），既没有"读当前画布"的入口，
 * 也没有"往画布上加一个实例"的公开 API —— 而这两件事编辑页都必须做：
 *   · 保存时要把画布上的 done_json 原样取回来喂给转换器；
 *   · 自研调色板要能加实例（官方左侧组件库 Object.seal，注册不进去，P0 已实测）。
 *
 * 该包把 pinia 当 external（dist 头部是 import { ... } from "pinia"），而 pnpm-workspace.yaml
 * 已用 overrides 把全树锁到宿主那一份 pinia，所以它的 store 就注册在宿主 pinia 实例里，
 * 按 store id 取出来即可同时做到"读实时值"与"调它自己的 action"。
 *
 * 两个前提写在脸上，任一变了这里会拿到 undefined：
 *   1) 全树只有一份 pinia（overrides: pinia），否则取到的是空壳；
 *   2) 包内的 store id 字面量（dist 里 defineStore("global-store") 等三处）。
 * 取不到时页面显式降级为"请用编辑器自带的保存按钮"，绝不静默产出半成品画面。
 *
 * setGraphNodeJson 传"带 id 的单个对象"是追加、传数组是整体替换（dist 里 setDoneJson
 * 用 isOfType(done_json, "id") 分两支）；这里优先直接调 store 的同一个 action，
 * 拿不到 store 才退回公开方法，两条路的副作用完全一致。
 */
import type { WebtopoDataModel, WebtopoDoneJsonItem } from "webtopo-svg-edit";
import type { CanvasSize } from "./canvas-size";
import { normalizeCanvasSize } from "./canvas-size";
import { store as pinia } from "@/store";

const GLOBAL_STORE = "global-store";
const CONFIG_STORE = "config-store";
const LAYOUT_STORE = "svgedit-layout-store";
const HISTORY_STORE = "edit-private-store";

 
type AnyStore = Record<string, any>;

function pickStore(id: string): AnyStore | null {
  // _s 是 pinia 的实例注册表（DevTools 也走它）；宿主 pinia 实例是自己的，不依赖 activePinia 时序
  const map = (pinia as any)?._s as Map<string, AnyStore> | undefined;
  return map?.get(id) ?? null;
}

function globalStore(): AnyStore | null {
  return pickStore(GLOBAL_STORE);
}

/** 编辑器是否已经把画布 store 注册进来（挂载完成前会短暂取不到） */
export function editorStoreReady(): boolean {
  return !!globalStore() && Array.isArray(globalStore()!.done_json);
}

/**
 * 画布实例的实时引用（store 里的响应式数组本体，不是副本）。
 * 规则面板要据此列 uid 下拉，所以在 computed / 模板里调用才能跟着画布变动刷新；
 * 调用方只读不写。
 */
export function liveItems(): WebtopoDoneJsonItem[] {
  const gs = globalStore();
  return gs && Array.isArray(gs.done_json) ? (gs.done_json as WebtopoDoneJsonItem[]) : [];
}

/**
 * 当前选中的实例（编辑器右侧属性面板编辑的就是它）。
 * 在 computed 里调用，点选图元时会跟着 handle_svg_info 一起刷新。
 */
export function selectedItem(): WebtopoDoneJsonItem | null {
  const info = globalStore()?.handle_svg_info?.info;
  return (info as WebtopoDoneJsonItem | undefined) ?? null;
}

/**
 * 重新绑定编辑器的单选状态。图层重排会打乱 done_json 索引，
 * 而编辑器的置顶/删除等操作全靠 handle_svg_info.index，不重绑就会错位到邻居；
 * setHandleSvgInfo 传单参时会按 id 自己找新索引。
 */
export function reselectItem(item: WebtopoDoneJsonItem | null): boolean {
  const gs = globalStore();
  if (!gs || typeof gs.setHandleSvgInfo !== "function") return false;
  gs.setHandleSvgInfo(item ?? null);
  return true;
}

/**
 * 把当前画布推进编辑器历史（它自己拖拽/缩放结束时走的就是这条路）。
 * 工具栏的批量操作是直接改 done_json 里的对象，不经过编辑器的 action，
 * 不主动记一笔的话 Ctrl+Z 会退到上一次拖拽，用户以为操作被吞了。
 * 副作用要提前知道：setDoneJson 传数组会深拷贝重建 done_json，之前拿到的实例
 * 对象全部脱钩，所以最后按 id 把编辑器的单选状态重新绑回去。
 */
export function commitHistory(): boolean {
  const gs = globalStore();
  if (!gs || !Array.isArray(gs.done_json) || typeof gs.setDoneJson !== "function") return false;
  const selectedId = String(gs.handle_svg_info?.info?.id ?? "");
  gs.setDoneJson(gs.done_json);
  if (selectedId) {
    const next = (gs.done_json as WebtopoDoneJsonItem[]).find(it => it.id === selectedId) ?? null;
    if (next) gs.setHandleSvgInfo(next);
  }
  return true;
}

/**
 * 撤销 / 重做。
 *
 * 编辑器的历史栈不在公开 API 里：它自己顶栏那两个图标和 Ctrl+Z 调的是
 * edit-private-store 的 topUndoBtnClick / topRedoBtnClick，本页复用它，
 * 和编辑器共用同一份栈，不另起一套（另起会两边各退一步、互相踩）。
 * 那两个 action 会先把 is_record_history 置 false 再 setDoneJson，回放不会被记成新记录。
 *
 * 副作用与 commitHistory 相同：setDoneJson 深拷贝重建数组，选中对象全部脱钩，
 * 这里按 id 把单选重绑到新对象上；对象被撤没了就清空选中，属性面板跟着收起。
 * 返回 false 表示没有可撤销/重做的一步。
 */
export function historyStep(dir: "undo" | "redo"): boolean {
  const ps = pickStore(HISTORY_STORE);
  const gs = globalStore();
  if (!ps || !gs) return false;
  const undo = dir === "undo";
  const action = undo ? "topUndoBtnClick" : "topRedoBtnClick";
  if (typeof ps[action] !== "function") return false;
  if (!(undo ? ps.getTopBtnUndoStatus : ps.getTopBtnRedoStatus)) return false;
  const selectedId = String(gs.handle_svg_info?.info?.id ?? "");
  ps[action]();
  if (!selectedId) return true;
  const next = (gs.done_json as WebtopoDoneJsonItem[]).find(it => it.id === selectedId) ?? null;
  gs.setHandleSvgInfo(next);
  return true;
}

/** 还有没有可撤销的一步（与编辑器顶栏图标读同一个 getter，放在 computed 里就是实时的） */
export function canUndo(): boolean {
  return !!pickStore(HISTORY_STORE)?.getTopBtnUndoStatus;
}

export function canRedo(): boolean {
  return !!pickStore(HISTORY_STORE)?.getTopBtnRedoStatus;
}

/**
 * 清空历史栈。
 * 编辑器把历史记在页面级私有 store 里，切画面时不会自己清；不清的话在新画面上
 * 按撤销会把上一张画面的 done_json 倒回来。清完由编辑器挂载时自己记一条基线，
 * 所以新画面一进来是「不可撤销」。
 */
export function resetHistory(): boolean {
  const ps = pickStore(HISTORY_STORE);
  if (!ps || !Array.isArray(ps.history_doneComponent)) return false;
  ps.history_doneComponent.length = 0;
  ps.history_nowindex = 0;
  ps.is_record_history = true;
  return true;
}

/**
 * 历史栈深度。上游默认只记 10 步，批量编排一次就能吃掉好几步，抬到 30；
 * 每条快照都是整份 done_json 的深拷贝，再高只费内存不见得更好用。
 */
export function setHistoryDepth(depth: number): boolean {
  const ps = pickStore(HISTORY_STORE);
  if (!ps || !Number.isFinite(depth) || depth < 1) return false;
  ps.max_record_times = Math.trunc(depth);
  return true;
}

/** 与编辑器自己的 onSave 载荷逐字段同构，可直接落 edit.json 再原样回填 */
export function snapshotModel(): WebtopoDataModel | null {
  const gs = globalStore();
  if (!gs || !Array.isArray(gs.done_json)) return null;
  const cs = pickStore(CONFIG_STORE);
  const ls = pickStore(LAYOUT_STORE);
  const clone = <T>(v: T): T => (v === undefined ? v : JSON.parse(JSON.stringify(v)));
  const fallbackConfig = {
    background_color: "#ffffff",
    scale: 1,
    position_center: { x: 0, y: 0 },
    svg_position_center: { x: 0, y: 0 }
  };
  return {
    layout_center: clone(ls?.center_offset ?? { x: 0, y: 0 }),
    config: clone(cs?.svg ?? fallbackConfig),
    done_json: clone(gs.done_json)
  };
}

export type AppendResult = "store" | "expose" | "none";

/**
 * 加一个实例。两条路都是 push，差别只在 store 那条会顺带跑一次 getBBox 回填 actual_bound；
 * expose 是官方公开方法，作为 pinia 副本被动过时的兜底，由调用方把编辑器 ref 的回调传进来。
 * 入参写成 unknown 是有意的：d.ts 把 setGraphNodeJson 声明成只收数组，
 * 而数组会被 store 归到"整体替换"分支 —— 这里要的是单对象追加，不能受那个类型约束。
 */
export function appendItem(item: WebtopoDoneJsonItem, expose?: (payload: unknown) => void): AppendResult {
  const gs = globalStore();
  if (gs && typeof gs.setDoneJson === "function") {
    gs.setDoneJson(item);
    return "store";
  }
  if (expose) {
    expose(item);
    return "expose";
  }
  return "none";
}

/** 整体替换画布（放弃编辑器现况，用于"用导入的 SVG 重建"这类操作） */
export function replaceItems(items: WebtopoDoneJsonItem[], expose?: (payload: unknown) => void): AppendResult {
  const gs = globalStore();
  if (gs && typeof gs.setDoneJson === "function") {
    gs.setDoneJson(items);
    return "store";
  }
  if (expose) {
    expose(items);
    return "expose";
  }
  return "none";
}

/** 实例 id 后缀：编辑器自己用 randomString()，这里只需保证同屏不重名 */
export function instanceId(name: string): string {
  const rand = Math.random().toString(36).slice(2, 8).padEnd(6, "0");
  return `${name}-${Date.now().toString(36).slice(-4)}${rand}`;
}

/**
 * 收起编辑器自带的左侧组件库（.side-nav.show-nav 固定 260px，默认展开）。
 * 那一列列的是上游包里的官方图元，本页只能用自研调色板加实例，留着纯属挤画布。
 * 是折叠不是卸载：ElAside 始终渲染，symbol 注入容器还在，收起后画布照样能画；
 * 只改 store 状态，编辑器顶栏那个折叠按钮依旧有效，不要用 CSS 硬藏（会把按钮变成死开关）。
 */
export function collapseLibraryNav(): boolean {
  const ls = pickStore(LAYOUT_STORE);
  if (!ls || !("left_nav" in ls)) return false;
  ls.left_nav = false;
  return true;
}

/** 读回设计尺寸：store 没挂上、或这画面从没设过，都返回 null 交给调用方兜底 */
export function getCanvasSize(): CanvasSize | null {
  return normalizeCanvasSize(pickStore(CONFIG_STORE)?.svg?.canvas_size);
}

/**
 * 写设计尺寸。这是本项目自己的字段，编辑器不认识它，只是原样带着跑
 * （原理见 types/webtopo-svg-edit.d.ts 的 canvas_size 注释）。
 * 时序要求：编辑器 onMounted 里会执行 configStore.svg = json.config 整对象赋值，
 * 所以回填工程时必须在挂载完成之后再写，先写会被那次赋值冲掉。
 */
export function setCanvasSize(size: CanvasSize): boolean {
  const cs = pickStore(CONFIG_STORE);
  if (!cs?.svg || typeof cs.svg !== "object") return false;
  cs.svg.canvas_size = { width: size.width, height: size.height };
  // 坐标原点约定：0,0 = 画布左上角（x 右正、y 下正）。老工程缺这个标记时
  // 由 index.vue 的 migrateOrigin 平移一次；写进 config 跟着工程走，免得二次迁移
  cs.svg.scada_origin = "top-left";
  // 透明度口径标记：新画面直接用 0–100 的“透明度”，从第一份工程起就带上，
  // 免得下次加载时被 migrateOpacity 当成老工程再折一次
  cs.svg.scada_opacity = "percent";
  return true;
}

/**
 * 画面级图元默认值。存 config.scada_defaults（编辑器不认识这个键，只是原样带回）：
 * 新建实例与"恢复默认"都读它，属于"本画面工程师改的默认值"，不改 prop-schema 的出厂值。
 * 返回响应式对象本体，放在 computed 里调用就能跟着改默认值刷新。
 */
export function screenDefaultsFor(name: string): Record<string, unknown> {
  const all = pickStore(CONFIG_STORE)?.svg?.scada_defaults;
  const one = all && typeof all === "object" ? all[name] : undefined;
  return one && typeof one === "object" ? (one as Record<string, unknown>) : {};
}

/** patch=null 表示清除该图元的画面默认值 */
export function setScreenDefaults(name: string, patch: Record<string, unknown> | null): boolean {
  const cs = pickStore(CONFIG_STORE);
  if (!cs?.svg || typeof cs.svg !== "object") return false;
  if (patch === null) {
    if (cs.svg.scada_defaults && typeof cs.svg.scada_defaults === "object") {
      delete cs.svg.scada_defaults[name];
    }
    return true;
  }
  if (!cs.svg.scada_defaults || typeof cs.svg.scada_defaults !== "object") {
    cs.svg.scada_defaults = {};
  }
  cs.svg.scada_defaults[name] = patch;
  return true;
}

/**
 * 组合定义表。存 config.svg.scada_groups（编辑器不认识这个键，只是原样带回）：
 * { [组 id]: { name } }，成员关系记在实例自己的 group 字段上，一处一处查得出来。
 * 返回响应式对象本体，放 computed 里调用就能跟着改组名刷新。
 */
export interface ScadaGroupMeta {
  name?: string;
}

export function scadaGroups(): Record<string, ScadaGroupMeta> {
  const all = pickStore(CONFIG_STORE)?.svg?.scada_groups;
  return all && typeof all === "object" ? (all as Record<string, ScadaGroupMeta>) : {};
}

export function setGroupMeta(gid: string, meta: ScadaGroupMeta): boolean {
  const cs = pickStore(CONFIG_STORE);
  if (!gid || !cs?.svg || typeof cs.svg !== "object") return false;
  if (!cs.svg.scada_groups || typeof cs.svg.scada_groups !== "object") cs.svg.scada_groups = {};
  cs.svg.scada_groups[gid] = meta;
  return true;
}

export function removeGroupMeta(gid: string): boolean {
  const cs = pickStore(CONFIG_STORE);
  if (!gid || !cs?.svg || typeof cs.svg !== "object") return false;
  if (cs.svg.scada_groups && typeof cs.svg.scada_groups === "object") delete cs.svg.scada_groups[gid];
  return true;
}

/**
 * 画布视口的实时变换。dist 里画布外层 g 写的是
 * translate(svg.position_center + center_offset) scale(svg.scale)，
 * 且那个 canvas svg 没有 viewBox、宽高都是 100%，所以用户单位就是屏幕像素，
 * 这几个值乘以设计尺寸就能把画布边框换算到屏幕坐标（canvas-guide.ts 用）。
 * 取值都在响应式 store 上，放进 computed 调用就能跟着平移缩放刷新。
 */
export function canvasView(): { scale: number; ox: number; oy: number } | null {
  const svg = pickStore(CONFIG_STORE)?.svg;
  const co = pickStore(LAYOUT_STORE)?.center_offset;
  const pc = svg?.position_center;
  if (!svg || !pc || !co) return null;
  const scale = Number(svg.scale);
  if (!Number.isFinite(scale) || scale <= 0) return null;
  const n = (v: unknown) => {
    const x = Number(v);
    return Number.isFinite(x) ? x : 0;
  };
  return { scale, ox: n(pc.x) + n(co.x), oy: n(pc.y) + n(co.y) };
}

/**
 * 把视口挪到"画布左上角对齐可视区左上角"。设计坐标原点 (0,0) 就是画布左上角，
 * 而外层 g 的平移量就是 (position_center + center_offset)，所以让 (0,0) 落在
 * (pad, pad) 处即可：position_center = pad - center_offset（跟画布大小无关，
 * 尺寸只决定缩放）。需要这一步是因为上游的 position_center 默认值是它 demo 里
 * 硬写的 {-333,-113}，新画面一进来就只能看见画布边框从中间穿过去。
 */
export function fitCanvasView(size: CanvasSize, viewport: { width: number; height: number }): boolean {
  const cs = pickStore(CONFIG_STORE);
  const svg = cs?.svg;
  if (!svg?.position_center || !viewport.width || !viewport.height) return false;
  const co = pickStore(LAYOUT_STORE)?.center_offset;
  const n = (v: unknown) => {
    const x = Number(v);
    return Number.isFinite(x) ? x : 0;
  };
  // 原点严格对齐 (0,0)：新图元就落在画布左上角，留边距会把它裁掉一条；
  // 缩放少算 2px，让右边/下边那条虚线边框仍能看见；只缩不放，小画布按 1:1 看
  const scale = Math.min(1, (viewport.width - 2) / size.width, (viewport.height - 2) / size.height);
  if (!Number.isFinite(scale) || scale <= 0) return false;
  svg.scale = scale;
  svg.position_center = { x: -n(co?.x), y: -n(co?.y) };
  return true;
}
