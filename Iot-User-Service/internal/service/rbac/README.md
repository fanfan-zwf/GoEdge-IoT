# internal/service/rbac — 权限校验入口与判定缓存

上级：[service](../README.md) ｜ 服务根目录：[Iot-User-Service](../../../README.md)

对外唯一调用入口有两处：本服务的 `Rbac_Middleware`（请求级判定）与 `internal.go` 的内部接口（`auth/check` 自动判定、`rbac/check` 显式判定）。把"主体 + 主题 + 动作"交给 `pkg/rbac` 的纯函数判定，并把**判定结果**缓存进 Redis（`rbac:user:{userId}:{主题}`），避免每次请求都回源 MySQL 拼规则。

## 文件

| 文件 | 行数 | 职责 |
| --- | ---: | --- |
| `rbac.go` | 229 | 缓存读写、批量判定、对外 API：`CheckUser` / `Can` / `ScopeAll` / `FilterIds` / `SubjectAuth` |

## 对外函数

| 函数 | 说明 |
| --- | --- |
| `CheckUser(userId, resource, action, params)` | 单主题判定，返回 `pkg/rbac.Decision`（含命中规则、来源角色、sort） |
| `Can(subjectId, topic, action)` | 布尔快捷判定 |
| `ScopeAll(subjectId, base, action)` | 是否拥有"全部"授权（`*` / `#` / 正则宽规则） |
| `FilterIds(subjectId, base, action, ids)` | 实例级过滤：返回允许操作的 id 子集 |
| `SubjectAuth(subjectId)` | 读取主体已绑定的角色码与权限码（供前端/排障） |

## 缓存模型

| 项 | 说明 |
| --- | --- |
| 粒度 | 一个 key = 一个主体对一个**具体主题**的裁决（不是规则快照） |
| key | `rbac:user:{userId}:{主题}`（`decKey`） |
| value | JSON：`allow` / 命中 `topic` 模式 / 来源 `role` / 优先级 `sort`，便于排障 |
| 失效 | 纯 TTL 懒失效，TTL = `RBAC.cache_ttl`（默认 30m）；命中不续期，最长 30m 内必回源 |
| 缓存范围 | allow 与 deny 都缓存，防反复回源；缓存不可用时降级为直接判定（不阻断业务） |

## 判定流程

1. `repo/mysql/rbac.go` 取主体有效规则（启用未过期角色 + 角色权限 + 直接授权）；
2. `pkg/rbac.Decide`：候选规则 → **deny 优先** → 精确 > 单层通配 > 尾部 `#` > 正则 → `match_sort` 升序 → 权限 id 升序；
3. 无候选 → 默认拒绝（fail-closed）；
4. 结果写回 Redis（仅缓存可判定结果，MySQL 故障不缓存）。

## 注意

- 缓存写操作后**不做主动失效**：改权限最多等一个 TTL 生效，这是刻意的取舍（避免维护"主题 → key"反查索引）。
- 主体仅业务用户（`user_account.Id`），无 API 客户端维度；`injectSubject` / `scopeParams` 负责把用户 id 注入占位符上下文。
- 判定异常必须按拒绝处理（`handler/rbac.go` 把故障翻成 520），绝不能放行。
