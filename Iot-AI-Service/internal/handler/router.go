/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: AI 接口路由注册。
*
*       全部接口都挂在统一鉴权中间件之后（server.go 里 r.Use(Auth_Middleware())），
*       唯一豁免 /ai/share/view（匿名只读查看分享，按 IP 限流）。
*       SSE 的 /ai/chat 也要先过用户服务的 /internal/auth/check。
*       主题与权限条目一一对应（见 Iot-User-Service/deploy/iot-user-server.sql）：
*         /ai/chat/#                ai:chat（含 /ai/chat、/chat/attach、/chat/stop）
*         /ai/conversation/query    ai:conversation:query
*         /ai/conversation/messages ai:conversation:messages
*         /ai/conversation/del      ai:conversation:del
*         /ai/conversation/fork     ai:conversation:fork
*         /ai/conversation/share/#  ai:conversation:share（含 /share 与 /share/cancel）
*         /ai/feedback/add          ai:feedback:add
*         /ai/share/view            匿名（不鉴权、不验 RBAC）
*         /ai/tool/series           ai:chart（图表数据，仅开启 CHART.enabled 时可用）
*         /ai/status                ai:status
 */
package handler

import "github.com/gin-gonic/gin"

// ai_api_register 注册 AI 服务全部业务路由。
func ai_api_register(r *gin.Engine) {
	g := r.Group(ApiPrefix + "/ai")
	{
		g.POST("/chat", api_ai_chat)                                           // SSE 流式问答
		g.POST("/chat/attach", api_ai_chat_attach)                             // 切回会话：回放并续订阅
		g.POST("/chat/stop", api_ai_chat_stop)                                 // 主动停止后台生成
		g.POST("/conversation/query", api_ai_conversation_query)               // 会话列表
		g.POST("/conversation/messages", api_ai_conversation_messages)         // 会话消息
		g.POST("/conversation/del", api_ai_conversation_del)                   // 删除会话
		g.POST("/conversation/fork", api_ai_conversation_fork)                 // 在新对话中继续（复制最近 3 轮）
		g.POST("/conversation/share", api_ai_conversation_share)               // 生成/覆盖分享链接
		g.POST("/conversation/share/cancel", api_ai_conversation_share_cancel) // 取消分享
		g.POST("/feedback/add", api_ai_feedback_add)                           // 回答反馈
		g.POST("/share/view", api_ai_share_view)                               // 匿名只读查看分享
		g.POST("/tool/series", api_ai_tool_series)                             // 图表数据（按 traceId 取）
		g.GET("/status", api_ai_status)                                        // 服务状态
	}
}
