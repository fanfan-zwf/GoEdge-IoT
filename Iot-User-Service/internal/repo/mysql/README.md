# internal/repo/mysql — MySQL 数据访问层

上级：[repo](../README.md) ｜ 服务根目录：[Iot-User-Service](../../../README.md)

用户服务全部结构化数据的唯一入口：连接池、7 张表的 SQL 封装，以及启动时的"只读表结构比对"。本包不做权限判定，只返回类型化结果与 `error`。

## 文件

| 文件 | 行数 | 职责 |
| --- | ---: | --- |
| `mysql.go` | 65 | `Init_sql(dsn)` 建连接池（`parseTime=True&loc=Local`）、`Close()`、`init()` 用配置自动建连、`trans(fn)` 事务封装 |
| `schema.go` | 459 | 只读 schema 比对：`expectTableRules` 定义 7 张表的列 / 类型 / 默认值，缺表缺列直接 panic，**不会建表或改表** |
| `business_account.go` | 253 | `user_account`：`User__Query_By_Access_Key` / `User__Add` / `User__Update_Mutable` / `User__Query` / `User__Count` / `User__Del`；TTL 字段用 `conv.Duration` 归一化 |
| `business_log.go` | 249 | `log_operate` 单表：`Log__Add`（批量）、`Log__Query` / `Log__Query_Callback` / `Log__Count` / `Log_Del`；`Log_Filter.buildWhere()` 拼条件（全参数化） |
| `rbac.go` | 183 | 校验取数：主体 → 启用未过期角色 → 角色权限 → 权限主表，并上直接授权；返回 `pkg/rbac.Rule` 供判定 |
| `rbac_admin.go` | 391 | 管理端 CRUD：`RbacRole__*` / `RbacPerm__*` / 三类绑定的读取与"集合替换"设置；表名只由 `roleType/subjectType` 白名单映射 |

## 表与文件对应

| 表 | 文件 |
| --- | --- |
| `user_account` | `business_account.go` |
| `log_operate` | `business_log.go` |
| `t_permission` / `t_biz_role` / `t_role_permission` / `t_direct_permission` / `t_biz_user_role` | `rbac.go`（读）/ `rbac_admin.go`（写） |

## 硬约束

1. **不建表**：schema 比对失败会 `log.Fatalf`/panic；初始化只能执行 `deploy/iot-user-server.sql`。
2. **脱敏**：`User__Query` 的 SQL 不 select `pass_word`；只有登录查询（`User__Query_By_Access_Key`）会带出密码哈希。
3. **参数化与白名单**：值一律占位符；表名 / 列名只来自 `rbacRoleTable` / `rbacSubjectRoleTable` 的常量映射，非法类型直接报错。
4. **事务级联**：删除角色 / 权限时在事务内清理关联绑定；绑定"集合替换"用 `ON DUPLICATE KEY UPDATE` 复启用 + 删除缺失项，天然幂等。
5. **本库只属于用户服务**：其他服务（Core 等）不得直连本库，需要鉴权 / 日志数据时走 `/api/v1.0/internal/*` 接口。
