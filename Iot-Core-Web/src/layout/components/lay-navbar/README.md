# lay-navbar — 顶部导航栏

上级：[components](../README.md)

`vertical` 布局的标题栏（`horizontal` 布局改用 [`lay-sidebar/NavHorizontal`](../lay-sidebar/README.md)，`mix` 布局的顶部条由 `LayNavMix` 承担）。高度固定 48px，由 `layout/index.vue` 的 `LayHeader` 渲染。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 无 props；内容按 `layout`、`device` 条件渲染 |

## 组成

| 区域 | 条件 | 说明 |
| --- | --- | --- |
| 汉堡按钮 `SidebarTopCollapse` | `device === "mobile"` | 切换 `pureApp.sidebar.opened`，移动端抽屉式侧栏 |
| 面包屑 `SidebarBreadCrumb` | `layout !== "mix"` 且非移动端 | 依据 `wholeMenus` + 当前标签生成层级 |
| `LayNavMix` | `layout === "mix"` | 混合模式时顶部直接展示一级菜单 |
| 语言下拉 | `layout === "vertical"` | 6 种语言，选项来自 `useTranslationLang().languageOptions`，当前项用 Element Plus 主题色高亮 |
| 全屏按钮 `SidebarFullScreen` | 同上 | 基于 `@vueuse/core` 的 `useFullscreen` |
| 用户下拉 | 同上 | 昵称（空则用户名）+ 退出登录（`useNav().logout()` → `userStore.logOut()`） |
| 设置入口 | 同上 | 点击 `onPanel()` → `emitter.emit("openPanel")` 打开 [`lay-panel`](../lay-panel/README.md) |

## 注意

- `horizontal` 布局**不会**渲染本组件（`layout/index.vue` 里换成 `NavHorizontal`），因此给导航栏加功能时要同时检查 `NavHorizontal` 与 `NavMix`，否则切换布局后功能消失。
- 面包屑在 `mix` 模式下隐藏（由 `LayNavMix` 自己处理层级）。
- 语言切换会 `await loadLocale()` 拉取 `public/locales/{lang}.json`，网络失败时 `locale` 不会变，UI 看起来"点了没反应"。
- 本组件只读 `useNav()`/`useTranslationLang()`，不直接持有 Pinia 状态；新增按钮请复用这两个 hook 的导出。
