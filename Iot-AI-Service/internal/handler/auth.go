/*
* 日期: 2026.12.07
* 作用: 统一鉴权中间件（AI 服务侧）。
*
*       AI 服务没有自己的用户库与权限库：解析 F-User-accountToken 访问令牌后，
*       把「令牌 + 客户端 IP + 方法 + 完整路径」转发给用户服务的
*       /internal/auth/check，由其完成令牌校验、IP 一致性与 RBAC 判定。
*       通过后把 access_key 与 user_id 写入上下文，供会话归属与审计复用。
*
*       注意：本中间件不读取请求体（SSE 请求体留给业务 handler 解码）。
 */

package handler

import (
	"log"
	"strings"

	"github.com/gin-gonic/gin"
)

// ======== 鉴权相关常量 ========
const (
	// Gin 上下文键：校验通过后写入的主体身份
	CtxKeyAccessKey = "Access_Key"
	CtxKeyUserID    = "User_Id"

	// 请求头（前端访问令牌，均走自定义头，不使用 Authorization）
	HeaderAccountToken = "F-User-accountToken" // 访问令牌（短）

	// ApiPrefix 业务 API 统一前缀（资源主题在用户服务侧按此前缀截取）
	ApiPrefix = "/api/v1.0"
)

// authExemptPaths 免登录路径（精确匹配）：分享查看需要匿名访问，其余一律过令牌校验。
var authExemptPaths = map[string]struct{}{
	ApiPrefix + "/ai/share/view": {},
}

// Auth_Middleware 识别前端访问令牌：F-User-accountToken: {access_token}。
// 令牌校验、IP 一致性与 RBAC 判定全部委托用户服务的一次内部调用完成：
//   - 令牌无效 / IP 变化 → 401；
//   - 无权限 → 403；
//   - 用户服务不可用 → 520（fail-closed）。
//
// 唯一豁免：/ai/share/view（匿名只读查看分享，按 IP 限流），仅此精确路径免登录。
func Auth_Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if _, exempt := authExemptPaths[ctx.Request.URL.Path]; exempt {
			ctx.Next()
			return
		}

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
			// 用户服务内部故障（52x）统一映射为 520，保持 fail-closed 语义
			ctx.Set("Response", []any{520, msg})
			ctx.Abort()
			return
		}

		ctx.Set(CtxKeyAccessKey, accessKey)
		ctx.Set(CtxKeyUserID, userId)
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

// currentUserID 取中间件写入的 user_id（未通过鉴权时为 0）。
func currentUserID(ctx *gin.Context) uint64 {
	if v, ok := ctx.Get(CtxKeyUserID); ok {
		if id, ok := v.(uint64); ok {
			return id
		}
	}
	return 0
}
