# Iot-Core-Service — 物联网平台资源服务（Go）

上级：[GoEdge-IoT 平台根目录](../README.md) ｜ 配套前端：[Iot-Core-Web](../Iot-Core-Web/README.md) ｜ 身份中心：[Iot-User-Service](../Iot-User-Service/README.md) ｜ AI：[Iot-AI-Service](../Iot-AI-Service/README.md) ｜ 采集：[Iot-Collector-Service](../Iot-Collector-Service/README.md)

资源服务负责平台里"**资源**"与"**画面**"两件事：

- **媒体资源**：RustFS 对象存储（S3 兼容）的桶浏览、预签名直传 / 直读、目录树、批量删除与索引同步；
- **组态画面**：工程 / 画面与版本、2D SVG 运行、3D 场景、天地图地图与覆盖物；
- **采集器实例**：实例 AK/SK 的增删改查、连通性测试与**令牌代理**（Core 代持采集器凭据，浏览器只拿短令牌）；
- **萤石云视频**：账号凭证、设备 / 通道树、播放参数与云台代理。

用户认证、登录账号、RBAC 与操作日志已拆到 [Iot-User-Service](../Iot-User-Service/README.md)。Core 在每个受保护请求上调用其 `/api/v1.0/internal/*` 接口完成令牌校验、RBAC 判定与日志落库；**不采集现场数据**——实时值由浏览器持 Core 换发的短令牌直连 Iot-Collector-Service 读写。

## 技术栈

| 项 | 说明 |
| --- | --- |
| 语言 / 模块 | Go 1.27，module 名 `core` |
| Web 框架 | Gin v1.11（统一 `Response_Use` 响应范式 `{Code,Msg,Data,Timestamp}`） |
| MySQL | go-sql-driver/mysql（库 `iot-core-server`，11 张表） |
| Redis | go-redis/v9（db 5，仅采集器令牌池；登录会话与 RBAC 缓存归用户服务） |
| 用户服务调用 | HTTP 内部接口（`USER_API.base_url`，默认 `http://127.0.0.1:8105`） |
| 对象存储 | minio-go/v7 接入 RustFS（S3 兼容，只承载媒体文件；组态内容直接存 MySQL） |
| 地图 | 天地图浏览器 JS API 4.0（tk 由 `/config/scada/map/token` 下发） |
| 视频 | 萤石云开放平台（appSecret AES-256-GCM 加密存库） |
| 监听端口 | HTTP 8104（见 `configs/config.yaml` 的 `API.post`） |

## 启动与部署

> 平台级启动顺序（User → Collector → Core → AI）、四个库的建库步骤与跨服务约束见 [平台架构与部署指南](../doce/平台架构与部署指南.md)。

```bash
# 1) 先部署用户服务（Core 的鉴权与日志依赖它）
#    cd ../Iot-User-Service && mysql -u root -p < deploy/iot-user-server.sql && ./run.sh

# 2) 初始化数据库（硬前提：程序只做只读表结构比对，不会建表）
mysql -u root -p < deploy/iot-core-server.sql

# 3) 存量库按需执行迁移
mysql -u root -p iot-core-server < deploy/migrate_t_collector.sql
mysql -u root -p iot-core-server < deploy/migrate_ezviz.sql
mysql -u root -p iot-core-server < deploy/migrate_log_pending.sql
mysql -u root -p iot-core-server < deploy/migrate_scada_3d.sql
mysql -u root -p iot-core-server < deploy/migrate_map_scene.sql

# 4) 编译并后台启动（自动编译 bin/core-service，写 PID、滚动运行日志）
./run.sh
./stop.sh   # 优雅停止

# 或者前台调试
make run
```

配置全部在 `configs/config.yaml`（**9 段**：`APP` / `MYSQL` / `REDIS` / `LOG` / `API` / `USER_API` / `RUSTFS` / `TIANDITU` / `EZVIZ`），相对路径以服务根目录为基准，必须在根目录启动。

`USER_API.access_key` / `secret_key` 必须与用户服务 `INTERNAL.clients`（`core-service`）一致；只存 AK/SK，不存任何静态共享令牌。令牌头使用连字符（`-`），经 nginx 反向代理无需开启 `underscores_in_headers`。

## 与用户服务的边界

| 能力 | 归属 |
| --- | --- |
| 登录 / 登出 / 刷新令牌、登录用户 CRUD、RBAC 角色 / 权限 / 绑定、操作日志查询与清理 | Iot-User-Service（库 `iot-user-server`，Redis db 6） |
| 请求级鉴权、权限判定、日志写入 | Core 调用户服务 `/internal/auth/check`、`/internal/rbac/check`、`/internal/log/add` |
| 媒体文件、组态画面 / 3D / 地图、采集器实例与令牌、萤石云代理 | 本服务（库 `iot-core-server`，Redis db 5） |

内部接口使用 AK/SK 换发的长短令牌：Core 用 `USER_API` 的 AK/SK 做 HMAC-SHA256 签名调 `/internal/token` 换取内部短令牌（15m）与长令牌（7d），后续请求带短令牌、到期用长令牌续签、被拒时自动重换；用户服务不可达时 Core 按 fail-closed 返回 520，绝不放行。

## 接口分组（前缀 `/api/v1.0`）

| 分组 | 路径 | 说明 |
| --- | --- | --- |
| 媒体 | `/config/media/{query,add,del}` | 列表 / 上传确认 / 建目录 / 同步索引 / 批量删除 |
| 媒体下载 | `GET /config/media/download?Path=` | 登录 + `config:media:url` 校验后 302 到预签名地址（2h） |
| 组态工程 | `/config/scada/project/{list,save,del}` | 工程 CRUD |
| 组态画面 | `/config/scada/scene/*` | list / save / copy / save-draft / publish / offline / del / versions / rollback / content / edit / preview / published |
| 采集器实例 | `/config/scada/collector/*` | list / query / add / update / del / test / token |
| 地图 | `/config/scada/map/*` | list / get / save / del / publish / offline / published / token / overlay 增删改查与校验 |
| 萤石云 | `/config/ezviz/*` | account list / save / del / status / test；tree / device/channels / play / ptz/control |

媒体接口的完整字段表、请求 / 响应示例与排障见 [internal/handler/media.md](./internal/handler/media.md)；组态实现约定见 [Iot-Core-Web/src/views/scada/GUIDE.md](../Iot-Core-Web/src/views/scada/GUIDE.md)。

## 模块导航

| 目录 | 职责 | 文档 |
| --- | --- | --- |
| `cmd/server/` | 进程入口：启动 HTTP、注册优雅退出 | [cmd/server](./cmd/server/README.md) |
| `cmd/` | 可执行程序集合（当前仅 server） | [cmd](./cmd/README.md) |
| `configs/` | 运行配置 `config.yaml`（含 9 段说明） | [configs](./configs/README.md) |
| `deploy/` | 建库建表 SQL、组态 / 3D / 地图 / 萤石云 / 日志迁移脚本 | [deploy](./deploy/README.md) |
| `logs/` | 运行日志（按天滚动） | [logs](./logs/README.md) |
| `internal/` | 业务代码总目录（config / handler / repo） | [internal](./internal/README.md) |
| `internal/config/` | YAML 解析、日志轮转、容量类型 `ByteSize` | [internal/config](./internal/config/README.md) |
| `internal/handler/` | Gin 路由、远程鉴权中间件、媒体 / 组态 / 地图 / 萤石云接口、日志上报 | [internal/handler](./internal/handler/README.md) |
| `internal/repo/` | 数据访问层（MySQL / Redis / RustFS / 采集器 / 萤石云） | [internal/repo](./internal/repo/README.md) |
| `internal/repo/mysql/` | 业务表 SQL、只读 schema 比对、日志待补报 | [internal/repo/mysql](./internal/repo/mysql/README.md) |
| `internal/repo/redis/` | Redis 连接（采集器令牌池共用） | [internal/repo/redis](./internal/repo/redis/README.md) |
| `internal/repo/rustfs/` | 对象存储：列桶、预签名、删除 | [internal/repo/rustfs](./internal/repo/rustfs/README.md) |
| `internal/repo/collector/` | 采集器实例内存快照 + HMAC 客户端 + 令牌池 | [internal/repo/collector](./internal/repo/collector/README.md) |
| `internal/repo/ezviz/` | 萤石云客户端、token 缓存、设备树、AES-GCM 加解密 | — |
| `pkg/` | 可复用基础库（无业务依赖） | [pkg](./pkg/README.md) |
| `pkg/security/` | 令牌生成、bcrypt 密码工具 | [pkg/security](./pkg/security/README.md) |

> `.gocache/`、`.gotmp/` 是本地构建缓存（非源码），不提供文档。

## 数据表

| 分组 | 表 |
| --- | --- |
| 组态 | `project`、`scene`、`scene_version` |
| 3D | `scene_3d_node`、`scene_3d_model` |
| 地图 | `map_scene`、`map_overlay` |
| 采集器 | `t_collector` |
| 媒体 | `t_media_object` |
| 萤石云 | `ezviz_account` |
| 日志兜底 | `log_operate_pending` |

表结构以 `internal/repo/mysql/schema.go` 的 `expectTableRules` 为准；`iot-core-server.sql` 负责全量初始化，增量迁移在 `deploy/migrate_*.sql`。

## 关键设计约束

1. **表结构只读**：`internal/repo/mysql/schema.go` 启动时逐列比对，缺表 / 缺列 / 类型不符直接 panic；建表只能执行 `deploy/iot-core-server.sql` 与 `migrate_*.sql`。
2. **鉴权 fail-closed**：每个受保护请求先调用户服务 `/internal/auth/check`（验令牌 + IP + RBAC 三合一）；用户服务不可达返回 520，不本地缓存放行结果。
3. **凭据不出 Core**：采集器 `secret_key` 只进不出，长令牌只存在 Core Redis 令牌池；浏览器只拿短令牌直连采集器。
4. **萤石云密钥只用于加密**：`EZVIZ.secretKey` 不落库、不下发、不进日志；`appSecret` 以 AES-256-GCM 密文存 `ezviz_account`，更换 secretKey 会导致旧密文不可解，需要重新录入账号。
5. **媒体走对象存储，组态入库**：媒体元数据落 `t_media_object` 索引；组态 `svg_xml` / `binding_json` / 3D `doc_json` 直接存 `scene` / `scene_3d_node` 行，绑定不落派生表。
6. **天地图 tk 明文下发**：浏览器 JS API 只用单个 tk，必须在天地图控制台绑定域名白名单；`map_scene.tk` 可单图覆盖，留空回落 `TIANDITU.tk`。
7. **统一响应**：所有对外接口通过 `ctx.Set("Response", []any{code, msg[, data]})` 输出，不要直接 `ctx.JSON` 业务体；错误码沿用 417 入参 / 404 不存在 / 409 冲突 / 520 依赖故障。
8. **日志异步上报 + 本地兜底**：写操作经 `logOperate` 组装后异步 POST 到用户服务；失败落 `log_operate_pending`，后台每 30s 按 Id 升序补报，成功即删。
9. **草稿与发布分级**：画面 / 地图保存允许 warn 与 error 回显，发布时 error 即拒绝（409）；版本快照用于回滚，不覆盖历史。

## 排错速查

| 现象 | 定位 |
| --- | --- |
| 启动报 schema 差异 | 未执行 `deploy/iot-core-server.sql`，或存量库缺 `migrate_*.sql` |
| 401 | `USER_API` 的 AK/SK 与用户服务 `INTERNAL.clients` 不一致，或登录令牌过期 |
| 403 | 当前角色未勾选对应 `config:media:*` / `scada:*` / `ezviz:*` 权限 |
| 520 | 用户服务不可达 / MySQL / Redis 故障，按 fail-closed 处理 |
| 媒体上传跨域失败 | RustFS 未放开桶 CORS（预检需允许页面 Origin 与 PUT 头） |
| 媒体下载 302 后连不上 | `RUSTFS.publicEndpoint` 浏览器不可达，或预签名 URL 过期（默认 15m） |
| 地图页空白 | `TIANDITU.tk` 未填或未绑定域名白名单 |
| 萤石云 501 | `EZVIZ` 未启用，或 `secretKey` 缺失导致代理层未初始化 |
| 萤石云账号不可用 | 更换过 `EZVIZ.secretKey`，旧 `appSecret` 密文无法解密，需重新保存账号 |

## 文档

- 媒体接口契约：[internal/handler/media.md](./internal/handler/media.md)
- 组态实现手册：[Iot-Core-Web/src/views/scada/GUIDE.md](../Iot-Core-Web/src/views/scada/GUIDE.md)
- 设计文档：[对象存储路径映射与授权](../doce/对象存储路径映射与授权设计.md)、[组态平台设计文档 v2.0](../doce/组态平台设计文档v2.0.md)、[3D 可视化](<../doce/组态平台3D可视化设计文档（three.js）.md>)、[天地图组态平台](../doce/天地图组态平台设计文档.md)、[萤石云视频接入](../doce/组态平台萤石云视频接入设计文档.md)

## 许可证

平台整体采用仓库根目录 [LICENSE](../LICENSE) 中的 **GNU AGPL-3.0**；第三方依赖许可见 [THIRD_PARTY_LICENSES.md](../THIRD_PARTY_LICENSES.md)。
