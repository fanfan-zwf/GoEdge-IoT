/**
 * 多选状态。
 *
 * webtopo-svg-edit 只支持单选：globalStore.handle_svg_info 只有一个 {info, index}，
 * 点第二个图元就把第一个顶掉。本页的多选是叠加在它上面的概念——一个 id 集合
 * 加一个「主选中项」（最后点的那个，对齐/等尺寸/等间距都以它为基准）。
 *
 * 维护方式：画布容器的 mousedown 捕获阶段先算好新集合（此时编辑器的
 * onSvgMouseDown 还没跑），不依赖 handle_svg_info 的变化，点已选中的图元也能
 * 正常取消。编辑器自己的单选状态与集合各走各的：属性面板永远编辑主选中项。
 */
import { effectScope, reactive, watch } from "vue";
import type { WebtopoDoneJsonItem } from "webtopo-svg-edit";
import { liveItems, selectedItem } from "./store";
import { offsetBy } from "./arrange";

interface SelectionState {
  ids: string[];
  /** 主选中项 id：批量操作的基准 */
  primaryId: string;
}

const state = reactive<SelectionState>({ ids: [], primaryId: "" });

/** 拖动联动的基准快照：mousedown 时记下，mouseup 清掉 */
let dragBase: {
  primaryX: number;
  primaryY: number;
  others: Array<{ item: WebtopoDoneJsonItem; x: number; y: number }>;
} | null = null;

/** 两个页面级 watcher 只装一次，路由来回切不会重复叠；宿主 scope 不随页面销毁，
 *  否则第二次进编辑页时标志位已置真、watcher 却已跟着旧实例释放了。 */
const hostScope = effectScope(true);
let dragWatched = false;
let selWatched = false;

export function selectionState(): SelectionState {
  return state;
}

export function selectedItems(): WebtopoDoneJsonItem[] {
  const set = new Set(state.ids);
  return liveItems().filter(it => set.has(it.id));
}

export function primaryItem(): WebtopoDoneJsonItem | null {
  const id = state.primaryId;
  return id ? (liveItems().find(it => it.id === id) ?? null) : null;
}

/** 基准几何取主选中项；主项没了就退第一个 */
export function baseItem(): WebtopoDoneJsonItem | null {
  return primaryItem() ?? selectedItems()[0] ?? null;
}

export function clearSelection(): void {
  state.ids = [];
  state.primaryId = "";
}

/** 只换主选中项（集合不变）：点已选中的图元时先保住多选，松手没拖动再收成单选 */
export function setPrimary(id: string): void {
  if (id && state.ids.includes(id)) state.primaryId = id;
}

export function setSelection(items: WebtopoDoneJsonItem[], primary?: string): void {
  state.ids = items.map(i => i.id);
  state.primaryId = primary ?? items[items.length - 1]?.id ?? "";
}

/** 图元所属组 id；空字符串表示没组合 */
export function groupKeyOf(item: WebtopoDoneJsonItem | null): string {
  const raw = item?.group;
  return typeof raw === "string" ? raw.trim() : "";
}

/** 某组的全部成员（按画布顺序） */
export function groupMembersOf(gid: string): WebtopoDoneJsonItem[] {
  if (!gid) return [];
  return liveItems().filter(it => groupKeyOf(it) === gid);
}

/** 点一个 id 应落进集合的全部 id：组内图元整组联动（上位机的组选择习惯） */
function idsAt(id: string): string[] {
  const item = liveItems().find(it => it.id === id) ?? null;
  const gid = groupKeyOf(item);
  if (!gid) return [id];
  const members = groupMembersOf(gid).map(it => it.id);
  return members.length ? members : [id];
}

/** 整组选中（组属性里“选中成员”用到） */
export function selectGroup(gid: string): void {
  const members = groupMembersOf(gid);
  if (!members.length) return;
  state.ids = members.map(it => it.id);
  state.primaryId = state.ids[0];
}

/**
 * 画布按下时更新集合。
 * id 为 null 表示点在空白处（无修饰键才清空，Ctrl 点空白保留当前集合）。
 * 组内图元整组进出：点中一个等于点中整组，Ctrl 再点一次整组取消。
 */
export function pressAt(id: string | null, additive: boolean): void {
  if (!id) {
    if (!additive) clearSelection();
    return;
  }
  const ids = idsAt(id);
  if (!additive) {
    state.ids = ids;
    state.primaryId = id;
    return;
  }
  const allIn = ids.every(x => state.ids.includes(x));
  if (allIn) {
    const drop = new Set(ids);
    state.ids = state.ids.filter(x => !drop.has(x));
    if (drop.has(state.primaryId)) state.primaryId = state.ids[state.ids.length - 1] ?? "";
    return;
  }
  const have = new Set(state.ids);
  for (const x of ids) if (!have.has(x)) state.ids.push(x);
  state.primaryId = id;
}

/** 图元被删掉/画面重载后清理失效 id */
export function pruneSelection(): void {
  const alive = new Set(liveItems().map(i => i.id));
  const next = state.ids.filter(id => alive.has(id));
  if (next.length !== state.ids.length) state.ids = next;
  if (state.primaryId && !alive.has(state.primaryId)) {
    state.primaryId = next[next.length - 1] ?? "";
  }
}

/**
 * 开始整组拖动：记下主项与其余成员的起点。
 * 之后编辑器只改主项的 x/y，watch 会把同样的位移补给其他成员。
 */
export function beginGroupDrag(): void {
  dragBase = null;
  if (state.ids.length < 2) return;
  const p = primaryItem();
  if (!p) return;
  dragBase = {
    primaryX: Number(p.x) || 0,
    primaryY: Number(p.y) || 0,
    others: selectedItems()
      .filter(i => i.id !== p.id)
      .map(i => ({ item: i, x: Number(i.x) || 0, y: Number(i.y) || 0 }))
  };
}

export function endGroupDrag(): void {
  dragBase = null;
}

/**
 * 抑制一次编辑器选中回声。
 * 画布的 mousedown 是同步派发的：本页先把集合算好，紧接着编辑器自己的
 * onSvgMouseDown 会把 handle_svg_info 改成被点的那个图元，watchEditorSelection
 * 会把它当成外部变化把集合又改回去（Ctrl 取消选中时尤其明显）。
 * 标记只在当前事件任务结束时自动失效，所以用微任务清零。
 */
let echoMute = 0;
export function muteEditorEcho(): void {
  echoMute += 1;
  queueMicrotask(() => {
    echoMute = Math.max(0, echoMute - 1);
  });
}

/** 主项坐标变化时把位移同步给其余成员（只装一次，页面级单例） */
export function watchGroupDrag(): void {
  if (dragWatched) return;
  dragWatched = true;
  hostScope.run(() => {
    watch(
      () => {
        const p = primaryItem();
        return p ? `${Number(p.x) || 0}|${Number(p.y) || 0}` : "";
      },
      () => {
        if (!dragBase) return;
        const p = primaryItem();
        if (!p) return;
        const dx = (Number(p.x) || 0) - dragBase.primaryX;
        const dy = (Number(p.y) || 0) - dragBase.primaryY;
        if (!dx && !dy) return;
        for (const o of dragBase.others) {
          offsetBy(o.item, dx - ((Number(o.item.x) || 0) - o.x), dy - ((Number(o.item.y) || 0) - o.y));
        }
      },
      { flush: "sync" }
    );
  });
}

/**
 * 编辑器选中项变了就跟着刷新集合（点图元、键盘切层、新增实例自动选中都会走到）。
 * mousedown 已经算过一遍的点击不会重复处理：pressAt 与这里的结果一致。
 */
export function watchEditorSelection(): void {
  if (selWatched) return;
  selWatched = true;
  hostScope.run(() => {
    watch(
      () => selectedItem() as WebtopoDoneJsonItem | null,
      info => {
        if (echoMute > 0) return;
        if (!info) {
          clearSelection();
          return;
        }
        // 集合里没有它才补进去（编辑器可能自己改了选中：新增实例自动选中、右键菜单切层）
        if (!state.ids.includes(info.id)) {
          const ids = idsAt(info.id);
          state.ids = ids;
          state.primaryId = info.id;
        }
      },
      { flush: "sync" }
    );
  });
}