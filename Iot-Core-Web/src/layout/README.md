# layout — 后台整体布局骨架

上级：[src](../README.md)

登录后所有业务页面共享的布局外壳：左侧菜单/顶部导航/多标签页/内容区/右侧设置抽屉，全部由本目录组装。业务页面只负责自身内容，不再各自写框架。

## 文件

| 文件 | 职责 |
| --- | --- |
| `index.vue` | 布局主组件：`app-wrapper` 骨架、侧边栏 + `main-container`（标题栏/内容区）、`LaySetting` 抽屉；用 `useResizeObserver` 监听容器宽度做响应式（≤760 收侧栏、760–990 折叠、>990 展开），`setTheme()` 在窄屏强制切回 `vertical` |
| `frame.vue` | 独立 iframe 容器页：读取 `route.meta.frameSrc` 渲染 `<iframe>`，带 `v-loading` 与 1.5s 兜底隐藏；用于"菜单里嵌外部系统"的场景（本仓库当前没有路由使用 `frameSrc`） |
| `redirect.vue` | 中转页：`name: "Redirect"`，把 `/redirect/:path(.*)` 的 `params.path` 拼回真实路径后 `replace()`，供标签页"刷新当前页"使用 |
| `types.ts` | 布局类型与常量：`routerArrays`（首页标签，受 `VITE_HIDE_HOME` 控制）、`routeMetaType`、`RouteConfigs`、`setType`、`menuType`、`themeColorsType`、`scrollbarDomType` |

## 子目录

| 目录 | 说明 |
| --- | --- |
| [`components/`](./components/README.md) | 布局拆分的 10 个 `lay-*` 组件（导航栏、侧边栏、标签页、内容区、设置抽屉等） |
| [`hooks/`](./hooks/README.md) | 布局组合式函数：导航、标签页、主题/皮肤、布局初始化、iframe 缓存、i18n |

## 布局装配关系

```
layout/index.vue
├── NavVertical          vertical / mix 模式的侧边栏（lay-sidebar）
├── main-container
│   ├── LayHeader        vertical/mix → LayNavbar；horizontal → NavHorizontal；再叠 LayTag
│   └── LayContent       router-view + keep-alive + LayFrame + LayFooter
└── LaySetting           右侧设置抽屉（内部是 LayPanel）
```

- `fixedHeader` 为 true 时标题栏固定、内容区用 `el-scrollbar` 滚动；否则整页滚动并显示 `el-backtop`。
- `hiddenSideBar`（内容全屏）为 true 时隐藏侧边栏与标题栏，只留内容。
- 布局模式存于 `$storage.layout.layout`，取值 `vertical` / `horizontal` / `mix`，同时写到 `<body layout="...">` 供样式选择器使用。

## 注意

- `index.vue` 在模块顶层引入 `@/components/ReIcon/src/offlineIcon`，**所有离线图标必须在此先注册**，否则侧边栏/标签页的 `IconifyIconOffline` 会渲染空白。
- `routerArrays` 的首页标签默认是 `/home`（`VITE_HIDE_HOME !== "false"` 时为空数组），改首页路径要同步这里，否则标签页缓存/退出登录重置会指向不存在的路由。
- 布局模式、主题、皮肤、标签页风格等状态全部落在 `responsive-core-*` 的 localStorage 中，由 [`hooks/useLayout.ts`](./hooks/useLayout.ts) 的 `initStorage()` 首次写入默认值；排查"样式不生效"时先清这份缓存。
- 本目录只做壳，不要在 `lay-*` 组件里写业务请求；业务数据一律放在 `views/`。
