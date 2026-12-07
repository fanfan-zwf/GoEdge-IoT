# directives/longpress — 长按指令

上级：[directives](../README.md)

`v-longpress`：按住元素超过设定时长后触发回调；带参数时还支持"按住连发"。基于 `pointerdown/pointerup/pointerleave` 事件，鼠标与触摸通用。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `export const longpress: Directive`，解析 `binding.arg` 得到触发时长与连发间隔，内部维护 `timer`/`interTimer` |

## 参数格式

| 写法 | 说明 |
| --- | --- |
| `v-longpress="fn"` | 默认按住 **500ms** 触发一次 `fn` |
| `v-longpress:800="fn"` | 按住 800ms 触发 |
| `v-longpress:600:150="fn"` | 600ms 后首次触发，之后每 150ms 连发一次 |

## 用法

```vue
<script setup lang="ts">
function onHold() {
  // 长按逻辑
}
</script>

<template>
  <el-button v-longpress="onHold">长按触发</el-button>
  <el-button v-longpress:600:150="onHold">长按连发</el-button>
</template>
```

## 注意

- `binding.value` 必须是函数，否则 `throw new Error('[Directive: longpress]: need callback and callback must be a function! ...')`。
- `pointerdown` 里调用了 `ev.preventDefault()`，会阻止元素的默认拖拽/文本选择行为。
- `pointerup`/`pointerleave` 都会清理定时器，长按过程中移出元素即取消。
- 连发模式的 `interNum` 来自 `arg` 冒号后半段，写错格式会得到 `NaN`（`setInterval` 立即连发），使用时确保是数字。
