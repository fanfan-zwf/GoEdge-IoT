/**
 * 前置计算（calc）的安全表达式解析器。
 *
 * 只支持：数字、`value` 变量、四则运算 + - * / %、幂 ^、括号、一元正负号。
 * **绝不使用 eval / new Function**——绑定配置来自页面配置，一旦能执行任意 JS，
 * 一个保存动作就能变成 XSS 入口。
 *
 * 实现方式是递归下降解析后**编译成闭包**：编译一次，之后每次点位推送只做算术，
 * 不做字符串解析。编译失败抛 CalcError，调用方回退 default 并告警。
 *
 * 文法（优先级由低到高，^ 右结合）：
 *   expr    := term (('+' | '-') term)*
 *   term    := unary (('*' | '/' | '%') unary)*
 *   unary   := ('-' | '+') unary | power
 *   power   := primary ('^' unary)?
 *   primary := number | 'value' | '(' expr ')'
 */

/** 表达式错误：语法/变量/字符非法，消息直接展示给配置者 */
export class CalcError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "CalcError";
  }
}

/** 词法单元：数字字面量 / value 变量 / 运算符或括号 / 结束标记 */
type Token =
  | { kind: "num"; value: number }
  | { kind: "var"; name: string }
  | { kind: "op"; op: string }
  | { kind: "eof" };

/** 标识符与数字字面量的词法正则 */
const IDENT_RE = /^[A-Za-z_][A-Za-z0-9_]*$/;
const NUM_RE = /^(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?/;

/** 表达式 → 词法单元序列（空白跳过，非法字符直接报错） */
function tokenize(src: string): Token[] {
  const out: Token[] = [];
  let i = 0;
  while (i < src.length) {
    const ch = src[i];
    if (ch === " " || ch === "\t" || ch === "\n" || ch === "\r") {
      i += 1;
      continue;
    }
    const rest = src.slice(i);
    const num = NUM_RE.exec(rest);
    if (num) {
      out.push({ kind: "num", value: Number(num[0]) });
      i += num[0].length;
      continue;
    }
    if (/[A-Za-z_]/.test(ch)) {
      let j = i + 1;
      while (j < src.length && /[A-Za-z0-9_]/.test(src[j])) j += 1;
      const word = src.slice(i, j);
      if (!IDENT_RE.test(word)) throw new CalcError(`无法识别的标识符：${word}`);
      if (word !== "value") throw new CalcError(`只允许使用 value 变量，不认识 ${word}`);
      out.push({ kind: "var", name: word });
      i = j;
      continue;
    }
    if ("+-*/%^()".includes(ch)) {
      out.push({ kind: "op", op: ch });
      i += 1;
      continue;
    }
    throw new CalcError(`不允许的字符：${ch}`);
  }
  out.push({ kind: "eof" });
  return out;
}

/** 编译后的求值函数：输入点位原始值，返回计算结果 */
export type CalcFn = (value: number) => number;

/**
 * 把表达式编译成求值函数。
 * @throws CalcError 语法错误、未闭合括号、非法变量、非法字符
 */
export function compileCalc(expr: string): CalcFn {
  const text = String(expr ?? "").trim();
  if (!text) throw new CalcError("表达式为空");

  const tokens = tokenize(text);
  let pos = 0;

  /** 取当前词法单元 */
  const peek = (): Token => tokens[pos];

  /** 断言并消费一个运算符（括号匹配用） */
  const expectOp = (op: string): void => {
    const t = peek();
    if (t.kind === "op" && t.op === op) {
      pos += 1;
      return;
    }
    throw new CalcError(`缺少 ${op}`);
  };

  /** 原子：数字、value 变量、算式或括号表达式 */
  const parsePrimary = (): CalcFn => {
    const t = peek();
    if (t.kind === "num") {
      pos += 1;
      const v = t.value;
      return () => v;
    }
    if (t.kind === "var") {
      pos += 1;
      return v => v;
    }
    if (t.kind === "op" && t.op === "(") {
      pos += 1;
      const inner = parseExpr();
      expectOp(")");
      return inner;
    }
    if (t.kind === "eof") throw new CalcError("表达式意外结束");
    throw new CalcError("表达式语法错误");
  };

  /** 一元正负号（允许 --value 这种叠写） */
  const parseUnary = (): CalcFn => {
    const t = peek();
    if (t.kind === "op" && (t.op === "-" || t.op === "+")) {
      pos += 1;
      const operand = parseUnary();
      return t.op === "-" ? v => -operand(v) : operand;
    }
    return parsePower();
  };

  /** 幂运算：^ 右结合（2^3^2 = 2^(3^2)） */
  const parsePower = (): CalcFn => {
    const base = parsePrimary();
    const t = peek();
    if (t.kind === "op" && t.op === "^") {
      pos += 1;
      const exp = parseUnary(); // 右结合
      return v => Math.pow(base(v), exp(v));
    }
    return base;
  };

  /** 乘除取余（优先级高于加减） */
  const parseTerm = (): CalcFn => {
    let left = parseUnary();
    for (;;) {
      const t = peek();
      if (t.kind !== "op" || !"*/%".includes(t.op)) break;
      const op = t.op;
      pos += 1;
      const right = parseUnary();
      const l = left;
      if (op === "*") left = v => l(v) * right(v);
      else if (op === "/") left = v => l(v) / right(v);
      else left = v => l(v) % right(v);
    }
    return left;
  };

  /** 加减（优先级最低） */
  const parseExpr = (): CalcFn => {
    let left = parseTerm();
    for (;;) {
      const t = peek();
      if (t.kind !== "op" || (t.op !== "+" && t.op !== "-")) break;
      const op = t.op;
      pos += 1;
      const right = parseTerm();
      const l = left;
      left = op === "+" ? v => l(v) + right(v) : v => l(v) - right(v);
    }
    return left;
  };

  const fn = parseExpr();
  if (peek().kind !== "eof") throw new CalcError("表达式尾部有多余内容");
  return fn;
}

/** 编译缓存：同一表达式在多次推送间只解析一次 */
const calcCache = new Map<string, CalcFn>();
/** 编译缓存上限：超了直接清空（表达式种类本来就不多，不做 LRU） */
const CALC_CACHE_MAX = 500;

/**
 * 求值（带编译缓存）。任何异常都返回 NaN，由调用方判定为无效并回退 default。
 */
export function evalCalc(expr: string, value: unknown): number {
  const key = String(expr ?? "").trim();
  if (!key) return Number(value);
  let fn = calcCache.get(key);
  if (!fn) {
    try {
      fn = compileCalc(key);
    } catch {
      return Number.NaN;
    }
    if (calcCache.size >= CALC_CACHE_MAX) calcCache.clear();
    calcCache.set(key, fn);
  }
  const num = typeof value === "number" ? value : Number(value);
  if (!Number.isFinite(num)) return Number.NaN;
  const result = fn(num);
  return Number.isFinite(result) ? result : Number.NaN;
}

/**
 * 只校验不执行，返回错误文案（编辑器表单用）；合法返回 null。
 * 校验时用 1 作为样例值，避免除零以外的路径分叉。
 */
export function validateCalc(expr: string): string | null {
  const text = String(expr ?? "").trim();
  if (!text) return null; // 空表示不计算公式
  try {
    const fn = compileCalc(text);
    const sample = fn(1);
    if (!Number.isFinite(sample)) return "表达式计算结果不是有限数字";
    return null;
  } catch (e) {
    return e instanceof CalcError ? e.message : "表达式无法解析";
  }
}
