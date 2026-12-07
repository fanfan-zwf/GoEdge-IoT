/*
* 日期: 2026.12.07
* 作用: AI 消息数据访问层（ai_message）。
*
*       生命周期：用户消息 status=1 直接落库；assistant 消息先以 status=0（生成中）
*       插入拿到 messageId 发 meta 事件，流式结束后回写正文 / 思考过程 / 状态 / token / 耗时。
*       status：0=生成中 1=正常 2=中断（后台任务被取消）3=错误。
*       reasoning 保存本轮全部 reasoning_content（含多轮工具调用），供历史会话回显。
*       进程启动时把遗留的 0 统一改成 3，避免前端永远停在"正在生成"。
 */
package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"
)

// 消息状态
const (
	Message_Status_Generating = 0 // 生成中
	Message_Status_Normal     = 1 // 正常完成
	Message_Status_Aborted    = 2 // 中断（客户端断开 / 用户停止）
	Message_Status_Error      = 3 // 错误（上游失败 / 超时）
)

// Message_type 一行消息。
type Message_type struct {
	Id              uint64
	Conversation_Id uint64
	Seq             int
	Role            string
	Content         string
	Reasoning       string
	Content_Type    string
	Status          int
	Tokens_In       int
	Tokens_Out      int
	Latency_Ms      int
	Actions         string // 动作卡片 JSON 数组（图表）；空串表示无
	Created_At      time.Time
}

const message_columns = `
	SELECT id, conversation_id, seq, role, content, reasoning, content_type, status,
	       tokens_in, tokens_out, latency_ms, actions, created_at
	FROM ai_message `

// scanMessage 把一行扫进 Message_type（列顺序与 message_columns 一致）。
func scanMessage(row interface{ Scan(...any) error }) (Message_type, error) {
	var m Message_type
	var actions sql.NullString
	err := row.Scan(&m.Id, &m.Conversation_Id, &m.Seq, &m.Role, &m.Content, &m.Reasoning,
		&m.Content_Type, &m.Status, &m.Tokens_In, &m.Tokens_Out, &m.Latency_Ms, &actions, &m.Created_At)
	m.Actions = actions.String
	return m, err
}

// Message_Next_Seq 会话内下一个消息序号（空会话从 1 开始）。
func Message_Next_Seq(ctx context.Context, conversationID uint64) (int, error) {
	var seq sql.NullInt64
	err := DB.QueryRowContext(ctx,
		"SELECT MAX(seq) FROM ai_message WHERE conversation_id = ?", conversationID).Scan(&seq)
	if err != nil {
		return 0, fmt.Errorf("Message_Next_Seq 失败: %w", err)
	}
	if !seq.Valid {
		return 1, nil
	}
	return int(seq.Int64) + 1, nil
}

// Message_Insert 插入一条消息，返回自增 id（assistant 消息的 messageId 即 meta 事件里的值）。
func Message_Insert(ctx context.Context, conversationID uint64, seq int, role, content, contentType string, status int) (uint64, error) {
	if contentType == "" {
		contentType = "text"
	}
	res, err := DB.ExecContext(ctx,
		`INSERT INTO ai_message (conversation_id, seq, role, content, reasoning, content_type, status)
		 VALUES (?, ?, ?, ?, '', ?, ?)`,
		conversationID, seq, role, content, contentType, status)
	if err != nil {
		return 0, fmt.Errorf("Message_Insert 失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("Message_Insert 取 id 失败: %w", err)
	}
	return uint64(id), nil
}

// Message_Finish 流式结束回写：正文 + 思考过程 + 状态 + token + 耗时 + 动作卡片。
// actions 为 JSON 数组文本；空串写 NULL。
func Message_Finish(ctx context.Context, id uint64, content, reasoning string, status, tokensIn, tokensOut, latencyMs int, actions string) error {
	_, err := DB.ExecContext(ctx,
		`UPDATE ai_message
		    SET content = ?, reasoning = ?, status = ?, tokens_in = ?, tokens_out = ?, latency_ms = ?, actions = ?
		  WHERE id = ?`,
		content, reasoning, status, tokensIn, tokensOut, latencyMs, nullJSON(actions), id)
	if err != nil {
		return fmt.Errorf("Message_Finish 失败: %w", err)
	}
	return nil
}

// Message_Query_By_Conversation 取会话消息（正序）；limit>0 时只取最近 limit 条后重排为正序。
func Message_Query_By_Conversation(ctx context.Context, conversationID uint64, limit int) ([]Message_type, error) {
	query := message_columns + "WHERE conversation_id = ? ORDER BY seq DESC, id DESC"
	args := []any{conversationID}
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}

	rows, err := DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("Message_Query_By_Conversation 失败: %w", err)
	}
	defer rows.Close()

	list := make([]Message_type, 0, 32)
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("Message_Query_By_Conversation 扫描失败: %w", err)
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Message_Query_By_Conversation 遍历失败: %w", err)
	}

	// 查询是倒序（取最近 limit 条），这里翻回正序供前端按 seq 渲染
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	return list, nil
}

// Message_Query_Recent_Turns 取最近 rounds 轮对话（只取 user / assistant 且已结束的消息），
// 用于拼模型历史上下文；tool 消息不进入历史（工具结果只在本轮有效）。
func Message_Query_Recent_Turns(ctx context.Context, conversationID uint64, rounds int) ([]Message_type, error) {
	if rounds <= 0 {
		return nil, nil
	}

	query := message_columns + `WHERE conversation_id = ?
		  AND role IN ('user','assistant')
		  AND status <> 0
		ORDER BY seq DESC, id DESC LIMIT ?`
	rows, err := DB.QueryContext(ctx, query, conversationID, rounds*2)
	if err != nil {
		return nil, fmt.Errorf("Message_Query_Recent_Turns 失败: %w", err)
	}
	defer rows.Close()

	list := make([]Message_type, 0, rounds*2)
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("Message_Query_Recent_Turns 扫描失败: %w", err)
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Message_Query_Recent_Turns 遍历失败: %w", err)
	}

	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	return list, nil
}

// Message_Query_For_Share 取分享页展示用消息：正序，仅「正常完成」的 user/assistant。
// 不返回 reasoning / 工具消息，避免把内部思考过程暴露给分享访客。
func Message_Query_For_Share(ctx context.Context, conversationID uint64, limit int) ([]Message_type, error) {
	query := message_columns + `WHERE conversation_id = ?
		  AND role IN ('user','assistant')
		  AND status = ?
		ORDER BY seq DESC, id DESC`
	args := []any{conversationID, Message_Status_Normal}
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}

	rows, err := DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("Message_Query_For_Share 失败: %w", err)
	}
	defer rows.Close()

	list := make([]Message_type, 0, 32)
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("Message_Query_For_Share 扫描失败: %w", err)
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Message_Query_For_Share 遍历失败: %w", err)
	}

	// 倒序取最近 limit 条，翻回正序供前端按 seq 渲染
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	return list, nil
}

// Message_Get 按 id 取一条消息（反馈接口校验归属用）。
func Message_Get(ctx context.Context, id uint64) (Message_type, bool, error) {
	m, err := scanMessage(DB.QueryRowContext(ctx, message_columns+"WHERE id = ? LIMIT 1", id))
	if err == sql.ErrNoRows {
		return Message_type{}, false, nil
	}
	if err != nil {
		return Message_type{}, false, fmt.Errorf("Message_Get 失败: %w", err)
	}
	return m, true, nil
}

// MarkStaleMessages 启动时把上次进程遗留的「生成中」消息置为错误态。
func MarkStaleMessages() error {
	res, err := DB.Exec("UPDATE ai_message SET status = ? WHERE status = ?",
		Message_Status_Error, Message_Status_Generating)
	if err != nil {
		return fmt.Errorf("MarkStaleMessages 失败: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n > 0 {
		log.Printf("INFO 已把 %d 条遗留的生成中消息置为错误态", n)
	}
	return nil
}
