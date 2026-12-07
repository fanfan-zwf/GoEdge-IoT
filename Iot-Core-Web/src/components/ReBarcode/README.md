# ReBarcode — 条形码组件

上级：[components](../README.md)

基于 `jsbarcode` 的条形码渲染组件，支持常见条码制式（CODE128、EAN13 等）与自定义宽高、颜色、显示文本。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 条形码组件实现 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 出口，导出默认组件 |
| `src/index.vue` | 组件实现：`ref` 绑定 SVG/Canvas，`watch` 值变化后调用 `JsBarcode()` 重绘 |

## 使用

```vue
<script setup lang="ts">
import ReBarcode from "@/components/ReBarcode";
</script>

<template>
  <ReBarcode value="SN20261128001" format="CODE128" :height="50" />
</template>
```

## 说明

- 常用 props：`value`（内容）、`format`（默认 `CODE128`）、`height`、`width`、`displayValue`、`background`、`lineColor`。
- 内容非法（如 EAN13 位数不对）时 `JsBarcode` 会抛错，组件捕获后不渲染，调用方需自行校验输入。
- 条码是前端生成，不含校验位计算以外的业务逻辑。
