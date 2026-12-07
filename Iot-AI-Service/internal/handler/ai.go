/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: AI 问答主接口 POST /ai/chat（SSE 流式）。
*
*       一次请求的顺序（与 ai.md 的状态机一致）：
*         解析/校验入参 → 限流 → 方舟凭证检查 → 建/取会话 → 会话级并发锁
*         → 取最近 3 轮历史 → 落 user 消息 → 落空 assistant 消息（status=0）
*         → 启动后台生成任务 → 写 SSE 头 + meta → 订阅任务事件并转发。
*
*       SSE 一旦开始写出，后续失败只能以 error 事件收尾，不能再改 HTTP 状态码。
*       因此所有「进 SSE 之前」的校验都用标准 Response 范式返回 JSON。
*
*       生成与 HTTP 连接解耦：客户端断开 / 切换会话只结束本次订阅，任务继续执行并落库；
*       切回会话时前端用 /ai/chat/attach 回放事件续看，用 /ai/chat/stop 主动停止。
 */
package handler

import (
	"ai/internal/agent"
	"ai/internal/config"
	"ai/internal/repo/mysql"
	"ai/internal/repo/redis"
	"ai/pkg/security"

	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// 会话不存在 / 不属于当前用户（不区分 404 与 403，避免探测他人会话）
var err_conversation_not_found = errors.New("会话不存在或已删除")

// 请求体上限：正常提问 500 字，64KB 足够容纳上下文；超出必然是异常请求
const chat_body_limit = 64 << 10

// 落库超时：流式结束后回写消息 / 会话摘要，与客户端是否在线无关
const persist_timeout = 5 * time.Second

// aiChatRequest POST /ai/chat 入参
type aiChatRequest struct {
	ConversationKey string `json:"conversationKey"` // 空=新建会话
	Message         string `json:"message"`
	Context         struct {
		SelectedTag string `json:"selectedTag"` // 组态画面选中的点位
		SceneName   string `json:"sceneName"`   // 组态画面名称
	} `json:"context"`
}

// api_ai_chat 发起一轮 AI 问答（SSE 流式）。
func api_ai_chat(ctx *gin.Context) {
	userID := currentUserID(ctx)
	if userID == 0 {
		ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
		return
	}

	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, chat_body_limit)

	var req aiChatRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}

	message := strings.TrimSpace(req.Message)
	maxLen := config.Config.AGENT.MaxMessageLen
	if maxLen <= 0 {
		maxLen = 500
	}
	if message == "" {
		ctx.Set("Response", []any{417, "问题不能为空"})
		return
	}
	if n := len([]rune(message)); n > maxLen {
		ctx.Set("Response", []any{417, fmt.Sprintf("问题最多 %d 个字，当前 %d 个字", maxLen, n)})
		return
	}

	// 1) 每分钟限流（Redis 故障 fail-open）
	perMinute := config.Config.LIMIT.ChatPerMinute
	if allowed, count, err := redis.Chat_Rate_Limit(userID, perMinute); err != nil {
		log.Printf("WARN 问答限流计数失败 uid=%d: %v", userID, err)
	} else if !allowed {
		ctx.Set("Response", []any{429, fmt.Sprintf("提问太频繁（每分钟最多 %d 次，当前第 %d 次），请稍后再试", perMinute, count)})
		return
	}

	// 2) 方舟凭证
	if !config.Config.ArkConfigured() {
		ctx.Set("Response", []any{http.StatusServiceUnavailable, "AI 服务尚未配置方舟模型，请联系管理员"})
		return
	}

	reqCtx := ctx.Request.Context()
	now := time.Now()
	model := config.Config.ArkModel()

	// 3) 建 / 取会话（key 归属校验在 Conversation_Get 内完成）
	conv, convID, err := resolve_conversation(reqCtx, userID, req.ConversationKey, clip_runes(message, 20), model)
	if err != nil {
		if errors.Is(err, err_conversation_not_found) {
			ctx.Set("Response", []any{http.StatusNotFound, err.Error()})
			return
		}
		log.Printf("ERROR 建/取 AI 会话失败 uid=%d: %v", userID, err)
		ctx.Set("Response", []any{520, "创建会话失败"})
		return
	}

	// 4) 同一会话同时只允许一条回答在后台生成（Redis 故障 fail-open）。
	// 锁由生成任务结束时释放，客户端断开不释放，避免切换会话后重复发起。
	if ok, err := redis.Chat_Busy_Lock_Acquire(userID, convID); err != nil {
		log.Printf("WARN 问答并发锁获取失败 uid=%d conv=%d: %v", userID, convID, err)
	} else if !ok {
		ctx.Set("Response", []any{429, "该会话还有回答在生成，请稍候或先停止"})
		return
	}
	// 锁已拿到但任务未启动前出错时要归还，避免会话被白占 300s；任务启动后由任务自己释放
	lock_owned := true
	defer func() {
		if lock_owned {
			redis.Chat_Busy_Lock_Release(userID, convID)
		}
	}()

	// 5) 历史上下文必须在写入本轮消息之前取，否则会把自己算进历史
	history, err := mysql.Message_Query_Recent_Turns(reqCtx, convID, config.Config.AGENT.HistoryRounds)
	if err != nil {
		log.Printf("ERROR 读取历史消息失败 conv=%d: %v", convID, err)
		ctx.Set("Response", []any{520, "读取历史消息失败"})
		return
	}

	// 6) 落 user 消息 + 空的 assistant 消息（status=0 生成中），拿 messageId 发给前端
	seq, err := mysql.Message_Next_Seq(reqCtx, convID)
	if err != nil {
		log.Printf("ERROR 取消息序号失败 conv=%d: %v", convID, err)
		ctx.Set("Response", []any{520, "写入消息失败"})
		return
	}
	if _, err := mysql.Message_Insert(reqCtx, convID, seq, "user", message, "text", mysql.Message_Status_Normal); err != nil {
		log.Printf("ERROR 写入用户消息失败 conv=%d: %v", convID, err)
		ctx.Set("Response", []any{520, "写入消息失败"})
		return
	}
	messageID, err := mysql.Message_Insert(reqCtx, convID, seq+1, "assistant", "", "text", mysql.Message_Status_Generating)
	if err != nil {
		log.Printf("ERROR 写入 AI 消息占位失败 conv=%d: %v", convID, err)
		ctx.Set("Response", []any{520, "写入消息失败"})
		return
	}

	// 7) 时间预处理：口语时间换算成绝对区间，作为 system 提示注入；
	// 同时在后台启动生成任务（与本次 HTTP 连接解耦）
	timeHint := ""
	if tr, ok := agent.Parse_Relative_Time(message, now); ok {
		timeHint = agent.Time_Hint(tr)
	}

	job := agent.Run_Input{
		Conversation_ID:  convID,
		Message_ID:       messageID,
		History:          history,
		User_Message:     message,
		Time_Hint:        timeHint,
		Selected_Tag:     req.Context.SelectedTag,
		Scene_Name:       req.Context.SceneName,
		Last_Tag:         conv.Last_Tag,
		Last_Range_Start: null_time_ptr(conv.Last_Range_Start),
		Last_Range_End:   null_time_ptr(conv.Last_Range_End),
		Now:              now,
	}
	gen, runCtx := start_generation(messageID)
	lock_owned = false // 交给后台任务释放
	go run_chat_generation(runCtx, gen, userID, convID, messageID, job)

	// 8) 开 SSE：meta 只属于本连接，其余事件统一由任务中心回放/推送
	set_sse_headers(ctx)
	if err := sse_event(ctx, "meta", gin.H{
		"conversationKey": conv.Conversation_Key,
		"messageId":       messageID,
		"model":           model,
	}); err != nil {
		// 连接已断：直接结束订阅，后台任务继续生成并落库
		return
	}
	gen.stream(ctx)
}

// run_chat_generation 后台执行一轮生成：发布事件、落库、收尾。
// 不依赖 HTTP 请求 ctx，客户端断开不会取消任务；只有 /ai/chat/stop 会取消。
func run_chat_generation(runCtx context.Context, gen *generation,
	userID, convID, messageID uint64, in agent.Run_Input) {

	defer redis.Chat_Busy_Lock_Release(userID, convID)
	defer retire_generation(gen)
	defer gen.close()

	// 首个进度：回放时也能看到「正在理解问题」
	gen.publish("status", gin.H{"stage": agent.Stage_Thinking, "text": "正在理解问题", "tool": ""})

	res := agent.Run(runCtx, in, func(ev agent.Event) error {
		switch ev.Type {
		case agent.Event_Delta:
			gen.publish("delta", gin.H{"text": ev.Text})
		case agent.Event_Reasoning:
			gen.publish("reasoning", gin.H{"text": ev.Text})
		case agent.Event_Reset:
			// 工具轮中间的旁白不是最终回答：通知前端清空，正文从下一轮重新开始
			gen.publish("reset", gin.H{})
		case agent.Event_Status:
			gen.publish("status", gin.H{"stage": ev.Stage, "text": ev.Text, "tool": ev.Tool})
		case agent.Event_Action:
			// 图表等结构化指令：前端按 actionType 挂载渲染组件
			gen.publish("action", ev.Action)
		}
		return nil
	})

	// 落库不依赖任何请求连接，确保客户端断开后仍能写完
	persist_chat(context.Background(), convID, messageID, res)

	if res.Interrupted {
		log.Printf("INFO AI 问答被取消 uid=%d conv=%d msg=%d", userID, convID, messageID)
		gen.publish("aborted", gin.H{})
		return
	}
	if res.Error_Code != "" {
		log.Printf("WARN AI 问答失败 uid=%d conv=%d msg=%d code=%s: %s",
			userID, convID, messageID, res.Error_Code, res.Error_Message)
		gen.publish("error", gin.H{"code": res.Error_Code, "message": res.Error_Message})
		return
	}

	gen.publish("done", gin.H{
		"messageId": messageID,
		"tokensIn":  res.Tokens_In,
		"tokensOut": res.Tokens_Out,
		"latencyMs": res.Latency_Ms,
	})
}

// resolve_conversation 取已有会话（校验归属）或新建一个会话。
func resolve_conversation(ctx context.Context, userID uint64, key, title, model string) (mysql.Conversation_type, uint64, error) {
	key = strings.TrimSpace(key)
	if key != "" {
		conv, ok, err := mysql.Conversation_Get(ctx, userID, key)
		if err != nil {
			return mysql.Conversation_type{}, 0, err
		}
		if !ok {
			return mysql.Conversation_type{}, 0, err_conversation_not_found
		}
		return conv, conv.Id, nil
	}

	newKey, err := security.GenKey(16) // 22 字符 base64url，远小于 varchar(64)
	if err != nil {
		return mysql.Conversation_type{}, 0, fmt.Errorf("生成会话 key 失败: %w", err)
	}
	id, err := mysql.Conversation_Insert(ctx, userID, newKey, title, model)
	if err != nil {
		return mysql.Conversation_type{}, 0, err
	}

	return mysql.Conversation_type{
		Id:               id,
		Conversation_Key: newKey,
		User_Id:          userID,
		Title:            title,
		Model_Used:       model,
	}, id, nil
}

// persist_chat 回写本轮结果：assistant 消息正文/思考过程/状态/token/耗时、会话计数与上一轮点位区间。
// ctx 与 HTTP 连接无关（后台任务传 context.Background），仅用于限制单次落库耗时。
func persist_chat(baseCtx context.Context, convID, messageID uint64, res agent.Run_Result) {
	status := mysql.Message_Status_Normal
	switch {
	case res.Interrupted:
		status = mysql.Message_Status_Aborted
	case res.Error_Code != "":
		status = mysql.Message_Status_Error
	}

	ctx, cancel := context.WithTimeout(baseCtx, persist_timeout)
	defer cancel()

	// 动作卡片（图表）：与正文同一时刻落库，attach 回放时图表不丢
	actions := ""
	if len(res.Actions) > 0 {
		if b, err := json.Marshal(res.Actions); err == nil {
			actions = string(b)
		} else {
			log.Printf("WARN 序列化动作卡片失败 messageId=%d: %v", messageID, err)
		}
	}

	if err := mysql.Message_Finish(ctx, messageID, res.Content, res.Reasoning, status,
		res.Tokens_In, res.Tokens_Out, res.Latency_Ms, actions); err != nil {
		log.Printf("ERROR 回写 AI 消息失败 messageId=%d: %v", messageID, err)
	}
	// 一轮问答固定新增两条消息（user + assistant）
	if err := mysql.Conversation_Inc_MsgCount(ctx, convID, 2); err != nil {
		log.Printf("ERROR 更新会话消息数失败 conv=%d: %v", convID, err)
	}
	// 成功查到时序才更新「上一轮点位/区间」，供省略式追问补全
	if res.Last_Tag != "" {
		if err := mysql.Conversation_Update_Last(ctx, convID, res.Last_Tag,
			res.Last_Start, res.Last_End, res.Last_Intent, res.Model); err != nil {
			log.Printf("ERROR 更新会话上下文失败 conv=%d: %v", convID, err)
		}
	}
}

// set_sse_headers 写 SSE 响应头并立即 flush，让前端尽快进入流式读取。
func set_sse_headers(ctx *gin.Context) {
	h := ctx.Writer.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no") // nginx 关闭代理缓冲，否则事件会被攒着一起发
	ctx.Status(http.StatusOK)
	ctx.Writer.Flush()
}

// sse_event 写一个 SSE 事件（event + data + 空行）并 flush。
func sse_event(ctx *gin.Context, event string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化 SSE 事件失败: %w", err)
	}
	if _, err := fmt.Fprintf(ctx.Writer, "event: %s\ndata: %s\n\n", event, payload); err != nil {
		return err
	}
	ctx.Writer.Flush()
	return nil
}

// null_time_ptr sql.NullTime → *time.Time（nil 表示未设置）。
func null_time_ptr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

// clip_runes 按字符截断（会话标题取首条消息前 20 字）。
func clip_runes(s string, max int) string {
	runes := []rune(strings.TrimSpace(s))
	if max <= 0 || len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max])
}
