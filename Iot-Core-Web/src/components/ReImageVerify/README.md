# ReImageVerify — 图形验证码

上级：[components](../README.md)

Canvas 绘制的 4 位数字图形验证码：随机字号/旋转/颜色 + 干扰线，点击图片刷新。通过 `v-model:code` 把识别码同步给表单，父级提交时用 `getImgCode()` 或绑定的 `code` 做校验。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | `useImageVerify` 绘制钩子 + 组件 SFC |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `ReImageVerify` 并 `export default` |

## 接口

| 名称 | 类型 | 说明 |
| --- | --- | --- |
| `code` | `v-model:code` | 当前验证码文本，双向绑定（`update:code`） |
| `getImgCode` | expose | 重新绘制并返回新的验证码文本 |

## 使用

```vue
<script setup lang="ts">
import { ref } from "vue";
import { ReImageVerify } from "@/components/ReImageVerify";

const code = ref("");
</script>

<template>
  <ReImageVerify v-model:code="code" />
</template>
```

## 注意

- 尺寸固定 120×40（`canvas` 写死，hooks 的 `width/height` 参数未被组件透出），需要其他尺寸请直接改 SFC 或改用 hooks。
- 验证码字符集是纯数字 `0-9`，不是字母数字混合。
- 点击 canvas 调用 `getImgCode()` 重绘；`props.code` 变化时 `setImgCode` 只改值不重绘，谨慎在外部倒灌。
- 当前登录页未使用（`views/login` 用的是 SSO/账号密码表单），保留可用。
