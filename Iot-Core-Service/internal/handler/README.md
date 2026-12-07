# internal/handler — HTTP 接入层（Gin）

上级：[internal](../README.md) ｜ 服务根目录：[Iot-Core-Service](../../README.md)

资源服务的全部 HTTP 接口都在本包：Gin 引擎、远程鉴权中间件、媒体、组态（工程/画面/采集器）以及日志上报。统一响应范式为 `ctx.Set("Response", []any{code, msg[, data]})`，由 `Response_Use` 中间件序列化成 `{Code,Msg,Data,Timestamp}`。

用户认证、用户 / 权限管理、日志查询接口已迁到 [Iot-User-Service](../../../Iot-User-Service/README.md)；本包只保留 `Auth_Middleware`（转发校验）与日志上报客户端。

媒体接口的完整调用说明（字段表、请求/响应示例、鉴权与豁免、端到端流程、错误码与排障）见 [media.md](media.md)。

## 文件

| 文件 | 行数 | 职责 |
| --- | ---: | --- |
| `server.go` | 144 | `Web()` 建引擎、装 `allowAllCors` / `Response_Use` / `Auth_Middleware`；`WebShutdown()` 优雅停服；定义状态码常量（401 / 520 依赖故障 / 521 MySQL / 522 正则） |
| `router.go` | 18 | 路由总装配：只注册 media、scada 两组业务路由 |
| `auth.go` | 97 | `Auth_Middleware` 解析 `F-User-accountToken` 后调用户服务 `/internal/auth/check`（验令牌 + IP + RBAC 三合一）；依赖故障 520、拒绝 401/403；登录/刷新等路径由用户服务判定 |
| `userauth.go` | 380 | 用户服务内部客户端：AK/SK（HMAC-SHA256，±60s + nonce）换发内部长短令牌并进程内缓存，到期自动续签、被拒（401）自动重换重试一次；`userServiceCheck` / `userServiceRbacCheck` / `userServiceLogAdd` 带内部短令牌，超时 5s，调用失败按 fail-closed 处理 |
| `log.go` | 195 | 日志埋点：`logOperate` / `logLogin` / `logLogout` 组装 `Log_Row` 后**异步上报**用户服务落库；失败只记本地 ERROR，不影响业务 |
| `media.go` | 642 | 媒体管理：查库列表（支持 sortBy/sortOrder 排序，MySQL 索引 t_media_object，不扫桶）、签发预签名上传地址、`action=confirm` 上传确认回写索引、`action=sync` 全量对齐、新建文件夹（isDir）、批量删除（目录按前缀递归删存储与索引）；不中转文件字节。获取文件由 `GET /download?Path=` 完成登录 + 显式校验 `config:media:url`（调 `/internal/rbac/check`）+ 索引/Stat 存在性校验，通过后 302 到存储预签名下载地址（`Media_Download_Expire` 2 小时） |
| `scada.go` | 315 | 组态公共件（长度上限、标识校验、绑定 JSON 字段校验）+ 工程 `project` 的 list/save/del + `/config/scada` 路由注册 |
| `scada_scene.go` | 858 | 画面 `scene`：list/save/copy/save-draft/publish/offline/del/versions/rollback/content/edit/preview；保存与发布时做绑定字段级校验；`content` 直接返回库里的 `svg_xml`（图片为相对 `/download` 地址），前端挂载后补 origin |
| `scada_collector.go` | 426 | 采集器实例 `t_collector` 的 query/add/update/del/test 与令牌代理 list/token；`secret_key` 只进不出 |

## 接口分组（前缀 `/api/v1.0`）

| 分组 | 路径 | 鉴权 |
| --- | --- | --- |
| 媒体 | `/config/media/{query,add,del}`（建文件夹 / 上传确认 / 索引同步都走 `add` 的 `action`） | F-User-accountToken（转发用户服务校验） |
| 媒体获取文件 | `GET /config/media/download?Path`（302 到存储预签名下载地址，有效期 2 小时） | 令牌头 + 用户服务放行后 handler 内显式校验 `config:media:url` |
| 组态 | `/config/scada/{project,scene,collector}/*` | F-User-accountToken（转发用户服务校验） |

## 编码约定

1. **统一响应**：写业务结果用 `ctx.Set("Response", ...)`，不要 `ctx.JSON`；错误码沿用 417 入参 / 404 不存在 / 409 冲突 / 520 依赖故障。
2. **权限不在本服务判定**：路径主题由用户服务按 `resourceTopic()` 规则计算，Core 只负责把令牌、IP、方法、路径原样转发；新增接口无需改 Core 的权限代码，但要在用户库补权限行。
3. **日志埋点**：写操作调用 `logOperate(ctx, type, operate, detail)`，`Content` 统一 JSON，不塞密码 / secret_key / 画面正文；上报异步进行，失败不回滚业务。
4. **分页**：`page`、`pageSize` 任一为 0 表示取全量（下拉候选用）。
5. **画面内容直接入库**：`svg_xml` / `binding_json` / `stage` 都存 `scene` 行，绑定不落派生表；保存 / 发布 / 回滚只做字段级校验后写入。对象存储只承载媒体文件。
6. **组态按三文件分域**：公共件与工程在 `scada.go`，画面与版本在 `scada_scene.go`，采集器与令牌在 `scada_collector.go`；新增接口在对应文件的 `*_api_register` 内注册，不要再合并回单文件。

## 子目录

无。按业务拆成上表多个文件，一个文件对应一组路由；组态按「工程 / 画面 / 采集器」拆成三个文件。
