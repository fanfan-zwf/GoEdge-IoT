# ReSeamlessScroll — 无缝滚动

上级：[components](../README.md)

列表无缝滚动容器：内容超出可视区时自动向上/下/左/右循环滚动，支持鼠标悬停暂停、单步停顿、移动端触摸、左右切换按钮。大屏看板里的告警列表、实时数据流常用。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | SFC 实现 + requestAnimationFrame 兼容工具 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `ReSeamlessScroll` 并 `export default` |

## 接口

| 名称 | 类型 | 说明 |
| --- | --- | --- |
| `data` | prop / array | 数据源，仅用于判断 `limitMoveNum` 与触发重算，渲染仍走默认插槽 |
| `classOption` | prop / object | 滚动配置，覆盖内部 `defaultOption` |
| `scrollEnd` | emit | 滚动到末端触发 |

### classOption 常用字段（默认值）

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `step` | `1` | 每帧位移步长 |
| `limitMoveNum` | `5` | 数据量达到该值才启动滚动 |
| `hoverStop` | `true` | 鼠标悬停暂停 |
| `direction` | `"top"` | `top` / `bottom` / `left` / `right` |
| `openTouch` | `true` | 开启移动端触摸滚动 |
| `singleHeight` / `singleWidth` | `0` | 单条高度/宽度，非 0 时改为单步滚动并关闭 hoverStop |
| `waitTime` | `1000` | 单步停顿时长（ms） |
| `autoPlay` | `true` | 自动播放 |
| `navigation` | `false` | 显示左右/上下切换按钮 |
| `switchDelay` | `400` | 切换一次滚动的动画时长 |
| `isSingleRemUnit` | `false` | 单条尺寸是否按 rem 换算 |

## 使用

```vue
<script setup lang="ts">
import { ReSeamlessScroll } from "@/components/ReSeamlessScroll";
const list = ref(Array.from({ length: 20 }, (_, i) => `告警 ${i + 1}`));
</script>

<template>
  <ReSeamlessScroll :data="list" :class-option="{ direction: 'top', singleHeight: 40 }" style="height: 240px">
    <div v-for="item in list" :key="item" class="h-10">{{ item }}</div>
  </ReSeamlessScroll>
</template>
```

## 注意

- 组件会复制一份插槽内容实现首尾衔接，**列表 key 必须唯一**，否则动画会跳。
- 容器必须有确定高度（纵向）或宽度（横向），否则 `height/width` 计算为 0 不会滚动。
- 尺寸变化通过 `useResizeObserver` + `useDebounceFn` 重算，父容器动画展开时可能需手动触发一次 `resize`。
- 当前业务页面未引用，保留备用。
