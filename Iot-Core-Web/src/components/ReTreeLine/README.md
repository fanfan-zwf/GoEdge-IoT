# ReTreeLine — el-tree-v2 连接线

上级：[components](../README.md)

给 Element Plus 的 `el-tree-v2` 补上"树形连接线"：把每个节点渲染成带缩进、横线、label 线的结构。参考 `element-tree-line`，但改为函数式注册、补齐 TS 类型、适配 Vue 3（移除 `this.$scopedSlots`）。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `defineComponent({ name: "ReTreeLine" })`，渲染节点缩进/连接线/标签，支持 `default`、`node-label`、`after-node-label` 插槽 |
| `index.scss` | `.element-tree-node-label*` 等连接线与缩进样式 |

## Props

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `node` | `TreeNode` | **必填** | `el-tree-v2` 传入的节点对象 |
| `data` | `TreeNodeData` | - | 节点数据 |
| `treeData` | `TreeData` | `[]` | 整棵树数据（判断是否末节点、层级） |
| `indent` | number | `16` | 每级缩进（px） |
| `showLabelLine` | boolean | `true` | 是否在 label 右侧画横线 |

## Slots

| 插槽 | 说明 |
| --- | --- |
| `default` | 整行自定义渲染（优先级最高） |
| `node-label` | 只替换 label 内容 |
| `after-node-label` | 在 label 横线右侧追加内容 |

> 插槽名支持 `a||b` 形式按顺序回退取值，见 `getScopedSlot`。

## 使用

```vue
<script setup lang="ts">
import { ReTreeLine } from "@/components/ReTreeLine";
</script>

<template>
  <el-tree-v2 :data="treeData" :props="{ value: 'id', label: 'label' }">
    <template #default="{ node, data }">
      <ReTreeLine :node="node" :data="data" :tree-data="treeData" :indent="18">
        <template #default>{{ data.label }}</template>
      </ReTreeLine>
    </template>
  </el-tree-v2>
</template>
```

## 注意

- 只能用于 **`el-tree-v2`**（虚拟树），普通 `el-tree` 的结构不同，不保证效果。
- `node/data/treeData` 三个 prop 都来自 `el-tree-v2` 插槽参数，不要自行构造。
- 连接线依赖 `index.scss`，通过 `index.ts` 顶部 `import "./index.scss"` 自动注入。
- 当前业务页面未引用，保留可用。
