# RePureTableBar — 表格工具栏

上级：[components](../README.md)

配合 `@pureadmin/table` 的 `PureTable` 使用：左侧标题 + 右侧按钮区，提供刷新、全屏、列显隐/拖拽排序/固定列、展开折叠（树表）等能力。默认插槽把配置好的 `columns`、`tableRef` 等回传给表格。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 渲染函数实现 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `PureTableBar` 并 `export default` |

## 接口

### Props

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `title` | string | `$t("tableBar.pureList")` | 左侧标题（会走 `transformI18n`） |
| `tableRef` | object | - | 表格 ref，树形表用它做展开/折叠 |
| `columns` | `TableColumnList` | `[]` | 需要展示/可配置的列定义 |
| `isExpandAll` | boolean | `true` | 展开/折叠初始状态 |
| `tableKey` | string \| number | `"0"` | 列配置缓存 key，不同表格要用不同值 |

### Emits

| 事件 | 说明 |
| --- | --- |
| `refresh` | 点击刷新按钮 |
| `fullscreen` | 切换全屏 |

### Slots

| 插槽 | 说明 |
| --- | --- |
| `title` | 覆盖左侧标题 |
| `buttons` | 标题右侧自定义按钮 |
| `default` | 接收 `{ ...barProps }` 并渲染 `PureTable` |

## 使用

```vue
<script setup lang="ts">
import { PureTableBar } from "@/components/RePureTableBar";
import { ref } from "vue";
const tableRef = ref();
</script>

<template>
  <PureTableBar title="点位列表" :columns="columns" :table-ref="tableRef" @refresh="onSearch">
    <template #buttons>
      <el-button type="primary">新增</el-button>
    </template>
    <template #default="{ size, dynamicColumns }">
      <PureTable ref="tableRef" :size="size" :columns="dynamicColumns" :data="data" />
    </template>
  </PureTableBar>
</template>
```

## 注意

- 列显隐/拖拽排序用 `sortablejs`，排序结果按 `tableKey` 持久化；不同表格必须传不同 `tableKey`，否则配置互相覆盖。
- 全屏使用 `document.documentElement.requestFullscreen`，图标来自 `re-icon` 的 `ri:fullscreen-*`。
- 拖拽/展开/刷新/设置图标来自 [`src/assets/table-bar`](../../assets/table-bar/README.md)。
- 当前业务页面未使用（各列表页直接用 `PureTable`），保留可用。
