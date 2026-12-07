# lay-content — 内容区/路由出口

上级：[components](../README.md)

布局的"主舞台"：承接 `router-view`，做 `keep-alive` 缓存、路由过渡动画、iframe 包装，并在底部按开关渲染页脚。业务页面最终都渲染在这里（`layout/index.vue` 的 `<LayContent :fixed-header="..." />`）。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 唯一组件；props `fixedHeader: Boolean` |

## 渲染结构

```
section.app-main / .app-main-nofixed-header
└── router-view (#default = { Component, route })
    └── LayFrame（iframe 缓存包装）
        └── slot (#default = { Comp, fullPath, frameInfo })
            ├── el-scrollbar + el-backtop     fixedHeader = true 时
            ├── transitionMain（route.meta.transition，mode="out-in"）
            │   └── keep-alive :include="permission.cachePageList"（$config.KeepAlive 开启时）
            │       └── <component :is="Comp" :key="fullPath" :frameInfo />
            └── LayFooter（!hideFooter 时）
```

## 关键行为

| 行为 | 依据 |
| --- | --- |
| 顶部留白 | `hideTabs` ? 48px : (`tagsStyle === "chrome"` ? 85px : 81px)，`vertical` 与非 `vertical` 各算一套；`fixedHeader` 为 false 时改为 `padding-top: 0` + `min-height: calc(100vh - 86px/48px)` |
| 页脚显隐 | `$storage.configure.hideFooter`（默认 true，即不显示） |
| 宽度收窄 | `$storage.configure.stretch`：`true` → 最大 1440px 居中；数字 → 该像素值；`false` → 100% |
| 页面缓存 | `$config.KeepAlive` + `permission.cachePageList`（由 `route.meta.keepAlive` 及标签页维护） |
| 路由过渡 | `route.meta.transition`，取值为 `transition.scss` 中的动画名 |

## 注意

- `App.vue` 的 `router-view` 在 `main.ts` 里被 `layout/index.vue` 接管，**业务页面不要自己再包 `el-scrollbar`**，否则会出现双滚动条；需要固定表头时用 `fixedHeader` 与 `tagsStyle` 的留白即可。
- `keep-alive` 的 key 是 `fullPath`（含 query），同一路由不同参数会生成多个缓存实例；不需要缓存的页面在路由 `meta.keepAlive` 置 `false`。
- `cachePageList` 由标签页关闭动作维护（见 [`lay-tag`](../lay-tag/README.md)），手工 `router.push` 不会自动清理。
- `LayFooter` 在 `fixedHeader` 时位于滚动容器内部，非固定头部时位于 `section` 末尾，两种位置只会出现一个。
