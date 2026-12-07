# internal/service — 业务服务层

上级：[internal](../README.md) ｜ 服务根目录：[Iot-User-Service](../../README.md)

介于 handler 与 repo 之间的业务编排层：把"取规则 → 判定 → 缓存"这类跨包流程收在一处，handler 只负责解析请求与写响应。

## 子目录

| 目录 | 职责 | 文档 |
| --- | --- | --- |
| `rbac/` | 权限校验入口：主题判定 + Redis 判定结果缓存 | [rbac](./rbac/README.md) |

## 为什么只有 RBAC

其余业务（用户、日志）逻辑基本是"校验入参 → 单表 SQL → 组装响应"，放在 handler 即可；RBAC 需要组合 `repo/mysql` 取规则、`pkg/rbac` 纯函数判定、`repo/redis` 缓存三层，所以单独成包。
