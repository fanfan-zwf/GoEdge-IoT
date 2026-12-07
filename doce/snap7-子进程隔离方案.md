# Snap7 采集驱动 · 子进程隔离方案（Go 落地版）

> 适用场景：主服务 Go 编写；采集驱动通过动态链接库（libsnap7.so / snap7.dll）调 S7 协议；现场链路数量有限（个位数 ~ 20 条）。
>
> 核心结论：**一条链路（一台 PLC）一个独立子进程**。子是单独编译出来的 Go 可执行文件，内部再通过 CGO 调用 snap7。子崩只崩自己，主进程不被拖垮；主负责拉起、监控、收割、归集日志。

---

## 1. 背景与目标

### 1.1 要解决的问题

- snap7 这类 C 库存在未校验长度字段导致的越界写风险，畸形 PLC 响应可能直接 `segfault`。
- 如果 CGO 直接链接进主进程，库内崩溃会穿透到 Go runtime，**整个主服务一起挂**。
- 目标：把 snap7 这颗"炸弹"关进独立进程，做到：
  1. 子进程崩溃 / 僵死，主进程感知到并重新拉起；
  2. 主进程退出（无论正常退出还是被强杀），子进程跟着退出，不留孤儿；
  3. 主进程能收到子进程的运行日志、报错日志，统一归集；
  4. 现有主进程里已有的拆包、类型转换、质量位、快照、告警、归档逻辑尽量不动。

### 1.2 设计原则

- **配置权威源在主进程**：设备、点位、周期、打包规则全部由主维护，子只存一份主推下来的快照，不能自己改配置。
- **一期解析留在主进程**：子只做"调库 + 轮询 + 基础长度校验 + 原始块回传"；老的拆包/转换逻辑在主复用。稳定后再考虑把基础解析下沉到子。
- **故障域最小化**：一链路一子进程，某台 PLC 异常只影响自己那个子。
- **契约与传输解耦**：进程间消息格式固定，传输层以后可从本机 socket 换成网络通道（为将来分布式边缘部署留口子）。

---

## 2. 总体架构

```
┌──────────────────────────────────────────────────────────┐
│                        主进程 (Go)                         │
│                                                            │
│  配置中心 ── 点位/链路/周期/打包规则（权威源）              │
│  调度编排 ── 任务下发、版本号、热更新                      │
│  进程管控 ── 拉起 / 监控 / 重启 / 收割                      │
│  解析引擎 ── 拆包、类型转换、缩放、死区、质量位（存量逻辑）  │
│  快照 / 总线 / 告警 / 归档 / 日志归集                      │
└───────┬───────────────┬───────────────┬──────────────────┘
        │ unix socket / 命名管道 / 127.0.0.1 TCP
        │ (任务下发, 心跳, 结果, 日志, 状态)
        ├───────────────┼───────────────┘
        ▼               ▼               ▼
┌──────────────┐ ┌──────────────┐ ┌──────────────┐
│ 子进程 1      │ │ 子进程 2      │ │ 子进程 N      │
│ (独立 Go bin) │ │ (独立 Go bin) │ │ (独立 Go bin) │
│  只链路 #1    │ │  只链路 #2    │ │  只链路 #N    │
│  CGO→snap7   │ │  CGO→snap7   │ │  CGO→snap7   │
│  轮询/校验/回传│ │              │ │              │
└──────┬───────┘ └──────┬───────┘ └──────┬───────┘
       ▼                ▼                ▼
     PLC #1           PLC #2           PLC #N
```

### 2.1 职责划分

| 职责 | 主进程 | 子进程 |
|---|---|---|
| 点位 / 设备 / 周期配置 | ✅ 权威源，版本号管理 | ❌ 只接收快照 |
| 采集轮询定时 | 下发周期参数 | ✅ 内部定时器执行 |
| 调用 snap7 读块 | ❌ | ✅ |
| 返回长度 / 范围基础校验 | 二次校验 | ✅ 第一道防线 |
| 原始块拆包、类型转换、缩放 | ✅（一期） | ❌ |
| 质量位、死区、快照、告警、归档 | ✅ | ❌ |
| 心跳 / 链路状态上报 | 接收并判定 | ✅ 上报 |
| 进程拉起 / 重启 / 收割 | ✅ | ❌ |
| 父存活检测、防孤儿 | （被监控方） | ✅ 自杀逻辑 |
| 日志归集落盘 | ✅ | 产出日志 |

---

## 3. 进程模型：什么叫"独立子进程"

### 3.1 关键概念

- **不是 goroutine**：goroutine 跑在同一个进程地址空间里，一个 panic / 野指针可能带走整个进程。
- **是操作系统级独立进程**：主进程用 `os/exec`（等价于在命令行手动启动另一个程序）拉起一个**单独编译出来的可执行文件**，它有自己独立的 PID、独立地址空间。
- 子进程内部仍然是 Go 写的，只是在这个 Go 程序里用 CGO 加载/链接 snap7。**即使子内部 C 库 `segfault`，崩溃也只发生在子进程地址空间，主进程不挂。**

### 3.2 编译产物

```
bin/
├── collector-main        # 主进程（Go 编译）
└── snap7-worker           # 子进程代理（Go 编译，CGO 链接 snap7）
```

主进程启动时按链路配置 `exec.Command("./snap7-worker", "--device-id=xxx", "--proc=...")` 拉起对应数量的 `snap7-worker`。

---

## 4. 通信通道选型

### 4.1 可选通道

| 通道 | Linux | Windows | 延迟 | 适用 |
|---|---|---|---|---|
| Unix Domain Socket (`AF_UNIX`) | ✅ 原生 | 新版本 Windows 10+ 支持，老版本不行 | 最低 | 主推 Linux |
| 命名管道 (Named Pipe) | ❌ | ✅ Windows 原生，`\\.\pipe\name` | 低 | Windows 主推 |
| 本机环回 TCP (`127.0.0.1`) | ✅ | ✅ | 略高一点点，基本无感 | **跨平台兜底，一套代码最好移植** |
| 匿名管道 | ✅ | ✅ | 低，多为单向 | 仅适合 stdout/stderr 日志流，不做命令通道 |
| 共享内存 | ✅ | ✅ | 最低 | 量大才用，需自研同步，本期不碰 |

### 4.2 推荐选型

- **第一版用本机环回 TCP 或抽象传输层**：消息契约和传输分离，代码里定义一个 `Transport` 接口，Linux 下可切 unix socket，Windows 下切命名管道或 loopback TCP。
- 现场链路 ≤20、每轮数据量不大，**IPC 开销远小于 PLC 本身的应答往返时间**，不用担心隔离带来的延迟问题。真正的延迟大头是：打包策略、超时等待、背压，而不是这一层 IPC。

### 4.3 帧格式（建议）

每条消息一个帧，避免粘包：

```
+--------+--------+--------+--------+--------+-------------------+
| Magic  | MsgType| Seq    | Length | Status | Payload (protobuf) |
| 2 byte | 1 byte | 4 byte | 4 byte | 1 byte | Length 字节        |
+--------+--------+--------+--------+--------+-------------------+
```

- `Seq`：序列号，主下发请求带序号，子应答带回同号，便于请求/应答配对、乱序检测。
- `Status`：返回码（OK / 超时 / 链路断开 / 参数错误 / 库错误 …）。
- `Payload`：结构化消息体（protobuf 或简单 JSON；追求轻量可用 protobuf）。

### 4.4 消息类型

| 消息类型 | 方向 | 含义 |
|---|---|---|
| `ConfigPush` | 主 → 子 | 下发/更新链路配置（设备地址、块列表、起始、数量、类型、周期、协议参数），带配置版本号 |
| `ConfigAck` | 子 → 主 | 确认收到并生效配置，带回版本号 |
| `PollTick` | 主 → 子（可选） | 主动催一次采集；默认子按 `ConfigPush` 里的周期自主轮询 |
| `DataReport` | 子 → 主 | 采集结果：原始 buffer + 偏移信息 + 采集时间戳 + 状态 + Seq |
| `StatusReport` | 子 → 主 | 链路状态：已连接 / 采集中 / 断连 / 重连中 / 冻结；附延迟、错误计数 |
| `Heartbeat` | 双向 | 心跳包，带时间戳、子 PID、配置版本号、存活标志 |
| `Log` | 子 → 主 | 结构化日志（级别、模块、消息、错误码、点位） |
| `Bye` | 主 → 子 | 通知子优雅退出 |
| `ExitAck` | 子 → 主 | 确认退出 |

---

## 5. 主进程设计

### 5.1 拉起子进程

每个链路对应一个 `WorkerInstance`：

```go
type WorkerInstance struct {
    DeviceID   string
    Cmd        *exec.Cmd
    PID        int
    Transport  Transport   // unix socket / pipe / loopback
    ConfigVer  int64
    State      WorkerState // starting / running / degraded / stopped / crashed
    LastHeart  time.Time
    Restarts   int
    BackoffUntil time.Time
    mu         sync.Mutex
}
```

拉起要点：

1. `exec.Command(workerBin, "--device-id="+id, "--addr="+addr, ...)`。
2. 提前准备好通信端点（如主先 `net.Listen("unix", sockPath)` 或监听端口，子作为客户端连回来；也可主把 socket FD 通过命令行参数/环境变量传给子）。
3. 把子的 `Stdout` / `Stderr` 接成管道，供主读取日志（见第 8 章）。
4. 记录 PID，加入管控表。
5. **启动做退避**：不要在主启动瞬间同时拉起 20 个子，错峰启动，避免握手风暴。

### 5.2 监控子进程：两条独立的判定线

#### 5.2.1 进程退出检测（崩了 / 主动退）

- Linux：用 `pidfd`（`syscall.PidfdOpen`）或 `cmd.Process.Wait()` / `Wait()` 阻塞等待，进程一退出立刻拿到退出状态。
- Windows：等待进程句柄（`WaitForSingleObject`）。
- 检测到退出后：
  - 回收僵尸（`Wait` 必须被调用，否则进程变僵尸）；
  - 判定退出码：正常退出（收到 `Bye` 后退出）不重启；异常退出（非零 / 被信号杀）进入重启流程。

#### 5.2.2 僵死检测（没崩，但卡死不回包）

进程还在，但 snap7 调用卡死、死循环、网络挂起，不回数据也不回心跳。单靠退出检测发现不了。

判定条件（任一满足即判僵死）：

- 超过心跳超时阈值（如 3 个心跳周期）没收到 `Heartbeat`；
- 超过采集超时阈值没收到 `DataReport`（该链路周期的 2~3 倍）；
- 通信连接断开且重连失败。

处理：

1. 发 `SIGTERM`（Windows 发终止信号 / 关闭管道）给子，给一个短窗口期（如 500ms）优雅退出；
2. 超时仍未退出，`SIGKILL` 强杀；
3. `Wait` 回收后按重启策略重拉。

#### 5.2.3 重启策略（退避 + 熔断）

- 连续异常重启：指数退避（1s → 2s → 4s …，封顶如 30s）。
- **熔断冻结**：某个子在时间窗内（如 5 分钟）重启次数超过阈值（如 5 次），不再无限拉起，把链路标记为 `冻结 / 故障`，上报告警，等人工或定时重试。避免"崩溃—拉起—再崩"的雪崩循环。
- 重启时清理残留：旧进程、残留 socket 文件、残留连接句柄。

### 5.3 主进程退出时收割子进程

#### 5.3.1 优雅退出（能收到 SIGTERM / SIGINT）

主捕获退出信号（`SIGINT` / `SIGTERM`）后：

1. 停止接收新任务；
2. 遍历所有子：
   - 先发 `Bye` 消息 / `SIGTERM`，通知优雅退出；
   - 等待短窗口期（如 1s），等子自己退出；
   - 窗口期到仍存活 → `SIGKILL` 强杀；
   - `Wait` 确认回收干净；
3. 全部子回收完，主再退出。

#### 5.3.2 主被 `kill -9`（SIGKILL）

- SIGKILL 不可捕获，主的清理代码**根本跑不到**，来不及给子发信号。
- 这种情况必须靠子进程自检自杀 + 系统级兜底（见第 7 章），主自身代码无法处理。

### 5.4 配置热更新

- 主侧改了点位 / 周期 / 打包规则，生成新版本号，通过 `ConfigPush` 增量下发给对应子；
- 子 `ConfigAck` 回确认；版本号不一致则重推；
- 不要求重启主进程；子内部刷新任务快照后继续轮询。

---

## 6. 子进程设计

### 6.1 启动流程

1. 解析命令行参数（device-id、PLC 地址、机架 / 槽号、通信端点等）。
2. 连接主进程的通信通道（客户端连主的 socket / 管道 / 端口）。
3. 等待主下发 `ConfigPush`，保存配置快照（含周期、块列表、配置版本号）。
4. 启动采集定时器、心跳定时器、父存活检测定时器、日志上报 goroutine。
5. 进入轮询循环。

### 6.2 采集轮询循环

- 按配置周期自主定时触发（不用主每轮催）；定时器要做**漂移校正**，避免上一轮慢了导致任务堆积雪崩。
- 每轮：
  1. 按主下发的打包规则组包（DB 号、起始地址、数量、类型）；
  2. 调 snap7 读块；
  3. **看门狗包裹库调用**：给库调用设超时，卡死则放弃本轮，记录错误，不无限阻塞；
  4. **基础合法性校验（第一道防线）**：返回长度必须 ≤ 接收缓冲区大小；地址 / 数量 / 类型在合法范围；非法则拒绝该块、记错误日志，不把畸形 buffer 往上送；
  5. 封包 `DataReport`（原始 buffer + 偏移 + 采集时间戳 + 返回码 + Seq）回传主；
  6. 背压：如果主侧回传通道拥塞，降低发送节奏，不要在子内堆积无限队列。
- 链路状态机：`未连接 → 已连接 → 采集中 → 劣化 → 断连 → 重连中 → 冻结`，状态变化通过 `StatusReport` 上报主。

### 6.3 父存活检测（子监听主，主关了子自己退）

> 这是回答"子进程监听主进程、主关闭子自动关闭"的核心。

#### 6.3.1 Linux

两层保险：

1. **`prctl(PR_SET_PDEATHSIG, SIGTERM)`**：父进程退出时，内核自动给子发 `SIGTERM`，子收到后走优雅退出。
2. **轮询自检兜底**：定时（如 1~2s）执行：
   - `os.Getppid()` 拿到当前父 PID；
   - 与启动时记录的父 PID 比较；若父 PID 变了（被 init 收养）或 `kill(ppid, 0)` 探测父进程已不存在，则主动 `os.Exit(0)`。

#### 6.3.2 Windows

1. **Job Object（推荐主侧配置）**：主创建一个 Job Object，把子进程 `AssignProcessToJobObject` 放进去，设置 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`。主进程退出（句柄关闭）时，系统自动杀掉 Job 内所有子进程。
2. **子轮询自检兜底**：定时打开父进程句柄，探测父进程是否仍存在；不存在则退出。

#### 6.3.3 通用兜底：通信通道断开

子与主的 socket / 管道断开（EOF / 连接错误），连续重试一定次数仍连不上主，直接退出。这样即使父检测机制有遗漏，主没了、通道断了，子也活不成。

### 6.4 子进程退出处理

- 收到 `Bye` / 父死亡信号 / 通道断开：
  1. 停止采集定时器；
  2. 关闭 snap7 连接、释放库句柄；
  3. 尝试回 `ExitAck`（通道还在的话）；
  4. 退出进程。

---

## 7. 防孤儿与系统级兜底

### 7.1 三层防护对照表

| 场景 | 防护手段 | 责任方 |
|---|---|---|
| 主正常退出（SIGTERM/SIGINT） | 主遍历子发 `Bye`/TERM，等窗口期，超时 KILL，回收 | 主进程 |
| 主被 `kill -9` | 子父存活检测自杀 + 通道断开退出 | 子进程 |
| 主被 `kill -9`（系统级兜底） | Linux：`systemd` 的 `KillMode=control-group`；Windows：Job Object `KILL_ON_JOB_CLOSE` | 系统 / 主进程启动时配置 |
| 子崩溃 / 僵死 | 主退出检测 + 心跳超时判定，杀残留后重启 | 主进程 |

### 7.2 systemd 单元建议（Linux 兜底）

```ini
[Service]
Type=simple
ExecStart=/opt/app/collector-main
# 主进程退出时，把整个 cgroup 内的子进程全部杀掉，防止孤儿
KillMode=control-group
KillSignal=SIGTERM
TimeoutStopSec=10
Restart=on-failure
RestartSec=2
```

- `KillMode=control-group`：主被停止时，systemd 清理整个进程组/ cgroup，子一起被回收，是防孤儿的终极兜底。
- 主自身崩溃，systemd 重新拉起主，主再重建所有子。

### 7.3 进程组注意事项

- 若子内部再派生孙进程，只杀直接子可能漏掉孙。必要时把子放进独立进程组，收割时整组发信号。
- 子不要 `setsid` 脱离会话，否则脱离管控。

---

## 8. 日志方案（重点回答：主能不能收子的日志、子怎么打日志）

### 8.1 结论先行

**主进程可以监听到子进程的打印 / 报错日志。** 建议三条通道并存，各司其职：

| 通道 | 内容 | 优点 | 缺点 |
|---|---|---|---|
| ① stdout / stderr 管道捕获 | 子所有标准输出、`fmt.Println`、Go panic 堆栈、CGO 层 `printf`、崩溃前最后输出 | 兜底最强，崩前残留输出也能抓到；实现简单 | 纯文本，结构化弱，不带链路上下文需主补 |
| ② IPC 结构化日志推主 | 级别、模块、点位、错误码、链路 ID、PID、时间戳 | 结构化，便于主统一归集、检索、上报告警 | IPC 断了会丢，需本地兜底 |
| ③ 子本地日志文件（可选兜底） | 关键错误 / 崩溃前记录写本地文件 | IPC 全断时仍留证据 | 多一份文件要轮转清理 |

### 8.2 推荐做法

#### 8.2.1 子进程日志输出规范

- **业务 / 诊断日志走 IPC `Log` 消息推给主**：带 `level(debug/info/warn/error)`、`device_id`、`pid`、`module`、`message`、`error_code`、`tag/address`、`timestamp`。主统一落盘、加链路标识、接告警。
- **`panic` / 运行时错误 / 库崩溃前输出同时走 stderr**：这些内容不依赖 IPC，即使通道已断也能被主从管道抓到。
- **不建议子直接写主的日志目录、和主混写同一个日志文件**：并发写、日志轮转、上下文（链路/点位）归属都会乱。统一由主归集后落盘。
- 子本地可保留一个滚动文件作为兜底（可选），记录 error 及以上级别；正常 info 不落地，避免一堆小文件。

#### 8.2.2 主进程捕获 stdout / stderr

`exec.Cmd` 把标准输出、错误输出接成管道，起 goroutine 逐行读取：

```go
cmd := exec.Command(workerBin, args...)

stdout, _ := cmd.StdoutPipe()
stderr, _ := cmd.StderrPipe()

// 逐行读取，补上链路标识后写入主日志
go scanLog(stdout, deviceID, pid, "stdout")
go scanLog(stderr, deviceID, pid, "stderr")
```

`scanLog` 职责：

- 按行读取；
- 给每行加上 `device_id`、`pid`、来源（stdout/stderr）、接收时间戳；
- 写入主的统一日志（同一套日志库 / 同一目录）；
- 识别 `error` / `panic` / 致命关键字，触发告警计数。

> 注意：管道必须持续读取，**不能不读**。子往 stdout 写满管道缓冲区（默认几 KB）会被阻塞，连库调用一起卡死，表现为"子僵死"。所以捕获 goroutine 要一直消费。

#### 8.2.3 结构化日志与管道日志的关系

- IPC `Log`：日常结构化日志，主用来做检索、统计、告警、面板展示。
- stdout/stderr 管道：兜底 + 崩溃现场（panic 栈、C 层报错、段错误前最后打印）。
- 两者都保留；上线初期以管道捕获 + 本地文件兜底为主，稳定后再把结构化日志走 IPC 完善。

### 8.3 日志归集中的上下文

主归集时必须补全上下文，否则 20 个子的日志混在一起分不清是谁：

- `device_id` / 链路 ID
- 子进程 PID
- 采集周期 / 点位地址（结构化日志里带）
- 配置版本号
- 时间戳（子采集时间 + 主接收时间）

---

## 9. 链路状态机（主侧视角）

```
            启动
             │
             ▼
         ┌────────┐  配置下发成功 + 心跳正常
         │starting│──────────────┐
         └────────┘               │
             │ 启动失败            ▼
             │              ┌──────────┐
             └────────────▶ │ running  │◀────┐
                            └──────────┘     │
                     心跳超时/断连   │        │ 重连成功/重启恢复
                            │       │        │
                            ▼       │        │
                       ┌──────────┐ │        │
                       │ degraded │─┘        │
                       └──────────┘          │
                            │ 反复崩溃/超时   │
                            ▼                │
                       ┌──────────┐  人工/定时重试
                       │ frozen   │──────────┘
                       └──────────┘
```

- `running`：心跳正常，按时上报数据。
- `degraded`：链路抖动、偶发超时，仍在尝试。
- `frozen`：熔断冻结，停止自动拉起，等待介入。
- 子进程崩溃退出后，主按退避策略回到 `starting` 尝试重拉。

---

## 10. Go 骨架代码（关键片段）

> 以下为骨架示意，实际按项目补齐错误处理、序列化、传输接口。

### 10.1 主进程：拉起 + 监控 + 收割

```go
package main

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

type WorkerInstance struct {
	DeviceID   string
	Cmd        *exec.Cmd
	PID        int
	State      string
	LastHeart  time.Time
	Restarts   int
	cancel     context.CancelFunc
}

func (m *Manager) StartWorker(ctx context.Context, dev Device) error {
	cmd := exec.Command(workerBin,
		"--device-id="+dev.ID,
		"--addr="+dev.Addr,
		"--endpoint="+m.endpointFor(dev.ID),
	)

	// 捕获 stdout/stderr 日志
	stdout, _ := cmd.StdoutPipe()
	stderr, _ := cmd.StderrPipe()
	go m.scanLog(stdout, dev.ID, "stdout")
	go m.scanLog(stderr, dev.ID, "stderr")

	if err := cmd.Start(); err != nil {
		return err
	}

	w := &WorkerInstance{
		DeviceID: dev.ID,
		Cmd:      cmd,
		PID:      cmd.Process.Pid,
		State:    "starting",
	}
	m.add(w)

	// 等待子退出（阻塞回收，拿退出码）
	go func() {
		err := cmd.Wait()
		m.onWorkerExit(w, err)
	}()

	// 心跳 / 僵死巡检
	go m.watchdog(ctx, w)
	return nil
}

// 优雅停止单个子：先 TERM，窗口期到再 KILL
func (m *Manager) StopWorker(w *WorkerInstance) {
	_ = w.Cmd.Process.Signal(syscall.SIGTERM)

	done := make(chan struct{})
	go func() { _ = w.Cmd.Wait(); close(done) }()

	select {
	case <-done:
	case <-time.After(800 * time.Millisecond):
		_ = w.Cmd.Process.Kill()
		_ = w.Cmd.Wait()
	}
	m.remove(w)
}

// 主退出信号处理：收割所有子
func (m *Manager) Shutdown() {
	for _, w := range m.workers {
		m.StopWorker(w)
	}
}
```

### 10.2 子进程：父存活检测 + 退出

```go
package main

import (
	"os"
	"syscall"
	"time"
)

func parentWatchdog(originalParentPID int) {
	// Linux：父退出时内核自动发 SIGTERM
	_ = syscall.Prctl(syscall.PR_SET_PDEATHSIG, syscall.SIGTERM, 0, 0, 0)

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		pid := os.Getppid()
		if pid != originalParentPID {
			// 父已不在（被 init 收养）或探测失败 → 自杀
			os.Exit(0)
		}
		// 进一步探测父进程是否存在：kill(pid, 0)
		if err := syscall.Kill(originalParentPID, 0); err != nil {
			os.Exit(0)
		}
	}
}

func main() {
	parentPID := os.Getppid()
	go parentWatchdog(parentPID)

	// 1. 连接主进程通道
	// 2. 等待 ConfigPush
	// 3. 启动采集循环、心跳、日志上报
	// 4. 收到 Bye / 信号 / 通道断开 → 释放 snap7 连接 → os.Exit(0)
}
```

### 10.3 子进程：采集 + 长度校验骨架

```go
func (w *Worker) pollOnce() {
	defer func() {
		if r := recover(); r != nil {
			w.reportLog("error", "panic", r)
		}
	}()

	for _, block := range w.cfg.Blocks {
		buf := make([]byte, block.BufSize)

		resultCh := make(chan error, 1)
		go func() {
			resultCh <- w.s7.ReadArea(block, buf) // CGO 调 snap7
		}()

		select {
		case err := <-resultCh:
			if err != nil {
				w.reportStatus("error", err)
				continue
			}
			// 第一道防线：长度合法性校验
			if block.ReturnedLen > len(buf) {
				w.reportLog("error", "buffer overflow rejected", block.Address)
				continue
			}
			w.reportData(block, buf[:block.ReturnedLen])
		case <-time.After(w.cfg.Timeout):
			w.reportLog("error", "s7 call timeout", block.Address)
			// 看门狗超时：放弃本轮；库调用卡死由下轮重建连接兜底
		}
	}
}
```

---

## 11. 落地检查清单

### 主进程

- [ ] 按链路配置拉起独立 worker 二进制，错峰启动
- [ ] 记录 PID / 进程句柄，纳入管控表
- [ ] 退出检测：`Wait` / 进程句柄等待，回收僵尸
- [ ] 心跳超时 + 采集超时双判定僵死
- [ ] 重启退避 + 熔断冻结（限次、限时窗）
- [ ] 优雅退出：遍历发 TERM → 窗口期 → KILL → 回收
- [ ] stdout / stderr 管道持续读取，补链路上下文落盘
- [ ] 配置版本号管理，`ConfigPush` 增量热更新
- [ ] 状态机 + 面板展示各链路状态、延迟、重启次数

### 子进程

- [ ] 独立编译，CGO 链接 snap7
- [ ] 连主通道，等待配置快照，不自持配置权威
- [ ] 周期轮询（漂移校正）+ 看门狗超时包裹库调用
- [ ] 返回长度 / 范围基础校验，拒绝畸形 buffer
- [ ] 结构化日志走 IPC；panic / 崩溃输出走 stderr
- [ ] 父存活检测：`PR_SET_PDEATHSIG` + 轮询自检（Linux）；Job Object + 自检（Windows）
- [ ] 通道断开重试失败后主动退出
- [ ] 退出前释放 snap7 连接 / 句柄

### 系统兜底

- [ ] Linux：systemd `KillMode=control-group`，主崩溃自动重启主
- [ ] Windows：Job Object `KILL_ON_JOB_CLOSE`
- [ ] 子不脱离会话 / 进程组，避免脱管

### 延迟与稳定性

- [ ] 块聚合打包在主侧决策，子不自行乱打包
- [ ] IPC 帧带 Seq，请求/应答可配对
- [ ] 回传通道背压保护，子内不堆无限队列
- [ ] 传输层抽象接口，预留将来换网络通道 / 远端部署

---

## 12. 一期 / 二期演进建议

- **一期（先跑通隔离）**：子回传原始 buffer；解析、转换、质量位全部留在主；日志以管道捕获 + 本地兜底为主。
- **二期（降 IPC 体积）**：子做基础解包，回传"偏移 + 原始值 + 状态"结构体；主只做工程换算、死区、虚拟点、告警。
- **三期（分布式预留）**：驱动契约不变，worker 可部署到边缘机，通过网络（gRPC / MQTT）上报中心主服务。

> （注：部分内容由豆包 AI 生成）