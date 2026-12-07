# lay-sidebar/components — 菜单部件

上级：[lay-sidebar](../README.md)

侧边栏/顶栏用到的 9 个原子部件：递归菜单、链接、Logo、面包屑、折叠按钮、全屏按钮、额外图标。

## 文件

| 文件 | props / emits | 职责 |
| --- | --- | --- |
| `SidebarItem.vue` | props `item: menuType`、`isNest?: boolean`、`basePath?: string` | 递归菜单项：有子菜单时渲染 `el-sub-menu`（递归自身），否则 `el-menu-item`；标题用 `ReText` 做溢出省略 + tooltip；图标用 `useRenderIcon`；点击/跳转交给 `SidebarLinkItem` |
| `SidebarLinkItem.vue` | props `to: menuType` | 判断外链（`isUrl(to.name)`）：外链渲染 `<a target="_blank">`，内部路由渲染 `router-link`；`to` 带 `query/params` 时原样透传 |
| `SidebarLogo.vue` | props `collapse: Boolean` | Logo + 系统标题；折叠时只留图标；图片来自 `useNav().getLogo()`，点击回 `getTopMenu()` 首页；带 `sidebarLogoFade` 过渡 |
| `SidebarBreadCrumb.vue` | 无 | 面包屑：`router.options.routes` + `multiTags` + `getParentPaths`/`findRouteByPath` 计算层级；`useMultiTagsStoreHook` 变化时重算；标题经 `transformI18n` |
| `SidebarExtraIcon.vue` | props `extraIcon: String` | 菜单 `meta.extraIcon` 的渲染（如外链标记），空值不渲染；用 `useRenderIcon` 支持 iconify/本地 svg |
| `SidebarFullScreen.vue` | 无 | 全屏切换：`useNav()` 的 `toggle`/`isFullscreen`；初始化时兼容 `webkit/moz/ms` 前缀的 `fullscreenElement` |
| `SidebarLeftCollapse.vue` | props `isActive?: boolean` | 左侧折叠/展开按钮（`ri/menu-fold-fill`），带 tooltip，调用 `toggleSideBar()` |
| `SidebarCenterCollapse.vue` | props `isActive?: boolean` | 侧边栏底部居中折叠按钮（双箭头），hover 时显示 |
| `SidebarTopCollapse.vue` | props `isActive?: boolean` | 顶栏汉堡按钮，移动端展开/收起侧栏；`isActive` 决定图标（fold/unfold） |

## 约定

- 菜单项数据结构统一为 [`layout/types.ts`](../../../types.ts) 的 `menuType`（`path/name/meta.icon/meta.title/meta.extraIcon/children/...`）。
- 所有标题都要 `transformI18n`，图标统一走 `useRenderIcon`（`@/components/ReIcon/src/hooks`），不要直接 `<img>`。
- `el-menu` 的 `default-active` 由父级传入，部件本身不读路由。
- 折叠按钮三个版本只是位置/图标不同，逻辑都调用 `useNav().toggleSideBar()`；新增布局时优先复用，不要复制逻辑。
