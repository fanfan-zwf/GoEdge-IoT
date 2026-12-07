/*
* 日期: 2026-11-25
* 作者: 范范zwf
* 描述: 驱动子进程隔离的 IPC 帧协议层。
* 主进程(collector-service)与子进程(xxx-worker)之间走 Unix Domain Socket，
* 消息格式 = 长度前缀 + 固定头(magic/type/seq/length) + JSON payload。
* 设计取舍：链路少(≤20)、消息频度低，JSON 开销对比 PLC 往返可忽略，不上 protobuf；
* 契约(消息类型+结构体)与传输(net.Conn)解耦，将来换 TCP 通道不改上层。
 */

package driveripc

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// ProtocolVersion 协议版本：主/子版本不一致时打 ERROR 日志（不阻断，便于灰度排查）
const ProtocolVersion = 1

const (
	magic0    = 0x5C
	magic1    = 0x7A
	headerLen = 11 // magic(2) + type(1) + seq(4) + length(4)
	// 单帧 payload 上限：点位量 × Value_type 远小于此；超限说明对端异常，直接断连
	maxPayloadLen = 16 << 20
)

// 消息类型定义。命名约定：Call* 为主→子的请求（应答类型固定 MsgResp），
// Event* 为子→主的单向事件，MsgResp 为请求应答，Hello/Bye 为控制帧。
const (
	MsgHello uint8 = 0x01 // 子→主 建连握手（单向）
	MsgBye   uint8 = 0x02 // 主→子 优雅退出（请求/应答）

	MsgCallNew          uint8 = 0x10 // 主→子 初始化驱动（解析配置+组包）
	MsgCallConnect      uint8 = 0x11 // 主→子 连接 PLC 并启动轮询
	MsgCallClose        uint8 = 0x12 // 主→子 断开连接
	MsgCallUpdatePoints uint8 = 0x13 // 主→子 热更新点位（不断连接）
	MsgCallWrite        uint8 = 0x14 // 主→子 写值

	MsgResp       uint8 = 0x80 // 应答任一 Call*/Bye，Seq 与请求一致
	MsgEventBatch uint8 = 0x90 // 子→主 采集结果 []model.Value_type（单向）
	MsgEventLog   uint8 = 0x91 // 子→主 结构化日志（单向，一期以 stderr 管道为主，此通道预留）
	MsgHeartbeat  uint8 = 0x92 // 子→主 心跳（单向，主据此判活）
)

// IsCallType 判定消息是否需要应答（主侧发起的请求）。子侧 handler 据此决定是否回 MsgResp。
func IsCallType(t uint8) bool { return t >= MsgCallNew && t <= MsgCallWrite }

var (
	ErrConnClosed    = errors.New("driveripc: 连接已关闭")
	ErrBadFrame      = errors.New("driveripc: 帧格式非法")
	ErrPayloadTooBig = errors.New("driveripc: payload 超长")
)

// Resp 请求应答体（MsgResp 的 payload）。
type Resp struct {
	OK      bool            `json:"Ok"`
	ErrMsg  string          `json:"ErrMsg"`
	Payload json.RawMessage `json:"Payload,omitempty"` // 应答可携带返回数据（目前全部为空，预留）
}

// Frame 一条完整消息。
type Frame struct {
	Type    uint8
	Seq     uint32
	Payload []byte
}

// Handler 收帧回调：
//   - 对 Call 帧：返回 (ok, errMsg)，框架自动回 MsgResp（Seq 回填）
//   - 对单向帧(Event/Heartbeat/Hello)：返回值被忽略
//   - 对 MsgResp：框架内部消化（送达 pending），不进 handler
//
// handler 在同一读循环协程内被串行调用，实现方若耗时须自行异步化。
type Handler func(f Frame) (ok bool, errMsg string)

// Conn 在 net.Conn 上实现帧收发 + Seq 配对请求/应答。写加锁（多 goroutine 安全），
// 读必须且只能由 ReadLoop 一个 goroutine 驱动。
type Conn struct {
	c      net.Conn
	wmu    sync.Mutex
	seq    atomic.Uint32
	closed atomic.Bool
	done   chan struct{}

	pmu     sync.Mutex
	pending map[uint32]chan Resp
}

// NewConn 包装已建立的连接。
func NewConn(c net.Conn) *Conn {
	return &Conn{c: c, done: make(chan struct{}), pending: make(map[uint32]chan Resp)}
}

// RemoteAddr 对端地址（unix socket 场景即本端 sock 文件，仅日志用）。
func (cn *Conn) RemoteAddr() string { return cn.c.RemoteAddr().String() }

// Done 返回连接关闭通知 channel：依赖方（如 worker 的退出监控）用它感知通道终止。
func (cn *Conn) Done() <-chan struct{} { return cn.done }

// writeFrame 编码并写出：magic(2BE) + type(1) + seq(4BE) + len(4BE) + payload。
func (cn *Conn) writeFrame(t uint8, seq uint32, payload []byte) error {
	if cn.closed.Load() {
		return ErrConnClosed
	}
	if len(payload) > maxPayloadLen {
		return ErrPayloadTooBig
	}
	head := make([]byte, headerLen)
	head[0] = magic0
	head[1] = magic1
	head[2] = t
	binary.BigEndian.PutUint32(head[3:7], seq)
	binary.BigEndian.PutUint32(head[7:11], uint32(len(payload)))
	buf := bytes.NewBuffer(head)
	buf.Write(payload)

	cn.wmu.Lock()
	defer cn.wmu.Unlock()
	_ = cn.c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := cn.c.Write(buf.Bytes())
	return err
}

// marshal 把 payload 参数序列化为 JSON；nil → 空字节。
func marshal(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}

// SendOneWay 发送单向帧（事件/握手），payload 可为 nil。
func (cn *Conn) SendOneWay(t uint8, payload any) error {
	b, err := marshal(payload)
	if err != nil {
		return fmt.Errorf("driveripc: 序列化失败: %w", err)
	}
	return cn.writeFrame(t, 0, b)
}

// Call 发送请求帧并等待配对应答；ctx 超时/取消或连接关闭都会终止等待。
// 返回值是应答 Resp.Payload（多数调用为空）。
func (cn *Conn) Call(t uint8, payload any, timeout time.Duration) (json.RawMessage, error) {
	b, err := marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("driveripc: 序列化失败: %w", err)
	}
	seq := cn.seq.Add(1)
	ch := make(chan Resp, 1)
	cn.pmu.Lock()
	if cn.closed.Load() {
		cn.pmu.Unlock()
		return nil, ErrConnClosed
	}
	cn.pending[seq] = ch
	cn.pmu.Unlock()

	if err := cn.writeFrame(t, seq, b); err != nil {
		cn.forget(seq)
		return nil, err
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-ch:
		if !r.OK {
			return r.Payload, errors.New(r.ErrMsg)
		}
		return r.Payload, nil
	case <-timer.C:
		cn.forget(seq)
		return nil, fmt.Errorf("driveripc: 请求超时 (type=%d)", t)
	case <-cn.done:
		cn.forget(seq)
		return nil, ErrConnClosed
	}
}

func (cn *Conn) forget(seq uint32) {
	cn.pmu.Lock()
	delete(cn.pending, seq)
	cn.pmu.Unlock()
}

func (cn *Conn) deliver(seq uint32, r Resp) {
	cn.pmu.Lock()
	ch, ok := cn.pending[seq]
	if ok {
		delete(cn.pending, seq)
	}
	cn.pmu.Unlock()
	if ok {
		ch <- r
	}
}

// ReadLoop 持续读帧并派发，直到连接错误/Close 后返回（并唤醒所有 pending 请求）。
// 每个连接只能有一个 ReadLoop goroutine。
func (cn *Conn) ReadLoop(h Handler) {
	defer func() { _ = cn.Close() }()
	head := make([]byte, headerLen)
	for {
		if _, err := io.ReadFull(cn.c, head); err != nil {
			return // EOF/网络错误/被 Close：正常退出路径
		}
		if head[0] != magic0 || head[1] != magic1 {
			return // 流错位，断开重连兜底
		}
		t := head[2]
		seq := binary.BigEndian.Uint32(head[3:7])
		size := binary.BigEndian.Uint32(head[7:11])
		if size > maxPayloadLen {
			return
		}
		var payload []byte
		if size > 0 {
			payload = make([]byte, size)
			if _, err := io.ReadFull(cn.c, payload); err != nil {
				return
			}
		}

		switch t {
		case MsgResp:
			var r Resp
			if err := json.Unmarshal(payload, &r); err != nil {
				r = Resp{OK: false, ErrMsg: "driveripc: 应答解析失败: " + err.Error()}
			}
			cn.deliver(seq, r)
		default:
			ok, errMsg := h(Frame{Type: t, Seq: seq, Payload: payload})
			if IsCallType(t) {
				resp, _ := marshal(Resp{OK: ok, ErrMsg: errMsg})
				_ = cn.writeFrame(MsgResp, seq, resp)
			}
		}
	}
}

// Close 幂等关闭：断 fd、唤醒 pending、通知依赖 done 的 goroutine。
func (cn *Conn) Close() error {
	if cn.closed.Swap(true) {
		return nil
	}
	close(cn.done)
	_ = cn.c.Close() // 同时解除 ReadLoop 的阻塞读
	// 惊散所有等待中的 Call
	cn.pmu.Lock()
	for seq, ch := range cn.pending {
		select {
		case ch <- Resp{OK: false, ErrMsg: ErrConnClosed.Error()}:
		default:
		}
		delete(cn.pending, seq)
	}
	cn.pmu.Unlock()
	return nil
}

// ---------------- 传输端点辅助：每驱动一条独立 unix socket ----------------

// SocketPath 为指定主进程 PID + 驱动 ID 生成确定性的 sock 路径（0600 权限，进程间私有）。
func SocketPath(mainPid int, driveId uint) string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("goedge-worker-%d-%d.sock", mainPid, driveId))
}

// Listen 创建 unix socket 监听器；先删除可能残留的旧文件（上次崩溃未清理场景）。
func Listen(path string) (net.Listener, error) {
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0600); err != nil {
		_ = ln.Close()
		_ = os.Remove(path)
		return nil, err
	}
	return ln, nil
}

// Dial 连接 worker 通道：主进程先建 listener 再拉起子进程，短重试覆盖启动竞态。
func Dial(path string, totalTimeout time.Duration) (net.Conn, error) {
	deadline := time.Now().Add(totalTimeout)
	var lastErr error
	for time.Now().Before(deadline) {
		c, err := net.Dial("unix", path)
		if err == nil {
			return c, nil
		}
		lastErr = err
		time.Sleep(200 * time.Millisecond)
	}
	return nil, fmt.Errorf("driveripc: 连接主进程失败: %w", lastErr)
}
