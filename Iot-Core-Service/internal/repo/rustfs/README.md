# internal/repo/rustfs — 对象存储（S3 兼容）

上级：[repo](../README.md) ｜ 服务根目录：[Iot-Core-Service](../../../README.md)

RustFS 提供 S3 兼容协议，本包用 `minio-go/v7` 接入，只承载一类数据：**媒体文件**（桶内文件即媒体）。组态画面内容（`svg_xml` / `binding_json`）直接存 MySQL 的 `scene` 行，不再写对象存储。媒体目录 / 排序索引落 MySQL 的 `t_media_object`（见 `repo/mysql/media.go`），本包提供 `Stat` / `ScanAll` 供索引写入与全量对齐。上传下载均走预签名 URL，浏览器直连存储，后端不中转字节。

## 文件

| 文件 | 行数 | 职责 |
| --- | ---: | --- |
| `rustfs.go` | 880 | 初始化客户端与桶、`List` 扫桶、`ScanAll` 全量扫描、`PresignPut` / `PresignGet` / `PresignGetTTL` 预签名、`Stat` 单对象元数据、`Remove` 删除、`RemoveDir` 目录递归删除、`BuildDirKey` / `MakeDir` 建目录、`PutBytes` 写对象、key 安全校验 |

## 关键函数

| 函数 | 说明 |
| --- | --- |
| `Available()` | 返回 `initErr`（存储不可用不影响登录与权限，调用方翻译成 5xx） |
| `List(ctx, ListOptions)` | 列桶分页（前缀/递归/offset+limit），`SortBy` 非空时先对整次扫描结果排序再切片（目录恒在前） |
| `ScanAll(ctx)` | 全量扫描受管前缀（最多 `ScanCap` 1 万条），供元数据索引全量同步；不受 `MaxListPage` 单页上限约束 |
| `Stat(ctx, key)` | HEAD 单对象拿到真实大小 / ETag / ContentType（上传确认回写索引用），不存在返回 `ErrNotFound` |
| `PresignPut(ctx, key, contentType)` | 签发上传地址（PUT） |
| `PresignGet(ctx, key, asDownload, fileName)` | 签发读取地址（有效期取 `RUSTFS.presignTTL`，默认 15 分钟）；预览 `inline`、下载 `attachment` 并处理中文文件名 |
| `PresignGetTTL(ctx, key, asDownload, fileName, ttl)` | 按指定有效期签发读取地址，越界收敛到 `[MinPresignTTL, MaxPresignTTL]`；媒体下载固定用 2 小时（handler 侧 `Media_Download_Expire`） |
| `CheckKey(key)` | 拒绝 `../`、绝对路径、反斜杠、控制字符，强制落在 `RUSTFS.prefix` 之下 |
| `BuildKey(dir, fileName)` | 归一化目录与文件名后拼 key（根前缀 + 目录 + 原名，不追加日期目录与随机串），越界直接报错；前端传的完整 key（含受管根）会先剥根前缀，避免双层前缀；重名由 handler 换票前做 `(1)(2)` 唯一化（索引优先、再 HEAD 存储），绝不覆盖 |
| `BuildDirKey(dir, name)` / `MakeDir(ctx, key)` | 建文件夹：名字白名单校验（不静默改名）后落 `key/` 结尾的 0 字节占位对象，前缀已存在则报 `ErrExists` |
| `PutBytes` | 服务端直写对象字节（组态内容）；`Put_Max_Bytes` 8 MB 上限；暂无调用方 |

## 设计约束

1. **桶是文件内容的事实源，MySQL 是列表索引**：媒体列表 / 目录树 / 排序走 `t_media_object`，不再逐次扫桶；写路径（换票 / 确认 / 建目录 / 删除）同步维护索引，外部直写桶的对象靠 `ScanAll` + `Media_Sync` 对齐。
2. **目录是占位对象**：S3 没有目录，空文件夹靠 `0 字节 + key 以 / 结尾` 的对象表达（Content-Type 为 `application/x-directory`）；非递归列举时存储把它归入公共前缀，前端看到的就是目录条目。
3. **排序先收齐再切片**：`List` 的 `SortBy`（name/prefix/size/contentType/lastModified）作用于整个扫描结果，不是只排当前页；内存上限由 `ScanCap`（1 万条）兜住，目录恒排文件前且不受升降序影响。索引成熟后线上列表实际由 MySQL 排序。
4. **双地址**：后端用 `endpoint`，预签名客户端用 `publicEndpoint`（浏览器可达），两者可能不同。
5. **key 安全边界**：拿到 `url` 权限也只能读 `prefix` 下的对象，越界一律拒绝。
6. **容量限制**：`RUSTFS.maxUploadSize` 由 `config.ByteSize` 解析（如 `"100MB"`），`Info()` 把值回给前端展示。
7. **CORS 依赖**：浏览器直传直读要求 RustFS 侧允许前端源的 `PUT/GET` 与 `Content-Type` 头，否则表现为跨域被拒。

## 常见问题

- 浏览器上传报“网络错误或跨域被拒”：RustFS 的 `RUSTFS_CORS_ALLOWED_ORIGINS` 默认为空，即不发任何 CORS 头。两种修法：①启动 RustFS 时设 `RUSTFS_CORS_ALLOWED_ORIGINS`（或前端域名）；②不改服务，用 S3 API 给桶配 CORS（`PutBucketCors`，AllowOrigin `*`、允许 GET/PUT/HEAD/POST/DELETE，AllowedHeader 至少包含 `Content-Type` 与 `F-User-accountToken`，直接填 `*` 更省事）——二选一即可，桶级配置会持久化在存储数据目录。
- 上传成功但列表看不到：前端 PUT 成功后需调 `/config/media/add` 的 `action=confirm` 把索引置为已就绪；漏了就在媒体页点“同步存储”补登记。
- 预览报“对象未登记到媒体索引”：对象在桶里但没有索引记录（外部直写桶），先点“同步存储”。
- 预览打不开：检查对象 `Content-Type` 是否在 PUT 时写入正确。
