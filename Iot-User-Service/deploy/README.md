# deploy — 数据库初始化

上级：[服务根目录](../README.md)

存放用户服务的 MySQL 建库建表脚本。用户服务**不会自动建表**：`internal/repo/mysql/schema.go` 启动时只做只读结构比对，缺表 / 缺列 / 类型不符即 panic，因此这里的 SQL 是运行的硬前提。

## 文件

| 文件 | 说明 |
| --- | --- |
| `iot-user-server.sql` | 全量初始化：建库 `iot-user-server` + 7 张表 + 最小种子（admin 账号、super_admin 角色、78 条权限字典及其绑定） |
| `migrate_scada_map_perm.sql` | 增量迁移：补天地图组态 15 条权限字典（id 49–63，`scada:map:*`）并回绑超管，供旧库升级使用 |
| `migrate_ezviz_perm.sql` | 增量迁移：补萤石云 9 条权限字典（id 64–72）并回绑超管，供旧库升级使用 |
| `migrate_ai_perms.sql` | 增量迁移：补 AI 智能问答 6 条权限字典（id 73–78）并回绑超管，供旧库升级使用 |
| `migrate_ai_chart_perm.sql` | 增量迁移：补 AI 图表取数 1 条权限（id 79，`ai:chart` → `/ai/tool/series`）并回绑超管 |

## 7 张表分组

| 分组 | 表 |
| --- | --- |
| 账号与审计 | `user_account`（登录用户）、`log_operate`（操作日志单表，含 Core 等资源服务上报的日志） |
| RBAC | `t_permission`（权限字典）、`t_biz_role`（角色）、`t_role_permission`（角色↔权限）、`t_direct_permission`（主体直授）、`t_biz_user_role`（主体↔角色） |

## 使用

```bash
mysql -u root -p < deploy/iot-user-server.sql   # 全新环境
```

脚本可重复执行（`IF NOT EXISTS` + `ON DUPLICATE KEY UPDATE`）。

## 从 Core 旧库迁移

拆分前用户、权限与日志数据都存放在 `iot-core-server` 库。若需保留历史数据，在初始化 `iot-user-server` 后按表搬迁（先备份，再逐表确认）：

```bash
mysqldump -u root -p iot-core-server \
  user_account log_operate t_permission t_biz_role \
  t_role_permission t_direct_permission t_biz_user_role \
  > user-tables.sql
mysql -u root -p iot-user-server < user-tables.sql
```

- 两边表结构一致（都对齐同一份 `expectTableRules`），搬完启动用户服务即可通过 schema 比对。
- `t_biz_role` / `t_biz_user_role` / `t_direct_permission` 内的自增 id 原样保留，`super_admin` 与 `admin` 的绑定关系不受影响。
- 迁移后 Core 库可删除上述 7 张表（Core 已不再读写它们）。

## 注意

- 默认账号 `admin / admin123`（bcrypt cost=10），**上线前必须改密**。
- 权限字典的 `topic_key` 与 HTTP 路径一一对应（去掉 `/api/v1.0` 前缀）。用户服务的 78 条字典覆盖 `/auth/*`、`/config/user/*`、`/config/rbac/*`、`/config/log/*` 与 Core 的 `/config/media/*`、`/config/scada/*`、`/config/ezviz/*`、AI 服务的 `/ai/*`。
- 表结构与 `schema.go` 的 `expectTableRules` 严格对应，改表必须两边同步。
