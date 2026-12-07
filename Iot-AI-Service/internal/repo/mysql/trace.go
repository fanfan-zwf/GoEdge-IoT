/*
* 日期: 2026.12.07
* 作用: AI 工具调用轨迹数据访问层（ai_tool_trace）。
*
*       每轮每个工具调用落一行：模型原始参数（arguments_raw）+ 解析后的参数（arguments_json）
*       + 结果（result_json）+ 聚合摘要（result_snapshot）。
*       result_snapshot 只存喂给模型的聚合结果，绝不存两万条原始样本；
*       轨迹随会话级联删除。
 */
package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Tool_Trace_type 一行工具轨迹。
type Tool_Trace_type struct {
	Id              uint64
	Conversation_Id uint64
	Message_Id      uint64
	Round_No        int
	Tool_Name       string
	Arguments_Json  string // JSON 文本；空串写 NULL
	Arguments_Raw   string // 模型原始参数串，可空
	Result_Json     string // JSON 文本；空串写 NULL
	Result_Snapshot string // 喂给模型的聚合结果（必填）
	Series_JSON     string // 图表降采样曲线（仅 query_ts_data 成功时写）
	Point_Count     int
	Ok              bool
	Error_Code      string
	Duration_Ms     int
}

// Tool_Trace_Insert 写一条工具轨迹，返回自增 id（query_ts_data 的 traceId）。
func Tool_Trace_Insert(ctx context.Context, t Tool_Trace_type) (uint64, error) {
	argJSON := nullJSON(t.Arguments_Json)
	resJSON := nullJSON(t.Result_Json)
	argRaw := sql.NullString{String: t.Arguments_Raw, Valid: strings.TrimSpace(t.Arguments_Raw) != ""}
	seriesJSON := nullJSON(t.Series_JSON)

	res, err := DB.ExecContext(ctx,
		`INSERT INTO ai_tool_trace
		   (conversation_id, message_id, round_no, tool_name, arguments_json, arguments_raw,
		    result_json, result_snapshot, series_json, point_count, ok, error_code, duration_ms)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.Conversation_Id, t.Message_Id, t.Round_No, t.Tool_Name, argJSON, argRaw,
		resJSON, t.Result_Snapshot, seriesJSON, t.Point_Count, boolToInt(t.Ok), t.Error_Code, t.Duration_Ms)
	if err != nil {
		return 0, fmt.Errorf("Tool_Trace_Insert 失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("Tool_Trace_Insert 取 id 失败: %w", err)
	}
	return uint64(id), nil
}

// Tool_Trace_Update_Result 回写最终结果（query_ts_data 落轨迹后才拿到 traceId，需要补进 result_json）。
func Tool_Trace_Update_Result(ctx context.Context, id uint64, resultJSON string) error {
	_, err := DB.ExecContext(ctx, `UPDATE ai_tool_trace SET result_json = ? WHERE id = ?`, nullJSON(resultJSON), id)
	if err != nil {
		return fmt.Errorf("Tool_Trace_Update_Result 失败: %w", err)
	}
	return nil
}

// Tool_Trace_Resolve_Chart 取一条可用于绘图的时序轨迹：
// traceID>0 时按 id + messageId 精确校验；否则回退到本消息最近一次成功的时序查询。
func Tool_Trace_Resolve_Chart(ctx context.Context, messageID, traceID uint64) (*Tool_Trace_type, error) {
	query := `SELECT id, conversation_id, message_id, round_no, tool_name, arguments_json, arguments_raw,
	                 result_json, result_snapshot, series_json, point_count, ok, error_code, duration_ms
	            FROM ai_tool_trace
	           WHERE message_id = ? AND tool_name = 'query_ts_data' AND ok = 1
	                 AND series_json IS NOT NULL`
	args := []any{messageID}
	if traceID > 0 {
		query += " AND id = ?"
		args = append(args, traceID)
	}
	query += " ORDER BY id DESC LIMIT 1"

	var (
		t       Tool_Trace_type
		argJSON sql.NullString
		argRaw  sql.NullString
		resJSON sql.NullString
		series  sql.NullString
		ok      int
	)
	err := DB.QueryRowContext(ctx, query, args...).Scan(&t.Id, &t.Conversation_Id, &t.Message_Id, &t.Round_No,
		&t.Tool_Name, &argJSON, &argRaw, &resJSON, &t.Result_Snapshot, &series, &t.Point_Count,
		&ok, &t.Error_Code, &t.Duration_Ms)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("Tool_Trace_Resolve_Chart 失败: %w", err)
	}
	t.Arguments_Json = argJSON.String
	t.Arguments_Raw = argRaw.String
	t.Result_Json = resJSON.String
	t.Series_JSON = series.String
	t.Ok = ok == 1
	return &t, nil
}

// Tool_Trace_Get_Owned_Series 按 traceId 取绘图数据，必须回溯到「本人会话下的消息」；
// 不匹配（不存在 / 越权）一律返回 nil，由 handler 统一按 404 处理，避免探测。
func Tool_Trace_Get_Owned_Series(ctx context.Context, userID, traceID uint64) (*Tool_Trace_type, error) {
	var (
		t       Tool_Trace_type
		argJSON sql.NullString
		series  sql.NullString
	)
	err := DB.QueryRowContext(ctx,
		`SELECT t.id, t.tool_name, t.arguments_json, t.series_json, t.point_count
		   FROM ai_tool_trace t
		   JOIN ai_message m ON m.id = t.message_id
		   JOIN ai_conversation c ON c.id = m.conversation_id
		  WHERE t.id = ? AND c.user_id = ?
		        AND t.tool_name = 'query_ts_data' AND t.series_json IS NOT NULL
		  LIMIT 1`, traceID, userID).Scan(&t.Id, &t.Tool_Name, &argJSON, &series, &t.Point_Count)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("Tool_Trace_Get_Owned_Series 失败: %w", err)
	}
	t.Arguments_Json = argJSON.String
	t.Series_JSON = series.String
	return &t, nil
}

// Tool_Trace_Query_By_Conversation 按会话查轨迹（排查/二期训练样本回流用，正序）。
func Tool_Trace_Query_By_Conversation(ctx context.Context, conversationID uint64, limit int) ([]Tool_Trace_type, error) {
	query := `SELECT id, conversation_id, message_id, round_no, tool_name, arguments_json, arguments_raw,
	                 result_json, result_snapshot, series_json, point_count, ok, error_code, duration_ms
	            FROM ai_tool_trace WHERE conversation_id = ? ORDER BY id ASC`
	args := []any{conversationID}
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}

	rows, err := DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("Tool_Trace_Query_By_Conversation 失败: %w", err)
	}
	defer rows.Close()

	list := make([]Tool_Trace_type, 0, 8)
	for rows.Next() {
		var (
			t       Tool_Trace_type
			argJSON sql.NullString
			argRaw  sql.NullString
			resJSON sql.NullString
			series  sql.NullString
			ok      int
		)
		if err := rows.Scan(&t.Id, &t.Conversation_Id, &t.Message_Id, &t.Round_No, &t.Tool_Name,
			&argJSON, &argRaw, &resJSON, &t.Result_Snapshot, &series, &t.Point_Count,
			&ok, &t.Error_Code, &t.Duration_Ms); err != nil {
			return nil, fmt.Errorf("Tool_Trace_Query_By_Conversation 扫描失败: %w", err)
		}
		t.Arguments_Json = argJSON.String
		t.Arguments_Raw = argRaw.String
		t.Result_Json = resJSON.String
		t.Series_JSON = series.String
		t.Ok = ok == 1
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Tool_Trace_Query_By_Conversation 遍历失败: %w", err)
	}
	return list, nil
}

// nullJSON 空串写成 SQL NULL（json 列不接受空串）。
func nullJSON(s string) sql.NullString {
	s = strings.TrimSpace(s)
	return sql.NullString{String: s, Valid: s != ""}
}

// boolToInt bool → tinyint（1/0）。
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
