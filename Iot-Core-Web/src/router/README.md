# router — 路由与导航守卫

上级：[src](../README.md)

路由总入口：静态路由由 `modules/` 自动导入并按 `rank` 排序，登录后再由权限 store 注入动态路由；守卫负责登录校验、动态路由补齐、keep-alive 缓存、标题与 NProgress。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [modules](./modules/README.md) | 静态路由模块（`import.meta.glob` 自动收集，`remaining.ts` 除外） |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 收集 `modules/**/*.ts`（排除 `remaining`）→ `buildHierarchyTree`/`ascending`/`formatFlatteningRoutes`/`formatTwoStageRoutes` → `createRouter`；导出 `constantRoutes`、`constantMenus`、`remainingPaths`、`router`、`resetRouter` |
| `utils.ts` | `initRouter`（按权限生成动态路由并 `addRoute`）、`getTopMenu`、`getHistoryMode`、`handleAliveRoute`、`hasAuth`、`filterTree`、`ascending`、`findRouteByPath` 等工具 |
| `enums.ts` | 菜单排序常量 `home/drive/point/alarm/history/systemConfig/media/collector/scada`（采集器时期遗留，前 5 个对应菜单已不存在） |

## 路由模式

- 由 `VITE_ROUTER_HISTORY` 决定，`getHistoryMode` 支持 `hash` / `h5`；本项目部署环境使用 **hash**（`/#/scada/screen`）。
- 路由 `strict: true`，`scrollBehavior` 支持返回时恢复位置（`meta.saveSrollTop`）。

## 守卫流程（`index.ts`）

| 阶段 | 行为 |
| --- | --- |
| `beforeEach` | ① `loadedPaths` 标记是否首访 → `NProgress.start()`；② `meta.keepAlive` 时 `handleAliveRoute(to, "add")`；③ 拼接 `document.title`（`transformI18n(meta.title) | Title`）；④ 未登录且不在白名单跳 `/login`；⑤ 已登录访问 `/login` 跳首页；⑥ 首次进入且 `wholeMenus` 为空 → `initRouter()` 注入动态路由后 `router.push(to.fullPath)` |
| `afterEach` | `loadedPaths.add(to.path)`、`NProgress.done()` |
| `onError` | `NProgress.done()`；动态分包失效时提示"页面资源已更新，请刷新后重试"，其余提示"页面跳转异常，请重试" |

- 白名单只有 `/login`。
- `resetRouter()`：`clearRoutes()` 后重建静态路由，并清空权限 store 缓存页与 `loadedPaths`，退出登录时调用。

## 注意

- 新增页面请放 `modules/` 并在 `meta.rank` 指定菜单位置；`remaining.ts` 里的路由不进菜单（登录、redirect）。
- `enums.ts` 的 `drive/point/alarm/history/systemConfig` 是复制采集器前端后的遗留常量，对应 `views/` 目录已为空，不影响构建。
- 动态路由来自后端权限，前端 `modules/` 只是"候选集"；改菜单先对齐 `constantMenus` 与后端 `t_permission`。
- 路由切换会 `closeAllDialog()` / `closeAllDrawer()`（在 `App.vue`），弹框不会跨页残留。
