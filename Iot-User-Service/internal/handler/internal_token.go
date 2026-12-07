/*
* 日期: 2026.12.05
* 作用: 内部长短令牌的签发与续签（服务间 AK/SK 通路）。
*
*       背景：原先内部接口用一枚静态共享令牌（F-User-internalToken）认证，
*       一旦泄露即可无限期调用内部接口。现改为 AK/SK + 长短令牌：
*         - 调用方（Core）持有 access_key / secret_key，每个换票请求做
*           HMAC-SHA256 签名（X-AccessKey / X-Timestamp / X-Nonce / X-Signature），
*           签名原文 = timestamp + nonce + request path + request body，窗口 ±60s，
*           nonce 120s 内不得重复；
*         - 验签通过后签发内部短令牌（F-User-accountToken，access_ttl 默认 15m）
*           与内部长令牌（F-User-refreshToken，refresh_ttl 默认 7d）；
*         - 短令牌过期用长令牌调 /internal/token/refresh 换新（长令牌轮换）；
*         - 长令牌也失效后，调用方需重新用 AK/SK 换票。
*       内部令牌存 Redis internal:* 域，与用户会话 auth:* 完全隔离、互不通用。
*       SK 泄露的止损：改配置中的 secret_key 并重启，旧令牌会因 AK 不变仍存活，
*       因此应急时同时清空 internal:* 令牌键（或重启后等待其自然过期）。
 */

package handler

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"user/internal/config"
	"user/internal/repo/redis"
	"user/pkg/security"

	"github.com/gin-gonic/gin"
)

// ======== 内部换票常量 ========
const (
	// PathInternalToken AK/SK 签名换发内部长短令牌的入口（不需要已有令牌）
	PathInternalToken = PathInternalPrefix + "token"
	// PathInternalTokenRefresh 内部长令牌换新（轮换长令牌，旧短令牌自然过期）
	PathInternalTokenRefresh = PathInternalPrefix + "token/refresh"

	// HMAC 签名请求头（与 Core userauth.go 的签名口径逐字节一致）
	HeaderAccessKey = "X-AccessKey"
	HeaderTimestamp = "X-Timestamp"
	HeaderNonce     = "X-Nonce"
	HeaderSignature = "X-Signature"

	// CtxKeyInternalRefresh 中间件校验内部长令牌通过后写入 ctx 的键
	CtxKeyInternalRefresh = "Internal_Refresh_Token"

	// CtxKeyInternalAccessKey 中间件写入的实际调用方 AK（换票来自验签，续签来自令牌信息），
	// 新签发的内部令牌沿用该 AK，保证多调用方（core-service / ai-service）互不串用。
	CtxKeyInternalAccessKey = "Internal_Access_Key"

	// internalTokenBytes 内部长短令牌的随机字节数（base64url 后 43 字符）
	internalTokenBytes = 32
)

// HMAC 时间窗口与 nonce 防重放 TTL（协议级常量，与采集器一致）
var (
	hmacSignWindow = 60 * time.Second
	nonceTTL       = 2 * hmacSignWindow
)

// hmacSign 计算 HMAC-SHA256 签名，原文顺序：timestamp + nonce + request path + request body；输出小写 hex
func hmacSign(secretKey, timestamp, nonce, path string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write([]byte(timestamp))
	mac.Write([]byte(nonce))
	mac.Write([]byte(path))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// internalHmacVerify 校验 X-AccessKey / X-Timestamp / X-Nonce / X-Signature 签名。
// 通过返回 (命中 AK, "", true)；失败返回 ("", 拒绝原因, false)，调用方按 401 处理。
func internalHmacVerify(ctx *gin.Context) (string, string, bool) {
	ak := strings.TrimSpace(ctx.GetHeader(HeaderAccessKey))
	ts := strings.TrimSpace(ctx.GetHeader(HeaderTimestamp))
	nonce := strings.TrimSpace(ctx.GetHeader(HeaderNonce))
	sig := strings.ToLower(strings.TrimSpace(ctx.GetHeader(HeaderSignature)))
	if ak == "" || ts == "" || nonce == "" || sig == "" {
		return "", "缺少 HMAC 签名请求头", false
	}

	// 多客户端：按 AK 找对应 SK，未命中即拒绝（clients 为空时等价于旧单对模式）
	wantSK, ok := config.Internal_Credential(ak)
	if !ok {
		return "", "access_key 无效", false
	}

	// 时间窗口 ±60s：两侧机器时钟漂移会表现为持续 401
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return "", "时间戳格式非法", false
	}
	drift := time.Since(time.Unix(sec, 0))
	if drift < 0 {
		drift = -drift
	}
	if drift > hmacSignWindow {
		return "", "时间戳超出允许窗口（±60s）", false
	}

	// nonce 防重放（按 AK 隔离）；Redis 故障时 fail-closed
	fresh, err := redis.Internal_Nonce_Add(ak, nonce, nonceTTL)
	if err != nil {
		return "", "鉴权服务暂时不可用", false
	}
	if !fresh {
		return "", "请求重放（nonce 已使用）", false
	}

	// 读取 body 计算签名，随后回填给下游处理器
	body, err := io.ReadAll(ctx.Request.Body)
	if err != nil {
		return "", "读取请求体失败", false
	}
	_ = ctx.Request.Body.Close()
	ctx.Request.Body = io.NopCloser(bytes.NewBuffer(body))

	expect := hmacSign(wantSK, ts, nonce, ctx.Request.URL.Path, body)
	if !hmac.Equal([]byte(expect), []byte(sig)) {
		return "", "签名校验失败", false
	}
	return ak, "", true
}

// internalTokenIssueData 换票/续签的返回结构（字段与 Core TokenInfo 一一对应）
type internalTokenIssueData struct {
	Access_Token    string `json:"access_token"`
	Token_Type      string `json:"token_type"`
	Expires_In      int64  `json:"expires_in"`
	Refresh_Token   string `json:"refresh_token"`
	Refresh_Expires int64  `json:"refresh_expires"`
}

// issueInternalToken 签发一对内部长短令牌并写 Redis；任何一步失败都不返回半套令牌。
// ak 为本次实际调用方（来自验签/续签令牌），写入 Redis 供续签时沿用。
func issueInternalToken(ak string) (internalTokenIssueData, error) {
	var out internalTokenIssueData
	ak = strings.TrimSpace(ak)
	if ak == "" {
		return out, fmt.Errorf("内部调用方 AK 为空")
	}

	access, err := security.GenKey(internalTokenBytes)
	if err != nil {
		return out, err
	}
	refresh, err := security.GenKey(internalTokenBytes)
	if err != nil {
		return out, err
	}

	info := redis.Internal_Token_Info{
		Access_Key: ak,
		Issued_At:  time.Now(),
	}
	if err := redis.Internal_Access_Token_Add(access, info, config.Config.INTERNAL.Access_TTL); err != nil {
		return out, err
	}
	if err := redis.Internal_Refresh_Token_Add(refresh, info, config.Config.INTERNAL.Refresh_TTL); err != nil {
		_ = redis.Internal_Access_Token_Del(access) // 长令牌没写成，短令牌一起回滚
		return out, err
	}

	return internalTokenIssueData{
		Access_Token:    access,
		Token_Type:      "Bearer",
		Expires_In:      int64(config.Config.INTERNAL.Access_TTL.Seconds()),
		Refresh_Token:   refresh,
		Refresh_Expires: int64(config.Config.INTERNAL.Refresh_TTL.Seconds()),
	}, nil
}

// api_internal_token_issue AK/SK 签名换取内部长短令牌（HMAC 验签由 Internal_Middleware 完成）
func api_internal_token_issue(ctx *gin.Context) {
	ak, _ := ctx.Get(CtxKeyInternalAccessKey)
	akStr, _ := ak.(string)
	data, err := issueInternalToken(akStr)
	if err != nil {
		ctx.JSON(http.StatusOK, internalResponse{Code: 520, Msg: "签发内部令牌失败: " + err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, internalResponse{Code: 200, Msg: "ok", Data: data})
}

// api_internal_token_refresh 内部长令牌换新：轮换长令牌（旧值立即失效），旧短令牌自然过期
func api_internal_token_refresh(ctx *gin.Context) {
	if v, ok := ctx.Get(CtxKeyInternalRefresh); ok {
		if old, _ := v.(string); old != "" {
			_ = redis.Internal_Refresh_Token_Del(old)
		}
	}
	ak, _ := ctx.Get(CtxKeyInternalAccessKey)
	akStr, _ := ak.(string)
	data, err := issueInternalToken(akStr)
	if err != nil {
		ctx.JSON(http.StatusOK, internalResponse{Code: 520, Msg: "续签内部令牌失败: " + err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, internalResponse{Code: 200, Msg: "ok", Data: data})
}
