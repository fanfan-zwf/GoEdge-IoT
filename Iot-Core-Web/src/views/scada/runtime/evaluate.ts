/**
 * 运行时求值器（v2 文档 12.2 / 5.5 的落地实现）。
 *
 * 这是纯函数模块：输入点位包 + 绑定配置，输出最终要写进属性的值。
 * 不碰 DOM、不碰网络、不碰 Vue——所以能被单测直接覆盖，也能被编辑器预览复用。
 *
 * 求值链固定为：
 *   tag → pack → 有效判定 → calc → conditions 顺序匹配 → default → format → 类型校验
 * 任何一步失败都退到 `default`（配置了 `invalid` 时退 `invalid`），绝不把坏值写进画布。
 *
 * 对齐 v2 的严格口径：
 *   · eq/ne/in/nin 按点位 dataType 归一后比较：bool 认 true/false（含 "true"/"false"
 *     与 1/0），数字点位把数字字符串当同值，文本点位按字符串原样比较；
 *   · gt/gte/lt/lte/between 统一 Number() 后比较；
 *   · isNull 认 null / undefined / 空串；
 *   · regex 每次求值都编译（带缓存），非法正则视为不命中。
 */
import type {
  BindingValue,
  ConditionRule,
  FormatSpec,
  PointDataType,
  PointPack,
  PropBinding
} from "../types/view-config";
import { DEFAULT_STALE_TIMEOUT_MS } from "../types/view-config";
import { evalCalc } from "../utils/safe-expression";
import { checkValue } from "../utils/validator";

/** 求值状态：静态（不参与刷新）/ 正常 / 无效数据 / 兜底 */
export type ResolveStatus = "static" | "ok" | "invalid" | "fallback";

/** 单条绑定的求值结果：状态 + 最终值 + 兜底原因 */
export interface ResolveResult {
  status: ResolveStatus;
  /** 最终值。static 时无意义（保留 SVG 静态属性），调用方不要写 DOM */
  value?: BindingValue;
  /** 走到兜底的原因，供控制台与自检面板定位 */
  reason?: string;
}

/** 求值可调参数：时间、过期阈值、点位类型（单测可全部注入） */
export interface ResolveOptions {
  /** 当前时间戳，默认 Date.now()；单测可注入 */
  now?: number;
  /** 超时判无效，默认 0（关闭）：值帧只在变化时推，无变化不等于过期 */
  staleTimeoutMs?: number;
  /** 绑定点位的数据类型（binding.points 清单）：条件比较前按它归一 */
  pointType?: PointDataType;
}

/** 时间串转毫秒；带纳秒的 RFC3339 减到毫秒再解析，解析失败返回 NaN */
function timeMs(raw: string | undefined): number {
  const text = (raw ?? "").trim();
  if (!text) return Number.NaN;
  const ms = /^(.*T\d{2}:\d{2}:\d{2})\.(\d{3})\d+(.*)$/.exec(text);
  const normalized = ms ? `${ms[1]}.${ms[2]}${ms[3]}` : text;
  return Date.parse(normalized);
}

/**
 * 无效判定（v2 5.5）：TAG 不存在 / Msg !== "ok" / Value 为空 / Time 超时。
 * 返回 null 表示有效，否则返回原因。
 *
 * Time 超时默认关闭（staleTimeoutMs = 0）：实时通道首帧是快照、之后只在值变化时
 * 推帧，稳定点位本来就不会有新帧，按时间判过期会把正常值误判成无效。断线由 point-source
 * 的连接状态（downAll）判定后清值，不靠时间。
 */
export function invalidReason(pack: PointPack | undefined, options: ResolveOptions = {}): string | null {
  if (!pack) return "点位暂无数据";
  if (pack.Msg !== "ok") return `质量码异常（${pack.Msg || "空"}）`;
  if (pack.Value === null || pack.Value === undefined) return "点位值为空";
  const stale = Math.max(options.staleTimeoutMs ?? DEFAULT_STALE_TIMEOUT_MS, 0);
  if (stale > 0) {
    const at = timeMs(pack.Time);
    if (Number.isFinite(at)) {
      const age = (options.now ?? Date.now()) - at;
      if (age > stale) return `数据已过期 ${Math.round(age / 1000)} 秒（阈值 ${Math.round(stale / 1000)} 秒）`;
    }
  }
  return null;
}

/** regex 条件用的正则缓存：同一表达式多次求值只编译一次 */
const regexCache = new Map<string, RegExp | null>();

/** 取缓存的正则：非法表达式缓存为 null（每次都当不命中，不反复编译抛错） */
function cachedRegex(pattern: string): RegExp | null {
  if (regexCache.has(pattern)) return regexCache.get(pattern) ?? null;
  let re: RegExp | null = null;
  try {
    re = new RegExp(pattern);
  } catch {
    re = null;
  }
  if (regexCache.size > 200) regexCache.clear();
  regexCache.set(pattern, re);
  return re;
}

/** 布尔字面量归一：true/false、1/0、"true"/"false" 都认（大小写不敏感），其余返回 undefined */
function toBoolLiteral(value: unknown): boolean | undefined {
  if (typeof value === "boolean") return value;
  if (typeof value === "number") return value === 1 ? true : value === 0 ? false : undefined;
  if (typeof value === "string") {
    const text = value.trim().toLowerCase();
    if (text === "true" || text === "1") return true;
    if (text === "false" || text === "0") return false;
  }
  return undefined;
}

/** 数字比较：数字与数字字符串都接受；空串/非数字返回 null */
function toNumberLiteral(value: unknown): number | null {
  if (typeof value === "number") return Number.isFinite(value) ? value : null;
  if (typeof value === "string") {
    const text = value.trim();
    if (!text) return null;
    const num = Number(text);
    return Number.isFinite(num) ? num : null;
  }
  return null;
}

/**
 * 条件相等判定（eq/ne/in/nin 共用）。
 *
 * 点位值来自采集器，可能是 number / boolean / string 三种形态；条件里的 val
 * 也可能是接口回传的字符串。知道 dataType 时按类型归一，不知道时做最小宽容：
 *   · bool：true/false 与 "true"/"false"/1/0 视为同一语义；
 *   · int/float："12" 与 12 相等；
 *   · string：按字符串原样比较（不做数字转换，"01" ≠ "1"）；
 *   · 未知：一边是布尔就吃布尔字面量，一边是数字且另一边是数字字符串就按数字比。
 */
export function scalarEquals(val: unknown, compare: unknown, dataType?: PointDataType): boolean {
  switch (dataType) {
    case "bool": {
      const a = toBoolLiteral(val);
      const b = toBoolLiteral(compare);
      return a !== undefined && b !== undefined && a === b;
    }
    case "int":
    case "float": {
      const a = toNumberLiteral(val);
      const b = toNumberLiteral(compare);
      return a !== null && b !== null && a === b;
    }
    case "string":
      return String(val) === String(compare);
    default: {
      if (typeof val === "boolean" || typeof compare === "boolean") {
        const a = toBoolLiteral(val);
        const b = toBoolLiteral(compare);
        return a !== undefined && b !== undefined && a === b;
      }
      if (typeof val === "number" || typeof compare === "number") {
        const a = toNumberLiteral(val);
        const b = toNumberLiteral(compare);
        if (a !== null && b !== null) return a === b;
      }
      return val === compare;
    }
  }
}

/** 单个条件匹配（v2 5.5 的算子表逐条实现；dataType 可选，用于 bool/数字/文本归一） */
export function matchCondition(val: unknown, rule: ConditionRule, dataType?: PointDataType): boolean {
  const compare = rule.val;
  switch (rule.op) {
    case "eq":
      return scalarEquals(val, compare, dataType);
    case "ne":
      return !scalarEquals(val, compare, dataType);
    case "gt":
      return Number(val) > Number(compare);
    case "gte":
      return Number(val) >= Number(compare);
    case "lt":
      return Number(val) < Number(compare);
    case "lte":
      return Number(val) <= Number(compare);
    case "between": {
      if (!Array.isArray(compare) || compare.length < 2) return false;
      const n = Number(val);
      return n >= Number(compare[0]) && n <= Number(compare[1]);
    }
    case "in":
      return Array.isArray(compare) && compare.some(v => scalarEquals(val, v, dataType));
    case "nin":
      return Array.isArray(compare) && !compare.some(v => scalarEquals(val, v, dataType));
    case "isNull":
      return val === null || val === undefined || val === "";
    case "notNull":
      return !(val === null || val === undefined || val === "");
    case "regex": {
      const re = cachedRegex(String(compare ?? ""));
      return re ? re.test(String(val)) : false;
    }
    case "always":
      return true;
    default:
      return false;
  }
}

/** 数字千分位：只给整数部分加逗号，负数与小数都保留原样 */
function withThousand(text: string): string {
  const neg = text.startsWith("-");
  const body = neg ? text.slice(1) : text;
  const [int, frac] = body.split(".");
  const grouped = int.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return `${neg ? "-" : ""}${grouped}${frac !== undefined ? `.${frac}` : ""}`;
}

/**
 * 输出格式化（v2 12.2 第 6 步）。
 * 只对 number / string 输出生效：颜色与枚举带前后缀只会把属性值弄坏。
 */
export function formatValue(value: BindingValue, format?: FormatSpec): BindingValue {
  if (!format) return value;
  const prefix = format.prefix ?? "";
  const unit = format.unit ?? "";

  if (typeof value === "number") {
    const precision = Math.min(Math.max(format.precision ?? -1, -1), 4);
    let text = precision >= 0 ? value.toFixed(precision) : String(value);
    if (format.thousand) text = withThousand(text);
    return `${prefix}${text}${unit}`;
  }
  if (typeof value === "string") {
    const text = format.thousand ? withThousand(value) : value;
    return `${prefix}${text}${unit}`;
  }
  return value;
}

/**
 * 单条绑定求值（v2 12.2 全流程）。
 *
 * @param prop 目标属性名，参与类型校验（`text` 任意类型放行）
 */
export function resolveBinding(
  prop: string,
  binding: PropBinding,
  packs: Record<string, PointPack>,
  options: ResolveOptions = {}
): ResolveResult {
  // 1) 不绑定点位或显式停用：保留 SVG 静态值
  if (!binding.tag) return { status: "static" };
  if (binding.enabled === false) return { status: "static" };

  // 2) 无效数据：优先 invalid，未配置回 default
  const bad = invalidReason(packs[binding.tag], options);
  if (bad) {
    const fallback = binding.invalid !== undefined ? binding.invalid : binding.default;
    return { status: "invalid", value: fallback, reason: bad };
  }

  const raw = packs[binding.tag].Value as BindingValue;

  // 3) 前置计算；失败一律回 default
  let calcValue: BindingValue | number = raw;
  if (binding.calc) {
    const computed = evalCalc(binding.calc, raw);
    if (!Number.isFinite(computed)) {
      return { status: "fallback", value: binding.default, reason: `calc 求值失败：${binding.calc}` };
    }
    calcValue = computed;
  }

  // 4) 条件顺序匹配，命中第一条即返回；
  //    没有配置条件时直接输出（calc 后的）原始值——这是 v2 附录 A.2 的文本绑定形态：
  //    "只做格式化、不做枚举映射"。若一律回 default，format/precision 就永远用不上。
  let picked: BindingValue | undefined;
  if (!binding.conditions?.length) {
    picked = calcValue as BindingValue;
  } else {
    for (const rule of binding.conditions) {
      if (matchCondition(calcValue, rule, options.pointType)) {
        picked = rule.result;
        break;
      }
    }
  }

  // 5) 有条件但全部未命中 → default
  const output = picked !== undefined ? picked : binding.default;

  // 6) 格式化：只对 number / string 目标生效；颜色与枚举带前后缀只会把属性值弄坏
  const formattable = binding.targetType === "number" || binding.targetType === "string";
  const formatted = formattable ? formatValue(output, binding.format) : output;

  // 7) 类型校验：不合规回 default（并按 default 再校验一次，避免把 null 之类写进属性）
  const err = checkValue(binding.targetType, prop, formatted);
  if (err) {
    const fallbackErr = checkValue(binding.targetType, prop, binding.default);
    return {
      status: "fallback",
      value: binding.default,
      reason: `${err}${fallbackErr ? `；兜底值同样不合规：${fallbackErr}` : ""}`
    };
  }

  return { status: "ok", value: formatted };
}
