/**
 * bind.json 的前端模型（规范 §5）。
 *
 * 与后端 Iot-Core-Service/internal/handler/scada_bind.go 的 bindElement 一族同源，
 * 那边是保存/发布时的校验依据，这边是运行时的执行依据：两者对同一份 JSON 的解读
 * 一旦分叉，现象是"发布检查过了但画面不动"或反之，比报错更难查。改这里必须同时改那里。
 *
 * 类型宽松的地方都照抄后端的 flex* 归一化：
 *   - when / set 允许字符串、数字、布尔（编辑器常把 opacity 写成 0.4）
 *   - styleMapping 的值允许条件对象或条件数组
 *   - width / height 允许数字或数字字符串
 */

/** 点位引用。enabled 留给后续按开关停订阅，第一版只在规则面板里用 */
export interface BindPointRef {
  tag: string;
  enabled?: boolean;
}

export interface BindBinding {
  read?: BindPointRef | null;
  write?: BindPointRef | null;
}

/** 一条 when → set。when 的合法形态见 condition.ts 的解析器 */
export interface BindCondition {
  when?: string | number | boolean;
  set?: string | number | boolean;
}

export interface BindTextMapping {
  tag?: string;
  /** 只认 {value} 与 {value:.2f}，其余占位符后端判 error */
  format?: string;
  /** "text"（默认，取组内第一个 <text>）或 "#nodeId" */
  target?: string;
}

/**
 * 图片映射：点位值 → <image> 的 href。
 * 值以 data: / http(s): / / 开头时直接写；其余当媒体库对象 key，
 * 运行期由宿主注入的 resolveMedia 换成可访问地址。
 */
export interface BindSrcMapping {
  tag?: string;
  /** "image"（默认，取组内第一个 <image>）或 "#nodeId" */
  target?: string;
}

export interface BindVisibility {
  tag?: string;
  showWhen?: string;
  /** hidden=不占位（display:none），collapse=留位置（visibility:hidden）；留空按 hidden */
  hiddenDisplay?: "hidden" | "collapse";
}

export interface BindActionPayload {
  /** writeTag / confirmWrite */
  tag?: string;
  value?: unknown;
  /** confirmWrite 的确认文案，留空用默认模板 */
  message?: string;
  /** openScreen：目标整屏的 screen_key 或 code */
  screenId?: string;
  /** popupPanel：目标面板的 screen_key 或 code */
  panelId?: string;
  mode?: "modal" | "modeless";
  width?: number | string;
  height?: number | string;
  /** 透传给面板的入参，同时作为点位值的覆盖来源（面板里的写点位常要用父屏的值） */
  params?: Record<string, unknown>;
}

export interface BindAction {
  type: string;
  payload?: BindActionPayload;
}

/** 一个图元的规则。uid 与 selector 至少有一个，否则后端判 error */
export interface BindRule {
  /** SVG 里 <g id=uid> 的业务标识 */
  uid?: string;
  /** 退路：直接指向任意元素，推荐 #id 写法 */
  selector?: string;
  name?: string;
  group?: string;
  binding?: BindBinding | null;
  /** 属性名 → 条件列表；属性名被后端限制为小写中划线，所以一定是 setAttribute 能吃的形式 */
  styleMapping?: Record<string, BindCondition[] | BindCondition> | null;
  textMapping?: BindTextMapping | null;
  srcMapping?: BindSrcMapping | null;
  visibility?: BindVisibility | null;
  /** 只有 click / dblclick / contextmenu 会被挂载，其余后端只 warn */
  events?: Record<string, BindAction | null> | null;
  /** 运行时不改 SVG 绘制顺序（SVG 靠文档顺序），该字段只服务于编辑器的层级面板 */
  zIndex?: number | null;
  meta?: Record<string, unknown> | null;
}

/** 归一化后的样式映射：值统一成数组，属性名保持原样 */
export interface StyleEntry {
  prop: string;
  conds: BindCondition[];
}

export function normalizeStyleMapping(
  mapping?: Record<string, BindCondition[] | BindCondition> | null
): StyleEntry[] {
  if (!mapping) return [];
  return Object.entries(mapping).map(([prop, raw]) => ({
    prop,
    conds: Array.isArray(raw) ? raw : [raw ?? {}]
  }));
}

/** 本条规则涉及的读点位。与后端 bindElement.readTags() 同一口径：读点位 + 文本 + 图片 + 显隐 */
export function ruleReadTags(rule: BindRule): string[] {
  const out: string[] = [];
  const add = (t?: string) => {
    const v = (t ?? "").trim();
    if (v && !out.includes(v)) out.push(v);
  };
  add(rule.binding?.read?.tag);
  add(rule.textMapping?.tag);
  add(rule.srcMapping?.tag);
  add(rule.visibility?.tag);
  return out;
}

/** 本条规则涉及的写点位（binding.write + 动作里的 writeTag / confirmWrite） */
export function ruleWriteTags(rule: BindRule): string[] {
  const out: string[] = [];
  const add = (t?: string) => {
    const v = (t ?? "").trim();
    if (v && !out.includes(v)) out.push(v);
  };
  add(rule.binding?.write?.tag);
  for (const act of Object.values(rule.events ?? {})) {
    if (act?.type === "writeTag" || act?.type === "confirmWrite") add(act.payload?.tag);
  }
  return out;
}

/** 后端 flexString 的等价归一：字符串原样、数字布尔转字符串，其它（含 null）给空串 */
export function flexString(val: unknown): string {
  if (typeof val === "string") return val;
  if (typeof val === "number" || typeof val === "boolean") return String(val);
  return "";
}

/** 后端 flexInt 的等价归一：数字或数字字符串，解析不出来当 0 */
export function flexInt(val: unknown): number {
  if (typeof val === "number") return Number.isFinite(val) ? Math.trunc(val) : 0;
  const n = Number.parseInt(String(val ?? "").trim(), 10);
  return Number.isNaN(n) ? 0 : n;
}
