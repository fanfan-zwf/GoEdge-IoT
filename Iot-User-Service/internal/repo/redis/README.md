# internal/repo/redis — 令牌会话

上级：[repo](../README.md) ｜ 服务根目录：[Iot-User-Service](../../../README.md)

两类用途：网页登录的 access/refresh 令牌会话、账号 → 令牌 key 索引。所有 key 都通过 `access_key` 组织，便于按账号整体登出。RBAC 判定缓存的读写由 `internal/service/rbac` 负责，本包只提供连接。

## 文件

| 文件 | 行数 | 职责 |
| --- | ---: | --- |
| `redis.go` | 80 | `Init_rdb(addr, passwd, database)` 建客户端、`Close()`、包级 `ctx`、`init()` 按 `REDIS.*` 自动连接 |
| `logic.go` | 162 | 令牌会话：`Auth_Access_Token_Add/Get/Del`、`Auth_Refresh_Token_Add/Get/Del`、`Auth_Account_Token_Logout`（按 access_key 清全部会话） |

## 数据结构

| 项 | 说明 |
| --- | --- |
| `Auth_Token_Info` | 令牌绑定信息：`User_Id`、`Access_Key`、IP、User-Agent、签发时间；JSON 存储 |
| 令牌索引 | `authTokenIndexAdd(accessKey, redisKey, ttl)` 维护"账号 → 令牌 key"集合（`auth:account_tokens:{accessKey}`），登出时按集合批量删 |
| RBAC 缓存 | 由 `internal/service/rbac` 写入，key 形如 `rbac:user:{userId}:{主题}`，本包只提供连接 |

## 会话语义

- 令牌以 JSON 保存，请求时校验 **IP 一致性**：不一致则当前账号全部会话退出（`Auth_Account_Token_Logout`）。
- access 与 refresh 分开存储、分别过期；刷新令牌只换新令牌，不改账号其他会话。
- 登出不区分 access/refresh，都会随账号索引一起清理。

## 注意

- `REDIS.database` 固定用 6，与 Core（db 5，采集器令牌池）等其它服务隔离。
- 本服务独立部署后，Core 不再直连本 Redis；请求级校验走 `internal/repo` 之外的 `/internal/auth/check`。
- 本包无主动过期扫描，全部依赖 Redis TTL；清理逻辑只发生在登出与账号级失效。
