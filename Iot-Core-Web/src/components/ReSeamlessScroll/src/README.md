# ReSeamlessScroll/src — 无缝滚动实现

上级：[ReSeamlessScroll](../README.md)

一个约 500 行的 SFC + 一个 rAF 兼容工具。滚动通过 `requestAnimationFrame` 累加 `yPos/xPos` 并写 `transform`，而非 CSS 动画，便于随时暂停/变速。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | `defineOptions({ name: "ReSeamlessScroll" })`；`props: data/classOption`；`emit("scrollEnd")`；含 `defaultOption`、`scrollMove`、`singleScroll`、触摸事件、resize 重算 |
| `utils.ts` | `animationFrame()`：给 `window.requestAnimationFrame/cancelAnimationFrame` 打兼容补丁；`copyObj()`：浅合并配置 |

## 实现要点

- `options = copyObj({}, defaultOption, props.classOption)`，`computed` 派生，运行期改 `classOption` 会即时生效。
- 纵向滚动用 `yPos`，横向用 `xPos`；`direction` 为 `top/bottom/left/right`。
- `singleHeight`/`singleWidth` 非 0 时走"单步滚动"：`setTimeout(waitTime)` 后再继续，且 `hoverStop` 失效。
- `navigation` 为真时渲染左右/上下切换按钮，禁用态由 `leftSwitchState`/`rightSwitchState` 决定。
- 鼠标 `mouseenter/mouseleave` 控制 `isHover`；移动端走 `touchstart/touchmove/touchend`。
- `tryOnUnmounted` 里取消 rAF 与所有定时器，避免路由切换后继续跑。
