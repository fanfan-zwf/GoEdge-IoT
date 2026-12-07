/**
 * 运行时绑定执行器（v2 第 12 章的 DOM 落地层）。
 *
 * 职责边界：
 *   · 本文件只做三件事——把 SVG 挂进容器、把求值结果写进属性、把事件翻译成宿主动作；
 *   · 求值逻辑全在 evaluate.ts（纯函数），点位来源全在 point-source.ts（采集器适配）；
 *   · 不引入 svg.js、不引入 Vue，运行页只看原生 DOM（v2 12.6 的硬约束）。
 *
 * 刷新策略：
 *   · 采集服务推送：连接首帧是订阅点位的全量快照，之后只在值变化时推帧；
 *     同一 tick 内到达的多个点位合并成一次写入（batchFlushMs）；
 *   · 每条绑定记住"上次写进 DOM 的字符串"，值没变就不碰 DOM；
 *   · 过期定时器按 staleTimeoutMs 运行，但默认 0（关闭）：值帧只在变化时推，
 *     协议层 ping 保活不携带值，无变化不等于过期。断线改由 point-source.downAll()
 *     判定，页面 reset() 清值回退 invalid/default——否则断线时画面会永远停在最后一个值上，
 *     现场会误判设备仍在运行。
 */
import type {
  BindingFile,
  BindingValue,
  PointDataType,
  PointPack,
  PropBindingEntry,
  ScadaAction,
  ScadaEventType
} from "../types/view-config";
import { DEFAULT_BATCH_FLUSH_MS, DEFAULT_STALE_TIMEOUT_MS } from "../types/view-config";
import { NUMERIC_PROPS } from "../utils/prop-meta";
import { bareScadaTag } from "@/utils/scadaTag";
import { sanitizeSvg } from "./sanitize";
import { loadMediaImages, writeMediaHref } from "../utils/media-url";
import { resolveBinding } from "./evaluate";
import type { ResolveResult } from "./evaluate";

/** 运行期问题（元素断链、类型不符、事件缺参）；页面拿来做自检面板 */
export interface RunnerIssue {
  level: "error" | "warn";
  elementId: string;
  prop: string;
  /** 关联点位 tag（绑定原文，带 [采集器] 前缀）；与点位无关的问题留空 */
  tag?: string;
  msg: string;
}

/** 运行器参数：绑定文件 + 事件/告警回调 */
export interface RunnerOptions {
  binding: BindingFile;
  /** 事件动作交给宿主执行：运行时不碰路由、不碰采集器写接口 */
  onAction?: (action: ScadaAction, elementId: string) => void;
  /** 运行期告警回调；不传则只进 issues 数组 */
  onIssue?: (issue: RunnerIssue) => void;
}

/** 编译后的一条绑定 */
interface CompiledEntry {
  entry: PropBindingEntry;
  /** 目标元素；selector 存在时指向其内部子元素 */
  target: Element | null;
  /** 上次写进 DOM 的最终字符串，未变则跳过 */
  applied?: string;
}

/** 元素上挂的事件 */
interface CompiledEvent {
  elementId: string;
  event: ScadaEventType;
  actions: ScadaAction[];
}

/** 运行时支持的事件类型（与 types/view-config 一致，单独列一份便于校验） */
const EVENT_TYPES: ScadaEventType[] = ["click", "dblclick", "contextmenu"];
/** xlink 命名空间：清 xml 属性时用 removeAttributeNS */
const XLINK_NS = "http://www.w3.org/1999/xlink";
/** SVG 命名空间：运行时动态插入 style/defs 时用 */
const SVG_NS = "http://www.w3.org/2000/svg";
/** 悬停默认变深的亮度系数（<1 变深，>1 变亮） */
const HOVER_DIM_BRIGHTNESS = 0.82;
/** 自定义悬停色的罩染不透明度：留出原图明暗，文字仍然可读 */
const HOVER_TINT_OPACITY = 0.4;
/**
 * 悬停作用域自增号。
 * 主画面 + 多个弹窗会同时存在多个 SVG，各自注入的 <style> 是文档级生效的，
 * class / filter id 必须全局唯一，否则后打开的弹窗会把前面的 hover 样式顶掉。
 */
let hoverScopeSeq = 0;

/** 悬停色只接受 3/6 位 hex，避免任意字符串被拼进 CSS/filter */
function normalizeHoverColor(color: unknown): string {
  const text = String(color ?? "").trim();
  return /^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/i.test(text) ? text : "";
}

/**
 * 自定义悬停色滤镜：按 SourceAlpha 裁出目标色，再叠回原图。
 * 罩染而非整体替换，图元的明暗层次与文字对比度都保留下来。
 */
function buildHoverTintFilter(id: string, color: string): SVGFilterElement {
  const filter = document.createElementNS(SVG_NS, "filter");
  filter.setAttribute("id", id);
  filter.setAttribute("x", "-10%");
  filter.setAttribute("y", "-10%");
  filter.setAttribute("width", "120%");
  filter.setAttribute("height", "120%");
  filter.setAttribute("color-interpolation-filters", "sRGB");

  const flood = document.createElementNS(SVG_NS, "feFlood");
  flood.setAttribute("flood-color", color);
  flood.setAttribute("flood-opacity", String(HOVER_TINT_OPACITY));
  flood.setAttribute("result", "tint");

  const clip = document.createElementNS(SVG_NS, "feComposite");
  clip.setAttribute("in", "tint");
  clip.setAttribute("in2", "SourceAlpha");
  clip.setAttribute("operator", "in");
  clip.setAttribute("result", "tintClip");

  const merge = document.createElementNS(SVG_NS, "feMerge");
  for (const input of ["SourceGraphic", "tintClip"]) {
    const node = document.createElementNS(SVG_NS, "feMergeNode");
    node.setAttribute("in", input);
    merge.appendChild(node);
  }

  filter.appendChild(flood);
  filter.appendChild(clip);
  filter.appendChild(merge);
  return filter;
}

/**
 * 把结果写进 SVG 属性（v2 12.3 的三条分支）。
 * 返回错误文案（数值属性拿到非数字），合法返回 null。
 */
export function writeProp(el: Element, prop: string, value: BindingValue): string | null {
  if (prop === "text") {
    el.textContent = String(value);
    return null;
  }
  // 图片地址统一落到 SVG2 的 href：老画面里的 xlink:href 一并清掉，避免两份地址打架
  const target = prop === "xlink:href" ? "href" : prop;
  if (target === "href" && el.tagName.toLowerCase() === "image") {
    // 媒体库地址就地规范成 /download；外链 / data: 原样写入
    writeMediaHref(el, "href", String(value));
    el.removeAttribute("xlink:href");
    el.removeAttributeNS(XLINK_NS, "href");
    return null;
  }
  if (NUMERIC_PROPS.has(target)) {
    // 兜底值/无效值留空：不把空串当 0 写进去，保持画面当前值不动
    if (value === "" || value === null || value === undefined) return null;
    const n = Number(value);
    if (!Number.isFinite(n)) return `${target} 需要数字，实际为 ${String(value)}`;
    el.setAttribute(target, String(n));
    return null;
  }
  el.setAttribute(target, String(value));
  return null;
}

/**
 * 绑定执行器：一次运行页会话一个实例。
 * 生命周期：mount（挂 SVG + 编译）→ setPacks/setRawValues 反复灌值 → dispose 清场。
 */
export class BindingRunner {
  private readonly options: RunnerOptions;
  /** 已挂载的 SVG 根节点 */
  private svg: SVGSVGElement | null = null;
  /** 编译后的绑定列表（下标即脏标记的 key） */
  private compiled: CompiledEntry[] = [];
  /** tag → 受影响的绑定下标（值帧到达时只刷相关条目） */
  private byTag = new Map<string, Set<number>>();
  /** 最近一帧点位包（tag → pack） */
  private packs: Record<string, PointPack> = {};
  /** 绑定点位的数据类型（binding.points 清单）：条件比较前按它归一 */
  private pointTypes = new Map<string, PointDataType>();
  /** 编译后的事件绑定清单 */
  private events: CompiledEvent[] = [];
  /** 元素 → 它身上挂的事件（事件代理查表用） */
  private eventElements = new Map<Element, CompiledEvent[]>();
  /** 实际注册的监听器（dispose 时逐个摘除） */
  private listeners: Array<{ type: string; fn: EventListener }> = [];

  /** 待刷新的绑定下标（批量合并的缓冲） */
  private dirty = new Set<number>();
  /** 批量刷新定时器句柄（0 = 未排程） */
  private flushTimer = 0;
  /** 过期轮询定时器句柄 */
  private staleTimer = 0;
  /** 已销毁标记 */
  private disposed = false;
  /** 已上报过的问题，避免每帧刷同一条告警 */
  private reported = new Set<string>();

  /** 运行期问题清单（页面自检面板直接读它） */
  readonly issues: RunnerIssue[] = [];
  /** 值过期阈值（0 = 关闭） */
  private readonly staleTimeoutMs: number;
  /** 值帧批量提交间隔 */
  private readonly batchFlushMs: number;

  /** 构造时只读配置，不碰 DOM；真正挂载在 mount() */
  constructor(options: RunnerOptions) {
    this.options = options;
    this.staleTimeoutMs = Math.max(options.binding.runtime?.staleTimeoutMs ?? DEFAULT_STALE_TIMEOUT_MS, 0);
    this.batchFlushMs = Math.max(options.binding.runtime?.batchFlushMs ?? DEFAULT_BATCH_FLUSH_MS, 0);
  }

  /** 本画面需要订阅的点位（去重，按字典序稳定输出） */
  tags(): string[] {
    return [...this.byTag.keys()].sort();
  }

  /** 已挂载的 SVG 根节点；mount 之前为 null */
  get root(): SVGSVGElement | null {
    return this.svg;
  }

  /**
   * 挂载：净化 SVG → 注入容器 → 编译绑定 → 定位元素 → 挂事件 → 首屏刷一遍。
   * SVG 解析失败直接抛错，由页面显示"内容损坏"。
   */
  mount(rawSvg: string, container: HTMLElement): RunnerIssue[] {
    const { svg, removed, error } = sanitizeSvg(rawSvg);
    if (!svg) throw new Error(error ?? "SVG 解析失败");
    if (removed.length)
      this.report({
        level: "warn",
        elementId: "",
        prop: "",
        msg: `已清理不安全内容：${removed.slice(0, 5).join("、")}${removed.length > 5 ? " 等" : ""}`
      });

    // 画面里的图片不把 /download 挂到 DOM：`<image>` 带不了自定义请求头，
    // 原生请求只会 401。loadMediaImages 先同步换透明占位，
    // 再用全局 axios（F-User-accountToken）拉回字节转 blob URL 显示。
    container.replaceChildren(svg);
    this.svg = svg;
    void loadMediaImages(svg).catch(() => undefined);

    this.compile();
    this.resolveTargets();
    this.bindEvents();
    this.applyHoverFeedback();

    // 首屏不等推送：无数据时按 invalid/default 立刻落一版，避免画布上是编辑器留下的假值
    for (let i = 0; i < this.compiled.length; i += 1) this.dirty.add(i);
    this.flush();
    this.armStaleTimer();
    return this.issues;
  }

  /** 灌入完整点位包（含 Msg/Time，由 point-source 适配 WS 帧后给出：首帧快照 or 变化帧） */
  setPacks(list: PointPack[]): void {
    if (this.disposed) return;
    let touched = false;
    for (const pack of list) {
      const tag = (pack?.Tag ?? "").trim();
      if (!tag) continue;
      const hit = this.byTag.get(tag);
      if (!hit || !hit.size) continue; // 本屏没用到该点位
      this.packs[tag] = pack;
      for (const i of hit) this.dirty.add(i);
      touched = true;
    }
    if (touched) this.schedule();
  }

  /** 适配层只转裸值（Tag/Value）：合成 PointPack，质量码按 ok、时间按到达时刻 */
  setRawValues(batch: Record<string, unknown>): void {
    const now = new Date().toISOString();
    const list: PointPack[] = [];
    for (const [tag, value] of Object.entries(batch ?? {})) {
      list.push({
        PointId: 0,
        Tag: tag,
        Value: (value ?? null) as PointPack["Value"],
        Type: 0,
        Msg: value === null || value === undefined ? "null" : "ok",
        Time: now
      });
    }
    this.setPacks(list);
  }

  /** 清掉全部点位值并立刻回退到 invalid/default（切屏、断源时用） */
  reset(): void {
    this.packs = {};
    for (let i = 0; i < this.compiled.length; i += 1) this.dirty.add(i);
    this.flush();
  }

  /** 解绑监听、停定时器、移除 SVG。重复调用无副作用 */
  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    if (this.flushTimer) clearTimeout(this.flushTimer);
    if (this.staleTimer) clearInterval(this.staleTimer);
    this.flushTimer = 0;
    this.staleTimer = 0;
    for (const { type, fn } of this.listeners) this.svg?.removeEventListener(type, fn);
    this.listeners = [];
    this.svg?.remove();
    this.svg = null;
    this.compiled = [];
    this.byTag.clear();
    this.pointTypes.clear();
    this.eventElements.clear();
    this.packs = {};
    this.dirty.clear();
  }

  // ---------- 编译与定位 ----------

  /** 编译绑定：校验字段、同属性按优先级去重、建 tag 索引、过滤非法事件 */
  private compile(): void {
    const file = this.options.binding;
    const raw = Array.isArray(file.bindings) ? file.bindings : [];

    // 点位类型字典：binding.points 里存的通常是裸 tag，绑定可以带 `[采集器]` 前缀，
    // 两个 key 都登记，查的时候先精确后去前缀
    for (const point of file.points ?? []) {
      const tag = String(point?.tag ?? "").trim();
      if (!tag || !point?.dataType) continue;
      this.pointTypes.set(tag, point.dataType);
      const bare = bareScadaTag(tag);
      if (bare && !this.pointTypes.has(bare)) this.pointTypes.set(bare, point.dataType);
    }

    // 同一元素同一属性多条绑定时只留优先级最高的那条（v2：priority 大者胜，相同则后者覆盖）
    const best = new Map<string, PropBindingEntry>();
    for (const entry of raw) {
      if (!entry?.elementId || !entry?.prop) {
        this.report({
          level: "error",
          elementId: entry?.elementId ?? "",
          prop: entry?.prop ?? "",
          tag: entry?.tag,
          msg: "绑定缺少 elementId 或 prop，已忽略"
        });
        continue;
      }
      const key = `${entry.elementId}#${entry.prop}`;
      const prev = best.get(key);
      if (!prev || (entry.priority ?? 0) >= (prev.priority ?? 0)) best.set(key, entry);
    }

    let index = 0;
    for (const entry of best.values()) {
      this.compiled[index] = { entry, target: null };
      if (entry.tag) {
        let set = this.byTag.get(entry.tag);
        if (!set) {
          set = new Set();
          this.byTag.set(entry.tag, set);
        }
        set.add(index);
      }
      index += 1;
    }

    for (const ev of file.events ?? []) {
      const actions = (ev.actions ?? []).filter(Boolean);
      if (!ev.elementId || !actions.length) continue;
      if (!EVENT_TYPES.includes(ev.event)) {
        this.report({ level: "warn", elementId: ev.elementId, prop: ev.event, msg: `事件 ${ev.event} 不被运行时支持` });
        continue;
      }
      this.events.push({ elementId: ev.elementId, event: ev.event, actions });
    }
  }

  /** 定位目标元素：元素不存在报 error，selector 找不到退整组；事件同理建索引 */
  private resolveTargets(): void {
    const svg = this.svg;
    if (!svg) return;
    const idMap = new Map<string, Element>();
    svg.querySelectorAll("[id]").forEach(el => idMap.set(el.getAttribute("id") as string, el));

    for (const item of this.compiled) {
      const base = idMap.get(item.entry.elementId) ?? null;
      if (!base) {
        this.report({
          level: "error",
          elementId: item.entry.elementId,
          prop: item.entry.prop,
          tag: item.entry.tag,
          msg: "绑定的元素在 SVG 中不存在（元素被删或 id 被改）"
        });
        continue;
      }
      if (item.entry.selector) {
        const sub = base.querySelector(item.entry.selector);
        if (!sub) {
          this.report({
            level: "warn",
            elementId: item.entry.elementId,
            prop: item.entry.prop,
            tag: item.entry.tag,
            msg: `组合内选择器 ${item.entry.selector} 没找到目标，退回整组`
          });
          item.target = base;
        } else {
          item.target = sub;
        }
      } else {
        item.target = base;
      }
    }

    for (const ev of this.events) {
      const el = idMap.get(ev.elementId);
      if (!el) {
        this.report({ level: "error", elementId: ev.elementId, prop: ev.event, msg: "事件的元素在 SVG 中不存在" });
        continue;
      }
      const list = this.eventElements.get(el) ?? [];
      list.push(ev);
      this.eventElements.set(el, list);
    }
  }

  // ---------- 刷新 ----------

  /** 排一次批量刷新：已在排程中则合并，batchFlushMs = 0 时立即刷 */
  private schedule(): void {
    if (this.disposed || this.flushTimer) return;
    if (this.batchFlushMs <= 0) {
      this.flush();
      return;
    }
    this.flushTimer = window.setTimeout(() => {
      this.flushTimer = 0;
      this.flush();
    }, this.batchFlushMs);
  }

  /** 真正写 DOM：遍历脏列表逐条求值并写属性 */
  private flush(): void {
    if (this.disposed || !this.dirty.size) return;
    const todo = [...this.dirty];
    this.dirty.clear();
    const now = Date.now();
    for (const i of todo) {
      const item = this.compiled[i];
      if (item?.target) this.apply(item, now);
    }
  }

  /** 单条绑定落地：求值 → 告警 → 值未变跳过 → 写属性 */
  private apply(item: CompiledEntry, now: number): void {
    const { entry, target } = item;
    const tag = String(entry.tag ?? "").trim();
    const result: ResolveResult = resolveBinding(entry.prop, entry, this.packs, {
      now,
      staleTimeoutMs: this.staleTimeoutMs,
      pointType: this.pointTypes.get(tag) ?? this.pointTypes.get(bareScadaTag(tag))
    });

    // 静态绑定不写 DOM：SVG 里原有的属性就是设计态的值
    if (result.status === "static" || result.value === undefined) return;

    // 首屏尚无数据是常态（推送还没到），不为它刷告警；真异常才上报
    if ((result.status === "invalid" || result.status === "fallback") && result.reason !== "点位暂无数据") {
      this.report({
        level: "warn",
        elementId: entry.elementId,
        prop: entry.prop,
        tag,
        msg: result.reason ?? "已回退兜底值"
      });
    }

    const text = String(result.value);
    if (item.applied === text) return;
    const err = writeProp(target as Element, entry.prop, result.value as BindingValue);
    if (err) {
      this.report({ level: "error", elementId: entry.elementId, prop: entry.prop, tag, msg: err });
      return;
    }
    item.applied = text;
  }

  /** 过期轮询：只处理"有数据但已超时"的绑定，没数据的不重复上报 */
  private armStaleTimer(): void {
    if (this.staleTimeoutMs <= 0) return;
    const period = Math.min(Math.max(Math.round(this.staleTimeoutMs / 2), 500), 5000);
    this.staleTimer = window.setInterval(() => {
      if (this.disposed) return;
      const now = Date.now();
      let touched = false;
      this.byTag.forEach((set, tag) => {
        const pack = this.packs[tag];
        if (!pack) return;
        const at = Date.parse(pack.Time);
        if (Number.isFinite(at) && now - at <= this.staleTimeoutMs) return;
        for (const i of set) this.dirty.add(i);
        touched = true;
      });
      if (touched) this.flush();
    }, period);
  }

  // ---------- 事件 ----------

  /** 挂事件：每种用到的事件类型在根节点上注册一个代理监听 */
  private bindEvents(): void {
    const svg = this.svg;
    if (!svg || !this.eventElements.size) return;
    const used = new Set<ScadaEventType>();
    for (const ev of this.events) used.add(ev.event);
    for (const type of used) {
      const fn: EventListener = ev => this.onEvent(ev as MouseEvent, type);
      svg.addEventListener(type, fn);
      this.listeners.push({ type, fn });
    }
  }

  /**
   * 悬停反馈：有事件的元素统一挂手型光标，并加颜色变化。
   * 默认整图变深（brightness）；binding.hovers 配了颜色时按该色罩染。
   * 规则写进 SVG 内的 <style>，元素挂唯一 class，不往图元上写内联样式。
   */
  private applyHoverFeedback(): void {
    const svg = this.svg;
    if (!svg || !this.eventElements.size) return;

    const custom = new Map<string, string>();
    for (const item of this.options.binding.hovers ?? []) {
      const color = normalizeHoverColor(item?.color);
      if (item?.elementId && color) custom.set(item.elementId, color);
    }

    const style = document.createElementNS(SVG_NS, "style");
    const defs = document.createElementNS(SVG_NS, "defs");
    const rules: string[] = [];
    // 每个 runner 一份作用域号：style 规则是文档级的，跨画面不能重名
    const scope = (hoverScopeSeq += 1);
    let index = 0;
    for (const el of this.eventElements.keys()) {
      index += 1;
      const cls = `scada-hotspot-${scope}-${index}`;
      const prev = el.getAttribute("class");
      el.setAttribute("class", prev ? `${prev} ${cls}` : cls);
      // 子图元可能自带 cursor（选中态样式），逐级覆盖才是「整块可点」的视觉效果
      rules.push(`.${cls},.${cls} *{cursor:pointer!important}`);
      const color = custom.get(el.getAttribute("id") ?? "");
      if (color) {
        const filterId = `scada-hover-tint-${scope}-${index}`;
        defs.appendChild(buildHoverTintFilter(filterId, color));
        rules.push(`.${cls}:hover{filter:url(#${filterId})}`);
      } else {
        rules.push(`.${cls}:hover{filter:brightness(${HOVER_DIM_BRIGHTNESS})}`);
      }
    }

    if (defs.childNodes.length) svg.appendChild(defs);
    style.textContent = rules.join("");
    svg.appendChild(style);
  }

  /**
   * 事件代理：点击可能落在图元组的子路径上，所以从 target 逐级向上找最近的已绑定元素。
   * 找到即执行并停止冒泡，避免内外两层都绑了事件时触发两次。
   */
  private onEvent(ev: MouseEvent, type: ScadaEventType): void {
    if (this.disposed) return;
    let el = ev.target as Element | null;
    while (el && el !== this.svg) {
      const list = this.eventElements.get(el);
      const hit = list?.find(e => e.event === type);
      if (hit) {
        if (type === "contextmenu") ev.preventDefault();
        ev.stopPropagation();
        for (const action of hit.actions) this.options.onAction?.(action, hit.elementId);
        return;
      }
      el = el.parentElement;
    }
  }

  // ---------- 告警 ----------

  /** 上报一条问题：同一 level/元素/属性/文案只报一次，避免逐帧刷屏 */
  private report(issue: RunnerIssue): void {
    const key = `${issue.level}|${issue.elementId}|${issue.prop}|${issue.msg}`;
    if (this.reported.has(key)) return;
    this.reported.add(key);
    this.issues.push(issue);
    this.options.onIssue?.(issue);
  }
}
