# ReCropper/src/svg — 裁剪器图标集

上级：[ReCropper/src](../README.md) ｜ 组件根：[ReCropper](../../README.md)

存放裁剪器工具栏与右键菜单使用的矢量图标，全部通过 Vite 的 `?component` 语法导入为 Vue 组件，便于直接改色与缩放。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 汇总导出全部图标组件（`Reload`、`Upload`、`DownloadIcon`、`RotateLeft/Right`、`SearchPlus/Minus`、`ArrowH/V/Up/Down/Left/Right`、`ChangeIcon`） |
| `reload.svg` | 重置裁剪框 |
| `upload.svg` | 上传替换图片 |
| `download.svg` | 下载裁剪结果 |
| `rotate-left.svg` / `rotate-right.svg` | 旋转 |
| `search-plus.svg` / `search-minus.svg` | 放大 / 缩小 |
| `arrow-h.svg` / `arrow-v.svg` | 水平 / 垂直翻转 |
| `arrow-up/down/left/right.svg` | 微调裁剪框位置 |
| `change.svg` | 切换裁剪比例 |

## 约定

- 新增图标必须同步在 `index.ts` 中 `import X from "./x.svg?component"` 并加入 `export {}`，否则 [ReCropper/src/index.tsx](../index.tsx) 无法引用。
- 图标填充色统一用 `currentColor`，颜色由父级文本色控制。
- `?component` 依赖 `vite.config.ts` 中的 svg loader 配置，不要在 `.ts` 里用 `new URL(..., import.meta.url)` 方式绕开。
