/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 萤石云视频接入 HTTP 层（/api/v1.0/config/ezviz/*）。
*
*       设计依据《组态平台萤石云视频接入设计文档》第 10 章，接口风格沿用本项目：
*       全部 POST，入参 / 出参 JSON，响应走 ctx.Set("Response", []any{code, msg, data})。
*       九个接口：
*         account/list      账号列表（不含 secret 与 token）
*         account/save      新增 / 修改账号（secret 留空表示不修改）
*         account/del       批量删除账号
*         account/status    启用 / 停用账号
*         account/test      换取一次 token 验证连通性（忽略熔断）
*         tree              账号 → 设备 → 通道树（进程内短 TTL 缓存）
*         device/channels   单设备通道列表
*         play              生成 ezopen 播放参数（地址只由后端拼）
*         ptz/control       云台 / 变焦 start·stop 两段式代理
*
*       错误口径：Response_Use 直接拿 code 当 HTTP 状态（>599 会 panic），
*       因此自有码 5001–5009 放在 Data.ezvizCode，HTTP 状态按 ezviz.HTTPStatusOf 映射：
*         5001 账号不可用(404) · 5002 凭证错误(400) · 5003 授权失效(502) · 5004 通道不存在(404)
*         5005 频次受限(429) · 5006 网络超时(504) · 5007 加密缺验证码(400) · 5008 不支持云台(400)
*         5009 云台下发失败(502)
*       未启用 / 未配置主密钥统一 501；入参不合法 417；数据库故障 520。
*       日志只记账号增删改 / 启停 / 测试与 PTZ 异常，不记每次播放（量大且无审计价值）。
 */
package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"core/internal/repo/ezviz"
	"core/internal/repo/mysql"

	"github.com/gin-gonic/gin"
)

// 字段长度上限，与 deploy/migrate_ezviz.sql 的列宽对齐（超长先拦下，不靠 MySQL 报错兜底）。
const (
	Ezviz_Name_Max    = 100 // account_name
	Ezviz_AppKey_Max  = 128 // app_key
	Ezviz_Secret_Max  = 128 // app_secret 明文上限
	Ezviz_Domain_Max  = 128 // platform_domain
	Ezviz_Remark_Max  = 500 // remark
	Ezviz_Quality_HD  = "hd"
	Ezviz_Quality_SD  = "sd"
	Ezviz_Template_PC = "pcLive"
)

// ============================================================
// 一 · 入参 / 出参
// ============================================================

type ezvizAccountListRequest struct {
	Keyword         string `json:"keyword"`
	IncludeDisabled bool   `json:"includeDisabled"`
}

type ezvizAccountSaveRequest struct {
	Id             uint   `json:"id"` // 0 = 新增
	AccountName    string `json:"accountName"`
	AppKey         string `json:"appKey"`
	AppSecret      string `json:"appSecret"`      // 新增必填；修改留空表示不改
	PlatformDomain string `json:"platformDomain"` // 留空取配置默认域名
	Enabled        *bool  `json:"enabled"`        // 留空：新增默认启用，修改保持原值
	Remark         string `json:"remark"`
}

type ezvizAccountDelRequest struct {
	Ids []uint `json:"ids"`
}

type ezvizAccountStatusRequest struct {
	Id      uint `json:"id"`
	Enabled bool `json:"enabled"`
}

type ezvizAccountTestRequest struct {
	Id uint `json:"id"`
}

type ezvizTreeRequest struct {
	AccountId uint `json:"accountId"` // 0 = 全部启用账号
	Refresh   bool `json:"refresh"`
}

type ezvizChannelsRequest struct {
	AccountId    uint   `json:"accountId"`
	DeviceSerial string `json:"deviceSerial"`
	Refresh      bool   `json:"refresh"`
}

type ezvizPlayRequest struct {
	AccountId    uint   `json:"accountId"`
	DeviceSerial string `json:"deviceSerial"`
	ChannelNo    int    `json:"channelNo"`
	Quality      string `json:"quality"` // hd（默认）/ sd
	// Reason 前端取播放参数的原因：open（打开通道）/ quality（切清晰度）/
	// validcode（改验证码）/ retry（重试）。只有 open 才记一条“查看摄像头”日志，
	// 否则切换清晰度、失败重试会重复刷屏；缺省按 open 处理（兼容旧前端）。
	Reason string `json:"reason"`
}

type ezvizPtzRequest struct {
	AccountId    uint   `json:"accountId"`
	DeviceSerial string `json:"deviceSerial"`
	ChannelNo    int    `json:"channelNo"`
	Action       string `json:"action"`    // start / stop
	Direction    int    `json:"direction"` // 0–11 方向，16 电子放大
	Speed        int    `json:"speed"`     // 0–2
}

// ezvizLastError 账号最近一次萤石错误（不含凭证）
type ezvizLastError struct {
	Code string `json:"code"`
	Msg  string `json:"msg"`
}

// ezvizAccountView 账号对外视图：绝不带 app_secret_enc / access_token
type ezvizAccountView struct {
	AccountId      uint           `json:"accountId"`
	AccountName    string         `json:"accountName"`
	AppKey         string         `json:"appKey"`
	PlatformDomain string         `json:"platformDomain"`
	Enabled        bool           `json:"enabled"`
	Remark         string         `json:"remark"`
	LastError      ezvizLastError `json:"lastError"`
	LastSyncTime   string         `json:"lastSyncTime"` // 空串表示从未成功同步
	CreatedAt      string         `json:"createdAt"`
	UpdatedAt      string         `json:"updatedAt"`
}

// ezvizTreeAccount 树上的一个账号节点；单账号失败只在该节点挂 error，不拖垮整棵树
type ezvizTreeAccount struct {
	AccountId      uint           `json:"accountId"`
	AccountName    string         `json:"accountName"`
	AppKey         string         `json:"appKey"`
	Enabled        bool           `json:"enabled"`
	PlatformDomain string         `json:"platformDomain"`
	LastError      ezvizLastError `json:"lastError"`
	LastSyncTime   string         `json:"lastSyncTime"`
	Devices        []ezviz.Device `json:"devices"`
	Error          string         `json:"error,omitempty"`
}

// ============================================================
// 二 · 公共件
// ============================================================

// ezvizBind 统一 JSON 绑定；失败已写好 417，返回 false 让调用方直接 return。
func ezvizBind(ctx *gin.Context, req any) bool {
	if err := ctx.BindJSON(req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return false
	}
	return true
}

// ezvizBadReq 入参不合法的快捷返回
func ezvizBadReq(ctx *gin.Context, format string, a ...any) {
	ctx.Set("Response", []any{417, fmt.Sprintf(format, a...)})
}

// ezvizUnconfigured 未启用 / 未配置主密钥 → 501（与媒体模块的"对象存储未启用"口径一致）
func ezvizUnconfigured(ctx *gin.Context) bool {
	if err := ezviz.Ready(); err != nil {
		ctx.Set("Response", []any{501, err.Error()})
		return true
	}
	return false
}

// ezvizFail 自有码失败的统一出口：HTTP 状态合法，5001–5009 放 Data.ezvizCode。
func ezvizFail(ctx *gin.Context, status, code int, msg, remote string) {
	ctx.Set("Response", []any{status, msg, gin.H{"ezvizCode": code, "remoteCode": remote}})
}

// ezvizBizFail 代理层错误 → HTTP：业务错误按映射，其余按 520 依赖故障。
func ezvizBizFail(ctx *gin.Context, err error) {
	if be, ok := ezviz.AsBizError(err); ok {
		ezvizFail(ctx, ezviz.HTTPStatusOf(be.Code), be.Code, be.Msg, be.Remote)
		return
	}
	ctx.Set("Response", []any{520, "萤石接口调用失败：" + err.Error()})
}

// ezvizDBFail 数据库错误 → 520
func ezvizDBFail(ctx *gin.Context, what string, err error) {
	ctx.Set("Response", []any{520, what + "：" + err.Error()})
}

// ezvizText 清洗文本字段：去首尾空白、按 rune 限长。required 时空值报错。
func ezvizText(what, val string, max int, required bool) (string, error) {
	v := strings.TrimSpace(val)
	if v == "" {
		if required {
			return "", fmt.Errorf("%s不能为空", what)
		}
		return "", nil
	}
	if len([]rune(v)) > max {
		return "", fmt.Errorf("%s过长，最多 %d 个字符（当前 %d）", what, max, len([]rune(v)))
	}
	return v, nil
}

// ezvizAccountOf 取账号并校验可用：不存在 / 已停用 → 5001（HTTP 404）。
// includeDisabled=true 用于账号管理（测试连通性），业务接口一律要求启用。
func ezvizAccountOf(ctx *gin.Context, id uint, includeDisabled bool) *mysql.EzvizAccount {
	if id == 0 {
		ezvizBadReq(ctx, "账号 id 不能为空")
		return nil
	}
	acc, err := mysql.Ezviz_Account_Get(id)
	if errors.Is(err, mysql.ErrNotFound) {
		ezvizFail(ctx, http.StatusNotFound, ezviz.Code_Account_Unavailable, "账号不存在（可能已被删除）", "")
		return nil
	}
	if err != nil {
		ezvizDBFail(ctx, "读取萤石账号失败", err)
		return nil
	}
	if !acc.Enabled && !includeDisabled {
		ezvizFail(ctx, http.StatusNotFound, ezviz.Code_Account_Unavailable, "账号已停用", "")
		return nil
	}
	return acc
}

// ezvizDomainOf 账号的开放平台域名：老数据为空时回落配置默认值
func ezvizDomainOf(acc *mysql.EzvizAccount) string {
	if d := strings.TrimSpace(acc.PlatformDomain); d != "" {
		return d
	}
	return ezviz.DefaultDomain()
}

// ezvizTimeText 时间列转字符串，零值给空串（前端显示"—"）
func ezvizTimeText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.DateTime)
}

// ezvizSyncText 可空同步时间转字符串
func ezvizSyncText(acc *mysql.EzvizAccount) string {
	if !acc.LastSyncTime.Valid {
		return ""
	}
	return ezvizTimeText(acc.LastSyncTime.Time)
}

// ezvizViewOf 账号 → 对外视图
func ezvizViewOf(acc *mysql.EzvizAccount) ezvizAccountView {
	return ezvizAccountView{
		AccountId:      acc.Id,
		AccountName:    acc.AccountName,
		AppKey:         acc.AppKey,
		PlatformDomain: ezvizDomainOf(acc),
		Enabled:        acc.Enabled,
		Remark:         acc.Remark,
		LastError:      ezvizLastError{Code: acc.LastErrorCode, Msg: acc.LastErrorMsg},
		LastSyncTime:   ezvizSyncText(acc),
		CreatedAt:      ezvizTimeText(acc.CreatedAt),
		UpdatedAt:      ezvizTimeText(acc.UpdatedAt),
	}
}

// ezvizPurge 清账号的 token 与树缓存（凭证变化 / 停用 / 删除时调用）。
func ezvizPurge(id uint) {
	ezviz.Tokens.Purge(id)
	ezviz.Trees.Purge(id)
	_ = mysql.Ezviz_Account_ClearToken(id)
}

// ============================================================
// 三 · 接口实现
// ============================================================

// api_ezviz_account_list 账号列表（管理用，不含 secret / token）
func api_ezviz_account_list(ctx *gin.Context) {
	if ezvizUnconfigured(ctx) {
		return
	}
	var req ezvizAccountListRequest
	if !ezvizBind(ctx, &req) {
		return
	}
	rows, err := mysql.Ezviz_Account_Query(req.Keyword, req.IncludeDisabled)
	if err != nil {
		ezvizDBFail(ctx, "查询萤石账号失败", err)
		return
	}
	list := make([]ezvizAccountView, 0, len(rows))
	for i := range rows {
		list = append(list, ezvizViewOf(&rows[i]))
	}
	ctx.Set("Response", []any{200, "ok", gin.H{"list": list}})
}

// api_ezviz_account_save 新增 / 修改账号。
// 新增必填 appSecret；修改留空表示不修改（保留原密文）。
// appKey / appSecret / platformDomain 任一变化都会清 token 与树缓存：旧凭证不可再复用。
func api_ezviz_account_save(ctx *gin.Context) {
	if ezvizUnconfigured(ctx) {
		return
	}
	var req ezvizAccountSaveRequest
	if !ezvizBind(ctx, &req) {
		return
	}

	name, err := ezvizText("账号名称", req.AccountName, Ezviz_Name_Max, true)
	if err != nil {
		ezvizBadReq(ctx, "%v", err)
		return
	}
	appKey, err := ezvizText("appKey", req.AppKey, Ezviz_AppKey_Max, true)
	if err != nil {
		ezvizBadReq(ctx, "%v", err)
		return
	}
	remark, err := ezvizText("备注", req.Remark, Ezviz_Remark_Max, false)
	if err != nil {
		ezvizBadReq(ctx, "%v", err)
		return
	}
	secret, err := ezvizText("appSecret", req.AppSecret, Ezviz_Secret_Max, req.Id == 0)
	if err != nil {
		ezvizBadReq(ctx, "%v", err)
		return
	}
	// SSRF 防护：只允许 https 且主机名限 ys7.com / ezvizlife.com（或配置默认域名同主机）
	domain, err := ezviz.NormalizeDomain(req.PlatformDomain, ezviz.DefaultDomain())
	if err != nil {
		ezvizBadReq(ctx, "%v", err)
		return
	}

	var old *mysql.EzvizAccount
	if req.Id > 0 {
		// 管理接口允许改停用账号，所以 includeDisabled=true
		old = ezvizAccountOf(ctx, req.Id, true)
		if old == nil {
			return
		}
	}

	enabled := req.Id == 0
	if req.Enabled != nil {
		enabled = *req.Enabled
	} else if old != nil {
		enabled = old.Enabled
	}

	acc := mysql.EzvizAccount{
		AccountName:    name,
		AppKey:         appKey,
		PlatformDomain: domain,
		Enabled:        enabled,
		Remark:         remark,
	}

	updateSecret := secret != ""
	if updateSecret {
		acc.AppSecretEnc, err = ezviz.SecretCipher.Encrypt(secret)
		if err != nil {
			ctx.Set("Response", []any{520, "appSecret 加密失败：" + err.Error()})
			return
		}
	}

	if old == nil {
		id, err := mysql.Ezviz_Account_Add(acc)
		if err != nil {
			ezvizSaveFail(ctx, err)
			return
		}
		logOperate(ctx, mysql.Log_Type_Ezviz, mysql.Log_Operate_Add, gin.H{
			"accountId": id, "accountName": name, "appKey": appKey, "platformDomain": domain, "enabled": enabled,
		})
		ctx.Set("Response", []any{200, "ok", gin.H{"accountId": id}})
		return
	}

	acc.Id = old.Id
	if err := mysql.Ezviz_Account_Update(old.Id, acc, updateSecret); err != nil {
		ezvizSaveFail(ctx, err)
		return
	}
	// 凭证 / 域名变化：旧 token 与旧树都不可再信
	if updateSecret || old.AppKey != appKey || ezvizDomainOf(old) != domain {
		ezvizPurge(old.Id)
	} else if old.Enabled && !enabled {
		ezvizPurge(old.Id)
	}

	logOperate(ctx, mysql.Log_Type_Ezviz, mysql.Log_Operate_Update, gin.H{
		"accountId": old.Id, "accountName": name, "appKey": appKey,
		"platformDomain": domain, "enabled": enabled, "secretChanged": updateSecret,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"accountId": old.Id}})
}

// ezvizSaveFail 账号写入失败：唯一键冲突给 409，其余 520
func ezvizSaveFail(ctx *gin.Context, err error) {
	if errors.Is(err, mysql.ErrDuplicateKey) {
		ctx.Set("Response", []any{409, err.Error()})
		return
	}
	ezvizDBFail(ctx, "保存萤石账号失败", err)
}

// api_ezviz_account_del 批量删除账号（同时清 token 与树缓存）
func api_ezviz_account_del(ctx *gin.Context) {
	if ezvizUnconfigured(ctx) {
		return
	}
	var req ezvizAccountDelRequest
	if !ezvizBind(ctx, &req) {
		return
	}
	if len(req.Ids) == 0 {
		ezvizBadReq(ctx, "请选择要删除的账号")
		return
	}
	if len(req.Ids) > mysql.Ezviz_Del_Max_Keys {
		ezvizBadReq(ctx, "单次最多删除 %d 个账号", mysql.Ezviz_Del_Max_Keys)
		return
	}
	// 删除前把账号标识取出来做快照：删完只剩 id，日后无法追溯是哪个应用
	// （只记名称与 appKey，appSecret 永远是密文，不得进日志）
	accounts := make([]gin.H, 0, len(req.Ids))
	for _, id := range req.Ids {
		item := gin.H{"accountId": id}
		if acc, err := mysql.Ezviz_Account_Get(id); err == nil {
			item["accountName"] = acc.AccountName
			item["appKey"] = acc.AppKey
		}
		accounts = append(accounts, item)
	}
	if err := mysql.Ezviz_Account_Del(req.Ids); err != nil {
		ezvizDBFail(ctx, "删除萤石账号失败", err)
		return
	}
	for _, id := range req.Ids {
		ezvizPurge(id)
	}
	logOperate(ctx, mysql.Log_Type_Ezviz, mysql.Log_Operate_Del, gin.H{"accounts": accounts})
	ctx.Set("Response", []any{200, "ok"})
}

// api_ezviz_account_status 启用 / 停用账号；停用即清 token 与树缓存
func api_ezviz_account_status(ctx *gin.Context) {
	if ezvizUnconfigured(ctx) {
		return
	}
	var req ezvizAccountStatusRequest
	if !ezvizBind(ctx, &req) {
		return
	}
	acc := ezvizAccountOf(ctx, req.Id, true)
	if acc == nil {
		return
	}
	if err := mysql.Ezviz_Account_SetStatus(req.Id, req.Enabled); err != nil {
		ezvizDBFail(ctx, "修改账号状态失败", err)
		return
	}
	if !req.Enabled {
		ezvizPurge(req.Id)
	}
	logOperate(ctx, mysql.Log_Type_Ezviz, mysql.Log_Operate_Update, gin.H{
		"accountId": req.Id, "accountName": acc.AccountName, "enabled": req.Enabled,
	})
	ctx.Set("Response", []any{200, "ok"})
}

// api_ezviz_account_test 连通性测试：强制换取一次 token（忽略熔断），
// 成功即刷新 token 缓存；失败按业务码回给前端（HTTP 仍 200，便于展示具体原因）。
func api_ezviz_account_test(ctx *gin.Context) {
	if ezvizUnconfigured(ctx) {
		return
	}
	var req ezvizAccountTestRequest
	if !ezvizBind(ctx, &req) {
		return
	}
	acc := ezvizAccountOf(ctx, req.Id, true)
	if acc == nil {
		return
	}

	_, _, expire, err := ezviz.Tokens.Refresh(ctx.Request.Context(), acc)
	if err != nil {
		detail := gin.H{"accountId": req.Id, "ok": false, "msg": err.Error()}
		if be, ok := ezviz.AsBizError(err); ok {
			detail["ezvizCode"] = be.Code
			detail["remoteCode"] = be.Remote
		}
		logOperate(ctx, mysql.Log_Type_Ezviz, mysql.Log_Operate_Query, detail)
		if be, ok := ezviz.AsBizError(err); ok {
			ctx.Set("Response", []any{200, "ok", gin.H{
				"ok": false, "msg": be.Msg, "ezvizCode": be.Code, "remoteCode": be.Remote,
			}})
			return
		}
		ctx.Set("Response", []any{200, "ok", gin.H{"ok": false, "msg": err.Error()}})
		return
	}

	// token 换新后设备树可以立即重拉
	ezviz.Trees.Purge(acc.Id)
	logOperate(ctx, mysql.Log_Type_Ezviz, mysql.Log_Operate_Query, gin.H{
		"accountId": req.Id, "accountName": acc.AccountName, "ok": true,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"ok": true, "expireTime": expire}})
}

// api_ezviz_tree 账号 → 设备 → 通道树；accountId=0 时返回全部启用账号。
// 单账号拉取失败只在节点上挂 error（除非显式指定该账号），不影响其他账号可看。
func api_ezviz_tree(ctx *gin.Context) {
	if ezvizUnconfigured(ctx) {
		return
	}
	var req ezvizTreeRequest
	if !ezvizBind(ctx, &req) {
		return
	}

	var accounts []mysql.EzvizAccount
	if req.AccountId > 0 {
		acc := ezvizAccountOf(ctx, req.AccountId, false)
		if acc == nil {
			return
		}
		accounts = append(accounts, *acc)
	} else {
		rows, err := mysql.Ezviz_Account_Query("", false)
		if err != nil {
			ezvizDBFail(ctx, "查询萤石账号失败", err)
			return
		}
		accounts = rows
	}

	out := make([]ezvizTreeAccount, 0, len(accounts))
	for i := range accounts {
		acc := &accounts[i]
		item := ezvizTreeAccount{
			AccountId:      acc.Id,
			AccountName:    acc.AccountName,
			AppKey:         acc.AppKey,
			Enabled:        acc.Enabled,
			PlatformDomain: ezvizDomainOf(acc),
			LastError:      ezvizLastError{Code: acc.LastErrorCode, Msg: acc.LastErrorMsg},
			LastSyncTime:   ezvizSyncText(acc),
			Devices:        []ezviz.Device{},
		}
		devices, err := ezviz.Trees.Devices(ctx.Request.Context(), acc, req.Refresh)
		if err != nil {
			if req.AccountId > 0 {
				ezvizBizFail(ctx, err)
				return
			}
			item.Error = err.Error()
			out = append(out, item)
			continue
		}
		item.Devices = devices
		item.LastSyncTime = ezvizTimeText(time.Now())
		out = append(out, item)
	}

	ctx.Set("Response", []any{200, "ok", gin.H{
		"accounts":          out,
		"lazyLoadThreshold": ezviz.LazyLoadThreshold(),
	}})
}

// api_ezviz_device_channels 单设备通道列表（设备必须属于该账号）
func api_ezviz_device_channels(ctx *gin.Context) {
	if ezvizUnconfigured(ctx) {
		return
	}
	var req ezvizChannelsRequest
	if !ezvizBind(ctx, &req) {
		return
	}
	acc := ezvizAccountOf(ctx, req.AccountId, false)
	if acc == nil {
		return
	}
	serial, err := ezvizText("设备序列号", req.DeviceSerial, 64, true)
	if err != nil {
		ezvizBadReq(ctx, "%v", err)
		return
	}
	channels, err := ezviz.Trees.Channels(ctx.Request.Context(), acc, serial, req.Refresh)
	if err != nil {
		ezvizBizFail(ctx, err)
		return
	}
	ctx.Set("Response", []any{200, "ok", gin.H{"channels": channels}})
}

// api_ezviz_play 生成播放参数：先按「账号 + 序列号 + 通道」做归属校验，
// 再由后端拼 ezopen 地址（域名规则只留一处），token 按需换取并下发。
// “查看摄像头”记一条 query 日志（只记首次打开，切清晰度/重试不重复记），
// 失败也记，便于追溯“谁在什么时候看哪个通道失败了”。
func api_ezviz_play(ctx *gin.Context) {
	if ezvizUnconfigured(ctx) {
		return
	}
	var req ezvizPlayRequest
	if !ezvizBind(ctx, &req) {
		return
	}
	acc := ezvizAccountOf(ctx, req.AccountId, false)
	if acc == nil {
		return
	}
	if err := ezvizCheckChannel(ctx, req.DeviceSerial, req.ChannelNo); err != nil {
		ezvizBadReq(ctx, "%v", err)
		return
	}

	quality := strings.ToLower(strings.TrimSpace(req.Quality))
	if quality == "" {
		quality = Ezviz_Quality_HD
	}
	if quality != Ezviz_Quality_HD && quality != Ezviz_Quality_SD {
		ezvizBadReq(ctx, "清晰度只支持 hd / sd")
		return
	}

	channel, err := ezviz.Trees.Channel(ctx.Request.Context(), acc, req.DeviceSerial, req.ChannelNo)
	if err != nil {
		logEzvizPlay(ctx, acc, req, quality, channelNameOf(channel), err)
		ezvizBizFail(ctx, err)
		return
	}
	token, _, err := ezviz.Tokens.Token(ctx.Request.Context(), acc)
	if err != nil {
		logEzvizPlay(ctx, acc, req, quality, channel.ChannelName, err)
		ezvizBizFail(ctx, err)
		return
	}
	url, err := ezviz.PlayURL(ezvizDomainOf(acc), req.DeviceSerial, req.ChannelNo, quality)
	if err != nil {
		logEzvizPlay(ctx, acc, req, quality, channel.ChannelName, err)
		ezvizBadReq(ctx, "%v", err)
		return
	}

	logEzvizPlay(ctx, acc, req, quality, channel.ChannelName, nil)
	ctx.Set("Response", []any{200, "ok", gin.H{
		"accountId":    acc.Id,
		"deviceSerial": req.DeviceSerial,
		"channelNo":    req.ChannelNo,
		"channelName":  channel.ChannelName,
		"accessToken":  token,
		"url":          url,
		"isEncrypt":    channel.IsEncrypt,
		"quality":      quality,
		"template":     Ezviz_Template_PC,
	}})
}

// logEzvizPlay 记一条“查看摄像头”日志：只在首次打开（reason 为空或 open）时记，
// 切清晰度 / 改验证码 / 重试属于同一观看会话，不重复产生日志。
// err == nil 表示播放参数下发成功；失败时带上业务码与远端码。
func logEzvizPlay(ctx *gin.Context, acc *mysql.EzvizAccount, req ezvizPlayRequest, quality, channelName string, err error) {
	switch strings.ToLower(strings.TrimSpace(req.Reason)) {
	case "", "open":
	default:
		return
	}
	detail := gin.H{
		"accountId": acc.Id, "accountName": acc.AccountName,
		"deviceSerial": req.DeviceSerial, "channelNo": req.ChannelNo,
		"channelName": channelName, "quality": quality, "ok": err == nil,
	}
	if err != nil {
		detail["msg"] = err.Error()
		if be, ok := ezviz.AsBizError(err); ok {
			detail["ezvizCode"] = be.Code
			detail["remoteCode"] = be.Remote
		}
	}
	logOperate(ctx, mysql.Log_Type_Ezviz, mysql.Log_Operate_Query, detail)
}

// channelNameOf 通道可能为 nil（查询失败），取名字时要防 panic
func channelNameOf(ch *ezviz.Channel) string {
	if ch == nil {
		return ""
	}
	return ch.ChannelName
}

// api_ezviz_ptz_control 云台 / 变焦代理：start / stop 原样透传萤石（前端保证 stop 配对）。
// 成功与失败都记日志：一次按压只记 start 一条（stop 属于同一次操作），
// 失败另带业务码与远端码，便于追溯云台卡死、频控这类问题。
func api_ezviz_ptz_control(ctx *gin.Context) {
	if ezvizUnconfigured(ctx) {
		return
	}
	var req ezvizPtzRequest
	if !ezvizBind(ctx, &req) {
		return
	}
	acc := ezvizAccountOf(ctx, req.AccountId, false)
	if acc == nil {
		return
	}
	if err := ezvizCheckChannel(ctx, req.DeviceSerial, req.ChannelNo); err != nil {
		ezvizBadReq(ctx, "%v", err)
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action != "start" && action != "stop" {
		ezvizBadReq(ctx, "action 只支持 start / stop")
		return
	}
	if !ezvizDirectionValid(req.Direction) {
		ezvizBadReq(ctx, "direction 只支持 0–11（方向）与 16（电子放大）")
		return
	}
	if req.Speed < 0 || req.Speed > 2 {
		ezvizBadReq(ctx, "speed 只支持 0 / 1 / 2")
		return
	}

	// 归属校验：通道必须在本账号的树里，避免拿别家序列号打云台
	if _, err := ezviz.Trees.Channel(ctx.Request.Context(), acc, req.DeviceSerial, req.ChannelNo); err != nil {
		ezvizBizFail(ctx, err)
		return
	}
	err := ezviz.Trees.PTZ(ctx.Request.Context(), acc, req.DeviceSerial, req.ChannelNo, action, req.Direction, req.Speed)
	if err != nil {
		detail := gin.H{
			"accountId": acc.Id, "accountName": acc.AccountName,
			"deviceSerial": req.DeviceSerial, "channelNo": req.ChannelNo,
			"action": action, "direction": req.Direction, "speed": req.Speed,
			"ok": false, "msg": err.Error(),
		}
		if be, ok := ezviz.AsBizError(err); ok {
			detail["ezvizCode"] = be.Code
			detail["remoteCode"] = be.Remote
		}
		logOperate(ctx, mysql.Log_Type_Ezviz, mysql.Log_Operate_Update, detail)
		ezvizBizFail(ctx, err)
		return
	}

	// 成功只记 start：一次按压 = 一个 start + 一个 stop，记两条会把日志翻倍
	if action == "start" {
		logOperate(ctx, mysql.Log_Type_Ezviz, mysql.Log_Operate_Update, gin.H{
			"accountId": acc.Id, "accountName": acc.AccountName,
			"deviceSerial": req.DeviceSerial, "channelNo": req.ChannelNo,
			"action": action, "direction": req.Direction, "speed": req.Speed, "ok": true,
		})
	}

	ctx.Set("Response", []any{200, "ok", gin.H{"action": action, "direction": req.Direction}})
}

// ezvizCheckChannel 通道入参基础校验（归属校验由 TreeService 完成）
func ezvizCheckChannel(ctx *gin.Context, deviceSerial string, channelNo int) error {
	if _, err := ezvizText("设备序列号", deviceSerial, 64, true); err != nil {
		return err
	}
	if channelNo <= 0 {
		return fmt.Errorf("通道号必须大于 0")
	}
	return nil
}

// ezvizDirectionValid 云台方向合法值：0–11，16（电子放大）
func ezvizDirectionValid(d int) bool {
	if d == 16 {
		return true
	}
	return d >= 0 && d <= 11
}

// ============================================================
// 四 · 路由注册
// ============================================================

// ezviz_api_register 注册萤石云路由（/api/v1.0/config/ezviz）。
// 主题即路径：用户库 t_permission.topic_key 需登记
// /config/ezviz/account/{list,save,del,status,test}、/config/ezviz/tree、
// /config/ezviz/device/channels、/config/ezviz/play、/config/ezviz/ptz/control，
// RBAC 由资源服务的 resourceTopic() 泛化推导，本服务不写权限代码。
func ezviz_api_register(r *gin.Engine) {
	// 初始化代理层单例（未配置时只记日志，接口按 501 拒绝，不影响其他模块）
	_ = ezviz.Init()

	g := r.Group("/api/v1.0/config/ezviz")
	{
		g.POST("/account/list", api_ezviz_account_list)
		g.POST("/account/save", api_ezviz_account_save)
		g.POST("/account/del", api_ezviz_account_del)
		g.POST("/account/status", api_ezviz_account_status)
		g.POST("/account/test", api_ezviz_account_test)

		g.POST("/tree", api_ezviz_tree)
		g.POST("/device/channels", api_ezviz_device_channels)
		g.POST("/play", api_ezviz_play)
		g.POST("/ptz/control", api_ezviz_ptz_control)
	}
}
