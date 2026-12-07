# ReText/src — 省略文本实现

上级：[ReText](../README.md)

单个 `<script setup>` SFC，核心是"是否溢出"的判断与 tippy 的按需启用。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | `defineOptions({ name: "ReText" })`；`props.lineClamp/tippyProps`；`defineSlots<{ content; default }>()`；`isTextEllipsis` 判断溢出，`handleHover` 控制 tippy |

## 实现要点

- 模板把 `truncated: !lineClamp` 与 `lineClamp` 一并 `v-bind` 给 `el-text`，其余 `$attrs` 透传。
- `textRef` 是组件实例，取 DOM 时用 `textRef.value?.$el`。
- tippy 内容：`h(slots.content || slots.default)`，并合并 `props.tippyProps`。
- `mouseover.self` 而不是 `mouseenter`，避免子元素冒泡误判。
- 未溢出时 `tippyFunc.value.disable()`，避免无意义的气泡。
- 组件卸载时未显式 `destroy` tippy（vue-tippy 的 `useTippy` 会自动清理）。
