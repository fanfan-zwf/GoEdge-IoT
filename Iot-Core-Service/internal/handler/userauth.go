/*
* 日期: 2026.12.05
* 作用: 用户服务内部接口客户端。Core 拆分后不再直连用户库/会话 Redis，
*       请求级鉴权、显式权限判定与操作日志落库都通过 Iot-User-Service 的
*       /api/v1.0/internal/* 接口完成。
*
*       凭证模型（不再使用静态共享令牌）：
*         1. 配置只存 access_key / secret_key（configs 的 USER_API 段）；
*         2. 用 AK/SK 做 HMAC-SHA256 签名调 /internal/token 换取内部长短令牌，
*            签名原文 = timestamp + nonce + path + body，窗口 ±60s，nonce 防重放
*            （与用户服务 internal_token.go 的 hmacSign 逐字节一致）；
*         3. 后续内部调用带内部短令牌（F-User-accountToken 头，用户服务 internal:* 域）；
*         4. 短令牌临近过期用长令牌（F-User-refreshToken）调 /internal/token/refresh 轮换；
*         5. 内部令牌被判 401 时清缓存、回到 AK/SK 全量换票并重试一次。
*       约定：内部接口 HTTP 状态恒 200（中间件令牌拒绝为 401/503），
*       业务结果放在 body.code（200/401/403/417/52x）；
*       网络错误或非 200 响应一律返回 error，由调用方按 fail-closed 处理。
 */

package handler

import (
	"bytes"
	"core/internal/config"
	"core/internal/repo/mysql"
	"core/pkg/security"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 内部接口路径（与 Iot-User-Service handler/internal.go 保持一致）
const (
	PathInternalToken        = "/api/v1.0/internal/token"         // AK/SK 换发内部长短令牌
	PathInternalTokenRefresh = "/api/v1.0/internal/token/refresh" // 内部长令牌续签
	PathInternalAuthCheck    = "/api/v1.0/internal/auth/check"    // 令牌校验 + 自动 RBAC
	PathInternalRbacCheck    = "/api/v1.0/internal/rbac/check"    // 显式权限判定
	PathInternalLogAdd       = "/api/v1.0/internal/log/add"       // 操作日志落库

	// HeaderRefreshToken 内部长令牌请求头（与用户服务 auth.go 的 HeaderRefreshToken 同名：
	// 用户令牌与内部令牌靠 Redis 域隔离——auth:* 与 internal:* 互不通用）
	HeaderRefreshToken = "F-User-refreshToken"

	// HMAC 签名请求头（与用户服务 internal_token.go 一致）
	HeaderAccessKey = "X-AccessKey"
	HeaderTimestamp = "X-Timestamp"
	HeaderNonce     = "X-Nonce"
	HeaderSignature = "X-Signature"

	nonceBytes = 16 // nonce 随机字节数
)

// 续签阈值（同采集器 tokenpool）：剩余时长低于总时长 20% 或低于 60s 就提前续签
const (
	renewRatio   = 0.2
	renewMinLeft = 60 * time.Second
)

// internalTokenState 进程内的内部令牌缓存（短+长）。
// 多副本部署时各副本独立换票：用户服务侧内部令牌不绑定 IP/UA，重复签发无副作用。
type internalTokenState struct {
	sync.Mutex
	access     string        // 内部短令牌
	refresh    string        // 内部长令牌
	accessExp  time.Time     // 短令牌到期时间（本地时钟）
	accessTTL  time.Duration // 短令牌总时长（算提前续签阈值用）
	refreshExp time.Time     // 长令牌到期时间
}

var internalTok internalTokenState

// internalTokenResp /internal/token 与 /internal/token/refresh 的 data 结构
type internalTokenResp struct {
	Access_Token    string `json:"access_token"`
	Token_Type      string `json:"token_type"`
	Expires_In      int64  `json:"expires_in"`
	Refresh_Token   string `json:"refresh_token"`
	Refresh_Expires int64  `json:"refresh_expires"`
}

// internalAuthError 用户服务拒绝了内部凭证（HTTP 401）：可清缓存重换令牌后重试
type internalAuthError struct{ msg string }

func (e *internalAuthError) Error() string { return e.msg }

// userServiceHTTP 内部调用专用客户端；超时可被配置覆盖
var userServiceHTTP = &http.Client{Timeout: 5 * time.Second}

// userServiceResp 内部接口统一响应
type userServiceResp struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

// ======== 令牌管理 ========

// ensureInternalToken 保证缓存里有可用的内部短令牌：
//   - 短令牌未到续签阈值 → 直接用；
//   - 长令牌可用 → 续签（轮换长令牌）；
//   - 否则 AK/SK 全量换票。force=true 跳过所有缓存。
func ensureInternalToken(force bool) error {
	internalTok.Lock()
	defer internalTok.Unlock()

	now := time.Now()
	if !force && internalTok.access != "" && now.Before(internalTok.accessExp) && !needRenew(now) {
		return nil
	}

	// 长换短：续签失败（长令牌被删/过期/网络抖动）就回落到 AK/SK 全量换发
	if !force && internalTok.refresh != "" && now.Before(internalTok.refreshExp) {
		if err := refreshInternalToken(); err == nil {
			return nil
		} else {
			log.Printf("WARN 内部令牌续签失败，改为 AK/SK 全量换发 | err=%v", err)
			internalTok.refresh = ""
		}
	}
	internalTok.access = ""
	return issueInternalToken()
}

// needRenew 提前续签判定：剩余时长低于总时长 20% 或低于 60s
func needRenew(now time.Time) bool {
	left := internalTok.accessExp.Sub(now)
	if left <= renewMinLeft {
		return true
	}
	if internalTok.accessTTL <= 0 {
		return false
	}
	return left <= time.Duration(float64(internalTok.accessTTL)*renewRatio)
}

// store 写入缓存（调用方必须已持锁）
func (s *internalTokenState) store(data internalTokenResp) error {
	if data.Access_Token == "" {
		return errors.New("用户服务未返回内部短令牌")
	}
	s.access = data.Access_Token
	s.accessTTL = time.Duration(data.Expires_In) * time.Second
	s.accessExp = time.Now().Add(s.accessTTL)
	if data.Refresh_Token != "" {
		s.refresh = data.Refresh_Token
		s.refreshExp = time.Now().Add(time.Duration(data.Refresh_Expires) * time.Second)
	}
	return nil
}

// issueInternalToken AK/SK 签名调 /internal/token 全量换票（调用方必须已持锁）
func issueInternalToken() error {
	resp, err := doRequest(PathInternalToken, nil, true, false)
	if err != nil {
		return fmt.Errorf("AK/SK 换发内部令牌失败: %w", err)
	}
	if resp.Code != 200 {
		return fmt.Errorf("AK/SK 换发内部令牌失败 code=%d msg=%s", resp.Code, resp.Msg)
	}
	var out internalTokenResp
	if len(resp.Data) > 0 {
		if err := json.Unmarshal(resp.Data, &out); err != nil {
			return fmt.Errorf("解析内部令牌数据失败: %w", err)
		}
	}
	if err := internalTok.store(out); err != nil {
		return err
	}
	log.Printf("INFO 内部令牌已换发 | access_exp=%s | refresh_exp=%s",
		internalTok.accessExp.Format(time.RFC3339), internalTok.refreshExp.Format(time.RFC3339))
	return nil
}

// refreshInternalToken 内部长令牌续签（调用方必须已持锁）
func refreshInternalToken() error {
	resp, err := doRequest(PathInternalTokenRefresh, nil, false, true)
	if err != nil {
		return fmt.Errorf("续签内部令牌失败: %w", err)
	}
	if resp.Code != 200 {
		return fmt.Errorf("续签内部令牌失败 code=%d msg=%s", resp.Code, resp.Msg)
	}
	var out internalTokenResp
	if len(resp.Data) > 0 {
		if err := json.Unmarshal(resp.Data, &out); err != nil {
			return fmt.Errorf("解析续签数据失败: %w", err)
		}
	}
	return internalTok.store(out)
}

// ======== HTTP 调用 ========

// doRequest 发起一次内部 POST：
//   - withHMAC=true：带 AK/SK 签名（换票入口 /internal/token）；
//   - withRefresh=true：带内部长令牌（续签入口）；
//   - 两者皆 false：带内部短令牌（其余内部接口）。
//
// HTTP 401 返回 *internalAuthError，供上层重换令牌后重试。
func doRequest(path string, body []byte, withHMAC, withRefresh bool) (userServiceResp, error) {
	var out userServiceResp

	base := strings.TrimRight(strings.TrimSpace(config.Config.USER_API.BaseURL), "/")
	if base == "" {
		return out, errors.New("USER_API.base_url 未配置")
	}

	req, err := http.NewRequest(http.MethodPost, base+path, bytes.NewReader(body))
	if err != nil {
		return out, fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	switch {
	case withHMAC:
		ak := strings.TrimSpace(config.Config.USER_API.AccessKey)
		sk := strings.TrimSpace(config.Config.USER_API.SecretKey)
		if ak == "" || sk == "" {
			return out, errors.New("USER_API.access_key / secret_key 未配置")
		}
		sign := hmacSignature(sk, time.Now().Unix(), path, body)
		req.Header.Set(HeaderAccessKey, ak)
		req.Header.Set(HeaderTimestamp, sign.timestamp)
		req.Header.Set(HeaderNonce, sign.nonce)
		req.Header.Set(HeaderSignature, sign.value)
	case withRefresh:
		req.Header.Set(HeaderRefreshToken, internalTok.refresh)
	default:
		req.Header.Set(HeaderAccountToken, internalTok.access)
	}

	resp, err := userServiceHTTP.Do(req)
	if err != nil {
		return out, fmt.Errorf("请求用户服务失败: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return out, fmt.Errorf("读取用户服务响应失败: %w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return out, &internalAuthError{msg: "用户服务拒绝内部凭证: " + strings.TrimSpace(string(raw))}
	}
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("用户服务返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("解析用户服务响应失败: %w", err)
	}
	return out, nil
}

// userServiceCall POST JSON 到用户服务内部接口（自动携带内部短令牌）。
// 内部令牌被判 401 时强制重换一次并重试；其余错误原样上抛。
func userServiceCall(path string, body any) (userServiceResp, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return userServiceResp{}, fmt.Errorf("序列化请求失败: %w", err)
	}

	resp, err := userServiceCallOnce(path, payload)
	if err == nil {
		return resp, nil
	}
	var authErr *internalAuthError
	if !errors.As(err, &authErr) {
		return resp, err
	}

	log.Printf("WARN 内部令牌被用户服务拒绝，强制重换令牌后重试 | path=%s | err=%v", path, err)
	if e2 := ensureInternalToken(true); e2 != nil {
		return resp, fmt.Errorf("重新换发内部令牌失败: %w", e2)
	}
	return userServiceCallOnce(path, payload)
}

// userServiceCallOnce 单次尝试：先保证有令牌，再用短令牌发起请求。
func userServiceCallOnce(path string, payload []byte) (userServiceResp, error) {
	if err := ensureInternalToken(false); err != nil {
		return userServiceResp{}, err
	}
	return doRequest(path, payload, false, false)
}

// ======== 内部接口封装 ========

// userServiceCheck 令牌校验 + 自动 RBAC。
// 返回 code/msg 与主体身份；err 仅表示调用失败（网络/协议），业务拒绝不算 error。
func userServiceCheck(token, ip, method, path string) (code int, msg string, userId uint, accessKey string, err error) {
	resp, err := userServiceCall(PathInternalAuthCheck, ginH{
		"token":  token,
		"ip":     ip,
		"method": method,
		"path":   path,
	})
	if err != nil {
		return 0, "", 0, "", err
	}
	var data struct {
		User_Id    uint   `json:"user_id"`
		Access_Key string `json:"access_key"`
		Allowed    bool   `json:"allowed"`
	}
	if len(resp.Data) > 0 {
		if err := json.Unmarshal(resp.Data, &data); err != nil {
			return 0, "", 0, "", fmt.Errorf("解析鉴权数据失败: %w", err)
		}
	}
	return resp.Code, resp.Msg, data.User_Id, data.Access_Key, nil
}

// userServiceRbacCheck 显式权限判定（媒体下载等特殊路由）
func userServiceRbacCheck(userId uint, resource, action string) (allowed bool, reason string, err error) {
	resp, err := userServiceCall(PathInternalRbacCheck, ginH{
		"user_id":  userId,
		"resource": resource,
		"action":   action,
	})
	if err != nil {
		return false, "", err
	}
	if resp.Code != 200 {
		var data struct {
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal(resp.Data, &data)
		return false, data.Reason, nil
	}
	return true, "", nil
}

// userServiceLogAdd 把一行操作日志上报用户服务落库（调用方负责异步）
func userServiceLogAdd(row mysql.Log_Row) error {
	resp, err := userServiceCall(PathInternalLogAdd, ginH{
		"type":     row.Type,
		"operate":  row.Operate,
		"operator": row.Operator,
		"content":  row.Content,
		"ip":       row.Ip,
		// 带事件原时间：本地补报（超时重发）时审计时间不漂移到补报时刻
		"create_time": row.Create_Time.Format(time.RFC3339),
	})
	if err != nil {
		return err
	}
	if resp.Code != 200 {
		return fmt.Errorf("用户服务写日志失败 code=%d msg=%s", resp.Code, resp.Msg)
	}
	return nil
}

// ======== HMAC 签名 ========

// signResult 一次签名的三个头值
type signResult struct {
	timestamp string
	nonce     string
	value     string
}

// hmacSignature 复刻用户服务 hmacSign：timestamp + nonce + path + body 顺序写入 HMAC-SHA256，小写 hex。
// 时间戳用入参而非函数内取 now，保证签名与重试窗口判断用同一个时钟点。
func hmacSignature(secretKey string, nowUnix int64, path string, body []byte) signResult {
	ts := strconv.FormatInt(nowUnix, 10)
	nonce, err := security.GenKey(nonceBytes)
	if err != nil {
		// 系统随机源异常时签名本身无从保证，直接 panic 比发出可预测的 nonce 安全
		panic("生成 nonce 失败: " + err.Error())
	}

	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write([]byte(ts))
	mac.Write([]byte(nonce))
	mac.Write([]byte(path))
	mac.Write(body)

	return signResult{timestamp: ts, nonce: nonce, value: hex.EncodeToString(mac.Sum(nil))}
}

// ginH 轻量 JSON map（避免为一个客户端文件引入 gin 依赖，语义与 gin.H 一致）
type ginH map[string]any
