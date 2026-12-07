# deploy — 数据库初始化与迁移

上级：[服务根目录](../README.md)

存放 MySQL 建表与组态迁移脚本。资源服务**不会自动建表**：`internal/repo/mysql/schema.go` 启动时只做只读结构比对，缺表 / 缺列 / 类型不符即 panic，因此这里的 SQL 是运行的硬前提。

> 用户、权限与操作日志表已迁到 [Iot-User-Service](../../Iot-User-Service/deploy/README.md)（库 `iot-user-server`），本目录只负责 `iot-core-server` 的 6 张业务表。

## 文件

| 文件 | 说明 |
| --- | --- |
| `iot-core-server.sql` | 全量初始化：建库 `iot-core-server` + 6 张业务表（不含账号 / 权限 / 日志种子） |
| `migrate_ezviz.sql` | 增量迁移：单独创建 `ezviz_account`（萤石云账号凭证），供旧库升级使用 |
| `migrate_t_collector.sql` | 增量迁移：单独创建 `t_collector`（采集器实例表），供旧库升级使用 |
| `migrate_scada_v2.sql` | 组态 v1→v2 迁移：建四张新表、搬名称/编码/尺寸、旧四表删除、权限字典换血（历史脚本，权限字典部分仅适用于拆分前的一体化旧库） |
| `migrate_scada_v3_drop_point_dict.sql` | 组态 v3：备份并删除 `point_dict` 与 6 条 `scada:point:*` 权限（历史脚本，权限行现已归用户库） |
| `migrate_scada_v4_drop_scene_binding.sql` | 组态 v4：备份并删除 `scene_binding` 派生表与 3 条 `scada:binding:*` 权限（历史脚本，权限行现已归用户库） |

## 6 张业务表

| 分组 | 表 |
| --- | --- |
| 组态 | `project`（项目）、`scene`（画面，SVG XML 直接落库）、`scene_version`（版本快照） |
| 采集器 | `t_collector`（实例 + AK/SK，查询接口 SQL 层脱敏） |
| 媒体 | `t_media_object`（RustFS 对象索引，可从桶重建） |
| 萤石云 | `ezviz_account`（账号凭证密文 + token 缓存；设备 / 通道不建表，运行时拉取 + 进程内 TTL 缓存） |

## 使用

```bash
mysql -u root -p < deploy/iot-core-server.sql      # 全新环境
mysql -u root -p iot-core-server < deploy/migrate_t_collector.sql  # 仅补采集器表
mysql -u root -p iot-core-server < deploy/migrate_ezviz.sql         # 仅补萤石云账号表
mysql -u root -p < deploy/migrate_scada_v2.sql     # 旧库升级到组态 v2（先备份！）
mysql -u root -p < deploy/migrate_scada_v3_drop_point_dict.sql  # 删除点位字典（v2 → v3，先备份！）
mysql -u root -p < deploy/migrate_scada_v4_drop_scene_binding.sql  # 删除绑定汇总表（v3 → v4，先备份！）
```

脚本可重复执行（`IF NOT EXISTS` + `ON DUPLICATE KEY UPDATE`）。

## 从拆分前旧库升级

拆分前 `iot-core-server` 库包含 12 张表（用户 7 张 + 业务 5 张）。升级顺序：

1. 按 [Iot-User-Service deploy](../../Iot-User-Service/deploy/README.md) 初始化 `iot-user-server` 并搬迁 `user_account` / `log_operate` / RBAC 5 表；
2. 在 Core 库删除这 7 张表（Core 已不再读写它们）；
3. 执行 `deploy/iot-core-server.sql`（已存在的 5 张业务表按 `IF NOT EXISTS` 跳过，可安全重复执行）。

## 注意

- 账号 `admin / admin123`、权限字典与角色绑定现在由用户服务的 `iot-user-server.sql` 初始化，**本脚本不再创建任何账号**。
- 权限字典的 `topic_key` 与 HTTP 路径一一对应（去掉 `/api/v1.0` 前缀），媒体 / 组态 / 萤石权限行已包含在用户服务的 72 条字典中；新增 Core 接口时需到用户库补权限行，否则无人可访问。
- 表结构与 `schema.go` 的 `expectTableRules` 严格对应，改表必须两边同步。
- 组态 v2 迁移只搬名称/编码/尺寸/点位，旧画面内容（RustFS 里的 SVG/绑定 JSON）整体丢弃，需在编辑器里重画。
