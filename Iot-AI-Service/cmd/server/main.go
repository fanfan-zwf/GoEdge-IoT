/*
 * 日期: 2026.12.07
 * 作用: AI 智能问答服务进程入口。
 *
 *       只管 HTTP 接口（方舟 SSE 问答 + 会话/反馈/状态），
 *       身份与权限全部委托用户服务，点位与历史数据只读调用采集服务。
 */

package main

import (
	"ai/internal/config"
	"ai/internal/handler"
	"ai/internal/repo/mysql"
	"ai/internal/repo/redis"

	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// app 启动 AI 服务：仅 HTTP 接口。
// MySQL / Redis 连接由各自包的 init 依据 config 建立，这里无需显式初始化。
func app() error {
	// 上次进程崩溃/被 kill 时可能留下「生成中」的消息（status=0），
	// 启动时统一置为错误态，避免前端永远显示"正在生成"。
	if err := mysql.MarkStaleMessages(); err != nil {
		log.Printf("WARN 清理上次遗留的生成中消息失败: %v", err)
	}

	if err := handler.Web(); err != nil {
		log.Printf("ERROR Web 服务启动失败: %v", err)
		return err
	}
	return nil
}

// 优雅退出时间预算：总共最多等 shutdownTotal，单步最多等 shutdownStep，
// 避免某个连接卡住就让进程再也退不掉。
const (
	shutdownTotal = 15 * time.Second
	shutdownStep  = 5 * time.Second
)

// shutdownOnce 保证收尾只跑一次：信号路径与 defer exit() 可能都会触发。
var shutdownOnce sync.Once

// gracefulExit 按"先断对外入口、最后关底层连接"的顺序收尾，
// 每步失败或超时只记日志，不阻断后续步骤。
func gracefulExit() {
	shutdownOnce.Do(func() {
		start := time.Now()
		log.Print("INFO 开始优雅退出 =====================================")

		ctx, cancel := context.WithTimeout(context.Background(), shutdownTotal)
		defer cancel()

		// 1. 停止接口：不再接新连接，在途 SSE 请求跑完再关
		step(ctx, "HTTP 接口", func() error { return handler.WebShutdown(ctx) })
		// 2. 最后才关底层连接池
		step(ctx, "Redis 连接", func() error { return redis.Close() })
		step(ctx, "MySQL 连接", func() error { return mysql.Close() })

		log.Printf("INFO 优雅退出完成，用时 %s --------------------------------", time.Since(start).Round(time.Millisecond))
	})
}

// step 执行一个收尾动作：总预算已用完则跳过；单步再给一层超时；panic 降级为错误，
// 绝不让收尾把进程带倒。
func step(ctx context.Context, name string, fn func() error) {
	if ctx.Err() != nil {
		log.Printf("WARN 退出超时，跳过[%s]", name)
		return
	}

	stepCtx, cancel := context.WithTimeout(ctx, shutdownStep)
	defer cancel()

	type result struct{ err error }
	done := make(chan result, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- result{err: fmt.Errorf("panic: %v", r)}
			}
		}()
		done <- result{err: fn()}
	}()

	select {
	case res := <-done:
		if res.err != nil {
			log.Printf("WARN 退出步骤[%s]失败: %v", name, res.err)
			return
		}
		log.Printf("INFO 退出步骤[%s]已完成", name)
	case <-stepCtx.Done():
		log.Printf("WARN 退出步骤[%s]超时(%v)，放弃等待", name, shutdownStep)
	}
}

func exit() {
	// 收尾统一放到 gracefulExit（内部已按依赖顺序关连接），
	// 且由 sync.Once 幂等保护：信号路径跑过后这里直接空转，不重复关连接。
	gracefulExit()
}

func main() {
	log.Print("INFO 程序开始 =======================================")
	// 关键：defer 执行顺序是"后进先出"，把日志 defer 放在最前面，确保最后执行
	defer log.Print("INFO 程序结束 ---------------------------------------")

	defer exit()

	log.Printf("INFO %s %s 启动 (HTTP :%d, Redis db=%d, 方舟=%t, 采集器=%t)",
		config.Config.APP.Label, config.Config.APP.Version,
		config.Config.API.Post, config.Config.REDIS.Database,
		config.Config.ArkConfigured(), config.Config.CollectorConfigured())

	// 启动失败（端口占用、无权绑定等）必须直接退出：
	// 否则进程会继续卡在下面的信号监听上，run.sh 的存活检查会误判为"启动成功"。
	if err := app(); err != nil {
		os.Exit(1)
	}

	// ********** 提前初始化退出信号监听 **********
	// 创建带缓冲的信号通道（避免信号丢失）
	sigChan := make(chan os.Signal, 2)
	// 监听所有常见退出信号（覆盖更多场景）
	signal.Notify(
		sigChan,
		syscall.SIGINT,  // Ctrl+C
		syscall.SIGTERM, // kill 进程ID（非-9）
		syscall.SIGHUP,  // 关闭终端/容器窗口
		syscall.SIGQUIT, // Ctrl+\
	)

	sig := <-sigChan
	log.Printf("INFO 收到退出信号 %v，开始优雅退出（再按一次 Ctrl+C 强制退出）", sig)

	// 收尾期间再收到一次信号就立即强制退出，防止卡死在某个收尾步骤上脱不了身
	done := make(chan struct{})
	go func() {
		select {
		case s := <-sigChan:
			log.Printf("WARN 再次收到退出信号 %v，强制退出（未完成收尾）", s)
			os.Exit(1)
		case <-done:
		}
	}()

	gracefulExit()
	close(done)
}
