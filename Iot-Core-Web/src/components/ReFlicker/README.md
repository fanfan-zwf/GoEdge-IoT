# ReFlicker — 圆点/方块闪烁指示灯

上级：[components](../README.md)

函数式组件：调用 `useRenderFlicker(attrs)` 返回一个可直接在 `render`/JSX/`<component :is>` 中使用的组件，渲染一颗带扩散光晕的闪烁圆点（传 `borderRadius: 0` 则为方块）。用于设备在线状态、告警级别等"呼吸灯"标识。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 导出 `useRenderFlicker` 与 `attrsType`；内部 `defineComponent({ name: "ReFlicker", render })` |
| `index.css` | `.point` 基础尺寸/圆角与 `.point-flicker:before/after` 的 `flicker` 扩散动画 |

## 参数（attrs）

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `width` | string | `"12px"` | 圆点宽度 |
| `height` | string | `"12px"` | 圆点高度 |
| `borderRadius` | number \| string | `"50%"` | `0` 为方形，`50%` 或不传为圆形 |
| `background` | string | `var(--el-color-primary)` | 闪烁颜色 |
| `scale` | number \| string | `"2"` | 光晕扩散范围，越大越明显 |

## 使用

```vue
<script setup lang="ts">
import { useRenderFlicker } from "@/components/ReFlicker";

// 默认主题色圆点
const OnlineDot = useRenderFlicker();
// 红色告警方块
const AlarmDot = useRenderFlicker({ background: "#f56c6c", borderRadius: 0 });
</script>

<template>
  <component :is="OnlineDot" />
  <component :is="AlarmDot" />
</template>
```

## 注意

- 不是 SFC，也没有 `withInstall`，**不能**在模板里写 `<ReFlicker />`，必须先用函数拿到组件。
- 所有参数在调用时固化到 CSS 变量上，运行期改变量不会重新渲染，需重新调用 `useRenderFlicker`。
- 颜色默认取 Element Plus 主题变量，暗色主题下会自动跟随。
- 当前业务页面未引用，保留备用（可在采集器在线状态列使用）。
