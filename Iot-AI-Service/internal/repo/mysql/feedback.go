/*
* 日期: 2026.12.07
* 作用: AI 回答反馈数据访问层（ai_feedback）。
*
*       两个独立维度：rating=是否有帮助（1 有帮助 / -1 没帮助）、is_correct=回复是否正确
*       （1 正确 / -1 不正确 / 0 未评）；原因码 + 文字说明 + 纠正答案跟随维度保存。
*       唯一键 (message_id, user_id) 由部署 SQL 保证，接口按 upsert 语义覆盖，
*       只提交某一维度时另一维度保持原值（IF(VALUES(x)=0, x, VALUES(x))）。
*       反馈是二期训练样本的直接来源，故纠正答案用 MEDIUMTEXT 保留完整文本。
 */
package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Feedback_type 一行反馈。
type Feedback_type struct {
	Id               uint64
	Conversation_Id  uint64
	Message_Id       uint64
	User_Id          uint64
	Rating           int
	Is_Correct       int // 0 未评 / 1 正确 / -1 不正确
	Reason_Code      string
	Comment          string
	Corrected_Answer string // 可空
	Created_At       time.Time
}

// Feedback_Upsert 写入/覆盖一条反馈（message_id + user_id 唯一）。
func Feedback_Upsert(ctx context.Context, f Feedback_type) error {
	corrected := sql.NullString{String: f.Corrected_Answer, Valid: strings.TrimSpace(f.Corrected_Answer) != ""}

	_, err := DB.ExecContext(ctx,
		`INSERT INTO ai_feedback
		   (conversation_id, message_id, user_id, rating, is_correct, reason_code, comment, corrected_answer)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE
		   rating = IF(VALUES(rating) = 0, rating, VALUES(rating)),
		   is_correct = IF(VALUES(is_correct) = 0, is_correct, VALUES(is_correct)),
		   reason_code = IF(VALUES(rating) = -1 OR VALUES(is_correct) = -1, VALUES(reason_code), reason_code),
		   comment = IF(VALUES(rating) = -1 OR VALUES(is_correct) = -1, VALUES(comment), comment),
		   corrected_answer = IF(VALUES(rating) = -1 OR VALUES(is_correct) = -1, VALUES(corrected_answer), corrected_answer)`,
		f.Conversation_Id, f.Message_Id, f.User_Id, f.Rating, f.Is_Correct, f.Reason_Code, f.Comment, corrected)
	if err != nil {
		return fmt.Errorf("Feedback_Upsert 失败: %w", err)
	}
	return nil
}

// Feedback_Query_By_MessageIDs 批量取某用户对这些消息的反馈（消息列表回显"已赞/已踩"）。
func Feedback_Query_By_MessageIDs(ctx context.Context, userID uint64, messageIDs []uint64) (map[uint64]Feedback_type, error) {
	out := make(map[uint64]Feedback_type, len(messageIDs))
	if len(messageIDs) == 0 {
		return out, nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(messageIDs)), ",")
	args := make([]any, 0, len(messageIDs)+1)
	args = append(args, userID)
	for _, id := range messageIDs {
		args = append(args, id)
	}

	rows, err := DB.QueryContext(ctx,
		`SELECT id, conversation_id, message_id, user_id, rating, is_correct, reason_code, comment, corrected_answer, created_at
		   FROM ai_feedback WHERE user_id = ? AND message_id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("Feedback_Query_By_MessageIDs 失败: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			f         Feedback_type
			corrected sql.NullString
		)
		if err := rows.Scan(&f.Id, &f.Conversation_Id, &f.Message_Id, &f.User_Id, &f.Rating, &f.Is_Correct,
			&f.Reason_Code, &f.Comment, &corrected, &f.Created_At); err != nil {
			return nil, fmt.Errorf("Feedback_Query_By_MessageIDs 扫描失败: %w", err)
		}
		f.Corrected_Answer = corrected.String
		out[f.Message_Id] = f
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("Feedback_Query_By_MessageIDs 遍历失败: %w", err)
	}
	return out, nil
}
