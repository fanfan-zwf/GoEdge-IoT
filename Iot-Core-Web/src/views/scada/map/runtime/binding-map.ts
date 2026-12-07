/**
 * 日期 2026-12-20
 * 作者：范范zwf
 * 作用：天地图覆盖物数据绑定（binding-map）：求值 + 属性写入 + 采集器订阅装配。
 *
 * 与 2D/3D 同构：条件算子、calc 表达式、无效值/兜底、格式化全部复用 runtime/evaluate.ts，
 * 保证三套画面同一条求值口径。差别只有两个：
 *   1) 写入目标是天地图覆盖物实例（overlayKey + prop，如 color / visible）；
 *   2) 多了一组几何目标类型（lnglat / point / array / bounds）需要先归一成
 *      天地图的 T.LngLat / T.Point / T.Bounds。
 *
 * visible 特殊：天地图没有 setVisible，写入器只翻转 built.hidden，
 * 真正的摘挂由宿主（map-runtime）统一按「隐藏 || 缩放门槛」决定，避免两处抢状态。
 */
import type { LinkInfo } from "@/utils/collectorPool";
import { bareScadaTag, scadaTagCollector } from "@/utils/scadaTag";
import { evalCalc } from "../../utils/safe-expression";
import { formatValue, invalidReason, matchCondition } from "../../runtime/evaluate";
import { CollectorPointSource } from "../../runtime/point-source";
import type { PointDataType, PointDict, PointItem, PointPack } from "../../types/view-config";
import type { MapBinding, MapBindingFile, MapBounds, MapLngLat, MapTargetType } from "../types";
import type { BuiltOverlay, OverlayCtx } from "./overlay";
import { normalizeBounds, normalizeLngLat, normalizeLngLats, normalizePoint, writeOverlayProp } from "./overlay";

/* ============================ 求值 ============================ */

/** 单条绑定求值结果；static 表示不写（保留覆盖物当前样式） */
export interface ResolveMapResult {
  status: "static" | "ok" | "invalid" | "fallback";
  value?: unknown;
  reason?: string;
}

/** 颜色形态：十六进制 / rgb() hsl() / CSS 颜色名 */
const COLOR_HEX = /^#([0-9a-f]{3}|[0-9a-f]{6}|[0-9a-f]{8})$/i;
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

/** 数字归一：数字或数字字符串 */
function toNumber(value: unknown): number | null {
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
 * 按目标类型校验并归一。
 * 返回 undefined 表示不合规（调用方退回 default），注意与"合法但值为 null"区分。
 */
export function normalizeTarget(target: MapTargetType, value: unknown): unknown {
  switch (target) {
    case "number":
      return toNumber(value) ?? undefined;
    case "boolean":
      return toBool(value);
    case "color": {
      const text = String(value ?? "").trim();
      if (!text) return undefined;
      return COLOR_HEX.test(text) || COLOR_FUNC.test(text) || COLOR_NAME.test(text) ? text : undefined;
    }
    case "enum":
      // 目前唯一的枚举是线型；其它枚举属性按非空字符串放行
      if (value === "solid" || value === "dashed") return value;
      return typeof value === "string" && value ? value : undefined;
    case "string":
      return value === null || value === undefined ? undefined : String(value);
    case "lnglat":
      return normalizeLngLat(value) ?? undefined;
    case "point":
      return normalizePoint(value) ?? undefined;
    case "array":
      return normalizeLngLats(value) ?? undefined;
    case "bounds":
      return normalizeBounds(value) ?? undefined;
    case "object":
      return value && typeof value === "object" && !Array.isArray(value) ? value : undefined;
    default:
      return undefined;
  }
}

/**
 * 单条地图绑定求值：tag → 有效判定 → calc → 条件匹配 → default → format → 类型校验。
 * 与 resolveBinding / resolveBinding3D 同序，只是最后一步换成地图的目标类型集合。
 */
export function resolveMapBinding(
  entry: MapBinding,
  packs: Record<string, PointPack>,
  pointType?: PointDataType
): ResolveMapResult {
  if (!entry.tag) return { status: "static" };
  if (entry.enabled === false) return { status: "static" };

  const bad = invalidReason(packs[entry.tag]);
  if (bad) {
    const fallback = entry.invalid !== undefined ? entry.invalid : entry.default;
    const normalized = normalizeTarget(entry.targetType, fallback);
    return { status: "invalid", value: normalized === undefined ? fallback : normalized, reason: bad };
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
      if (matchCondition(calcValue, rule as any, pointType)) {
        picked = rule.result;
        break;
      }
    }
  }
  const output = picked !== undefined ? picked : entry.default;

  // 格式化只对数值/文本生效：颜色、坐标、数组、bounds 加上前后缀只会把值弄坏
  const formattable = entry.targetType === "number" || entry.targetType === "string";
  const formatted = formattable ? formatValue(output as any, entry.format as any) : output;

  const normalized = normalizeTarget(entry.targetType, formatted);
  if (normalized === undefined) {
    const fallback = normalizeTarget(entry.targetType, entry.default);
    return {
      status: "fallback",
      value: fallback === undefined ? entry.default : fallback,
      reason: `输出值不合规（${entry.targetType}）：${String(formatted)}`
    };
  }
  return { status: "ok", value: normalized };
}

/* ============================ 宿主接口 ============================ */

/**
 * 绑定层需要的宿主能力（由 map-runtime 实现）。
 * 刻意不直接依赖 MapRuntime 类：编辑器预览与运行页的生命周期不同，
 * 只要提供这三个方法就能挂绑定。
 */
export interface MapBindingHost {
  /** 天地图命名空间与地址解析（写图标/图片时用） */
  ctx: OverlayCtx;
  /** 取覆盖物实例；视口外被清掉或未渲染时返回 null */
  overlayFor(key: string): BuiltOverlay | null;
  /** visible 绑定改了 hidden 之后，让宿主按「hidden || 缩放门槛」重算摘挂 */
  refreshVisibility(key?: string): void;
}

/* ============================ 订阅装配 ============================ */

/** 展平后的一条绑定：多带一个覆盖物标识 */
export interface MapBindingEntry extends MapBinding {
  overlayKey: string;
}

export interface MapBindingHooks {
  onIssue?: (message: string) => void;
  onLink?: (links: LinkInfo[]) => void;
}

export interface MapBindingHandle {
  /** 数据源（断线重连、状态查询、写值） */
  source: CollectorPointSource;
  /** 是否至少连上一台采集器 */
  connected: boolean;
  /** 数据源上没有的点位（页面提示） */
  missing: string[];
  /** 本画面实际用到的点位原文 */
  tags: string[];
  /** 视口增量：新到的覆盖物绑定并入运行期（已订阅的点位不会重复订阅） */
  addOverlays(groups: Array<{ overlayKey: string; bindings: MapBinding[] }>): void;
  /** 点位当前值文本（信息窗 {tag} 占位用）；无数据返回 "-" */
  pointText(tag: string): string;
  /** 立即重算一遍（首帧/手动刷新用） */
  reapply(): void;
  dispose(): void;
}

/**
 * 给地图挂上绑定：建字典 → 订阅采集器 → 值帧到达后节流求值并写覆盖物属性。
 *
 * 同一覆盖物同一属性多条绑定时按 priority 升序写入（大者后写，最终生效），
 * 与「优先级大者胜」的语义一致；值没变（JSON 相同）不重复写，避免拖图时每帧重建图标。
 */
export async function attachMapBinding(
  file: MapBindingFile | null | undefined,
  host: MapBindingHost,
  ownerId: string,
  hooks: MapBindingHooks = {}
): Promise<MapBindingHandle> {
  /** 展平：只保留 prop 在白名单里的条目（脏数据不参与运行期） */
  const entries: MapBindingEntry[] = [];
  for (const group of file?.overlays ?? []) {
    for (const binding of group.bindings ?? []) {
      if (!binding?.prop || !binding.targetType) continue;
      entries.push({ ...binding, overlayKey: group.overlayKey });
    }
  }
  entries.sort((a, b) => Number(a.priority ?? 0) - Number(b.priority ?? 0));

  const flushMs = Math.max(Number(file?.runtime?.batchFlushMs ?? 100), 0);

  /** 点位字典：dataType 可缺省，缺省时条件比较走宽容口径（数字字符串与数字相等） */
  const dict: PointDict = {};
  for (const item of file?.points ?? []) {
    const bare = bareScadaTag(item.tag);
    if (!bare || dict[bare]) continue;
    dict[bare] = {
      tag: bare,
      pointName: item.pointName || bare,
      dataType: (item.dataType ?? undefined) as PointDataType,
      unit: item.unit ?? "",
      group: item.group ?? "",
      collectorId: scadaTagCollector(item.tag) || item.collectorId,
      accessMode: item.accessMode
    } as PointItem;
  }

  /** 最近一帧点位包（tag → pack） */
  const packs: Record<string, PointPack> = {};
  /** 上次写进覆盖物的值（key = overlayKey|prop），用于「值未变不写」 */
  const lastValue = new Map<string, string>();
  /** 已上报过的问题（同一覆盖物+属性只报一次） */
  const reported = new Set<string>();
  let disposed = false;
  let timer = 0;

  /** 用当前 packs 重算全部绑定并写覆盖物 */
  function applyAll(): void {
    if (disposed) return;
    for (const entry of entries) {
      const built = host.overlayFor(entry.overlayKey);
      if (!built) continue;
      const pointType = dict[bareScadaTag(entry.tag)]?.dataType;
      const result = resolveMapBinding(entry, packs, pointType);
      if (result.status === "static") continue;

      const key = `${entry.overlayKey}|${entry.prop}`;
      const stamp = safeJson(result.value);
      if (lastValue.get(key) === stamp) continue;

      void writeOverlayProp(built, entry.prop, result.value, host.ctx).then(ok => {
        if (disposed) return;
        if (!ok) {
          if (!reported.has(key)) {
            reported.add(key);
            hooks.onIssue?.(`覆盖物 ${entry.overlayKey} 的属性 ${entry.prop} 写入失败（值不合规或实例不支持）`);
          }
          return;
        }
        lastValue.set(key, stamp);
        // visible 只翻转了 hidden，真正摘挂交给宿主（缩放门槛也在它手里）
        if (entry.prop === "visible") host.refreshVisibility(entry.overlayKey);
      });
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

  const tags = [...new Set(entries.map(entry => entry.tag).filter(Boolean))] as string[];
  const connected = tags.length ? await source.start(tags, dict) : false;

  /**
   * 视口增量：把新到的覆盖物绑定并入（运行页拖图时地图会分批下发覆盖物）。
   * 新增点位才重新订阅（start 内部会先退订同一 owner，不会重复占连接）。
   */
  function addOverlays(groups: Array<{ overlayKey: string; bindings: MapBinding[] }>): void {
    if (disposed || !groups?.length) return;
    let added = 0;
    const before = tags.length;
    for (const group of groups) {
      for (const binding of group.bindings ?? []) {
        if (!binding?.prop || !binding.targetType) continue;
        // 同一覆盖物同一属性不重复入表（视口重复下发会带着同样的绑定）
        if (entries.some(item => item.overlayKey === group.overlayKey && item.prop === binding.prop)) continue;
        entries.push({ ...binding, overlayKey: group.overlayKey });
        added += 1;
        if (binding.tag && !tags.includes(binding.tag)) tags.push(binding.tag);
      }
    }
    if (!added) return;
    entries.sort((a, b) => Number(a.priority ?? 0) - Number(b.priority ?? 0));
    if (tags.length > before) void source.start(tags, dict);
    applyAll();
  }

  return {
    source,
    connected,
    missing: source.missing,
    tags,
    addOverlays,
    pointText: tag => mapPointText(packs, tag),
    reapply: applyAll,
    dispose(): void {
      disposed = true;
      if (timer) window.clearTimeout(timer);
      timer = 0;
      lastValue.clear();
      reported.clear();
      source.stop();
    }
  };
}

/** 值指纹：数组/对象按 JSON 比，标量直接 String；循环引用不参与（配置里不会有） */
function safeJson(value: unknown): string {
  try {
    return JSON.stringify(value) ?? String(value);
  } catch {
    return String(value);
  }
}

/** 点位值 → 信息窗文本（{tag} 占位替换用） */
export function mapPointText(packs: Record<string, PointPack>, tag: string): string {
  const pack = packs[tag];
  if (!pack || pack.Msg !== "ok" || pack.Value === null || pack.Value === undefined) return "-";
  return String(pack.Value);
}

/** 运行页组装绑定文件时的辅助：把覆盖物绑定里的 tag 去重成 points 清单 */
export function collectMapBindingPoints(overlays: Array<{ bindings?: MapBinding[] | null }>): Array<{ tag: string }> {
  const seen = new Set<string>();
  const points: Array<{ tag: string }> = [];
  for (const overlay of overlays) {
    for (const binding of overlay.bindings ?? []) {
      const tag = String(binding.tag ?? "").trim();
      if (!tag || seen.has(tag)) continue;
      seen.add(tag);
      points.push({ tag });
    }
  }
  return points;
}

/** 包围盒 → 天地图范围参数（信息窗与运维定位展示用） */
export function boundsToArray(bounds: MapBounds): [[number, number], [number, number]] {
  return [
    [bounds.west, bounds.south],
    [bounds.east, bounds.north]
  ];
}

/** 点集文本（编辑器属性面板展示用） */
export function lngLatsText(points: MapLngLat[]): string {
  return points.map(point => `[${point[0].toFixed(6)}, ${point[1].toFixed(6)}]`).join(", ");
}
