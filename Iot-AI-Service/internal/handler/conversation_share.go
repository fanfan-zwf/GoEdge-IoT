/*
* 日期: 2026.12.07
* 作用: AI 会话扩展接口（需登录）：
*
*       /ai/conversation/fork         以本人某会话为起点，复制历史问答（含思考过程）开新会话
*       /ai/conversation/share        生成/覆盖分享 key 与过期时间（随机 key，1~30 天）
*       /ai/conversation/share/cancel 取消分享（旧链接立即失效）
*
*       /ai/share/view                匿名只读查看分享（无需登录，按 IP 限流防枚举），
*                                     只返回「正常完成」的 user/assistant 正文，
*                                     不返回 reasoning / 工具轨迹 / 反馈。
*
*       归属约束：fork / share / cancel 全部带 user_id，别人的会话按「不存在」处理。
 */
package handler

import (
	"ai/internal/repo/mysql"
	"ai/internal/repo/redis"
	"ai/pkg/security"

	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// 「在新对话中继续」复制的消息条数上限
	conversation_fork_max_msgs = 100 // 最多复制的消息条数（完整上下文，上限防批量拉爆）
	// 新会话标题后缀，便于和源会话区分
	conversation_fork_suffix = "（续）"
	// 分享有效期默认 / 上限（天）
	share_days_default = 7
	share_days_max     = 30
	// 匿名分享查看每 IP 每分钟上限（正常浏览远达不到，主要挡枚举探测）
	share_view_rpm = 60
	// 分享页单次返回消息上限
	share_view_limit = 200
)

// aiConversationForkRequest /ai/conversation/fork 入参
type aiConversationForkRequest struct {
	ConversationKey string `json:"conversationKey"`
}

// api_ai_conversation_fork 以本人某会话为起点开新会话（复制全部正常完成的历史消息，上限 100 条）。
func api_ai_conversation_fork(ctx *gin.Context) {
	userID := currentUserID(ctx)
	if userID == 0 {
		ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
		return
	}

	var req aiConversationForkRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}

	key := strings.TrimSpace(req.ConversationKey)
	if key == "" {
		ctx.Set("Response", []any{417, "conversationKey 不能为空"})
		return
	}

	dbCtx := ctx.Request.Context()
	src, ok, err := mysql.Conversation_Get(dbCtx, userID, key)
	if err != nil {
		log.Printf("ERROR 查询 AI 会话失败 uid=%d key=%s: %v", userID, key, err)
		ctx.Set("Response", []any{520, "查询会话失败"})
		return
	}
	if !ok {
		ctx.Set("Response", []any{http.StatusNotFound, "会话不存在或已删除"})
		return
	}

	newKey, err := security.GenKey(16) // 22 字符 base64url，与新建会话同口径
	if err != nil {
		log.Printf("ERROR 生成 fork 会话标识失败 uid=%d: %v", userID, err)
		ctx.Set("Response", []any{520, "生成会话标识失败"})
		return
	}

	conv, ok, err := mysql.Conversation_Fork(dbCtx, userID, key, newKey,
		conversation_fork_title(src.Title), conversation_fork_max_msgs)
	if err != nil {
		log.Printf("ERROR fork AI 会话失败 uid=%d key=%s: %v", userID, key, err)
		ctx.Set("Response", []any{520, "继续会话失败"})
		return
	}
	if !ok {
		ctx.Set("Response", []any{http.StatusNotFound, "会话不存在或已删除"})
		return
	}

	ctx.Set("Response", []any{200, "ok", gin.H{
		"conversationKey": conv.Conversation_Key,
		"title":           conv.Title,
		"msgCount":        conv.Msg_Count,
	}})
}

// conversation_fork_title 新会话标题：原标题 +（续），按字符截断到 varchar(120) 以内。
func conversation_fork_title(src string) string {
	src = strings.TrimSpace(src)
	if src == "" {
		src = "新会话"
	}
	r := []rune(src + conversation_fork_suffix)
	if len(r) > 120 {
		r = r[:120]
	}
	return string(r)
}

// aiConversationShareRequest /ai/conversation/share 入参
type aiConversationShareRequest struct {
	ConversationKey string `json:"conversationKey"`
	ExpireDays      int    `json:"expireDays"` // 1~30，缺省 7
}

// api_ai_conversation_share 为本人会话生成分享 key（重复调用覆盖旧链接）。
func api_ai_conversation_share(ctx *gin.Context) {
	userID := currentUserID(ctx)
	if userID == 0 {
		ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
		return
	}

	var req aiConversationShareRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}

	key := strings.TrimSpace(req.ConversationKey)
	if key == "" {
		ctx.Set("Response", []any{417, "conversationKey 不能为空"})
		return
	}

	days := req.ExpireDays
	if days == 0 {
		days = share_days_default
	}
	if days < 1 || days > share_days_max {
		ctx.Set("Response", []any{417, "expireDays 需在 1~30 之间"})
		return
	}

	dbCtx := ctx.Request.Context()
	if _, ok, err := mysql.Conversation_Get(dbCtx, userID, key); err != nil {
		log.Printf("ERROR 查询 AI 会话失败 uid=%d key=%s: %v", userID, key, err)
		ctx.Set("Response", []any{520, "查询会话失败"})
		return
	} else if !ok {
		ctx.Set("Response", []any{http.StatusNotFound, "会话不存在或已删除"})
		return
	}

	shareKey, err := security.GenKey(16)
	if err != nil {
		log.Printf("ERROR 生成分享 key 失败 uid=%d: %v", userID, err)
		ctx.Set("Response", []any{520, "生成分享链接失败"})
		return
	}

	expireAt := time.Now().Add(time.Duration(days) * 24 * time.Hour)
	ok, err := mysql.Conversation_Set_Share(dbCtx, userID, key, shareKey, expireAt)
	if err != nil {
		log.Printf("ERROR 设置分享失败 uid=%d key=%s: %v", userID, key, err)
		ctx.Set("Response", []any{520, "生成分享链接失败"})
		return
	}
	if !ok {
		ctx.Set("Response", []any{http.StatusNotFound, "会话不存在或已删除"})
		return
	}

	ctx.Set("Response", []any{200, "ok", gin.H{
		"shareKey":   shareKey,
		"expireAt":   expireAt.Format(time_layout),
		"expireDays": days,
	}})
}

// aiConversationShareCancelRequest /ai/conversation/share/cancel 入参
type aiConversationShareCancelRequest struct {
	ConversationKey string `json:"conversationKey"`
}

// api_ai_conversation_share_cancel 取消本人会话分享。
func api_ai_conversation_share_cancel(ctx *gin.Context) {
	userID := currentUserID(ctx)
	if userID == 0 {
		ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
		return
	}

	var req aiConversationShareCancelRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}

	key := strings.TrimSpace(req.ConversationKey)
	if key == "" {
		ctx.Set("Response", []any{417, "conversationKey 不能为空"})
		return
	}

	ok, err := mysql.Conversation_Clear_Share(ctx.Request.Context(), userID, key)
	if err != nil {
		log.Printf("ERROR 取消分享失败 uid=%d key=%s: %v", userID, key, err)
		ctx.Set("Response", []any{520, "取消分享失败"})
		return
	}
	if !ok {
		ctx.Set("Response", []any{http.StatusNotFound, "会话不存在或已删除"})
		return
	}

	ctx.Set("Response", []any{200, "ok"})
}

// aiShareViewRequest /ai/share/view 入参
type aiShareViewRequest struct {
	ShareKey string `json:"shareKey"`
}

// aiShareViewItem 分享页单条消息（不带 reasoning / 反馈）
type aiShareViewItem struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	CreatedAt string `json:"createdAt"`
}

// api_ai_share_view 匿名只读查看分享会话（免登录，按 IP 限流）。
func api_ai_share_view(ctx *gin.Context) {
	if allowed, _, err := redis.Share_View_Rate_Limit(ctx.ClientIP(), share_view_rpm); err != nil {
		log.Printf("WARN 分享查看限流不可用 ip=%s: %v", ctx.ClientIP(), err)
	} else if !allowed {
		ctx.Set("Response", []any{429, "访问过于频繁，请稍后再试"})
		return
	}

	var req aiShareViewRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}

	shareKey := strings.TrimSpace(req.ShareKey)
	if shareKey == "" || len(shareKey) > 64 {
		ctx.Set("Response", []any{http.StatusNotFound, "分享不存在或已过期"})
		return
	}

	dbCtx := ctx.Request.Context()
	conv, ok, err := mysql.Conversation_Get_By_Share(dbCtx, shareKey, time.Now())
	if err != nil {
		log.Printf("ERROR 按分享 key 查询会话失败: %v", err)
		ctx.Set("Response", []any{520, "查询分享失败"})
		return
	}
	if !ok {
		ctx.Set("Response", []any{http.StatusNotFound, "分享不存在或已过期"})
		return
	}

	list, err := mysql.Message_Query_For_Share(dbCtx, conv.Id, share_view_limit)
	if err != nil {
		log.Printf("ERROR 查询分享消息失败 conv=%d: %v", conv.Id, err)
		ctx.Set("Response", []any{520, "查询分享失败"})
		return
	}

	items := make([]aiShareViewItem, 0, len(list))
	for _, m := range list {
		items = append(items, aiShareViewItem{
			Role:      m.Role,
			Content:   m.Content,
			CreatedAt: m.Created_At.Format(time_layout),
		})
	}

	ctx.Set("Response", []any{200, "ok", gin.H{
		"title":     conv.Title,
		"updatedAt": conv.Updated_At.Format(time_layout),
		"list":      items,
	}})
}
