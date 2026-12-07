# RePerms — 权限包装组件

上级：[components](../README.md)

组件版的 `v-perms`：把子节点包在 `<Perms value="...">` 里，无权限时整个 slot 不渲染。判定走 `@/utils/auth` 的 `hasPerms`，与后端 `topic_key` 同源，`value` 支持单个字符串或数组（数组需全部命中）。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 渲染函数实现 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 直接导出 `Perms`（**无** `withInstall`、无 `export default`） |

## 使用

```vue
<script setup lang="ts">
import { Perms } from "@/components/RePerms";
</script>

<template>
  <Perms value="config:scada:screen:add">
    <el-button>新建组态</el-button>
  </Perms>

  <Perms :value="['config:user:list', 'config:user:edit']">
    <el-button>编辑用户</el-button>
  </Perms>
</template>
```

## 注意

- `value` 为空时返回 `false`（`hasPerms` 首行 `if (!value) return false`），不要用它做"总是显示"的包装。
- 用户权限含通配 `*:*:*` 时全部放行；数组是 `isIncludeAllChildren` 语义（全部命中才算通过），不是"任一命中"。
- `Perms` 已在 `src/main.ts` 全局注册，模板里可直接写 `<Perms>`；`v-perms` 指令是完全等价的另一种写法。
- 与 [ReAuth](../ReAuth/README.md) 的区别：`ReAuth` 判角色（`meta.roles`），`Perms` 判按钮级权限点。
