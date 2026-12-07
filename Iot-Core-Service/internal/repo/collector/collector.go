/*
* 日期: 2026.11.22
* 作者: 范范zwf
* 作用: 访问 Iot-Collector-Service 的客户端。组态画面的实时值不经 Core 中转：
*       Core 只用自己的 AK/SK 通过 HMAC 签名调采集器的 /internal/issue-token，
*       为配置里指定的业务用户换发短/长令牌，短令牌下发浏览器，前端直连采集器读写点位。
*
*       签名口径必须与采集器 handler/auth.go 的 hmacSign 逐字节一致：
*       原文 = timestamp + nonce + request path + request body 四段直接拼接（无分隔符），
*       输出小写 hex；path 含 /api/v1.0 前缀；timestamp 是 Unix 秒十进制串，窗口 ±60s；
*       nonce 在 120s 内不得重复。因此每次请求都要现取时间戳、现生成 nonce，
*       两侧机器时钟漂移会表现为持续 401（"时间戳超出允许窗口"）。
 */
package collector

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"core/pkg/security"
)

const (
	// ApiPrefix 采集器接口前缀，参与签名原文，改动必须与对端一致
	ApiPrefix = "/api/v1.0"
	// PathIssueToken 令牌代登签发接口（需 AK/SK 已授予 internal/issue-token 权限）
	PathIssueToken = ApiPrefix + "/internal/issue-token"

	nonceBytes = 16 // 与采集器同量级的随机 nonce
	maxBodyLog = 256
)

// httpClient 全实例共用一个连接池；超时由每次请求的 context 控制（每实例可配不同 timeout）。
var httpClient = &http.Client{}

// envelope 采集器统一响应封套。字段首字母大写源于对端 gin.H 的写法，不可按 Go 惯例改小写。
type envelope struct {
	Code int             `json:"Code"`
	Msg  string          `json:"Msg"`
	Data json.RawMessage `json:"Data"`
}

// Error 表示采集器返回了非 200 的业务码，或响应体根本无法解析。
// Status 直接沿用对端业务码，便于上层 handler 原样透传给前端。
type Error struct {
	Status int
	Msg    string
}

func (e *Error) Error() string { return fmt.Sprintf("采集服务返回 %d: %s", e.Status, e.Msg) }

// issueTokenRequest /internal/issue-token 入参，字段名与采集器 handler.TokenIssueReq 一一对应。
type issueTokenRequest struct {
	AccessKey       string `json:"access_key,omitempty"`
	AccessTokenTTL  string `json:"access_token_ttl,omitempty"`
	RefreshTokenTTL string `json:"refresh_token_ttl,omitempty"`
	Subject         string `json:"subject,omitempty"` // api=为接口账号(AK/SK)本身换票，不再代持业务用户

	WithAccessToken  *bool `json:"with_access_token,omitempty"`
	WithRefreshToken *bool `json:"with_refresh_token,omitempty"`

	RenewToken string `json:"renew_token,omitempty"`
}

// TokenInfo 签发结果。RefreshToken 只在完整换发时出现，续签场景为空，且任何情况都不下发前端。
type TokenInfo struct {
	AccessKey      string `json:"access_key"`
	TokenType      string `json:"token_type"`
	AccessToken    string `json:"access_token"`
	ExpiresIn      int64  `json:"expires_in"`
	RefreshToken   string `json:"refresh_token"`
	RefreshExpires int64  `json:"refresh_expires"`
}

// IssueTokens 向指定实例换发令牌。req 里的 TTL 字符串由调用方从配置换算，本函数不猜默认值。
func IssueTokens(ctx context.Context, inst Collector_type, req issueTokenRequest) (*TokenInfo, error) {
	var out TokenInfo
	if err := postJSON(ctx, inst, PathIssueToken, req, &out); err != nil {
		return nil, err
	}
	if out.AccessToken == "" && out.RefreshToken == "" {
		return nil, fmt.Errorf("采集服务未返回任何令牌")
	}
	return &out, nil
}

// postJSON 发起一次带 HMAC 签名的 POST，并把 Data 解进 out。
// out 传 nil 时只校验调用成功、丢弃数据体。
func postJSON(ctx context.Context, inst Collector_type, path string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("请求体序列化失败: %w", err)
	}

	reqCtx, cancel := context.WithTimeout(ctx, inst.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, inst.BaseUrl+path, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("请求构造失败: %w", err)
	}
	sign := hmacSignature(inst.SecretKey, time.Now().Unix(), path, payload)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-AccessKey", inst.AccessKey)
	req.Header.Set("X-Timestamp", sign.timestamp)
	req.Header.Set("X-Nonce", sign.nonce)
	req.Header.Set("X-Signature", sign.value)

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("请求采集服务失败(%s): %w", inst.BaseUrl, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("读取采集服务响应失败: %w", err)
	}

	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		clip := data
		if len(clip) > maxBodyLog {
			clip = clip[:maxBodyLog]
		}
		return fmt.Errorf("采集服务响应不是合法 JSON(HTTP %d): %s", resp.StatusCode, string(clip))
	}
	if env.Code != 200 {
		return &Error{Status: env.Code, Msg: env.Msg}
	}
	if out == nil || len(env.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return fmt.Errorf("解析采集服务数据失败: %w", err)
	}
	return nil
}

// signResult 一次签名的三个头值。
type signResult struct {
	timestamp string
	nonce     string
	value     string
}

// hmacSignature 复刻采集器 hmacSign：timestamp + nonce + path + body 顺序写入 HMAC-SHA256，小写 hex。
// 时间戳参数是 time.Time 而非字符串，是为了让"用哪个时钟"这件事只有一处决定，
// 避免签名与校验两侧各取一次 now 而跨出 ±60s 窗口。
func hmacSignature(secretKey string, nowUnix int64, path string, body []byte) signResult {
	ts := strconv.FormatInt(nowUnix, 10)
	nonce, err := security.GenKey(nonceBytes)
	if err != nil {
		// GenKey 只在系统随机源异常时失败，此时签名本身无从保证，直接 panic 比发出一个可预测的 nonce 安全
		panic("生成 nonce 失败: " + err.Error())
	}

	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write([]byte(ts))
	mac.Write([]byte(nonce))
	mac.Write([]byte(path))
	mac.Write(body)

	return signResult{timestamp: ts, nonce: nonce, value: hex.EncodeToString(mac.Sum(nil))}
}
