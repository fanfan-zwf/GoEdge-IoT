/*
* 日期: 2026.11.22（2026.12.05 拆分用户服务）
* 作用: 操作日志埋点（资源服务侧）。
*       操作者身份由 Auth_Middleware 解析凭证时写入上下文，Operator 列固定形态：
*         user:<id>       网页登录用户（user_account.Id）
*       日志表已迁到 Iot-User-Service：本服务组装好日志行后异步上报
*       /internal/log/add 落库。上报失败（超时 / 用户服务宕机 / 非 200）时先写入本库
*       log_operate_pending（与用户服务 log_operate 同结构），后台每 30s 补报，成功即删；
*       写失败只打印，绝不阻塞或改变业务响应。
*       Content 一律存 JSON：通路 / 请求方法 / 路径 / UA / IP / 业务详情，越全越好。
 */
package handler

import (
	"core/internal/repo/mysql"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

// ======== 上下文键（由鉴权中间件写入） ========
const (
	CtxKeyLogSource  = "Log_Source"     // mysql.Log_Source：user
	CtxKeyLogAccount = "Log_Account_Id" // uint：user_account.Id
)

// 入库字段长度上限，与表结构保持一致（Content=text，Operator/Ip=varchar）
const (
	Log_Content_Max  = 8000 // 详情 JSON 截断长度，避免单条日志过大
	Log_Ip_Max       = 45   // 对齐 log_operate.Ip varchar(45)
	Log_Operator_Max = 64   // 对齐 log_operate.Operator varchar(64)
	Log_Keyword_Max  = 128  // 查询关键字长度上限
)

// 本地待补报参数：用户服务不可用时日志先落 log_operate_pending，恢复后自动回传
const (
	logSyncInterval = 30 * time.Second // 补报扫描间隔
	logSyncBatch    = 100              // 每轮最多补报条数（先进先出）
	logPendingMax   = 5000             // 本地待补报上限，超出后丢弃新日志（宁可少记也不能撑爆库）
)

// 通路标识（写入 Content.channel）
const (
	Log_Channel_Http = "http"
)

// logActor 一次操作的操作人身份
type logActor struct {
	src       mysql.Log_Source
	accountId uint
	accessKey string
	operator  string // Operator 列：user:1
	ip        string
}

// newActor 组装操作人身份
func newActor(src mysql.Log_Source, accountId uint, accessKey, rawIp string) logActor {
	return logActor{
		src:       src,
		accountId: accountId,
		accessKey: accessKey,
		operator:  clip(src.Operator(accountId), Log_Operator_Max),
		ip:        clip(normalizeIP(rawIp), Log_Ip_Max),
	}
}

// setLogActor 鉴权通过后写入操作者身份，供日志埋点与 RBAC 共用
func setLogActor(ctx *gin.Context, src mysql.Log_Source, accountId uint) {
	ctx.Set(CtxKeyLogSource, src)
	ctx.Set(CtxKeyLogAccount, accountId)
}

// currentActor 读取当前请求的操作者身份；ok=false 表示该路由未鉴权或拿不到账号 id（无法归属日志）
func currentActor(ctx *gin.Context) (logActor, bool) {
	srcVal, hasSrc := ctx.Get(CtxKeyLogSource)
	idVal, hasId := ctx.Get(CtxKeyLogAccount)
	if !hasSrc || !hasId {
		return logActor{}, false
	}
	src, ok1 := srcVal.(mysql.Log_Source)
	id, ok2 := idVal.(uint)
	if !ok1 || !ok2 || id == 0 {
		return logActor{}, false
	}
	return newActor(src, id, ctx.GetString(CtxKeyAccessKey), ctx.ClientIP()), true
}

// clip 按字符数截断（按 rune 切，避免切断多字节字符）
func clip(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// marshalLogContent 把详情压成紧凑 JSON 入库；序列化失败时退化为文本形式
func marshalLogContent(content any) string {
	if content == nil {
		return ""
	}
	switch v := content.(type) {
	case string:
		return clip(v, Log_Content_Max)
	}
	b, err := json.Marshal(content)
	if err != nil {
		return clip(fmt.Sprintf("%v", content), Log_Content_Max)
	}
	return clip(string(b), Log_Content_Max)
}

// logEvent 一次待落库的操作日志
type logEvent struct {
	actor   logActor
	channel string            // http
	method  string            // HTTP 方法
	path    string            // HTTP 路径
	query   string            // HTTP 查询串
	agent   string            // User-Agent
	typ     mysql.Log_Type    // 操作对象
	operate mysql.Log_Operate // 操作方式
	detail  any               // 业务详情（已剔除敏感值）
}

// buildContent 汇总通路信息 + 业务详情为 Content
func (e logEvent) buildContent() string {
	m := map[string]any{"channel": e.channel, "operator": e.actor.operator}
	if e.actor.accessKey != "" {
		m["access_key"] = e.actor.accessKey
	}
	if e.actor.ip != "" {
		m["ip"] = e.actor.ip
	}
	if e.method != "" {
		m["method"] = e.method
		m["path"] = e.path
	}
	if e.query != "" {
		m["query"] = e.query
	}
	if e.agent != "" {
		m["user_agent"] = e.agent
	}
	if e.detail != nil {
		m["detail"] = e.detail
	}
	return marshalLogContent(m)
}

// emit 异步落库；拿不到操作人身份直接跳过（只留 WARN，不影响业务）
func (e logEvent) emit() {
	if e.actor.operator == "" {
		log.Printf("WARN 跳过操作日志：无操作人身份 type=%s op=%s path=%s", e.typ, e.operate, e.path)
		return
	}
	row := mysql.Log_Row{
		Type:        e.typ,
		Operate:     e.operate,
		Operator:    e.actor.operator,
		Content:     e.buildContent(),
		Ip:          e.actor.ip,
		Create_Time: time.Now(),
	}
	go func() {
		if err := userServiceLogAdd(row); err != nil {
			log.Printf("ERROR 写操作日志失败，转本地待补报 operator=%s type=%s op=%s: %v", row.Operator, row.Type, row.Operate, err)
			// 上限保护：用户服务长期不可用时避免本地表无限增长
			if n, cErr := mysql.Log_Pending_Count(); cErr == nil && n >= logPendingMax {
				log.Printf("ERROR 待补报日志已达上限 %d，本条丢弃 operator=%s type=%s op=%s", logPendingMax, row.Operator, row.Type, row.Operate)
				return
			}
			if pErr := mysql.Log_Pending_Add(row); pErr != nil {
				log.Printf("ERROR 本地待补报也失败，本条日志丢失 operator=%s type=%s op=%s: %v", row.Operator, row.Type, row.Operate, pErr)
			}
		}
	}()
}

// StartLogSync 启动操作日志补报循环：每轮按 Id 升序取一批本地待补报行重发，成功即删。
// 用户服务仍不可用时本轮立即停下（不逐条空转），行保留到下一轮。
func StartLogSync() {
	go func() {
		ticker := time.NewTicker(logSyncInterval)
		defer ticker.Stop()
		for range ticker.C {
			syncPendingLogs()
		}
	}()
	log.Printf("INFO 操作日志补报已启动（间隔 %s，每轮最多 %d 条）", logSyncInterval, logSyncBatch)
}

// syncPendingLogs 执行一轮补报
func syncPendingLogs() {
	rows, err := mysql.Log_Pending_Query(logSyncBatch)
	if err != nil {
		log.Printf("WARN 读取待补报日志失败: %v", err)
		return
	}
	if len(rows) == 0 {
		return
	}
	synced := 0
	for _, row := range rows {
		if err := userServiceLogAdd(row); err != nil {
			log.Printf("WARN 补报操作日志失败 id=%d，本轮中止（剩余待下一轮）: %v", row.Id, err)
			break
		}
		if err := mysql.Log_Pending_Del(row.Id); err != nil {
			// 补报成功但删除失败：下一轮会重复上报，重复优于丢失，只告警
			log.Printf("WARN 补报成功但清理本地失败 id=%d: %v", row.Id, err)
			continue
		}
		synced++
	}
	if synced > 0 {
		log.Printf("INFO 操作日志补报完成：本轮成功 %d 条", synced)
	}
}

// httpEvent 从 gin 上下文取齐通路字段，业务代码只需给类型与详情
func httpEvent(ctx *gin.Context, typ mysql.Log_Type, operate mysql.Log_Operate, detail any) (logEvent, bool) {
	actor, ok := currentActor(ctx)
	if !ok {
		return logEvent{}, false
	}
	return logEvent{
		actor:   actor,
		channel: Log_Channel_Http,
		method:  ctx.Request.Method,
		path:    ctx.Request.URL.Path,
		query:   ctx.Request.URL.RawQuery,
		agent:   ctx.Request.UserAgent(),
		typ:     typ,
		operate: operate,
		detail:  detail,
	}, true
}

// logOperate 记录一条 HTTP 通路的操作日志。
// typ 取 mysql.Log_Type_*，operate 取 mysql.Log_Operate_*；
// detail 由调用方组装，必须已剔除密码等敏感值。
func logOperate(ctx *gin.Context, typ mysql.Log_Type, operate mysql.Log_Operate, detail any) {
	if e, ok := httpEvent(ctx, typ, operate, detail); ok {
		e.emit()
	}
}
