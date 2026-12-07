# ReCropperPreview — 裁剪 + 预览封装

上级：[components](../README.md)

在 [ReCropper](../ReCropper/README.md) 之上加一个右侧 `el-popover`：左边裁剪，右边实时显示裁剪结果的缩略图与图像尺寸/文件大小。适合"上传头像后立即看效果"的表单场景。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 单个 SFC 实现 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `ReCropperPreview` 并 `export default` |

## 接口

| 名称 | 类型 | 说明 |
| --- | --- | --- |
| `imgSrc` | prop / string | 待裁剪图片地址，透传给内部 `ReCropper` 的 `src` |
| `cropper` | emit | 裁剪结果 `{ base64, blob, info }`，原样透传 |
| `hidePopover` | expose | 手动关闭预览气泡（例如提交成功后收起） |

## 使用

```vue
<script setup lang="ts">
import { ref } from "vue";
import { ReCropperPreview } from "@/components/ReCropperPreview";

const previewRef = ref();
function onCropper({ base64, blob, info }) {
  // blob 上传；base64 可即时回显
}
</script>

<template>
  <ReCropperPreview ref="previewRef" img-src="/avatar.png" @cropper="onCropper" />
</template>
```

## 注意

- 内部固定 `circled`（圆形裁剪），需要方形/自定义比例请直接用 `ReCropper`。
- 预览气泡宽度写死 `18vw`，容器需留有右侧空间，否则会溢出。
- `showPopover` 在 `@readied` 后才置 `true`，图片加载失败时预览区会一直 loading。
- 当前业务页面未引用（`views/account` 为空目录），保留作为后续"个人中心/头像"的现成方案。
