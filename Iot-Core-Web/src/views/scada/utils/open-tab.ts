import type { Router } from "vue-router";
import { scadaApi } from "@/api/config";
import { useMultiTagsStoreHook } from "@/store/modules/multiTags";

/**
 * 组态页面的框架标签工具（机制详解见 ../GUIDE.md §8.6）。
 *
 * 侧边栏只留「画面管理」「采集器实例」，编辑/预览一律从画面管理列表打开，
 * 而 vue-pure-admin 的 lay-tag 只在点击侧边栏菜单时自动建标签（监听
 * `changLayoutRoute`），页面内 `router.push` 不会建，所以标签必须手动推入。
 *
 * `/scada/edit/:target?` 与 `/scada/preview/:code` 都配了 `showLink: false`，
 * 一举两得：
 * - 不出现在侧边栏菜单里；
 * - lay-tag 的激活判定（`useTag.conditionHandle`）由「只按 name」切换成
 *   「按 params/query 严格匹配」，同 name 的多个标签只有当前那个高亮。
 *
 * 注意三点：
 * - 推进去的 `meta` 不能带 `showLink`，否则 store 直接拒绝添加；
 * - 标签 `path` 必须带上参数（`/scada/preview/xxx` 而不是 `/scada/preview`）：
 *   `deleteDynamicTag` 靠 `item.path === route.path` 判断关的是不是当前页，
 *   path 撞车时关后台标签会被当成关当前标签而跳页；
 * - 点标签时 `tagOnClick` 优先按 `query` 导航（带 query 的标签会丢 params），
 *   所以靠 params 定位的页面要能从 query 里拿回标识。
 */

/** 与 router/modules/scada.ts 中的路由 name 保持一致 */
const EDIT_NAME = "ScadaEdit";
const PREVIEW_NAME = "ScadaPreview";
const VIEW_NAME = "ScadaView";
// 3D 与 2D 共用 scene_code 命名空间，但路由/标签分开：
// 同名路由按 params 匹配时 2D/3D 标签会互相干扰，所以 name 也必须分开。
const EDIT3D_NAME = "ScadaEdit3D";
const PREVIEW3D_NAME = "ScadaPreview3D";
const VIEW3D_NAME = "ScadaView3D";

/** 标签栏记录的最小形态（这里只用到这几个字段） */
interface TagLike {
  name?: string;
  path: string;
  query?: Record<string, unknown> | null;
  meta?: { title?: string };
}

/** 标签标题统一拼法：`{画面名}-预览` / `{画面名}-编辑` */
export function sceneTabTitle(sceneName: string, label: string): string {
  return `${sceneName || "-"}-${label}`;
}

/**
 * 打开预览标签：每个画面一个，重复点同一画面不会多开
 * （store 的 push 按 name + params 去重）。
 */
export function openScenePreview(router: Router, sceneCode: string, sceneName: string, label: string): void {
  const params = { code: sceneCode };
  pushSceneTab({
    path: `/scada/preview/${sceneCode}`,
    name: PREVIEW_NAME,
    params,
    title: sceneTabTitle(sceneName || sceneCode, label)
  });
  void router.push({ name: PREVIEW_NAME, params }).catch(() => undefined);
}

/**
 * 运行期切换画面（事件 openScreen）：不新开浏览器标签，只在当前页内换画面。
 * 预览路由要同步把当前标签的 path 换掉，否则标签仍指向旧画面，点回来会跳错。
 */
export function switchSceneView(router: Router, sceneCode: string, preview: boolean, label: string): void {
  const current = router.currentRoute.value;
  if (preview) {
    const nextPath = `/scada/preview/${sceneCode}`;
    if (current.path && current.path !== nextPath && current.name === PREVIEW_NAME) {
      useMultiTagsStoreHook().handleTags("splice", current.path);
    }
    pushSceneTab({
      path: nextPath,
      name: PREVIEW_NAME,
      params: { code: sceneCode },
      title: sceneTabTitle(sceneCode, label)
    });
    void router.replace({ name: PREVIEW_NAME, params: { code: sceneCode } }).catch(() => undefined);
    return;
  }

  // 运行页：把 code 同步进地址栏，刷新后仍停在同一画面；旧的 id/sceneCode 一并清掉
  const query = { ...current.query };
  delete query.id;
  delete query.sceneCode;
  query.code = sceneCode;
  void router.replace({ query }).catch(() => undefined);
}

/**
 * 推一条标签进标签栏。
 *
 * store 的 `push` 按 `name + params/query` 去重：同一画面重复点不会多开，
 * 不同画面（params 不同）各留一条——所以编辑与预览都支持多开。
 */
function pushSceneTab(opts: {
  path: string;
  name: string;
  params: Record<string, string>;
  query?: Record<string, any>;
  title: string;
}): void {
  // 空 query 当成没传：刷新重建标签时也只带非空 query，两边形状一致才能判重
  const q = opts.query && Object.keys(opts.query).length ? opts.query : undefined;
  useMultiTagsStoreHook().handleTags("push", {
    path: opts.path,
    name: opts.name,
    params: opts.params,
    ...(q ? { query: q } : {}),
    meta: { title: opts.title }
  } as any);
}

/**
 * 把编辑器挂成框架标签：每个画面一个（target = 画面 id 或编码）。
 *
 * 编辑器状态（Pinia store + 画布实例）是全局单例，切标签必然重挂并重新拉取；
 * 未保存的改动由 `onBeforeRouteLeave` 守卫兜底（保存并离开/放弃）。
 *
 * 新建时 target 传编码，projectId 等预填参数放在 query 里跟着走。
 */
function goSceneEditor(
  router: Router,
  mode: "push" | "replace",
  target: string,
  sceneName: string,
  label: string,
  query?: Record<string, any>
): void {
  const q = query && Object.keys(query).length ? query : undefined;
  pushSceneTab({
    path: `/scada/edit/${target}`,
    name: EDIT_NAME,
    params: { target },
    query: q,
    title: sceneTabTitle(sceneName || target, label)
  });
  const to = { name: EDIT_NAME, params: { target }, ...(q ? { query: q } : {}) };
  // replace 时可能正处在一个离开守卫等待结果的过程中，导航失败不影响已落库的画面
  void (mode === "push" ? router.push(to) : router.replace(to)).catch(() => undefined);
}

/**
 * 从画面管理列表打开 3D 编辑器（每个画面一个标签）。
 * 3D 主文档存 doc_json，与 2D 共用 scene_code / 版本 / 发布流程，仅路由不同。
 */
export function openSceneEditor3D(
  router: Router,
  target: string,
  sceneName: string,
  label: string,
  query?: Record<string, any>
): void {
  const q = query && Object.keys(query).length ? query : undefined;
  pushSceneTab({
    path: `/scada/edit3d/${target}`,
    name: EDIT3D_NAME,
    params: { target },
    query: q,
    title: sceneTabTitle(sceneName || target, label)
  });
  const to = { name: EDIT3D_NAME, params: { target }, ...(q ? { query: q } : {}) };
  void router.push(to).catch(() => undefined);
}

/** 打开 3D 预览标签（读草稿，每个画面一个）；focus 为要定位的节点 ID */
export function openScenePreview3D(
  router: Router,
  sceneCode: string,
  sceneName: string,
  label: string,
  focus?: string
): void {
  const params = { code: sceneCode };
  const query = focus ? { focus } : undefined;
  pushSceneTab({
    path: `/scada/preview3d/${sceneCode}`,
    name: PREVIEW3D_NAME,
    params,
    query,
    title: sceneTabTitle(sceneName || sceneCode, label)
  });
  void router.push({ name: PREVIEW3D_NAME, params, ...(query ? { query } : {}) }).catch(() => undefined);
}

/**
 * 正式运行页是「单例标签」：2D/3D 互跳时把当前运行页标签换成目标页。
 * 运行页编码只存在 query 里，path 恒定，多条标签共存时 lay-tag 按 path 关闭会误判当前页；
 * 所以先将当前标签摘掉，再按目标重建并导航。
 */
function replaceSceneTab(
  router: Router,
  opts: { path: string; name: string; query: Record<string, any>; title: string }
): void {
  const current = router.currentRoute.value;
  if (current.path && current.path !== opts.path) useMultiTagsStoreHook().handleTags("splice", current.path);
  pushSceneTab({ path: opts.path, name: opts.name, params: {}, query: opts.query, title: opts.title });
  void router.push({ name: opts.name, query: opts.query }).catch(() => undefined);
}

/** 打开 2D 正式运行页（读已发布版本，单例标签） */
export function openSceneView(router: Router, sceneCode: string, sceneName: string, label: string): void {
  replaceSceneTab(router, {
    path: "/scada/view",
    name: VIEW_NAME,
    query: { code: sceneCode },
    title: sceneTabTitle(sceneName || sceneCode, label)
  });
}

/** 打开 3D 正式运行页（读已发布版本，单例标签）；focus 为要定位的节点 ID */
export function openSceneView3D(
  router: Router,
  sceneCode: string,
  sceneName: string,
  label: string,
  focus?: string
): void {
  replaceSceneTab(router, {
    path: "/scada/view3d",
    name: VIEW3D_NAME,
    query: focus ? { code: sceneCode, focus } : { code: sceneCode },
    title: sceneTabTitle(sceneName || sceneCode, label)
  });
}

/**
 * 判目标画面是不是 3D：3D 有自己的 three.js 运行页，塞不进 2D 的 SVG 画布。
 * 查询失败按 2D 处理（老数据没有 scene_type，网络抖动也不该阻断 2D 跳转）。
 */
export async function is3DScene(sceneCode: string, preview: boolean): Promise<boolean> {
  try {
    const res: any = await scadaApi.scene.content({ sceneCode, preview });
    return res?.Data?.sceneType === "3d";
  } catch {
    return false;
  }
}

/** 从画面管理列表打开编辑器（每个画面一个标签） */
export function openSceneEditor(
  router: Router,
  target: string,
  sceneName: string,
  label: string,
  query?: Record<string, any>
): void {
  goSceneEditor(router, "push", target, sceneName, label, query);
}

/**
 * 编辑器换了画面编码（只可能是新建时带进来一个非法编码、保存前被纠正）：
 * 摘掉旧 path 那条标签，按新 target 重建，并用 replace 同步地址栏。
 * 调用时机必须在保存成功之后——路径一变组件会重挂，先导航会把没保存的画布清掉。
 */
export function retargetSceneEditor(
  router: Router,
  oldPath: string,
  target: string,
  sceneName: string,
  label: string,
  query?: Record<string, any>
): void {
  const nextPath = `/scada/edit/${target}`;
  if (oldPath && oldPath !== nextPath) useMultiTagsStoreHook().handleTags("splice", oldPath);
  goSceneEditor(router, "replace", target, sceneName, label, query);
}

/**
 * 改当前标签的标题（页面拿到真实画面名之后调用，刷新后也能补回来）。
 *
 * 只动 multiTags 里 path 相同的那一条：`route.meta` 是同路由共享对象，
 * 改它会把其它同类标签的默认标题一起污染掉。
 */
export function setSceneTabTitle(path: string, title: string): void {
  const tags = useMultiTagsStoreHook();
  const list = tags.multiTags as TagLike[];
  const tag = list.find(t => t.path === path);
  if (!tag || tag.meta?.title === title) return;
  tag.meta = { ...(tag.meta ?? {}), title };
  tags.multiTags = [...(tags.multiTags as any)];
}
