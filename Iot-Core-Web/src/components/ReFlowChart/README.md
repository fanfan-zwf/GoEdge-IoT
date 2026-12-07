# ReFlowChart — LogicFlow 流程图套件

上级：[components](../README.md)

基于 `@logicflow/core` + `@logicflow/extension` 的一组流程图 UI 零件，配合 BPMN 适配器把 LogicFlow 图数据转成 Turbo 可用的结构：

- **Control**：右下角控制面板（缩小/放大/适应/上一步/下一步/清空等）。
- **NodePanel**：左侧节点拖拽面板，`dnd.startDrag` 把节点拖进画布。
- **DataDialog**：用 `vue-json-pretty` 树形展示当前图数据，便于调试。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 三个组件 + 节点配置 + BPMN 适配器 + 图标资源 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 分别 `withInstall` 后**命名导出** `Control`、`NodePanel`、`DataDialog`（无默认导出） |

## 使用

```vue
<script setup lang="ts">
import { LogicFlow } from "@logicflow/core";
import { Control, NodePanel, DataDialog } from "@/components/ReFlowChart";
import "@logicflow/core/dist/style/index.css";
import "@logicflow/extension/lib/style/index.css";

const lf = ref<LogicFlow>();
</script>

<template>
  <NodePanel :lf="lf" />
  <div ref="container" />
  <Control :lf="lf" />
  <DataDialog :graph-data="lf?.getGraphData()" />
</template>
```

## 注意

- 依赖 `@logicflow/core@^2.2.5`、`@logicflow/extension@^2.3.1`、`vue-json-pretty@^2.6.0`（package.json 已含）。
- LogicFlow 的样式表需业务自行引入，组件内不 import `dist/style`。
- `lf` prop 必须等 LogicFlow 实例创建后再传入，否则 Control/NodePanel 内的操作会空指针。
- 图标使用本目录 `src/assets/iconfont` 的 `icon-*` class，未在全局引入 iconfont 时图标会不显示。
- 当前业务页面未使用（组态编辑器用的是自研 SVG 画布），保留作为流程图类需求的现成方案。
