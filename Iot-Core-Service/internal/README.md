# internal — 服务内部实现

上级：[服务根目录](../README.md)

Go 的 `internal` 约定：只能被本模块（`core`）内的代码导入，外部项目无法引用。资源服务的全部业务实现都在这里，按"配置 → 接入层（handler）→ 数据访问层（repo）"分层。鉴权判定与业务规则引擎不在本模块，统一由 Iot-User-Service 提供。

## 子目录

| 目录 | 职责 | 文档 |
| --- | --- | --- |
| `config/` | 读取 `configs/config.yaml`、初始化日志轮转、`ByteSize` 类型 | [config](./config/README.md) |
| `handler/` | Gin 引擎、路由、远程鉴权 / 日志上报、全部 HTTP 接口 | [handler](./handler/README.md) |
| `repo/` | 数据访问：MySQL / Redis / RustFS / 采集器客户端 | [repo](./repo/README.md) |
| `repo/mysql/` | 5 张业务表的 SQL 与 schema 只读比对 | [repo/mysql](./repo/mysql/README.md) |
| `repo/redis/` | Redis 连接（采集器令牌池共用） | [repo/redis](./repo/redis/README.md) |
| `repo/rustfs/` | 对象存储（媒体文件） | [repo/rustfs](./repo/rustfs/README.md) |
| `repo/collector/` | 采集器实例内存快照与 HMAC 客户端 | [repo/collector](./repo/collector/README.md) |

## 依赖方向

```
handler  ──→ Iot-User-Service（HTTP 内部接口：鉴权 / 权限 / 日志）
   │
   ├──→ repo/mysql、repo/redis、repo/rustfs、repo/collector
   └──→ pkg/security
config ← 所有包（包 init 读取全局配置）
```

- `pkg/*` 不反向依赖 `internal/*`；`repo/*` 不做权限判定；Core 内不再持有 RBAC 引擎（`pkg/rbac` / `service/rbac` 已随用户服务迁走）。
- 包级 `init()` 负责建立连接（MySQL / Redis / RustFS），因此**导入即连接**，测试时需要可用的依赖或避免导入这些包。
