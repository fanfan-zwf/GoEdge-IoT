# src/assets — 静态资源

上级：[src](../README.md)

不参与逻辑的图片、SVG、字体图标资源。Vite 对 `?component` 后缀的 SVG 会编译成 Vue 组件，`?url` / 直接 import 则得到 URL。

## 子目录

| 目录 | 内容 | 文档 |
| --- | --- | --- |
| `iconfont/` | 本地 iconfont 字体图标（css / js / ttf / woff / json） | [iconfont](./iconfont/README.md) |
| `login/` | 登录页背景、插画、默认头像 | [login](./login/README.md) |
| `status/` | 403 / 404 / 500 状态页插画 | [status](./status/README.md) |
| `svg/` | 全局 SVG 图标（主题、全屏、返回顶部等） | [svg](./svg/README.md) |
| `table-bar/` | 表格工具栏图标（折叠/展开/刷新/设置/拖拽） | [table-bar](./table-bar/README.md) |

## 根文件

| 文件 | 说明 |
| --- | --- |
| `car.png` / `user.jpg` | 示例图片（框架自带，业务未强依赖） |

## 使用方式

```vue
<script setup lang="ts">
import BackTopIcon from "@/assets/svg/back_top.svg?component";
import bg from "@/assets/login/bg.png";
</script>

<template>
  <BackTopIcon />
  <img :src="bg" />
</template>
```

## 约定

- 新增图标优先放 `svg/` 并按语义命名；组件内一次性使用的图标可用 `~icons/xxx`（unplugin-icons）免落地文件。
- 图片超过 ~200KB 时考虑压缩或放 `public/`，避免打进 JS 包。
- `assets/` 里的文件都经过构建哈希，**不要**在运行时拼路径引用。
