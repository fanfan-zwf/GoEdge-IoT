# ReSelector/src — 区间选择器实现

上级：[ReSelector](../README.md)

单个渲染函数组件，用 `<table><tr><td>` 布局刻度；选中态通过 CSS 类切换（`stay`、`hs-on`、`hs-off`、`hs-range`、`both-left-sides`、`both-right-sides`）。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.tsx` | `defineComponent({ name: "ReSelector", emits: ["selectedVal"] })`；`selectValue` 两次点击成区间，`setCurrentValue/resetCurrentValue` 做悬停预览，`echoView` 回显 |
| `index.css` | `.hs-select__item*` 刻度样式 + 区间高亮/圆角/禁用态 |

## 实现要点

- `selectedList` 收集点击项，长度到 2 时按 `selectedDirection`（默认 `right`）排序后 `emit("selectedVal")`。
- `echoView(item)` 校验长度必须为 2，排序后逐格 `addClass(..., "hs-range")`。
- 通过 `getCurrentInstance().refs["hsdiv{HsKey}{index}"]` / `hstd...` 取 DOM，模板 ref 是动态字符串。
- `classes` 按 `value` 阈值给刻度分级着色（`computed`）。
- 所有 DOM 查询是**全局** `document.querySelector`，多实例隔离只靠 `HsKey` 前缀。
