# router/modules — 静态路由模块

上级：[router](../README.md)

每个文件导出一个 `RouteConfigsTable`（或数组），由 `index.ts` 用 `import.meta.glob(["./modules/**/*.ts", "!./modules/**/remaining.ts"])` **自动收集**，无需手工注册。`rank` 决定菜单顺序（见 [`enums.ts`](../enums.ts)）。

## 文件

| 文件 | 路径 | 页面 | 说明 |
| --- | --- | --- | --- |
| `home.ts` | `/` → `/home` | [views/home](../../views/home/README.md) | 首页看板，`rank: 0` |
| `scada.ts` | `/scada` → `/scada/screen` | [views/scada](../../views/scada/README.md) | 组态页：菜单只留 `/scada/screen`、`/scada/collector`；`/scada/edit/:target?`、`/scada/view`、`/scada/preview/:code` 全部 `showLink:false`，`rank: 7` |
| `media.ts` | `/media/list` | [views/media](../../views/README.md) | 媒体/文件管理，`rank: 6` |
| `system.ts` | `/system` → `/system/user` | [views/user](../../views/user/README.md) / [views/log](../../views/log/README.md) | 系统管理：`/system/user` 用户、`/system/log` 操作日志、`/system/rbac` 权限，`rank: 5` |
| `remaining.ts` | `/login`、`/redirect/:path(.*)` | [views/login](../../views/login/README.md) | 不进菜单的路由；`/redirect` 用于标签页刷新 |

## 约定

- **所有页面组件都用 `() => import(...)` 懒加载**；`scada.ts` 的编辑器约 3MB，只被 `/scada/edit/:target?` 引用，不会进入其他页首屏。
- **`meta.showLink: false` 的路由不进菜单**，且 lay-tag 的激活判定会切成按 `params`/`query` 严格匹配（同 name 多个标签只有当前那个亮）。这类页面必须自己用
  `useMultiTagsStoreHook().handleTags("push", ...)` 建标签（推进去的 `meta` 不能带 `showLink`），标识放路径参数上；具体写法见
  [views/scada/utils/open-tab.ts](../../views/scada/utils/open-tab.ts)。
- **组态平台只占 `/scada` 一个顶层前缀**：设计文档里的裸路径（`/scenes`、`/editor/:id`、`/points`、`/bindings`、`/runtime/:code`）不直接用，避免与框架/后续模块抢路径；新增组态页继续挂在 `/scada/*` 下。
- `meta.title` 必须用 `$t("menus.xxx")` 或 `{ zh, en }` 对象，否则菜单无法翻译。
- `meta.icon` 用 iconify 名称（如 `ep/monitor`），由侧边栏 `useRenderIcon` 渲染。
- 需要权限控制的页面在 `meta.roles` 或后端权限里声明，前端守卫只做登录校验。
- 新增模块文件会自动生效，但请同时在 `enums.ts` 增加 rank 常量，避免顺序漂移。
- `remaining.ts` 被 `index.ts` 显式排除在自动收集之外，单独合并进 `router`。
