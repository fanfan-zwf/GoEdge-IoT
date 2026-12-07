# ReTypeit/src — 打字机实现

上级：[ReTypeit](../README.md)

单个渲染函数组件，负责找到目标元素并把控制权交给 typeit。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.tsx` | `defineComponent({ name: "TypeIt" })`：`props.options`；`onMounted` 里 `querySelector(".type-it")` → `new TypeIt($typed, options).go()` → `expose({ typeIt })` |

## 实现要点

- 渲染结构固定为 `<div ref="typedItRef">{slots.default?.() ?? <span class="type-it" />}</div>`，默认插槽为空时自动补目标元素。
- 找不到 `.type-it` 时按浏览器语言抛中/英文错误（`getBrowserLanguage()`）。
- `typedItRef.value!` 用了非空断言，组件必须在挂载后才可用（SSR 场景需注意）。
- 没有监听 `options` 变化，也没有 `onUnmounted` 清理。
