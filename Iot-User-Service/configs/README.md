# configs — 运行配置

上级：[服务根目录](../README.md)

存放服务唯一的运行配置文件 `config.yaml`，由 `internal/config/config.go` 在包 `init` 阶段读取并解析为全局 `config.Config`。配置只在启动时加载一次，修改后需重启服务。

## 文件

| 文件 | 说明 |
| --- | --- |
| `config.yaml` | 七段配置：`APP` / `MYSQL` / `REDIS` / `LOG` / `API` / `RBAC` / `INTERNAL` |

## 配置段速查

| 段 | 关键字段 | 说明 |
| --- | --- | --- |
| `APP` | `version` `sn` `label` | 服务标识，`version` 主/次版本必须与程序内置版本一致 |
| `MYSQL` | `dsn` | 库名 `iot-user-server`，`parseTime=True&loc=Local` 必带 |
| `REDIS` | `ip` `post` `passwd` `database` | `database: 6`（与 Core 的 5、采集器的 2 隔离）；`post` 是历史拼写，指端口 |
| `LOG` | `enable` `path` `cacheTTL` `flags` | 日志目录 `./logs`，按天滚动，`cacheTTL`（天）控制保留 |
| `API` | `ip` `post` `header` | 监听 `0.0.0.0:8105`，`header` 即 CORS 允许头 |
| `RBAC` | `cache_ttl` | 判定结果 Redis 缓存 TTL（默认 30m，纯 TTL 懒失效） |
| `INTERNAL` | `access_key` `secret_key` `access_ttl` `refresh_ttl` `clients` | 服务间内部接口 AK/SK（Core 的 `USER_API` 必须一致）；SK 做 HMAC 验签，任一为空则拒绝全部内部请求；内部短/长令牌默认 15m / 168h；`clients` 为可选的多调用方列表（如 `ai-service`），按请求头 AK 命中对应 SK |

## 注意

- `config.yaml` 内含数据库口令，**不要外传或提交到公开仓库**；生产环境请替换默认值。
- `INTERNAL.access_key` / `secret_key` 是 Core 调用本服务的唯一凭据，生产环境必须改为强随机值，并与 Core 同步。
- `INTERNAL.clients` 留空时行为与旧版一致（只认单对 AK/SK）；新增调用方（如 `ai-service`）只需追加一条，`secret_key` 用 `openssl rand -hex 32` 生成并同步到调用方配置。
- 用户会话存 Redis db 6；Core 不再读取本 db（Core 的 Redis db 5 仅用于采集器令牌池）。
- 解析失败或文件缺失会直接导致进程启动失败，错误信息见 `logs/run-*.log`。
