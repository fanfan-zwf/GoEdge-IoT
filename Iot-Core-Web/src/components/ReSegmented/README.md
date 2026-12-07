# ReSegmented — 分段控制器

上级：[components](../README.md)

Element Plus 没有的"分段选择器"：一排等宽选项，选中项带滑动高亮块（`translateX` 动画），支持图标、tooltip、禁用、块级宽度与容器尺寸自适应。用于视图切换（列表/卡片）、时间粒度切换等。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 渲染函数实现、类型、样式 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `ReSegmented` 并 `export default` |

## Props

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `options` | `OptionsType[]` | `[]` | 选项：`label`（string 或返回 VNode 的函数）、`icon`（交给 `useRenderIcon`）、`iconAttrs`、`value`、`disabled`、`tip` |
| `modelValue` | any | `"0"` | 选中值；**只有传 number 时才具备响应式高亮**（源码注释明确） |
| `block` | boolean | `false` | 宽度撑满父元素 |
| `size` | `"small" \| "default" \| "large"` | - | 控件尺寸 |
| `disabled` | boolean | `false` | 全局禁用 |
| `resize` | boolean | `false` | 内容变化时重新计算高亮块位置 |

## Emits

| 事件 | 说明 |
| --- | --- |
| `change` | 选中项变化 |
| `update:modelValue` | 配合 `v-model` |

## 使用

```vue
<script setup lang="ts">
import { ref } from "vue";
import { ReSegmented } from "@/components/ReSegmented";

const view = ref(0);
const options = [
  { label: "列表", value: 0 },
  { label: "卡片", value: 1 },
  { label: "图表", value: 2, tip: "需要采集器在线" }
];
</script>

<template>
  <ReSegmented v-model="view" :options="options" block size="small" />
</template>
```

## 注意

- `modelValue` 用 `number` 时高亮块才会跟随 `watch` 移动；用字符串需要靠 `resize` 或重新挂载。
- 宽度在 `onMounted` + `useResizeObserver` 中测量，父容器 `display:none` 时初始宽度为 0，显示后需触发一次 `resize`。
- 暗色主题通过 `useDark()` 切换高亮块与文字颜色。
- 当前业务页面未引用，保留可用。
