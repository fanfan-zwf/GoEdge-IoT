# ReCountTo/src — 两种数字动画实现

上级：[ReCountTo](../README.md)

本目录只放实现，不带 `index.ts` 出口；出口在上一级 [ReCountTo/index.ts](../index.ts)。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [normal](./normal/README.md) | 普通缓动计数：`startVal → endVal` 逐帧过渡，输出格式化字符串 |
| [rebound](./rebound/README.md) | 回弹翻牌计数：0~9 竖排滚动，按 `i` 停在指定数字 |

## 约定

- 两个实现都是 `defineComponent` + `render` 函数（`.tsx`），无 SFC。
- props 定义各自放在同目录的 `props.ts`，通过 `@/utils/propTypes` 声明类型与默认值。
- 新增实现时请同时在上一级 `index.ts` 用 `withInstall` 包装并命名导出。
