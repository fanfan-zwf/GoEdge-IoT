# ReCropper — 图片裁剪组件

上级：[components](../README.md)

基于 `cropperjs@1.7` 的图片裁剪器：在图片上叠加裁剪框，右上/右下角常驻工具栏（缩放、旋转、翻转、重置、上传替换、下载），右键唤出功能菜单，支持圆形遮罩与实时裁剪预览。用户头像、登录页插图等需要裁图的场景可直接复用。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 组件实现与样式 |
| [src/svg](./src/svg/README.md) | 工具栏/菜单用到的 SVG 图标（`?component` 方式引入） |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `ReCropper` 并 `export default` |

## Props

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `src` | string | **必填** | 待裁剪图片地址 |
| `alt` | string | - | 图片 alt |
| `circled` | boolean | `false` | 是否圆形裁剪（加 `.re-circled` 遮罩） |
| `isClose` | boolean | `true` | 点击裁剪区是否关闭右键菜单 |
| `realTimePreview` | boolean | `true` | 是否实时 `@cropper` 输出预览（内部 80ms 防抖） |
| `height` | string \| number | `"360px"` | 容器高度 |
| `crossorigin` | string | `undefined` | 透传给 `<img crossorigin>` |
| `imageStyle` | CSSProperties | `{}` | 图片额外样式 |
| `options` | `Cropper.Options` | `{}` | 覆盖/合并 cropperjs 默认配置 |

## Emits

| 事件 | 参数 | 说明 |
| --- | --- | --- |
| `readied` | `cropper` 实例 | cropperjs 初始化完成（延迟 400ms 派发） |
| `cropper` | `{ base64, blob, info }` | 裁剪结果；`info` 含 `width/height/size` 等 |
| `error` | - | 图片加载/初始化失败 |

## 使用

```vue
<script setup lang="ts">
import { ReCropper } from "@/components/ReCropper";
function onCropper({ base64, blob, info }) {
  // 上传 blob 或把 base64 回填到表单
}
</script>

<template>
  <ReCropper src="/avatar.png" circled height="300px" @cropper="onCropper" />
</template>
```

## 注意

- 依赖 `cropperjs`（package.json 已含），其样式由组件内部按需引入，业务侧无需再引 CSS。
- 工具栏图标通过 `vite-svg-loader` 的 `?component` 导入，新增图标需同步 `src/svg/index.ts`。
- 内部使用 `@/directives/longpress` 与 `vue-tippy`（长按/悬浮提示），自定义菜单时注意指令已在组件内局部注册。
- 下载走 `@pureadmin/utils` 的 `downloadByBase64`。
- 当前业务页面未直接引用本组件，[ReCropperPreview](../ReCropperPreview/README.md) 是它的开箱即用封装。
