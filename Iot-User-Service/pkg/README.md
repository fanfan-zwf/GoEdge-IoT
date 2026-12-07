# pkg — 可复用基础库

上级：[服务根目录](../README.md)

与业务无关、可被任意内部包引用的基础能力。约定：`pkg/*` **不得**反向导入 `internal/*`，保持"纯函数 / 纯工具"属性，便于单测与将来抽库。

## 子包

| 目录 | 职责 | 文档 |
| --- | --- | --- |
| `rbac/` | 主题匹配（类 MQTT 通配 + 正则）、判定优先级、实例级授权纯函数 | [rbac](./rbac/README.md) |
| `security/` | 令牌随机串生成、bcrypt 密码哈希与校验 | [security](./security/README.md) |
| `conv/` | 自定义 `Duration` 类型，支持 `"15m"` / `"500ms"` JSON 反序列化 | [conv](./conv/README.md) |

## 依赖关系

```
pkg/rbac      ← internal/service/rbac、internal/repo/mysql
pkg/security  ← internal/handler（登录、用户改密）
pkg/conv      ← internal/config、internal/repo/mysql、internal/handler
```

三个子包互不依赖，也不依赖 Gin / 数据库驱动。
