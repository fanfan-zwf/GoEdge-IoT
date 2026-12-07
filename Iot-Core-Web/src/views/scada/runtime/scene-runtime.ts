/**
 * 画面运行时装配：建字典 → BindingRunner → CollectorPointSource → 首屏 → 订阅。
 *
 * 主运行页、全局弹窗、后续的任意预览宿主都走这一条路径，
 * 差别只在 ownerId、宿主容器与动作回调；这里不碰路由、不碰 Vue。
 */
import { bareScadaTag, scadaTagCollector } from "@/utils/scadaTag";
import type { LinkInfo } from "@/utils/collectorPool";
import type { ScadaSceneContent } from "@/api/config";
import type { PointDict, PointItem, ScadaAction } from "../types/view-config";
import { BindingRunner } from "./binding-runner";
import type { RunnerIssue } from "./binding-runner";
import { CollectorPointSource } from "./point-source";

/** 运行时动作回调：写值由共享 action-runner 执行，跳转/弹窗交给宿主 */
export interface SceneActionHook {
  (action: ScadaAction, elementId: string, source: CollectorPointSource, ownerId: string): void;
}

/** 装配钩子：问题、连接状态、事件动作 */
export interface SceneRuntimeHooks {
  onIssue?: (issue: RunnerIssue) => void;
  /** 连接状态变化；后两个参数是本画面的数据源与执行器，方便判断 downAll/missing 并重置画面 */
  onLink?: (links: LinkInfo[], source: CollectorPointSource, runner: BindingRunner) => void;
  onAction?: SceneActionHook;
}

/** 一次装配的结果；dispose 时两个实例都要释放 */
export interface SceneRuntimeHandle {
  ownerId: string;
  runner: BindingRunner;
  source: CollectorPointSource;
  /** 是否至少有一个可用采集器连接（false 且画面有点位时页面应给出降级提示） */
  connected: boolean;
}

/**
 * 由画面自带的 binding.points 清单构建运行时字典。
 * 全局字典已移除：点位元信息随画面走，归属采集器优先取 tag 的 `[采集器]` 前缀。
 */
export function buildPointDict(content: ScadaSceneContent): PointDict {
  const dict: PointDict = {};
  for (const item of content.binding?.points ?? []) {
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
  return dict;
}

/**
 * 把一幅画面挂进容器并开始订阅。
 * mount 是同步的：SVG 立刻可见；start 里的实例列表/订阅是异步的，失败由 connected 反映。
 */
export async function attachSceneRuntime(
  content: ScadaSceneContent,
  container: HTMLElement,
  ownerId: string,
  hooks: SceneRuntimeHooks = {}
): Promise<SceneRuntimeHandle> {
  const dict = buildPointDict(content);
  const source = new CollectorPointSource(ownerId, {
    onValues: batch => runner.setRawValues(batch),
    onLink: () => hooks.onLink?.(source.links(), source, runner)
  });
  const runner = new BindingRunner({
    binding: content.binding,
    onIssue: hooks.onIssue,
    onAction: (action, elementId) => hooks.onAction?.(action, elementId, source, ownerId)
  });

  runner.mount(content.svgXml, container);
  const connected = await source.start(runner.tags(), dict);
  return { ownerId, runner, source, connected };
}

/** 释放一幅画面的订阅与 DOM；重复调用无副作用 */
export function disposeSceneRuntime(handle: SceneRuntimeHandle | null): void {
  if (!handle) return;
  handle.source.stop();
  handle.runner.dispose();
}
