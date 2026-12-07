/**
 * 绑定配置校验（v2 文档第 18 章）。
 *
 * 一句话原则：`result` / `default` / `invalid` 的 JSON 值必须能被该属性的 SVG 参数类型
 * 直接接受。不接受就报错（编辑器侧拦保存），运行时则回退 default 并告警——绝不"猜着转"。
 *
 * 唯一宽松项是 `prop === "text"`：任意类型都转字符串，所以状态文本可以直接写中文。
 */
import type {
  BindingFile,
  BindingValue,
  ConditionOp,
  PointItem,
  PropBindingEntry,
  PropValueType
} from "../types/view-config";
import { NUMERIC_PROPS, PROP_META, isValidProp, propMetaOf } from "./prop-meta";
import { validateCalc } from "./safe-expression";
import { bareScadaTag } from "@/utils/scadaTag";

/** 问题级别：error 拦保存，warn 只提示 */
export type IssueLevel = "error" | "warn";

/** 一条校验问题：定位到元素与属性，msg 直接给人看 */
export interface BindingIssue {
  level: IssueLevel;
  elementId: string;
  prop: string;
  msg: string;
}

/** 各类值的语法正则：#hex / rgb() / url(#id) / 坐标序列 / 路径开头 / transform 链 / 虚线 / 地址前缀 */
const COLOR_RE = /^#([0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$/i;
const RGB_RE = /^rgba?\([\d\s.,%]+\)$/i;
const PAINT_URL_RE = /^url\(#[\w-]+\)$/;
const POINTS_RE = /^\s*-?\d+(?:\.\d+)?(?:[,\s]+-?\d+(?:\.\d+)?)*\s*$/;
const PATH_START_RE = /^[Mm]\s*-?\d/;
const TRANSFORM_RE =
  /^(rotate|translate|scale|skewX|skewY|matrix)\([^()]*\)(\s+(rotate|translate|scale|skewX|skewY|matrix)\([^()]*\))*$/;
const DASH_RE = /^(none|(\d+(\.\d+)?\s*)+)$/;
// 可直接请求的地址：http(s) / data:image / url(#id) / 站内相对路径
const URL_RE = /^(https?:|data:|url\(#|\/|\.\/|\.\.\/)/;

/** 颜色写法：#rrggbb 等十六进制或 rgb()/rgba() */
export function isColor(v: unknown): boolean {
  return typeof v === "string" && (COLOR_RE.test(v) || RGB_RE.test(v));
}

/** 填充/描边写法：颜色 + none + url(#渐变引用) */
export function isPaint(v: unknown): boolean {
  return isColor(v) || v === "none" || (typeof v === "string" && PAINT_URL_RE.test(v));
}

/** 需要做语法校验的参数类型 → 中文名（未在此表里的参数类型不做结构校验） */
const ARG_LABEL: Record<string, string> = {
  points: "顶点列表",
  pathData: "路径数据",
  transformList: "变换列表",
  dasharray: "虚线样式",
  url: "URL 引用"
};

/**
 * 按 SVG 参数类型做语法校验（v2 18.1）。
 *
 * points / d / transform / stroke-dasharray / href 这几类都是"字符串里带结构"，
 * 光看 targetType=string 判不出来，必须按各自的语法卡一道；其余参数类型放行。
 */
function checkArgSyntax(prop: string, value: BindingValue): string | null {
  const argType = propMetaOf(prop)?.type;
  if (!argType || !ARG_LABEL[argType]) return null;
  if (typeof value !== "string") return `${prop} 需要${ARG_LABEL[argType]}字符串，收到 ${describe(value)}`;
  const text = value.trim();
  switch (argType) {
    case "points":
      return POINTS_RE.test(text) ? null : `顶点列表格式应为 "x1,y1 x2,y2 …"`;
    case "pathData":
      return PATH_START_RE.test(text) ? null : "路径数据必须以 M / m 开头";
    case "transformList":
      return TRANSFORM_RE.test(text) ? null : "变换格式如 rotate(45) / translate(10,20)，多个用空格分隔";
    case "dasharray":
      return DASH_RE.test(text) ? null : `虚线样式应为 none 或数字序列（如 "4 2"）`;
    case "url":
      // href 允许 http / data / 相对路径；filter / clip-path / mask 只允许 url(#id)
      return URL_RE.test(text) || PAINT_URL_RE.test(text) ? null : `${prop} 需要 URL 或 url(#id) 引用`;
    default:
      return null;
  }
}

/**
 * 按目标类型校验一个输出值。`text` 属性永远放行。
 * 返回错误文案，合法返回 null。
 */
export function checkValue(targetType: PropValueType, prop: string, value: BindingValue): string | null {
  if (prop === "text") return null; // 唯一跨类型出口

  // 留空 = 未配置：运行期 writeProp 对数值属性会跳过写入并保留画面原值，
  // 所以空值（兜底值/无效值/规则结果）不应在保存校验里被当成类型错误
  if (value === "" || value === null || value === undefined) return null;

  const argErr = checkArgSyntax(prop, value);
  if (argErr) return argErr;

  switch (targetType) {
    case "number":
      if (typeof value === "number" && Number.isFinite(value)) return null;
      if (typeof value === "string" && /^-?\d+(\.\d+)?(px|%|em|pt)?$/.test(value)) return null;
      return `需要数字，收到 ${describe(value)}`;
    case "boolean":
      // SVG 没有布尔属性，必须先在编辑器里转成枚举（v2 18.4）
      return `SVG 没有布尔属性，${prop} 请改用 enum-svg（如 display: inline/none）`;
    case "color":
      // fill / stroke 是 paint 型，除颜色外还接受 none 与 url(#渐变)
      if (propMetaOf(prop)?.type === "paint") {
        return isPaint(value) ? null : `需要颜色（#rrggbb / none / url(#id)），收到 ${describe(value)}`;
      }
      return isColor(value) ? null : `需要颜色值（#rrggbb 等），收到 ${describe(value)}`;
    case "string":
      return typeof value === "string" ? null : `需要字符串，收到 ${describe(value)}`;
    case "enum-svg": {
      const meta = propMetaOf(prop);
      const allowed = meta?.enumValues ?? [];
      if (typeof value !== "string") return `需要枚举字符串，收到 ${describe(value)}`;
      if (allowed.length && !allowed.includes(value))
        return `${prop} 不接受 "${value}"，可选：${allowed.slice(0, 6).join(" / ")}${allowed.length > 6 ? " …" : ""}`;
      return null;
    }
    default:
      return "未知的目标类型";
  }
}

/** 把任意值写成可读文案（错误提示里带原文，方便定位配置） */
function describe(v: unknown): string {
  if (typeof v === "string") return `"${v}"`;
  if (v === null) return "null";
  if (v === undefined) return "undefined";
  return String(v);
}

/** 数值类属性走 NUMERIC_PROPS，其余走原字符串（运行时写入策略，编辑器预览也复用） */
export function normalizeForWrite(prop: string, value: BindingValue): string {
  if (NUMERIC_PROPS.has(prop)) {
    const n = Number(value);
    return Number.isFinite(n) ? String(n) : String(value);
  }
  return String(value);
}

/** 条件算子的中文名（下拉与漂移提示共用） */
const OP_LABEL: Record<ConditionOp, string> = {
  eq: "等于",
  ne: "不等于",
  gt: "大于",
  gte: "大于等于",
  lt: "小于",
  lte: "小于等于",
  between: "区间",
  in: "命中集合",
  nin: "不在集合",
  isNull: "为空",
  notNull: "非空",
  regex: "正则匹配",
  always: "恒成立"
};

/** 算子 → 中文名（未知算子原样返回） */
export function opLabel(op: string): string {
  return OP_LABEL[op as ConditionOp] ?? op;
}

/** 需要对比值的算子（isNull/notNull/always 不需要） */
export function opNeedsVal(op: ConditionOp): boolean {
  return op !== "isNull" && op !== "notNull" && op !== "always";
}

/** 是否需要左右两个区间值（between） */
export function opNeedsRange(op: ConditionOp): boolean {
  return op === "between";
}

/** 是否需要一组枚举值（in / nin） */
export function opNeedsList(op: ConditionOp): boolean {
  return op === "in" || op === "nin";
}

/** 只适用于数字点位的算子 */
export function opNumericOnly(op: ConditionOp): boolean {
  return ["gt", "gte", "lt", "lte", "between"].includes(op);
}

/**
 * 单条绑定校验。
 */
export function validateBinding(entry: PropBindingEntry): BindingIssue[] {
  const issues: BindingIssue[] = [];
  const push = (level: IssueLevel, msg: string) =>
    issues.push({ level, elementId: entry.elementId, prop: entry.prop, msg });

  if (!entry.elementId) push("error", "缺少 elementId");
  if (!isValidProp(entry.prop)) {
    push("error", `属性 ${entry.prop} 未登记，不能绑定`);
    return issues;
  }

  const meta = PROP_META[entry.prop];
  if (meta.targetType !== "string" && entry.targetType !== meta.targetType) {
    // number 属性允许 string 结果（如 "12px"），由 checkValue 兜住；反向不允许
    push("error", `${entry.prop} 的目标类型应为 ${meta.targetType}，当前为 ${entry.targetType}`);
  }

  if (entry.calc) {
    const err = validateCalc(entry.calc);
    if (err) push("error", `calc 表达式非法：${err}`);
  }

  const checkOne = (where: string, value: BindingValue) => {
    const err = checkValue(entry.targetType, entry.prop, value);
    if (err) push("error", `${where}：${err}`);
  };

  checkOne("兜底默认值", entry.default);
  if (entry.invalid !== undefined) checkOne("无效值", entry.invalid);

  let prevBetweenMax: number | null = null;
  entry.conditions.forEach((rule, i) => {
    const at = `第 ${i + 1} 条条件`;
    if (opNeedsVal(rule.op)) {
      if (rule.val === undefined || rule.val === "") push("error", `${at}（${opLabel(rule.op)}）缺少对比值`);
    }
    if (opNeedsRange(rule.op)) {
      const arr = rule.val;
      const blank = (v: unknown) => v === "" || v === undefined || v === null;
      if (!Array.isArray(arr) || arr.length !== 2) push("error", `${at}（区间）需要 [min, max]`);
      else if (blank(arr[0]) || blank(arr[1])) push("warn", `${at}（区间）上下界未填全`);
      else {
        const [min, max] = arr.map(Number);
        if (!Number.isFinite(min) || !Number.isFinite(max)) push("error", `${at}（区间）上下界必须是数字`);
        else {
          if (min > max) push("error", `${at}（区间）下界 ${min} 大于上界 ${max}`);
          if (prevBetweenMax !== null && min < prevBetweenMax) {
            push("warn", `${at}（区间）与上一条区间存在重叠，上一条会先命中`);
          }
          prevBetweenMax = prevBetweenMax === null ? max : Math.max(prevBetweenMax, max);
        }
      }
    }
    if (opNeedsList(rule.op)) {
      if (!Array.isArray(rule.val) || rule.val.length === 0) push("error", `${at}（${opLabel(rule.op)}）需要非空数组`);
    }
    if (rule.op === "regex") {
      try {
        new RegExp(String(rule.val));
      } catch {
        push("error", `${at}（正则）表达式无效`);
      }
    }
    checkOne(`${at}的结果`, rule.result);
  });

  if (entry.conditions.length === 0 && !entry.tag) {
    push("warn", "既没有点位也没有条件，该绑定不会产生任何动态效果");
  }

  return issues;
}

/** 整份 binding.json 校验；elementIds 用于交叉核对，points 是编辑器当前的点位元信息 */
export function validateBindingFile(file: BindingFile, elementIds: string[], points: PointItem[] = []): BindingIssue[] {
  const issues: BindingIssue[] = [];
  const ids = new Set(elementIds);

  /** 事件写值要判断可写性与数据类型：画面自带清单 + 本地累积元信息合并，后者优先 */
  const pointMeta = new Map<string, PointItem | BindingFile["points"][number]>();
  for (const item of file.points ?? []) pointMeta.set(bareScadaTag(item.tag), item);
  for (const item of points) pointMeta.set(bareScadaTag(item.tag), item);

  if (file.version !== "1.0") {
    issues.push({ level: "warn", elementId: "", prop: "", msg: `binding 版本为 ${file.version}，当前只认 1.0` });
  }

  const seen = new Set<string>();
  for (const entry of file.bindings ?? []) {
    if (entry.elementId && !ids.has(entry.elementId)) {
      issues.push({
        level: "error",
        elementId: entry.elementId,
        prop: entry.prop,
        msg: "绑定的元素在 SVG 中不存在（可能已被删除）"
      });
    }
    const key = `${entry.elementId}#${entry.prop}`;
    if (seen.has(key)) {
      issues.push({
        level: "warn",
        elementId: entry.elementId,
        prop: entry.prop,
        msg: "同一元素的同一属性配置了多条绑定，运行时按 priority 取最高（相同则后者覆盖）"
      });
    }
    seen.add(key);
    issues.push(...validateBinding(entry));
  }

  for (const ev of file.events ?? []) {
    if (ev.elementId && !ids.has(ev.elementId)) {
      issues.push({ level: "error", elementId: ev.elementId, prop: ev.event, msg: "事件的元素在 SVG 中不存在" });
    }
    if (!ev.actions?.length) {
      issues.push({ level: "warn", elementId: ev.elementId, prop: ev.event, msg: "事件没有配置任何动作" });
    }
    for (const act of ev.actions ?? []) {
      const isWrite = act.type === "writeTag" || act.type === "confirmWrite" || act.type === "promptWrite";
      const isTarget = act.type === "openScreen" || act.type === "popupPanel";
      if (isWrite && !act.tag) {
        issues.push({ level: "error", elementId: ev.elementId, prop: ev.event, msg: `${act.type} 缺少目标点位` });
      }
      if (isTarget && !act.code) {
        issues.push({ level: "error", elementId: ev.elementId, prop: ev.event, msg: `${act.type} 缺少目标画面编码` });
      }
      if (isTarget && act.code && act.code === file.sceneCode) {
        issues.push({ level: "warn", elementId: ev.elementId, prop: ev.event, msg: `${act.type} 的目标就是当前画面` });
      }
      if (!isWrite || !act.tag) continue;

      const meta = pointMeta.get(bareScadaTag(act.tag));
      if (!meta) {
        issues.push({
          level: "warn",
          elementId: ev.elementId,
          prop: ev.event,
          msg: `点位 ${act.tag} 未登记元信息，运行时按写入值推断类型（可能被采集器拒绝）`
        });
      } else if (meta.accessMode !== "write" && meta.accessMode !== "readwrite") {
        issues.push({
          level: "error",
          elementId: ev.elementId,
          prop: ev.event,
          msg: `点位 ${act.tag} 为只读，事件不能写入`
        });
      }
      if (act.type === "promptWrite") {
        if (meta?.dataType && meta.dataType !== "int" && meta.dataType !== "float") {
          issues.push({
            level: "error",
            elementId: ev.elementId,
            prop: ev.event,
            msg: `${act.tag} 不是数值点位，不能用「点击后输入」写入`
          });
        }
        const prompt = act.prompt;
        if (prompt) {
          if (prompt.min !== undefined && prompt.max !== undefined && prompt.min > prompt.max) {
            issues.push({
              level: "error",
              elementId: ev.elementId,
              prop: ev.event,
              msg: "写入输入框的最小值不能大于最大值"
            });
          }
          if (prompt.precision !== undefined && (prompt.precision < 0 || prompt.precision > 4)) {
            issues.push({
              level: "error",
              elementId: ev.elementId,
              prop: ev.event,
              msg: "写入输入框的小数位只能是 0~4"
            });
          }
        }
      }
    }
  }

  // 悬停反馈：颜色只收 3/6 位 hex（运行期要拼进 CSS/filter），没事件的元素不加反馈
  const eventElements = new Set((file.events ?? []).map(ev => ev.elementId));
  for (const hover of file.hovers ?? []) {
    if (!hover?.elementId) continue;
    if (!ids.has(hover.elementId)) {
      issues.push({ level: "warn", elementId: hover.elementId, prop: "hover", msg: "悬停反馈的元素在 SVG 中不存在" });
    } else if (!eventElements.has(hover.elementId)) {
      issues.push({ level: "warn", elementId: hover.elementId, prop: "hover", msg: "元素没有事件，悬停反馈不会生效" });
    }
    if (hover.color && !/^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/i.test(String(hover.color))) {
      issues.push({ level: "error", elementId: hover.elementId, prop: "hover", msg: "悬停颜色必须是 #rgb 或 #rrggbb" });
    }
  }

  return issues;
}

/** 统计 error 数量（保存/发布前置判断） */
export function countErrors(issues: BindingIssue[]): number {
  return issues.filter(i => i.level === "error").length;
}

/** 条件规则摘要，编辑器面板与版本列表展示共用 */
export function summarizeConditions(entry: PropBindingEntry): string {
  const rules = entry.conditions ?? [];
  // 无条件 = 直通：输出就是 calc 后的原始值（v2 附录 A.2 的文本绑定形态）
  if (!rules.length) return entry.tag ? "直通" : "静态";
  const parts = rules.map(c => {
    if (c.op === "always") return `默认:${short(c.result)}`;
    if (opNeedsRange(c.op)) {
      const arr = Array.isArray(c.val) ? c.val : [];
      return `${arr[0]}~${arr[1]}:${short(c.result)}`;
    }
    if (opNeedsList(c.op)) return `${opLabel(c.op)}[${(c.val as unknown[])?.join(",")}]:${short(c.result)}`;
    return `${{ gt: ">", gte: ">=", lt: "<", lte: "<=", eq: "=", ne: "!=", regex: "~" }[c.op as string] ?? opLabel(c.op)}${c.val}:${short(c.result)}`;
  });
  parts.push(`默认:${short(entry.default)}`);
  return parts.join("; ");
}

/** 条件结果值的短文本（超过 24 字截断，面板摘要用） */
function short(v: BindingValue): string {
  const s = String(v ?? "");
  return s.length > 24 ? `${s.slice(0, 24)}…` : s;
}
