/*
* 日期: 2026.11.22
* 作用: Web API 路由注册入口。核心服务提供基础登录用户、权限管理、操作日志、媒体文件与组态画面：
*       鉴权（登录/登出/刷新）、登录用户管理、RBAC 权限管理、操作日志查询/清理、
*       媒体管理（RustFS）、组态管理（工程/画面/采集器令牌）。
 */
package handler

import (
	"github.com/gin-gonic/gin"
)

func gui_api(r *gin.Engine) {
	// 鉴权相关 API（登录/登出/刷新，这三条由中间件按路径豁免；其余业务接口 共用鉴权中间件）
	auth_api_register(r)

	// 登录用户（user_account）管理 API（受鉴权中间件保护）
	user_api_register(r)

	// RBAC 权限管理 API（角色/权限字典/绑定，受鉴权 + 权限中间件保护）
	rbac_admin_api_register(r)

	// 操作日志查询/清理 API（log_operate 单表）
	log_api_register(r)

	// 服务间内部接口（Core 等资源服务调用：令牌校验 / 权限判定 / 日志落库）
	internal_api_register(r)
}
