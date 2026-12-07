# store/modules — 状态模块

上级：[store](../README.md)

6 个 Pinia 模块，按职责拆分。命名统一为 `pure-xxx`，且都提供 `useXxxStoreHook()` 便于在非组件环境（路由、工具函数）中调用。

## 文件

| 文件 | store id | 职责 |
| --- | --- | --- |
| `app.ts` | `pure-app` | 侧边栏展开/收起、布局模式（vertical/horizontal/mix）、设备类型、视口尺寸、`sortSwap` |
| `epTheme.ts` | `pure-epTheme` | Element Plus 主题色、暗色模式（`useDark` 联动）、`setEpThemeColor` |
| `multiTags.ts` | `pure-multiTags` | 多标签页：`handleTags("push"/"delete"/"splice")`、缓存 key、右键菜单、`getMultiTagsCache` |
| `permission.ts` | `pure-permission` | `wholeMenus`、`flatteningRoutes`、`cachePageList`、`clearAllCachePage`；动态路由的唯一数据源 |
| `settings.ts` | `pure-setting` | `title`、`fixedHeader`、`hiddenSideBar` 等界面开关（设置面板写入） |
| `user.ts` | `pure-user` | 用户信息、`roles`、`permissions`、`avatar/username`、登录天数、验证码等；`hasPerms` 的数据来源 |

## 约定

- 全部使用 **setup 风格** `defineStore("pure-xxx", () => {...})`，返回 `ref/computed/function`。
- 持久化字段通过 `storageLocal()` 或 `responsive-storage` 读写，key 前缀由 `responsiveStorageNameSpace()` 决定（`responsive-core-`）。
- `permission.ts` 的 `wholeMenus` 为空是路由守卫判断"是否需要 `initRouter()`"的依据，登录/退出必须清空。
- `user.ts` 的 `permissions` 直接喂给 `hasPerms` / `v-perms`，权限码与后端 `t_permission.topic_key` 一致；`*:*:*` 表示超级权限。
- 修改 store 字段时同步更新 [`store/types.ts`](../types.ts) 的 `appType/userType` 等类型。
