/**
 * 日期 2026-12-05
 * 作者：范范zwf
 * 作用：3D 画面数据绑定（binding3d）：求值 + 属性写入 + 采集器订阅装配。
 *
 * 与 2D 绑定同构，差别只在写入目标：
 *   - 2D 改 SVG 元素属性（elementId + prop，如 fill）；
 *   - 3D 改 three.js 节点属性（nodeId + prop，如 material.color、position.y）。
 * 条件算子、calc 表达式、无效值/兜底、格式化全部复用 2D 的纯函数（runtime/evaluate.ts），
 * 保证两套画面同一条求值口径；唯一的区别是 3D 的 targetType 集合
 * （color / number / boolean / enum / string / vector3 / angle）。
 */
import type { LinkInfo } from "@/utils/collectorPool";
import type { Object3D } from "three";
import type { ConditionRule, PointDataType, PointDict, PointItem, PointPack } from "../types/view-config";
import { bareScadaTag, scadaTagCollector } from "@/utils/scadaTag";
import { evalCalc } from "../utils/safe-expression";
import { formatValue, invalidReason, matchCondition } from "../runtime/evaluate";
import { CollectorPointSource } from "../runtime/point-source";
import type { Scene3DRuntime } from "./scene3d-runtime";

/* ============================ 数据结构（设计文档 §6） ============================ */

/** 3D 输出类型：比 2D 多 vector3 / angle */
export type Binding3DTargetType = "color" | "number" | "boolean" | "enum" | "string" | "vector3" | "angle";

/** 3D 绑定条目：一条只改一个节点属性 */
export interface Binding3DEntry {
  nodeId: string;
  /** three.js 属性路径，如 material.color / position.y / visible */
  prop: string;
  targetType: Binding3DTargetType;
  tag: string;
  calc?: string;
  conditions?: ConditionRule[];
  default?: unknown;
  invalid?: unknown;
  format?: { prefix?: string; unit?: string; precision?: number; thousand?: boolean };
  enabled?: boolean;
  priority?: number;
  inputUnit?: string;
  remark?: string;
}

/** binding3d.json：与 2D 的 BindingFile 同构，points 清单用于预订阅 */
export interface Binding3DFile {
  version: string;
  sceneCode: string;
  points: Array<{
    tag: string;
    pointName?: string;
    dataType?: PointDataType;
    unit?: string;
    group?: string;
    collectorId?: string;
    accessMode?: "read" | "write" | "readwrite";
  }>;
  bindings: Binding3DEntry[];
  runtime?: { staleTimeoutMs?: number; batchFlushMs?: number; renderOnChangeOnly?: boolean };
}

/* ============================ 求值 ============================ */

/** 3D 单条求值结果 */
export interface Resolve3DResult {
  /** static 表示不写场景（保留模型自带外观） */
  status: "static" | "ok" | "invalid" | "fallback";
  value?: unknown;
  reason?: string;
}

const COLOR_HEX = /^#([0-9a-f]{3}|[0-9a-f]{6}|[0-9a-f]{8})$/i;
/** CSS 颜色名与 rgb()/hsl()：three.Color 能吃，但只放行常见形态，避免把表达式当颜色 */
const COLOR_FUNC = /^(rgb|rgba|hsl|hsla)\(/i;
const COLOR_NAME = /^[a-z]{3,20}$/i;

/** 布尔归一：true/false、1/0、"true"/"false" */
function toBool(value: unknown): boolean | undefined {
  if (typeof value === "boolean") return value;
  if (typeof value === "number") return value === 1 ? true : value === 0 ? false : undefined;
  if (typeof value === "string") {
    const text = value.trim().toLowerCase();
    if (text === "true" || text === "1") return true;
    if (text === "false" || text === "0") return false;
  }
  return undefined;
}

/** 向量归一：数组三元组或 "x,y,z" 字符串；逐分量转数字 */
function toVector3(value: unknown): [number, number, number] | null {
  const list = Array.isArray(value)
    ? value
    : typeof value === "string"
      ? value.split(",").map(part => part.trim())
      : [];
  if (list.length !== 3) return null;
  const nums = list.map(item => Number(item));
  return nums.every(n => Number.isFinite(n)) ? (nums as [number, number, number]) : null;
}

/** 渲染面归一：front/back/double 或 three.js 的 0/1/2 */
function toSide(value: unknown): number | undefined {
  if (typeof value === "number") return value === 0 || value === 1 || value === 2 ? value : undefined;
  const text = String(value ?? "").trim().toLowerCase();
  if (text === "front" || text === "frontside" || text === "0") return 0;
  if (text === "back" || text === "backside" || text === "1") return 1;
  if (text === "double" || text === "doubleside" || text === "2") return 2;
  return undefined;
}

/** 混合模式归一：normal/additive/subtractive/multiply 或 three.js 数值 0~4 */
function toBlending(value: unknown): number | undefined {
  if (typeof value === "number") return value >= 0 && value <= 4 ? value : undefined;
  const text = String(value ?? "").trim().toLowerCase();
  if (text === "none" || text === "noblending" || text === "0") return 0;
  if (text === "normal" || text === "normalblending" || text === "1") return 1;
  if (text === "additive" || text === "additiveblending" || text === "2") return 2;
  if (text === "subtractive" || text === "subtractiveblending" || text === "3") return 3;
  if (text === "multiply" || text === "multiplyblending" || text === "4") return 4;
  return undefined;
}

/**
 * 按 3D 输出类型校验并归一。
 * 返回 null 表示不合规，调用方退回 default。
 */
function normalize3D(targetType: Binding3DTargetType, value: unknown): unknown | null {
  switch (targetType) {
    case "color": {
      const text = String(value ?? "").trim();
      if (!text) return null;
      return COLOR_HEX.test(text) || COLOR_FUNC.test(text) || COLOR_NAME.test(text) ? text : null;
    }
    case "number":
    case "angle": {
      const num = typeof value === "number" ? value : Number(String(value ?? "").trim());
      return Number.isFinite(num) ? num : null;
    }
    case "boolean":
      return toBool(value) ?? null;
    case "vector3":
      return toVector3(value);
    case "enum":
    case "string":
      return value === null || value === undefined ? null : String(value);
    default:
      return null;
  }
}

/**
 * 单条 3D 绑定求值：tag → 有效判定 → calc → 条件匹配 → default → format → 类型校验。
 * 与 2D 的 resolveBinding 同序，只是最后一步换成 3D 的类型集合。
 */
export function resolveBinding3D(
  entry: Binding3DEntry,
  packs: Record<string, PointPack>,
  pointType?: PointDataType
): Resolve3DResult {
  if (!entry.tag) return { status: "static" };
  if (entry.enabled === false) return { status: "static" };

  const bad = invalidReason(packs[entry.tag]);
  if (bad) {
    const fallback = entry.invalid !== undefined ? entry.invalid : entry.default;
    const normalized = normalize3D(entry.targetType, fallback);
    return { status: "invalid", value: normalized ?? fallback, reason: bad };
  }

  const raw = packs[entry.tag].Value;
  let calcValue: unknown = raw;
  if (entry.calc) {
    const computed = evalCalc(entry.calc, raw as any);
    if (!Number.isFinite(computed)) {
      return { status: "fallback", value: entry.default, reason: `calc 求值失败：${entry.calc}` };
    }
    calcValue = computed;
  }

  let picked: unknown;
  if (!entry.conditions?.length) {
    picked = calcValue;
  } else {
    for (const rule of entry.conditions) {
      if (matchCondition(calcValue, rule, pointType)) {
        picked = rule.result;
        break;
      }
    }
  }
  const output = picked !== undefined ? picked : entry.default;

  // 格式化只对数值/文本输出生效：颜色与向量加前后缀只会把属性弄坏
  const formattable = entry.targetType === "number" || entry.targetType === "string" || entry.targetType === "angle";
  const formatted = formattable ? formatValue(output as any, entry.format as any) : output;

  const normalized = normalize3D(entry.targetType, formatted);
  if (normalized === null) {
    const fallback = normalize3D(entry.targetType, entry.default);
    return {
      status: "fallback",
      value: fallback ?? entry.default,
      reason: `输出值不合规（${entry.targetType}）：${String(formatted)}`
    };
  }
  return { status: "ok", value: normalized };
}

/* ============================ 属性写入 ============================ */

/** 遍历节点下的所有 mesh 材质（group 节点也能整体改色） */
function eachMaterial(node: Object3D, fn: (mat: any) => void): void {
  node.traverse((child: any) => {
    if (!child.isMesh || !child.material) return;
    const list = Array.isArray(child.material) ? child.material : [child.material];
    for (const mat of list) fn(mat);
  });
}

/** 遍历节点下的所有 mesh（阴影等只在 mesh 上生效的属性用） */
function eachMesh(node: Object3D, fn: (mesh: any) => void): void {
  node.traverse((child: any) => {
    if (child.isMesh) fn(child);
  });
}

/**
 * 把求值结果写进 three.js 节点属性。
 * 返回 false 表示 prop 不认识（调用方上报 issue，不重复刷屏）。
 */
export function applyBinding3D(runtime: Scene3DRuntime, entry: Binding3DEntry, value: unknown): boolean {
  const prop = String(entry.prop || "").trim();

  // 自转属于运行时配置而非对象属性：节点未加载也能先登记，加载后自动生效
  if (prop === "spin.enabled" || prop === "spin.speed") {
    if (prop === "spin.enabled") {
      const flag = toBool(value);
      if (flag === undefined) return false;
      runtime.patchSpin(entry.nodeId, { enabled: flag });
    } else {
      const num = Number(value);
      if (!Number.isFinite(num)) return false;
      // 度/秒，负值反向；未开自转时只记速度，不自动开转
      runtime.patchSpin(entry.nodeId, { speed: num });
    }
    return true;
  }

  const obj = runtime.objectOf(entry.nodeId);
  if (!obj) return false;

  switch (prop) {
    case "visible": {
      const flag = toBool(value);
      if (flag === undefined) return false;
      obj.visible = flag;
      return true;
    }
    case "renderOrder": {
      const num = Number(value);
      if (!Number.isFinite(num)) return false;
      obj.renderOrder = num;
      return true;
    }
    case "frustumCulled": {
      const flag = toBool(value);
      if (flag === undefined) return false;
      obj.frustumCulled = flag;
      return true;
    }
    case "castShadow":
    case "receiveShadow": {
      const flag = toBool(value);
      if (flag === undefined) return false;
      eachMesh(obj, mesh => {
        mesh[prop] = flag;
      });
      return true;
    }
    case "material.visible": {
      const flag = toBool(value);
      if (flag === undefined) return false;
      eachMaterial(obj, mat => {
        mat.visible = flag;
      });
      return true;
    }
    case "material.depthTest": {
      const flag = toBool(value);
      if (flag === undefined) return false;
      eachMaterial(obj, mat => {
        mat.depthTest = flag;
      });
      return true;
    }
    case "material.depthWrite": {
      const flag = toBool(value);
      if (flag === undefined) return false;
      eachMaterial(obj, mat => {
        mat.depthWrite = flag;
      });
      return true;
    }
    case "material.blending": {
      const blending = toBlending(value);
      if (blending === undefined) return false;
      eachMaterial(obj, mat => {
        mat.blending = blending;
        mat.needsUpdate = true;
      });
      return true;
    }
    case "material.color":
      eachMaterial(obj, mat => mat.color?.set(String(value)));
      return true;
    case "material.emissive":
      eachMaterial(obj, mat => mat.emissive?.set(String(value)));
      return true;
    case "material.emissiveIntensity":
      eachMaterial(obj, mat => {
        if ("emissiveIntensity" in mat) mat.emissiveIntensity = Number(value);
      });
      return true;
    case "material.opacity": {
      const opacity = Math.min(Math.max(Number(value), 0), 1);
      if (!Number.isFinite(opacity)) return false;
      eachMaterial(obj, mat => {
        mat.opacity = opacity;
        mat.transparent = opacity < 1;
        mat.needsUpdate = true;
      });
      return true;
    }
    case "material.metalness":
      eachMaterial(obj, mat => {
        if ("metalness" in mat) mat.metalness = Math.min(Math.max(Number(value), 0), 1);
      });
      return true;
    case "material.roughness":
      eachMaterial(obj, mat => {
        if ("roughness" in mat) mat.roughness = Math.min(Math.max(Number(value), 0), 1);
      });
      return true;
    case "material.wireframe": {
      const flag = toBool(value);
      if (flag === undefined) return false;
      eachMaterial(obj, mat => {
        if ("wireframe" in mat) mat.wireframe = flag;
      });
      return true;
    }
    case "material.transparent": {
      const flag = toBool(value);
      if (flag === undefined) return false;
      eachMaterial(obj, mat => {
        mat.transparent = flag;
        mat.needsUpdate = true;
      });
      return true;
    }
    case "material.side": {
      const side = toSide(value);
      if (side === undefined) return false;
      eachMaterial(obj, mat => {
        mat.side = side;
        mat.needsUpdate = true;
      });
      return true;
    }
    case "scale.uniform": {
      const num = Number(value);
      if (!Number.isFinite(num)) return false;
      obj.scale.setScalar(num);
      return true;
    }
    default:
      break;
  }

  // 整体变换：position / rotation / scale 一次写三个分量（vector3）
  const vec = /^(position|rotation|scale)$/.exec(prop);
  if (vec) {
    const list = toVector3(value);
    if (!list) return false;
    const key = vec[1] as "position" | "rotation" | "scale";
    // 与 rotation.x 同一口径：编辑端按角度录，写入前转弧度
    const nums = key === "rotation" ? list.map(num => (num * Math.PI) / 180) : list;
    (obj[key] as any).set(nums[0], nums[1], nums[2]);
    return true;
  }

  // 变换分量：position.x / rotation.y / scale.z
  const axis = /^(position|rotation|scale)\.([xyz])$/.exec(prop);
  if (axis) {
    const group = axis[1] as "position" | "rotation" | "scale";
    const key = axis[2] as "x" | "y" | "z";
    let num = Number(value);
    if (!Number.isFinite(num)) return false;
    // 2D 编辑器习惯用角度，3D 文档存弧度；targetType=angle 时这里按度 → 弧度
    if (entry.targetType === "angle") num = (num * Math.PI) / 180;
    (obj[group] as any)[key] = num;
    return true;
  }

  return false;
}

/* ============================ 订阅装配 ============================ */

export interface Scene3DBindingHooks {
  onIssue?: (message: string) => void;
  onLink?: (links: LinkInfo[]) => void;
  /**
   * 期望的模型数：模型异步加载期间节点还没进场景，
   * 此时写属性失败不报 issue，避免「节点不存在」误报刷满面板。
   */
  expectedModels?: number;
}

export interface Scene3DBindingHandle {
  /** 数据源（断线重连、状态查询） */
  source: CollectorPointSource;
  /** 是否至少连上一台采集器 */
  connected: boolean;
  /** 数据源上没有的点位（页面提示） */
  missing: string[];
  /** 立即重算一遍（编辑器预览/手动刷新用） */
  reapply(): void;
  dispose(): void;
}

/**
 * 给 3D 场景挂上绑定：建字典 → 订阅采集器 → 值帧到达时节流求值并写节点属性。
 * 与 2D 的 attachSceneRuntime 同职责，区别是不碰 DOM，只写 three.js 对象。
 */
export async function attachScene3DBinding(
  binding: Binding3DFile | null | undefined,
  runtime: Scene3DRuntime,
  ownerId: string,
  hooks: Scene3DBindingHooks = {}
): Promise<Scene3DBindingHandle> {
  const entries = binding?.bindings ?? [];
  const flushMs = Math.max(Number(binding?.runtime?.batchFlushMs ?? 100), 0);

  /** 点位字典：dataType 决定条件比较的归一方式 */
  const dict: PointDict = {};
  for (const item of binding?.points ?? []) {
    const bare = bareScadaTag(item.tag);
    if (!bare || dict[bare]) continue;
    dict[bare] = {
      tag: bare,
      pointName: item.pointName || bare,
      dataType: item.dataType || "string",
      unit: item.unit ?? "",
      group: item.group ?? "",
      collectorId: scadaTagCollector(item.tag) || item.collectorId,
      accessMode: item.accessMode
    } satisfies PointItem;
  }

  /** 最近一帧点位包（tag → pack） */
  const packs: Record<string, PointPack> = {};
  /** 已上报过的问题（同一节点+属性只报一次） */
  const reported = new Set<string>();
  let disposed = false;
  let timer = 0;

  /** 用当前 packs 重算全部绑定并写场景 */
  function applyAll(): void {
    if (disposed) return;
    const expected = Math.max(Number(hooks.expectedModels ?? 0), 0);
    const modelsReady = !expected || runtime.loadedModels >= expected;
    for (const entry of entries) {
      const pointType = dict[bareScadaTag(entry.tag)]?.dataType;
      const result = resolveBinding3D(entry, packs, pointType);
      if (result.status === "static") continue;
      const ok = applyBinding3D(runtime, entry, result.value);
      if (!ok && modelsReady) {
        const key = `${entry.nodeId}|${entry.prop}`;
        if (!reported.has(key)) {
          reported.add(key);
          hooks.onIssue?.(`节点 ${entry.nodeId} 的属性 ${entry.prop} 无法写入（节点不存在或属性不支持）`);
        }
      }
    }
  }

  /** 值帧合并：一帧多个点位只触发一次求值 */
  function schedule(): void {
    if (disposed) return;
    if (!flushMs) {
      applyAll();
      return;
    }
    if (timer) return;
    timer = window.setTimeout(() => {
      timer = 0;
      applyAll();
    }, flushMs);
  }

  const source = new CollectorPointSource(ownerId, {
    onValues: batch => {
      const now = new Date().toISOString();
      for (const [tag, value] of Object.entries(batch)) {
        packs[tag] = {
          PointId: 0,
          Tag: tag,
          Value: (value ?? null) as PointPack["Value"],
          Type: 0,
          Msg: value === null || value === undefined ? "null" : "ok",
          Time: now
        };
      }
      schedule();
    },
    onLink: links => hooks.onLink?.(links)
  });

  const tags = [...new Set(entries.map(entry => entry.tag).filter(Boolean))];
  const connected = tags.length ? await source.start(tags, dict) : false;

  return {
    source,
    connected,
    missing: source.missing,
    reapply: applyAll,
    dispose(): void {
      disposed = true;
      if (timer) window.clearTimeout(timer);
      timer = 0;
      source.stop();
    }
  };
}
