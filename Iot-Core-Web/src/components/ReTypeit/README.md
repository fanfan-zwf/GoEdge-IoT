# ReTypeit — 打字机效果

上级：[components](../README.md)

基于 `typeit` 的打字机组件：在默认插槽里放一个 `class="type-it"` 的元素（不传时组件自动补一个空 `<span>`），挂载后 `new TypeIt($el, options).go()` 逐字输出。适合登录页标语、大屏欢迎语。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 渲染函数实现 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 命名导出 `TypeIt` 与类型 `TypeItOptions`，同时 `export default` |

## Props

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `options` | `TypeItOptions` | `{}` | 透传给 typeit 的配置（`strings`、`speed`、`loop` 等，见 typeitjs.com 文档） |

## Expose

| 名称 | 说明 |
| --- | --- |
| `typeIt` | typeit 实例，可调 `reset()`、`destroy()` 等方法 |

## 使用

```vue
<script setup lang="ts">
import { TypeIt } from "@/components/ReTypeit";
</script>

<template>
  <TypeIt :options="{ strings: ['工业物联网平台', '设备一点接入'], speed: 80, loop: true }" />
</template>
```

## 注意

- **插槽里必须恰好有一个 `.type-it` 元素**，否则组件会 `throw TypeError`（中英文两套报错文案）。
- `onMounted` 后立即 `.go()`，没有提供自动销毁逻辑，路由离开时 typeit 的定时器由实例自身结束；长循环动画建议在 `unmount` 前手动 `typeIt.destroy()`。
- `options` 只在挂载时读取一次，运行期修改不会重新初始化。
- 当前业务页面未引用（登录页未使用打字机效果），保留可用。
