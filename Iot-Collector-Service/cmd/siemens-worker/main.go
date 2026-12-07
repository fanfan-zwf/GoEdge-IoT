/*
* 日期: 2026-11-25
* 作者: 范范zwf
* 描述: Siemens_S7 驱动子进程入口（snap7 CGO 隔离方案）。
* 职责：连接主进程 IPC 通道 → 按主进程指令驱动 siemens.Siemens_S7 实例（组包/轮询/拆包/换算
* 全部复用驱动包现有逻辑，本文件只做"进程边界适配"）→ 采集结果以事件帧回传。
* 崩溃域：libsnap7.so 的越界写/段错误只会杀死本进程，主进程感知后按退避策略重拉。
* 防孤儿三层：PR_SET_PDEATHSIG（父退内核发 TERM）+ 父 PID 轮询自检 + IPC 通道断开自杀。
 */

package main

import (
	"collector/internal/driver/siemens"
	"collector/internal/driveripc"
	"collector/internal/model"

	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

const (
	heartbeatInterval = 5 * time.Second  // 心跳周期：主侧 3 个周期无消息判僵死
	parentCheckPeriod = 2 * time.Second  // 父存活自检周期（PDEATHSIG 的双保险）
	dialTimeout       = 30 * time.Second // 连主进程通道总超时：超时说明主没等到自己，自退
	closeGrace        = 2 * time.Second  // 退出前释放 snap7 句柄的窗口，超时无奈退出（内核回收会话）
)

func main() {
	driveId := flag.Uint("drive-id", 0, "关联的驱动 ID（Drive_Config.Id）")
	socket := flag.String("socket", "", "主进程 unix socket 路径")
	flag.Parse()

	log.SetPrefix(fmt.Sprintf("[worker#%d pid=%d] ", *driveId, os.Getpid()))
	log.SetFlags(log.LstdFlags)

	if *socket == "" {
		log.Fatalf("缺少必填参数 --socket")
	}

	// Linux：父进程（主服务）退出时内核自动发 SIGTERM，防 kill -9 主进程后留孤儿。
	// 注意 PDEATHSIG 绑的是启动本进程的那个线程，Go runtime 可能换线程退出，故另有 ppid 轮询兜底。
	// syscall 包未导出 Prctl，直接走 SYS_PRCTL 系统调用；1 = PR_SET_PDEATHSIG。
	if _, _, errno := syscall.Syscall(syscall.SYS_PRCTL, 1, uintptr(syscall.SIGTERM), 0); errno != 0 {
		log.Printf("WARN 设置 PDEATHSIG 失败（不致命，ppid 自检兜底）: %v", errno)
	}

	netConn, err := driveripc.Dial(*socket, dialTimeout)
	if err != nil {
		log.Fatalf("连接主进程通道失败, 自退: %v", err)
	}
	ipc := driveripc.NewConn(netConn)
	log.Printf("INFO 已连接主进程通道 %s", *socket)

	inst := &siemens.Siemens_S7{}

	// exitCh 汇聚所有"该退出了"的触发源：通道断裂 / Bye / 信号 / 父进程消失
	exitCh := make(chan string, 4)
	var byeOnce sync.Once

	// onData：驱动数据回调 → BatchEvent 事件帧。polling/错误上报两个 goroutine 都会调，
	// Conn 写路径有锁保证帧不交错；发送失败说明主进程没了，触发退出。
	onData := func(values []model.Value_type) error {
		if len(values) == 0 {
			return nil
		}
		if err := ipc.SendOneWay(driveripc.MsgEventBatch, driveripc.BatchEvent{Values: values}); err != nil {
			select {
			case exitCh <- "数据回传通道已断开":
			default:
			}
			return err
		}
		return nil
	}

	// handler 在主侧请求下驱动 inst；返回值由 ReadLoop 自动包装成 MsgResp。
	doneBye := make(chan struct{})
	handler := func(f driveripc.Frame) (ok bool, errMsg string) {
		switch f.Type {
		case driveripc.MsgCallNew:
			var req driveripc.NewReq
			if err := driveripc.DecodePayload(f.Payload, &req); err != nil {
				return false, "NewReq 解析失败: " + err.Error()
			}
			if err := inst.New(req.Drive, req.Points); err != nil {
				return false, err.Error()
			}
			return true, ""

		case driveripc.MsgCallConnect:
			// 重复 Connect 由驱动内部 generation 机制作废旧循环，天然幂等
			if err := inst.Connect(onData); err != nil {
				return false, err.Error()
			}
			return true, ""

		case driveripc.MsgCallUpdatePoints:
			var req driveripc.UpdatePointsReq
			if err := driveripc.DecodePayload(f.Payload, &req); err != nil {
				return false, "UpdatePointsReq 解析失败: " + err.Error()
			}
			if err := inst.UpdatePoints(req.Points); err != nil {
				return false, err.Error()
			}
			return true, ""

		case driveripc.MsgCallWrite:
			var req driveripc.WriteReq
			if err := driveripc.DecodePayload(f.Payload, &req); err != nil {
				return false, "WriteReq 解析失败: " + err.Error()
			}
			// JSON 往返后 Value 全是 json.Number，必须还原成声明 Go 类型再进驱动换算链
			driveripc.FixValueTypes(req.Values)
			if err := inst.Write(req.Values); err != nil {
				return false, err.Error()
			}
			return true, ""

		case driveripc.MsgCallClose:
			if err := inst.Close(); err != nil {
				return false, err.Error()
			}
			return true, ""

		case driveripc.MsgBye:
			byeOnce.Do(func() { close(doneBye) })
			return true, ""

		default:
			return false, fmt.Sprintf("worker 收到未知消息类型: 0x%02x", f.Type)
		}
	}

	go ipc.ReadLoop(handler) // 返回即通道断开
	_ = ipc.SendOneWay(driveripc.MsgHello, driveripc.HelloEvent{
		PID: os.Getpid(), DriveId: *driveId, Version: driveripc.ProtocolVersion,
	})

	// 心跳：连接失败期间没有数据帧，主侧全靠它判活
	go func() {
		t := time.NewTicker(heartbeatInterval)
		defer t.Stop()
		for range t.C {
			if err := ipc.SendOneWay(driveripc.MsgHeartbeat, driveripc.HeartbeatEvent{
				PID: os.Getpid(), DriveId: *driveId, SentAt: time.Now(),
			}); err != nil {
				select {
				case exitCh <- "心跳发送失败, 主进程通道已断开":
				default:
				}
				return
			}
		}
	}()

	// 父存活轮询自检：ppid 变了（被 init 收养）或探测不到原父进程 → 自杀
	initialPPid := os.Getppid()
	go func() {
		t := time.NewTicker(parentCheckPeriod)
		defer t.Stop()
		for range t.C {
			if os.Getppid() != initialPPid {
				select {
				case exitCh <- "父进程已退出(ppid 变化)":
				default:
				}
				return
			}
			if err := syscall.Kill(initialPPid, 0); err != nil {
				select {
				case exitCh <- "父进程已消失(ppid 探测失败)":
				default:
				}
				return
			}
		}
	}()

	// ReadLoop 意外返回（主挂了/sock 断开）也算退出信号
	go func() {
		<-ipc.Done()
		select {
		case exitCh <- "IPC 读循环已退出(通道断开)":
		default:
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	select {
	case reason := <-exitCh:
		shutdown(inst, ipc, reason)
	case <-doneBye:
		shutdown(inst, ipc, "收到主进程 Bye")
	case sig := <-sigCh:
		shutdown(inst, ipc, fmt.Sprintf("收到信号 %v", sig))
	}
}

// shutdown 统一退出路径：停轮询断 PLC（限时窗口）→ 关通道 → 进程退出。
// snap7 句柄释放失败/超时不阻塞退出——进程死亡时内核会关闭 TCP 会话，PLC 侧连接随之释放。
func shutdown(inst *siemens.Siemens_S7, ipc *driveripc.Conn, reason string) {
	log.Printf("INFO worker 退出中, 原因: %s", reason)
	done := make(chan struct{})
	go func() {
		_ = inst.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(closeGrace):
		log.Printf("WARN 驱动 Close 超过 %v, 直接退出", closeGrace)
	}
	_ = ipc.Close()
	log.Printf("INFO worker 已退出")
	os.Exit(0)
}
