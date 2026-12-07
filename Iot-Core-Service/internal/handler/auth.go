/*
* 日期: 2026.11.22（2026.12.05 拆分用户服务）
* 作用: 统一鉴权（资源服务侧）。登录/登出/刷新、登录用户与 RBAC 管理已迁到 Iot-User-Service，
*       本服务只保留请求级鉴权中间件：解析 F-User-accountToken 访问令牌，
*       调用用户服务内部接口 /internal/auth/check 完成令牌校验、IP 一致性与 RBAC 判定，
*       通过后把 access_key 与主体身份写入上下文，供操作日志与业务代码复用。
*       本服务不再直连用户的 Redis / MySQL：所有身份与权限事实以用户服务返回为准。
 */

package handler

import (
	"core/internal/repo/mysql"
	"log"
	"net"
	"strings"

	"github.com/gin-gonic/gin"
)

// ======== 鉴权相关常量 ========
const (
	// Gin 上下文键：校验通过后写入的 access_key，后续业务代码统一读取
	CtxKeyAccessKey = "Access_Key"

	// 请求头（前端访问令牌，均走自定义头，不使用 Authorization）
	HeaderAccountToken = "F-User-accountToken" // 访问令牌（短）

	// ApiPrefix 业务 API 统一前缀（资源主题在用户服务侧按此前缀截取）
	ApiPrefix = "/api/v1.0"
)

// ======== 统一鉴权中间件 ========

// Auth_Middleware 识别前端访问令牌：F-User-accountToken: {access_token}。
// 令牌校验、IP 一致性与 RBAC 判定全部委托用户服务的一次内部调用完成：
//   - 令牌无效 / IP 变化 → 401；
//   - 无权限 → 403；
//   - 用户服务不可用 → 520（fail-closed）。
//
// 校验成功后把 access_key 写入上下文（CtxKeyAccessKey），并登记操作者身份（供日志与业务代码），
// 主体身份直接使用用户服务返回的 user_id，不再回源查库。
func Auth_Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		token := accountToken(ctx)
		if token == "" {
			ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
			ctx.Abort()
			return
		}

		code, msg, userId, accessKey, err := userServiceCheck(token, ctx.ClientIP(), ctx.Request.Method, ctx.Request.URL.Path)
		if err != nil {
			log.Printf("ERROR 用户服务鉴权调用失败 path=%s: %v", ctx.Request.URL.Path, err)
			ctx.Set("Response", []any{520, "鉴权服务暂时不可用"})
			ctx.Abort()
			return
		}
		switch code {
		case 200:
			// 通过，继续业务
		case 401, 403:
			ctx.Set("Response", []any{code, msg})
			ctx.Abort()
			return
		default:
			// 用户服务内部故障（52x）统一映射为 520，保持原有 fail-closed 语义
			ctx.Set("Response", []any{520, msg})
			ctx.Abort()
			return
		}

		ctx.Set(CtxKeyAccessKey, accessKey)
		setLogActor(ctx, mysql.Log_Source_User, userId)
		ctx.Next()
	}
}

// accountToken 取访问令牌：只认 F-User-accountToken 头，无则返回空串。
// 兼容值里带 "Bearer " 前缀的写法，便于旧客户端平滑迁移。
func accountToken(ctx *gin.Context) string {
	v := strings.TrimSpace(ctx.GetHeader(HeaderAccountToken))
	const prefix = "Bearer "
	if len(v) > len(prefix) && strings.EqualFold(v[:len(prefix)], prefix) {
		v = strings.TrimSpace(v[len(prefix):])
	}
	return v
}

// normalizeIP 统一 IP 文本形式，使 ::ffff:127.0.0.1 与 127.0.0.1 等等价写法归一；无法解析则原样返回
func normalizeIP(s string) string {
	s = strings.TrimSpace(s)
	if ip := net.ParseIP(s); ip != nil {
		return ip.String()
	}
	return s
}
