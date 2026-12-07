/*
* 日期: 2026-11-25
* 作者: 范范zwf
* 描述: Siemens_S7 驱动子进程监管器（snap7 CGO 隔离方案·主进程侧）。
* 一个 Drive_Id 对应一个 workerSupervisor：负责 worker 二进制的 拉起→通道握手→运行监控→
* 崩溃退避重启→熔断冻结→优雅收割 全生命周期。libsnap7.so 的任何内存破坏只会杀死子进程，
* 本监管器拿到退出码后按策略重拉并重放配置，主进程与其余链路完全无感。
*
* 锁分层（避免 onExit/Stop/Call 互相死锁的关键）：
*   - lifecycle: 生命周期串行锁，spawn/重放/停止/杀僵死 全部串行执行，可长期持有（含网络等待）
*   - mu:        短临界区锁，只保护字段读写，绝不在持锁期间做 IO
*   - conn 内部: 帧写锁 + pending 表（driveripc.Conn 自带）
 */

package driver

import (
	"bufio"
	"collector/internal/driveripc"
	"collector/internal/model"
	"collector/internal/repo/mysql"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	workerNewTimeout     = 30 * time.Second // 配置解析+组包，纯内存操作，给足冗余
	workerConnectTimeout = 60 * time.Second // worker 内首次 connect 是阻塞的 snap7 建连（含超时）
	workerCallTimeout    = 15 * time.Second // UpdatePoints / Bye 等轻请求
	workerWriteTimeout   = 15 * time.Second // 写值含 PLC 往返
	workerStopGrace      = 3 * time.Second  // TERM 后等待退出窗口，超时 KILL
	workerAcceptTimeout  = 20 * time.Second // spawn 后等子进程连回通道
	workerHungThreshold  = 30 * time.Second // 无任何帧即判僵死（6 个心跳周期）
	workerWatchdogTick   = 5 * time.Second
	workerRestartWindow  = 5 * time.Minute // 熔断统计窗口
	workerMaxRestarts    = 5               // 窗口内崩溃重拉上限，超过即冻结
	workerBackoffCap     = 30 * time.Second
)

// workerSupervisor 管理单个驱动的子进程实例
type workerSupervisor struct {
	driveId uint
	binPath string

	lifecycle sync.Mutex // 生命周期串行锁（见文件头注释）

	mu       sync.Mutex // 以下字段的短临界区锁
	cmd      *exec.Cmd
	cmdDone  chan struct{} // 本次 spawn 的 Wait 完成信号
	conn     *driveripc.Conn
	ln       net.Listener
	running  bool // worker 进程在跑且通道可用
	desired  bool // New 置真、Stop 置假：是否"应该存在 worker"
	attached bool // Connect 置真、Stop 置假：是否启用僵死看门狗与崩溃自动重拉
	stopping bool // Stop 进行中：onExit 据此区分主动停止与崩溃

	lastNew     *driveripc.NewReq               // 配置快照，崩溃重放用
	lastPoints  []mysql.Point_Config_Query_type // 与 lastNew.Points 同源（重放时保持一致）
	callback    func([]model.Value_type) error  // 数据回流回调（collector 注入）
	lastRecv    atomic.Int64                    // 最近一次收到任意帧的 unix 秒（判僵死）
	restarts    int                             // 熔断窗口内崩溃重拉次数
	windowStart time.Time                       // 熔断窗口起点
	frozen      bool                            // 熔断标志：置真后不再自动拉
}

// workerBinaryPath 定位 worker 二进制：环境变量覆盖 → 主程序同目录 → 项目 bin/ 兜底（go run 场景）
func workerBinaryPath() string {
	if p := os.Getenv("GOEDGE_SIEMENS_WORKER"); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), "siemens-worker")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "bin/siemens-worker"
}

func newWorkerSupervisor(driveId uint) *workerSupervisor {
	s := &workerSupervisor{driveId: driveId, binPath: workerBinaryPath()}
	go s.watchdog()
	return s
}

func (s *workerSupervisor) tag() string { return fmt.Sprintf("驱动【%d】worker", s.driveId) }

func (s *workerSupervisor) sockPath() string {
	return driveripc.SocketPath(os.Getpid(), s.driveId)
}

// ---------------- 外部配置入口 ----------------

// setConfig 保存配置快照并解冻（人工保存配置 = 明确的重启意图，熔断/计数随之复位）
func (s *workerSupervisor) setConfig(req *driveripc.NewReq) {
	s.mu.Lock()
	s.lastNew = req
	s.frozen = false
	s.restarts = 0
	s.windowStart = time.Time{}
	s.mu.Unlock()
}

func (s *workerSupervisor) updateStoredPoints(points []mysql.Point_Config_Query_type) {
	s.mu.Lock()
	if s.lastNew != nil {
		cp := *s.lastNew
		cp.Points = points
		s.lastNew = &cp
	}
	s.lastPoints = points
	s.mu.Unlock()
}

func (s *workerSupervisor) setCallback(cb func([]model.Value_type) error) {
	s.mu.Lock()
	s.callback = cb
	s.mu.Unlock()
}

func (s *workerSupervisor) isRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running && s.conn != nil
}

func (s *workerSupervisor) markDesired(v bool) {
	s.mu.Lock()
	s.desired = v
	s.mu.Unlock()
}

func (s *workerSupervisor) markAttached(v bool) {
	s.mu.Lock()
	s.attached = v
	s.mu.Unlock()
	if v {
		s.lastRecv.Store(time.Now().Unix()) //  attach 时刻重置判活基线，给首采留全窗口
	}
}

// ---------------- 拉起 / 收割 ----------------

// ensureRunning 幂等保证 worker 存活且通道就绪；持 lifecycle 串行（进程启动+accept 等待可达秒级）
func (s *workerSupervisor) ensureRunning() error {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	return s.ensureRunningLocked()
}

func (s *workerSupervisor) ensureRunningLocked() error {
	s.mu.Lock()
	if s.frozen {
		s.mu.Unlock()
		return fmt.Errorf("%s 已熔断冻结（窗口内崩溃次数超限），等待人工恢复", s.tag())
	}
	if s.running && s.conn != nil {
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()

	sockPath := s.sockPath()
	ln, err := driveripc.Listen(sockPath)
	if err != nil {
		return fmt.Errorf("%s 监听通道失败: %w", s.tag(), err)
	}

	cmd := exec.Command(s.binPath,
		fmt.Sprintf("--drive-id=%d", s.driveId),
		fmt.Sprintf("--socket=%s", sockPath),
	)
	// 继承主进程全部环境变量：LD_LIBRARY_PATH（libsnap7.so）由 run.sh 设置，worker 依赖同一份
	cmd.Env = os.Environ()
	stdoutPipe, err1 := cmd.StdoutPipe()
	stderrPipe, err2 := cmd.StderrPipe()
	if err1 != nil || err2 != nil {
		_ = ln.Close()
		return fmt.Errorf("%s 接管子进程输出失败: %v / %v", s.tag(), err1, err2)
	}
	if err := cmd.Start(); err != nil {
		_ = ln.Close()
		_ = os.Remove(sockPath)
		return fmt.Errorf("%s 拉起失败: %w", s.tag(), err)
	}

	acceptCh := make(chan net.Conn, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			acceptCh <- c
		} else {
			close(acceptCh)
		}
	}()

	log.Printf("INFO %s 已拉起 pid=%d", s.tag(), cmd.Process.Pid)
	s.mu.Lock()
	s.cmd = cmd
	s.cmdDone = make(chan struct{})
	s.ln = ln
	s.running = true
	doneCh := s.cmdDone
	s.mu.Unlock()

	go scanWorkerPipe(stdoutPipe, s.driveId, "stdout")
	go scanWorkerPipe(stderrPipe, s.driveId, "stderr")
	go func() {
		waitErr := cmd.Wait() // 进程退出（正常/崩溃/被杀）唯一权威信号
		close(doneCh)
		s.onExit(waitErr)
	}()

	var netConn net.Conn
	select {
	case netConn = <-acceptCh:
	case <-doneCh: // worker 启动即崩（二进制损坏/连不上通道）
		netConn = nil
	case <-time.After(workerAcceptTimeout):
		netConn = nil
	}
	if netConn == nil {
		s.abortSpawn(cmd, ln, sockPath)
		return fmt.Errorf("%s 等待子进程接入通道超时/失败", s.tag())
	}

	ipc := driveripc.NewConn(netConn)
	s.mu.Lock()
	s.conn = ipc
	s.mu.Unlock()
	go ipc.ReadLoop(s.handleFrame)
	s.lastRecv.Store(time.Now().Unix())
	log.Printf("INFO %s 通道已建立", s.tag())
	return nil
}

// abortSpawn 拉起半途失败的资源回收（accept 超时/启动即崩）
func (s *workerSupervisor) abortSpawn(cmd *exec.Cmd, ln net.Listener, sockPath string) {
	_ = cmd.Process.Kill()
	_ = ln.Close()
	_ = os.Remove(sockPath)
	s.mu.Lock()
	s.running = false
	s.cmd = nil
	s.ln = nil
	s.conn = nil
	s.mu.Unlock()
}

// stop 主动收割：Bye → TERM → 窗口期 → KILL。desired/attached 复位后 onExit 不再重拉。
func (s *workerSupervisor) stop() error {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	s.stopLocked()
	return nil
}

func (s *workerSupervisor) stopLocked() {
	s.mu.Lock()
	s.desired = false
	s.attached = false
	s.stopping = true
	cmd, ipc, ln, doneCh := s.cmd, s.conn, s.ln, s.cmdDone
	sockPath := s.sockPath()
	s.mu.Unlock()

	if ipc != nil {
		// 优雅通知：worker 收到后自行 Close 驱动并退出（应答不等了，下面有硬等待）
		_ = ipc.SendOneWay(driveripc.MsgBye, nil)
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		if doneCh != nil {
			select {
			case <-doneCh:
			case <-time.After(workerStopGrace):
				_ = cmd.Process.Kill()
				select {
				case <-doneCh:
				case <-time.After(workerStopGrace):
					log.Printf("ERROR %s 收割超时仍未退出（可能 D 状态），放弃等待", s.tag())
				}
			}
		}
	}
	if ipc != nil {
		_ = ipc.Close()
	}
	if ln != nil {
		_ = ln.Close()
	}
	_ = os.Remove(sockPath)

	s.mu.Lock()
	s.conn = nil
	s.ln = nil
	s.cmd = nil
	s.running = false
	s.stopping = false
	s.mu.Unlock()
}

// killHung 僵死后处理：强杀当前进程，退出信号交给 onExit 的重拉逻辑。
func (s *workerSupervisor) killHung() {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	s.mu.Lock()
	cmd, ipc := s.cmd, s.conn
	s.mu.Unlock()
	if cmd == nil {
		return
	}
	log.Printf("ERROR %s 判定僵死，强杀重启 pid=%d", s.tag(), cmd.Process.Pid)
	if ipc != nil { // 先断通道，让 worker 内阻塞的发送快速失败
		_ = ipc.Close()
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		s.mu.Lock()
		dc := s.cmdDone
		s.mu.Unlock()
		if dc != nil {
			<-dc
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(workerStopGrace):
		_ = cmd.Process.Kill()
	}
}

// onExit cmd.Wait 返回的唯一消费点：区分主动停止与意外崩溃，意外且 desired 时退避重拉。
func (s *workerSupervisor) onExit(waitErr error) {
	s.mu.Lock()
	s.conn = nil // 进程没了，通道必然作废
	s.running = false
	desired, attached, stopping, frozen := s.desired, s.attached, s.stopping, s.frozen
	pid := 0
	if s.cmd != nil && s.cmd.Process != nil {
		pid = s.cmd.Process.Pid
	}
	s.mu.Unlock()

	reason := "正常退出"
	if waitErr != nil {
		reason = waitErr.Error()
	}
	status := ""
	// 崩溃判定辅助：信号杀 ProcessState 的 ExitCode()=-1，字符串带 signal 名
	// （exit 里带 signal: SIGABRT —— snap7 堆炸弹引爆的确切指纹，必须留痕）
	log.Printf("WARN %s 子进程(pid=%d)已退出: %s%s", s.tag(), pid, reason, status)

	if stopping || !desired || frozen {
		return // 主动停/不想要了/已熔断：到此为止
	}
	go s.restartWithBackoff(attached)
}

// restartWithBackoff 崩溃自动重拉：指数退避 + 窗口熔断 + 配置重放。
func (s *workerSupervisor) restartWithBackoff(needConnect bool) {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()

	now := time.Now()
	s.mu.Lock()
	if s.windowStart.IsZero() || now.Sub(s.windowStart) > workerRestartWindow {
		s.windowStart = now
		s.restarts = 0
	}
	s.restarts++
	restarts := s.restarts
	if restarts > workerMaxRestarts {
		s.frozen = true
		s.mu.Unlock()
		log.Printf("ERROR %s %v 内崩溃重拉已达 %d 次，熔断冻结该链路（保存一次配置可解除）",
			s.tag(), workerRestartWindow, restarts-1)
		return
	}
	s.mu.Unlock()

	backoff := time.Duration(1<<uint(restarts-1)) * time.Second
	if backoff > workerBackoffCap {
		backoff = workerBackoffCap
	}
	log.Printf("WARN %s 意外崩溃，%v 后第 %d 次重拉", s.tag(), backoff, restarts)
	time.Sleep(backoff)

	s.mu.Lock()
	desired := s.desired
	lastNew := s.lastNew
	cb := s.callback
	s.mu.Unlock()
	if !desired {
		return // 退避期间被 stop
	}

	if err := s.ensureRunningLocked(); err != nil {
		log.Printf("ERROR %s 重拉失败: %v", s.tag(), err)
		return // 通道/启动层失败：等下次外部调用再触发，或看门狗不覆盖（进程没起来无从判活）
	}
	// 配置重放：让 worker 回到崩溃前的等效状态，上层无需感知
	if lastNew != nil {
		if err := s.call(driveripc.MsgCallNew, *lastNew, workerNewTimeout); err != nil {
			log.Printf("ERROR %s 重放 New 失败: %v", s.tag(), err)
		}
	}
	if needConnect {
		s.setCallback(cb)
		if err := s.call(driveripc.MsgCallConnect, nil, workerConnectTimeout); err != nil {
			log.Printf("ERROR %s 重放 Connect 失败: %v", s.tag(), err)
			return
		}
		s.markAttached(true)
		log.Printf("INFO %s 重拉并完成配置重放", s.tag())
	}
}

// ---------------- 帧处理 / RPC ----------------

// handleFrame 子→主事件派发（运行在 conn 的 ReadLoop goroutine，串行无并发）。
func (s *workerSupervisor) handleFrame(f driveripc.Frame) (bool, string) {
	s.lastRecv.Store(time.Now().Unix())
	switch f.Type {
	case driveripc.MsgEventBatch:
		var ev driveripc.BatchEvent
		if err := driveripc.DecodePayload(f.Payload, &ev); err != nil {
			log.Printf("WARN %s BatchEvent 解析失败: %v", s.tag(), err)
			return true, ""
		}
		driveripc.FixValueTypes(ev.Values)
		s.mu.Lock()
		cb := s.callback
		s.mu.Unlock()
		if cb != nil {
			if err := cb(ev.Values); err != nil {
				log.Printf("WARN %s 数据回调失败: %v", s.tag(), err)
			}
		}
	case driveripc.MsgHello:
		var ev driveripc.HelloEvent
		_ = driveripc.DecodePayload(f.Payload, &ev)
		if ev.Version != driveripc.ProtocolVersion {
			log.Printf("ERROR %s 协议版本不一致: 主=%d 子=%d，行为未定义请尽快同版本重编",
				s.tag(), driveripc.ProtocolVersion, ev.Version)
		}
		log.Printf("INFO %s 握手成功: worker pid=%d proto=%d", s.tag(), ev.PID, ev.Version)
	case driveripc.MsgHeartbeat, driveripc.MsgEventLog:
		// 心跳仅刷新 lastRecv（上方已做）；结构化日志一期未启用
	default:
		log.Printf("WARN %s 收到预期外帧 type=0x%02x", s.tag(), f.Type)
	}
	return true, ""
}

// call 向 worker 发请求并等待应答；不持 lifecycle，常规 RPC 与重拉流程并行不互堵
// （重拉窗口内 conn==nil 时快速失败，上层表现为"驱动正在重启，请稍后再试"）。
func (s *workerSupervisor) call(t uint8, payload any, timeout time.Duration) error {
	s.mu.Lock()
	ipc := s.conn
	frozen := s.frozen
	s.mu.Unlock()
	if frozen {
		return fmt.Errorf("驱动【%d】已熔断冻结", s.driveId)
	}
	if ipc == nil {
		return fmt.Errorf("驱动【%d】worker 未运行", s.driveId)
	}
	_, err := ipc.Call(t, payload, timeout)
	return err
}

// ---------------- 看门狗 ----------------

// watchdog 每周期检查"连着但无消息"的僵死 worker。进程崩溃已由 cmd.Wait 覆盖，
// 这里专治 snap7 调用卡死（网络挂起/库内死锁）——进程在、不回话、也不死。
func (s *workerSupervisor) watchdog() {
	tick := time.NewTicker(workerWatchdogTick)
	defer tick.Stop()
	for range tick.C {
		s.mu.Lock()
		attached, running := s.attached, s.running
		s.mu.Unlock()
		if !attached || !running {
			continue
		}
		last := time.Unix(s.lastRecv.Load(), 0)
		if time.Since(last) > workerHungThreshold {
			s.killHung()
		}
	}
}

// ---------------- 日志归集 ----------------

// scanWorkerPipe 逐行转发 worker 的 stdout/stderr 到主日志。
// 必须持续消费：管道缓冲区（64KB）塞满会阻塞 worker 的写，进而卡死整个采集循环。
func scanWorkerPipe(r io.Reader, driveId uint, src string) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	prefix := fmt.Sprintf("[worker#%d %s] ", driveId, src)
	for sc.Scan() {
		log.Print(prefix + sc.Text())
	}
}
