# rbac — 权限管理页

上级：[views](../README.md) ｜ 路由：`/system/rbac`（`router/modules/system.ts`，`roles: ["*", "super_admin"]`）

RBAC 管理页面组，一个入口 + 三个懒加载 Tab：

| Tab | 组件 | 职责 |
| --- | --- | --- |
| 角色 | `role.vue` | 业务角色 CRUD + 给角色勾选权限 |
| 权限字典 | `perm.vue` | 权限点（topic_key）CRUD，定义 allow/deny |
| 授权绑定 | `grant.vue` | 选主体（用户账号）→ 直接绑定角色/权限 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 84 行。`defineOptions({ name: "SystemRbac" })`；`el-tabs` 三个 `el-tab-pane` 全部 `lazy`，切到才挂载；分别渲染 RoleManagement / PermDictionary / GrantBinding |
| `role.vue` | 315 行。角色表格（`role_type` 业务角色过滤 + keyword 搜索 + 分页 `count/query`）；新增/编辑/删除；"配置权限"抽屉用 transfer 勾选 `rolePerms.get/set` |
| `perm.vue` | 263 行。权限字典表格：`perm_code`、`topic_key`、`match_sort`、`effect`(1 allow / 0 deny)、`status`；新增/编辑/删除弹窗 |
| `grant.vue` | 168 行。左侧选用户账号（`userApi`），右侧两个 transfer：直接角色、直接权限；保存分别调 `subject:roles:set` / `subject:perms:set` |

## 权限码

| 位置 | 权限码 |
| --- | --- |
| `role.vue` | `config:rbac:role:add`、`update`、`del`、`perms:set` |
| `perm.vue` | `config:rbac:perm:add`、`update`、`del` |
| `grant.vue` | `config:rbac:subject:roles:set`、`config:rbac:subject:perms:set` |

按钮统一 `v-perms`，无权限时直接不渲染。

## 注意

- 页面本身靠路由 `roles: ["*", "super_admin"]` 把门，普通账号即使手输 URL 也进不来；后端接口还有独立鉴权，前端隐藏只是体验层。
- 角色操作都要带 `role_type`（业务角色区分），漏传后端会按默认类型处理，出现"改了不生效"。
- `effect = 0` 是显式拒绝（deny），优先级高于 allow，勾选时不要误当"未启用"。
- transfer 的 `key` 用权限 `id`，保存时提交 id 数组；不要混用 `perm_code`。
- `topic_key` 与前端 `v-perms` / `v-auth` 使用的字符串必须逐字一致，否者按钮永远不显示。
