# ReFlop — 翻牌时钟

上级：[components](../README.md)

仿机场/车站翻牌钟的时间组件：6 张牌（时×2、分×2、秒×2），每秒对比前后时间，只对变化的位触发向下翻转动画。内部自带 `setInterval`，挂载即走时，无需任何 props。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 时钟外壳 `index.vue` + 单牌实现 `filpper` |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `ReFlop` 并 `export default` |

## 使用

```vue
<script setup lang="ts">
import { ReFlop } from "@/components/ReFlop";
</script>

<template>
  <ReFlop />
</template>
```

## 注意

- 无 props、无事件：固定 24 小时制 `hhiiss`，样式在黑底大屏上效果最好。
- 组件在 `onUnmounted` 中清理 `setInterval`，但页面若被 `keep-alive` 缓存需自行确认计时是否需要暂停。
- 数字字体依赖 `filpper.css` 中的字号/行高，容器缩放请用 `transform: scale()` 而不是改字号，否则牌面会错位。
- 当前业务页面未引用，属脚手架示例组件。
