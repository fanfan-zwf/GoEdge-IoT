# cmd — 可执行程序入口

上级：[服务根目录](../README.md)

Go 约定目录：每个子目录对应一个可独立编译的 `main` 包。当前只有 `server/`（用户服务进程）。业务代码一律放在 `internal/`，`cmd` 里只保留"装配 + 启动"的骨架，便于以后拆分 CLI、迁移工具等第二个可执行文件。

## 子目录

| 目录 | 说明 | 文档 |
| --- | --- | --- |
| `server/` | 用户服务进程入口（`go build ./cmd/server`） | [server](./server/README.md) |

## 备注

- 编译产物固定输出到 `bin/user-service`（见根目录 `Makefile` 与 `run.sh`）。
- 新增可执行文件时，请在 `Makefile` 中补一条构建目标，并在本表登记文档链接。
