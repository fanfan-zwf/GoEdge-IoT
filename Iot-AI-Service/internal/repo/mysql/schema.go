/*
 * 日期: 2026.12.07
 * 作用: MySQL 表结构只读比对（与 Core / 用户服务同一口径）。
 *
 *       程序不建表、不加列、不改表：启动时把 expectTableRules 与目标库逐表逐列比对，
 *       差异汇总后打 ERROR 日志再 panic，部署时能一次看到完整问题清单。
 *       表结构由 deploy/iot-ai-server.sql 创建，两者必须同步修改。
 */

package mysql

import (
	"database/sql"
	"fmt"
	"log"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

// ---------------------- 1. 字段级别配置 ----------------------
type ColumnRule struct {
	ColumnName   string // 字段名
	ColumnType   string // 字段类型（如 int、varchar(255)、bigint unsigned）
	IsAutoInc    bool   // 是否自增（程序预期）
	IsRequired   bool   // 是否非空
	IsPrimaryKey bool   // 是否主键（自增字段必须设为 true）
	IsIndex      bool   // 预期有普通索引（仅作结构声明，程序不建表也不校验索引，索引由部署 SQL 保证）
	IsUnique     bool   // 预期有唯一索引（同上，仅作声明；复合唯一键无法在此表达，见各表注释）
	DefaultValue string // 默认值规则：
	// - ""        ：无默认值（可空字段→数据库默认 NULL；非空字段→必须传值）
	// - "任意字符串"：字符串默认值（代码自动加单引号）
	// - "0"/"123" ：数值默认值
	// - "CURRENT_TIMESTAMP"：时间默认值
}

// ---------------------- 2. 表级别配置 ----------------------
type TableRule struct {
	TableName string // 数据库表名
	Columns   []ColumnRule
}

// ---------------------- 3. 程序预期的表规则（比对基准）----------------------
// 4 张表：会话 / 消息 / 工具轨迹 / 反馈（设计文档 §8.2–§8.4 口径，补 user_id 与 status）。
// 列名统一小写下划线；接口层再转成 camelCase 回给前端。
var expectTableRules = []TableRule{
	{
		// 会话：一个用户的一条对话线索。conversation_key 是前端可见的稳定标识，
		// user_id 归属校验在 repo 层做（越权一律按会话不存在处理）。
		// last_* 记录上一轮工具调用的点位与时间区间，供"那昨天呢"这类省略式追问补全。
		TableName: "ai_conversation",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "conversation_key", ColumnType: "varchar(64)", IsRequired: true, IsUnique: true},
			{ColumnName: "user_id", ColumnType: "bigint unsigned", IsRequired: true, IsIndex: true},
			{ColumnName: "title", ColumnType: "varchar(120)", IsRequired: true}, // 首条用户消息前 20 字
			{ColumnName: "last_tag", ColumnType: "varchar(255)", IsRequired: true},
			{ColumnName: "last_range_start", ColumnType: "datetime"}, // NULL=尚未查过时序
			{ColumnName: "last_range_end", ColumnType: "datetime"},
			{ColumnName: "last_intent", ColumnType: "varchar(32)", IsRequired: true},
			{ColumnName: "model_used", ColumnType: "varchar(64)", IsRequired: true},
			{ColumnName: "msg_count", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "share_key", ColumnType: "varchar(64)", IsUnique: true}, // NULL=未分享；唯一索引 uk_share_key
			{ColumnName: "share_expire_at", ColumnType: "datetime"},              // NULL=未分享或已过期
			{ColumnName: "created_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "updated_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"}, // 库上带 ON UPDATE，不比对该属性
		},
	}, {
		// 消息：seq 在会话内递增（按 seq 排序渲染）；status 0=生成中 1=正常 2=中断 3=错误，
		// 启动时会把上次崩溃遗留的 status=0 统一改成 3。
		// citations / actions 为二期 RAG 与动作预留，首期恒写 NULL。
		TableName: "ai_message",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "conversation_id", ColumnType: "bigint unsigned", IsRequired: true, IsIndex: true},
			{ColumnName: "seq", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "role", ColumnType: "varchar(16)", IsRequired: true}, // user / assistant / system / tool
			{ColumnName: "content", ColumnType: "mediumtext", IsRequired: true},
			{ColumnName: "reasoning", ColumnType: "mediumtext", IsRequired: true},     // 深度思考全量文本（生成结束时一次性写回）
			{ColumnName: "content_type", ColumnType: "varchar(16)", IsRequired: true}, // text（二期 markdown）
			{ColumnName: "status", ColumnType: "tinyint", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "citations", ColumnType: "json"},
			{ColumnName: "actions", ColumnType: "json"},
			{ColumnName: "tokens_in", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "tokens_out", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "latency_ms", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "created_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	}, {
		// 工具轨迹：每轮工具调用一行，供审计与二期训练样本回流。
		// arguments_raw 存模型原始参数串（JSON 解析失败时也能回溯）；
		// result_snapshot 存聚合后的结果摘要，不存两万条原始样本。
		TableName: "ai_tool_trace",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "conversation_id", ColumnType: "bigint unsigned", IsRequired: true, IsIndex: true},
			{ColumnName: "message_id", ColumnType: "bigint unsigned", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "round_no", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "tool_name", ColumnType: "varchar(64)", IsRequired: true},
			{ColumnName: "arguments_json", ColumnType: "json"},
			{ColumnName: "arguments_raw", ColumnType: "text"},
			{ColumnName: "result_json", ColumnType: "json"},
			{ColumnName: "result_snapshot", ColumnType: "mediumtext", IsRequired: true},
			{ColumnName: "series_json", ColumnType: "mediumtext"},                               // 图表降采样曲线（仅前端画图，不进模型上下文）
			{ColumnName: "point_count", ColumnType: "int", IsRequired: true, DefaultValue: "0"}, // series_json 点数
			{ColumnName: "ok", ColumnType: "tinyint", IsRequired: true, DefaultValue: "0"},      // 1=成功 0=失败
			{ColumnName: "error_code", ColumnType: "varchar(32)", IsRequired: true},
			{ColumnName: "duration_ms", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "created_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	}, {
		// 反馈：点赞/踩 + 原因 + 纠正答案，二期训练样本的直接来源。
		// 唯一键 (message_id, user_id) 由部署 SQL 保证，接口按 upsert 语义覆盖。
		TableName: "ai_feedback",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "conversation_id", ColumnType: "bigint unsigned", IsRequired: true},
			{ColumnName: "message_id", ColumnType: "bigint unsigned", IsRequired: true, IsUnique: true},
			{ColumnName: "user_id", ColumnType: "bigint unsigned", IsRequired: true},
			{ColumnName: "rating", ColumnType: "tinyint", IsRequired: true, DefaultValue: "0"},     // 1=有帮助 -1=没帮助
			{ColumnName: "is_correct", ColumnType: "tinyint", IsRequired: true, DefaultValue: "0"}, // 1=正确 -1=不正确 0=未评
			{ColumnName: "reason_code", ColumnType: "varchar(32)", IsRequired: true},
			{ColumnName: "comment", ColumnType: "varchar(500)", IsRequired: true},
			{ColumnName: "corrected_answer", ColumnType: "mediumtext"},
			{ColumnName: "created_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	},
}

// ---------------------- 4. 规则自检 ----------------------

// validateAutoIncConfig 自增字段最多一个，且必须同时声明为主键。
func validateAutoIncConfig(tableRule TableRule) error {
	var autoIncCols []string
	var primaryKeyCols []string
	for _, col := range tableRule.Columns {
		if col.IsAutoInc {
			autoIncCols = append(autoIncCols, col.ColumnName)
		}
		if col.IsPrimaryKey {
			primaryKeyCols = append(primaryKeyCols, col.ColumnName)
		}
	}

	if len(autoIncCols) > 1 {
		return fmt.Errorf("表[%s]配置了多个自增字段：%v（MySQL仅允许一个自增字段）", tableRule.TableName, autoIncCols)
	}
	if len(autoIncCols) == 1 && len(primaryKeyCols) == 0 {
		return fmt.Errorf("表[%s]自增字段[%s]未配置为主键（IsPrimaryKey=true）", tableRule.TableName, autoIncCols[0])
	}
	if len(autoIncCols) == 1 && len(primaryKeyCols) > 0 {
		for _, pk := range primaryKeyCols {
			if pk == autoIncCols[0] {
				return nil
			}
		}
		return fmt.Errorf("表[%s]自增字段[%s]未设为主键，主键字段为：%v", tableRule.TableName, autoIncCols[0], primaryKeyCols)
	}
	return nil
}

// validateColumnType 校验字段类型是否为 MySQL 合法类型（支持任意 varchar(n)）。
func validateColumnType(tableName string, columns []ColumnRule) error {
	baseValidTypes := map[string]bool{
		"int": true, "int unsigned": true,
		"tinyint": true,
		"bigint":  true, "bigint unsigned": true,
		"text": true, "mediumtext": true, "longtext": true,
		"json":     true,
		"datetime": true, "timestamp": true,
	}
	validPrefixes := map[string]bool{
		"int(": true, "tinyint(": true, "bigint(": true, "varchar(": true,
	}

	for _, col := range columns {
		colType := strings.TrimSpace(col.ColumnType)
		isLegal := baseValidTypes[colType]

		if !isLegal && strings.HasPrefix(colType, "decimal(") {
			inner := strings.TrimSuffix(strings.TrimPrefix(colType, "decimal("), ")")
			parts := strings.Split(inner, ",")
			if len(parts) == 2 && isNumeric(parts[0]) && isNumeric(parts[1]) {
				isLegal = true
			}
		}

		if !isLegal {
			for prefix := range validPrefixes {
				if strings.HasPrefix(colType, prefix) {
					if isNumeric(strings.TrimSuffix(strings.TrimPrefix(colType, prefix), ")")) {
						isLegal = true
						break
					}
				}
			}
		}

		if !isLegal && strings.Contains(colType, " ") {
			parts := strings.Split(colType, " ")
			if len(parts) == 2 && parts[1] == "unsigned" {
				baseType := parts[0]
				isLegal = baseValidTypes[baseType]
				if !isLegal {
					for prefix := range validPrefixes {
						if strings.HasPrefix(baseType, prefix) {
							if isNumeric(strings.TrimSuffix(strings.TrimPrefix(baseType, prefix), ")")) {
								isLegal = true
								break
							}
						}
					}
				}
			}
		}

		if !isLegal {
			return fmt.Errorf("表[%s]字段[%s]配置了非法MySQL类型：%s", tableName, col.ColumnName, colType)
		}
	}
	return nil
}

// isNumeric 字符串是否全为数字。
func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// ---------------------- 5. 读取实际表结构 ----------------------

// checkTableExists 表是否存在于当前库。
func checkTableExists(tableName string) (bool, error) {
	query := `
		SELECT COUNT(*) FROM information_schema.TABLES 
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?
	`
	var count int
	if err := DB.QueryRow(query, tableName).Scan(&count); err != nil {
		return false, fmt.Errorf("检查表[%s]存在性失败：%w", tableName, err)
	}
	return count > 0, nil
}

// getTableColumns 读取表的实际列信息（类型 / 自增 / 非空 / 默认值 / 主键）。
func getTableColumns(tableName string) (map[string]ColumnRule, error) {
	query := `
		SELECT COLUMN_NAME, COLUMN_TYPE, EXTRA, IS_NULLABLE, COLUMN_DEFAULT, COLUMN_COMMENT, COLUMN_KEY
		FROM information_schema.COLUMNS 
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?
	`
	rows, err := DB.Query(query, tableName)
	if err != nil {
		return nil, fmt.Errorf("读取表[%s]字段失败：%w", tableName, err)
	}
	defer rows.Close()

	actualColumns := make(map[string]ColumnRule)
	for rows.Next() {
		var (
			colName    string
			colType    string
			extra      string
			isNullable string
			colDefault sql.NullString // 数据库默认值（NULL 时 Valid=false）
			colComment sql.NullString
			columnKey  string // 判断是否为主键（PRI）
		)
		if err := rows.Scan(&colName, &colType, &extra, &isNullable, &colDefault, &colComment, &columnKey); err != nil {
			return nil, fmt.Errorf("扫描字段失败：%w", err)
		}

		// 解析默认值：COLUMN_DEFAULT 为 NULL 时标记为 "NULL"，否则原样保留（含空串）
		var defaultValue string
		if !colDefault.Valid {
			defaultValue = "NULL"
		} else {
			defaultValue = colDefault.String
		}

		actualColumns[colName] = ColumnRule{
			ColumnName:   colName,
			ColumnType:   colType,
			IsAutoInc:    extra == "auto_increment",
			IsRequired:   isNullable == "NO",
			IsPrimaryKey: columnKey == "PRI",
			DefaultValue: defaultValue,
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历表[%s]字段时出错：%w", tableName, err)
	}
	return actualColumns, nil
}

// ---------------------- 6. 结构比对逻辑（只读，不执行任何 DDL）----------------------

// checkTableStructure 比对单张表与预期规则的差异，只收集问题。
func checkTableStructure(tableRule TableRule) []string {
	tableName := tableRule.TableName

	if err := validateAutoIncConfig(tableRule); err != nil {
		return []string{fmt.Sprintf("规则自增配置非法：%v", err)}
	}
	if err := validateColumnType(tableName, tableRule.Columns); err != nil {
		return []string{fmt.Sprintf("规则字段类型配置非法：%v", err)}
	}

	// 1. 表是否存在（缺失只报错，不建表）
	exists, err := checkTableExists(tableName)
	if err != nil {
		return []string{fmt.Sprintf("检查存在性异常：%v", err)}
	}
	if !exists {
		return []string{"表不存在（程序不自动建表，请先导入正确的库结构）"}
	}

	// 2. 读取实际字段信息
	actualCols, err := getTableColumns(tableName)
	if err != nil {
		return []string{fmt.Sprintf("读取字段异常：%v", err)}
	}

	// 3. 遍历预期字段逐项比对
	var problems []string
	for _, expectCol := range tableRule.Columns {
		actualCol, ok := actualCols[expectCol.ColumnName]
		if !ok {
			problems = append(problems, fmt.Sprintf("字段[%s]缺失（程序不自动加列）", expectCol.ColumnName))
			continue
		}

		var diff []string
		if actualCol.ColumnType != expectCol.ColumnType {
			diff = append(diff, fmt.Sprintf("类型不匹配（预期：%s，实际：%s）", expectCol.ColumnType, actualCol.ColumnType))
		}
		if actualCol.IsAutoInc != expectCol.IsAutoInc {
			diff = append(diff, fmt.Sprintf("自增属性不匹配（预期：%t，实际：%t）", expectCol.IsAutoInc, actualCol.IsAutoInc))
		}
		if actualCol.IsRequired != expectCol.IsRequired {
			diff = append(diff, fmt.Sprintf("非空属性不匹配（预期：%t，实际：%t）", expectCol.IsRequired, actualCol.IsRequired))
		}
		if actualCol.IsPrimaryKey != expectCol.IsPrimaryKey {
			diff = append(diff, fmt.Sprintf("主键属性不匹配（预期：%t，实际：%t）", expectCol.IsPrimaryKey, actualCol.IsPrimaryKey))
		}

		// 默认值比对（沿用 Core 的豁免规则）
		isDefaultMatch := false
		if expectCol.IsAutoInc {
			isDefaultMatch = true // 自增字段不比默认值
		} else {
			switch {
			case expectCol.DefaultValue == "":
				// 预期无默认值：可空列要求实际 NULL；非空列 "" 与 "NULL" 均视为匹配
				if !expectCol.IsRequired && actualCol.DefaultValue == "NULL" {
					isDefaultMatch = true
				}
				if expectCol.IsRequired && (actualCol.DefaultValue == "" || actualCol.DefaultValue == "NULL") {
					isDefaultMatch = true
				}
			default:
				isDefaultMatch = actualCol.DefaultValue == expectCol.DefaultValue
			}
		}
		if !isDefaultMatch {
			diff = append(diff, fmt.Sprintf("默认值不匹配（预期：%q，实际：%q）", expectCol.DefaultValue, actualCol.DefaultValue))
		}

		if len(diff) > 0 {
			problems = append(problems, fmt.Sprintf("字段[%s]：%s", expectCol.ColumnName, strings.Join(diff, "；")))
		}
	}

	return problems
}

// CheckSqlStructure 启动时把所有预期表与实际库比对一遍：
// 汇总全部差异后统一打日志再 panic，便于部署时一次看完整问题清单。
func CheckSqlStructure() {
	var total int
	for _, tableRule := range expectTableRules {
		for _, p := range checkTableStructure(tableRule) {
			total++
			log.Printf("ERROR 表结构不符合预期 | 表=%s | %s", tableRule.TableName, p)
		}
	}

	if total > 0 {
		panic(fmt.Sprintf("数据库结构校验未通过：共 %d 处差异（详见上方 ERROR 日志；请确认部署库结构与 expectTableRules 一致）", total))
	}
}
