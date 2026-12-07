# ReQrcode — 二维码组件

上级：[components](../README.md)

基于 `qrcode` 库的二维码渲染组件：支持 `canvas` / `img` 两种标签、中心 Logo 嵌套、过期遮罩与点击刷新，生成完成通过 `@done` 回传 DataURL（可直接下载或上传）。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 渲染函数实现与样式 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `ReQrcode` 并 `export default` |

## Props

| 属性 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `tag` | `"canvas" \| "img"` | `"canvas"` | 渲染方式；`img` 不支持 Logo 嵌套 |
| `text` | string \| Recordable[] | `null` | 二维码内容（数组会 `String()` 后编码） |
| `options` | `QRCodeRenderersOptions` | `{}` | qrcode 配置（纠错级别、颜色、边距等） |
| `width` | number | `200` | 边长（px），0 表示按内容自适应 |
| `logo` | string \| QrcodeLogo | `""` | Logo 地址或配置：`logoSize/bgColor/borderSize/crossOrigin/borderRadius/logoRadius` |
| `disabled` | boolean | `false` | 是否显示"已过期"遮罩 |
| `disabledText` | string | `""` | 遮罩提示文案 |

## Emits

| 事件 | 参数 | 说明 |
| --- | --- | --- |
| `done` | DataURL | 渲染完成 |
| `click` | - | 点击二维码 |
| `disabled-click` | - | 点击过期遮罩（用于刷新） |

## 使用

```vue
<script setup lang="ts">
import { ref } from "vue";
import { ReQrcode } from "@/components/ReQrcode";

const expired = ref(false);
const url = ref("");
</script>

<template>
  <ReQrcode
    :text="'https://iot.example.com/s/abc'"
    :width="240"
    :disabled="expired"
    disabled-text="二维码已过期，点击刷新"
    logo="/logo.png"
    @done="url = $event"
    @disabled-click="expired = false"
  />
</template>
```

## 注意

- 纠错级别默认按内容长度自动选择（`getErrorCorrectionLevel`），内容很少时用 H，避免 Logo 遮挡导致识别失败。
- `tag="img"` 时走 `toDataURL`，Logo 参数被忽略。
- Logo 跨域必须允许匿名访问，否则 canvas 被污染后 `toDataURL` 抛错。
- 内容为空时不渲染（`watch` 里 `if (!val) return`）。
- 当前业务页面未引用，保留可用（分享/设备绑定二维码可直接用）。
