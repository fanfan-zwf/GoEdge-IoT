# ReSplitPane — 可拖拽分栏

上级：[components](../README.md)

左右/上下可拖动的分栏容器：中间一条 resizer，拖动改变两栏占比；**双击/单击 resizer 会回到 50%**；占比被限制在 `minPercent ~ 100-minPercent` 之间。编辑器、详情对比页常用。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [iconfont](./iconfont/README.md) | resizer 上的拖拽手柄图标字体 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.tsx` | 主组件：`props.splitSet` + `emit("resize")`，计算百分比并渲染 `paneL`/`paneR` 插槽与 `resizer` |
| `resizer.tsx` | 分割条组件（`name: "Resizer"`），渲染 `div.splitter-pane-resizer {split} {className}` |
| `index.css` | 分栏容器、左右 pane 的定位与过渡 |
| `resizer.css` | 分割条尺寸、hover/active 样式、手柄图标定位 |

## Props

| 属性 | 类型 | 说明 |
| --- | --- | --- |
| `splitSet.split` | `"vertical" \| "horizontal"` | `vertical` 为左右分栏（拖拽改 width），否则上下分栏 |
| `splitSet.defaultPercent` | number | 初始百分比 |
| `splitSet.minPercent` | number | 单侧最小百分比，上限为 `100 - minPercent` |

## Emits / Slots

| 名称 | 说明 |
| --- | --- |
| `resize` | 拖动结束/点击居中时回传当前百分比 |
| `paneL` | 左/上栏内容（**注意名字是 paneL，不是 left**） |
| `paneR` | 右/下栏内容 |

## 使用

```vue
<script setup lang="ts">
import { SplitPane } from "@/components/ReSplitPane";
const splitSet = { split: "vertical", defaultPercent: 30, minPercent: 20 };
</script>

<template>
  <SplitPane :split-set="splitSet" @resize="p => console.log(p)">
    <template #paneL>左侧</template>
    <template #paneR>右侧</template>
  </SplitPane>
</template>
```

## 注意

- 导出名是 `SplitPane`（不是 `ReSplitPane`），见 `index.ts`。
- 插槽固定 `paneL` / `paneR`，写成 `left/right` 不会渲染。
- 容器必须有明确高度，组件用 `height: 100%` 撑满。
- 拖动时给 `document` 绑定 `mousemove/mouseup`，若在弹框内使用，注意 `z-index` 与遮罩滚动。
- 当前业务页面未引用（组态编辑器用的是自绘面板），保留可用。
