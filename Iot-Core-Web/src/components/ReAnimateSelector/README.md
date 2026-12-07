# ReAnimateSelector — 动画选择器

上级：[components](../README.md)

基于 animate.css 动画名列表的"动画选择器"弹层：点击输入框弹出可预览的动画列表，选中后回填动画名。用于组态图元动画、看板配置等需要挑动画的场景。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 选择器实现与动画清单 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 出口，导出默认组件 |
| `src/index.vue` | 选择器 UI：触发输入框 + 弹层 + 动画预览 |
| `src/animate.ts` | 动画清单（animate.css 类名与分组） |

## 使用

```vue
<script setup lang="ts">
import ReAnimateSelector from "@/components/ReAnimateSelector";
const animate = ref("");
</script>

<template>
  <ReAnimateSelector v-model="animate" placeholder="选择动画" />
</template>
```

## 说明

- `v-model` 绑定的是 animate.css 类名（如 `fadeIn`），使用方需自行保证页面引入了 `animate.css`（`layout/index.vue` 已引入）。
- 预览用 `animate.css` 即时播放，不写入任何全局状态。
- 依赖 `animate.css`（package.json 已包含）。
