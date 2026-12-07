# directives/auth — 角色权限指令

上级：[directives](../README.md)

`v-auth`：按**角色**控制元素显隐。判定走 [`router/utils.ts`](../../router/utils.ts) 的 `hasAuth`，逻辑与路由守卫一致——当前用户 `roles` 与传入角色有交集则保留元素，否则从 DOM 移除。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `export const auth: Directive`，`mounted` 阶段读 `binding.value` 调 `hasAuth` |

## 用法

```vue
<!-- 单个角色 -->
<el-button v-auth="'admin'">管理</el-button>

<!-- 角色数组：命中任一即可 -->
<el-button v-auth="['admin', 'common']">可见</el-button>
```

## 注意

- `value` 为空会直接 `throw new Error('[Directive: auth]: need auths! ...')`。
- 与 `ReAuth` 组件、`v-perms` 的区别：`v-auth` 判**角色**，`v-perms` 判**权限点（topic_key）**。本项目按钮级权限统一用 `v-perms`，`v-auth` 主要给布局/示例页使用。
- 元素是在 `mounted` 时物理移除的，权限变化后不会自动恢复。
