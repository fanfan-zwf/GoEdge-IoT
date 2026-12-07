/*
***************操作日志本地待补报表（log_operate_pending，表在本服务库 iot-core-server）***************
	操作日志的事实源在用户服务库 log_operate，Core 只负责组装 Log_Row 并异步上报
	/api/v1.0/internal/log/add。本文件提供"上报失败时先落本地、后台补报成功后删除"的读写：
	  - 正常链路：用户服务写成功，本表不产生任何行，长期为空；
	  - 异常链路（超时 / 用户服务宕机 / 非 200）：emit 把该行写入本表，后台每 30s 重发；
	  - 补报成功即删除，避免表膨胀；单表上限由 handler 侧控制（默认 5000 条）。
	本表与用户服务 log_operate **同结构**（列名 / 类型 / 长度一致），补报时整行搬运，
	不丢字段，也不必做字段映射。本表不是日志查询源，前端日志页不读这里。
*/

package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// pendingTimeout 单条 pending 读写超时：补报任务按批处理，单条卡住不能拖垮整轮
const pendingTimeout = 5 * time.Second

// Log_Pending_Add 写入一条待补报日志；Id 由库自增，Create_Time 保留事件原值
// （补报时用户服务按该时间落库，保证审计时间不漂移）。
func Log_Pending_Add(row Log_Row) error {
	ctx, cancel := context.WithTimeout(context.Background(), pendingTimeout)
	defer cancel()

	_, err := DB.ExecContext(ctx,
		"INSERT INTO `log_operate_pending` (`Type`,`Operate`,`Operator`,`Content`,`Create_Time`,`Ip`) VALUES (?,?,?,?,?,?)",
		string(row.Type), string(row.Operate), row.Operator,
		nullIfEmpty(row.Content), resolveLogTime(row.Create_Time), row.Ip,
	)
	if err != nil {
		return fmt.Errorf("写入待补报日志失败：%w", err)
	}
	return nil
}

// Log_Pending_Query 按 Id 升序取最多 limit 条（先进先出，保证事件顺序）
func Log_Pending_Query(limit int) ([]Log_Row, error) {
	if limit <= 0 {
		limit = 100
	}
	ctx, cancel := context.WithTimeout(context.Background(), pendingTimeout)
	defer cancel()

	rows, err := DB.QueryContext(ctx,
		"SELECT `Id`,`Type`,`Operate`,`Operator`,`Content`,`Create_Time`,`Ip` FROM `log_operate_pending` ORDER BY `Id` LIMIT ?", limit)
	if err != nil {
		return nil, fmt.Errorf("查询待补报日志失败：%w", err)
	}
	defer rows.Close()

	out := make([]Log_Row, 0, limit)
	for rows.Next() {
		var (
			row     Log_Row
			content sql.NullString
		)
		if err := rows.Scan(&row.Id, &row.Type, &row.Operate, &row.Operator, &content, &row.Create_Time, &row.Ip); err != nil {
			return nil, fmt.Errorf("扫描待补报日志失败：%w", err)
		}
		row.Content = content.String
		out = append(out, row)
	}
	return out, rows.Err()
}

// Log_Pending_Del 删除补报成功的行
func Log_Pending_Del(id uint) error {
	ctx, cancel := context.WithTimeout(context.Background(), pendingTimeout)
	defer cancel()

	if _, err := DB.ExecContext(ctx, "DELETE FROM `log_operate_pending` WHERE `Id`=?", id); err != nil {
		return fmt.Errorf("删除待补报日志失败：%w", err)
	}
	return nil
}

// Log_Pending_Count 待补报条数：emit 写入前用它做上限保护，避免用户服务长期不可用时表无限增长
func Log_Pending_Count() (uint, error) {
	ctx, cancel := context.WithTimeout(context.Background(), pendingTimeout)
	defer cancel()

	var n uint
	if err := DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM `log_operate_pending`").Scan(&n); err != nil {
		return 0, fmt.Errorf("统计待补报日志失败：%w", err)
	}
	return n, nil
}

// nullIfEmpty 空串写 NULL：与用户服务 log_operate.Content 的语义保持一致（NULL = 无详情）
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
