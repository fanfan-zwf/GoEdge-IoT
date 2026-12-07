# ReVxeTableBar — vxe-table 工具栏

上级：[components](../README.md)

[RePureTableBar](../RePureTableBar/README.md) 的 **vxe-table 版本**：同样的标题/按钮区、列显隐、拖拽排序、全屏、刷新，但表格 ref、列结构、树表开关都面向 `vxe-table`。二选一使用，不要与 `PureTableBar` 混用。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 渲染函数实现 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `VxeTableBar`（**无默认导出**） |

## Props

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `title` | string | `$t("tableBar.pureList")` | 左侧标题 |
| `vxeTableRef` | object | - | `vxe-table` 的 ref，用于展开/折叠与全屏 |
| `columns` | array | `[]` | vxe 列定义（含 `title/field/visible` 等） |
| `tree` | boolean | `false` | 是否树列表（决定是否显示展开/折叠按钮） |
| `isExpandAll` | boolean | `true` | 展开/折叠初始状态 |
| `tableKey` | string \| number | `"0"` | 列配置持久化 key，不同表格必须不同 |

## Emits / Slots

| 名称 | 说明 |
| --- | --- |
| `refresh` | 点击刷新 |
| `fullscreen` | 切换全屏 |
| `title` / `buttons` | 覆盖标题 / 标题右侧按钮 |
| `default` | 接收 `{ size, dynamicColumns, ... }` 并渲染 `vxe-table` |

## 使用

```vue
<script setup lang="ts">
import { VxeTableBar } from "@/components/ReVxeTableBar";
import { ref } from "vue";
const tableRef = ref();
</script>

<template>
  <VxeTableBar title="设备列表" :vxe-table-ref="tableRef" :columns="columns" @refresh="reload">
    <template #default="{ dynamicColumns }">
      <vxe-table ref="tableRef" :columns="dynamicColumns" :data="rows" />
    </template>
  </VxeTableBar>
</template>
```

## 注意

- 列显隐/排序逻辑与 `RePureTableBar` 基本一致，但列字段按 vxe 规范（`title`/`field`），传 Element 的 `label`/`prop` 会导致列配置面板异常。
- 与 `PureTableBar` 的 props 名不同：`vxeTableRef` 而不是 `tableRef`，且多一个 `tree` 开关。
- 依赖 `vxe-table`（`src/plugins/vxeTable.ts` 已注册），未安装时组件无法渲染。
- 当前业务页面未使用（列表均用 `PureTable`），保留可用。
