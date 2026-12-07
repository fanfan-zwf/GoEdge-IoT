# lay-tag/components — 标签页装饰组件

上级：[lay-tag](../README.md)

目前只有一个纯展示组件，供 `chrome` 风格页签做背景。

## 文件

| 文件 | props | 职责 |
| --- | --- | --- |
| `TagChrome.vue` | 无 | 内联 SVG：定义 `symbol#geometry-left`/`geometry-right` 两个 214×36 的弧形路径，左右各渲染 51% 宽度并用 `scale(-1,1)` 镜像，`fill="currentColor"` 由父级文字颜色决定；不含任何 JS 逻辑 |

## 使用

由 [`lay-tag/index.vue`](../index.vue) 在 `tagsStyle === "chrome"` 时作为标签背景层渲染，前景文字/关闭按钮叠在其上。

## 注意

- 尺寸 214×36 与 `index.scss` 中 chrome 标签高度强绑定，改高度需同时改 `viewBox` 与 CSS。
- 颜色完全继承 `currentColor`，不要在组件内写死 `fill`，否则暗色/工业皮肤下会突兀。
- 该组件无状态、无依赖，可安全复用到其他需要"浏览器页签"形状的位置。
