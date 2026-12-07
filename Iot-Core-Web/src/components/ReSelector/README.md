# ReSelector — 区间选择器

上级：[components](../README.md)

把一组候选值渲染成一行刻度格，**点两下选定一个闭区间**（也可按住鼠标划过预览），回传 `{ left, right, whole }`。适合时段选择（0-23 点）、号段/座位区间选择等场景。选中区间会高亮，首尾格有圆角。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 渲染函数实现与样式 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `ReSelector` 并 `export default` |

## Props

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `HsKey` | number | `0` | 实例标识，页面上有多个选择器时用于区分 DOM ref（`hstd{key}{index}`），必须唯一 |
| `value` | number | `0` | 刻度基数（影响 `classes` 阈值计算） |
| `max` | array | `[1…10]` | 候选刻度数组，渲染为单元格文本 |
| `echo` | array | `[]` | 回显索引，**长度必须为 2**，内部会排序 |
| `disabled` | boolean | `false` | 禁用点击 |

## Emits

| 事件 | 参数 | 说明 |
| --- | --- | --- |
| `selectedVal` | `{ left, right, whole }` | 选满两端后触发；`whole` 为 `[{ item, index }, ...]` |

## 使用

```vue
<script setup lang="ts">
import { ref } from "vue";
import { ReSelector } from "@/components/ReSelector";

const hours = Array.from({ length: 24 }, (_, i) => `${i}:00`);
const echo = ref([8, 18]);
function onChange({ left, right }) {
  // left/right 为刻度文本
}
</script>

<template>
  <ReSelector :Hs-key="1" :max="hours" :echo="echo" @selected-val="onChange" />
</template>
```

## 注意

- 内部通过 `document.querySelector(".hs-select__item{index}")` 直接操作 DOM 类名，**同一页面多个实例必须传不同 `HsKey`**，否则会互相污染高亮。
- `echo` 只在 `onBeforeMount` 执行一次，后续修改 `echo` 不会更新视图。
- 第三次点击会清空重选。
- 组件直接操作真实 DOM，不在 `v-if` 切走又切回的场景下保证状态；需要重挂载时加 `:key`。
- 当前业务页面未引用，保留可用。
