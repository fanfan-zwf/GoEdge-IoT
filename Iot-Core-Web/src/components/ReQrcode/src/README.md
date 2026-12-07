# ReQrcode/src — 二维码实现

上级：[ReQrcode](../README.md)

渲染函数组件 + 一份遮罩样式。没有 SFC，模板全部用 JSX 构建。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.tsx` | `defineComponent({ name: "ReQrcode", props, emits: ["done", "click", "disabled-click"] })`：`toCanvas` / `toDataURL`、Logo 合成、过期遮罩 |
| `index.scss` | `.qrcode--disabled` 白色半透明遮罩与居中提示 |

## 实现要点

- `watch(renderText, initQrcode, { deep: true, immediate: true })`：`text` 变化即重绘。
- canvas 模式下 `options.scale = (width / 原始宽度) * 4`，宽度为 0 时交给库自适应。
- Logo 合成走 `createLogoCode(canvasRef)`：默认 `logoSize=0.15`、`borderSize=0.05`、`borderRadius=8`、`bgColor=#ffffff`、`crossOrigin=anonymous`。
- 无 Logo 时 `emit("done", canvasRef.toDataURL())`；有 Logo 时 `emit` 合成后的 URL。
- 渲染中 `loading=true`，完成后置 false（loading 仅内部使用，未暴露）。
- `disabled` 时显示插槽/遮罩文案，点击遮罩触发 `disabled-click`，由父级决定是否重置。
