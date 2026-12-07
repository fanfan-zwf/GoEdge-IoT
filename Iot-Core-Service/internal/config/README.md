# internal/config — 配置加载与日志初始化

上级：[internal](../README.md) ｜ 服务根目录：[Iot-Core-Service](../../README.md)

把 `configs/config.yaml` 解析成全局 `config.Config`，并在 `init()` 阶段拉起日志文件（按天滚动、过期清理）。同时提供可读容量类型 `ByteSize`，供 `RUSTFS.maxUploadSize` 使用。

## 文件

| 文件 | 行数 | 说明 |
| --- | ---: | --- |
| `config.go` | 222 | 定义 `Config_type`（APP / MYSQL / REDIS / LOG / API / USER_API / RUSTFS）；`init()` 读取配置、填充默认值（端口 8104、`USER_API.base_url` 等）、校验 `APP.version` 主次版本兼容 |
| `log.go` | 482 | 日志落地：按天滚动文件、`LOG.flags` 前缀、`LOG.cacheTTL` 天保留清理、并发安全的写锁 |
| `size.go` | 101 | `ByteSize` 自定义类型：支持 `"100MB"` / `"1.5GB"` / 纯字节数，统一 1024 进制 |

## 关键类型

| 类型 | 用途 |
| --- | --- |
| `Config` | 全局单例，`config.Config.MYSQL.Dsn` 这类方式访问 |
| `USER_API` | 用户服务内部接口：`BaseURL` / `InternalToken` / `Timeout`，供鉴权与日志上报使用 |
| `ByteSize` | 反序列化 YAML 容量字符串，内部转 `int64` 字节 |
| `API.header` | 一组 `{key, value}`，启动时逐个写入 CORS 响应头 |

## 注意

- 配置读取在包 `init()` 完成：**导入 config 包即加载配置**，路径固定为 `./configs/config.yaml`（相对进程工作目录）。
- 配置文件缺失 / YAML 语法错误 / 必填项为空都会 `log.Fatal`，进程直接退出，排查见 `logs/run-*.log`。
- 日志目录不存在会自动创建；`LOG.enable=false` 时只输出到标准输出。
- 修改 `ByteSize` 的解析口径会影响上传大小上限，前端展示的 `maxUploadSize` 取自后端返回值，不要在前端另写换算。
