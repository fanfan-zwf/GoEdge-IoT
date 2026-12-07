# lay-sidebar — 侧边栏/顶栏菜单

上级：[components](../README.md)

菜单的三种布局形态与 9 个底层菜单部件。`vertical`/`mix` 用 `NavVertical`，`horizontal` 用 `NavHorizontal`，`mix` 的顶部一级菜单由 `NavMix` 渲染。

## 文件

| 文件 | 职责 |
| --- | --- |
| `NavVertical.vue` | 垂直侧边栏：`SidebarLogo` + 折叠按钮（`SidebarLeftCollapse` / `SidebarCenterCollapse`）+ `el-menu`（`:collapse="isCollapse"`、`:default-active="defaultActive"`）；`mix` 模式下只渲染当前一级菜单的子菜单（监听 `emitter` 的 `changLayoutRoute`，`getSubMenuData()` 用 `getParentPaths`/`findRouteByPath` 计算）；`menuSelect()` 转发 `menuSelect` 事件 |
| `NavHorizontal.vue` | 水平顶栏：Logo + 横向 `el-menu`（`SidebarItem` 递归）+ 右侧语言/全屏/用户/设置；`backTopMenu()` 回首页 |
| `NavMix.vue` | 混合模式顶部条：Logo + 一级横向菜单 + 右侧控件（语言、全屏、用户下拉、设置），点击一级菜单后由 `NavVertical` 展示二级 |
| `components/` | 菜单递归项与各类按钮，见子目录 README |

## 菜单数据流

```
router/modules + 后端权限
    → permission.wholeMenus（已过滤、已排序）
    → NavVertical/NavHorizontal 的 el-menu
    → SidebarItem（递归）→ SidebarLinkItem（生成 router-link / a 标签）
```

`defaultActive` 优先取 `route.meta.activePath`，否则用 `route.path`；`menuSelect` 对 `remainingPaths`（如 `/login`）直接忽略。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [`components/`](./components/README.md) | 9 个部件：`SidebarItem`、`SidebarLinkItem`、`SidebarLogo`、`SidebarBreadCrumb`、`SidebarExtraIcon`、`SidebarFullScreen`、`SidebarLeftCollapse`、`SidebarCenterCollapse`、`SidebarTopCollapse` |

## 注意

- `NavVertical` 的 `loading` 在 `mix` 模式恒为 `false`（避免一级菜单未变时骨架闪烁），其余模式按 `wholeMenus.length === 0` 判断。
- `mix` 模式的二级菜单来自 `subMenuData`，切换一级菜单靠 `emitter.emit("changLayoutRoute", indexPath)`，不要在组件里直接改路由。
- `SidebarLogo` 的图片地址必须走 `useNav().getLogo()`（运行时拼 `BASE_URL`），否则 Vite 内联后替换 `public/logo.svg` 不生效。
- 移动端下 `NavVertical` 以遮罩抽屉呈现，开关由 `layout/index.vue` 的 `app-mask` 与 `appStore.toggleSideBar()` 控制。
