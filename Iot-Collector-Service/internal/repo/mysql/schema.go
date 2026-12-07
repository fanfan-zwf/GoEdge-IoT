/*
* 日期: 2026.3.21 PM10:11
* 作者: 范范zwf
* 作用: mysql 检查表结构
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
	ColumnType   string // 字段类型（如 int(11)、varchar(255)、int unsigned）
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
	TableName string // 数据库表名（推荐小写，避免和关键字冲突）
	// TableComment string       // 表注释（写入数据库）
	Columns []ColumnRule // 字段列表
}

// ---------------------- 3. 程序预期的表规则（比对基准）----------------------
// 这里只声明“程序运行所需的表与列”，启动时与目标库逐项比对；
// 表结构本身由部署时导入的 SQL 创建，程序不建表、不加列、不改表。
// 新增接口用到新表/新列时，必须同步补到本处，否则部署库缺失会直接报结构差异。
var expectTableRules = []TableRule{
	{
		TableName: "APP_Config", // 采集配置信息
		Columns: []ColumnRule{
			{ColumnName: "Id", ColumnType: "int unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true, IsUnique: true},
			{ColumnName: "Ket", ColumnType: "varchar(100)", IsRequired: true, IsIndex: true},
			{ColumnName: "Value", ColumnType: "varchar(200)"},
		},
	}, {
		TableName: "Drive_Config", // 驱动配置
		Columns: []ColumnRule{
			{ColumnName: "Id", ColumnType: "int unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true, IsUnique: true},
			{ColumnName: "Type", ColumnType: "varchar(100)", IsRequired: true, IsIndex: true},
			{ColumnName: "Name", ColumnType: "varchar(100)", IsRequired: true},
			{ColumnName: "Config", ColumnType: "json"},
			{ColumnName: "Points_Length", ColumnType: "int unsigned", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "Creation_Time", ColumnType: "datetime", IsRequired: true},
		},
	}, {
		TableName: "Point_Config", // 点位配置
		Columns: []ColumnRule{
			{ColumnName: "Id", ColumnType: "int unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true, IsIndex: true, IsUnique: true},
			{ColumnName: "Drive_Id", ColumnType: "int unsigned", IsRequired: true, IsIndex: true},
			{ColumnName: "Tag", ColumnType: "varchar(300)", IsRequired: true, IsUnique: true},
			{ColumnName: "Description", ColumnType: "varchar(300)"},
			{ColumnName: "Config", ColumnType: "varchar(200)", IsRequired: true},
			{ColumnName: "Conversion", ColumnType: "varchar(255)", IsRequired: true, DefaultValue: ""},
			{ColumnName: "RW_Cancel", ColumnType: "tinyint", IsRequired: true},
			{ColumnName: "Value_Type", ColumnType: "tinyint", IsRequired: true},
			{ColumnName: "Creation_Time", ColumnType: "datetime", IsRequired: true},
		},
	}, {
		TableName: "tag_tree", // 点位 Tag 路径派生的懒加载树（文件夹节点 + 点位叶子节点）
		Columns: []ColumnRule{
			{ColumnName: "Id", ColumnType: "int unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true, IsIndex: true, IsUnique: true},
			{ColumnName: "Host", ColumnType: "varchar(200)", IsRequired: true, IsIndex: true},                         // 归属服务标识；纯路径 Tag（/a/b）为空串
			{ColumnName: "Parent_Id", ColumnType: "int unsigned", IsRequired: true, IsIndex: true, DefaultValue: "0"}, // 邻接表父节点，0=根
			{ColumnName: "Name", ColumnType: "varchar(300)", IsRequired: true},                                        // 本段名称（不含 host）
			{ColumnName: "Path", ColumnType: "varchar(700)", IsRequired: true, IsUnique: true},                        // host 限定的全路径，唯一键，保证导入幂等
			{ColumnName: "Level", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},                         // 树层级，路径首段=1
			{ColumnName: "Node_Type", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},                     // 1=纯文件夹 2=纯点位 3=既是点位又是文件夹
			{ColumnName: "Point_Id", ColumnType: "int unsigned", IsIndex: true},                                       // 非空=可选中点位，指向 Point_Config.Id；NULL=纯文件夹
			{ColumnName: "Has_Children", ColumnType: "tinyint", IsRequired: true, DefaultValue: "0"},                  // 1=有子节点，懒加载据此显示展开箭头
			{ColumnName: "Creation_Time", ColumnType: "datetime", IsRequired: true},
		},
	}, {
		TableName: "Alarm_Config", // 报警配置
		Columns: []ColumnRule{
			{ColumnName: "Id", ColumnType: "int unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true, IsIndex: true, IsUnique: true},
			{ColumnName: "Point_Id", ColumnType: "int unsigned", IsRequired: true, IsIndex: true},
			{ColumnName: "Tag", ColumnType: "varchar(300)", IsRequired: true, IsUnique: true},
			{ColumnName: "Config", ColumnType: "varchar(200)", IsRequired: true},
			{ColumnName: "Group", ColumnType: "int unsigned", IsRequired: true},
			{ColumnName: "Creation_Time", ColumnType: "datetime", IsRequired: true},
		},
	}, {
		TableName: "Alarm_Data", // 报警数据
		Columns: []ColumnRule{
			{ColumnName: "Id", ColumnType: "int unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true, IsIndex: true, IsUnique: true},
			{ColumnName: "Alarm_Id", ColumnType: "int unsigned", IsRequired: true, IsIndex: true},
			{ColumnName: "Status", ColumnType: "varchar(300)", IsRequired: true},
			{ColumnName: "Time", ColumnType: "datetime", IsRequired: true},
		},
	}, {
		TableName: "History_Config", // 历史配置
		Columns: []ColumnRule{
			{ColumnName: "Id", ColumnType: "int unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true, IsIndex: true, IsUnique: true},
			{ColumnName: "Point_Id", ColumnType: "int unsigned", IsRequired: true, IsIndex: true},
			{ColumnName: "Config", ColumnType: "varchar(200)", IsRequired: true},
			{ColumnName: "Creation_Time", ColumnType: "datetime", IsRequired: true},
		},
	}, {
		TableName: "user_account", // 网页登录用户（账号密码），供访问令牌通路使用
		Columns: []ColumnRule{
			{ColumnName: "Id", ColumnType: "int unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true, IsUnique: true},
			{ColumnName: "Access_Key", ColumnType: "varchar(64)", IsRequired: true, IsUnique: true},                  // 登录用户名（唯一）
			{ColumnName: "Login_Pwd_Hash", ColumnType: "varchar(100)", IsRequired: true},                             // bcrypt 登录密码哈希，必填
			{ColumnName: "Enable", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},                       // 1=启用 0=禁用
			{ColumnName: "Expire_At", ColumnType: "datetime"},                                                        // 到期时间，NULL=永不过期
			{ColumnName: "Access_Token_TTL", ColumnType: "varchar(32)", IsRequired: true, DefaultValue: "15m0s"},     // access 令牌时效（time.Duration 字符串）
			{ColumnName: "Refresh_Token_TTL", ColumnType: "varchar(32)", IsRequired: true, DefaultValue: "168h0m0s"}, // refresh 令牌时效（time.Duration 字符串）
			{ColumnName: "Create_Time", ColumnType: "datetime", IsRequired: true},                                    // 创建时间（Go 写入）
			{ColumnName: "Update_Time", ColumnType: "datetime", IsRequired: true},                                    // 更新时间（Go 写入）
		},
	}, {
		TableName: "api_key", // AK/SK 接口账号，供服务间 HMAC 签名通路使用
		Columns: []ColumnRule{
			{ColumnName: "Id", ColumnType: "int unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true, IsUnique: true},
			{ColumnName: "Access_Key", ColumnType: "varchar(64)", IsRequired: true, IsUnique: true},                  // AccessKey（唯一）
			{ColumnName: "Name", ColumnType: "varchar(64)"},                                                          // 名称/备注，便于识别与搜索
			{ColumnName: "Secret_Key", ColumnType: "varchar(128)", IsRequired: true},                                 // HMAC 签名密钥，前端仅新增/重置时一次性获取
			{ColumnName: "Enable", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},                       // 1=启用 0=禁用
			{ColumnName: "Expire_At", ColumnType: "datetime"},                                                        // 到期时间，NULL=永不过期
			{ColumnName: "Access_Token_TTL", ColumnType: "varchar(32)", IsRequired: true, DefaultValue: "15m0s"},     // access 令牌时效（time.Duration 字符串）
			{ColumnName: "Refresh_Token_TTL", ColumnType: "varchar(32)", IsRequired: true, DefaultValue: "168h0m0s"}, // refresh 令牌时效（time.Duration 字符串）
			{ColumnName: "Create_Time", ColumnType: "datetime", IsRequired: true},                                    // 创建时间（Go 写入）
			{ColumnName: "Update_Time", ColumnType: "datetime", IsRequired: true},                                    // 更新时间（Go 写入）
		},
	}, {
		// ==================== 操作日志（全通路共用一张表）====================
		// 配置增删改查、登陆/登出、写值、重启、导入/导出全部落在本表，
		// 用 Type(对象) + Operate(方式) 两个维度区分事件，两列都直接存可读文本而非数字，
		// 靠 Operator 区分操作人，其余细节（通路、请求路径、目标 id/tag、变更内容、结果）一律进 Content。
		TableName: "log_operate",
		Columns: []ColumnRule{
			{ColumnName: "Id", ColumnType: "int unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true, IsUnique: true},
			{ColumnName: "Type", ColumnType: "varchar(20)", IsRequired: true, IsIndex: true},     // 操作对象：all/drive/point/alarm/log/history/account/system/service
			{ColumnName: "Operate", ColumnType: "varchar(20)", IsRequired: true, IsIndex: true},  // 操作方式：add/del/update/query/write/login/logout/restart/import/export
			{ColumnName: "Operator", ColumnType: "varchar(64)", IsRequired: true, IsIndex: true}, // 操作人：user:1 / aksk:1 / internalmqtt
			{ColumnName: "Content", ColumnType: "text"},                                          // 详情 JSON（NULL=无详情）
			{ColumnName: "Create_Time", ColumnType: "datetime", IsRequired: true, IsIndex: true}, // 时间戳（Go 写入）
			{ColumnName: "Ip", ColumnType: "varchar(45)", IsRequired: true},                      // 来源 IP（兼容 IPv6；MQTT 通路无来源 IP 为空串）
		},
	}, {
		// ==================== RBAC 权限体系（7 张表，列名全小写）====================
		// 这几张表带复合唯一键（如 t_role_permission(role_type,role_id,perm_id)），
		// ColumnRule 只能表达单列属性，所以复合键与 ON UPDATE CURRENT_TIMESTAMP 不在本处声明，
		// 由部署 SQL 保证；本处只比对列/类型/非空/主键/自增/默认值。
		TableName: "t_permission",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "perm_code", ColumnType: "varchar(64)", IsRequired: true, IsUnique: true}, // 权限编码，唯一
			{ColumnName: "topic_key", ColumnType: "varchar(255)", IsRequired: true, IsIndex: true}, // 类 MQTT 主题路径，支持单层 + 与尾部 #
			{ColumnName: "match_sort", ColumnType: "int", IsRequired: true, DefaultValue: "0"},     // 匹配优先级，越小越高
			{ColumnName: "effect", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},     // 1=allow 0=deny
			{ColumnName: "remark", ColumnType: "varchar(255)", IsRequired: true},                   // 说明（库里 DEFAULT ''，不写 DefaultValue 以免与 information_schema 的 "" 不匹配）
			{ColumnName: "status", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},     // 1=启用 0=禁用
			{ColumnName: "create_time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "update_time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"}, // 库上还带 ON UPDATE CURRENT_TIMESTAMP，不比对该属性
		},
	}, {
		TableName: "t_biz_role", // 业务角色（链路一）
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "role_code", ColumnType: "varchar(64)", IsRequired: true, IsUnique: true},
			{ColumnName: "role_name", ColumnType: "varchar(128)", IsRequired: true},
			{ColumnName: "sort", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "status", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},
			{ColumnName: "remark", ColumnType: "varchar(255)", IsRequired: true},
			{ColumnName: "create_time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "update_time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	}, {
		TableName: "t_api_role", // API 角色（链路二），结构同 t_biz_role
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "role_code", ColumnType: "varchar(64)", IsRequired: true, IsUnique: true},
			{ColumnName: "role_name", ColumnType: "varchar(128)", IsRequired: true},
			{ColumnName: "sort", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "status", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},
			{ColumnName: "remark", ColumnType: "varchar(255)", IsRequired: true},
			{ColumnName: "create_time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "update_time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	}, {
		TableName: "t_role_permission", // 角色-权限绑定；库上唯一键 (role_type,role_id,perm_id)
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "role_type", ColumnType: "tinyint", IsRequired: true},                      // 1=业务角色 2=API 角色
			{ColumnName: "role_id", ColumnType: "bigint unsigned", IsRequired: true},                // 指向 t_biz_role.id 或 t_api_role.id
			{ColumnName: "perm_id", ColumnType: "bigint unsigned", IsRequired: true, IsIndex: true}, // 指向 t_permission.id
			{ColumnName: "is_enabled", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},
			{ColumnName: "expire_at", ColumnType: "datetime"}, // NULL=长期有效
			{ColumnName: "create_time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	}, {
		TableName: "t_direct_permission", // 直接授权（预留）；库上唯一键 (subject_type,subject_id,perm_id)
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "subject_type", ColumnType: "tinyint", IsRequired: true},       // 1=业务用户 2=API 客户端
			{ColumnName: "subject_id", ColumnType: "bigint unsigned", IsRequired: true}, // user_account.Id 或 api_key.Id
			{ColumnName: "perm_id", ColumnType: "bigint unsigned", IsRequired: true, IsIndex: true},
			{ColumnName: "is_enabled", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},
			{ColumnName: "expire_at", ColumnType: "datetime"},
			{ColumnName: "create_time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	}, {
		TableName: "t_biz_user_role", // 业务用户-角色绑定；库上唯一键 (user_id,role_id)
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "user_id", ColumnType: "bigint unsigned", IsRequired: true},                // 指向 user_account.Id
			{ColumnName: "role_id", ColumnType: "bigint unsigned", IsRequired: true, IsIndex: true}, // 指向 t_biz_role.id
			{ColumnName: "is_enabled", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},
			{ColumnName: "expire_at", ColumnType: "datetime"},
			{ColumnName: "create_time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	}, {
		TableName: "t_api_client_role", // API 客户端-角色绑定；库上唯一键 (client_id,role_id)
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "client_id", ColumnType: "bigint unsigned", IsRequired: true},              // 指向 api_key.Id
			{ColumnName: "role_id", ColumnType: "bigint unsigned", IsRequired: true, IsIndex: true}, // 指向 t_api_role.id
			{ColumnName: "is_enabled", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},
			{ColumnName: "expire_at", ColumnType: "datetime"},
			{ColumnName: "create_time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	},
}

// ---------------------- 4. 核心工具函数 ----------------------

// 1. 校验自增字段配置（提前拦截MySQL约束错误）
func validateAutoIncConfig(tableRule TableRule) error {
	autoIncCols := make([]string, 0)
	primaryKeyCols := make([]string, 0)

	// 统计自增字段和主键字段
	for _, col := range tableRule.Columns {
		if col.IsAutoInc {
			autoIncCols = append(autoIncCols, col.ColumnName)
		}
		if col.IsPrimaryKey {
			primaryKeyCols = append(primaryKeyCols, col.ColumnName)
		}
	}

	// 规则1：自增字段只能有一个
	if len(autoIncCols) > 1 {
		return fmt.Errorf("表[%s]配置了多个自增字段：%v（MySQL仅允许一个自增字段）", tableRule.TableName, autoIncCols)
	}

	// 规则2：自增字段必须设为主键
	if len(autoIncCols) == 1 && len(primaryKeyCols) == 0 {
		return fmt.Errorf("表[%s]自增字段[%s]未配置为主键（IsPrimaryKey=true）", tableRule.TableName, autoIncCols[0])
	}

	// 规则3：自增字段必须是主键字段
	if len(autoIncCols) == 1 && len(primaryKeyCols) > 0 {
		isAutoIncPrimary := false
		for _, pkCol := range primaryKeyCols {
			if pkCol == autoIncCols[0] {
				isAutoIncPrimary = true
				break
			}
		}
		if !isAutoIncPrimary {
			return fmt.Errorf("表[%s]自增字段[%s]未设为主键，主键字段为：%v", tableRule.TableName, autoIncCols[0], primaryKeyCols)
		}
	}

	return nil
}

// 2. 校验字段类型是否为MySQL合法类型（支持任意varchar(n)）
func validateColumnType(tableName string, columns []ColumnRule) error {
	// 基础合法类型（无需指定长度的类型）
	baseValidTypes := map[string]bool{
		// 数值类型
		"int": true, "int unsigned": true,
		"tinyint": true,
		"bigint":  true,
		// 字符串类型
		"text": true, "longtext": true,
		// JSON 类型

		"json": true,
		// 时间类型
		"datetime": true, "timestamp": true,
	}

	// 支持带长度的类型前缀（如 int(11)、varchar(200)）
	validPrefixes := map[string]bool{
		"int(":     true,
		"tinyint(": true,
		"bigint(":  true,
		"varchar(": true,
	}

	for _, col := range columns {
		colType := strings.TrimSpace(col.ColumnType)
		isLegal := false

		// 1. 先检查是否是基础合法类型（无长度）
		if baseValidTypes[colType] {
			isLegal = true
		}

		// 2. 检查是否是带长度的合法类型（如 varchar(200)、int(11)）
		if !isLegal {
			for prefix := range validPrefixes {
				if strings.HasPrefix(colType, prefix) {
					// 验证长度部分是否是合法数字（如 (200) → 200 是数字）
					lenPart := strings.TrimPrefix(colType, prefix)
					lenPart = strings.TrimSuffix(lenPart, ")")
					if isNumeric(lenPart) {
						isLegal = true
						break
					}
				}
			}
		}

		// 3. 特殊处理：int(11) unsigned 这类带修饰符的类型
		if !isLegal && strings.Contains(colType, " ") {
			parts := strings.Split(colType, " ")
			if len(parts) == 2 && parts[1] == "unsigned" {
				baseType := parts[0]
				// 检查基础类型是否合法（如 int(11) 是合法的）
				if baseValidTypes[baseType] {
					isLegal = true
				} else {
					for prefix := range validPrefixes {
						if strings.HasPrefix(baseType, prefix) {
							lenPart := strings.TrimPrefix(baseType, prefix)
							lenPart = strings.TrimSuffix(lenPart, ")")
							if isNumeric(lenPart) {
								isLegal = true
								break
							}
						}
					}
				}
			}
		}

		// 类型非法 → 返回错误
		if !isLegal {
			return fmt.Errorf("表[%s]字段[%s]配置了非法MySQL类型：%s",
				tableName, col.ColumnName, colType)
		}
	}
	return nil
}

// 辅助函数：判断字符串是否为数字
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

// 3. 读取表的实际字段信息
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
			colDefault sql.NullString // 数据库默认值（NULL时Valid=false）
			colComment sql.NullString
			columnKey  string // 判断是否为主键（PRI）
		)
		if err := rows.Scan(&colName, &colType, &extra, &isNullable, &colDefault, &colComment, &columnKey); err != nil {
			return nil, fmt.Errorf("扫描字段失败：%w", err)
		}

		// 解析默认值（核心修复：兼容NULL/空字符串/无默认值）
		var defaultValue string
		if !colDefault.Valid {
			// 数据库COLUMN_DEFAULT为NULL → 标记为"NULL"
			defaultValue = "NULL"
		} else {
			// 数据库有默认值 → 直接映射（空字符串保持为空字符串）
			defaultValue = colDefault.String
		}

		actualColumns[colName] = ColumnRule{
			ColumnName:   colName,
			ColumnType:   colType,
			IsAutoInc:    extra == "auto_increment",
			IsRequired:   isNullable == "NO",
			IsPrimaryKey: columnKey == "PRI", // 数据库中是否为主键
			DefaultValue: defaultValue,
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历表[%s]字段时出错：%w", tableName, err)
	}
	return actualColumns, nil
}

// ---------------------- 5. 结构比对逻辑（只读，不执行任何 DDL）----------------------
// checkTableStructure 比对单张表与预期规则的差异，只收集问题、不建表不加列不改表
func checkTableStructure(tableRule TableRule) []string {
	tableName := tableRule.TableName

	// 前置校验：规则自身配置是否合法（自增与主键、字段类型）
	if err := validateAutoIncConfig(tableRule); err != nil {
		return []string{fmt.Sprintf("规则自增配置非法：%v", err)}
	}
	if err := validateColumnType(tableName, tableRule.Columns); err != nil {
		return []string{fmt.Sprintf("规则字段类型配置非法：%v", err)}
	}

	// 1. 表是否存在（缺失只报错，不建表：表结构由部署时导入的 SQL 创建）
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

		// 字段不存在 → 只记录，不再 ADD COLUMN
		if !ok {
			problems = append(problems, fmt.Sprintf("字段[%s]缺失（程序不自动加列）", expectCol.ColumnName))
			continue
		}

		var diff []string

		// 类型比对
		if actualCol.ColumnType != expectCol.ColumnType {
			diff = append(diff, fmt.Sprintf("类型不匹配（预期：%s，实际：%s）", expectCol.ColumnType, actualCol.ColumnType))
		}
		// 自增比对（不再自动 MODIFY，只报差异）
		if actualCol.IsAutoInc != expectCol.IsAutoInc {
			diff = append(diff, fmt.Sprintf("自增属性不匹配（预期：%t，实际：%t）", expectCol.IsAutoInc, actualCol.IsAutoInc))
		}
		// 非空比对
		if actualCol.IsRequired != expectCol.IsRequired {
			diff = append(diff, fmt.Sprintf("非空属性不匹配（预期：%t，实际：%t）", expectCol.IsRequired, actualCol.IsRequired))
		}
		// 主键比对
		if actualCol.IsPrimaryKey != expectCol.IsPrimaryKey {
			diff = append(diff, fmt.Sprintf("主键属性不匹配（预期：%t，实际：%t）", expectCol.IsPrimaryKey, actualCol.IsPrimaryKey))
		}

		// 默认值比对（沿用原有豁免规则）
		var isDefaultMatch bool
		if expectCol.IsAutoInc {
			// 自增字段不比默认值
			isDefaultMatch = true
		} else {
			switch {
			// 场景 1：预期无默认值
			case expectCol.DefaultValue == "":
				// 可空字段 → 实际默认值为 NULL 则匹配
				if !expectCol.IsRequired && actualCol.DefaultValue == "NULL" {
					isDefaultMatch = true
				}
				// 非空字段 → 实际无默认值（"" 或 "NULL"）均视为匹配
				if expectCol.IsRequired && (actualCol.DefaultValue == "" || actualCol.DefaultValue == "NULL") {
					isDefaultMatch = true
				}
			// 场景 2：预期有默认值 → 严格比对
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

// 辅助函数：检查表是否存在
func checkTableExists(tableName string) (bool, error) {
	query := `
		SELECT COUNT(*) FROM information_schema.TABLES 
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?
	`
	var count int
	err := DB.QueryRow(query, tableName).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("检查表[%s]存在性失败：%w", tableName, err)
	}
	return count > 0, nil
}

// ---------------------- 6. 主函数 ----------------------

// CheckSqlStructure 启动时把所有预期表与实际库比对一遍：
// 汇总全部差异后统一打日志再 panic，便于部署时一次看完整问题清单。
// 程序不做建表/加列/改表，差异必须由部署 SQL 解决。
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
