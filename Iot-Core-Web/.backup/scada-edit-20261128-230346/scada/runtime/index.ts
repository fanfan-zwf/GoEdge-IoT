/**
 * 组态画面运行时：把「清洗后的 SVG」+「bind.json 规则」+「实时点位值」三者绑起来。
 *
 * 与编辑器完全解耦：编辑器的数据模型（done_json）在保存阶段已由转换器翻译成
 * 规范 SVG（每个图元一个 <g id=uid>），运行时只认 id，不认编辑器。
 *
 * 隔离契约（计划要求）：一个画面实例 = 一个 ScadaRuntime。整屏与每个弹窗各 new 一个，
 * 各自持有规则表 / 订阅集 / 值缓存 / 监听器；dispose() 之后不留任何 DOM 引用与定时器。
 * 因此同一个画面被打开两次（例如两个面板引用同一 panel）也互不干扰。
 */
import type { BindAction, BindActionPayload, BindCondition, BindRule } from "./bind-types";
import { flexInt, normalizeStyleMapping } from "./bind-types";
import { evalWhen, formatValue, parseWhen, pickMatched, validateFormat } from "./condition";
import type { ParsedWhen } from "./condition";
import { sanitizeSvg } from "./sanitize";
import type { ScadaContent } from "@/api/config";

/** 与后端 bindEventNames 同列表：不在这里的事件名不挂载（后端只 warn） */
export const SUPPORTED_EVENTS = ["click", "dblclick", "contextmenu"] as const;

/** 画布上可高亮的自检标记 */
export const MARK_ERROR = "data-scada-error";
export const MARK_UNBOUND = "data-scada-unbound";

export interface ScadaWriteRequest {
  /** 目标点位；由 host 交给 collectorPool 下发 */
  tag: string;
  value: unknown;
  /** true 时 host 必须先弹确认框 */
  confirm: boolean;
  /** 触发该动作的图元，日志与确认框都要说清楚是谁 */
  uid: string;
  message?: string;
}

export interface ScadaPanelRequest {
  panelId: string;
  /** 留空表示按目标面板自己的 panelModal / panelWidth / panelHeight */
  mode?: "modal" | "modeless";
  width?: number;
  height?: number;
  params?: Record<string, unknown>;
}

/** 画面自己不做导航与下发，全部交回宿主页面：这样运行时不依赖路由与采集器实现 */
export interface RuntimeHost {
  write(req: ScadaWriteRequest): void | Promise<void>;
  openScreen(screenId: string, params?: Record<string, unknown>): void;
  popupPanel(req: ScadaPanelRequest): void;
  closePanel(): void;
  /** 运行期异常（动作参数缺失等）；页面拿来弹提示，引擎自己不碰 UI */
  notify?(level: "error" | "warn", msg: string): void;
}

export interface RuntimeIssue {
  level: "error" | "warn";
  uid: string;
  field: string;
  msg: string;
}

export interface RuntimeOptions {
  /** 清洗后的 <svg> 追加到这里 */
  container: HTMLElement;
  content: ScadaContent;
  host: RuntimeHost;
  /** 点位无值时文本映射的替代内容 */
  nullText?: string;
  /**
   * 当前账号的权限码。图元上用 data-perm 声明“允许哪些权限查看”，
   * 命中任一即显示（*:*:* 视为全放），全部未命中则运行时隐藏并跳过其规则。
   * 不传 = 不裁剪（设计器/自检场景）。
   */
  perms?: string[];
  /**
   * 图片映射的 key → 可访问地址解析器（宿主注入，通常是媒体库的预签名 URL）。
   * 不传时图片映射只认 data URI / http(s) / 站内路径这些“本身就是地址”的值。
   */
  resolveMedia?: (key: string) => Promise<string | null>;
}

let seq = 0;

/** 一条规则的解析产物：预编译过的条件与点位引用，避免每次刷值都重新 parse */
interface CompiledRule {
  rule: BindRule;
  uid: string;
  node: Element | null;
  /** 条件里 value 取哪个点位：读点位优先，其次文本/显隐自己的 tag */
  readTag: string;
  textTag: string;
  srcTag: string;
  visTag: string;
  styles: { prop: string; conds: BindCondition[]; badWhen: string | null }[];
  /** showWhen 的预编译结果；null = 没写条件（恒可见）或语法错（语法错时保留可见，与 badWhen 一起用） */
  visParsed: ParsedWhen | null;
  visBadWhen: string | null;
  events: { name: string; action: BindAction }[];
  badFormat: string | null;
}

export class ScadaRuntime {
  /** 订阅归属标识，collectorPool 按它退订 */
  readonly id: string;
  readonly screenKey: string;
  readonly version: number;

  private svg: SVGSVGElement | null = null;
  private compiled: CompiledRule[] = [];
  /** tag → 受影响的规则索引集合 */
  private byTag = new Map<string, Set<number>>();
  private values = new Map<string, unknown>();
  /** 已写入 DOM 的最终字符串，同值直接跳过 */
  private applied = new Map<string, string>();
  /** 媒体库 key → 已解析的地址；运行期只解析一次，避免每次刷值都请求预签名 */
  private mediaCache = new Map<string, string>();
  /** 每条规则的取值序号：异步解析回来时只允许最新一次落地（防旧值覆盖新图） */
  private srcSeq = new Map<string, number>();
  private dirty = new Set<number>();
  /** 节点 → 规则下标。事件代理靠它认图元，uid 与 selector 两种定位方式都能覆盖 */
  private nodeIndex = new WeakMap<Element, number>();
  private listeners: { type: string; fn: EventListener }[] = [];
  private frame = 0;
  private disposed = false;

  readonly issues: RuntimeIssue[] = [];

  constructor(private opts: RuntimeOptions) {
    this.screenKey = opts.content.screenKey;
    this.version = opts.content.version;
    this.id = `scada-${++seq}-${opts.content.screenKey}`;
  }

  /** 本画面要订阅的全部读点位（去重）。宿主按它去 collectorPool 建订阅 */
  tags(): string[] {
    return [...this.byTag.keys()];
  }

  /**
   * 挂载：清洗 SVG → 编译规则 → 定位节点 → 自检 → 绑事件。
   * 返回自检结论；SVG 清洗失败时抛错，由页面显示降级提示（没有骨架就没什么可渲染的）。
   */
  mount(): RuntimeIssue[] {
    const { svg, error } = sanitizeSvg(this.opts.content.svg);
    if (!svg) throw new Error(error ?? "SVG 清洗失败");
    this.opts.container.replaceChildren(svg);
    this.svg = svg;

    // 权限裁剪必须在编译规则之前：被隐的图元不进 byTag，也就不会产生无用的订阅
    this.applyPerms();
    this.compileRules();
    this.resolveNodes();
    this.bindEvents();
    // 首屏刷一遍：让 default 分支与静态规则立刻生效，不等第一个推送过来
    this.markAllDirty();
    this.flush();
    return this.issues;
  }

  /** 收到实时值。同一 tick 内的多次推送只会刷一次 DOM */
  setValue(tag: string, value: unknown): void {
    if (this.disposed) return;
    const hit = this.byTag.get(tag);
    if (!hit || !hit.size) return; // 没规则用到的点位不占内存也不刷 DOM
    const prev = this.values.get(tag);
    this.values.set(tag, value);
    if (prev === value) return;
    for (const i of hit) this.dirty.add(i);
    this.schedule();
  }

  /** 批量灌值（WS 一帧推一屏点位时用，省掉逐条调度） */
  setValues(entries: Iterable<[string, unknown]>): void {
    for (const [tag, value] of entries) this.setValue(tag, value);
  }

  /** 断源/切屏时清掉脏值并还原成"无数据"显示 */
  dropValues(tags?: string[]): void {
    const list = tags ?? [...this.values.keys()];
    for (const tag of list) {
      if (!this.values.has(tag)) continue;
      this.values.delete(tag);
      const hit = this.byTag.get(tag);
      for (const i of hit ?? []) this.dirty.add(i);
    }
    this.schedule();
  }

  /** 解绑全部监听、清空画布与缓存。重复调用无副作用 */
  dispose(): void {
    if (this.disposed) return;
    this.disposed = true;
    if (this.frame) cancelAnimationFrame(this.frame);
    this.frame = 0;
    for (const { type, fn } of this.listeners) this.svg?.removeEventListener(type, fn);
    this.listeners = [];
    this.svg?.remove();
    this.svg = null;
    this.compiled = [];
    this.nodeIndex = new WeakMap();
    this.byTag.clear();
    this.values.clear();
    this.applied.clear();
    this.mediaCache.clear();
    this.srcSeq.clear();
    this.dirty.clear();
  }

  // ---------- 编译 ----------

  /**
   * 权限裁剪：扫 [data-perm]，按逗号拆码，当前账号命中任一即放行。
   * 不命中就 display=none 并打上 data-perm-denied，规则解析时据此跳过 ——
   * 只藏不删（保留布局与结构，也方便排查“为什么这块不出值”）。
   */
  private applyPerms(): void {
    const svg = this.svg;
    const perms = this.opts.perms;
    if (!svg || !perms) return;
    const mine = new Set(perms);
    if (mine.has("*:*:*")) return;
    let hidden = 0;
    svg.querySelectorAll("[data-perm]").forEach(el => {
      const codes = (el.getAttribute("data-perm") ?? "")
        .split(",")
        .map(s => s.trim())
        .filter(Boolean);
      if (!codes.length || codes.some(c => mine.has(c))) return;
      el.setAttribute("display", "none");
      el.setAttribute("data-perm-denied", "1");
      hidden += 1;
    });
    if (hidden) console.info(`[scada] 按 data-perm 隐藏了 ${hidden} 个图元`);
  }

  private compileRules(): void {
    const raw = this.opts.content.bind;
    if (!Array.isArray(raw)) {
      // Core 已经把解析失败放进 content.bindError 里了；这里只兜住"运行时不是数组"这种脏数据
      this.issues.push({ level: "error", uid: "", field: "bind", msg: "规则内容不是数组，画面按静态显示" });
      return;
    }
    (raw as BindRule[]).forEach((rule, index) => {
      const uid = (rule.uid ?? "").trim() || (rule.selector ?? "").trim();
      const readTag = firstTag(rule.binding?.read?.tag, rule.textMapping?.tag, rule.srcMapping?.tag, rule.visibility?.tag);
      const styles = normalizeStyleMapping(rule.styleMapping).map(entry => {
        const parsed = entry.conds.map(c => parseWhen(c.when));
        return {
          prop: entry.prop,
          conds: entry.conds,
          badWhen: parsed.find(p => p.msg)?.msg ?? null
        };
      });
      const vis = rule.visibility;
      const visBad = vis && vis.showWhen ? parseWhen(vis.showWhen).msg : null;
      const badFormat = rule.textMapping ? validateFormat(rule.textMapping.format) : null;

      for (const msg of styles.map(s => s.badWhen).filter(Boolean) as string[]) {
        this.issues.push({ level: "error", uid, field: `styleMapping[${index}]`, msg });
      }
      if (visBad) this.issues.push({ level: "error", uid, field: "visibility.showWhen", msg: visBad });
      if (badFormat) this.issues.push({ level: "error", uid, field: "textMapping.format", msg: badFormat });

      const visParsed = vis?.showWhen && !visBad ? parseWhen(vis.showWhen).when : null;
      const compiled: CompiledRule = {
        rule,
        uid,
        node: null,
        readTag,
        textTag: (rule.textMapping?.tag ?? "").trim() || readTag,
        srcTag: (rule.srcMapping?.tag ?? "").trim() || readTag,
        visTag: (rule.visibility?.tag ?? "").trim() || readTag,
        styles,
        visParsed,
        visBadWhen: visBad,
        events: [],
        badFormat
      };

      // 只登记需要的点位，读点位与文本/图片/显隐点位可能不同
      for (const tag of new Set([compiled.readTag, compiled.textTag, compiled.srcTag, compiled.visTag].filter(Boolean))) {
        let set = this.byTag.get(tag);
        if (!set) {
          set = new Set();
          this.byTag.set(tag, set);
        }
        set.add(index);
      }

      for (const [name, action] of Object.entries(rule.events ?? {})) {
        if (!(SUPPORTED_EVENTS as readonly string[]).includes(name)) {
          this.issues.push({
            level: "warn",
            uid,
            field: `events.${name}`,
            msg: `事件名 ${name} 不被运行时挂载，只支持 ${SUPPORTED_EVENTS.join(" / ")}`
          });
          continue;
        }
        if (!action) continue;
        compiled.events.push({ name, action });
      }
      this.compiled[index] = compiled;
    });
  }

  /** uid/selector → DOM 节点。断链的进告警列表，能显示的图元打高亮标记 */
  private resolveNodes(): void {
    const svg = this.svg;
    if (!svg) return;
    const claimed = new Set<string>();

    this.compiled.forEach((c, i) => {
      if (!c) return;
      const node = this.findNode(c.rule);
      // 被 data-perm 拒绝的图元：整条规则跳过（不挂事件、不刷值），也不报断链
      if (node && node.closest("[data-perm-denied]")) {
        c.node = null;
        if (c.uid) claimed.add(c.uid);
        return;
      }
      c.node = node;
      if (!node) {
        this.issues.push({
          level: "error",
          uid: c.uid,
          field: c.rule.uid ? "uid" : "selector",
          msg: `SVG 中找不到 ${c.rule.uid ? `id="${c.uid}"` : `选择器 ${c.rule.selector}`} 的节点，该规则落空（ID 断链）`
        });
        return;
      }
      this.nodeIndex.set(node, i);
      if (c.uid) claimed.add(c.uid);
      if (c.badFormat || c.visBadWhen || c.styles.some(s => s.badWhen)) node.setAttribute(MARK_ERROR, "1");
      // 配了图片映射却没有 <image> 落点：规则写了永远不会生效，编译期就说清楚
      if (c.rule.srcMapping && !this.imageTarget(c, node)) {
        this.issues.push({
          level: "warn",
          uid: c.uid,
          field: "srcMapping.target",
          msg: "该图元没有可写入的 <image> 节点，图片映射不会生效"
        });
      }
    });

    // 有组 id 却没有规则的图元：静态层是设计内的常态，只标记不刷屏
    svg.querySelectorAll("g[id]").forEach(g => {
      const id = g.id;
      if (id && !claimed.has(id) && !g.closest("[data-perm-denied]")) g.setAttribute(MARK_UNBOUND, "1");
    });

    // 没有落点的规则（断链 / 被权限拒绝）不占点位订阅：刷了也无处可写
    this.byTag.forEach((set, tag) => {
      for (const i of set) if (!this.compiled[i]?.node) set.delete(i);
      if (!set.size) this.byTag.delete(tag);
    });
  }

  /** uid 优先；退到 selector 时只在画面根内查，绝不越过 SVG 边界 */
  private findNode(rule: BindRule): Element | null {
    const svg = this.svg;
    if (!svg) return null;
    const uid = (rule.uid ?? "").trim();
    if (uid) {
      const byId = svg.querySelector(`[id="${cssEscape(uid)}"]`);
      if (byId) return byId;
    }
    const sel = (rule.selector ?? "").trim();
    if (!sel) return null;
    try {
      return svg.querySelector(sel);
    } catch {
      this.issues.push({ level: "warn", uid, field: "selector", msg: `选择器 ${sel} 无法解析，该规则忽略` });
      return null;
    }
  }

  // ---------- 施加 ----------

  private markAllDirty(): void {
    this.compiled.forEach((_, i) => this.dirty.add(i));
  }

  private schedule(): void {
    if (this.frame || this.disposed) return;
    // 用 rAF 而不是微任务：一帧内到达的所有点位只重排一次
    this.frame = requestAnimationFrame(() => {
      this.frame = 0;
      this.flush();
    });
  }

  private flush(): void {
    if (this.disposed || !this.dirty.size) return;
    const todo = [...this.dirty];
    this.dirty.clear();
    for (const i of todo) {
      const c = this.compiled[i];
      if (c?.node) this.apply(c);
    }
  }

  /** 施加顺序固定：显隐 → 样式 → 文本 → 图片。反过来的话隐藏的节点会白刷一轮，且文本覆盖不到刚显出来的节点 */
  private apply(c: CompiledRule): void {
    const node = c.node!;
    this.applyVisibility(c, node);
    this.applyStyles(c, node);
    this.applyText(c, node);
    this.applySrc(c, node);
  }

  private applyVisibility(c: CompiledRule, node: Element): void {
    const vis = c.rule.visibility;
    if (!vis) return;
    const key = `${c.uid}|vis`;
    const value = this.values.get(c.visTag);
    // 语法错的 showWhen 按"可见"处理：宁可多显示，也不要在无人察觉时把设备藏起来
    let visible = true;
    if (c.visParsed) visible = evalWhen(c.visParsed, value);
    const want = visible ? "" : vis.hiddenDisplay === "collapse" ? "visibility" : "display";
    if (this.applied.get(key) === want) return;
    this.applied.set(key, want);
    if (want === "display") {
      node.setAttribute("display", "none");
      node.removeAttribute("visibility");
    } else if (want === "visibility") {
      node.setAttribute("visibility", "hidden");
      node.removeAttribute("display");
    } else {
      node.removeAttribute("display");
      node.removeAttribute("visibility");
    }
  }

  private applyStyles(c: CompiledRule, node: Element): void {
    const value = this.values.get(c.readTag);
    for (const entry of c.styles) {
      const key = `${c.uid}|${entry.prop}`;
      if (entry.badWhen) continue; // 条件本身有语法错，别拿半截结果刷 DOM
      if (!entry.conds.length) continue;
      const hit = pickMatched(entry.conds, value);
      if (!hit) continue; // 全不命中保持上一次的值（后端 "没有 default 分支" 那条 warn 就是这个意思）
      const next = normalizeAttrValue(hit.set);
      if (!next || this.applied.get(key) === next) continue;
      this.applied.set(key, next);
      node.setAttribute(entry.prop, next);
    }
  }

  private applyText(c: CompiledRule, node: Element): void {
    const tm = c.rule.textMapping;
    if (!tm || c.badFormat) return;
    const target = this.textTarget(c, node);
    if (!target) return;
    const key = `${c.uid}|text`;
    const next = formatValue(tm.format, this.values.get(c.textTag), this.opts.nullText ?? "");
    if (this.applied.get(key) === next) return;
    this.applied.set(key, next);
    target.textContent = next;
  }

  /** target 省略或 "text" → 组内第一个 <text>；否则按 #id / 选择器在整屏里找 */
  private textTarget(c: CompiledRule, node: Element): Element | null {
    const tgt = (c.rule.textMapping?.target ?? "").trim();
    if (!tgt || tgt === "text") {
      return node.tagName?.toLowerCase() === "text" ? node : node.querySelector("text");
    }
    return this.svg?.querySelector(tgt) ?? null;
  }

  /**
   * 图片映射：值本身是地址就直接写 href；否则当媒体库 key，交给宿主异步换成
   * 预签名地址。解析失败保留上一张图（宁可旧图，不要空框）。
   */
  private applySrc(c: CompiledRule, node: Element): void {
    if (!c.rule.srcMapping) return;
    const target = this.imageTarget(c, node);
    if (!target) return;
    const raw = this.values.get(c.srcTag);
    const value = raw === null || raw === undefined ? "" : String(raw).trim();
    // 无值不刷：图片不像文本，刷空会直接变成空白框
    if (!value) return;
    const key = `${c.uid}|src`;
    if (this.applied.get(key) === value) return;
    this.applied.set(key, value);

    if (isDirectSrc(value)) {
      writeSrc(target, value);
      return;
    }
    const cached = this.mediaCache.get(value);
    if (cached) {
      writeSrc(target, cached);
      return;
    }
    const resolver = this.opts.resolveMedia;
    if (!resolver) return;

    const seq = (this.srcSeq.get(c.uid) ?? 0) + 1;
    this.srcSeq.set(c.uid, seq);
    void resolver(value)
      .then(url => {
        // 期间又来了新值：这次结果作废，避免慢请求把新图盖回旧图
        if (this.disposed || this.srcSeq.get(c.uid) !== seq || !url) return;
        this.mediaCache.set(value, url);
        writeSrc(target, url);
      })
      .catch(() => {
        /* 解析失败不报错也不清图，下次值变化会重试 */
      });
  }

  /** target 省略或 "image" → 组内第一个 <image>；否则按 #id / 选择器在整屏里找 */
  private imageTarget(c: CompiledRule, node: Element): Element | null {
    const tgt = (c.rule.srcMapping?.target ?? "").trim();
    if (!tgt || tgt === "image") {
      return node.tagName?.toLowerCase() === "image" ? node : node.querySelector("image");
    }
    return this.svg?.querySelector(tgt) ?? null;
  }

  // ---------- 事件 ----------

  private bindEvents(): void {
    const svg = this.svg;
    if (!svg) return;
    const wanted = new Set<string>();
    for (const c of this.compiled) for (const e of c?.events ?? []) wanted.add(e.name);
    for (const type of wanted) {
      const fn: EventListener = ev => this.onEvent(ev as MouseEvent, type);
      svg.addEventListener(type, fn);
      this.listeners.push({ type, fn });
    }
  }

  /**
   * 根节点代理。规范 §5.8 的事件挂在图元组上，而点击落在组里的 path/circle 上，
   * 所以从 target 逐级向上找到第一个"有规则"的节点 —— 比只取 closest('[id]') 一层更稳：
   * 内层元素自带 id 时也不会丢掉外层图元的动作。规则按节点而不是按 id 查，
   * 所以 selector 定位的规则同样能响应事件。
   */
  private onEvent(ev: MouseEvent, type: string): void {
    if (this.disposed) return;
    let el = ev.target as Element | null;
    let hit: CompiledRule | null = null;
    while (el && el !== this.svg) {
      const idx = this.nodeIndex.get(el);
      const c = idx === undefined ? null : this.compiled[idx];
      if (c?.events.some(e => e.name === type)) {
        hit = c;
        break;
      }
      el = el.parentElement;
    }
    if (!hit) return;
    const entry = hit.events.find(e => e.name === type);
    if (!entry) return;
    if (type === "contextmenu") ev.preventDefault();
    this.runAction(hit.uid, entry.action.type, entry.action.payload ?? {});
  }

  private runAction(uid: string, type: string, p: BindActionPayload): void {
    const host = this.opts.host;
    const warn = (msg: string) => host.notify?.("error", msg);

    switch (type) {
      case "writeTag":
      case "confirmWrite": {
        const tag = (p.tag ?? "").trim();
        if (!tag) return warn(`${uid} 的下发动作没有目标点位`);
        if (p.value === undefined) return warn(`${uid} 的下发动作缺少值`);
        void host.write({ tag, value: p.value, confirm: type === "confirmWrite", uid, message: p.message });
        return;
      }
      case "openScreen": {
        const id = (p.screenId ?? "").trim();
        if (!id) return warn(`${uid} 的跳转动作缺少目标画面`);
        host.openScreen(id, p.params);
        return;
      }
      case "popupPanel": {
        const id = (p.panelId ?? "").trim();
        if (!id) return warn(`${uid} 的弹窗动作缺少目标面板`);
        host.popupPanel({
          panelId: id,
          mode: p.mode,
          width: flexInt(p.width) || undefined,
          height: flexInt(p.height) || undefined,
          params: p.params
        });
        return;
      }
      case "closePanel":
        host.closePanel();
        return;
      default:
        warn(`${uid} 的动作类型 ${type} 不被支持`);
    }
  }
}

// ---------- 小工具 ----------

function firstTag(...vals: (string | undefined | null)[]): string {
  for (const v of vals) {
    const s = (v ?? "").trim();
    if (s) return s;
  }
  return "";
}

/** set 统一成属性字符串；布尔转成 SVG 认的 true/false，空值表示"不刷" */
function normalizeAttrValue(val: unknown): string {
  if (typeof val === "string") return val.trim();
  if (typeof val === "number" || typeof val === "boolean") return String(val);
  return "";
}

/** 值本身就是可访问地址（data URI / 绝对或站内 URL / SVG 片段）时直接写 href */
function isDirectSrc(v: string): boolean {
  return /^(data:|https?:\/\/|\/|#|blob:)/i.test(v);
}

/** href 与 xlink:href 双写：现代浏览器认前者，历史 SVG 导出兼容后者 */
function writeSrc(target: Element, href: string): void {
  target.setAttribute("href", href);
  target.setAttribute("xlink:href", href);
}

/** id 里允许的两个特殊字符靠 CSS.escape 处理；拿不到就退化成手工转义非单词字符 */
function cssEscape(value: string): string {
  return typeof CSS !== "undefined" && CSS.escape ? CSS.escape(value) : value.replace(/([^\w-])/g, "\\$1");
}
