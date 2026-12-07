/**
 * 日期 2026-12-20
 * 作者：范范zwf
 * 作用：天地图页面的框架标签工具（与 ../utils/open-tab.ts 同机制，路由前缀换成 /scada/map）。
 *
 * 侧边栏只留「地图管理」一项，编辑器 / 预览 / 运行都不进菜单，
 * 标签必须手动推入 multiTags —— lay-tag 只监听侧边栏菜单点击（changLayoutRoute）。
 *
 * 三条与 2D/3D 一致的注意点：
 * - 推进去的 meta 不能带 showLink，否则 store 直接拒绝；
 * - 标签 path 必须带参数（/scada/map/edit/3 而不是 /scada/map/edit）；
 * - 点标签时 tagOnClick 优先按 query 导航，所以靠 params 定位的页面要能从 query 取回标识。
 */
import type { Router } from "vue-router";
import { mapApi } from "@/api/config";
import { useMultiTagsStoreHook } from "@/store/modules/multiTags";

/** 与 router/modules/scada.ts 里的 name 保持一致 */
const EDIT_NAME = "ScadaMapEdit";
const PREVIEW_NAME = "ScadaMapPreview";
const VIEW_NAME = "ScadaMapView";

/** 标签栏记录的最小形态 */
interface TagLike {
  name?: string;
  path: string;
  query?: Record<string, unknown> | null;
  meta?: { title?: string };
}

/** 标签标题统一拼法：`{地图名}-编辑` / `{地图名}-预览` */
export function mapTabTitle(mapName: string, label: string): string {
  return `${mapName || "-"}-${label}`;
}

/** 推一条标签（store 按 name + params/query 去重：同一地图重复点不会多开） */
function pushTag(opts: {
  path: string;
  name: string;
  params: Record<string, string>;
  query?: Record<string, any>;
  title: string;
}): void {
  const q = opts.query && Object.keys(opts.query).length ? opts.query : undefined;
  useMultiTagsStoreHook().handleTags("push", {
    path: opts.path,
    name: opts.name,
    params: opts.params,
    ...(q ? { query: q } : {}),
    meta: { title: opts.title }
  } as any);
}

/** 打开编辑器（每个地图一个标签）；新建时 target 传编码，预填参数放 query */
export function openMapEditor(
  router: Router,
  target: string,
  mapName: string,
  label: string,
  query?: Record<string, any>
): void {
  const q = query && Object.keys(query).length ? query : undefined;
  pushTag({
    path: `/scada/map/edit/${target}`,
    name: EDIT_NAME,
    params: { target },
    query: q,
    title: mapTabTitle(mapName || target, label)
  });
  void router.push({ name: EDIT_NAME, params: { target }, ...(q ? { query: q } : {}) }).catch(() => undefined);
}

/** 打开预览标签（读草稿，每个地图一个） */
export function openMapPreview(router: Router, mapCode: string, mapName: string, label: string): void {
  const params = { code: mapCode };
  pushTag({
    path: `/scada/map/preview/${mapCode}`,
    name: PREVIEW_NAME,
    params,
    title: mapTabTitle(mapName || mapCode, label)
  });
  void router.push({ name: PREVIEW_NAME, params }).catch(() => undefined);
}

/**
 * 打开正式运行页（读已发布，单例标签）。
 * 运行页编码只存 query，path 恒定：多条标签共存时 lay-tag 按 path 关闭会误判当前页，
 * 所以先把当前标签摘掉再按目标重建。
 */
export function openMapView(router: Router, mapCode: string, mapName: string, label: string): void {
  const current = router.currentRoute.value;
  if (current.path && current.path !== "/scada/map/view") useMultiTagsStoreHook().handleTags("splice", current.path);
  pushTag({
    path: "/scada/map/view",
    name: VIEW_NAME,
    params: {},
    query: { code: mapCode },
    title: mapTabTitle(mapName || mapCode, label)
  });
  void router.push({ name: VIEW_NAME, query: { code: mapCode } }).catch(() => undefined);
}

/** 改当前标签标题（页面拿到真实地图名之后调用，刷新后也能补回来） */
export function setMapTabTitle(path: string, title: string): void {
  const tags = useMultiTagsStoreHook();
  const list = tags.multiTags as TagLike[];
  const tag = list.find(t => t.path === path);
  if (!tag || tag.meta?.title === title) return;
  tag.meta = { ...(tag.meta ?? {}), title };
  tags.multiTags = [...(tags.multiTags as any)];
}

/** 地图是否已发布（列表里决定「运行」按钮是否可点、删除是否要先下线） */
export function isMapPublished(map: { status?: string } | null | undefined): boolean {
  return map?.status === "published";
}

/**
 * 按编码确认地图可运行（已发布）。
 * 运行页入口统一走它：未发布/已下线直接给提示，不把用户带进空白页。
 */
export async function canRunMap(mapCode: string): Promise<boolean> {
  try {
    const res: any = await mapApi.get({ mapCode, preview: false });
    return !!res?.Data?.mapCode;
  } catch {
    return false;
  }
}
