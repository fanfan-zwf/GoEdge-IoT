/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: AI 回答反馈接口 POST /ai/feedback/add。
*
*       两个独立维度：rating=是否有帮助（1 有帮助 / -1 没帮助）、isCorrect=回复是否正确
*       （1 正确 / -1 不正确）；传 0 表示该维度不修改（首次提交则为未评）。
*       点赞/踩 + 原因码 + 文字说明 + 纠错答案；唯一键 (message_id, user_id)
*       保证同一用户对同一条回答只有一条记录，重复提交按覆盖处理（upsert）。
*       归属校验：消息必须属于本人会话，且只有 assistant 消息可被评价。
 */
package handler

import (
	"ai/internal/repo/mysql"

	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// 反馈原因码白名单（与设计文档 ai_feedback.reason_code 一致）
var feedback_reason_codes = map[string]struct{}{
	"":            {}, // 点赞时通常为空
	"wrong_value": {},
	"wrong_tag":   {},
	"too_long":    {},
	"off_topic":   {},
	"other":       {},
}

const (
	feedback_comment_max   = 500  // comment varchar(500)
	feedback_corrected_max = 4000 // 纠正答案按 4000 字截断，够用且不会撑爆上下文
)

// aiFeedbackAddRequest /ai/feedback/add 入参
type aiFeedbackAddRequest struct {
	MessageId       uint64 `json:"messageId"`
	Rating          int    `json:"rating"`    // 1 有帮助 / -1 没帮助 / 0 本次不修改
	IsCorrect       int    `json:"isCorrect"` // 1 正确 / -1 不正确 / 0 本次不修改
	ReasonCode      string `json:"reasonCode"`
	Comment         string `json:"comment"`
	CorrectedAnswer string `json:"correctedAnswer"`
}

// api_ai_feedback_add 提交/覆盖一条回答反馈。
func api_ai_feedback_add(ctx *gin.Context) {
	userID := currentUserID(ctx)
	if userID == 0 {
		ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
		return
	}

	var req aiFeedbackAddRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}
	if req.MessageId == 0 {
		ctx.Set("Response", []any{417, "messageId 不能为空"})
		return
	}
	if req.Rating < -1 || req.Rating > 1 {
		ctx.Set("Response", []any{417, "rating 只能是 1（有帮助）、-1（没帮助）或 0（不修改）"})
		return
	}
	if req.IsCorrect < -1 || req.IsCorrect > 1 {
		ctx.Set("Response", []any{417, "isCorrect 只能是 1（正确）、-1（不正确）或 0（不修改）"})
		return
	}
	if req.Rating == 0 && req.IsCorrect == 0 {
		ctx.Set("Response", []any{417, "rating 与 isCorrect 至少提交一项"})
		return
	}

	reason := strings.TrimSpace(req.ReasonCode)
	if _, ok := feedback_reason_codes[reason]; !ok {
		ctx.Set("Response", []any{417, "reasonCode 不合法"})
		return
	}
	if len([]rune(strings.TrimSpace(req.Comment))) > feedback_comment_max {
		ctx.Set("Response", []any{417, "补充说明最多 500 字"})
		return
	}
	if len([]rune(req.CorrectedAnswer)) > feedback_corrected_max {
		ctx.Set("Response", []any{417, "纠正答案最多 4000 字"})
		return
	}

	dbCtx := ctx.Request.Context()
	msg, ok, err := mysql.Message_Get(dbCtx, req.MessageId)
	if err != nil {
		log.Printf("ERROR 查询反馈目标消息失败 messageId=%d: %v", req.MessageId, err)
		ctx.Set("Response", []any{520, "提交反馈失败"})
		return
	}
	if !ok || msg.Role != "assistant" {
		ctx.Set("Response", []any{http.StatusNotFound, "消息不存在或不可评价"})
		return
	}

	// 消息所属会话必须属于当前用户，否则按不存在处理
	if _, owned, err := mysql.Conversation_Get_By_Id(dbCtx, userID, msg.Conversation_Id); err != nil {
		log.Printf("ERROR 校验反馈消息归属失败 messageId=%d: %v", req.MessageId, err)
		ctx.Set("Response", []any{520, "提交反馈失败"})
		return
	} else if !owned {
		ctx.Set("Response", []any{http.StatusNotFound, "消息不存在或不可评价"})
		return
	}

	feedback := mysql.Feedback_type{
		Conversation_Id:  msg.Conversation_Id,
		Message_Id:       req.MessageId,
		User_Id:          userID,
		Rating:           req.Rating,
		Is_Correct:       req.IsCorrect,
		Reason_Code:      reason,
		Comment:          strings.TrimSpace(req.Comment),
		Corrected_Answer: req.CorrectedAnswer,
	}
	if err := mysql.Feedback_Upsert(dbCtx, feedback); err != nil {
		log.Printf("ERROR 写反馈失败 messageId=%d uid=%d: %v", req.MessageId, userID, err)
		ctx.Set("Response", []any{520, "提交反馈失败"})
		return
	}

	ctx.Set("Response", []any{200, "ok", gin.H{
		"messageId": req.MessageId,
		"rating":    req.Rating,
		"isCorrect": req.IsCorrect,
	}})
}
