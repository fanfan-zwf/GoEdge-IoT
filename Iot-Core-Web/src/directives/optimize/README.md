# directives/optimize — 防抖/节流指令

上级：[directives](../README.md)

`v-optimize`：把事件监听包成防抖或节流的版本，避免在模板里反复写 `debounce`。默认 `debounce`（200ms），`v-optimize:throttle` 为节流（默认 1000ms）。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `export interface OptimizeOptions` + `export const optimize: Directive`，内部用 `@pureadmin/utils` 的 `debounce/throttle` 与 `useEventListener` |

## OptimizeOptions

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `event` | string | 事件名，如 `"click"`、`"input"`、`"scroll"` |
| `fn` | function | 事件处理函数 |
| `immediate` | boolean | 是否立即执行（仅防抖） |
| `timeout` | number | 延迟，防抖默认 200ms、节流默认 1000ms |
| `params` | array \| object | 透传给 `fn` 的参数；对象会被包成 `[object]` |

## 用法

```vue
<template>
  <el-input
    v-optimize="{ event: 'input', fn: onInput, timeout: 400 }"
    placeholder="输入即防抖搜索"
  />
  <button v-optimize:throttle="{ event: 'click', fn: submit, timeout: 800 }">提交</button>
</template>
```

## 注意

- `value.event` 与 `value.fn` 必填，缺失时指令不绑定任何监听（源码只判断不报错）。
- `params` 只接受数组或对象，其他类型会 `throw new Error("[Directive: optimize]: \`params\` must be an array or object")`。
- `binding.arg` 只认 `debounce`/`throttle`，写错会静默不绑定。
- 监听在 `mounted` 注册，卸载由 `useEventListener` 自动清理。
