# ReText — 省略文本 + 悬浮提示

上级：[components](../README.md)

对 `el-text` 的增强：单行/多行省略（`truncated` / `lineClamp`），并且**只在文本真的被截断时**才启用 `vue-tippy` 悬浮提示，避免每行文字都弹气泡。侧边栏菜单、表格单元格的紧凑展示用它。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 单个 SFC 实现 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `ReText` 并 `export default` |

## Props

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `lineClamp` | string \| number | - | 多行省略行数；不传则单行省略（`truncated`） |
| `tippyProps` | `TippyOptions` | `{}` | 透传给 tippy 的配置（placement、delay 等） |
| 其余 attrs | - | - | 全部 `v-bind` 到 `el-text` |

## Slots

| 插槽 | 说明 |
| --- | --- |
| `default` | 展示文本 |
| `content` | 悬浮提示内容，缺省时用 `default` |

## 使用

```vue
<script setup lang="ts">
import { ReText } from "@/components/ReText";
</script>

<template>
  <ReText :line-clamp="2" :tippy-props="{ placement: 'top' }" style="max-width: 160px">
    很长的设备名称，超出两行后省略，悬浮可看全文
  </ReText>
</template>
```

## 注意

- 这是当前目录中**唯一被业务实际使用**的组件：[`layout/components/lay-sidebar/components/SidebarItem.vue`](../../layout/components/lay-sidebar/components/SidebarItem.vue) 用它做菜单标题省略与悬浮提示。
- 判定逻辑：单行看 `scrollWidth > clientWidth`，多行看 `scrollHeight > clientHeight`；因此父容器必须有确定的宽度/高度约束，否则永远不省略、也不弹提示。
- tippy 在 `onMounted` 时创建，`mouseover.self` 时再决定 `enable/disable`。
- 提示内容用 `h(slots.content || slots.default)`，插槽里有复杂组件时会整块渲染进气泡，注意性能。
