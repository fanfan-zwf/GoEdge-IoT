# internal/repo/redis — Redis 连接

上级：[repo](../README.md) ｜ 服务根目录：[Iot-Core-Service](../../../README.md)

只提供 Redis 连接池（`REDIS.*`，db 5），供 `internal/repo/collector` 的采集器令牌池读写短/长令牌使用。

> 登录会话令牌与 RBAC 判定缓存已随用户服务迁到 `iot-user-server`（db 6）。Core 不再读写用户会话，`internal/handler` 里也没有任何 Redis 直连。

## 文件

| 文件 | 行数 | 职责 |
| --- | ---: | --- |
| `redis.go` | 80 | `Init_rdb(addr, passwd, database)` 建客户端、`Close()`、包级 `ctx`、`init()` 按 `REDIS.*` 自动连接 |

## 注意

- `REDIS.database` 固定用 5，与用户服务（db 6）物理隔离。
- 令牌池的 key 前缀由 `internal/repo/collector/tokenpool.go` 统一管理，不要在本包新增业务 key。
- 优雅退出时 `main.go` 会调用 `redis.Close()`，先于 `mysql.Close()`。
