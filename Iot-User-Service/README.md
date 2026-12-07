# Iot-User-Service — 物联网平台用户与权限中心（Go）

上级：[GoEdge-IoT 平台根目录](../README.md) ｜ 调用方：[Iot-Core-Service](../Iot-Core-Service/README.md) / [Iot-AI-Service](../Iot-AI-Service/README.md) ｜ 前端：[Iot-Core-Web](../Iot-Core-Web/README.md)

用户服务从 Iot-Core-Service 拆分而来，是平台**身份与权限的唯一事实源**：登录 / 登出 / 刷新令牌（F-User-accountToken / F-User-refreshToken 会话）、登录用户管理、RBAC 权限（角色 / 权限字典 / 绑定）与操作日志。它不承载媒体、组态等业务；Core / AI 等资源服务通过 `/api/v1.0/internal/*` 内部接口完成请求级鉴权与日志落库，Core-Web 则直接调用本服务的 `/auth/*`、`/config/user/*`、`/config/rbac/*`、`/config/log/*` 完成登录与系统管理页面。

## 技术栈

| 项 | 说明 |
| --- | --- |
| 语言 / 模块 | Go 1.27，module 名 `user` |
| Web 框架 | Gin v1.11（统一 `Response_Use` 响应范式 `{Code,Msg,Data,Timestamp}`） |
| MySQL | go-sql-driver/mysql（库 `iot-user-server`，7 张表） |
| Redis | go-redis/v9（db 6，登录会话 + RBAC 判定缓存） |
| 密码 / 令牌 | bcrypt（密码哈希）、crypto/rand + base64url（令牌） |
| 监听端口 | HTTP 8105（见 `configs/config.yaml` 的 `API.post`） |

## 启动与部署

```bash
# 1) 初始化数据库（硬前提：程序只做只读表结构比对，不会建表）
mysql -u root -p < deploy/iot-user-server.sql

# 2) 编译并后台启动（自动编译 bin/user-service，写 PID、滚动运行日志）
./run.sh
./stop.sh   # 优雅停止

# 或者前台调试
make run
```

配置全部在 `configs/config.yaml`（APP / MYSQL / REDIS / LOG / API / RBAC / INTERNAL 七段），相对路径以服务根目录为基准，必须在根目录启动。

> 平台级启动顺序（User → Collector → Core → AI）、四个库的建库步骤与跨服务约束见 [平台架构与部署指南](../doce/平台架构与部署指南.md)。
> 首次启用 AI / 地图 / 萤石云时，还需执行 `deploy/migrate_*_perm.sql` 补权限字典，并清一次 RBAC 缓存（或等 `RBAC.cache_ttl`（默认 30m）过期）。清单见 [deploy](./deploy/README.md)。

## 内部接口（供 Core / AI 等资源服务调用）

| 接口 | 用途 |
| --- | --- |
| `POST /api/v1.0/internal/token` | AK/SK HMAC 签名换发内部长短令牌（access 15m / refresh 7d） |
| `POST /api/v1.0/internal/token/refresh` | 内部长令牌（`F-User-refreshToken` 头）换新短令牌，轮换长令牌 |
| `POST /api/v1.0/internal/auth/check` | 验访问令牌 + IP 一致性 + 自动 RBAC，返回 `user_id` / `access_key` |
| `POST /api/v1.0/internal/rbac/check` | 指定主体与资源主题的显式权限判定（媒体下载等特殊路由） |
| POST /api/v1.0/internal/log/add | 业务服务上报操作日志，落 `log_operate` |

> 除 **Core** 外，**AI 服务**同样以 `ai-service` 身份登记在 `INTERNAL.clients`，用于 `/internal/auth/check`、`/internal/rbac/check` 与 `/internal/token`。

换票入口用 AK/SK 签名（`X-AccessKey` / `X-Timestamp` / `X-Nonce` / `X-Signature`，签名原文 = timestamp + nonce + path + body，窗口 ±60s，nonce 防重放）；其余内部接口用内部短令牌（`F-User-accountToken`）。内部令牌存 Redis `internal:*` 域，与用户会话 `auth:*` 完全隔离、互不通用。`INTERNAL.access_key` / `secret_key` 为空时拒绝全部内部请求（fail-closed）。

多调用方：`INTERNAL.clients` 可按 AK 登记多个调用方（如 `core-service` / `ai-service`），验签时按请求头 AK 命中对应 SK，签发的内部令牌在 Redis 记录实际 AK 供续签沿用；`clients` 留空时只认单对 `access_key` / `secret_key`，与旧版行为一致。

内部接口 HTTP 状态恒 200，业务结果在 `body.code`（200 / 401 / 403 / 417 / 52x）；网络错误或非 200 响应由调用方按失败处理。

## 模块导航

| 目录 | 职责 | 文档 |
| --- | --- | --- |
| `cmd/server/` | 进程入口：启动 HTTP、注册优雅退出 | [cmd/server](./cmd/server/README.md) |
| `cmd/` | 可执行程序集合（当前仅 server） | [cmd](./cmd/README.md) |
| `configs/` | 运行配置 `config.yaml` | [configs](./configs/README.md) |
| `deploy/` | 建库建表 + 种子数据 SQL | [deploy](./deploy/README.md) |
| `internal/` | 业务代码总目录（config / handler / repo / service） | [internal](./internal/README.md) |
| `internal/config/` | YAML 解析、日志轮转 | [internal/config](./internal/config/README.md) |
| `internal/handler/` | Gin 路由、鉴权 / RBAC 中间件、内部接口、全部 HTTP 接口 | [internal/handler](./internal/handler/README.md) |
| `internal/repo/` | 数据访问层（MySQL / Redis） | [internal/repo](./internal/repo/README.md) |
| `internal/repo/mysql/` | 7 张表的 SQL、只读 schema 比对 | [internal/repo/mysql](./internal/repo/mysql/README.md) |
| `internal/repo/redis/` | 令牌会话与账号索引 | [internal/repo/redis](./internal/repo/redis/README.md) |
| `internal/service/rbac/` | RBAC 校验入口 + 判定结果 Redis 缓存 | [internal/service/rbac](./internal/service/rbac/README.md) |
| `pkg/` | 可复用基础库（无业务依赖） | [pkg](./pkg/README.md) |
| `pkg/rbac/` | 主题匹配、判定优先级、实例级授权纯函数 | [pkg/rbac](./pkg/rbac/README.md) |
| `pkg/security/` | 令牌生成、bcrypt 密码工具 | [pkg/security](./pkg/security/README.md) |
| `pkg/conv/` | 自定义 `Duration` 类型（"15m" 反序列化） | [pkg/conv](./pkg/conv/README.md) |

> `.gocache/`、`.gotmp/`、`logs/`、`bin/` 是本地缓存与产物，不提供文档。

## 关键设计约束

1. **表结构只读**：`internal/repo/mysql/schema.go` 启动时逐列比对，缺表 / 缺列 / 类型不符直接 panic，建表只能执行 `deploy/iot-user-server.sql`。
2. **RBAC 恒开启**：无超管旁路，`admin` 通过 `super_admin` 角色走真实判定；无权限一律 403，校验故障 fail-closed。
3. **内部接口 fail-closed**：内部令牌未配置或请求头不一致一律 401；Core 调不通用户服务时返回 520，绝不放行。
4. **唯一事实源**：`user_account` / RBAC 5 表 / `log_operate` 只存在于本服务库；Core 不再持有这些表，也不再直连本服务的 Redis。
5. **统一响应**：对外接口通过 `ctx.Set("Response", []any{code, msg[, data]})` 输出；内部接口直接 `ctx.JSON(200, {code,msg,data})`，不经过 `Response_Use`。
6. **默认账号**：初始化脚本创建 `admin / admin123` 并绑定 `super_admin`（拥有全部启用权限）；生产环境必须立即改密。

## 许可证

平台整体采用仓库根目录 [LICENSE](../LICENSE) 中的 **GNU AGPL-3.0**；第三方依赖许可见 [THIRD_PARTY_LICENSES.md](../THIRD_PARTY_LICENSES.md)。
