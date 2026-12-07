# ReIcon — 图标体系

上级：[components](../README.md)

统一图标入口，解决"离线 iconify / 在线 iconify / iconfont / SVG 字符串 / 图片 URL"多种来源的混用问题：

- **IconifyIconOffline**：`@iconify/vue/dist/offline`，图标数据打包进产物，内网可用。
- **IconifyIconOnline**：`@iconify/vue`，运行时按 `前缀:名称` 从 Iconify API 取图，外网才可用。
- **FontIcon**：iconfont.cn 三种引用模式（`font-class` / `unicode` / `symbol`）的封装。
- **IconSelect**：按图标集分页 + 搜索的图标选择器，`v-model` 绑定图标名（组态/菜单配置可用）。
- **useRenderIcon**：运行时判断 icon 形态并返回对应组件的函数。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 各图标组件实现与 `useRenderIcon` 钩子 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 命名导出 `IconifyIconOffline`、`IconifyIconOnline`、`IconSelect`、`FontIcon` |
| `data.ts` | `IconJson`：`ep:`/`ri:`/`fa-solid:` 三个图标集的离线清单，供 IconSelect 搜索分页 |

## 使用

```vue
<script setup lang="ts">
import { IconifyIconOffline, useRenderIcon } from "@/components/ReIcon";
import EpHomeFilled from "~icons/ep/home-filled";
</script>

<template>
  <IconifyIconOffline :icon="EpHomeFilled" />
  <component :is="useRenderIcon('ep:home-filled')" />
  <component :is="useRenderIcon('<svg viewBox=\"0 0 24 24\">…</svg>')" />
</template>
```

## 注意

- `IconifyIconOffline`、`IconifyIconOnline`、`FontIcon` 已在 `src/main.ts` 全局注册，模板里可直接用；`IconSelect` 未全局注册，需按需引入。
- 离线图标需要在 `src/layout/index.vue` 里加载 `offlineIcon.ts` 的清单（脚手架约定），新增离线图标要同步该文件。
- 在线图标在内网会请求失败，生产内网部署请统一走 `~icons/*` 或 iconfont。
- `data.ts` 只是选择器的候选清单，不代表已打包；真正可离线使用的图标以 `offlineIcon.ts` 注册的为准。
