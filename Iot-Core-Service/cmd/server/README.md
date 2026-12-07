# cmd/server — 进程入口与优雅退出

上级：[cmd](../README.md) ｜ 服务根目录：[Iot-Core-Service](../../README.md)

只做三件事：启动 Web 服务、捕获退出信号、按"先断入口、后关连接"的顺序收尾。MySQL / Redis / RustFS 的连接都由各自包的 `init` 依据配置建立，这里不显式初始化。

## 文件

| 文件 | 说明 |
| --- | --- |
| `main.go` | `main()` → `app()` 调 `handler.Web()`；注册 `SIGINT/SIGTERM` 与 `defer exit()`，两者经 `sync.Once` 只触发一次 `gracefulExit()` |

## 退出顺序（main.go）

1. `handler.WebShutdown(ctx)`：停止接收新连接，等在途请求跑完；
2. `redis.Close()`：关闭 Redis 连接池；
3. `mysql.Close()`：最后关闭 MySQL 连接池。

总预算 15s（`shutdownTotal`），单步最多 5s（`shutdownStep`）；某步失败或超时只记日志，不阻断后续步骤；`step()` 会把 panic 降级为错误，保证收尾不会把进程带倒。

## 注意

- 配置、日志目录都是相对路径，必须在服务根目录启动（`run.sh` 已 `cd` 到脚本所在目录）。
- 进程启动前请确认已执行 `deploy/iot-core-server.sql`，否则 `internal/repo/mysql` 的 schema 比对会直接 panic。
