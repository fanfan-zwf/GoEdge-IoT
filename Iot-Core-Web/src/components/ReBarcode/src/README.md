# ReBarcode/src — 条形码实现

上级：[ReBarcode](../README.md)

单个 Vue 文件组件：把 `jsbarcode` 的命令式 API 包成响应式组件。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | `<svg ref>` + `onMounted` / `watch(value, format, ...)` 调 `JsBarcode(svg, value, options)`；`options` 由 props 合并而来 |

## 注意

- 重绘前需要清空旧内容，否则某些制式会叠加；
- `displayValue=false` 时高度只按 `height` 计算；
- 打印场景请用 SVG 渲染（默认），Canvas 在高分屏会模糊。
