/*
* 日期: 2026.12.07
* 作用: 火山方舟客户端（OpenAI 兼容流式补全 + 重试 + 进程内熔断）。
*
*       请求：POST {base_url}/chat/completions，Authorization: Bearer {api_key}，
*       stream=true 且 stream_options.include_usage=true（最后一帧取 usage），
*       model 取 ARK.model_name（模型 ID），留空回落 ARK.endpoint_id（推理接入点）。
*
*       重试：429/500/502/503/504 与网络错误最多重试 2 次（500ms / 1500ms）；
*       本轮一旦已向前端转发过增量（文本或工具分片）就不再重试，
*       否则前端会看到重复文本。客户端取消（ctx 结束）不计失败、不重试。
*
*       熔断：连续 5 次失败后熔断 60s，期间直接返回 ErrBreakerOpen（上层映射为
*       AI_UPSTREAM_TIMEOUT）；成功一次清零。单实例部署，多实例时再迁 Redis。
*
*       安全：API Key 只出现在请求头，不写日志；错误日志只记状态码与响应体前 500 字节。
 */
package ark

import (
	"ai/internal/config"

	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// 熔断参数（协议级常量）
const (
	breakerThreshold = 5                // 连续失败多少次后熔断
	breakerCooldown  = 60 * time.Second // 熔断时长
)

// 重试间隔：两次重试对应三个请求
var retryDelays = []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond}

// 对外错误。（上层按 errors.Is / errors.As 映射到 AI_* 错误码）
var (
	// ErrBreakerOpen 熔断中：直接拒绝，不再发请求
	ErrBreakerOpen = errors.New("方舟服务熔断中")
	// ErrNotConfigured 凭证未配置：api_key / model_name（或 endpoint_id）为空
	ErrNotConfigured = errors.New("方舟凭证未配置")
)

// UpstreamError 方舟返回了非 2xx。
// Code 取自响应体 error.code（如 ModelNotOpen / InvalidEndpointOrModel.NotFound），
// 供上层区分「模型未开通」与普通上游故障。
type UpstreamError struct {
	Status int
	Code   string
	Body   string
}

func (e *UpstreamError) Error() string {
	return fmt.Sprintf("方舟返回 HTTP %d: %s", e.Status, e.Body)
}

// breaker 进程内熔断器：连续失败达阈值后进入冷却期，冷却期内一律拒绝。
type breaker struct {
	mu        sync.Mutex
	failures  int
	openUntil time.Time
}

// allow 当前是否放行请求。
func (b *breaker) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !time.Now().Before(b.openUntil)
}

// success 成功一次清零失败计数并关闭熔断。
func (b *breaker) success() {
	b.mu.Lock()
	b.failures = 0
	b.openUntil = time.Time{}
	b.mu.Unlock()
}

// failure 失败计数 +1，达到阈值进入冷却期。
func (b *breaker) failure() {
	b.mu.Lock()
	b.failures++
	if b.failures >= breakerThreshold {
		b.openUntil = time.Now().Add(breakerCooldown)
		b.failures = 0
		log.Printf("WARN 方舟连续失败 %d 次，熔断 %s", breakerThreshold, breakerCooldown)
	}
	b.mu.Unlock()
}

// open 是否处于熔断冷却期（状态接口展示用）。
func (b *breaker) open() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return time.Now().Before(b.openUntil)
}

// Client 方舟客户端。
type Client struct {
	http    *http.Client
	breaker *breaker
}

// defaultClient 进程级单例：配置在启动时已加载，直接用 ARK.timeout 建客户端。
var defaultClient = &Client{
	http:    &http.Client{Timeout: config.Config.ARK.Timeout},
	breaker: &breaker{},
}

// Default 取默认客户端。
func Default() *Client {
	return defaultClient
}

// BreakerOpen 当前是否熔断（/ai/status 展示用）。
func (c *Client) BreakerOpen() bool {
	return c.breaker.open()
}

// Configured 方舟凭证是否就绪。
func (c *Client) Configured() bool {
	return config.Config.ArkConfigured()
}

// Stream 发起一次流式补全，增量事件逐个回调；返回最后一帧的 usage。
//
// onEvent 返回 error 会立即终止请求（调用方用于中断转发，如客户端断开），
// 该 error 原样返回且不触发重试/熔断。
func (c *Client) Stream(ctx context.Context, req ChatRequest, onEvent func(Event) error) (Usage, error) {
	if !c.Configured() {
		return Usage{}, ErrNotConfigured
	}
	if !c.breaker.allow() {
		return Usage{}, ErrBreakerOpen
	}

	var lastErr error
	for attempt := 0; ; attempt++ {
		// emitted：本轮是否已把增量交给前端（有则禁止重试，避免重复文本）
		emitted := false
		wrap := func(ev Event) error {
			emitted = true
			return onEvent(ev)
		}

		usage, err, retryable := c.streamOnce(ctx, req, wrap)
		if err == nil {
			c.breaker.success()
			return usage, nil
		}
		lastErr = err

		// 调用方取消（客户端断开 / 整轮超时）：不重试、不计熔断
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Usage{}, ctxErr
		}
		// 已输出增量、不可重试或重试次数用尽：计一次失败
		if emitted || !retryable || attempt >= len(retryDelays) {
			break
		}

		log.Printf("WARN 方舟请求失败，%s 后重试(%d/%d) | err=%v",
			retryDelays[attempt], attempt+1, len(retryDelays), err)
		select {
		case <-ctx.Done():
			return Usage{}, ctx.Err()
		case <-time.After(retryDelays[attempt]):
		}
	}

	c.breaker.failure()
	return Usage{}, lastErr
}

// streamOnce 单次请求：组包 → 发送 → 解析 SSE。
// 返回值 retryable 表示「本次失败是否可能通过重试恢复」。
func (c *Client) streamOnce(ctx context.Context, req ChatRequest, onEvent func(Event) error) (Usage, error, bool) {
	payload, err := json.Marshal(req)
	if err != nil {
		return Usage{}, fmt.Errorf("序列化方舟请求失败: %w", err), false
	}

	url := strings.TrimRight(strings.TrimSpace(config.Config.ARK.BaseURL), "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return Usage{}, fmt.Errorf("构造方舟请求失败: %w", err), false
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	httpReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(config.Config.ARK.ApiKey))

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return Usage{}, fmt.Errorf("请求方舟失败: %w", err), true // 网络错误可重试
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// 只留前 500 字节，既够定位问题又不会把整页错误刷进日志
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		uerr := &UpstreamError{Status: resp.StatusCode, Body: strings.TrimSpace(string(raw))}
		var eb struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &eb) == nil {
			uerr.Code = eb.Error.Code
		}
		log.Printf("ERROR 方舟返回 HTTP %d: %s", resp.StatusCode, uerr.Body)
		return Usage{}, uerr, isRetryableStatus(resp.StatusCode)
	}

	usage, err := parseSSE(resp.Body, onEvent)
	if err != nil {
		return Usage{}, err, false
	}
	return usage, nil, false
}

// isRetryableStatus 429 与 5xx 中「可能瞬时」的状态码可重试。
func isRetryableStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests, // 429
		http.StatusInternalServerError, // 500
		http.StatusBadGateway,          // 502
		http.StatusServiceUnavailable,  // 503
		http.StatusGatewayTimeout:      // 504
		return true
	}
	return false
}
