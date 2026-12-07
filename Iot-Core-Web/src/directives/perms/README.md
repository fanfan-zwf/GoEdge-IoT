# directives/perms — 按钮权限指令

上级：[directives](../README.md)

`v-perms`：按**权限点**控制元素显隐，是项目里按钮级权限的标准写法。判定走 [`utils/auth.ts`](../../utils/auth.ts) 的 `hasPerms`，权限点与后端 `t_permission.topic_key` 同名（如 `config:scada:screen:add`）。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `export const perms: Directive`，`mounted` 时 `!hasPerms(value) && el.parentNode?.removeChild(el)` |

## 用法

```vue
<el-button v-perms="'config:scada:screen:add'">新建组态</el-button>
<el-button v-perms="['config:user:edit', 'config:user:reset']">批量操作</el-button>
```

## 注意

- `value` 为空会 `throw new Error('[Directive: perms]: need perms! ...')`。
- 数组语义是"**全部命中**"（`isIncludeAllChildren`），不是任一命中；需要"或"关系请拆成多个元素或自行计算。
- 超级权限 `*:*:*` 直接放行。
- 直接移除 DOM，不会随权限热更新恢复；登录/切号会重新挂载页面，因此无需额外处理。
- 与 `v-auth` 的分工：`v-perms` 判权限点，`v-auth` 判角色。改按钮权限请用 `v-perms`。
