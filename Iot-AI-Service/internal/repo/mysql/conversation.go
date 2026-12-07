/*
* 日期: 2026.12.07
* 作用: AI 会话数据访问层（ai_conversation）。
*
*       归属硬约束：所有按 conversation_key 的读写都必须带 user_id，
*       别人的会话一律按"不存在"处理（不区分 404 与 403，避免探测）。
*
*       last_tag / last_range_start / last_range_end / last_intent 记录上一轮
*       工具调用的点位与时间区间，供「那昨天呢」这类省略式追问补全上下文。
 */
package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Conversation_type 一行会话。
type Conversation_type struct {
	Id               uint64
	Conversation_Key string
	User_Id          uint64
	Title            string
	Last_Tag         string
	Last_Range_Start sql.NullTime
	Last_Range_End   sql.NullTime
	Last_Intent      string
	Model_Used       string
	Msg_Count        int
	Share_Key        sql.NullString // 分享 key（NULL=未分享）
	Share_Expire_At  sql.NullTime   // 分享过期时间
	Created_At       time.Time
	Updated_At       time.Time
}

const conversation_columns = `
	SELECT id, conversation_key, user_id, title, last_tag,
	       last_range_start, last_range_end, last_intent, model_used,
	       msg_count, share_key, share_expire_at, created_at, updated_at
	FROM ai_conversation `

// scanConversation 把一行扫进 Conversation_type（列顺序与 conversation_columns 一致）。
func scanConversation(row interface{ Scan(...any) error }) (Conversation_type, error) {
	var c Conversation_type
	err := row.Scan(&c.Id, &c.Conversation_Key, &c.User_Id, &c.Title, &c.Last_Tag,
		&c.Last_Range_Start, &c.Last_Range_End, &c.Last_Intent, &c.Model_Used,
		&c.Msg_Count, &c.Share_Key, &c.Share_Expire_At, &c.Created_At, &c.Updated_At)
	return c, err
}

// Conversation_Get 按 key + user_id 取会话；不存在或不属于该用户时 ok=false。
func Conversation_Get(ctx context.Context, userID uint64, key string) (Conversation_type, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return Conversation_type{}, false, nil
	}

	c, err := scanConversation(DB.QueryRowContext(ctx,
		conversation_columns+"WHERE conversation_key = ? AND user_id = ? LIMIT 1", key, userID))
	if err == sql.ErrNoRows {
		return Conversation_type{}, false, nil
	}
	if err != nil {
		return Conversation_type{}, false, fmt.Errorf("Conversation_Get 失败: %w", err)
	}
	return c, true, nil
}

// Conversation_Get_By_Id 按自增 id + user_id 取会话；不存在或不属于该用户时 ok=false。
// 反馈接口只知道 message_id，需要由消息反查会话做归属校验，故单独提供按 id 的入口。
func Conversation_Get_By_Id(ctx context.Context, userID, id uint64) (Conversation_type, bool, error) {
	if id == 0 {
		return Conversation_type{}, false, nil
	}

	c, err := scanConversation(DB.QueryRowContext(ctx,
		conversation_columns+"WHERE id = ? AND user_id = ? LIMIT 1", id, userID))
	if err == sql.ErrNoRows {
		return Conversation_type{}, false, nil
	}
	if err != nil {
		return Conversation_type{}, false, fmt.Errorf("Conversation_Get_By_Id 失败: %w", err)
	}
	return c, true, nil
}

// Conversation_Insert 新建会话，返回自增 id；key 由调用方生成且必须全局唯一。
// last_tag / last_intent 在库上是 NOT NULL 且无默认值（未查过时序时用空串表示），
// 必须显式写入，否则 MySQL 严格模式会报 1364。
func Conversation_Insert(ctx context.Context, userID uint64, key, title, model string) (uint64, error) {
	res, err := DB.ExecContext(ctx,
		"INSERT INTO ai_conversation (conversation_key, user_id, title, last_tag, last_intent, model_used) VALUES (?, ?, ?, '', '', ?)",
		key, userID, title, model)
	if err != nil {
		return 0, fmt.Errorf("Conversation_Insert 失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("Conversation_Insert 取 id 失败: %w", err)
	}
	return uint64(id), nil
}

// Conversation_Update_Last 记录上一轮工具调用的点位 / 区间 / 意图与最近使用的模型。
// start / end 为 nil 时写 NULL（表示本会话尚未查过时序）。
func Conversation_Update_Last(ctx context.Context, id uint64, tag string, start, end *time.Time, intent, model string) error {
	var s, e sql.NullTime
	if start != nil {
		s = sql.NullTime{Time: *start, Valid: true}
	}
	if end != nil {
		e = sql.NullTime{Time: *end, Valid: true}
	}

	_, err := DB.ExecContext(ctx,
		`UPDATE ai_conversation
		    SET last_tag = ?, last_range_start = ?, last_range_end = ?, last_intent = ?,
		        model_used = CASE WHEN ? = '' THEN model_used ELSE ? END
		  WHERE id = ?`,
		tag, s, e, intent, strings.TrimSpace(model), strings.TrimSpace(model), id)
	if err != nil {
		return fmt.Errorf("Conversation_Update_Last 失败: %w", err)
	}
	return nil
}

// Conversation_Inc_MsgCount 消息计数 +n 并刷新 updated_at（列表按它倒序）。
func Conversation_Inc_MsgCount(ctx context.Context, id uint64, n int) error {
	if n == 0 {
		return nil
	}
	_, err := DB.ExecContext(ctx,
		"UPDATE ai_conversation SET msg_count = GREATEST(msg_count + ?, 0) WHERE id = ?", n, id)
	if err != nil {
		return fmt.Errorf("Conversation_Inc_MsgCount 失败: %w", err)
	}
	return nil
}

// Conversation_Query 分页查本人会话（updated_at 倒序），keyword 模糊匹配标题。
func Conversation_Query(ctx context.Context, userID uint64, keyword string, page, pageSize int) ([]Conversation_type, int, error) {
	where := "WHERE user_id = ?"
	args := []any{userID}
	if kw := strings.TrimSpace(keyword); kw != "" {
		where += " AND title LIKE ?"
		args = append(args, "%"+kw+"%")
	}

	var total int
	if err := DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM ai_conversation "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("Conversation_Query 统计失败: %w", err)
	}

	query := conversation_columns + where + " ORDER BY updated_at DESC, id DESC"
	qargs := append([]any{}, args...)
	if pageSize > 0 {
		offset := (page - 1) * pageSize
		if offset < 0 {
			offset = 0
		}
		query += " LIMIT ? OFFSET ?"
		qargs = append(qargs, pageSize, offset)
	}

	rows, err := DB.QueryContext(ctx, query, qargs...)
	if err != nil {
		return nil, 0, fmt.Errorf("Conversation_Query 失败: %w", err)
	}
	defer rows.Close()

	list := make([]Conversation_type, 0, 16)
	for rows.Next() {
		c, err := scanConversation(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("Conversation_Query 扫描失败: %w", err)
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("Conversation_Query 遍历失败: %w", err)
	}
	return list, total, nil
}

// Conversation_Delete 删除本人会话，级联删除消息 / 工具轨迹 / 反馈（单事务）。
// 归属校验前置：只有本人 key 会进入删除列表，返回实际删除的会话条数。
func Conversation_Delete(ctx context.Context, userID uint64, keys []string) (int64, error) {
	clean := make([]string, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		clean = append(clean, k)
	}
	if len(clean) == 0 {
		return 0, nil
	}

	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("Conversation_Delete 开事务失败: %w", err)
	}
	defer tx.Rollback()

	// 先取本人会话 id：既做归属过滤，也作为级联删除的依据
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(clean)), ",")
	qargs := make([]any, 0, len(clean)+1)
	qargs = append(qargs, userID)
	for _, k := range clean {
		qargs = append(qargs, k)
	}

	rows, err := tx.QueryContext(ctx,
		"SELECT id FROM ai_conversation WHERE user_id = ? AND conversation_key IN ("+placeholders+")", qargs...)
	if err != nil {
		return 0, fmt.Errorf("Conversation_Delete 查询会话失败: %w", err)
	}
	var ids []any
	for rows.Next() {
		var id uint64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, fmt.Errorf("Conversation_Delete 扫描会话失败: %w", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("Conversation_Delete 遍历会话失败: %w", err)
	}
	if len(ids) == 0 {
		return 0, nil
	}

	idPlaceholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	for _, table := range []string{"ai_feedback", "ai_tool_trace", "ai_message"} {
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM "+table+" WHERE conversation_id IN ("+idPlaceholders+")", ids...); err != nil {
			return 0, fmt.Errorf("Conversation_Delete 清理 %s 失败: %w", table, err)
		}
	}

	res, err := tx.ExecContext(ctx,
		"DELETE FROM ai_conversation WHERE id IN ("+idPlaceholders+")", ids...)
	if err != nil {
		return 0, fmt.Errorf("Conversation_Delete 删除会话失败: %w", err)
	}
	deleted, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("Conversation_Delete 取影响行数失败: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("Conversation_Delete 提交失败: %w", err)
	}
	return deleted, nil
}

// Conversation_Fork 把源会话消息复制到新会话（“在新对话中继续”）。
// 源会话不存在或不属于该用户时 ok=false（不区分 404/403，避免探测）。
// maxMsgs 为最多复制的消息条数（按最近优先取，写入时重编号）；
// 正文、思考过程、图表动作卡片一并复制，反馈与统计不复制。
func Conversation_Fork(ctx context.Context, userID uint64, srcKey, newKey, newTitle string, maxMsgs int) (Conversation_type, bool, error) {
	if maxMsgs <= 0 {
		maxMsgs = 100
	}

	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return Conversation_type{}, false, fmt.Errorf("Conversation_Fork 开事务失败: %w", err)
	}
	defer tx.Rollback()

	// 源会话归属校验：不属本人一律按不存在处理
	src, err := scanConversation(tx.QueryRowContext(ctx,
		conversation_columns+"WHERE conversation_key = ? AND user_id = ? LIMIT 1", srcKey, userID))
	if err == sql.ErrNoRows {
		return Conversation_type{}, false, nil
	}
	if err != nil {
		return Conversation_type{}, false, fmt.Errorf("Conversation_Fork 查询源会话失败: %w", err)
	}

	rows, err := tx.QueryContext(ctx,
		message_columns+`WHERE conversation_id = ? AND role IN ('user','assistant') AND status = ?
		  ORDER BY seq DESC, id DESC LIMIT ?`, src.Id, Message_Status_Normal, maxMsgs)
	if err != nil {
		return Conversation_type{}, false, fmt.Errorf("Conversation_Fork 查询源消息失败: %w", err)
	}
	msgs := make([]Message_type, 0, maxMsgs)
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			rows.Close()
			return Conversation_type{}, false, fmt.Errorf("Conversation_Fork 扫描源消息失败: %w", err)
		}
		msgs = append(msgs, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Conversation_type{}, false, fmt.Errorf("Conversation_Fork 遍历源消息失败: %w", err)
	}

	res, err := tx.ExecContext(ctx,
		"INSERT INTO ai_conversation (conversation_key, user_id, title, last_tag, last_intent, model_used, msg_count) VALUES (?, ?, ?, '', '', ?, ?)",
		newKey, userID, newTitle, src.Model_Used, len(msgs))
	if err != nil {
		return Conversation_type{}, false, fmt.Errorf("Conversation_Fork 新建会话失败: %w", err)
	}
	newID, err := res.LastInsertId()
	if err != nil {
		return Conversation_type{}, false, fmt.Errorf("Conversation_Fork 取新会话 id 失败: %w", err)
	}

	// 倒序取回，正序重编号写入（seq 从 1 开始）
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		// actions 是 json 列：空串不是合法 JSON，必须落 NULL
		actions := sql.NullString{String: m.Actions, Valid: strings.TrimSpace(m.Actions) != ""}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO ai_message (conversation_id, seq, role, content, reasoning, content_type, status, actions)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			newID, len(msgs)-i, m.Role, m.Content, m.Reasoning, m.Content_Type, Message_Status_Normal, actions); err != nil {
			return Conversation_type{}, false, fmt.Errorf("Conversation_Fork 复制消息失败: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return Conversation_type{}, false, fmt.Errorf("Conversation_Fork 提交失败: %w", err)
	}

	conv, ok, err := Conversation_Get(ctx, userID, newKey)
	if err != nil || !ok {
		return Conversation_type{}, false, fmt.Errorf("Conversation_Fork 回读新会话失败: ok=%v err=%w", ok, err)
	}
	return conv, true, nil
}

// Conversation_Set_Share 为本人会话设置/覆盖分享 key 与过期时间；命中返回 true。
// 覆盖式写入：重新分享后旧链接立即失效。
func Conversation_Set_Share(ctx context.Context, userID uint64, key, shareKey string, expireAt time.Time) (bool, error) {
	res, err := DB.ExecContext(ctx,
		"UPDATE ai_conversation SET share_key = ?, share_expire_at = ? WHERE conversation_key = ? AND user_id = ?",
		shareKey, expireAt, key, userID)
	if err != nil {
		return false, fmt.Errorf("Conversation_Set_Share 失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("Conversation_Set_Share 取影响行数失败: %w", err)
	}
	return n > 0, nil
}

// Conversation_Clear_Share 取消本人会话分享（清空 key 与过期时间，旧链接立即失效）。
func Conversation_Clear_Share(ctx context.Context, userID uint64, key string) (bool, error) {
	res, err := DB.ExecContext(ctx,
		"UPDATE ai_conversation SET share_key = NULL, share_expire_at = NULL WHERE conversation_key = ? AND user_id = ?",
		key, userID)
	if err != nil {
		return false, fmt.Errorf("Conversation_Clear_Share 失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("Conversation_Clear_Share 取影响行数失败: %w", err)
	}
	return n > 0, nil
}

// Conversation_Get_By_Share 按分享 key 取未过期会话（匿名查看，不限制 user_id）。
func Conversation_Get_By_Share(ctx context.Context, shareKey string, now time.Time) (Conversation_type, bool, error) {
	c, err := scanConversation(DB.QueryRowContext(ctx,
		conversation_columns+"WHERE share_key = ? AND share_expire_at > ? LIMIT 1", shareKey, now))
	if err == sql.ErrNoRows {
		return Conversation_type{}, false, nil
	}
	if err != nil {
		return Conversation_type{}, false, fmt.Errorf("Conversation_Get_By_Share 失败: %w", err)
	}
	return c, true, nil
}
