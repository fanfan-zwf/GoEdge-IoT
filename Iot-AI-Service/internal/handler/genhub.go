/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: AI 生成任务中心（进程内），把「模型生成」与「HTTP 连接」解耦。
*
*       生成在独立 goroutine 中执行，客户端断开只结束订阅、不取消任务；
*       每个任务缓存完整事件日志，切换会话回来后用 /ai/chat/attach 回放并继续接收。
*       任务结束（done / error / aborted）后保留 5 分钟供迟到订阅回放，随后清理。
*
*       注意：任务中心只在单进程内有效。进程重启后遗留的 status=0 消息会由
*       mysql.MarkStaleMessages 统一改成错误态，前端不会永远停在「生成中」。
 */
package handler

import (
	"context"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// sseEvent 一条已序列化前的事件；data 与 SSE 的 JSON 载荷一致。
type sseEvent struct {
	name string
	data any
}

// generation 一次后台生成任务。
type generation struct {
	message_id uint64

	mu     sync.Mutex
	events []sseEvent // 完整事件日志（回放用）
	closed bool       // 任务已结束，事件不再变化

	cancel context.CancelFunc

	// notify 只做「有新事件」提醒，容量 1；订阅方按 events 下标读取，不会丢事件。
	notify chan struct{}
}

// publish 追加事件并唤醒所有订阅者；任务结束后到达的事件直接丢弃。
func (g *generation) publish(name string, data any) {
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return
	}
	g.events = append(g.events, sseEvent{name: name, data: data})
	g.mu.Unlock()

	select {
	case g.notify <- struct{}{}:
	default:
	}
}

// close 标记任务结束：订阅者读完最后一批事件后退出。
func (g *generation) close() {
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()

	select {
	case g.notify <- struct{}{}:
	default:
	}
}

// stream 先回放全部历史事件，再持续推送新事件，直到客户端断开或任务结束。
// 写 SSE 失败（客户端断开）只结束本订阅，不影响后台生成。
func (g *generation) stream(ctx *gin.Context) {
	idx := 0
	for {
		g.mu.Lock()
		batch := append([]sseEvent(nil), g.events[idx:]...)
		idx += len(batch)
		closed := g.closed
		g.mu.Unlock()

		for _, ev := range batch {
			if err := sse_event(ctx, ev.name, ev.data); err != nil {
				return
			}
		}
		if closed {
			return
		}

		select {
		case <-ctx.Request.Context().Done():
			return
		case <-g.notify:
		}
	}
}

// cancel 取消生成（/ai/chat/stop）；重复调用无副作用。
func (g *generation) cancel_run() {
	g.cancel()
}

// generation_hub 进程内任务表：messageId → generation。
var generation_hub = struct {
	sync.Mutex
	m map[uint64]*generation
}{m: make(map[uint64]*generation)}

// start_generation 注册并启动一个后台任务，返回任务句柄与独立的运行 ctx。
func start_generation(messageID uint64) (*generation, context.Context) {
	ctx, cancel := context.WithCancel(context.Background())
	g := &generation{
		message_id: messageID,
		cancel:     cancel,
		notify:     make(chan struct{}, 1),
	}

	generation_hub.Lock()
	generation_hub.m[messageID] = g
	generation_hub.Unlock()
	return g, ctx
}

// get_generation 取仍在内存中的任务（含刚结束、尚未清理的任务）。
func get_generation(messageID uint64) (*generation, bool) {
	generation_hub.Lock()
	defer generation_hub.Unlock()
	g, ok := generation_hub.m[messageID]
	return g, ok
}

// cancel_generation 取消指定消息的后台生成；任务不存在或已结束返回 false。
func cancel_generation(messageID uint64) bool {
	g, ok := get_generation(messageID)
	if !ok {
		return false
	}

	g.mu.Lock()
	closed := g.closed
	g.mu.Unlock()
	if closed {
		return false
	}

	g.cancel_run()
	return true
}

// retire_generation 任务结束 5 分钟后从表中移除（仅移除自己，避免误删新任务）。
func retire_generation(g *generation) {
	time.AfterFunc(5*time.Minute, func() {
		generation_hub.Lock()
		if cur, ok := generation_hub.m[g.message_id]; ok && cur == g {
			delete(generation_hub.m, g.message_id)
		}
		generation_hub.Unlock()
	})
}
