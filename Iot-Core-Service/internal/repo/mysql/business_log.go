/*
***************操作日志（单表 log_operate，表在用户服务库 iot-user-server）***************
	Core 不直接写这张表：组装好 Log_Row 后异步上报用户服务 /internal/log/add 落库。
	所有审计事件共用一张表：账号/权限增删改、登陆/登出。
	两个维度定位事件：Type（操作对象）+ Operate（操作方式），两列都直接存可读文本（account / add / …），
	库里看到的值和代码里的常量一字不差，不必再查数字对照表；
	Operator（操作人）固定为 user:<id>；
	其余细节（请求路径、目标 id、变更快照、结果）全部序列化进 Content，字段不再拆表。
*/

package mysql

import (
	"fmt"
	"time"
)

// Log_Source 日志来源通路：核心服务仅有网页登录用户（user_account）
type Log_Source string

const (
	Log_Source_User Log_Source = "user" // 网页登录用户
)

// Operator 拼出 Operator 列的操作人标识：user:1
func (s Log_Source) Operator(accountId uint) string {
	return fmt.Sprintf("%s:%d", string(s), accountId)
}

// Log_Type 操作对象（log_operate.Type）。列值即可读文本，与常量名一一对应；
// 单独设成命名类型而非裸 string，是为了让 Type / Operate 传反时编译器直接报错
// （两个埋点函数都是 typ、operate 相邻同型参数）。
type Log_Type string

// all 表示一次动作跨多类对象或整体动作
const (
	Log_Type_All     Log_Type = "all"     // 全部 / 未细分
	Log_Type_Log     Log_Type = "log"     // 日志（日志自身的查询与清理）
	Log_Type_Account Log_Type = "account" // 账号与权限（用户 / RBAC）
	Log_Type_System  Log_Type = "system"  // 系统配置
	Log_Type_Media   Log_Type = "media"   // 媒体文件（RustFS 对象存储）
	Log_Type_Scada   Log_Type = "scada"   // 组态画面（工程 / 画面 / 版本 / 采集器令牌）
	Log_Type_Ezviz   Log_Type = "ezviz"   // 萤石云（账号新增改 / 启停 / 测试 / PTZ 异常）
)

// Log_Operate 操作方式（log_operate.Operate）
type Log_Operate string

const (
	Log_Operate_Add    Log_Operate = "add"    // 增
	Log_Operate_Del    Log_Operate = "del"    // 删
	Log_Operate_Update Log_Operate = "update" // 改
	Log_Operate_Query  Log_Operate = "query"  // 查
	Log_Operate_Login  Log_Operate = "login"  // 登陆（签发令牌）
	Log_Operate_Logout Log_Operate = "logout" // 登出
)

// Log_Row 操作日志一行（对应 log_operate 表）
type Log_Row struct {
	Id          uint        // 日志 id（新增传 0 走自增）
	Type        Log_Type    // 操作对象：Log_Type_*
	Operate     Log_Operate // 操作方式：Log_Operate_*
	Operator    string      // 操作人：user:1
	Content     string      // 详情 JSON（允许为空）
	Ip          string      // 来源 IP
	Create_Time time.Time   // 时间戳（零值则取当前时间）
}

// Log_Filter 日志查询条件；各切片/字符串为空表示该维度不限
type Log_Filter struct {
	Types     []Log_Type    // 操作对象
	Operates  []Log_Operate // 操作方式
	Operators []string      // 操作人（精确匹配，如 user:1）
	Keyword   string        // 在 Operator / Content 上做 LIKE 模糊匹配
	Start     time.Time     // 起始时间（含）
	End       time.Time     // 结束时间（含）
	Page      uint          // 页码，0 = 不分页
	PageSize  uint          // 每页条数
}

// resolveLogTime 零值时间回退为当前时间
func resolveLogTime(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now()
	}
	return t
}
