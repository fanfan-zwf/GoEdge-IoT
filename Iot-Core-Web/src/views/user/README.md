# user — 登录账号管理

上级：[views](../README.md)

路由 `/system/user`（`name: "SystemUser"`），管理 `user_account` 表：账号、密码、启停、过期时间与两种令牌 TTL。对应后端 `/config/user/*`（[`api/config.ts`](../../api/config.ts) 的 `userApi`）。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 单文件 CRUD 页：工具栏（关键字、刷新、新增）+ 表格（Id / Access_Key / 启用 / 过期 / Access_TTL / Refresh_TTL / 操作）+ 分页 + 新增/编辑弹窗 |

## 行为

| 项 | 说明 |
| --- | --- |
| 取数 | `userApi.query({ page: 0, pageSize: 0 })` 一次取全量，前端用 `filteredRows` 按 `Access_Key` 过滤、`pagedRows` 本地分页（10/20/50/100） |
| 新增 | `userApi.add({ access_key, password, enable, expire_at, access_token_ttl, refresh_token_ttl })`；`Access_Key` 提交后不可改 |
| 编辑 | `userApi.update({ id, ... })`；密码留空表示不修改（弹窗内 `Password` 非必填） |
| 删除 | `userApi.del([row.Id])`，`ElMessageBox` 二次确认 |
| 时间 | `Expire_At` 用 `el-date-picker` 的 `YYYY-MM-DDTHH:mm:ss`；零值显示"永不过期"（`isZeroTime`） |
| TTL | 默认 `15m0s` / `168h0m0s`，直接以 Go `time.Duration` 字符串提交，前端不做单位换算 |

## 注意

- 页面**没有** `v-perms` 按钮级权限：菜单可见性由路由控制，写操作最终由后端 API 鉴权。若需要细化到按钮，补 `config:user:add/update/del` 权限码（需同步后端权限表）。
- 列表接口返回的是全量，账号量大时应改成服务端分页（`pageSize` 传实际值并接 `userApi.count`）。
- `password` 只在新增/修改时提交，接口不回传明文；编辑回显不含密码属于正常。
- 删除当前登录账号会导致后续请求 401，需重新登录；后端会拒绝删除最后一个可用账号（以实际实现为准）。
