# ReCountTo/src/rebound — 回弹翻牌计数

上级：[ReCountTo/src](../README.md) ｜ 组件根：[ReCountTo](../../README.md)

一个只负责"一位数字"的滚动数字组件（组件名 `ReboundCountTo`）：内部渲染竖排的 `0~9,0`，通过 CSS 变量 `--i` 把列表位移到对应数字，配合 `bounce-in-down` 关键帧与 SVG 高斯模糊做出回弹观感。多位数由调用方并排渲染多个实例。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.tsx` | 组件实现：渲染 `.scroll-num > ul > li × 11` 与一个隐藏 `<svg><filter id="blur">` |
| `props.ts` | `reboundProps`：`delay`、`blur`、`i` |
| `rebound.css` | `.scroll-num`/`ul` 布局与 `move`、`bounce-in-down` 关键帧 |

## Props

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `i` | number | `0` | 目标数字，必须是 0~9 的整数（validator 限制） |
| `delay` | number | `1` | 动画延迟（秒），多位数逐位递增可形成波浪效果 |
| `blur` | number | `2` | 模糊强度，写入 `feGaussianBlur` 的 `stdDeviation` |

## 样式变量

`.scroll-num` 可通过 CSS 变量覆盖尺寸与颜色：`--width`（默认 20px）、`--height`（默认 `width × 1.8`）、`--color`（默认 `#333`）。

## 注意

- Safari 不支持 `filter: url(#blur)` 与位移组合，代码在 `onBeforeMount` 里做了 UA 判断，直接设置 `animation: none` 并静态位移。
- 列表末尾多放了一个 `0`，保证 `i=9 → 0` 的滚动方向一致。
- 组件卸载时 `clearTimeout`，但 `requestAnimationFrame` 未使用。
- 当前业务页面未引用，属脚手架示例组件。
