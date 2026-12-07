# ReVxeTableBar/src — vxe 工具栏实现

上级：[ReVxeTableBar](../README.md)

单个 `bar.tsx`，结构与 [RePureTableBar/src/bar.tsx](../../RePureTableBar/src/bar.tsx) 高度相似，差异集中在表格类型与列结构。

## 文件

| 文件 | 说明 |
| --- | --- |
| `bar.tsx` | `defineComponent({ name: "VxeTableBar", emits: ["refresh", "fullscreen"] })`；列配置弹层、`Sortable` 排序、全屏、默认插槽透传 |

## 实现要点

- `props`：`title/vxeTableRef/columns/tree/isExpandAll/tableKey`。
- `dynamicColumns` 是 `cloneDeep(props.columns)` 的本地副本，勾选/排序只改副本，再通过默认插槽交给 `vxe-table`。
- 列显隐按 `transformI18n(item.title)` 匹配，说明列定义必须带 `title`。
- `tree` 为真时渲染展开/折叠按钮，调 `vxeTableRef.setAllTreeExpand(true/false)`。
- 图标复用 [`src/assets/table-bar`](../../../assets/table-bar/README.md) 与 `re-icon` 的全屏图标。
- 未使用 i18n 的列标题会显示为空，接入时必须包一层 `$t`。
