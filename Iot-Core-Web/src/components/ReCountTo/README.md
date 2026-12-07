# ReCountTo — 数字滚动动画组件

上级：[components](../README.md)

提供两种"数字动效"实现，常用于大屏看板、统计卡片里的指标出场动画：

- **ReNormalCountTo**（`src/normal`）：数值从 `startVal` 缓动到 `endVal`，基于 `requestAnimationFrame` 逐帧计算并格式化（小数位、千分位、前后缀）。
- **ReboundCountTo**（`src/rebound`）：0~9 竖排数字滚动，"位数"由调用方并排渲染多个实例拼出，带模糊与回弹效果。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 两种实现的源码 |
| [src/normal](./src/normal/README.md) | 普通缓动计数 |
| [src/rebound](./src/rebound/README.md) | 回弹式翻牌计数 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 用 `withInstall` 包装两个实现，**命名导出** `ReNormalCountTo`、`ReboundCountTo`（无默认导出） |

## 使用

```vue
<script setup lang="ts">
import { ReNormalCountTo, ReboundCountTo } from "@/components/ReCountTo";
</script>

<template>
  <!-- 从 0 缓动到 1024，保留 1 位小数，animation 结束后触发 @callback -->
  <ReNormalCountTo :end-val="1024" :decimals="1" :duration="1500" suffix=" kWh" />

  <!-- 回弹数字：并排 3 个实例表示三位数（i 为 0~9），delay 逐位递增 -->
  <span class="flex">
    <ReboundCountTo v-for="d in 3" :key="d" :i="4" :delay="d * 0.1" />
  </span>
</template>
```

## 注意

- `index.ts` 没有 `export default`，必须按名字导入，不能 `import ReCountTo from ...`。
- `autoplay` 默认 `true`，组件挂载即开始动画；关闭后需自行改造才能重播。
- 当前 `src` 业务页面未引用本组件，属脚手架自带示例组件，保留备用（大屏类页面可直接复用）。
- 两个子组件互不依赖，按需引入即可。
