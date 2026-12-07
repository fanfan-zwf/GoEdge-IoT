# ReCountTo/src/normal — 普通缓动计数

上级：[ReCountTo/src](../README.md) ｜ 组件根：[ReCountTo](../../README.md)

用 `requestAnimationFrame` 把数字从 `startVal` 平滑过渡到 `endVal`，每帧调用 `formatNumber` 输出"前缀 + 千分位 + 小数 + 后缀"的展示字符串。组件名为 `ReNormalCountTo`。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.tsx` | 组件实现：缓动循环、`formatNumber`、`pause/resume/reset` 内部函数，渲染单个 `<span>` |
| `props.ts` | `countToProps` 定义全部 props 与默认值 |

## Props

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `startVal` | number | `0` | 起始值 |
| `endVal` | number | `2020` | 目标值 |
| `duration` | number | `1300` | 动画时长（毫秒） |
| `autoplay` | boolean | `true` | 挂载后自动播放 |
| `decimals` | number | `0` | 小数位数（≥0） |
| `decimal` | string | `"."` | 小数点符号 |
| `separator` | string | `","` | 千分位分隔符 |
| `prefix` | string | `""` | 前缀（如 `¥`） |
| `suffix` | string | `""` | 后缀（如 ` kWh`） |
| `color` | string | - | 文字颜色 |
| `fontSize` | string | - | 字号 |
| `useEasing` | boolean | `true` | 是否启用缓动 |
| `easingFn` | function | easeOutExpo | 缓动函数 `(t, b, c, d) => number` |

## Emits

| 事件 | 说明 |
| --- | --- |
| `mounted` | 组件挂载完成 |
| `callback` | 动画播放到 `endVal` 时触发 |

## 注意

- `formatNumber` 中 `separator` 若为纯数字会跳过千分位处理。
- 组件未通过 `defineExpose` 暴露 `start/pause`，模板 ref 无法从外部控制重播。
- 卸载前会 `cancelAnimationFrame`，不会泄漏帧回调。
