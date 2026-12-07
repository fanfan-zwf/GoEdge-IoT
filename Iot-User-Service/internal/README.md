# internal — 服务内部实现

上级：[服务根目录](../README.md)

Go 的 `internal` 约定：只能被本模块（`user`）内的代码导入，外部项目无法引用。用户服务的全部业务实现都在这里，按"配置 → 接入层（handler）→ 数据访问层（repo）→ 服务层（service）"分层。

## 子目录

| 目录 | 职责 | 文档 |
| --- | --- | --- |
| `config/` | 读取 `configs/config.yaml`、初始化日志轮转 | [config](./config/README.md) |
| `handler/` | Gin 引擎、路由、中间件、全部 HTTP 接口、内部接口、日志埋点 | [handler](./handler/README.md) |
| `repo/` | 数据访问：MySQL / Redis | [repo](./repo/README.md) |
| `repo/mysql/` | 7 张表的 SQL 与 schema 只读比对 | [repo/mysql](./repo/mysql/README.md) |
| `repo/redis/` | 登录会话令牌与账号索引 | [repo/redis](./repo/redis/README.md) |
| `service/` | 业务服务层 | [service](./service/README.md) |
| `service/rbac/` | RBAC 校验入口 + Redis 判定缓存 | [service/rbac](./service/rbac/README.md) |

## 依赖方向

```
handler  →  service/rbac  →  pkg/rbac
   │             │
   ├──→ repo/mysql、repo/redis
   └──→ pkg/security、pkg/conv
config ← 所有包（包 init 读取全局配置）
```

- `pkg/*` 不反向依赖 `internal/*`；`repo/*` 不做权限判定；判定逻辑集中在 `pkg/rbac` + `service/rbac`。
- 包级 `init()` 负责建立连接（MySQL / Redis），因此**导入即连接**，测试时需要可用的依赖或避免导入这些包。
