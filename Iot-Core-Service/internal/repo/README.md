# internal/repo — 数据访问层

上级：[internal](../README.md) ｜ 服务根目录：[Iot-Core-Service](../../README.md)

把"数据从哪来、怎么存"收敛在本层：MySQL 5 张业务表、Redis 令牌池连接、RustFS 对象存储、采集器 HTTP 客户端。repo 层不做权限判定、不组装响应体，只提供带类型的读写函数。

## 子目录

| 目录 | 职责 | 文档 |
| --- | --- | --- |
| `mysql/` | 连接池、5 张业务表 SQL、schema 只读比对 | [mysql](./mysql/README.md) |
| `redis/` | Redis 连接（采集器令牌池共用） | [redis](./redis/README.md) |
| `rustfs/` | S3 兼容对象存储：列桶 / 预签名 / 删除 / 读写对象 | [rustfs](./rustfs/README.md) |
| `collector/` | 采集器实例内存快照、HMAC 签名客户端、令牌池与续签 | [collector](./collector/README.md) |

## 共同约定

1. **包级 init 建连**：`mysql` / `redis` / `rustfs` 都在 `init()` 里按 `config.Config` 建立连接；导入即连接，失败会打日志（RustFS 只记 `initErr`，不 panic）。
2. **参数化 SQL**：所有值走占位符，表名 / 列名只由白名单常量映射，绝不拼接用户输入。
3. **错误上抛**：repo 只返回 `error` 与业务结构体，由 handler 翻译成 520 / 404 / 409 等状态码，不在这里写 HTTP。
4. **脱敏边界**：`t_collector.secret_key` 只有 `Collector_Get` / `Collector_LoadEnabled` 会带出，管理列表 SQL 不 select。
5. **缓存一致性**：`collector` 的内存快照在增删改后由 handler 显式调 `Reload()`；RBAC 判定缓存已随用户服务迁走，本层不再涉及。

## 连接与关闭

| 资源 | 建立 | 关闭 |
| --- | --- | --- |
| MySQL | `mysql.init()` 读 `MYSQL.dsn` | `mysql.Close()`（优雅退出时最后调用） |
| Redis | `redis.init()` 读 `REDIS.*` | `redis.Close()` |
| RustFS | `rustfs.init()`（`RUSTFS.enable=false` 时跳过） | 无需显式关闭（minio-go 无连接池常驻） |
