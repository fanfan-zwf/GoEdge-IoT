/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: AI 会话接口（全部只操作本人数据）。
*
*       /ai/conversation/query     我的会话列表（按 updated_at 倒序，可按标题关键词过滤）
*       /ai/conversation/messages  某个会话的消息（顺带回显本人已提交的反馈）
*       /ai/conversation/del       批量删除会话（消息 / 工具轨迹 / 反馈级联删除）
*
*       归属约束：所有 key 查询都带 user_id，别人的会话一律按「不存在」返回，
*       不区分 404 与 403，避免通过状态码探测他人会话是否存在。
 */
package handler

import (
	"ai/internal/repo/mysql"

	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	// 会话列表默认 / 最大每页条数
	conversation_page_size_default = 20
	conversation_page_size_max     = 100

	// 消息列表默认 / 最大条数
	conversation_message_limit_default = 50
	conversation_message_limit_max     = 200

	// 单次批量删除会话上限，避免一个请求把整库带走
	conversation_del_max = 50

	// 返回给前端的统一时间格式（与平台其它接口一致）
	time_layout = "2006-01-02 15:04:05"
)

// aiConversationQueryRequest /ai/conversation/query 入参
type aiConversationQueryRequest struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Keyword  string `json:"keyword"` // 标题模糊匹配，可空
}

// aiConversationItem 会话列表项
type aiConversationItem struct {
	ConversationKey string `json:"conversationKey"`
	Title           string `json:"title"`
	MsgCount        int    `json:"msgCount"`
	LastTag         string `json:"lastTag"`
	UpdatedAt       string `json:"updatedAt"`
	ShareKey        string `json:"shareKey"`      // 空=未分享
	ShareExpireAt   string `json:"shareExpireAt"` // 空=未分享
}

// api_ai_conversation_query 查本人会话列表。
func api_ai_conversation_query(ctx *gin.Context) {
	userID := currentUserID(ctx)
	if userID == 0 {
		ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
		return
	}

	var req aiConversationQueryRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}

	page, pageSize := req.Page, req.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = conversation_page_size_default
	}
	if pageSize > conversation_page_size_max {
		pageSize = conversation_page_size_max
	}

	list, total, err := mysql.Conversation_Query(ctx.Request.Context(), userID, req.Keyword, page, pageSize)
	if err != nil {
		log.Printf("ERROR 查询 AI 会话失败 uid=%d: %v", userID, err)
		ctx.Set("Response", []any{520, "查询会话失败"})
		return
	}

	items := make([]aiConversationItem, 0, len(list))
	for _, c := range list {
		item := aiConversationItem{
			ConversationKey: c.Conversation_Key,
			Title:           c.Title,
			MsgCount:        c.Msg_Count,
			LastTag:         c.Last_Tag,
			UpdatedAt:       c.Updated_At.Format(time_layout),
		}
		if c.Share_Key.Valid && c.Share_Expire_At.Valid {
			item.ShareKey = c.Share_Key.String
			item.ShareExpireAt = c.Share_Expire_At.Time.Format(time_layout)
		}
		items = append(items, item)
	}

	ctx.Set("Response", []any{200, "ok", gin.H{"list": items, "total": total}})
}

// aiConversationMessagesRequest /ai/conversation/messages 入参
type aiConversationMessagesRequest struct {
	ConversationKey string `json:"conversationKey"`
	Limit           int    `json:"limit"`
}

// aiFeedbackView 消息上回显的本人反馈
type aiFeedbackView struct {
	Rating     int    `json:"rating"`    // 1 有帮助 / -1 没帮助 / 0 未评
	IsCorrect  int    `json:"isCorrect"` // 1 正确 / -1 不正确 / 0 未评
	ReasonCode string `json:"reasonCode"`
	Comment    string `json:"comment"`
}

// aiMessageItem 消息列表项
type aiMessageItem struct {
	Id        uint64          `json:"id"`
	Seq       int             `json:"seq"`
	Role      string          `json:"role"`
	Content   string          `json:"content"`
	Reasoning string          `json:"reasoning"` // 深度思考过程（历史回显）
	Actions   json.RawMessage `json:"actions"`   // 动作卡片（图表），无则空数组
	Status    int             `json:"status"`
	CreatedAt string          `json:"createdAt"`
	Feedback  *aiFeedbackView `json:"feedback,omitempty"`
}

// api_ai_conversation_messages 查某个会话的消息（含本人反馈回显）。
func api_ai_conversation_messages(ctx *gin.Context) {
	userID := currentUserID(ctx)
	if userID == 0 {
		ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
		return
	}

	var req aiConversationMessagesRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}

	key := strings.TrimSpace(req.ConversationKey)
	if key == "" {
		ctx.Set("Response", []any{417, "conversationKey 不能为空"})
		return
	}

	limit := req.Limit
	if limit <= 0 {
		limit = conversation_message_limit_default
	}
	if limit > conversation_message_limit_max {
		limit = conversation_message_limit_max
	}

	dbCtx := ctx.Request.Context()
	conv, ok, err := mysql.Conversation_Get(dbCtx, userID, key)
	if err != nil {
		log.Printf("ERROR 查询 AI 会话失败 uid=%d key=%s: %v", userID, key, err)
		ctx.Set("Response", []any{520, "查询会话失败"})
		return
	}
	if !ok {
		ctx.Set("Response", []any{http.StatusNotFound, "会话不存在或已删除"})
		return
	}

	list, err := mysql.Message_Query_By_Conversation(dbCtx, conv.Id, limit)
	if err != nil {
		log.Printf("ERROR 查询 AI 消息失败 conv=%d: %v", conv.Id, err)
		ctx.Set("Response", []any{520, "查询消息失败"})
		return
	}

	// 批量取本人对这些消息的反馈（只查 assistant 消息）
	ids := make([]uint64, 0, len(list))
	for _, m := range list {
		if m.Role == "assistant" {
			ids = append(ids, m.Id)
		}
	}
	feedbacks, err := mysql.Feedback_Query_By_MessageIDs(dbCtx, userID, ids)
	if err != nil {
		// 反馈只是附加信息，查失败不影响消息列表
		log.Printf("WARN 查询消息反馈失败 uid=%d: %v", userID, err)
		feedbacks = nil
	}

	items := make([]aiMessageItem, 0, len(list))
	for _, m := range list {
		item := aiMessageItem{
			Id:        m.Id,
			Seq:       m.Seq,
			Role:      m.Role,
			Content:   m.Content,
			Reasoning: m.Reasoning,
			Actions:   snapshot_actions(m.Actions),
			Status:    m.Status,
			CreatedAt: m.Created_At.Format(time_layout),
		}
		if f, hit := feedbacks[m.Id]; hit {
			item.Feedback = &aiFeedbackView{
				Rating:     f.Rating,
				IsCorrect:  f.Is_Correct,
				ReasonCode: f.Reason_Code,
				Comment:    f.Comment,
			}
		}
		items = append(items, item)
	}

	ctx.Set("Response", []any{200, "ok", gin.H{
		"conversation": gin.H{
			"conversationKey": conv.Conversation_Key,
			"title":           conv.Title,
		},
		"list": items,
	}})
}

// aiConversationDelRequest /ai/conversation/del 入参
type aiConversationDelRequest struct {
	Keys []string `json:"keys"`
}

// api_ai_conversation_del 删除本人会话（消息 / 工具轨迹 / 反馈级联）。
func api_ai_conversation_del(ctx *gin.Context) {
	userID := currentUserID(ctx)
	if userID == 0 {
		ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
		return
	}

	var req aiConversationDelRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}
	if len(req.Keys) == 0 {
		ctx.Set("Response", []any{417, "keys 不能为空"})
		return
	}
	if len(req.Keys) > conversation_del_max {
		ctx.Set("Response", []any{417, fmt.Sprintf("单次最多删除 %d 个会话", conversation_del_max)})
		return
	}

	deleted, err := mysql.Conversation_Delete(ctx.Request.Context(), userID, req.Keys)
	if err != nil {
		log.Printf("ERROR 删除 AI 会话失败 uid=%d: %v", userID, err)
		ctx.Set("Response", []any{520, "删除会话失败"})
		return
	}

	ctx.Set("Response", []any{200, "ok", gin.H{"deleted": deleted}})
}
