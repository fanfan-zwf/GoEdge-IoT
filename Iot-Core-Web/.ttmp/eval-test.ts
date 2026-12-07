import { resolveBinding, matchCondition, formatValue, invalidReason } from "../src/views/scada/runtime/evaluate";
import type { PointPack, PropBinding } from "../src/views/scada/types/view-config";

let fail = 0;
function eq(name: string, got: unknown, want: unknown) {
  const ok = JSON.stringify(got) === JSON.stringify(want);
  if (ok === false) {
    fail += 1;
    console.log(`FAIL ${name}: got ${JSON.stringify(got)} want ${JSON.stringify(want)}`);
  } else {
    console.log(`ok   ${name}`);
  }
}

const now = Date.parse("2026-11-29T10:00:00.000+08:00");
const packs: Record<string, PointPack> = {
  t1: { PointId: 1, Tag: "t1", Value: 43.75, Type: 14, Msg: "ok", Time: "2026-11-29T10:00:00.000+08:00" },
  t2: { PointId: 2, Tag: "t2", Value: null, Type: 1, Msg: "ok", Time: "2026-11-29T10:00:00.000+08:00" },
  t3: { PointId: 3, Tag: "t3", Value: 1, Type: 1, Msg: "bad", Time: "2026-11-29T10:00:00.000+08:00" },
  t4: { PointId: 4, Tag: "t4", Value: 5, Type: 1, Msg: "ok", Time: "2026-11-29T09:00:00.000+08:00" }
};

const colorBinding: PropBinding = {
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
eq("gt 命中", resolveBinding("fill", colorBinding, packs, { now }).value, "#ffaa00");
eq("状态", resolveBinding("fill", colorBinding, packs, { now }).status, "ok");

const textBinding: PropBinding = {
  targetType: "string",
  tag: "t1",
  conditions: [],
  default: "--",
  format: { precision: 2, unit: " Hz", thousand: false }
};
eq("格式化精度+单位", resolveBinding("text", textBinding, packs, { now }).value, "43.75 Hz");

const calcBinding: PropBinding = { targetType: "number", tag: "t1", calc: "value * 100", conditions: [], default: -1 };
eq("calc", resolveBinding("stroke-width", calcBinding, packs, { now }).value, 4375);

const calcBad: PropBinding = { targetType: "number", tag: "t1", calc: "value ** 2", conditions: [], default: -1 };
eq("calc 非法回退", resolveBinding("stroke-width", calcBad, packs, { now }).status, "fallback");
eq("calc 非法值", resolveBinding("stroke-width", calcBad, packs, { now }).value, -1);

eq("空值 invalid", resolveBinding("text", { ...textBinding, tag: "t2", invalid: "中断" }, packs, { now }).value, "中断");
eq("空值无 invalid 用 default", resolveBinding("text", { ...textBinding, tag: "t2" }, packs, { now }).value, "--");
eq("质量码异常", resolveBinding("text", { ...textBinding, tag: "t3" }, packs, { now }).status, "invalid");
eq("超时", resolveBinding("text", { ...textBinding, tag: "t4" }, packs, { now }).status, "invalid");
eq("超时阈值放宽则 ok", resolveBinding("text", { ...textBinding, tag: "t4" }, packs, { now, staleTimeoutMs: 7200000 }).status, "ok");

const enumBad: PropBinding = { targetType: "enum-svg", tag: "t1", conditions: [{ op: "always", result: "flex" }], default: "none" };
eq("枚举非法回退 default", resolveBinding("display", enumBad, packs, { now }).value, "none");
const enumOk: PropBinding = { ...enumBad, conditions: [{ op: "always", result: "none" }] };
eq("枚举合法", resolveBinding("display", enumOk, packs, { now }).value, "none");

const dash: PropBinding = { targetType: "string", tag: "t1", conditions: [{ op: "always", result: "4 2" }], default: "none" };
eq("dasharray 合法", resolveBinding("stroke-dasharray", dash, packs, { now }).status, "ok");
const dashBad: PropBinding = { ...dash, conditions: [{ op: "always", result: "4,2,x" }] };
eq("dasharray 非法回退", resolveBinding("stroke-dasharray", dashBad, packs, { now }).status, "fallback");

eq("静态", resolveBinding("fill", { ...colorBinding, tag: undefined }, packs, { now }).status, "static");
eq("停用", resolveBinding("fill", { ...colorBinding, enabled: false }, packs, { now }).status, "static");
eq("千分位", formatValue(1234567.891, { precision: 1, thousand: true }), "1,234,567.9");
eq("前缀后缀", formatValue(12, { prefix: "≈", unit: "kPa" }), "≈12kPa");
eq("颜色不格式化", resolveBinding("fill", { ...colorBinding, conditions: [{ op: "always", result: "#ff0000" }], format: { prefix: "x" } }, packs, { now }).value, "#ff0000");

eq("in", matchCondition(2, { op: "in", val: [1, 2, 3], result: 0 }), true);
eq("nin", matchCondition(4, { op: "nin", val: [1, 2, 3], result: 0 }), true);
eq("isNull 空串", matchCondition("", { op: "isNull", result: 0 }), true);
eq("regex", matchCondition("RUN_01", { op: "regex", val: "^RUN", result: 0 }), true);
eq("between 边界", matchCondition(40, { op: "between", val: [20, 40], result: 0 }), true);
eq("always", matchCondition(null, { op: "always", result: 0 }), true);
eq("无 pack 原因", invalidReason(undefined), "点位暂无数据");

console.log(fail ? `\n${fail} FAILED` : "\nALL PASS");
process.exit(fail ? 1 : 0);
