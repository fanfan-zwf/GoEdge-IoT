# layout/components — 布局子组件

上级：[layout](../README.md)

把 `layout/index.vue` 的骨架拆成 10 个 `lay-*` 目录，每个目录一个 `index.vue`（部分含 `components/`、`types.ts`、`index.scss`）。除 `lay-content`、`lay-footer`、`lay-frame`、`lay-navbar`、`lay-panel`、`lay-setting` 由布局主链路直接引用外，`lay-notice`、`lay-search` 目前**未被任何页面引用**（脚手架保留的示例组件）。

## 子目录

| 目录 | 职责 | 被谁使用 |
| --- | --- | --- |
| [`lay-content/`](./lay-content/README.md) | 内容区：`router-view` + `keep-alive` + 路由过渡 + `LayFrame` + `LayFooter`，并按是否固定头部计算 `padding-top` | `layout/index.vue` |
| [`lay-footer/`](./lay-footer/README.md) | 页脚版权信息（GoEdge-IoT 仓库链接），受 `configure.hideFooter` 控制 | `lay-content` |
| [`lay-frame/`](./lay-frame/README.md) | 多 iframe 缓存容器：按 `frameSrc` 路由缓存组件实例，并随标签页关闭清理 | `lay-content` |
| [`lay-navbar/`](./lay-navbar/README.md) | 顶部导航栏：移动端汉堡、面包屑、混合模式菜单、语言切换、全屏、用户下拉、设置入口 | `layout/index.vue` |
| [`lay-notice/`](./lay-notice/README.md) | 通知中心下拉（静态示例数据） | 当前无引用 |
| [`lay-panel/`](./lay-panel/README.md) | 右侧设置抽屉外壳：`emitter` 的 `openPanel` 打开、点击外部关闭、底部清缓存按钮、`slot` 放设置项 | `lay-setting` |
| [`lay-search/`](./lay-search/README.md) | 菜单全局搜索弹窗（拼音匹配、历史/收藏、键盘导航） | 当前无引用 |
| [`lay-setting/`](./lay-setting/README.md) | 设置面板内容：皮肤、布局模式、标签页风格、水印、灰/色弱、隐藏标签/页脚等 | `layout/index.vue` |
| [`lay-sidebar/`](./lay-sidebar/README.md) | 侧边栏/顶栏菜单的三种形态（`NavVertical`、`NavHorizontal`、`NavMix`）及 9 个菜单子组件 | `lay-navbar`、`layout/index.vue` |
| [`lay-tag/`](./lay-tag/README.md) | 多标签页：激活/滚动/右键菜单/关闭策略/内容全屏，样式在 `index.scss` | `layout/index.vue` |

## 约定

- 命名统一 `lay-*` 前缀 + 目录内 `index.vue`，父级都用相对路径 `../lay-xxx/index.vue` 引入，不使用别名，便于整目录搬迁。
- 跨组件共享的状态一律走 [`layout/hooks/`](../hooks/README.md)（`useNav`、`useTags`、`useDataThemeChange`）与 Pinia store，组件之间不直接传大对象。
- 全局交互事件用 `@/utils/mitt`：`openPanel`（打开设置抽屉）、`changLayoutRoute`（mix 模式切换一级菜单）。
- 新增 `lay-*` 目录时，请同步更新本表与 [`layout/README.md`](../README.md) 的装配说明。
