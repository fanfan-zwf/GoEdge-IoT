# internal/handler — HTTP 接入层（Gin）

上级：[internal](../README.md) ｜ 服务根目录：[Iot-User-Service](../../README.md)

用户服务的全部 HTTP 接口都在本包：Gin 引擎与中间件、鉴权、RBAC、用户、操作日志、服务间内部接口。统一响应范式为 `ctx.Set("Response", []any{code, msg[, data]})`，由 `Response_Use` 中间件序列化成 `{Code,Msg,Data,Timestamp}`。

## 文件

| 文件 | 行数 | 职责 |
| --- | ---: | --- |
| `server.go` | 145 | `Web()` 建引擎、装 `allowAllCors` / `Response_Use` / `Auth_Middleware` / `Rbac_Middleware`；`WebShutdown()` 优雅停服；定义状态码常量（401 / 520 MySQL / 521 Redis / 522 正则）与 `guardGoroutine` |
| `router.go` | 28 | 路由总装配：依次注册 auth、user、rbac_admin、log、internal |
| `auth.go` | 391 | 登录 / 登出 / 刷新三条接口；`Auth_Middleware` 解析 `F-User-accountToken`、校验 Redis 会话与登录 IP、校验账号启用/未过期；`authExemptPath` 豁免登录/登出/刷新与 `/internal/` 前缀 |
| `user.go` | 252 | `user_account` 的 query/count/add/update/del；列表不返回密码哈希，编辑留空密码表示保持原值 |
| `rbac.go` | 126 | `Rbac_Middleware`：把请求路径映射为主题（`resourceTopic`）并调 `service/rbac`；拒绝 403、缺主体 401、校验故障 520 fail-closed；`rbacExemptPath` 豁免 `/internal/` 前缀与 Core 转发的媒体换票/下载路径 |
| `rbac_admin.go` | 396 | 角色 / 权限字典 CRUD，角色↔权限、主体↔角色、主体↔权限直授的读取与"集合替换"式设置 |
| `log.go` | 422 | 操作日志埋点（异步、失败不影响业务）与查询 / 计数 / 清理；`Type`+`Operate` 存可读文本，详情序列化进 `Content` |
| `internal.go` | 299 | 服务间内部接口（仅供 Core 等资源服务调用）：`auth/check` 验令牌 + IP + 自动 RBAC、`rbac/check` 显式判权、`log/add` 日志落库；`Internal_Middleware` 按路径分三通路——`/internal/token` 验 AK/SK 签名、`/internal/token/refresh` 验内部长令牌、其余验内部短令牌 |
| `internal_token.go` | 199 | AK/SK（HMAC-SHA256，±60s + nonce 防重放）换发内部长短令牌；长令牌续签轮换；令牌存 Redis `internal:*` 域（与用户会话 `auth:*` 隔离） |

## 接口分组（前缀 `/api/v1.0`）

| 分组 | 路径 | 鉴权 |
| --- | --- | --- |
| 鉴权 | `/auth/login`、`/auth/logout`、`/auth/refresh-token` | 按路径豁免鉴权与 RBAC |
| 用户 | `/config/user/{query,count,add,update,del}` | F-User-accountToken + RBAC |
| 权限管理 | `/config/rbac/{role,perm}/*`、`/config/rbac/subject/*` | F-User-accountToken + RBAC |
| 操作日志 | `/config/log/{query,count,del}` | F-User-accountToken + RBAC |
| 内部接口 | `/internal/{token,token/refresh,auth/check,rbac/check,log/add}` | 按路径分通路：换票用 AK/SK HMAC 签名，续签用 `F-User-refreshToken`，其余用 `F-User-accountToken`（均为 `internal:*` 域）；HTTP 状态恒 200，业务码在 `body.code` |

## 编码约定

1. **统一响应**：对外接口写业务结果用 `ctx.Set("Response", ...)`，不要 `ctx.JSON`；错误码沿用 417 入参 / 404 不存在 / 409 冲突 / 520 数据库。内部接口例外：直接 `ctx.JSON(200, {code,msg,data})`，不走 `Response_Use`。
2. **权限主题与路径同源**：`resourceTopic()` 去掉 `/api/v1.0` 前缀得到 `topic_key`，新增接口无需注册映射，但要在 `deploy/iot-user-server.sql` 补权限行。
3. **日志埋点**：写操作调用 `logOperate(ctx, type, operate, detail)`，`Content` 统一 JSON，不塞密码 / 令牌明文。
4. **分页**：`page`、`pageSize` 任一为 0 表示取全量（下拉候选用）。
5. **鉴权与 RBAC 中间件强制生效**：无超管旁路，`super_admin` 也走真实判定；中间件顺序必须是 Response → Auth → RBAC，RBAC 依赖鉴权写入的主体上下文。
6. **内部接口不进用户令牌链路**：`/internal/` 前缀在 `authExemptPath` / `rbacExemptPath` 里整体豁免，由 `Internal_Middleware` 单独校验内部令牌；新增内部接口必须落在该前缀下。

## 子目录

无。按业务拆成上表多个文件，一个文件对应一组路由。
