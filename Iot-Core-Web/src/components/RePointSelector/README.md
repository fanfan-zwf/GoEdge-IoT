# RePointSelector — 采集器点位选择器（业务组件）

上级：[components](../README.md)

组态编辑器用的**业务组件**：弹出一个 820px 对话框，先选采集器，再通过左侧 `tag_tree` 懒加载路径树 + 关键字搜索挑点位，确认后把点位数组回传给调用方，由调用方写入画面 `binding.points` 元信息。

**它不经过 Core 的点位接口**——Core 没有 tagtree/point 路由。数据链路是：

```
选采集器 → collectorPool.collectors()（Core 代理列表）
        → collectorPool.listTagTree / listPointsUnderPath / searchPoints
        → 用 Core 代持的短令牌直连采集器 HTTP
```

令牌缓存、401 强制重取都在 [`utils/collectorPool.ts`](../../utils/collectorPool.ts)，本组件不接触 AK/SK。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 对话框实现 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `RePointSelector` 并 `export default` |

## Props

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `visible` | boolean | - | 对话框显示（配 `v-model:visible`） |
| `multiple` | boolean | `true` | 是否多选，画面点位库回填恒为多选 |
| `defaultCollectorId` | string | `""` | 打开时默认选中的采集器，一般传上一次选点用的采集器 |

## Emits

| 事件 | 参数 | 说明 |
| --- | --- | --- |
| `update:visible` | boolean | 关闭对话框 |
| `confirm` | `SelectedPoint[]` | 选中点位，字段见下表 |

```ts
interface SelectedPoint {
  tag: string;        // 采集器点位标识
  name: string;
  unit: string;
  dataType: string;   // 由采集器 Value_Type 码值映射为 Core 口径
  accessMode: string; // 由 RW_Cancel 映射为 Core 口径
  collectorId: string;
}
```

## 使用

```vue
<script setup lang="ts">
import { ref } from "vue";
import { RePointSelector } from "@/components/RePointSelector";

const visible = ref(false);
function onConfirm(points) {
  // 逐条并入编辑器本地点位元信息，保存时随 binding.points 落库
}
</script>

<template>
  <RePointSelector v-model:visible="visible" @confirm="onConfirm" />
</template>
```

## 注意

- 采集器列表为空时下拉禁用并提示"暂无采集器"，需先在采集器管理里登记。
- 左树是 `el-tree` 懒加载（`:load="loadNode"`），切换采集器会重建树（`:key="treeKey"`）。
- 搜索与树浏览互斥：输入关键字后走 `searchPoints`，清空后回到 `listPointsUnderPath`。
- `dataType/accessMode` 的码值映射与 `collectorPool.WRITE_VALUE_TYPES` 同源，改映射必须两边同步。
- 这是本目录中唯一有真实业务依赖的组件（`api/config` 的 `ScadaCollectorOption`、`collectorPool`）。
