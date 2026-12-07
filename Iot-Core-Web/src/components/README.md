# src/components — 全局公共组件

上级：[src](../README.md)

以 `Re` 前缀命名的可复用组件，来源于 vue-pure-admin 组件库并按需裁剪。每个组件目录统一 `index.ts` 作为出口（导出组件 / 安装函数），实现放在 `src/` 下。`main.ts` 只全局注册了 `IconifyIconOffline` / `IconifyIconOnline` / `FontIcon` / `Auth` / `Perms`，其余按需局部引入。

## 组件目录

| 目录 | 作用 | 文档 |
| --- | --- | --- |
| `ReAnimateSelector/` | animate.css 动画选择器 | [ReAnimateSelector](./ReAnimateSelector/README.md) |
| `ReAuth/` | 路由 `meta.roles` 权限组件 `<Auth>` | [ReAuth](./ReAuth/README.md) |
| `ReBarcode/` | JsBarcode 条形码 | [ReBarcode](./ReBarcode/README.md) |
| `ReCol/` | 响应式 `el-col` 封装（各断点同宽） | [ReCol](./ReCol/README.md) |
| `ReCountTo/` | 数字滚动（normal / rebound 两种动效） | [ReCountTo](./ReCountTo/README.md) |
| `ReCropper/` | 头像裁剪（cropperjs） | [ReCropper](./ReCropper/README.md) |
| `ReCropperPreview/` | 裁剪结果预览 | [ReCropperPreview](./ReCropperPreview/README.md) |
| `ReDialog/` | 函数式弹窗（支持动态增删按钮、内容） | [ReDialog](./ReDialog/README.md) |
| `ReDrawer/` | 函数式抽屉 | [ReDrawer](./ReDrawer/README.md) |
| `ReFlicker/` | 圆点/方形闪烁状态指示 | [ReFlicker](./ReFlicker/README.md) |
| `ReFlop/` | 数字翻牌器 | [ReFlop](./ReFlop/README.md) |
| `ReFlowChart/` | LogicFlow 流程图画布封装 | [ReFlowChart](./ReFlowChart/README.md) |
| `ReIcon/` | Iconify 离线/在线图标与图标选择器 | [ReIcon](./ReIcon/README.md) |
| `ReImageVerify/` | Canvas 图形验证码 | [ReImageVerify](./ReImageVerify/README.md) |
| `ReMap/` | 高德地图封装 | [ReMap](./ReMap/README.md) |
| `RePerms/` | 权限码组件 `<Perms>` | [RePerms](./RePerms/README.md) |
| `RePointSelector/` | **业务组件**：采集器点位选择器 | [RePointSelector](./RePointSelector/README.md) |
| `RePureTableBar/` | 表格工具栏（列显隐 / 刷新 / 密度 / 全屏） | [RePureTableBar](./RePureTableBar/README.md) |
| `ReQrcode/` | 二维码生成 | [ReQrcode](./ReQrcode/README.md) |
| `ReSeamlessScroll/` | 无缝滚动列表 | [ReSeamlessScroll](./ReSeamlessScroll/README.md) |
| `ReSegmented/` | 分段控制器 | [ReSegmented](./ReSegmented/README.md) |
| `ReSelector/` | 通用弹层选择器（搜索 + 列表） | [ReSelector](./ReSelector/README.md) |
| `ReSplitPane/` | 可拖拽分割面板 | [ReSplitPane](./ReSplitPane/README.md) |
| `ReText/` | 文本省略 + Tippy 悬浮全文 | [ReText](./ReText/README.md) |
| `ReTreeLine/` | element-plus 树形连接线 | [ReTreeLine](./ReTreeLine/README.md) |
| `ReTypeit/` | 打字机效果 | [ReTypeit](./ReTypeit/README.md) |
| `ReVxeTableBar/` | vxe-table 版表格工具栏 | [ReVxeTableBar](./ReVxeTableBar/README.md) |

## 使用示例

```vue
<script setup lang="ts">
import { ReQrcode } from "@/components/ReQrcode";
import RePureTableBar from "@/components/RePureTableBar";
</script>

<template>
  <ReQrcode text="https://example.com" />
  <RePureTableBar :columns="columns" @refresh="load" />
</template>
```

## 约定

1. **出口统一**：每个目录 `index.ts` 用 `export * from "./src/xxx"` 或导出 `default`，业务只从目录导入。
2. **命名**：新通用组件沿用 `Re` 前缀；业务专用组件（如 `RePointSelector`）需在 README 标注清楚依赖的 API。
3. **样式**：组件内 `scoped`；需要覆盖 Element Plus 内部类时用 `:deep()`，颜色走 CSS 变量。
4. **副作用**：组件不允许在模块顶层发起请求；数据获取交给父组件或 hooks。
