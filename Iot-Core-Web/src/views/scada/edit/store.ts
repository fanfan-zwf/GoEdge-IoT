/**
 * 编辑器状态：画面元信息、画布参数、绑定文件、点位元信息、选中快照、历史栈状态位。
 *
 * 边界划清：
 *   · SVG 的真相在画布 DOM 里（canvas.ts），这里只放"画布之外"的数据；
 *   · 撤销栈的正文（序列化快照）放在页面里的非响应式实例上，store 只存
 *     canUndo / canRedo / 两个标签，避免把几十 KB 的字符串塞进响应式代理；
 *   · 绑定文件是纯 JSON，放 store 里由面板直接读写，页面在操作结束后调 commit() 压栈。
 */
import { computed, reactive, ref } from "vue";
import { defineStore } from "pinia";
import type {
  BindingFile,
  PointItem,
  PropBindingEntry,
  PropValueType,
  ScadaAction,
  ScadaEventBinding,
  ScadaEventType,
  ScadaHoverEffect,
  StageConfig
} from "../types/view-config";
import { DEFAULT_STAGE, emptyBinding, emptyBindingFile } from "../types/view-config";
import type { SelectionInfo } from "./canvas";
import { cloneBinding } from "./history";
import type { BindingIssue } from "../utils/validator";
import { validateBindingFile } from "../utils/validator";
import type { ScadaSceneContent, ScadaSceneStatus } from "@/api/config";
import { bareScadaTag, buildScadaTag, scadaTagCollector } from "@/utils/scadaTag";
import { defaultBindingValue } from "../utils/prop-meta";

/** 画面元信息：id/项目/编码/名称/状态/版本，编辑器顶栏与保存接口共用 */
export interface EditorMeta {
  id: number;
  projectId: number;
  projectCode: string;
  sceneCode: string;
  sceneName: string;
  status: ScadaSceneStatus;
  versionNo: number;
  publishedAt: string;
}

/** 空选中态：面板据此渲染“未选中”占位 */
const EMPTY_SELECTION: SelectionInfo = {
  ids: [],
  baseId: "",
  type: null,
  title: "",
  attrs: {},
  box: null,
  isBackground: false,
  movable: false,
  resizable: false
};

/** 新建一伤空元信息（草稿态、未入库） */
function defaultMeta(): EditorMeta {
  return {
    id: 0,
    projectId: 0,
    projectCode: "",
    sceneCode: "",
    sceneName: "",
    status: "draft",
    versionNo: 0,
    publishedAt: ""
  };
}

/** 服务端回来的 binding 可能是 null / 缺字段，这里补齐三条不变量再用 */
export function normalizeBindingFile(raw: unknown, sceneCode: string): BindingFile {
  const src = (raw && typeof raw === "object" ? raw : {}) as Partial<BindingFile>;
  const list = Array.isArray(src.bindings) ? src.bindings : [];
  return {
    version: src.version || "1.0",
    sceneCode: src.sceneCode || sceneCode,
    points: Array.isArray(src.points) ? src.points : [],
    bindings: list.map(entry => ({
      ...entry,
      conditions: Array.isArray(entry?.conditions) ? entry.conditions : [],
      default: entry?.default ?? ""
    })),
    events: Array.isArray(src.events) ? src.events : undefined,
    hovers: Array.isArray(src.hovers) ? src.hovers.filter(item => item?.elementId) : undefined,
    runtime: src.runtime
  };
}

export const useScadaEditorStore = defineStore("scada-editor", () => {
  /* ------------------------------ 画面 ------------------------------ */

  const meta = reactive<EditorMeta>(defaultMeta());
  /** 画布参数：宽、高、背景色（与 stage 接口对应） */
  const stage = reactive<StageConfig>({ ...DEFAULT_STAGE });
  /** 绑定文件：点位清单 + 属性绑定 + 事件绑定 */
  const binding = ref<BindingFile>(emptyBindingFile(""));
  /** 画布当前元素 id 列表（校验用，同时供全选计数） */
  const elementIds = ref<string[]>([]);

  /** 点位元信息：key 为裸 tag，本地累积（选点回填 + 画面自带清单预填） */
  const points = ref<PointItem[]>([]);

  /* ------------------------------ 编辑器 ------------------------------ */

  /** 当前选中图元的信息快照（属性面板数据源） */
  const selection = ref<SelectionInfo>({ ...EMPTY_SELECTION, ids: [], attrs: {} });
  /** 是否有未保存修改 */
  const dirty = ref(false);
  /** 保存中开关 */
  const saving = ref(false);
  /** 画布缩放比例 */
  const zoom = ref(1);
  /** 是否显示网格 */
  const gridVisible = ref(true);
  /** 网格尺寸（px） */
  const gridSize = ref(20);

  /** 撤销栈状态位（正文在页面里，见文件头注释） */
  const canUndo = ref(false);
  const canRedo = ref(false);
  const undoLabel = ref("");
  const redoLabel = ref("");

  /* ------------------------------ 派生 ------------------------------ */

  /** 裸 tag → 点位元信息 的索引（选点、类型判断、tag 升级都靠它） */
  const pointDict = computed<Record<string, PointItem>>(() => {
    const map: Record<string, PointItem> = {};
    for (const item of points.value) map[item.tag] = item;
    return map;
  });

  /**
   * 把裸 tag 补成 `[采集器]tag`：自带前缀时原样返回，否则用本地元信息的归属兜底。
   * 绑定面板的显示、手输回填与老数据升级都走这里，保证面板里看到的永远是规范形态。
   */
  function boundTag(raw: string): string {
    const text = String(raw ?? "").trim();
    if (!text || scadaTagCollector(text)) return text;
    const collectorId = pointDict.value[text]?.collectorId;
    return collectorId ? buildScadaTag(collectorId, text) : text;
  }

  /** 当前画面的全部校验问题（绑定 + 事件 + 元素存在性） */
  const issues = computed<BindingIssue[]>(() => validateBindingFile(binding.value, elementIds.value, points.value));

  const errorCount = computed(() => issues.value.filter(item => item.level === "error").length);
  /** 告警级问题数 */
  const warnCount = computed(() => issues.value.filter(item => item.level === "warn").length);

  /** 已被绑定的去重点位数（顶栏统计用，含事件写值点位） */
  const boundPointCount = computed(() => {
    const tags = new Set<string>();
    for (const entry of binding.value.bindings) if (entry.tag) tags.add(entry.tag);
    for (const ev of binding.value.events ?? []) {
      for (const action of ev.actions ?? []) if (action.tag) tags.add(action.tag);
    }
    return tags.size;
  });

  /** 当前选中元素上的事件（事件面板用） */
  const selectionEvents = computed<ScadaEventBinding[]>(() => {
    const base = selection.value.baseId;
    if (!base) return [];
    return binding.value.events?.filter(ev => ev.elementId === base) ?? [];
  });

  /** 当前选中元素的悬停罩染色：空串表示默认「颜色变深」 */
  const selectionHoverColor = computed(() => {
    const base = selection.value.baseId;
    if (!base) return "";
    return binding.value.hovers?.find(item => item.elementId === base)?.color ?? "";
  });

  /** 当前选中元素上的绑定（面板用） */
  const selectionBindings = computed<PropBindingEntry[]>(() => {
    const base = selection.value.baseId;
    if (!base) return [];
    return binding.value.bindings.filter(entry => entry.elementId === base);
  });

  /* ------------------------------ 画面读写 ------------------------------ */

  /**
   * 把画面自带的点位清单并入本地元信息。
   * 字典已移除：打开画面时这份清单是选点下拉、类型适配与写权限的唯一来源。
   */
  function mergePointMeta(file: BindingFile): void {
    for (const ref of file.points ?? []) {
      const bare = bareScadaTag(ref.tag);
      if (!bare) continue;
      upsertPointMeta({
        tag: bare,
        pointName: ref.pointName || bare,
        dataType: ref.dataType || "string",
        unit: ref.unit,
        group: ref.group,
        collectorId: scadaTagCollector(ref.tag) || ref.collectorId,
        accessMode: ref.accessMode
      });
    }
  }

  /** 加载一幅画面：元信息/画布参数/绑定文件全部替换，并升级老数据的 tag 形态 */
  function applyScene(content: ScadaSceneContent): void {
    meta.id = content.id ?? 0;
    meta.projectId = content.projectId ?? 0;
    meta.projectCode = content.projectCode ?? "";
    meta.sceneCode = content.sceneCode ?? "";
    meta.sceneName = content.sceneName ?? "";
    meta.status = content.status ?? "draft";
    meta.versionNo = content.versionNo ?? 0;
    meta.publishedAt = content.publishedAt ?? "";

    const st = content.stage ?? DEFAULT_STAGE;
    stage.width = Math.max(1, Math.round(st.width || DEFAULT_STAGE.width));
    stage.height = Math.max(1, Math.round(st.height || DEFAULT_STAGE.height));
    stage.bgColor = st.bgColor || DEFAULT_STAGE.bgColor;

    binding.value = normalizeBindingFile(content.binding, meta.sceneCode);
    points.value = [];
    mergePointMeta(binding.value);
    // 老数据兼容：裸 tag 能查到采集器归属时升级为 `[采集器]tag`，面板显示与运行路由统一
    for (const entry of binding.value.bindings) if (entry.tag) entry.tag = boundTag(entry.tag);
    for (const ev of binding.value.events ?? []) {
      for (const action of ev.actions ?? []) if (action.tag) action.tag = boundTag(action.tag);
    }
    elementIds.value = [];
    selection.value = { ...EMPTY_SELECTION, ids: [], attrs: {} };
    dirty.value = false;
  }

  /** 新建画面：没有服务端 id，保存时由后端分配 */
  function resetScene(init: { projectId: number; projectCode: string; sceneCode: string; sceneName: string; stage: StageConfig }): void {
    Object.assign(meta, defaultMeta(), {
      projectId: init.projectId,
      projectCode: init.projectCode,
      sceneCode: init.sceneCode,
      sceneName: init.sceneName,
      status: "draft"
    });
    stage.width = init.stage.width;
    stage.height = init.stage.height;
    stage.bgColor = init.stage.bgColor;
    binding.value = emptyBindingFile(init.sceneCode);
    points.value = [];
    elementIds.value = [];
    selection.value = { ...EMPTY_SELECTION, ids: [], attrs: {} };
    dirty.value = true;
  }

  /** 改元信息（局部覆盖） */
  function setMeta(patch: Partial<EditorMeta>): void {
    Object.assign(meta, patch);
  }

  /** 改画布参数：宽高取整并保证 ≥ 1 */
  function setStage(patch: Partial<StageConfig>): void {
    if (patch.width !== undefined) stage.width = Math.max(1, Math.round(patch.width));
    if (patch.height !== undefined) stage.height = Math.max(1, Math.round(patch.height));
    if (patch.bgColor !== undefined) stage.bgColor = patch.bgColor;
  }

  /** 用外部绑定文件整体替换（先规范化再合并点位元信息） */
  function setBindingFile(file: BindingFile, sceneCode = meta.sceneCode): void {
    binding.value = normalizeBindingFile(file, sceneCode);
    mergePointMeta(binding.value);
  }

  /** 用快照里的绑定文件替换（撤销/重做走这条，必须先深拷贝） */
  function replaceBindingFile(file: BindingFile): void {
    binding.value = cloneBinding(file);
    mergePointMeta(binding.value);
  }

  /** 同步画布当前元素 id 列表（装载/增删后调） */
  function setElementIds(ids: string[]): void {
    elementIds.value = [...ids];
  }

  /**
   * 选点器回填或画面清单预填：把元信息并入本地副本。
   * 同裸 tag 已存在时只补空字段，不覆盖先前的单位/分组/显示名。
   */
  function upsertPointMeta(item: PointItem): void {
    const bare = item.tag;
    if (!bare) return;
    const index = points.value.findIndex(row => row.tag === bare);
    if (index < 0) {
      points.value.push(item);
      return;
    }
    const cur = points.value[index];
    points.value.splice(index, 1, {
      ...cur,
      pointName: cur.pointName || item.pointName,
      dataType: cur.dataType || item.dataType,
      unit: cur.unit || item.unit,
      collectorId: cur.collectorId || item.collectorId,
      accessMode: cur.accessMode || item.accessMode
    });
  }

  /** 记录选中信息（画布选中变化时由页面写入） */
  function setSelection(info: SelectionInfo): void {
    selection.value = info;
  }

  /** 标记有未保存修改 */
  function markDirty(): void {
    dirty.value = true;
  }

  /** 标记已保存（清脏标记） */
  function markClean(): void {
    dirty.value = false;
  }

  /** 同步撤销/重做可用性与操作名（历史栈正文在页面里） */
  function setHistoryState(next: { canUndo: boolean; canRedo: boolean; undoLabel: string; redoLabel: string }): void {
    canUndo.value = next.canUndo;
    canRedo.value = next.canRedo;
    undoLabel.value = next.undoLabel;
    redoLabel.value = next.redoLabel;
  }

  /* ------------------------------ 绑定读写 ------------------------------ */

  /** 查某元素某属性的绑定条目 */
  function getEntry(elementId: string, prop: string): PropBindingEntry | undefined {
    return binding.value.bindings.find(entry => entry.elementId === elementId && entry.prop === prop);
  }

  /** 开启绑定：已存在就原样返回，不存在则按目标类型造一条空绑定 */
  function ensureEntry(elementId: string, prop: string, targetType: PropValueType): PropBindingEntry {
    const existed = getEntry(elementId, prop);
    if (existed) return existed;
    const entry: PropBindingEntry = {
      elementId,
      prop,
      ...emptyBinding(targetType, defaultBindingValue(prop, targetType)),
      enabled: true
    };
    binding.value.bindings.push(entry);
    return entry;
  }

  /** 写入/替换一条绑定（同元素同属性唯一） */
  function upsertEntry(entry: PropBindingEntry): void {
    const index = binding.value.bindings.findIndex(item => item.elementId === entry.elementId && item.prop === entry.prop);
    if (index >= 0) binding.value.bindings.splice(index, 1, entry);
    else binding.value.bindings.push(entry);
  }

  /** 删除某元素某属性的绑定 */
  function removeEntry(elementId: string, prop: string): void {
    binding.value.bindings = binding.value.bindings.filter(item => !(item.elementId === elementId && item.prop === prop));
  }

  /** 图元被删除：连带清掉它的属性绑定与交互事件 */
  function removeElementBindings(ids: string[]): void {
    if (!ids.length) return;
    const set = new Set(ids);
    binding.value.bindings = binding.value.bindings.filter(item => !set.has(item.elementId));
    if (binding.value.events?.length) {
      binding.value.events = binding.value.events.filter(item => !set.has(item.elementId));
    }
    if (binding.value.hovers?.length) {
      binding.value.hovers = binding.value.hovers.filter(item => !set.has(item.elementId));
      if (!binding.value.hovers.length) binding.value.hovers = undefined;
    }
  }

  /** 图元复制/粘贴：按新旧 id 映射复制绑定与事件 */
  function duplicateElementBindings(copies: Array<{ from: string; to: string }>): void {
    if (!copies.length) return;
    const map = new Map(copies.map(item => [item.from, item.to]));
    const cloned: PropBindingEntry[] = [];
    for (const entry of binding.value.bindings) {
      const nextId = map.get(entry.elementId);
      if (!nextId) continue;
      const copy = JSON.parse(JSON.stringify(entry)) as PropBindingEntry;
      copy.elementId = nextId;
      cloned.push(copy);
    }
    binding.value.bindings.push(...cloned);

    const events = binding.value.events;
    if (events?.length) {
      const extra: ScadaEventBinding[] = [];
      for (const ev of events) {
        const nextId = map.get(ev.elementId);
        if (!nextId) continue;
        extra.push({
          ...ev,
          elementId: nextId,
          // 动作里的 prompt 是对象，浅拷贝会让副本与原图元共用同一份输入框参数
          actions: ev.actions.map(action => ({ ...action, prompt: action.prompt ? { ...action.prompt } : undefined }))
        });
      }
      binding.value.events = [...events, ...extra];
    }

    // 悬停配色跟随图元一起复制
    const hovers = binding.value.hovers;
    if (hovers?.length) {
      const extraHover: ScadaHoverEffect[] = [];
      for (const item of hovers) {
        const nextId = map.get(item.elementId);
        if (nextId) extraHover.push({ ...item, elementId: nextId });
      }
      if (extraHover.length) binding.value.hovers = [...hovers, ...extraHover];
    }
  }

  /* ------------------------------ 事件读写 ------------------------------ */

  /** 查某元素某种事件的绑定 */
  function getEvent(elementId: string, event: ScadaEventType): ScadaEventBinding | undefined {
    return binding.value.events?.find(ev => ev.elementId === elementId && ev.event === event);
  }

  /** 新增一种事件（同元素同触发方式只允许一条） */
  function addEvent(elementId: string, event: ScadaEventType): void {
    if (!elementId || getEvent(elementId, event)) return;
    if (!binding.value.events) binding.value.events = [];
    binding.value.events.push({ elementId, event, actions: [] });
  }

  /** 删除整个事件（连同它的全部动作） */
  function removeEvent(elementId: string, event: ScadaEventType): void {
    if (!binding.value.events?.length) return;
    binding.value.events = binding.value.events.filter(ev => !(ev.elementId === elementId && ev.event === event));
    if (!binding.value.events.length) binding.value.events = undefined;
    // 最后一个事件删掉后悬停反馈也没意义了，顺手清理，避免脏配置
    if (!binding.value.events?.some(ev => ev.elementId === elementId) && binding.value.hovers?.length) {
      binding.value.hovers = binding.value.hovers.filter(item => item.elementId !== elementId);
      if (!binding.value.hovers.length) binding.value.hovers = undefined;
    }
  }

  /** 往事件里追加一个动作 */
  function addEventAction(elementId: string, event: ScadaEventType, action: ScadaAction): void {
    const ev = getEvent(elementId, event);
    if (ev) ev.actions.push(action);
  }

  /** 替换事件里指定下标的动作 */
  function updateEventAction(elementId: string, event: ScadaEventType, index: number, action: ScadaAction): void {
    const ev = getEvent(elementId, event);
    if (!ev || index < 0 || index >= ev.actions.length) return;
    ev.actions.splice(index, 1, action);
  }

  /** 删除事件里的一个动作 */
  function removeEventAction(elementId: string, event: ScadaEventType, index: number): void {
    const ev = getEvent(elementId, event);
    if (!ev || index < 0 || index >= ev.actions.length) return;
    ev.actions.splice(index, 1);
  }

  /** 调整动作顺序：dir=-1 上移，1 下移 */
  function moveEventAction(elementId: string, event: ScadaEventType, index: number, dir: -1 | 1): void {
    const ev = getEvent(elementId, event);
    if (!ev) return;
    const target = index + dir;
    if (target < 0 || target >= ev.actions.length) return;
    const [item] = ev.actions.splice(index, 1);
    ev.actions.splice(target, 0, item);
  }

  /**
   * 设置元素悬停时的罩染色；空值表示恢复默认「整图变深」。
   * 只有配置了事件的元素才有悬停反馈，颜色随 binding.hovers 一起存盘。
   */
  function setHoverColor(elementId: string, color?: string): void {
    if (!elementId) return;
    const next = String(color ?? "").trim();
    const rest = (binding.value.hovers ?? []).filter(item => item.elementId !== elementId);
    binding.value.hovers = next ? [...rest, { elementId, color: next }] : rest;
    if (!binding.value.hovers.length) binding.value.hovers = undefined;
  }

  /**
   * 保存前刷新 binding.points 冗余清单：运行时据此预订阅并建运行时字典。
   * 元信息来自编辑器本地累积，没有元信息的点位只落 tag 与保守的只读默认值。
   */
  function syncPointRefs(): void {
    const tags = new Set<string>();
    for (const entry of binding.value.bindings) if (entry.tag) tags.add(entry.tag);
    for (const ev of binding.value.events ?? []) {
      for (const action of ev.actions ?? []) if (action.tag) tags.add(action.tag);
    }
    // 绑定 tag 带 `[采集器]` 前缀，本地元信息 key 恒为裸 tag；tag 原文照存，运行期直接路由
    binding.value.points = Array.from(tags).map(tag => {
      const item = pointDict.value[bareScadaTag(tag)];
      const ref: BindingFile["points"][number] = {
        tag,
        pointName: item?.pointName || tag,
        dataType: item?.dataType ?? "string"
      };
      if (item?.unit) ref.unit = item.unit;
      if (item?.group) ref.group = item.group;
      const collectorId = item?.collectorId || scadaTagCollector(tag);
      if (collectorId) ref.collectorId = collectorId;
      if (item?.accessMode) ref.accessMode = item.accessMode;
      return ref;
    });
  }

  /** 点位选项（下拉）：取值与显示都用带采集器前缀的规范 tag，名称只作副标题 */
  const pointOptions = computed(() =>
    points.value.map(item => {
      const tag = buildScadaTag(item.collectorId ?? "", item.tag);
      return {
        tag,
        label: tag,
        name: item.pointName && item.pointName !== item.tag && item.pointName !== tag ? item.pointName : "",
        dataType: item.dataType,
        unit: item.unit ?? ""
      };
    })
  );

  return {
    // 画面
    meta,
    stage,
    binding,
    elementIds,
    points,
    pointDict,
    pointOptions,
    // 编辑器
    selection,
    dirty,
    saving,
    zoom,
    gridVisible,
    gridSize,
    canUndo,
    canRedo,
    undoLabel,
    redoLabel,
    issues,
    errorCount,
    warnCount,
    boundPointCount,
    selectionBindings,
    selectionEvents,
    selectionHoverColor,
    // 动作
    applyScene,
    resetScene,
    setMeta,
    setStage,
    setBindingFile,
    replaceBindingFile,
    setElementIds,
    upsertPointMeta,
    boundTag,
    setSelection,
    markDirty,
    markClean,
    setHistoryState,
    getEntry,
    ensureEntry,
    upsertEntry,
    removeEntry,
    removeElementBindings,
    duplicateElementBindings,
    getEvent,
    addEvent,
    removeEvent,
    addEventAction,
    updateEventAction,
    removeEventAction,
    moveEventAction,
    setHoverColor,
    syncPointRefs
  };
});
