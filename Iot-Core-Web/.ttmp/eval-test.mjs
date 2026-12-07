// src/views/scada/types/view-config.ts
var DEFAULT_STALE_TIMEOUT_MS = 1e4;

// src/views/scada/utils/safe-expression.ts
var CalcError = class extends Error {
  constructor(message) {
    super(message);
    this.name = "CalcError";
  }
};
var IDENT_RE = /^[A-Za-z_][A-Za-z0-9_]*$/;
var NUM_RE = /^(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?/;
function tokenize(src) {
  const out = [];
  let i = 0;
  while (i < src.length) {
    const ch = src[i];
    if (ch === " " || ch === "	" || ch === "\n" || ch === "\r") {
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
      if (!IDENT_RE.test(word)) throw new CalcError(`\u65E0\u6CD5\u8BC6\u522B\u7684\u6807\u8BC6\u7B26\uFF1A${word}`);
      if (word !== "value") throw new CalcError(`\u53EA\u5141\u8BB8\u4F7F\u7528 value \u53D8\u91CF\uFF0C\u4E0D\u8BA4\u8BC6 ${word}`);
      out.push({ kind: "var", name: word });
      i = j;
      continue;
    }
    if ("+-*/%^()".includes(ch)) {
      out.push({ kind: "op", op: ch });
      i += 1;
      continue;
    }
    throw new CalcError(`\u4E0D\u5141\u8BB8\u7684\u5B57\u7B26\uFF1A${ch}`);
  }
  out.push({ kind: "eof" });
  return out;
}
function compileCalc(expr) {
  const text = String(expr ?? "").trim();
  if (!text) throw new CalcError("\u8868\u8FBE\u5F0F\u4E3A\u7A7A");
  const tokens = tokenize(text);
  let pos = 0;
  const peek = () => tokens[pos];
  const expectOp = (op) => {
    const t = peek();
    if (t.kind === "op" && t.op === op) {
      pos += 1;
      return;
    }
    throw new CalcError(`\u7F3A\u5C11 ${op}`);
  };
  const parsePrimary = () => {
    const t = peek();
    if (t.kind === "num") {
      pos += 1;
      const v = t.value;
      return () => v;
    }
    if (t.kind === "var") {
      pos += 1;
      return (v) => v;
    }
    if (t.kind === "op" && t.op === "(") {
      pos += 1;
      const inner = parseExpr();
      expectOp(")");
      return inner;
    }
    if (t.kind === "eof") throw new CalcError("\u8868\u8FBE\u5F0F\u610F\u5916\u7ED3\u675F");
    throw new CalcError("\u8868\u8FBE\u5F0F\u8BED\u6CD5\u9519\u8BEF");
  };
  const parseUnary = () => {
    const t = peek();
    if (t.kind === "op" && (t.op === "-" || t.op === "+")) {
      pos += 1;
      const operand = parseUnary();
      return t.op === "-" ? (v) => -operand(v) : operand;
    }
    return parsePower();
  };
  const parsePower = () => {
    const base = parsePrimary();
    const t = peek();
    if (t.kind === "op" && t.op === "^") {
      pos += 1;
      const exp = parseUnary();
      return (v) => Math.pow(base(v), exp(v));
    }
    return base;
  };
  const parseTerm = () => {
    let left = parseUnary();
    for (; ; ) {
      const t = peek();
      if (t.kind !== "op" || !"*/%".includes(t.op)) break;
      const op = t.op;
      pos += 1;
      const right = parseUnary();
      const l = left;
      if (op === "*") left = (v) => l(v) * right(v);
      else if (op === "/") left = (v) => l(v) / right(v);
      else left = (v) => l(v) % right(v);
    }
    return left;
  };
  const parseExpr = () => {
    let left = parseTerm();
    for (; ; ) {
      const t = peek();
      if (t.kind !== "op" || t.op !== "+" && t.op !== "-") break;
      const op = t.op;
      pos += 1;
      const right = parseTerm();
      const l = left;
      left = op === "+" ? (v) => l(v) + right(v) : (v) => l(v) - right(v);
    }
    return left;
  };
  const fn = parseExpr();
  if (peek().kind !== "eof") throw new CalcError("\u8868\u8FBE\u5F0F\u5C3E\u90E8\u6709\u591A\u4F59\u5185\u5BB9");
  return fn;
}
var calcCache = /* @__PURE__ */ new Map();
var CALC_CACHE_MAX = 500;
function evalCalc(expr, value) {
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

// src/views/scada/utils/prop-meta.ts
var ENUM_VALUES = {
  display: ["inline", "block", "none"],
  visibility: ["visible", "hidden", "collapse"],
  "font-weight": ["normal", "bold", "bolder", "lighter", "100", "200", "300", "400", "500", "600", "700", "800", "900"],
  "font-style": ["normal", "italic", "oblique"],
  "font-stretch": [
    "normal",
    "ultra-condensed",
    "extra-condensed",
    "condensed",
    "semi-condensed",
    "semi-expanded",
    "expanded",
    "extra-expanded",
    "ultra-expanded"
  ],
  "text-anchor": ["start", "middle", "end"],
  "text-decoration": ["none", "underline", "overline", "line-through"],
  "dominant-baseline": [
    "auto",
    "middle",
    "hanging",
    "central",
    "ideographic",
    "alphabetic",
    "mathematical",
    "text-top",
    "text-bottom"
  ],
  "alignment-baseline": [
    "baseline",
    "middle",
    "before-edge",
    "after-edge",
    "text-before-edge",
    "text-after-edge",
    "central",
    "hanging",
    "ideographic",
    "mathematical"
  ],
  "stroke-linecap": ["butt", "round", "square"],
  "stroke-linejoin": ["miter", "round", "bevel"],
  "fill-rule": ["nonzero", "evenodd"],
  "paint-order": ["normal", "stroke", "fill", "markers"],
  "pointer-events": [
    "auto",
    "none",
    "all",
    "visiblePainted",
    "visibleFill",
    "visibleStroke",
    "visible",
    "painted",
    "fill",
    "stroke"
  ],
  "mix-blend-mode": [
    "normal",
    "multiply",
    "screen",
    "overlay",
    "darken",
    "lighten",
    "color-dodge",
    "color-burn",
    "hard-light",
    "soft-light",
    "difference",
    "exclusion",
    "hue",
    "saturation",
    "color",
    "luminosity"
  ],
  "writing-mode": ["lr-tb", "rl-tb", "tb-rl", "lr", "rl", "tb", "horizontal-tb", "vertical-rl", "vertical-lr"],
  direction: ["ltr", "rtl"],
  "vector-effect": ["none", "non-scaling-stroke", "non-scaling-fill", "non-scaling-size"],
  lengthAdjust: ["spacing", "spacingAndGlyphs"],
  preserveAspectRatio: [
    "none",
    "xMinYMin",
    "xMidYMin",
    "xMaxYMin",
    "xMinYMid",
    "xMidYMid",
    "xMaxYMid",
    "xMinYMax",
    "xMidYMax",
    "xMaxYMax",
    "xMinYMin meet",
    "xMidYMid meet",
    "xMaxYMax meet",
    "xMinYMin slice",
    "xMidYMid slice",
    "xMaxYMax slice"
  ],
  cursor: ["default", "pointer", "move", "crosshair", "text", "wait", "help", "not-allowed"],
  overflow: ["visible", "hidden", "scroll", "auto"],
  isolation: ["auto", "isolate"]
};
var ALL = ["rect", "circle", "ellipse", "line", "polyline", "polygon", "path", "text", "image"];
var SHAPE = ["rect", "circle", "ellipse", "line", "polyline", "polygon", "path"];
var BOXED = ["rect", "text", "image"];
function meta(prop, label, type, targetType, extra) {
  const out = { prop, label, type, targetType };
  if (type === "enum") out.enumValues = ENUM_VALUES[prop] ?? [];
  return Object.assign(out, extra);
}
var PROP_META_LIST = [
  // ---------- 几何 ----------
  meta("x", "\u6A2A\u5750\u6807", "length", "number", { elements: BOXED, geometry: true }),
  meta("y", "\u7EB5\u5750\u6807", "length", "number", { elements: BOXED, geometry: true }),
  meta("width", "\u5BBD\u5EA6", "length", "number", { elements: ["rect", "image"], geometry: true }),
  meta("height", "\u9AD8\u5EA6", "length", "number", { elements: ["rect", "image"], geometry: true }),
  meta("cx", "\u5706\u5FC3 X", "length", "number", { elements: ["circle", "ellipse"], geometry: true }),
  meta("cy", "\u5706\u5FC3 Y", "length", "number", { elements: ["circle", "ellipse"], geometry: true }),
  meta("r", "\u534A\u5F84", "length", "number", { elements: ["circle"], geometry: true }),
  meta("rx", "\u6A2A\u5411\u534A\u5F84 / \u5706\u89D2", "length", "number", { elements: ["ellipse", "rect"], geometry: true }),
  meta("ry", "\u7EB5\u5411\u534A\u5F84 / \u5706\u89D2", "length", "number", { elements: ["ellipse", "rect"], geometry: true }),
  meta("x1", "\u8D77\u70B9 X", "length", "number", { elements: ["line"], geometry: true }),
  meta("y1", "\u8D77\u70B9 Y", "length", "number", { elements: ["line"], geometry: true }),
  meta("x2", "\u7EC8\u70B9 X", "length", "number", { elements: ["line"], geometry: true }),
  meta("y2", "\u7EC8\u70B9 Y", "length", "number", { elements: ["line"], geometry: true }),
  meta("points", "\u9876\u70B9\u5217\u8868", "points", "string", { elements: ["polyline", "polygon"] }),
  meta("d", "\u8DEF\u5F84\u6570\u636E", "pathData", "string", { elements: ["path"] }),
  meta("pathLength", "\u8DEF\u5F84\u957F\u5EA6", "number", "number", { elements: ["path", "line"] }),
  // ---------- 填充与描边 ----------
  meta("fill", "\u586B\u5145\u8272", "paint", "color", { elements: ALL }),
  meta("fill-opacity", "\u586B\u5145\u900F\u660E\u5EA6", "number", "number", { elements: SHAPE }),
  meta("fill-rule", "\u586B\u5145\u89C4\u5219", "enum", "enum-svg", { elements: SHAPE }),
  meta("stroke", "\u63CF\u8FB9\u8272", "paint", "color", { elements: ALL }),
  meta("stroke-width", "\u7EBF\u5BBD", "length", "number", { elements: ALL }),
  meta("stroke-opacity", "\u63CF\u8FB9\u900F\u660E\u5EA6", "number", "number", { elements: ALL }),
  meta("stroke-dasharray", "\u865A\u7EBF\u6837\u5F0F", "dasharray", "string", { elements: ALL }),
  meta("stroke-dashoffset", "\u865A\u7EBF\u504F\u79FB", "number", "number", { elements: ALL }),
  meta("stroke-linecap", "\u7EBF\u7AEF\u6837\u5F0F", "enum", "enum-svg", { elements: SHAPE }),
  meta("stroke-linejoin", "\u62D0\u89D2\u6837\u5F0F", "enum", "enum-svg", { elements: SHAPE }),
  meta("stroke-miterlimit", "\u5C16\u89D2\u9650\u5236", "number", "number", { elements: SHAPE }),
  meta("paint-order", "\u7ED8\u5236\u987A\u5E8F", "enum", "enum-svg", { elements: ALL }),
  // ---------- 透明度与特效 ----------
  meta("opacity", "\u900F\u660E\u5EA6", "number", "number", { elements: ALL }),
  meta("mix-blend-mode", "\u6DF7\u5408\u6A21\u5F0F", "enum", "enum-svg", { elements: ALL }),
  meta("filter", "\u6EE4\u955C", "url", "string", { elements: ALL }),
  meta("clip-path", "\u88C1\u526A\u8DEF\u5F84", "url", "string", { elements: ALL }),
  meta("mask", "\u906E\u7F69", "url", "string", { elements: ALL }),
  // ---------- 显示与命中 ----------
  meta("display", "\u663E\u793A", "enum", "enum-svg", { elements: ALL }),
  meta("visibility", "\u53EF\u89C1\u6027", "enum", "enum-svg", { elements: ALL }),
  meta("pointer-events", "\u9F20\u6807\u54CD\u5E94", "enum", "enum-svg", { elements: ALL }),
  meta("cursor", "\u9F20\u6807\u6837\u5F0F", "enum", "enum-svg", { elements: ALL }),
  meta("overflow", "\u6EA2\u51FA\u5904\u7406", "enum", "enum-svg", { elements: ALL }),
  // ---------- 变换 ----------
  meta("transform", "\u53D8\u6362", "transformList", "string", { elements: ALL }),
  meta("transform-origin", "\u53D8\u6362\u539F\u70B9", "string", "string", { elements: ALL }),
  meta("vector-effect", "\u77E2\u91CF\u6548\u679C", "enum", "enum-svg", { elements: SHAPE }),
  // ---------- 文本 ----------
  meta("text", "\u6587\u672C\u5185\u5BB9", "text", "string", { elements: ["text"] }),
  meta("font-family", "\u5B57\u4F53", "string", "string", { elements: ["text"] }),
  meta("font-size", "\u5B57\u53F7", "length", "number", { elements: ["text"] }),
  meta("font-weight", "\u5B57\u91CD", "enum", "enum-svg", { elements: ["text"] }),
  meta("font-style", "\u5B57\u4F53\u6837\u5F0F", "enum", "enum-svg", { elements: ["text"] }),
  meta("font-stretch", "\u5B57\u5BBD", "enum", "enum-svg", { elements: ["text"] }),
  meta("text-anchor", "\u6C34\u5E73\u5BF9\u9F50", "enum", "enum-svg", { elements: ["text"] }),
  meta("text-decoration", "\u6587\u672C\u88C5\u9970", "enum", "enum-svg", { elements: ["text"] }),
  meta("letter-spacing", "\u5B57\u95F4\u8DDD", "length", "number", { elements: ["text"] }),
  meta("word-spacing", "\u8BCD\u95F4\u8DDD", "length", "number", { elements: ["text"] }),
  meta("line-height", "\u884C\u9AD8", "number", "number", { elements: ["text"] }),
  meta("dominant-baseline", "\u57FA\u7EBF\u5BF9\u9F50", "enum", "enum-svg", { elements: ["text"] }),
  meta("alignment-baseline", "\u5BF9\u9F50\u57FA\u7EBF", "enum", "enum-svg", { elements: ["text"] }),
  meta("baseline-shift", "\u57FA\u7EBF\u504F\u79FB", "string", "string", { elements: ["text"] }),
  meta("direction", "\u6587\u5B57\u65B9\u5411", "enum", "enum-svg", { elements: ["text"] }),
  meta("writing-mode", "\u4E66\u5199\u6A21\u5F0F", "enum", "enum-svg", { elements: ["text"] }),
  meta("dx", "X \u504F\u79FB", "length", "number", { elements: ["text"] }),
  meta("dy", "Y \u504F\u79FB", "length", "number", { elements: ["text"] }),
  meta("textLength", "\u6587\u672C\u957F\u5EA6", "length", "number", { elements: ["text"] }),
  meta("lengthAdjust", "\u957F\u5EA6\u8C03\u6574", "enum", "enum-svg", { elements: ["text"] }),
  // ---------- 图片 ----------
  meta("href", "\u56FE\u7247\u5730\u5740", "url", "string", { elements: ["image"] }),
  meta("xlink:href", "\u56FE\u7247\u5730\u5740\uFF08\u517C\u5BB9\uFF09", "url", "string", { elements: ["image"] }),
  meta("preserveAspectRatio", "\u586B\u5145\u6A21\u5F0F", "enum", "enum-svg", { elements: ["image"] })
];
var PROP_META = PROP_META_LIST.reduce((acc, m) => {
  acc[m.prop] = m;
  return acc;
}, {});
function propMetaOf(prop) {
  return PROP_META[prop];
}

// src/views/scada/utils/validator.ts
var COLOR_RE = /^#([0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$/i;
var RGB_RE = /^rgba?\([\d\s.,%]+\)$/i;
var PAINT_URL_RE = /^url\(#[\w-]+\)$/;
var POINTS_RE = /^\s*-?\d+(?:\.\d+)?(?:[,\s]+-?\d+(?:\.\d+)?)*\s*$/;
var PATH_START_RE = /^[Mm]\s*-?\d/;
var TRANSFORM_RE = /^(rotate|translate|scale|skewX|skewY|matrix)\([^()]*\)(\s+(rotate|translate|scale|skewX|skewY|matrix)\([^()]*\))*$/;
var DASH_RE = /^(none|(\d+(\.\d+)?\s*)+)$/;
var URL_RE = /^(https?:|data:|url\(#|\/|\.\/|\.\.\/)/;
function isColor(v) {
  return typeof v === "string" && (COLOR_RE.test(v) || RGB_RE.test(v));
}
function isPaint(v) {
  return isColor(v) || v === "none" || typeof v === "string" && PAINT_URL_RE.test(v);
}
var ARG_LABEL = {
  points: "\u9876\u70B9\u5217\u8868",
  pathData: "\u8DEF\u5F84\u6570\u636E",
  transformList: "\u53D8\u6362\u5217\u8868",
  dasharray: "\u865A\u7EBF\u6837\u5F0F",
  url: "URL \u5F15\u7528"
};
function checkArgSyntax(prop, value) {
  const argType = propMetaOf(prop)?.type;
  if (!argType || !ARG_LABEL[argType]) return null;
  if (typeof value !== "string") return `${prop} \u9700\u8981${ARG_LABEL[argType]}\u5B57\u7B26\u4E32\uFF0C\u6536\u5230 ${describe(value)}`;
  const text = value.trim();
  switch (argType) {
    case "points":
      return POINTS_RE.test(text) ? null : `\u9876\u70B9\u5217\u8868\u683C\u5F0F\u5E94\u4E3A "x1,y1 x2,y2 \u2026"`;
    case "pathData":
      return PATH_START_RE.test(text) ? null : "\u8DEF\u5F84\u6570\u636E\u5FC5\u987B\u4EE5 M / m \u5F00\u5934";
    case "transformList":
      return TRANSFORM_RE.test(text) ? null : "\u53D8\u6362\u683C\u5F0F\u5982 rotate(45) / translate(10,20)\uFF0C\u591A\u4E2A\u7528\u7A7A\u683C\u5206\u9694";
    case "dasharray":
      return DASH_RE.test(text) ? null : `\u865A\u7EBF\u6837\u5F0F\u5E94\u4E3A none \u6216\u6570\u5B57\u5E8F\u5217\uFF08\u5982 "4 2"\uFF09`;
    case "url":
      return URL_RE.test(text) || PAINT_URL_RE.test(text) ? null : `${prop} \u9700\u8981 URL \u6216 url(#id) \u5F15\u7528`;
    default:
      return null;
  }
}
function checkValue(targetType, prop, value) {
  if (prop === "text") return null;
  const argErr = checkArgSyntax(prop, value);
  if (argErr) return argErr;
  switch (targetType) {
    case "number":
      if (typeof value === "number" && Number.isFinite(value)) return null;
      if (typeof value === "string" && /^-?\d+(\.\d+)?(px|%|em|pt)?$/.test(value)) return null;
      return `\u9700\u8981\u6570\u5B57\uFF0C\u6536\u5230 ${describe(value)}`;
    case "boolean":
      return `SVG \u6CA1\u6709\u5E03\u5C14\u5C5E\u6027\uFF0C${prop} \u8BF7\u6539\u7528 enum-svg\uFF08\u5982 display: inline/none\uFF09`;
    case "color":
      if (propMetaOf(prop)?.type === "paint") {
        return isPaint(value) ? null : `\u9700\u8981\u989C\u8272\uFF08#rrggbb / none / url(#id)\uFF09\uFF0C\u6536\u5230 ${describe(value)}`;
      }
      return isColor(value) ? null : `\u9700\u8981\u989C\u8272\u503C\uFF08#rrggbb \u7B49\uFF09\uFF0C\u6536\u5230 ${describe(value)}`;
    case "string":
      return typeof value === "string" ? null : `\u9700\u8981\u5B57\u7B26\u4E32\uFF0C\u6536\u5230 ${describe(value)}`;
    case "enum-svg": {
      const meta2 = propMetaOf(prop);
      const allowed = meta2?.enumValues ?? [];
      if (typeof value !== "string") return `\u9700\u8981\u679A\u4E3E\u5B57\u7B26\u4E32\uFF0C\u6536\u5230 ${describe(value)}`;
      if (allowed.length && !allowed.includes(value)) return `${prop} \u4E0D\u63A5\u53D7 "${value}"\uFF0C\u53EF\u9009\uFF1A${allowed.slice(0, 6).join(" / ")}${allowed.length > 6 ? " \u2026" : ""}`;
      return null;
    }
    default:
      return "\u672A\u77E5\u7684\u76EE\u6807\u7C7B\u578B";
  }
}
function describe(v) {
  if (typeof v === "string") return `"${v}"`;
  if (v === null) return "null";
  if (v === void 0) return "undefined";
  return String(v);
}

// src/views/scada/runtime/evaluate.ts
function timeMs(raw) {
  const text = (raw ?? "").trim();
  if (!text) return Number.NaN;
  const ms = /^(.*T\d{2}:\d{2}:\d{2})\.(\d{3})\d+(.*)$/.exec(text);
  const normalized = ms ? `${ms[1]}.${ms[2]}${ms[3]}` : text;
  return Date.parse(normalized);
}
function invalidReason(pack, options = {}) {
  if (!pack) return "\u70B9\u4F4D\u6682\u65E0\u6570\u636E";
  if (pack.Msg !== "ok") return `\u8D28\u91CF\u7801\u5F02\u5E38\uFF08${pack.Msg || "\u7A7A"}\uFF09`;
  if (pack.Value === null || pack.Value === void 0) return "\u70B9\u4F4D\u503C\u4E3A\u7A7A";
  const stale = Math.max(options.staleTimeoutMs ?? DEFAULT_STALE_TIMEOUT_MS, 0);
  if (stale > 0) {
    const at = timeMs(pack.Time);
    if (Number.isFinite(at)) {
      const age = (options.now ?? Date.now()) - at;
      if (age > stale) return `\u6570\u636E\u5DF2\u8FC7\u671F ${Math.round(age / 1e3)} \u79D2\uFF08\u9608\u503C ${Math.round(stale / 1e3)} \u79D2\uFF09`;
    }
  }
  return null;
}
var regexCache = /* @__PURE__ */ new Map();
function cachedRegex(pattern) {
  if (regexCache.has(pattern)) return regexCache.get(pattern) ?? null;
  let re = null;
  try {
    re = new RegExp(pattern);
  } catch {
    re = null;
  }
  if (regexCache.size > 200) regexCache.clear();
  regexCache.set(pattern, re);
  return re;
}
function matchCondition(val, rule) {
  const compare = rule.val;
  switch (rule.op) {
    case "eq":
      return val === compare;
    case "ne":
      return val !== compare;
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
      return Array.isArray(compare) && compare.some((v) => v === val);
    case "nin":
      return Array.isArray(compare) && !compare.some((v) => v === val);
    case "isNull":
      return val === null || val === void 0 || val === "";
    case "notNull":
      return !(val === null || val === void 0 || val === "");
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
function withThousand(text) {
  const neg = text.startsWith("-");
  const body = neg ? text.slice(1) : text;
  const [int, frac] = body.split(".");
  const grouped = int.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return `${neg ? "-" : ""}${grouped}${frac !== void 0 ? `.${frac}` : ""}`;
}
function formatValue(value, format) {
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
function resolveBinding(prop, binding, packs2, options = {}) {
  if (!binding.tag) return { status: "static" };
  if (binding.enabled === false) return { status: "static" };
  const bad = invalidReason(packs2[binding.tag], options);
  if (bad) {
    const fallback = binding.invalid !== void 0 ? binding.invalid : binding.default;
    return { status: "invalid", value: fallback, reason: bad };
  }
  const raw = packs2[binding.tag].Value;
  let calcValue = raw;
  if (binding.calc) {
    const computed = evalCalc(binding.calc, raw);
    if (!Number.isFinite(computed)) {
      return { status: "fallback", value: binding.default, reason: `calc \u6C42\u503C\u5931\u8D25\uFF1A${binding.calc}` };
    }
    calcValue = computed;
  }
  let picked;
  if (!binding.conditions?.length) {
    picked = calcValue;
  } else {
    for (const rule of binding.conditions) {
      if (matchCondition(calcValue, rule)) {
        picked = rule.result;
        break;
      }
    }
  }
  const output = picked !== void 0 ? picked : binding.default;
  const formattable = binding.targetType === "number" || binding.targetType === "string";
  const formatted = formattable ? formatValue(output, binding.format) : output;
  const err = checkValue(binding.targetType, prop, formatted);
  if (err) {
    const fallbackErr = checkValue(binding.targetType, prop, binding.default);
    return {
      status: "fallback",
      value: binding.default,
      reason: `${err}${fallbackErr ? `\uFF1B\u515C\u5E95\u503C\u540C\u6837\u4E0D\u5408\u89C4\uFF1A${fallbackErr}` : ""}`
    };
  }
  return { status: "ok", value: formatted };
}

// .ttmp/eval-test.ts
var fail = 0;
function eq(name, got, want) {
  const ok = JSON.stringify(got) === JSON.stringify(want);
  if (ok === false) {
    fail += 1;
    console.log(`FAIL ${name}: got ${JSON.stringify(got)} want ${JSON.stringify(want)}`);
  } else {
    console.log(`ok   ${name}`);
  }
}
var now = Date.parse("2026-11-29T10:00:00.000+08:00");
var packs = {
  t1: { PointId: 1, Tag: "t1", Value: 43.75, Type: 14, Msg: "ok", Time: "2026-11-29T10:00:00.000+08:00" },
  t2: { PointId: 2, Tag: "t2", Value: null, Type: 1, Msg: "ok", Time: "2026-11-29T10:00:00.000+08:00" },
  t3: { PointId: 3, Tag: "t3", Value: 1, Type: 1, Msg: "bad", Time: "2026-11-29T10:00:00.000+08:00" },
  t4: { PointId: 4, Tag: "t4", Value: 5, Type: 1, Msg: "ok", Time: "2026-11-29T09:00:00.000+08:00" }
};
var colorBinding = {
  targetType: "color",
  tag: "t1",
  conditions: [
    { op: "gt", val: 45, result: "#ff0000" },
    { op: "gt", val: 40, result: "#ffaa00" },
    { op: "between", val: [20, 40], result: "#00bb00" }
  ],
  default: "#999999",
  invalid: "#666666"
};
eq("gt \u547D\u4E2D", resolveBinding("fill", colorBinding, packs, { now }).value, "#ffaa00");
eq("\u72B6\u6001", resolveBinding("fill", colorBinding, packs, { now }).status, "ok");
var textBinding = {
  targetType: "string",
  tag: "t1",
  conditions: [],
  default: "--",
  format: { precision: 2, unit: " Hz", thousand: false }
};
eq("\u683C\u5F0F\u5316\u7CBE\u5EA6+\u5355\u4F4D", resolveBinding("text", textBinding, packs, { now }).value, "43.75 Hz");
var calcBinding = { targetType: "number", tag: "t1", calc: "value * 100", conditions: [], default: -1 };
eq("calc", resolveBinding("stroke-width", calcBinding, packs, { now }).value, 4375);
var calcBad = { targetType: "number", tag: "t1", calc: "value ** 2", conditions: [], default: -1 };
eq("calc \u975E\u6CD5\u56DE\u9000", resolveBinding("stroke-width", calcBad, packs, { now }).status, "fallback");
eq("calc \u975E\u6CD5\u503C", resolveBinding("stroke-width", calcBad, packs, { now }).value, -1);
eq("\u7A7A\u503C invalid", resolveBinding("text", { ...textBinding, tag: "t2", invalid: "\u4E2D\u65AD" }, packs, { now }).value, "\u4E2D\u65AD");
eq("\u7A7A\u503C\u65E0 invalid \u7528 default", resolveBinding("text", { ...textBinding, tag: "t2" }, packs, { now }).value, "--");
eq("\u8D28\u91CF\u7801\u5F02\u5E38", resolveBinding("text", { ...textBinding, tag: "t3" }, packs, { now }).status, "invalid");
eq("\u8D85\u65F6", resolveBinding("text", { ...textBinding, tag: "t4" }, packs, { now }).status, "invalid");
eq("\u8D85\u65F6\u9608\u503C\u653E\u5BBD\u5219 ok", resolveBinding("text", { ...textBinding, tag: "t4" }, packs, { now, staleTimeoutMs: 72e5 }).status, "ok");
var enumBad = { targetType: "enum-svg", tag: "t1", conditions: [{ op: "always", result: "flex" }], default: "none" };
eq("\u679A\u4E3E\u975E\u6CD5\u56DE\u9000 default", resolveBinding("display", enumBad, packs, { now }).value, "none");
var enumOk = { ...enumBad, conditions: [{ op: "always", result: "none" }] };
eq("\u679A\u4E3E\u5408\u6CD5", resolveBinding("display", enumOk, packs, { now }).value, "none");
var dash = { targetType: "string", tag: "t1", conditions: [{ op: "always", result: "4 2" }], default: "none" };
eq("dasharray \u5408\u6CD5", resolveBinding("stroke-dasharray", dash, packs, { now }).status, "ok");
var dashBad = { ...dash, conditions: [{ op: "always", result: "4,2,x" }] };
eq("dasharray \u975E\u6CD5\u56DE\u9000", resolveBinding("stroke-dasharray", dashBad, packs, { now }).status, "fallback");
eq("\u9759\u6001", resolveBinding("fill", { ...colorBinding, tag: void 0 }, packs, { now }).status, "static");
eq("\u505C\u7528", resolveBinding("fill", { ...colorBinding, enabled: false }, packs, { now }).status, "static");
eq("\u5343\u5206\u4F4D", formatValue(1234567891e-3, { precision: 1, thousand: true }), "1,234,567.9");
eq("\u524D\u7F00\u540E\u7F00", formatValue(12, { prefix: "\u2248", unit: "kPa" }), "\u224812kPa");
eq("\u989C\u8272\u4E0D\u683C\u5F0F\u5316", resolveBinding("fill", { ...colorBinding, conditions: [{ op: "always", result: "#ff0000" }], format: { prefix: "x" } }, packs, { now }).value, "#ff0000");
eq("in", matchCondition(2, { op: "in", val: [1, 2, 3], result: 0 }), true);
eq("nin", matchCondition(4, { op: "nin", val: [1, 2, 3], result: 0 }), true);
eq("isNull \u7A7A\u4E32", matchCondition("", { op: "isNull", result: 0 }), true);
eq("regex", matchCondition("RUN_01", { op: "regex", val: "^RUN", result: 0 }), true);
eq("between \u8FB9\u754C", matchCondition(40, { op: "between", val: [20, 40], result: 0 }), true);
eq("always", matchCondition(null, { op: "always", result: 0 }), true);
eq("\u65E0 pack \u539F\u56E0", invalidReason(void 0), "\u70B9\u4F4D\u6682\u65E0\u6570\u636E");
console.log(fail ? `
${fail} FAILED` : "\nALL PASS");
process.exit(fail ? 1 : 0);
