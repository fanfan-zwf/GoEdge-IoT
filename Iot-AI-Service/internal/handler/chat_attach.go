/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 生成任务续传与停止。
*
*       POST /ai/chat/attach：切换会话回来后订阅仍在后台执行的任务，
*         先回放已产生的全部事件（status/reasoning/delta/reset），再继续实时接收；
*         任务已结束时按数据库快照补发一条 snapshot，再以 done/error/aborted 收尾。
*       POST /ai/chat/stop：主动停止后台任务（真正取消 Agent，落库 status=2），
*         而不是仅断开当前 SSE 连接。
*
*       两个接口都只能操作本人会话下的 assistant 消息。
 */
package handler

import (
	"ai/internal/repo/mysql"

	"context"
	"encoding/json"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

// aiChatMessageRequest /ai/chat/attach、/ai/chat/stop 的公共入参
type aiChatMessageRequest struct {
	MessageID uint64 `json:"messageId"`
}

// load_owned_assistant_message 取消息并校验：必须是 assistant，且会话属于当前用户。
// 校验失败时已写入标准 Response，调用方直接 return。
func load_owned_assistant_message(ctx *gin.Context, userID, messageID uint64) (mysql.Message_type, mysql.Conversation_type, bool) {
	dbCtx := ctx.Request.Context()
	msg, ok, err := mysql.Message_Get(dbCtx, messageID)
	if err != nil {
		log.Printf("ERROR 查询 AI 消息失败 messageId=%d: %v", messageID, err)
		ctx.Set("Response", []any{520, "查询消息失败"})
		return mysql.Message_type{}, mysql.Conversation_type{}, false
	}
	if !ok || msg.Role != "assistant" {
		ctx.Set("Response", []any{http.StatusNotFound, "消息不存在"})
		return mysql.Message_type{}, mysql.Conversation_type{}, false
	}

	conv, ok, err := mysql.Conversation_Get_By_Id(dbCtx, userID, msg.Conversation_Id)
	if err != nil {
		log.Printf("ERROR 校验消息归属失败 uid=%d messageId=%d: %v", userID, messageID, err)
		ctx.Set("Response", []any{520, "查询消息失败"})
		return mysql.Message_type{}, mysql.Conversation_type{}, false
	}
	if !ok {
		// 不区分 404 与 403，避免探测他人消息
		ctx.Set("Response", []any{http.StatusNotFound, "消息不存在"})
		return mysql.Message_type{}, mysql.Conversation_type{}, false
	}
	return msg, conv, true
}

// api_ai_chat_attach 订阅（或回放）一条回答的生成事件。
func api_ai_chat_attach(ctx *gin.Context) {
	userID := currentUserID(ctx)
	if userID == 0 {
		ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
		return
	}

	var req aiChatMessageRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}
	if req.MessageID == 0 {
		ctx.Set("Response", []any{417, "messageId 不能为空"})
		return
	}

	msg, conv, ok := load_owned_assistant_message(ctx, userID, req.MessageID)
	if !ok {
		return
	}

	set_sse_headers(ctx)
	if err := sse_event(ctx, "meta", gin.H{
		"conversationKey": conv.Conversation_Key,
		"messageId":       msg.Id,
		"model":           conv.Model_Used,
	}); err != nil {
		return
	}

	// 任务仍在内存中：回放历史事件并继续实时推送（客户端断开只结束本次订阅）
	if gen, live := get_generation(msg.Id); live {
		gen.stream(ctx)
		return
	}

	// 任务已结束或进程内已清理：按数据库快照补发，前端可据此恢复完整气泡
	_ = sse_event(ctx, "snapshot", gin.H{
		"content":   msg.Content,
		"reasoning": msg.Reasoning,
		"tokensIn":  msg.Tokens_In,
		"tokensOut": msg.Tokens_Out,
		"latencyMs": msg.Latency_Ms,
		"actions":   snapshot_actions(msg.Actions),
	})

	switch msg.Status {
	case mysql.Message_Status_Generating:
		// 单实例部署下不应出现：任务中心无记录说明进程曾重启或任务已异常丢失。
		// 置为错误态，避免前端永远停在「生成中」。
		if err := mysql.Message_Finish(context.Background(), msg.Id, msg.Content, msg.Reasoning,
			mysql.Message_Status_Error, msg.Tokens_In, msg.Tokens_Out, msg.Latency_Ms, msg.Actions); err != nil {
			log.Printf("ERROR 修正遗留生成中消息失败 messageId=%d: %v", msg.Id, err)
		}
		_ = sse_event(ctx, "error", gin.H{"code": "AI_UPSTREAM_ERROR", "message": "生成任务已结束，请重试"})
	case mysql.Message_Status_Error:
		_ = sse_event(ctx, "error", gin.H{"code": "AI_UPSTREAM_ERROR", "message": "上次回答生成失败，请重试"})
	case mysql.Message_Status_Aborted:
		_ = sse_event(ctx, "aborted", gin.H{})
	default:
		_ = sse_event(ctx, "done", gin.H{
			"messageId": msg.Id,
			"tokensIn":  msg.Tokens_In,
			"tokensOut": msg.Tokens_Out,
			"latencyMs": msg.Latency_Ms,
		})
	}
}

// snapshot_actions 把库里的 actions JSON 文本转为可直接序列化的值；无效时给空数组。
func snapshot_actions(raw string) json.RawMessage {
	if raw == "" || !json.Valid([]byte(raw)) {
		return json.RawMessage("[]")
	}
	return json.RawMessage(raw)
}

// api_ai_chat_stop 主动停止后台生成（取消 Agent 并落库 status=2）。
func api_ai_chat_stop(ctx *gin.Context) {
	userID := currentUserID(ctx)
	if userID == 0 {
		ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
		return
	}

	var req aiChatMessageRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}
	if req.MessageID == 0 {
		ctx.Set("Response", []any{417, "messageId 不能为空"})
		return
	}

	msg, _, ok := load_owned_assistant_message(ctx, userID, req.MessageID)
	if !ok {
		return
	}
	if msg.Status != mysql.Message_Status_Generating {
		ctx.Set("Response", []any{http.StatusConflict, "回答已结束，无需停止"})
		return
	}
	if !cancel_generation(msg.Id) {
		ctx.Set("Response", []any{http.StatusConflict, "生成任务已结束"})
		return
	}

	ctx.Set("Response", []any{200, "ok"})
}
