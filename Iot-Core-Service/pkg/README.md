# pkg — 可复用基础库

上级：[服务根目录](../README.md)

与业务无关、可被任意内部包引用的基础能力。约定：`pkg/*` **不得**反向导入 `internal/*`，保持"纯函数 / 纯工具"属性，便于单测与将来抽库。

## 子包

| 目录 | 职责 | 文档 |
| --- | --- | --- |
| `security/` | 令牌随机串生成、bcrypt 密码哈希与校验（采集器令牌相关） | [security](./security/README.md) |

## 依赖关系

```
pkg/security  ← internal/handler（令牌生成）、internal/repo/collector（HMAC 相关）
```

- RBAC 引擎（`pkg/rbac`）与 `pkg/conv` 已随用户服务迁走，Core 内不再保留。
- 子包不依赖 Gin / 数据库驱动。
