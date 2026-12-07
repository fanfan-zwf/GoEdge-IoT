package handler

import (
	"user/internal/config"

	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	Status_No_Login = 401

	StatusMysql = 520 // mysql错误
	StatusRedis = 521 // redis错误
	StatusRegex = 522 // 正则表达式计算错误
)

// 全局注册标准相应
func Response_Use() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		ctx.Next()

		r, exists := ctx.Get("Response")
		if !exists {
			return
		}

		value, ok := r.([]any)
		if !ok {
			ctx.JSON(501, "未知返回")
			return
		}

		code, ok := value[0].(int)
		if !ok {
			ctx.JSON(501, "no code")
			return
		}

		Msg, ok := value[1].(string)
		if !ok {
			ctx.JSON(501, "no Msg")
			return
		}

		var data any
		if len(value) >= 3 {
			data = value[2]
		}

		ctx.JSON(code, gin.H{
			"Code":      code,
			"Msg":       Msg,
			"Data":      data,
			"Timestamp": time.Now().Format(time.RFC3339Nano),
		})
	}
}

// 允许跨域请求
func allowAllCors() gin.HandlerFunc {

	return func(ctx *gin.Context) {
		for _, v := range config.Config.API.Header {
			ctx.Writer.Header().Set(v.Key, v.Value)
		}
		if ctx.Request.Method == "OPTIONS" {
			ctx.AbortWithStatus(200)
			return
		}
		ctx.Next()
	}
}

// guardGoroutine 异步 goroutine 里 defer 它：子 goroutine 的 panic 会直接带走整个进程，
// 兜住后降级成一条带堆栈的 ERROR 日志，接口调用方不受影响。
func guardGoroutine(what string) {
	if r := recover(); r != nil {
		log.Printf("ERROR 异步任务 %s 发生 panic: %v\n%s", what, r, debug.Stack())
	}
}

func Web() error {
	if !config.Config.API.Enable {
		log.Print("INFO ", "api", "接口服务已禁用")
		return nil
	}

	bind := fmt.Sprintf("%s:%d", config.Config.API.Ip, config.Config.API.Post)

	// gin.SetMode(gin.ReleaseMode)
	r := gin.Default()
	// 注册中间件
	r.Use(allowAllCors())    // 跨域问题
	r.Use(Response_Use())    // 全局注册标准响应（在鉴权之前，保证鉴权失败也走标准 JSON）
	r.Use(Auth_Middleware()) // 统一鉴权中间件（F-User-accountToken 通路，按路径豁免登录/刷新）
	r.Use(Rbac_Middleware()) // RBAC 权限校验（须在鉴权之后，读取主体身份；恒强制拦截）

	gui_api(r)

	log.Print("INFO ", "api", bind)

	// 不用 r.Run()：它内部直接 http.ListenAndServe，拿不到 server 句柄，
	// 退出时无法 graceful shutdown（在途请求被硬切，也不会主动关监听）。
	webSrv = &http.Server{Addr: bind, Handler: r}

	serveErr := make(chan error, 1)
	go func() {
		err := webSrv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
			return
		}
		close(serveErr)
	}()

	// 短暂等待，把端口占用/无权绑定等致命错误同步回传给调用方（旧写法用 log.Panic 直接炸进程）
	select {
	case err := <-serveErr:
		if err != nil {
			return fmt.Errorf("api 监听失败(%s): %w", bind, err)
		}
	case <-time.After(200 * time.Millisecond):
	}

	return nil
}

// webSrv HTTP 服务句柄，由 Web 建立、WebShutdown 优雅关闭；接口未启用时为 nil。
var webSrv *http.Server

// WebShutdown 优雅停止 HTTP 服务：不再接受新连接，等在途请求完成或 ctx 到期。
func WebShutdown(ctx context.Context) error {
	if webSrv == nil {
		return nil
	}
	return webSrv.Shutdown(ctx)
}
