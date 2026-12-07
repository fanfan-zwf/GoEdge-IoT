# RePureTableBar/src — 工具栏实现

上级：[RePureTableBar](../README.md)

单个 `bar.tsx` 渲染函数组件（约 400 行），UI 由 JSX + Element Plus 组件拼装。

## 文件

| 文件 | 说明 |
| --- | --- |
| `bar.tsx` | `defineComponent({ name: "PureTableBar", emits: ["refresh", "fullscreen"] })`；列配置弹层、拖拽排序、全屏、默认插槽透传 |

## 实现要点

- `props` 用对象式声明：`title/tableRef/columns/isExpandAll/tableKey`。
- 列配置通过 `el-popover` + `el-checkbox-group` 实现，勾选结果写回 `dynamicColumns`，再由默认插槽交给 `PureTable`。
- 拖拽排序用 `Sortable.create`（`sortablejs`），`onEnd` 里重排 `columns` 并 `emit` 刷新。
- 全屏状态通过 `emits("fullscreen")` 通知父级，同时内部切换 `document.documentElement` 的全屏。
- 主题色从 `useEpThemeStoreHook()` 读取，暗色模式下按钮/图标自动适配。
- 标题默认值直接调用 `$t("tableBar.pureList")`，依赖 i18n 已初始化。
