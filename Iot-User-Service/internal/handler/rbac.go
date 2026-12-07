/*
* 日期: 2026.11.22
* 作用: RBAC 权限校验接入层。紧随统一鉴权之后由 Rbac_Middleware 承接：读取鉴权写入上下文的主体身份
*       （Log_Source_User→业务用户 id），把请求路径映射为资源主题后调用校验入口。
*       恒拦截：判定拒绝一律 403（校验自身故障 520 fail-closed）、缺主体 401。
*       核心服务为"基础登录用户 + 权限管理"，仅接口级 topic 授权（主题形如 /config/user/query、
*       /config/rbac/role/add、/config/log/del）；采集器里的实例级(资源行 id)授权在 Core 无对应业务模块，
*       引擎能力(service/rbac 的 Can/ScopeAll/FilterIds)保留但不在此接线。
 */

package handler

import (
	"log"
	"strings"
	"user/internal/repo/mysql"
	rbacsvc "user/internal/service/rbac"

	"github.com/gin-gonic/gin"
)

// ============================================================
// 路由映射：把 HTTP 请求解析为资源主题
// ============================================================

// ApiPrefix 业务 API 统一前缀；资源主题由此前缀之后的路径段构成。
const ApiPrefix = "/api/v1.0"

// resourceTopic 由请求路径得到资源主题，如 "/api/v1.0/config/user/query" → "/config/user/query"。
func resourceTopic(path string) string {
	return strings.TrimPrefix(path, ApiPrefix)
}

// actionFromPath 依据路径动词推断动作。判断顺序体现优先级（先匹配更具体的动词）。
// 注：action 维度已废弃，仅作日志展示，不参与 RBAC 匹配。
func actionFromPath(path string) string {
	switch {
	case strings.Contains(path, "/del"):
		return "delete"
	case containsAny(path, "/set", "/add", "/update"):
		return "edit"
	case containsAny(path, "/query", "/count", "/search", "/info"):
		return "view"
	default:
		// 兜底按 view：未知接口不自动放行，需显式授予 view（或 *）权限
		return "view"
	}
}

// containsAny 判断 s 是否包含子串列表中的任意一个。
func containsAny(s string, subs ...string) bool {
	for _, s2 := range subs {
		if strings.Contains(s, s2) {
			return true
		}
	}
	return false
}

// rbacExemptPath 不需要 RBAC 中间件判定的路径。
//   - 内部接口：由 Internal_Middleware 单独校验内部令牌；
//   - 媒体下载：权限沿用 config:media:url，由 api_media_download 在 handler 内显式校验。
//
// 鉴权不放宽：这些路径仍要 F-User-accountToken 访问令牌（内部接口除外）。
func rbacExemptPath(method, path string) bool {
	if strings.HasPrefix(path, PathInternalPrefix) {
		return true
	}
	switch path {
	case PathMediaDownload:
		return true
	}
	return false
}

// ============================================================
// 权限校验中间件（须注册在 Auth_Middleware 之后，依赖其写入的主体上下文）
// ============================================================

// Rbac_Middleware 权限校验中间件。
func Rbac_Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		path := ctx.Request.URL.Path
		// 登录/登出/刷新等免鉴权路径同时免权限校验；媒体换票登录即可；
		// 非业务前缀（如静态页）不参与
		if authExemptPath(ctx.Request.Method, path) || rbacExemptPath(ctx.Request.Method, path) || !strings.HasPrefix(path, ApiPrefix) {
			ctx.Next()
			return
		}

		// 主体身份由鉴权中间件写入；拿不到说明异常，兜底拒绝
		srcVal, hasSrc := ctx.Get(CtxKeyLogSource)
		idVal, hasId := ctx.Get(CtxKeyLogAccount)
		if !hasSrc || !hasId {
			ctx.Set("Response", []any{401, "缺少鉴权主体"})
			ctx.Abort()
			return
		}
		src := srcVal.(mysql.Log_Source)
		subjectId := idVal.(uint)

		resource := resourceTopic(path)
		action := actionFromPath(path)

		d, err := rbacsvc.CheckUser(subjectId, resource, action, nil)

		if err != nil {
			// 校验自身故障：从严拒绝（fail-closed）
			log.Printf("ERROR RBAC 校验异常 | src=%s id=%d | %s %s | err=%v", src, subjectId, action, resource, err)
			ctx.Set("Response", []any{520, "权限校验暂时不可用"})
			ctx.Abort()
			return
		}

		if !d.Allowed {
			log.Printf("WARN RBAC 拒绝 | src=%s id=%d | %s %s | reason=%s", src, subjectId, action, resource, d.Reason)
			ctx.Set("Response", []any{403, "无权限访问该资源"})
			ctx.Abort()
			return
		}

		ctx.Next()
	}
}
