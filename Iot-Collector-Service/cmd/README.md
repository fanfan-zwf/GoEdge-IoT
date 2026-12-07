# cmd — 进程入口

上级文档：[服务总览 README](../README.md)

本目录存放**可执行程序入口**。两个二进制对应两种崩溃域：

| 目录 | 产物 | 职责 | CGO |
|------|------|------|-----|
| [`cmd/server`](./server/README.md) | `bin/collector-service` | 主服务：HTTP / WebSocket / MQTT / 调度 / 采集总控 | **纯 Go**，不链 snap7 |
| `cmd/siemens-worker` | `bin/siemens-worker` | S7 驱动隔离子进程：只驱动单个 `siemens.Siemens_S7` 实例 | 是，链接 `third_party/lib/libsnap7.so` |

> 两个二进制**必须同批编译、同批部署**。主进程侧监管器按 `driveripc.ProtocolVersion` 握手，
> 版本不一致只打 `ERROR` 日志不阻断，混用会出现难以定位的行为差异。

---

## 一、为什么 S7 要拆子进程

`libsnap7.so` 是 C 库，一旦发生越界写 / 段错误，Go 的 `recover()` 无法拦截，整个采集服务会被带走。
拆成子进程后：

- **崩溃域隔离**：S7 库崩溃只杀死 worker，主进程、其它驱动（Modbus 等）、HTTP 接口全部不受影响；
- **主进程变纯 Go**：主服务不再依赖 CGO，`CGO_ENABLED=0` 也能构建（此时不能采集 S7，但其余功能可用）；
- **可重拉**：主进程拿到退出码后按退避策略重启 worker 并**重放配置快照**，设备侧无感。

驱动包本身（组包 / 轮询 / 拆包 / 换算）完全复用，worker 只做"进程边界适配"。

## 二、worker 启动参数

```bash
./bin/siemens-worker --drive-id 12 --socket /tmp/goedge-siemens-<主PID>-12.sock
```

| 参数 | 必填 | 说明 |
|------|------|------|
| `--drive-id` | 否（默认 0） | 关联的驱动 ID（`t_drive_config.Id`），仅用于日志与握手校验 |
| `--socket` | **是** | 主进程创建的 Unix Socket 路径；缺失直接 `Fatal` 退出 |

主进程侧二进制定位顺序（`workerBinaryPath()`）：

1. 环境变量 `GOEDGE_SIEMENS_WORKER` 显式指定；
2. 主程序**同目录**下的 `siemens-worker`；
3. 兜底 `bin/siemens-worker`（`go run ./cmd/server` 场景）。

> systemd / nohup 部署时把两个二进制放在同一目录最简单，避免工作目录差异导致找不到 worker。

## 三、worker 侧防孤儿三层机制

`kill -9` 主进程时内核不会帮你清理子进程，worker 自己负责退出：

| 层次 | 实现 | 触发条件 |
|------|------|----------|
| 1 | `prctl(PR_SET_PDEATHSIG, SIGTERM)` | 父线程退出时内核直接发信号 |
| 2 | 每 2s 轮询 `os.Getppid()` + `kill(ppid, 0)` | PDEATHSIG 绑的是线程，Go runtime 换线程后可能失效，这里兜底 |
| 3 | IPC 通道断开即自杀 | 主进程崩溃 / socket 关闭，读循环返回或心跳发送失败 |

退出信号统一汇入 `exitCh`：通道断裂、`MsgBye`、`SIGTERM`/`SIGINT`、父进程消失，任一路径都走
`shutdown()`：限时 2s 释放 snap7 句柄 → 关通道 → `os.Exit(0)`。句柄释放超时不阻塞退出，
进程死亡时内核会关闭 TCP 会话，PLC 侧连接随之释放。

## 四、worker 运行时职责

| 动作 | 说明 |
|------|------|
| 握手 | 连上通道后立即发 `MsgHello`（PID / DriveId / ProtocolVersion） |
| 心跳 | 每 5s 发 `MsgHeartbeat`；主侧 30s（约 6 个周期）无任何帧即判僵死并重启 |
| 指令处理 | `MsgCallNew` / `Connect` / `UpdatePoints` / `Write` / `Close`，逐个映射到驱动实例方法 |
| 数据回传 | 驱动回调 → `MsgEventBatch` 事件帧，轮询与错误上报两个 goroutine 共用带锁写路径 |
| 写值还原 | JSON 往返后 `Value` 全是 `json.Number`，进驱动前必须 `FixValueTypes()` 还原声明类型 |

## 五、主进程侧监管策略

见 [service/driver/worker_supervisor.go](../internal/service/driver/worker_supervisor.go)：

| 参数 | 值 | 含义 |
|------|-----|------|
| `workerAcceptTimeout` | 20s | spawn 后等子进程连回通道 |
| `workerNewTimeout` | 30s | `New`（解析组包，纯内存） |
| `workerConnectTimeout` | 60s | 首次 snap7 建连（含库内超时） |
| `workerCallTimeout` / `workerWriteTimeout` | 15s | 轻请求 / 写值（含 PLC 往返） |
| `workerStopGrace` | 3s | `SIGTERM` 后等退出，超时 `SIGKILL` |
| `workerHungThreshold` | 30s | 无帧判僵死（看门狗 5s 一轮） |
| `workerMaxRestarts` / `workerRestartWindow` | 5 次 / 5 分钟 | 熔断阈值 |
| `workerBackoffCap` | 30s | 退避上限 |

熔断后 `frozen=true` 不再自动重拉；**人工保存一次驱动配置**即解冻并清零计数（明确的重启意图）。

## 六、构建与调试

```bash
# 一次产出两个二进制（顺序不可拆）
make build

# 只跑主服务（开发）
make run

# 单独调试 worker：先手动建 socket 不现实，通常通过主服务拉起；
# 需要看 worker 日志时直接看主服务日志——worker 的 stdout/stderr 已被接管转发
```

> worker 的 `log` 前缀为 `[worker#<driveId> pid=<pid>]`，崩溃重启会换 PID，
> 这是判断"是否真的重启过"的最快方式。

## 七、常见问题

| 现象 | 原因 | 处置 |
|------|------|------|
| `fork/exec ... siemens-worker: no such file` | 只 build 了主服务 / 部署漏拷 worker | 重新 `make build`，两个二进制一起发布 |
| worker 反复重启直至熔断 | PLC 不可达、IP/机架槽位错、libsnap7.so 缺失 | 看 worker 日志首行错误；确认 `third_party/lib` 与 `LD_LIBRARY_PATH` |
| `连接主进程通道失败, 自退` | 主进程已退出 / socket 路径不可写 | 检查 `/tmp` 权限与主进程存活状态 |
| 主进程日志出现僵死重启 | PLC 侧无响应导致 snap7 阻塞 | 核对 `Connect` 超时与网络质量；频繁发生需降低轮询频率 |
| 版本不一致 `ERROR` | 主/子二进制不是同批产物 | 删除 `bin/` 重新 `make build` 并整批替换 |

## 八、相关文档

- [cmd/server](./server/README.md) — 主服务启动顺序、优雅退出、信号处理、配置同步
- [internal/service/driver](../internal/service/driver/README.md) — 驱动管理与 worker 监管器
- [internal/driver/siemens](../internal/driver/siemens/README.md) — S7 驱动实现（组包 / 轮询 / 换算）
- [internal/driveripc](../internal/driveripc/) — 主/子进程帧协议与消息定义
- [服务总览](../README.md) — 依赖、配置、接口与排错
