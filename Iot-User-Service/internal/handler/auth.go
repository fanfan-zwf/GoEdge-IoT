/*
* 日期: 2026.11.22
* 作用: 统一鉴权（自定义请求头通路，不使用 Authorization）。核心服务面向网页登录用户，
*       采集器的服务间 HMAC-SHA256(AK/SK) 签名通路在此不适用，已整体移除。
*       访问令牌（短）放 F-User-accountToken 请求头，刷新令牌（长）放 F-User-refreshToken 请求头；
*       不读 Cookie：组态图片与媒体下载都由前端 XHR 带令牌头发起（`<image>` 带不了头，
*       就用全局 axios 拉成 blob 再渲染），Cookie 这条隐式通道已彻底移除。
*       鉴权中间件解析访问令牌头，命中 Redis 会话后校验 IP 一致性，
*       通过后把 access_key 与主体身份写入上下文，供后续 RBAC 中间件与业务代码复用。
*       同时提供账号密码登录、退出登录、刷新令牌三个接口（这三条按路径豁免鉴权）。
*       令牌以 JSON 形式绑定客户端 IP 与 User-Agent，请求时校验 IP 一致，不一致则当前账号全部退出。
 */
package handler

import (
	"log"
	"net"
	"strings"
	"time"
	"user/internal/repo/mysql"
	"user/internal/repo/redis"
	rbacsvc "user/internal/service/rbac"
	"user/pkg/security"

	"github.com/gin-gonic/gin"
)

// ======== 鉴权相关常量 ========
const (
	// Gin 上下文键：校验通过后写入的 access_key，后续业务代码统一读取
	CtxKeyAccessKey = "Access_Key"

	// 请求头（前端长短令牌，均走自定义头，不使用 Authorization）
	HeaderAccountToken = "F-User-accountToken" // 访问令牌（短）
	HeaderRefreshToken = "F-User-refreshToken" // 刷新令牌（长）

	// 免鉴权路由（登录 / 登出 / 刷新）
	PathLogin   = "/api/v1.0/auth/login"
	PathLogout  = "/api/v1.0/auth/logout"
	PathRefresh = "/api/v1.0/auth/refresh-token"
	// 媒体下载：必须登录（不豁免鉴权），RBAC 由 handler 显式校验 config:media:url 权限。
	PathMediaDownload = "/api/v1.0/config/media/download"

	// GenKey 生成 token 使用的随机字节数
	Token_Bytes = 32
)

// ======== 统一鉴权中间件 ========

// Auth_Middleware 识别前端访问令牌：
// F-User-accountToken: {access_token} —— 去 Redis 校验会话，命中后校验签发 IP 与当前请求 IP 一致，
// 不一致则视为会话异常，将该账号全部令牌立即失效。
//
// 校验成功后把 access_key 写入上下文（CtxKeyAccessKey），并登记操作者身份（供日志与 RBAC 主体），
// 供后续权限判断与业务代码复用。
func Auth_Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		// 免鉴权路径直接放行
		if authExemptPath(ctx.Request.Method, ctx.Request.URL.Path) {
			ctx.Next()
			return
		}

		// ---- 访问令牌（F-User-accountToken）----
		token := accountToken(ctx)
		if token == "" {
			ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
			ctx.Abort()
			return
		}

		info, ok, err := redis.Auth_Access_Token_Get(token)
		if err != nil {
			ctx.Set("Response", []any{521, "鉴权服务暂时不可用"})
			ctx.Abort()
			return
		}
		if !ok {
			ctx.Set("Response", []any{401, "访问令牌无效或已过期"})
			ctx.Abort()
			return
		}
		// IP 一致性校验：与签发时不一致则视为会话异常，该账号全部令牌立即失效
		if ipChanged(info.IP, ctx.ClientIP()) {
			if err := redis.Auth_Account_Token_Logout(info.Access_Key); err != nil {
				log.Printf("WARN 账号全量登出失败 access_key=%s: %v", info.Access_Key, err)
			}
			ctx.Set("Response", []any{401, "登录 IP 已变化，该账号已全部退出，请重新登录"})
			ctx.Abort()
			return
		}
		// 主体 id 于登录/刷新时写入令牌，请求期直接取用，不再查库
		//（禁用/删除用户于 access 令牌自然过期或下次 refresh 时生效）
		ctx.Set(CtxKeyAccessKey, info.Access_Key)
		setLogActor(ctx, mysql.Log_Source_User, info.User_Id) // 操作日志归属 + RBAC 主体：登录用户
		ctx.Next()
	}
}

// ======== 鉴权处理器 ========

// loginRequest 账号密码登录请求
type loginRequest struct {
	AccessKey string `json:"access_key"`
	Password  string `json:"password"`
}

// api_auth_login 账号密码登录：校验 access_key + bcrypt 密码，成功后下发 access/refresh token
func api_auth_login(ctx *gin.Context) {
	var req loginRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}
	if req.AccessKey == "" || req.Password == "" {
		ctx.Set("Response", []any{417, "用户名和密码不能为空"})
		return
	}

	acc, found, err := mysql.User__Query_By_Access_Key(req.AccessKey)
	if err != nil {
		ctx.Set("Response", []any{520, err.Error()})
		return
	}
	// 用户名不存在、未设置登录密码、或密码错误，统一返回模糊提示，避免账号枚举
	if !found || acc.Login_Pwd_Hash == "" || !security.VerifyPassword(acc.Login_Pwd_Hash, req.Password) {
		ctx.Set("Response", []any{401, "用户名或密码错误"})
		return
	}
	if denyResp := userStatusDeny(acc); denyResp != nil {
		ctx.Set("Response", denyResp)
		return
	}

	accessToken, err := security.GenKey(Token_Bytes)
	if err != nil {
		ctx.Set("Response", []any{500, "生成访问令牌失败"})
		return
	}
	refreshToken, err := security.GenKey(Token_Bytes)
	if err != nil {
		ctx.Set("Response", []any{500, "生成刷新令牌失败"})
		return
	}

	accessTTL := time.Duration(acc.Access_Token_TTL)
	refreshTTL := time.Duration(acc.Refresh_Token_TTL)
	// 令牌绑定当前请求的客户端 IP 与 User-Agent，后续请求会校验 IP 一致性
	session := newTokenInfo(ctx, acc.Id, acc.Access_Key)
	if err := redis.Auth_Access_Token_Add(accessToken, session, accessTTL); err != nil {
		ctx.Set("Response", []any{521, "写入访问令牌失败"})
		return
	}
	if err := redis.Auth_Refresh_Token_Add(refreshToken, session, refreshTTL); err != nil {
		ctx.Set("Response", []any{521, "写入刷新令牌失败"})
		return
	}

	// 绝不返回 login_pwd_hash
	logLogin(ctx, mysql.Log_Source_User, acc.Id, acc.Access_Key, gin.H{"action": "password_login"}) // 登陆成功写日志（异步，失败不影响响应）
	// 回填前端菜单/按钮可见性所需的角色码与权限码（仅供 UI；API 级拦截仍由 RBAC 中间件独立裁决）。
	// 取数失败不阻断登录，降级为空集合（前端仅显示不受控菜单，按钮自然隐藏）。
	rbacRoles, rbacPerms, rbacErr := rbacsvc.SubjectAuth(acc.Id)
	if rbacErr != nil {
		log.Printf("WARN 登录回填 RBAC 权限失败(降级为空) | user=%d | err=%v", acc.Id, rbacErr)
		rbacRoles, rbacPerms = []string{}, []string{}
	}
	ctx.Set("Response", []any{200, "ok", gin.H{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"token_type":    "Bearer",
		"expires_in":    int64(time.Duration(acc.Access_Token_TTL).Seconds()), // access_token 有效期（秒）
		"access_key":    acc.Access_Key,
		"roles":         rbacRoles,
		"permissions":   rbacPerms,
	}})
}

// logoutRequest 登出请求（可选携带 refresh_token，以便一并使其失效）
type logoutRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// api_auth_logout 退出登录：使当前访问令牌（取自 F-User-accountToken）及刷新令牌
// （优先取自 F-User-refreshToken 请求头，兼容旧客户端的请求体）在服务端立即失效。
// 采用尽力而为策略：即使令牌已过期或 body 为空也返回成功，便于前端无条件清理本地状态。
func api_auth_logout(ctx *gin.Context) {
	var (
		info    redis.Auth_Token_Info
		hasInfo bool
	)
	access := accountToken(ctx)
	if access != "" {
		// 先取会话信息再删：登出路由不走鉴权中间件，日志的操作人只能从令牌里解析
		if got, ok, _ := redis.Auth_Access_Token_Get(access); ok {
			info, hasInfo = got, true
		}
		_ = redis.Auth_Access_Token_Del(access)
	}
	// 刷新令牌优先读请求头；为空时回退请求体，兼容旧客户端
	refresh := strings.TrimSpace(ctx.GetHeader(HeaderRefreshToken))
	var req logoutRequest
	if refresh == "" {
		_ = ctx.ShouldBindJSON(&req) // 允许空 body，忽略解析错误
		refresh = strings.TrimSpace(req.RefreshToken)
	}
	if refresh != "" {
		_ = redis.Auth_Refresh_Token_Del(refresh)
	}
	if hasInfo {
		logLogout(ctx, mysql.Log_Source_User, info.User_Id, info.Access_Key, gin.H{
			"action":       "logout",
			"with_refresh": refresh != "",
		})
	}
	ctx.Set("Response", []any{200, "ok"})
}

// refreshRequest 刷新令牌请求
type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// api_auth_refresh 刷新 access_token：校验刷新令牌后轮换（旧 refresh 失效，发新 access/refresh）。
// 刷新令牌优先读 F-User-refreshToken 请求头，为空时回退请求体 refresh_token，兼容旧客户端。
func api_auth_refresh(ctx *gin.Context) {
	refresh := strings.TrimSpace(ctx.GetHeader(HeaderRefreshToken))
	var req refreshRequest
	if refresh == "" {
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.Set("Response", []any{417, "请求格式不对"})
			return
		}
		refresh = strings.TrimSpace(req.RefreshToken)
	}
	if refresh == "" {
		ctx.Set("Response", []any{417, "缺少刷新令牌（" + HeaderRefreshToken + " 请求头）"})
		return
	}

	info, ok, err := redis.Auth_Refresh_Token_Get(refresh)
	if err != nil {
		ctx.Set("Response", []any{521, "鉴权服务暂时不可用"})
		return
	}
	if !ok {
		ctx.Set("Response", []any{401, "刷新令牌无效或已过期"})
		return
	}
	// IP 一致性校验：与签发时不一致则不轮换，直接将该账号全部令牌失效
	if ipChanged(info.IP, ctx.ClientIP()) {
		if err := redis.Auth_Account_Token_Logout(info.Access_Key); err != nil {
			log.Printf("WARN 账号全量登出失败 access_key=%s: %v", info.Access_Key, err)
		}
		ctx.Set("Response", []any{401, "登录 IP 已变化，该账号已全部退出，请重新登录"})
		return
	}
	accessKey := info.Access_Key

	acc, found, err := mysql.User__Query_By_Access_Key(accessKey)
	if err != nil {
		ctx.Set("Response", []any{520, err.Error()})
		return
	}
	if !found {
		ctx.Set("Response", []any{401, "账号不存在"})
		return
	}
	if denyResp := userStatusDeny(acc); denyResp != nil {
		ctx.Set("Response", denyResp)
		return
	}

	newAccess, err := security.GenKey(Token_Bytes)
	if err != nil {
		ctx.Set("Response", []any{500, "生成访问令牌失败"})
		return
	}
	newRefresh, err := security.GenKey(Token_Bytes)
	if err != nil {
		ctx.Set("Response", []any{500, "生成刷新令牌失败"})
		return
	}

	accessTTL := time.Duration(acc.Access_Token_TTL)
	refreshTTL := time.Duration(acc.Refresh_Token_TTL)
	// 轮换时以当前请求环境重新绑定会话信息
	session := newTokenInfo(ctx, acc.Id, acc.Access_Key)
	if err := redis.Auth_Access_Token_Add(newAccess, session, accessTTL); err != nil {
		ctx.Set("Response", []any{521, "写入访问令牌失败"})
		return
	}
	if err := redis.Auth_Refresh_Token_Add(newRefresh, session, refreshTTL); err != nil {
		ctx.Set("Response", []any{521, "写入刷新令牌失败"})
		return
	}
	// 轮换：旧刷新令牌失效
	if err := redis.Auth_Refresh_Token_Del(refresh); err != nil {
		log.Printf("WARN 删除旧刷新令牌失败: %v", err)
	}
	// 令牌续期也是一次登陆事件（不记则只能看到首次登录，看不出会话一直活着）
	logLogin(ctx, mysql.Log_Source_User, acc.Id, acc.Access_Key, gin.H{"action": "refresh_token"})

	ctx.Set("Response", []any{200, "ok", gin.H{
		"access_token":  newAccess,
		"refresh_token": newRefresh,
		"token_type":    "Bearer",
		"expires_in":    int64(time.Duration(acc.Access_Token_TTL).Seconds()),
		"access_key":    acc.Access_Key,
	}})
}

// ======== 内部辅助函数 ========

// auth_api_register 注册鉴权路由（这三条被中间件按路径豁免）
func auth_api_register(r *gin.Engine) {
	r.POST(PathLogin, api_auth_login)
	r.POST(PathLogout, api_auth_logout)
	r.POST(PathRefresh, api_auth_refresh)
}

// authExemptPath 判断是否为免鉴权路径。
// 登录/登出/刷新本身就是发凭证的入口；媒体直读 /raw 凭 URL 内的 HMAC 签名自证；
// /internal/ 前缀由 Internal_Middleware 单独校验内部令牌。
// 下载不豁免：它要结合登录主体做权限校验，没有令牌直接 401。
func authExemptPath(method, path string) bool {
	if strings.HasPrefix(path, PathInternalPrefix) {
		return true
	}
	switch path {
	case PathLogin, PathLogout, PathRefresh:
		return true
	}
	return false
}

// accountToken 取访问令牌：只认 F-User-accountToken 头，无则返回空串。
// 不读 Cookie：图片/下载都改由前端 XHR 带令牌头发起（`<image>` 带不了头，
// 就用全局 axios 拉成 blob 再渲染），Cookie 这条隐式通道已彻底移除。
// 兼容值里带 "Bearer " 前缀的写法，便于旧客户端平滑迁移。
func accountToken(ctx *gin.Context) string {
	v := strings.TrimSpace(ctx.GetHeader(HeaderAccountToken))
	const prefix = "Bearer "
	if len(v) > len(prefix) && strings.EqualFold(v[:len(prefix)], prefix) {
		v = strings.TrimSpace(v[len(prefix):])
	}
	return v
}

// newTokenInfo 构造令牌在 Redis 中的会话绑定信息（主体 id + 归属账号 + 当前请求的客户端 IP / User-Agent + 签发时间）
func newTokenInfo(ctx *gin.Context, userId uint, accessKey string) redis.Auth_Token_Info {
	return redis.Auth_Token_Info{
		User_Id:    userId,
		Access_Key: accessKey,
		IP:         normalizeIP(ctx.ClientIP()),
		User_Agent: ctx.Request.UserAgent(),
		Issued_At:  time.Now(), // 序列化由 time.Time 接管，为 RFC3339Nano（保留完整精度，不做截断）
	}
}

// normalizeIP 统一 IP 文本形式，使 ::ffff:127.0.0.1 与 127.0.0.1 等等价写法归一；无法解析则原样返回
func normalizeIP(s string) string {
	s = strings.TrimSpace(s)
	if ip := net.ParseIP(s); ip != nil {
		return ip.String()
	}
	return s
}

// ipChanged 判断令牌签发时的 IP 与当前请求是否不一致（任一侧为空时跳过校验，兼容历史令牌与代理取不到 IP 的情况）
func ipChanged(bound, current string) bool {
	b, c := normalizeIP(bound), normalizeIP(current)
	return b != "" && c != "" && b != c
}

// userStatusDeny 校验登录用户是否启用且未过期；通过返回 nil，否则返回标准 Response 载荷
func userStatusDeny(acc mysql.User_type) []any {
	if acc.Enable != 1 {
		return []any{403, "账号已禁用"}
	}
	if !acc.Expire_At.IsZero() && time.Now().After(acc.Expire_At) {
		return []any{403, "账号已过期"}
	}
	return nil
}
