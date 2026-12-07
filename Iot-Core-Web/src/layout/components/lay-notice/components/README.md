# lay-notice/components — 通知列表子组件

上级：[lay-notice](../README.md)

通知下拉面板的两个展示型子组件，均无网络请求，数据由父级传入。

## 文件

| 文件 | props | 职责 |
| --- | --- | --- |
| `NoticeList.vue` | `list: ListItem[]`、`emptyText: string` | 有数据时循环渲染 `NoticeItem`（`isLast` 控制分割线）；无数据时渲染 `el-empty`（描述经 `transformI18n`） |
| `NoticeItem.vue` | `noticeItem: ListItem`、`isLast: boolean` | 单条通知：头像、标题、时间、描述；`hoverTitle`/`hoverDescription` 在 `scrollWidth > clientWidth` 时才显示 tooltip，移动端（`deviceDetection()`）不做溢出检测 |

## 注意

- 两个组件都从 `../data` 导入 `ListItem` 类型，改字段时只需改 [`data.ts`](../data.ts) 一处。
- `NoticeItem` 的 tooltip 依赖 [`useNav`](../../../hooks/useNav.ts) 的 `tooltipEffect`，与全局主题保持一致。
- 列表 key 使用数组下标；若后续接入可增删的通知流，请改为稳定 id，避免复用错位。
