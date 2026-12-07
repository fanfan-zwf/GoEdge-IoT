# ReSegmented/src — 分段控制器实现

上级：[ReSegmented](../README.md)

渲染函数组件（非 SFC）：用 JSX 拼 `div.re-segmented > div.re-segmented-group > label.re-segmented-item`，高亮块是一个绝对定位的 `div.re-segmented-thumb`。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.tsx` | `defineComponent({ name: "ReSegmented", emits: ["change", "update:modelValue"] })`；宽度测量、`translateX` 计算、点击/键盘切换 |
| `type.ts` | `OptionsType`：`label/icon/iconAttrs/value/disabled/tip` |
| `index.css` | `.re-segmented*` 布局、选中态、禁用态、暗色变量 |

## 实现要点

- 图标统一走 `useRenderIcon(item.icon, item.iconAttrs)`，支持 iconify/iconfont/SVG 字符串。
- `label` 可以是函数，返回 VNode 时直接渲染，便于插入自定义节点。
- 选中值比较用 `item.value === props.modelValue`，类型要一致（`0` 与 `"0"` 不相等）。
- `width` 初始 0，`onMounted` 后按 `offsetWidth / options.length` 计算每项宽度，`translateX = width * index`。
- `tip` 用 `el-tooltip` 包裹单项，`disabled` 的项不响应点击。
- `block` 时容器 `width: 100%`，否则按内容宽度。
