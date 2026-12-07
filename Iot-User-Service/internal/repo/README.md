# internal/repo — 数据访问层

上级：[internal](../README.md) ｜ 服务根目录：[Iot-User-Service](../../README.md)

把"数据从哪来、怎么存"收敛在本层：MySQL 7 张表、Redis 令牌会话与权限缓存。repo 层不做权限判定、不组装响应体，只提供带类型的读写函数。

## 子目录

| 目录 | 职责 | 文档 |
| --- | --- | --- |
| `mysql/` | 连接池、7 张表 SQL、schema 只读比对 | [mysql](./mysql/README.md) |
| `redis/` | 登录令牌会话、账号令牌索引 | [redis](./redis/README.md) |

## 共同约定

1. **包级 init 建连**：`mysql` / `redis` 都在 `init()` 里按 `config.Config` 建立连接；导入即连接，失败会打日志。
2. **参数化 SQL**：所有值走占位符，表名 / 列名只由白名单常量映射，绝不拼接用户输入。
3. **错误上抛**：repo 只返回 `error` 与业务结构体，由 handler 翻译成 520 / 404 / 409 等状态码，不在这里写 HTTP。
4. **脱敏边界**：`user_account.pass_word` 只在登录查询中带出，用户列表与详情都不返回密码哈希。
5. **缓存一致性**：RBAC 判定缓存由 `service/rbac` 管理，纯 TTL 懒失效（不主动删）；本包只提供 Redis 连接。

## 连接与关闭

| 资源 | 建立 | 关闭 |
| --- | --- | --- |
| MySQL | `mysql.init()` 读 `MYSQL.dsn` | `mysql.Close()`（优雅退出时最后调用） |
| Redis | `redis.init()` 读 `REDIS.*`（db 6） | `redis.Close()` |
