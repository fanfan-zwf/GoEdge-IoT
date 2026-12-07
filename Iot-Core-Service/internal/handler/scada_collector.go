/*
* 日期: 2026.11.29
* 作者: 范范zwf
* 作用: 采集服务实例管理与令牌代理（/config/scada/collector/*）。
*
*       组态的实时值不经过 Core：Core 只用自己的 AK/SK 调采集器的 /internal/issue-token
*       换一张短令牌下发浏览器，前端拿短令牌直连采集器读写点位。因此本文件只做两件事：
*         · 实例 CRUD：把原先 config.yaml 的 COLLECTORS 段搬进 t_collector 表，
*           由管理页动态增删改，改完 Reload 内存快照；
*         · 令牌代理：list 只给浏览器可达地址，token 只给短令牌（长令牌留在 Core 的
*           Redis 令牌池，永不出进程）。
*
*       四条不能破的契约（改代码前先读）：
*         1) secret_key 只进不出：列表 SQL 根本不 select 它，本文件的视图结构也没有
*            该字段——泄密在结构上就不可能发生；
*         2) 修改/试连时 secretKey 传空 = 用库里的原值：前端拿不到密钥，也就不该
*            被迫重新输入一遍；
*         3) 绝不替前端调采集器 /auth/refresh-token：长换短一律走 /internal/issue-token
*            的 renew_token 字段，由 Core 令牌池统一管；
*         4) collector_key 建成后不可改：画面 tag 的 `[采集器]` 前缀与令牌池 key 都引用它。
*
*       写操作后必须 DropToken + Reload：库里改了而内存快照没换，会出现"已经停用、
*       还在继续换令牌"的窗口。
 */
package handler

import (
	"errors"
	"log"
	"strings"
	"time"

	"core/internal/repo/collector"
	"core/internal/repo/mysql"

	"github.com/gin-gonic/gin"
)

// 字段长度上限，与 t_collector 的列宽对齐；超长在这里拦下，不让 MySQL 静默截断。
const (
	collectorUrlMax = 255 // base_url / ws_url
	collectorAkMax  = 128 // access_key
	collectorSkMax  = 255 // secret_key
	collectorTtlMax = 32  // access_ttl / refresh_ttl / timeout（time.Duration 字符串）
)

// ============================================================
// 一 · 实例管理（query / add / update / del / test）
// ============================================================

type scadaCollectorQueryRequest struct {
	Keyword  string `json:"keyword"`
	Status   int    `json:"status"` // 1=仅启用 2=仅停用 其余=不限
	Page     uint   `json:"page"`
	PageSize uint   `json:"pageSize"`
}

// scadaCollectorSaveRequest 新增/修改/试连共用一套入参。
// Status 用指针区分"没传"与"传了 0（停用）"：修改时没传即保持原值。
type scadaCollectorSaveRequest struct {
	CollectorKey string `json:"collectorKey"`
	Name         string `json:"name"`
	BaseUrl      string `json:"baseUrl"`
	WsUrl        string `json:"wsUrl"`
	AccessKey    string `json:"accessKey"`
	SecretKey    string `json:"secretKey"`
	AccessTTL    string `json:"accessTtl"`
	RefreshTTL   string `json:"refreshTtl"`
	Timeout      string `json:"timeout"`
	Status       *int   `json:"status"`
	Remark       string `json:"remark"`
}

type scadaCollectorDelRequest struct {
	Keys []string `json:"keys"`
}

// scadaCollectorView 管理列表视图：时间换成本项目统一的 "YYYY-MM-DD HH:mm:ss"，
// 且结构里没有 SecretKey 字段。
type scadaCollectorView struct {
	CollectorKey string `json:"collectorKey"`
	Name         string `json:"name"`
	BaseUrl      string `json:"baseUrl"`
	WsUrl        string `json:"wsUrl"`
	AccessKey    string `json:"accessKey"`
	AccessTTL    string `json:"accessTtl"`
	RefreshTTL   string `json:"refreshTtl"`
	Timeout      string `json:"timeout"`
	Status       int    `json:"status"`
	Remark       string `json:"remark"`
	CreateTime   string `json:"createTime"`
	UpdateTime   string `json:"updateTime"`
}

// scadaCollectorTime 采集器表用的是 create_time/update_time（历史列名），
// 出参口径仍与组态其它资源一致。
func scadaCollectorTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}

// scadaCollectorPayload 入参 → 库模型：这里只做必填与长度校验；
// URL 补协议、空 TTL 填默认、refresh 必须长于 access 这些归一化规则统一交给
// collector.Validate，保证"写进库的"和"运行期加载的"是同一套口径、不会两处漂移。
func scadaCollectorPayload(req scadaCollectorSaveRequest) (mysql.Collector_type, error) {
	var c mysql.Collector_type
	var err error

	if c.CollectorKey, err = scadaCheckKey("采集服务标识", req.CollectorKey); err != nil {
		return c, err
	}
	if c.Name, err = scadaText("显示名", req.Name, Scada_Name_Max, false); err != nil {
		return c, err
	}
	if c.BaseUrl, err = scadaText("HTTP 地址", req.BaseUrl, collectorUrlMax, true); err != nil {
		return c, err
	}
	if c.WsUrl, err = scadaText("WS 地址", req.WsUrl, collectorUrlMax, false); err != nil {
		return c, err
	}
	if c.AccessKey, err = scadaText("Access Key", req.AccessKey, collectorAkMax, true); err != nil {
		return c, err
	}
	if c.SecretKey, err = scadaText("Secret Key", req.SecretKey, collectorSkMax, false); err != nil {
		return c, err
	}
	if c.AccessTTL, err = scadaText("短令牌时长", req.AccessTTL, collectorTtlMax, false); err != nil {
		return c, err
	}
	if c.RefreshTTL, err = scadaText("长令牌时长", req.RefreshTTL, collectorTtlMax, false); err != nil {
		return c, err
	}
	if c.Timeout, err = scadaText("请求超时", req.Timeout, collectorTtlMax, false); err != nil {
		return c, err
	}
	if c.Remark, err = scadaText("备注", req.Remark, Scada_Remark_Max, false); err != nil {
		return c, err
	}

	c.Status = 1 // 新增缺省启用
	if req.Status != nil {
		c.Status = *req.Status
	}
	if c.Status != 0 && c.Status != 1 {
		return c, errors.New("启用状态只能是 0（停用）或 1（启用）")
	}
	return c, nil
}

// scadaCollectorReload 写库成功后刷新内存快照。
// 失败只记日志、不把请求判失败：数据已经落库，下一次写入或进程重启都会再刷，
// 让用户对着"已保存但报错"重试一遍反而更糟。
func scadaCollectorReload(ctx *gin.Context) {
	if err := collector.Reload(ctx.Request.Context()); err != nil {
		log.Printf("WARN 刷新采集服务实例缓存失败: %v", err)
	}
}

// scadaCollectorDropToken 丢弃该实例的缓存令牌：密钥/地址/时长都换了，旧令牌不该
// 再被复用。
func scadaCollectorDropToken(ctx *gin.Context, key string) {
	if err := collector.DropToken(ctx.Request.Context(), key); err != nil {
		log.Printf("WARN 清理采集服务令牌缓存失败 | collector_key=%s | err=%v", key, err)
	}
}

// api_scada_collector_query 管理页列表（脱敏：SQL 层就不查 secret_key）
func api_scada_collector_query(ctx *gin.Context) {
	var req scadaCollectorQueryRequest
	if !scadaBind(ctx, &req) {
		return
	}
	list, total, err := mysql.Collector_Query(ctx.Request.Context(), req.Keyword, req.Status, req.Page, req.PageSize)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	views := make([]scadaCollectorView, 0, len(list))
	for _, c := range list {
		views = append(views, scadaCollectorView{
			CollectorKey: c.CollectorKey,
			Name:         c.Name,
			BaseUrl:      c.BaseUrl,
			WsUrl:        c.WsUrl,
			AccessKey:    c.AccessKey,
			AccessTTL:    c.AccessTTL,
			RefreshTTL:   c.RefreshTTL,
			Timeout:      c.Timeout,
			Status:       c.Status,
			Remark:       c.Remark,
			CreateTime:   scadaCollectorTime(c.CreateTime),
			UpdateTime:   scadaCollectorTime(c.UpdateTime),
		})
	}
	ctx.Set("Response", []any{200, "ok", scadaPage{List: views, Total: total}})
}

// api_scada_collector_add 新增实例。落库即启用/停用，Reload 后运行页立刻可见。
func api_scada_collector_add(ctx *gin.Context) {
	var req scadaCollectorSaveRequest
	if !scadaBind(ctx, &req) {
		return
	}
	c, err := scadaCollectorPayload(req)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	// 新增必须给全密钥：没有 SK 就签不出请求，这条实例存下来也是死配置
	if c.SecretKey == "" {
		scadaBadReq(ctx, "Secret Key 不能为空")
		return
	}
	if err := collector.Validate(&c); err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	if err := mysql.Collector_Add(ctx.Request.Context(), c); err != nil {
		scadaFail(ctx, err)
		return
	}
	scadaCollectorReload(ctx)
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Add,
		gin.H{"collectorKey": c.CollectorKey, "baseUrl": c.BaseUrl, "status": c.Status})
	ctx.Set("Response", []any{200, "ok"})
}

// api_scada_collector_update 修改实例（标识不可改）。
// secretKey 留空 = 保持原值；status 缺省 = 保持原值。
func api_scada_collector_update(ctx *gin.Context) {
	var req scadaCollectorSaveRequest
	if !scadaBind(ctx, &req) {
		return
	}
	c, err := scadaCollectorPayload(req)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	old, found, err := mysql.Collector_Get(ctx.Request.Context(), c.CollectorKey)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	if !found {
		scadaNotFound(ctx, "采集服务 %s 不存在", c.CollectorKey)
		return
	}
	if c.SecretKey == "" {
		c.SecretKey = old.SecretKey
	}
	if req.Status == nil {
		c.Status = old.Status
	}
	if err := collector.Validate(&c); err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	if _, err := mysql.Collector_Update(ctx.Request.Context(), c); err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	scadaCollectorDropToken(ctx, c.CollectorKey)
	scadaCollectorReload(ctx)
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Update,
		gin.H{"collectorKey": c.CollectorKey, "baseUrl": c.BaseUrl, "status": c.Status})
	ctx.Set("Response", []any{200, "ok"})
}

// api_scada_collector_del 批量删除。字典表已移除，不再检查点位引用；
// 画面绑定靠 tag 的 `[采集器]` 前缀自适应，删错实例只会在运行期表现为连不上。
func api_scada_collector_del(ctx *gin.Context) {
	var req scadaCollectorDelRequest
	if !scadaBind(ctx, &req) {
		return
	}
	keys := make([]string, 0, len(req.Keys))
	seen := make(map[string]bool, len(req.Keys))
	for _, k := range req.Keys {
		v := strings.TrimSpace(k)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		keys = append(keys, v)
	}
	if len(keys) == 0 {
		scadaBadReq(ctx, "采集服务标识不能为空")
		return
	}
	// 整个批次在一个事务里：有任一条被点位引用就全部回滚，不会留一半删一半
	n, err := mysql.Collector_Del(ctx.Request.Context(), keys)
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	for _, k := range keys {
		scadaCollectorDropToken(ctx, k)
	}
	scadaCollectorReload(ctx)
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Del,
		gin.H{"keys": keys, "deleted": n})
	ctx.Set("Response", []any{200, "ok", gin.H{"deleted": n}})
}

// api_scada_collector_test 试换一次短令牌，验证地址 + AK/SK 是否可用。
// 不落库、不写令牌缓存，令牌本身也不回给调用方，只回剩余秒数。
func api_scada_collector_test(ctx *gin.Context) {
	var req scadaCollectorSaveRequest
	if !scadaBind(ctx, &req) {
		return
	}
	c, err := scadaCollectorPayload(req)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	// 编辑态前端拿不到 SK，留空时用库里的原值试连；库里也没有就明确报错
	if c.SecretKey == "" {
		old, found, err := mysql.Collector_Get(ctx.Request.Context(), c.CollectorKey)
		if err != nil {
			ctx.Set("Response", []any{StatusMysql, err.Error()})
			return
		}
		if !found {
			scadaBadReq(ctx, "Secret Key 不能为空")
			return
		}
		c.SecretKey = old.SecretKey
	}
	if err := collector.Validate(&c); err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	expiresIn, err := collector.TestIssue(ctx.Request.Context(), c)
	if err != nil {
		// 连不上/被拒是用户可修的配置问题（地址写错、密钥不对、采集器没起），
		// 归到 417 并原样带回对端的错误文本，方便直接定位。
		ctx.Set("Response", []any{417, "采集服务连接失败：" + err.Error()})
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Query,
		gin.H{"collectorKey": c.CollectorKey, "action": "test"})
	ctx.Set("Response", []any{200, "ok", gin.H{"reachable": true, "accessExpiresIn": expiresIn}})
}

// ============================================================
// 二 · 令牌代理（list / token）
// ============================================================

// scadaCollectorOption 运行页 / 编辑器要连的地址；不含任何凭据。
type scadaCollectorOption struct {
	Id      string `json:"id"`
	Name    string `json:"name"`
	BaseUrl string `json:"baseUrl"`
	WsUrl   string `json:"wsUrl"`
}

type scadaCollectorTokenRequest struct {
	CollectorId string `json:"collectorId"`
	Force       bool   `json:"force"`
}

// api_scada_collector_list 已启用实例清单（前端按点位归属挑实例直连）。
// 数据来自内存快照：列表是热路径，不必每次查库。
func api_scada_collector_list(ctx *gin.Context) {
	insts := collector.ListEnabled()
	out := make([]scadaCollectorOption, 0, len(insts))
	for _, inst := range insts {
		out = append(out, scadaCollectorOption{
			Id:      inst.Id,
			Name:    inst.Name,
			BaseUrl: inst.BaseUrl,
			WsUrl:   inst.WsUrl,
		})
	}
	ctx.Set("Response", []any{200, "ok", out})
}

// api_scada_collector_token 取浏览器可直接用的短令牌。
// 续签由 Core 令牌池负责（长换短走采集器 /internal/issue-token），
// 这里既不碰长令牌，也不调 /auth/refresh-token。
// 不写操作日志：自动续签每十来分钟一次，记下来只是噪声；需要留痕的是 force 重试，
// 由采集器侧的签发日志覆盖。
func api_scada_collector_token(ctx *gin.Context) {
	var req scadaCollectorTokenRequest
	if !scadaBind(ctx, &req) {
		return
	}
	id := strings.TrimSpace(req.CollectorId)
	if id == "" {
		scadaBadReq(ctx, "采集服务标识不能为空")
		return
	}
	tok, err := collector.GetToken(ctx.Request.Context(), id, req.Force)
	if err != nil {
		if errors.Is(err, collector.ErrNoCollector) {
			scadaNotFound(ctx, "采集服务 %s 未配置或已停用", id)
			return
		}
		ctx.Set("Response", []any{417, "换取采集服务令牌失败：" + err.Error()})
		return
	}
	ctx.Set("Response", []any{200, "ok", tok})
}

// ============================================================
// 三 · 路由注册
// ============================================================

// scada_collector_api_register 运行期的两条：所有登录用户都要用（看画面就要连采集器）。
func scada_collector_api_register(g *gin.RouterGroup) {
	g.POST("/collector/list", api_scada_collector_list)
	g.POST("/collector/token", api_scada_collector_token)
}

// scada_collector_admin_register 管理页五条：凭据维护与连通性测试。
func scada_collector_admin_register(g *gin.RouterGroup) {
	g.POST("/collector/query", api_scada_collector_query)
	g.POST("/collector/add", api_scada_collector_add)
	g.POST("/collector/update", api_scada_collector_update)
	g.POST("/collector/del", api_scada_collector_del)
	g.POST("/collector/test", api_scada_collector_test)
}
