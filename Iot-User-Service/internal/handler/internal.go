/*
* 日期: 2026.12.05
* 作用: 服务间内部接口。用户服务独立部署后，Core 等资源服务不再直连本服务的 MySQL/Redis，
*       改为调用这里的接口完成请求级鉴权与审计落库：
*         - /internal/token：AK/SK HMAC 签名换发内部长短令牌（见 internal_token.go）；
*         - /internal/token/refresh：内部长令牌换新短令牌；
*         - /internal/auth/check：验访问令牌 + IP 一致性 + 自动 RBAC 判定（中间件用）；
*         - /internal/rbac/check：给定主体与资源主题做显式权限判定（Core 媒体下载等特殊路由用）；
*         - /internal/log/add：业务服务把操作日志上报到此落库（log_operate 归用户库）。
*       内部接口不认用户令牌：统一要求内部短令牌（F-User-accountToken，internal:* 域）；
*       换票入口要求 AK/SK 签名；长令牌续签要求内部长令牌（F-User-refreshToken）。
*       AK/SK 未配置时拒绝全部内部请求（fail-closed）。
 */

package handler

import (
	"net/http"
	"strings"
	"time"
	"user/internal/config"
	"user/internal/repo/mysql"
	"user/internal/repo/redis"
	rbacsvc "user/internal/service/rbac"

	"github.com/gin-gonic/gin"
)

// ======== 内部接口常量 ========
const (
	// PathInternalPrefix 内部接口统一前缀；Auth/RBAC 中间件按前缀豁免，由 Internal_Middleware 接管
	PathInternalPrefix = ApiPrefix + "/internal/"

	PathInternalAuthCheck = PathInternalPrefix + "auth/check" // 令牌校验 + 自动 RBAC
	PathInternalRbacCheck = PathInternalPrefix + "rbac/check" // 显式权限判定
	PathInternalLogAdd    = PathInternalPrefix + "log/add"    // 操作日志落库
)

// ======== 内部接口响应结构 ========
// 与对外 {Code,Msg,Data} 语义一致，但字段名小写、HTTP 状态恒 200：
// 调用方（Core）按 body.code 分支处理 401/403/52x，避免 4xx 被 HTTP 客户端当网络错误。

type internalResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data,omitempty"`
}

// ======== 路由注册与中间件 ========

// internal_api_register 注册内部接口（独立路由组，由 Internal_Middleware 按路径分通路校验）
func internal_api_register(r *gin.Engine) {
	g := r.Group(PathInternalPrefix, Internal_Middleware())
	g.POST("token", api_internal_token_issue)           // AK/SK 签名换发内部长短令牌
	g.POST("token/refresh", api_internal_token_refresh) // 内部长令牌续签
	g.POST("auth/check", api_internal_auth_check)
	g.POST("rbac/check", api_internal_rbac_check)
	g.POST("log/add", api_internal_log_add)
}

// Internal_Middleware 内部接口鉴权，按路径分三条通路：
//   - /internal/token：AK/SK HMAC-SHA256 签名（X-AccessKey/X-Timestamp/X-Nonce/X-Signature）；
//   - /internal/token/refresh：内部长令牌（F-User-refreshToken，internal:* 域）；
//   - 其余内部接口：内部短令牌（F-User-accountToken，internal:* 域）。
//
// 与用户会话（auth:* 域）完全隔离：用户令牌调内部接口、内部令牌调业务接口一律 401。
func Internal_Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		switch ctx.Request.URL.Path {
		case PathInternalToken:
			ak, msg, ok := internalHmacVerify(ctx)
			if !ok {
				ctx.AbortWithStatusJSON(http.StatusUnauthorized, internalResponse{Code: 401, Msg: msg})
				return
			}
			ctx.Set(CtxKeyInternalAccessKey, ak)
		case PathInternalTokenRefresh:
			refresh := strings.TrimSpace(ctx.GetHeader(HeaderRefreshToken))
			info, ok, err := redis.Internal_Refresh_Token_Get(refresh)
			if err != nil {
				ctx.AbortWithStatusJSON(http.StatusServiceUnavailable, internalResponse{Code: 521, Msg: "鉴权服务暂时不可用"})
				return
			} else if !ok {
				ctx.AbortWithStatusJSON(http.StatusUnauthorized, internalResponse{Code: 401, Msg: "内部刷新令牌无效或已过期"})
				return
			}
			ctx.Set(CtxKeyInternalRefresh, refresh)
			// 续签沿用原令牌记录的 AK；旧令牌（本功能上线前签发）无 AK 时回退默认配置
			ak := strings.TrimSpace(info.Access_Key)
			if ak == "" {
				ak = strings.TrimSpace(config.Config.INTERNAL.Access_Key)
			}
			ctx.Set(CtxKeyInternalAccessKey, ak)
		default:
			access := strings.TrimSpace(ctx.GetHeader(HeaderAccountToken))
			if _, ok, err := redis.Internal_Access_Token_Get(access); err != nil {
				ctx.AbortWithStatusJSON(http.StatusServiceUnavailable, internalResponse{Code: 521, Msg: "鉴权服务暂时不可用"})
				return
			} else if !ok {
				ctx.AbortWithStatusJSON(http.StatusUnauthorized, internalResponse{Code: 401, Msg: "内部令牌无效或已过期"})
				return
			}
		}
		ctx.Next()
	}
}

// ======== 令牌校验 + 自动 RBAC ========

// internalAuthCheckReq Core 中间件转发的请求上下文
type internalAuthCheckReq struct {
	Token  string `json:"token"`  // F-User-accountToken 访问令牌
	IP     string `json:"ip"`     // 请求方看到的客户端 IP（用于与签发时绑定 IP 比对）
	Method string `json:"method"` // HTTP 方法
	Path   string `json:"path"`   // 完整请求路径（含 /api/v1.0 前缀）
}

// internalAuthCheckData 校验通过后返回的主体身份
type internalAuthCheckData struct {
	User_Id    uint   `json:"user_id"`
	Access_Key string `json:"access_key"`
	Allowed    bool   `json:"allowed"`
	Reason     string `json:"reason,omitempty"`
}

// api_internal_auth_check 校验访问令牌并按请求路径做 RBAC 判定。
// 返回 code：200 通过；401 令牌无效 / IP 变化；403 无权限；417 请求格式不对；520/521 内部故障。
func api_internal_auth_check(ctx *gin.Context) {
	var req internalAuthCheckReq
	if err := ctx.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		ctx.JSON(http.StatusOK, internalResponse{Code: 417, Msg: "请求格式不对"})
		return
	}

	info, ok, err := redis.Auth_Access_Token_Get(req.Token)
	if err != nil {
		ctx.JSON(http.StatusOK, internalResponse{Code: 521, Msg: "鉴权服务暂时不可用"})
		return
	}
	if !ok {
		ctx.JSON(http.StatusOK, internalResponse{Code: 401, Msg: "访问令牌无效或已过期"})
		return
	}
	// IP 一致性校验：与签发时不一致则视为会话异常，该账号全部令牌立即失效
	if ipChanged(info.IP, req.IP) {
		_ = redis.Auth_Account_Token_Logout(info.Access_Key)
		ctx.JSON(http.StatusOK, internalResponse{Code: 401, Msg: "登录 IP 已变化，该账号已全部退出，请重新登录"})
		return
	}

	data := internalAuthCheckData{User_Id: info.User_Id, Access_Key: info.Access_Key}

	// 媒体换票/下载在 Core 侧由 handler 显式判权；非业务前缀不参与判定
	if rbacExemptPath(req.Method, req.Path) || !strings.HasPrefix(req.Path, ApiPrefix) {
		data.Allowed = true
		ctx.JSON(http.StatusOK, internalResponse{Code: 200, Msg: "ok", Data: data})
		return
	}

	d, err := rbacsvc.CheckUser(info.User_Id, resourceTopic(req.Path), actionFromPath(req.Path), nil)
	if err != nil {
		ctx.JSON(http.StatusOK, internalResponse{Code: 520, Msg: "权限校验暂时不可用"})
		return
	}
	if !d.Allowed {
		ctx.JSON(http.StatusOK, internalResponse{Code: 403, Msg: "无权限访问该资源"})
		return
	}
	data.Allowed = true
	ctx.JSON(http.StatusOK, internalResponse{Code: 200, Msg: "ok", Data: data})
}

// ======== 显式权限判定 ========

// internalRbacCheckReq 主体 + 资源主题 + 动作
type internalRbacCheckReq struct {
	User_Id  uint   `json:"user_id"`
	Resource string `json:"resource"` // 资源主题，如 /config/media/url
	Action   string `json:"action"`   // 动作，仅日志语义；空则按 view
}

// api_internal_rbac_check 显式权限判定（不验令牌，主体 id 由调用方保证来自可信鉴权结果）
func api_internal_rbac_check(ctx *gin.Context) {
	var req internalRbacCheckReq
	if err := ctx.ShouldBindJSON(&req); err != nil || req.User_Id == 0 || strings.TrimSpace(req.Resource) == "" {
		ctx.JSON(http.StatusOK, internalResponse{Code: 417, Msg: "请求格式不对"})
		return
	}
	action := strings.TrimSpace(req.Action)
	if action == "" {
		action = "view"
	}

	d, err := rbacsvc.CheckUser(req.User_Id, req.Resource, action, nil)
	if err != nil {
		ctx.JSON(http.StatusOK, internalResponse{Code: 520, Msg: "权限校验暂时不可用"})
		return
	}
	if !d.Allowed {
		ctx.JSON(http.StatusOK, internalResponse{Code: 403, Msg: "无权限访问该资源", Data: gin.H{"reason": d.Reason}})
		return
	}
	ctx.JSON(http.StatusOK, internalResponse{Code: 200, Msg: "ok", Data: gin.H{"allowed": true}})
}

// ======== 操作日志落库 ========

// internalLogAddReq 业务服务上报的一行操作日志
type internalLogAddReq struct {
	Type     mysql.Log_Type    `json:"type"`
	Operate  mysql.Log_Operate `json:"operate"`
	Operator string            `json:"operator"` // user:<id>
	Content  string            `json:"content"`  // 详情 JSON（调用方已剔除敏感值）
	Ip       string            `json:"ip"`
	// Create_Time 事件发生时间（RFC3339）；为空则取当前时间。
	// 业务服务本地补报（超时重发）时会带上原始时间，避免审计时间被改成补报时间。
	Create_Time string `json:"create_time"`
}

// api_internal_log_add 接收业务服务上报的操作日志并写入 log_operate
func api_internal_log_add(ctx *gin.Context) {
	var req internalLogAddReq
	if err := ctx.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Operator) == "" {
		ctx.JSON(http.StatusOK, internalResponse{Code: 417, Msg: "请求格式不对"})
		return
	}
	row := mysql.Log_Row{
		Type:        req.Type,
		Operate:     req.Operate,
		Operator:    req.Operator,
		Content:     req.Content,
		Ip:          req.Ip,
		Create_Time: logCreateTime(req.Create_Time),
	}
	if err := mysql.Log__Add(row); err != nil {
		ctx.JSON(http.StatusOK, internalResponse{Code: 520, Msg: err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, internalResponse{Code: 200, Msg: "ok"})
}

// logCreateTime 解析上报的事件时间：空值或格式不对时回退为当前时间
func logCreateTime(s string) time.Time {
	if s = strings.TrimSpace(s); s == "" {
		return time.Now()
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	return time.Now()
}
