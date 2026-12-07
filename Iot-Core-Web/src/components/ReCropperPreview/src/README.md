# ReCropperPreview/src — 预览封装实现

上级：[ReCropperPreview](../README.md)

单个 `<script setup lang="tsx">` SFC：组合 `ReCropper` 与 `el-popover`，把裁剪结果整理成缩略图 + 尺寸文案。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | `defineOptions({ name: "ReCropperPreview" })`；`onCropper` 保存 `base64/blob/info` 并 `emit("cropper")`；`defineExpose({ hidePopover })` |

## 实现要点

- `defineProps({ imgSrc: String })`，未做必填校验，父级需保证有值。
- 缩略图用 `el-image` + `preview-src-list`，点击可放大。
- 文件大小用 `@pureadmin/utils` 的 `formatBytes` 转换；像素尺寸取 `parseInt(info.width/height)`。
- 结构为 `el-popover(reference=18vw 容器) > ReCropper`，气泡内容为预览图 + 两行文案。
- `hidePopover` 通过模板 ref 调 `popoverRef.hide()`，供父组件在提交后主动收起。
