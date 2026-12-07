# src/assets/table-bar — 表格工具栏图标

上级：[assets](../README.md)

`components/RePureTableBar` 右上角工具条使用的图标：列显隐、刷新、密度、拖拽排序等。由 `RePureTableBar/src/index.vue` 静态导入。

## 文件

| 文件 | 对应操作 |
| --- | --- |
| `collapse.svg` / `expand.svg` | 展开 / 收起工具条 |
| `refresh.svg` | 刷新表格 |
| `settings.svg` | 列设置（显隐 / 排序） |
| `drag.svg` | 拖拽手柄（列排序） |

## 使用

```vue
<script setup lang="ts">
import RefreshIcon from "@/assets/table-bar/refresh.svg?component";
</script>
```

## 注意

- 这些图标是 `RePureTableBar` 的内部依赖，业务页面不要直接引用；需要换图标改组件而不是改页面。
- 图标尺寸由组件内 CSS 控制（约 16px），文件本身不要写死宽高。
