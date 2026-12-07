# internal/repo/mysql — MySQL 数据访问层

上级：[repo](../README.md) ｜ 服务根目录：[Iot-Core-Service](../../../README.md)

资源服务全部结构化数据的唯一入口：连接池、5 张业务表的 SQL 封装，以及启动时的"只读表结构比对"。本包不做权限判定，只返回类型化结果与 `error`。

## 文件

| 文件 | 行数 | 职责 |
| --- | ---: | --- |
| `mysql.go` | 65 | `Init_sql(dsn)` 建连接池（`parseTime=True&loc=Local`）、`Close()`、`init()` 用配置自动建连、`trans(fn)` 事务封装 |
| `schema.go` | 470 | 只读 schema 比对：`expectTableRules` 定义 5 张业务表的列 / 类型 / 默认值，缺表缺列直接 panic，**不会建表或改表** |
| `business_log.go` | 85 | 操作日志类型定义（`Log_Source` / `Log_Type` / `Log_Operate` / `Log_Row`）与来源文案；日志落库已迁到用户服务（`/internal/log/add`） |
| `scada.go` | 334 | 组态：`project` 的 CRUD 与删除前引用检查、画面行扫描与时间格式化 |
| `scada_scene.go` | 453 | 画面与版本：`scene` / `scene_version` 的事务（保存、复制、发布、下线、回滚、删除），状态三态 draft / published / offline |
| `collector.go` | 214 | `t_collector`：`Collector_Query`（SQL 层不 select secret_key）、`Collector_Get` / `Collector_LoadEnabled`（内部可拿 secret_key）、增删改与计数 |
| `media.go` | 404 | `t_media_object` 媒体对象索引：分页查询（分层 `Dir=?` / 平铺 `Key LIKE`，排序白名单）、`Media_List_Dirs` 树懒加载、待上传 / 确认、建目录目录链补齐、批量删（`Media_Del` 精确 key / `Media_Del_Prefix` 目录前缀）；`Media_Sync` 在一个事务里按存储扫描结果 upsert + 清孤儿 |

## 表与文件对应

| 表 | 文件 |
| --- | --- |
| `project` / `scene` / `scene_version` | `scada.go`（读）/ `scada_scene.go`（写） |
| `t_collector` | `collector.go` |
| `t_media_object` | `media.go` |

## 硬约束

1. **不建表**：schema 比对失败会 `log.Fatalf`/panic；初始化只能执行 `deploy/iot-core-server.sql`。
2. **脱敏**：`Collector_Query` 的 SQL 不 select `secret_key`；只有 `Collector_Get` / `Collector_LoadEnabled` 会带出，供令牌换发等内部使用。
3. **参数化与白名单**：值一律占位符；排序列名只来自常量白名单，非法值直接报错。
4. **画面内容直接入库**：`scene.svg_xml` / `scene.binding_json` 是唯一真相，绑定不落派生表；保存 / 复制 / 回滚只写 `scene` 与 `scene_version`。`scene_version` 存发布快照，回滚只改当前行指针。
5. **媒体索引单向可重建**：`t_media_object` 只是桶的索引，不存文件内容；任何不一致都可用 `Media_Sync`（媒体页"同步存储"）从桶重建。`Key` 是保留字，SQL 里一律加反引号。
6. **用户数据不在此库**：账号、RBAC、操作日志的读写都在 Iot-User-Service 的 `iot-user-server` 库；本包不连接、不查询。
