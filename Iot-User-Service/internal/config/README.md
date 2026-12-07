# internal/config — 配置加载与日志初始化

上级：[internal](../README.md) ｜ 服务根目录：[Iot-User-Service](../../README.md)

把 `configs/config.yaml` 解析成全局 `config.Config`，并在 `init()` 阶段拉起日志文件（按天滚动、过期清理）。

## 文件

| 文件 | 行数 | 说明 |
| --- | ---: | --- |
| `config.go` | 182 | 定义 `Config_type`（APP / API / MYSQL / REDIS / LOG / RBAC / INTERNAL）；`init()` 读取配置、填充默认值（端口 8105、`RBAC.TTL` 30m）、校验 `APP.version` 主次版本兼容 |
| `log.go` | 482 | 日志落地：按天滚动文件、`LOG.flags` 前缀、`LOG.cacheTTL` 天保留清理、并发安全的写锁 |

## 关键类型

| 类型 | 用途 |
| --- | --- |
| `Config` | 全局单例，`config.Config.MYSQL.Dsn` 这类方式访问 |
| `RBAC.TTL` | RBAC 判定结果 Redis 缓存时长（`time.Duration`） |
| `INTERNAL.access_key` / `secret_key` | 内部调用方 AK/SK，Core 侧 `USER_API` 必须一致；SK 用于 HMAC 验签，任一为空则拒绝全部内部请求 |
| `INTERNAL.access_ttl` / `refresh_ttl` | 内部短/长令牌有效期（默认 15m / 168h） |
| `API.header` | 一组 `{key, value}`，启动时逐个写入 CORS 响应头（已预置 `F-User-accountToken` / `F-User-refreshToken` / HMAC 签名头） |

## 注意

- 配置读取在包 `init()` 完成：**导入 config 包即加载配置**，路径固定为 `./configs/config.yaml`（相对进程工作目录）。
- 配置文件缺失 / YAML 语法错误 / 版本不兼容都会 `log.Panic`，进程直接退出，排查见 `logs/run-*.log`。
- 日志目录不存在会自动创建；`LOG.enable=false` 时只输出到标准输出。
