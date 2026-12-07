/**
 * when / showWhen 条件的解析与求值，以及 textMapping 的格式化。
 *
 * 语法（规范 §5.5 第一版）只有一种形态：
 *   default
 *   [value] ==|!=|>=|<=|>|< 字面量        // 左侧 value 可省略
 *   字面量 = 单双引号字符串 | 数字 | true | false | null
 * 不支持函数、逻辑组合与跨点位引用 —— 一旦支持，运行时就得带解释器，画面首屏与内存都付账。
 *
 * 解析器与后端 scada_bind.go 的 validateCondition/validateLiteral 同源：
 * 正则、判定顺序、报错文案三样都必须一致，否则同一条规则会出现「编辑器说合法、
 * 后端发布时拦下」（或反之）。方向上只允许一种偏差：**前端可以更严，不可以更松**。
 * 数字字面量因此不直接用 Number()（它还认 0x/0b/0o 前缀，Go 的 ParseFloat 不认），
 * 而是先套一层与 Go 同形的十进制语法；Inf/NaN/Infinity/下划线分隔这些 Go 认的写法
 * 留给前端拒 —— 坏规则进不了库，不会出现存得进却发不出的画面。
 */

export type CondOp = "==" | "!=" | ">=" | "<=" | ">" | "<";

export type CondLiteral =
  | { t: "null" }
  | { t: "bool"; v: boolean }
  | { t: "num"; v: number }
  | { t: "str"; v: string };

export type ParsedWhen = { kind: "default" } | { kind: "cmp"; op: CondOp; literal: CondLiteral };

/**
 * 结果形状用「互斥可选字段」而不是 {ok:boolean} 判别联合：
 * 本项目 tsconfig 是 strict:false，关闭 strictNullChecks 后 TS 不会按布尔判别量收缩联合类型，
 * 写成 { ok: true; when } | { ok: false; msg } 会在访问 r.msg 时报 TS2339。
 */
export type ParseResult = { when: ParsedWhen; msg?: undefined } | { when?: undefined; msg: string };
type LiteralResult = { literal: CondLiteral; msg?: undefined } | { literal?: undefined; msg: string };

/** 与 Go 的 condCmpRe 逐字符相同；两边都靠 trim 保证 $ 只匹配文末 */
const COND_CMP_RE = /^([A-Za-z_][A-Za-z0-9_.\-]*)?\s*(==|!=|>=|<=|>|<)\s*(.+)$/;

/**
 * Go 的 strconv.ParseFloat 认的十进制形态：可选符号 + （整数部分带可选小数 | 纯小数）+ 可选指数。
 * 刻意不含 JS 的 0x/0b/0o 前缀与 Inf/NaN 拼写，也不含 Go 允许的下划线分隔。
 */
const GO_DEC_FLOAT_RE = /^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$/;

/** Go 的 %q 对可打印字符（含中文）原样输出，这里等价到日常规则的写法即可 */
function quoted(s: string): string {
  return `"${s}"`;
}

/** 校验并解析右侧字面量；报错文案与 validateLiteral 对齐 */
function parseLiteral(raw: string): LiteralResult {
  const s = raw.trim();
  if (s === "") return { msg: "条件表达式缺少比较值" };

  const q = s[0];
  if (q === "'" || q === '"') {
    if (s.length < 2 || s[s.length - 1] !== q) {
      return { msg: `条件表达式字符串字面量引号不闭合：${s}` };
    }
    return { literal: { t: "str", v: s.slice(1, -1) } };
  }
  if (s === "null") return { literal: { t: "null" } };
  if (s === "true") return { literal: { t: "bool", v: true } };
  if (s === "false") return { literal: { t: "bool", v: false } };

  // 先按 Go 的语法筛一遍，再让 JS 换算：两套语言对"合法数字"的差集只可能是
  // 前端更严（Go 收、前端拒），绝不会反过来出现"能存不能发"
  if (!GO_DEC_FLOAT_RE.test(s)) {
    return { msg: `条件表达式右侧不是合法字面量：${s}` };
  }
  const n = Number(s);
  // 溢出（如 1e999）在 Go 侧是 ParseFloat 的 range 错误，这里同样判非法
  if (!Number.isFinite(n)) {
    return { msg: `条件表达式右侧不是合法字面量：${s}` };
  }
  return { literal: { t: "num", v: n } };
}

/** 解析 when / showWhen。语法错时返回与后端一字不差的文案，规则面板可直接显示 */
export function parseWhen(expr: unknown): ParseResult {
  const s = String(expr ?? "").trim();
  if (s === "") return { msg: "条件不能为空" };
  if (s === "default") return { when: { kind: "default" } };

  const m = COND_CMP_RE.exec(s);
  if (!m) {
    return {
      msg: `条件表达式 ${quoted(s)} 无法解析（仅支持 default 与 value ==/!=/>/</>=/<= 字面量）`
    };
  }
  const left = m[1];
  if (left && left !== "value") {
    return { msg: `条件表达式 ${quoted(s)} 左侧只支持 value，收到 ${left}` };
  }
  const lit = parseLiteral(m[3]);
  if (lit.msg) return { msg: lit.msg };
  return { when: { kind: "cmp", op: m[2] as CondOp, literal: lit.literal } };
}

/** 只做语法校验（编辑期自检用），不关心求值 */
export function validateWhen(expr: unknown): string | null {
  return parseWhen(expr).msg ?? null;
}

/**
 * 点位值 → 数字。采集器下发的值类型不统一（数值 / 数字串 / 布尔），
 * 布尔按 1/0 参与比较是工业现场的惯例（DI 点常在规则里写 value == 1）。
 * 非数字返回 null，由调用方决定"比不了"的语义。
 */
function asNumber(value: unknown): number | null {
  if (typeof value === "number") return Number.isFinite(value) ? value : null;
  if (typeof value === "boolean") return value ? 1 : 0;
  if (typeof value === "string") {
    const s = value.trim();
    if (s === "") return null;
    const n = Number(s);
    return Number.isFinite(n) ? n : null;
  }
  return null;
}

/**
 * 求值。约定：
 *   - 值为 null/undefined 时，只有 "== null" 命中；与字符串/数字比一律 false，!= 一律 true
 *   - 排序比较（> >= < <=）只对数字成立，比不了就是 false（画面宁可不切，也不要乱切）
 *   - default 恒真
 */
export function evalWhen(when: ParsedWhen, value: unknown): boolean {
  if (when.kind === "default") return true;
  const { op, literal } = when;
  const missing = value === null || value === undefined;

  if (literal.t === "null") {
    return op === "==" ? missing : op === "!=" ? !missing : false;
  }
  if (missing) return op === "!=";

  if (literal.t === "str") {
    const eq = String(value) === literal.v;
    return op === "==" ? eq : op === "!=" ? !eq : false;
  }

  let actual: number | null;
  if (literal.t === "bool") {
    // 布尔右值只与布尔/数字比：true 认 1，false 认 0
    actual = asNumber(value);
    const target = literal.v ? 1 : 0;
    if (actual === null) {
      const eq = typeof value === "boolean" ? value === literal.v : false;
      return op === "==" ? eq : op === "!=" ? !eq : false;
    }
    return compare(op, actual, target);
  }
  actual = asNumber(value);
  if (actual === null) {
    // 值不是数字（例如枚举文本）而规则拿数字比：只回答相等性，不比大小
    return op === "==" ? false : op === "!=" ? true : false;
  }
  return compare(op, actual, literal.v);
}

function compare(op: CondOp, a: number, b: number): boolean {
  switch (op) {
    case "==":
      return a === b;
    case "!=":
      return a !== b;
    case ">=":
      return a >= b;
    case "<=":
      return a <= b;
    case ">":
      return a > b;
    default:
      return a < b;
  }
}

/** 从左到右取第一个命中的条件；全不命中返回 null（调用方保持上一次的值，与后端告警口径一致） */
export function pickMatched<T extends { when?: unknown; set?: unknown }>(
  conds: T[],
  value: unknown
): T | null {
  for (const c of conds) {
    const parsed = parseWhen(c.when);
    if (parsed.msg) continue; // 语法错的规则在保存/发布阶段就该被拦下，运行时静默跳过
    if (evalWhen(parsed.when, value)) return c;
  }
  return null;
}

// ---------- textMapping.format ----------

const PLACEHOLDER_RE = /\{[^{}]*\}/g;
const PLACEHOLDER_OK_RE = /^\{value(?::\.\d{1,6}f)?\}$/;

/** 校验模板里的占位符，返回第一个不合法的占位符；后端 checkScreenBinding 同一条文案 */
export function validateFormat(format: unknown): string | null {
  const s = String(format ?? "");
  if (s.trim() === "") return "文本映射缺少格式模板";
  for (const ph of s.match(PLACEHOLDER_RE) ?? []) {
    if (!PLACEHOLDER_OK_RE.test(ph)) return `占位符 ${ph} 不支持，只认 {value} 与 {value:.2f}`;
  }
  return null;
}

/**
 * 套模板。nullText 是点位无值时的替代文本（默认空串，由页面决定显示"--"还是"无数据"）。
 * 不认识的占位符原样留着：运行时宁可让人看见写错的模板，也不要静默刷成空白。
 */
export function formatValue(format: unknown, value: unknown, nullText = ""): string {
  const s = String(format ?? "");
  return s.replace(PLACEHOLDER_RE, ph => {
    if (!PLACEHOLDER_OK_RE.test(ph)) return ph;
    if (value === null || value === undefined) return nullText;
    const digits = /:\.(\d{1,6})f$/.exec(ph);
    if (!digits) return String(value);
    const n = asNumber(value);
    return n === null ? String(value) : n.toFixed(Number(digits[1]));
  });
}
