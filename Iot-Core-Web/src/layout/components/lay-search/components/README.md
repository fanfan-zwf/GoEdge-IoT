# lay-search/components — 搜索弹窗子组件

上级：[lay-search](../README.md)

全局搜索弹窗的 5 个组成部分，全部由 `SearchModal.vue` 组合，不单独对外使用。

## 文件

| 文件 | props / emits | 职责 |
| --- | --- | --- |
| `SearchModal.vue` | props `value: boolean`；emits `update:value` | 弹窗本体：输入框、`pinyin-pro` 匹配、300ms 防抖、历史/结果切换、键盘导航、`el-scrollbar` 滚动定位、跳转后关闭 |
| `SearchResult.vue` | props `value: string`、`options: optionsItem[]`；emits `update:value`、`enter` | 搜索结果列表：鼠标悬停/上下键切换 `active`，高亮当前项（主题色背景），`Enter` 触发跳转 |
| `SearchHistory.vue` | props `value`、`options`；emits `update:value`、`enter`、`collect`、`delete`、`drag` | 搜索历史：`sortablejs` 拖拽排序、`useResizeObserver` 计算可视高度、鼠标移入暂停滚动 |
| `SearchHistoryItem.vue` | props `item: optionsItem`；emits `collectItem`、`deleteItem` | 单条历史：图标 + 标题，右侧星标（收藏）/删除按钮，`transformI18n` 处理标题 |
| `SearchFooter.vue` | props `total?: number` | 底部快捷键提示：`Enter` 确认、`↑↓` 选择、`Esc` 关闭；移动端隐藏部分提示 |

## 类型契约

```ts
interface optionsItem {
  path: string;
  type: "history" | "collect";
  meta: { icon?: string; title?: string };
}
```

定义在 [`../types.ts`](../types.ts)，`SearchModal` 与两个列表组件共用。

## 注意

- 拖拽排序后必须 `emit("drag", { oldIndex, newIndex })`，由 `SearchModal` 重写 localStorage；直接在子组件改数组不会持久化。
- `SearchHistory` 的高度计算依赖 `instance.refs`，父级不要给它套 `display: none` 的容器，否则 `offsetHeight` 为 0。
- 所有列表项的 `title` 都需要过 `transformI18n`，菜单标题是 i18n key 时才能正确显示。
- 该目录只服务于 `lay-search`，删除 `lay-search` 时一并删除，无外部引用。
