# src/assets/svg — 全局 SVG 图标

上级：[assets](../README.md)

布局与通用交互使用的小图标，全部以 `?component` 方式导入为 Vue 组件（可继承 `fill` / `currentColor`）。与 `assets/iconfont/`（字体图标）互补：这里的图标随组件打包、可改色、无字体加载闪烁。

## 文件

| 文件 | 用途 |
| --- | --- |
| `back.svg` / `back_top.svg` | 返回、回到顶部 |
| `calendar.svg` | 日期选择 |
| `dark.svg` / `day.svg` / `system.svg` | 主题切换（深色 / 浅色 / 跟随系统） |
| `enter_outlined.svg` / `exit_screen.svg` / `full_screen.svg` | 全屏进入 / 退出 |
| `globalization.svg` | 国际化语言切换 |
| `hot.svg` | 热门/推荐标记 |
| `keyboard_esc.svg` | ESC 键提示（搜索弹层） |
| `laptop.svg` | 设备端标识 |
| `service.svg` | 服务/客服入口 |
| `shop.svg` | 商店/应用入口 |
| `user_avatar.svg` | 默认头像 |

## 使用

```vue
<script setup lang="ts">
import BackTopIcon from "@/assets/svg/back_top.svg?component";
</script>
<template><BackTopIcon class="size-4" /></template>
```

## 约定

- 新增图标：单色、`viewBox` 规范、去掉 `width/height` 固定值，颜色用 `currentColor`。
- 只被某个页面用到的图标不要放这里，直接 `~icons/xxx` 引用 Iconify 即可。
