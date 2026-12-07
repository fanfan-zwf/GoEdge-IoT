# ReCropper/src — 裁剪器实现

上级：[ReCropper](../README.md)

`index.tsx` 是完整实现：初始化 cropperjs、挂载工具栏与右键菜单、处理上传替换与下载。样式拆成 `circled.css`（圆形裁剪遮罩），图标集中在 `svg/`。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.tsx` | `defineComponent`（name `ReCropper`）：`useTippy` 建右键菜单、`cropperjs` 实例管理、`emit readied/cropper/error` |
| `circled.css` | `.re-circled` 圆形遮罩与裁剪框圆角样式 |

## 子目录

| 目录 | 说明 |
| --- | --- |
| [svg](./svg/README.md) | 14 个 svg 图标 + `index.ts` 汇总导出 |

## 实现要点

- `defaultOptions` 中默认 `aspectRatio: 1`（正方形），业务可通过 `options` prop 覆盖。
- 实时预览经 `debounce(realTimeCroppered, 80)` 节流，避免拖动时高频 emit。
- `useResizeObserver` 监听容器尺寸变化并 `cropper.resize()`。
- 图片跨域裁剪需业务传 `crossorigin="anonymous"`，否则 `getCroppedCanvas` 会因画布污染失败。
- 上传替换复用 `ElUpload`（`show-file-list=false`），选图后替换 `src` 并重建实例。
