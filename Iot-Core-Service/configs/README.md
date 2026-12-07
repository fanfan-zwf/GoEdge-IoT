# configs — 运行配置

上级：[服务根目录](../README.md)

存放服务唯一的运行配置文件 `config.yaml`，由 `internal/config/config.go` 在包 `init` 阶段读取并解析为全局 `config.Config`。配置只在启动时加载一次，修改后需重启服务。

## 文件

| 文件 | 说明 |
| --- | --- |
| `config.yaml` | 七段配置：`APP` / `MYSQL` / `REDIS` / `LOG` / `API` / `USER_API` / `RUSTFS` |

## 配置段速查

| 段 | 关键字段 | 说明 |
| --- | --- | --- |
| `APP` | `version` `sn` `label` | 服务标识 |
| `MYSQL` | `dsn` | 库名 `iot-core-server`，`parseTime=True&loc=Local` 必带 |
| `REDIS` | `ip` `post` `passwd` `database` | `database: 5`（仅采集器令牌池）；`post` 是历史拼写，指端口 |
| `LOG` | `enable` `path` `cacheTTL` `flags` | 日志目录 `./logs`，按天滚动，`cacheTTL`（天）控制保留 |
| `API` | `ip` `post` `header` | 监听 `0.0.0.0:8104`，`header` 即 CORS 允许头 |
| `USER_API` | `base_url` `access_key` `secret_key` `timeout` | 用户服务内部接口（默认 `http://127.0.0.1:8105`）；只存 AK/SK（与用户服务 `INTERNAL` 一致），运行时用 HMAC 签名换内部长短令牌；`timeout` 默认 5s |
| `RUSTFS` | `enable` `endpoint` `publicEndpoint` `bucket` `prefix` `presignTTL` `maxUploadSize` | 媒体 / 组态对象存储；`publicEndpoint` 必须浏览器可达，`prefix` 是对象 key 的安全边界 |

## 注意

- `config.yaml` 内含数据库口令、用户服务内部令牌与 RustFS 的 AK/SK，**不要外传或提交到公开仓库**；生产环境请替换默认值。
- RBAC 配置段已随用户服务迁走（权限判定在用户服务内完成），Core 只需保证 `USER_API` 可达。
- 采集器实例已不在本文件配置（旧 `COLLECTORS` 段废弃），改由 `t_collector` 表 + 前端"采集服务"页面维护。
- 解析失败或文件缺失会直接导致进程启动失败，错误信息见 `logs/run-*.log`。
