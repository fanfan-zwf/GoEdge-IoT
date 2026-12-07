/*
* 日期: 2026.11.29
* 作者: 范范zwf
* 作用: 组态平台 v2 的 HTTP 层（/api/v1.0/config/scada/*）。按《组态平台设计文档 v2.0》
*       第 7 章的四组资源拆分：
*
*         scada.go           公共件 · 项目 · 路由注册
*         scada_scene.go     画面：保存 / 复制 / 发布 / 下线 / 版本 / 回滚 / 内容
*         scada_collector.go 采集器实例管理与令牌代理（凭据只进不出）
*
*       统一口径：
*         417 入参不合法 · 404 对象不存在 · 409 标识冲突或业务规则拒绝 · 520 数据库故障
*         列表把 total 与当页数据一起回（page/pageSize 任一为 0 = 不分页取全量）
*         写操作一律 logOperate(Log_Type_Scada, ...) 留痕，详情里不塞内容正文
*
*       三条必须守住的契约（改代码前先读）：
*         1) 标识（project_code / scene_code / point_id）建成后不可改：它既是库内引用，
*            也是绑定 JSON 里的唯一键，改标识要连带改写全部绑定。
*         2) 保存与发布分级：save 的校验结论只回显（保住劳动成果），publish 有 error 即 409。
*         3) 采集器凭据只进不出：secret_key 任何响应体都不带，令牌代理只下发短令牌，
*            长令牌只留在 Core 的 Redis 令牌池；严禁改用采集器 /auth/refresh-token 续命。
 */
package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"core/internal/repo/mysql"

	"github.com/gin-gonic/gin"
)

// ============================================================
// 一 · 公共件
// ============================================================

// 字段长度上限，与 deploy/iot-core-server.sql 的列宽对齐。
// 超了不靠 MySQL 报错兜底：严格模式下是一串看不懂的驱动错误，非严格模式下是静默截断。
const (
	Scada_Key_Max    = 64  // project_code / scene_code：绑定 JSON 与运维脚本都会引用
	Scada_Name_Max   = 128 // project_name / scene_name
	Scada_Desc_Max   = 500 // project.description
	Scada_Remark_Max = 255 // 版本 change_note 等短备注
)

// keyValidRe 业务标识的字符集：字母数字开头，其余只允许字母数字下划线中划线，总长 1-64。
var keyValidRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// 绑定目标值类型，与前端 types/view-config.ts 的 PropValueType 一致。
var scadaPropTypes = map[string]bool{"number": true, "boolean": true, "string": true, "color": true, "enum-svg": true}

// scadaBind 统一 JSON 绑定；失败已写好 417，返回 false 让调用方直接 return。
func scadaBind(ctx *gin.Context, req any) bool {
	if err := ctx.BindJSON(req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return false
	}
	return true
}

// scadaBadReq 参数不合法的快捷返回
func scadaBadReq(ctx *gin.Context, format string, a ...any) {
	ctx.Set("Response", []any{417, fmt.Sprintf(format, a...)})
}

// scadaNotFound 对象不存在的快捷返回
func scadaNotFound(ctx *gin.Context, format string, a ...any) {
	ctx.Set("Response", []any{404, fmt.Sprintf(format, a...)})
}

// scadaCheckKey 校验业务标识（project_code / scene_code）。
// 字符集比"能存进 varchar"更严：只允许字母数字开头、字母数字下划线中划线，长度 ≤64；
// 它会被写进绑定 JSON 的 sceneCode 与运维脚本，出现空格/斜杠会一路带进前端与日志。
func scadaCheckKey(what, val string) (string, error) {
	v := strings.TrimSpace(val)
	if v == "" {
		return "", fmt.Errorf("%s不能为空", what)
	}
	if !keyValidRe.MatchString(v) {
		return "", fmt.Errorf("%s只能包含字母、数字、下划线、中划线，且以字母或数字开头，长度 1-%d", what, Scada_Key_Max)
	}
	return v, nil
}

// scadaText 清洗文本字段：去首尾空白、按 rune 限长。required 时空值报错。
func scadaText(what, val string, max int, required bool) (string, error) {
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

// scadaCreatedBy 当前操作人的 access_key，写进 created_by / updated_by 列。
// 拿不到身份时返回空串而不是拒绝：日志归属已经有兜底，不该因此卡住业务写入。
func scadaCreatedBy(ctx *gin.Context) string {
	if actor, ok := currentActor(ctx); ok {
		return clip(actor.accessKey, 64)
	}
	return ""
}

// scadaFail 数据层错误 → HTTP 码。三类冲突都能被用户修，不该一律报 520。
func scadaFail(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, mysql.ErrDuplicateKey):
		ctx.Set("Response", []any{409, err.Error()})
	case errors.Is(err, mysql.ErrNotDeletable):
		ctx.Set("Response", []any{409, err.Error()})
	case errors.Is(err, mysql.ErrNotFound):
		ctx.Set("Response", []any{404, err.Error()})
	default:
		ctx.Set("Response", []any{StatusMysql, err.Error()})
	}
}

// scadaIds 批量删除入参清洗：去 0、去重、限条数。
func scadaIds(what string, ids []uint64) ([]uint64, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("%s不能为空", what)
	}
	if len(ids) > mysql.Scada_Del_Max_Keys {
		return nil, fmt.Errorf("单次最多删除 %d 条（当前 %d）", mysql.Scada_Del_Max_Keys, len(ids))
	}
	seen := make(map[uint64]bool, len(ids))
	out := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s不能为空", what)
	}
	return out, nil
}

// scadaPage 列表响应统一形状：数据与总数一次给全（前端不必再发一次 count）
type scadaPage struct {
	List  any  `json:"list"`
	Total uint `json:"total"`
}

// scadaRawJSON 把库里的 JSON 文本转成可直接下发的 RawMessage；
// 空串 / 非法内容一律回退成 fallback，避免前端拿到 null 还要自己兜。
func scadaRawJSON(raw string, fallback string) json.RawMessage {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	if !json.Valid([]byte(s)) {
		s = fallback
	}
	return json.RawMessage(s)
}

// ============================================================
// 二 · 项目
// ============================================================

type scadaProjectListRequest struct {
	Keyword  string `json:"keyword"`
	Page     uint   `json:"page"`
	PageSize uint   `json:"pageSize"`
}

type scadaProjectSaveRequest struct {
	Id          *uint64 `json:"id"` // 省略 = 新增
	ProjectCode string  `json:"projectCode"`
	ProjectName string  `json:"projectName"`
	Description string  `json:"description"`
	Sort        *int    `json:"sort"`
}

type scadaIdsRequest struct {
	Ids []uint64 `json:"ids"`
}

// api_scada_project_list 分页查项目
func api_scada_project_list(ctx *gin.Context) {
	var req scadaProjectListRequest
	if !scadaBind(ctx, &req) {
		return
	}
	list, total, err := mysql.Scada_Project_Query(ctx.Request.Context(), req.Keyword, req.Page, req.PageSize)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	ctx.Set("Response", []any{200, "ok", scadaPage{List: list, Total: total}})
}

// api_scada_project_save 新增或修改项目；project_code 建立后不可改
func api_scada_project_save(ctx *gin.Context) {
	var req scadaProjectSaveRequest
	if !scadaBind(ctx, &req) {
		return
	}
	name, err := scadaText("项目名称", req.ProjectName, Scada_Name_Max, true)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	desc, err := scadaText("项目描述", req.Description, Scada_Desc_Max, false)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	sortNo := 0
	if req.Sort != nil {
		sortNo = *req.Sort
	}

	if req.Id == nil || *req.Id == 0 {
		code, err := scadaCheckKey("项目编码", req.ProjectCode)
		if err != nil {
			scadaBadReq(ctx, "%v", err)
			return
		}
		id, err := mysql.Scada_Project_Add(ctx.Request.Context(), mysql.Scada_Project_type{
			ProjectCode: code, ProjectName: name, Description: desc, Sort: sortNo,
		})
		if err != nil {
			scadaFail(ctx, err)
			return
		}
		logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Add, gin.H{
			"action": "scada_project_save", "id": id, "projectCode": code, "projectName": name,
		})
		ctx.Set("Response", []any{200, "ok", gin.H{"id": id}})
		return
	}

	cur, found, err := mysql.Scada_Project_Get(ctx.Request.Context(), *req.Id)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	if !found {
		scadaNotFound(ctx, "项目 %d 不存在", *req.Id)
		return
	}
	if code := strings.TrimSpace(req.ProjectCode); code != "" && code != cur.ProjectCode {
		scadaBadReq(ctx, "项目编码建立后不可修改（当前 %s）", cur.ProjectCode)
		return
	}
	ok, err := mysql.Scada_Project_Update(ctx.Request.Context(), mysql.Scada_Project_type{
		Id: cur.Id, ProjectName: name, Description: desc, Sort: sortNo,
	})
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	if !ok {
		scadaNotFound(ctx, "项目 %d 不存在", *req.Id)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Update, gin.H{
		"action": "scada_project_save", "id": cur.Id, "projectCode": cur.ProjectCode, "projectName": name,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"id": cur.Id}})
}

// api_scada_project_del 批量删项目；项目下仍有画面时拒删
func api_scada_project_del(ctx *gin.Context) {
	var req scadaIdsRequest
	if !scadaBind(ctx, &req) {
		return
	}
	ids, err := scadaIds("待删除项目", req.Ids)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	deleted, err := mysql.Scada_Project_Del(ctx.Request.Context(), ids)
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Del, gin.H{
		"action": "scada_project_del", "ids": ids, "count": deleted,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"deleted": deleted}})
}

// ============================================================
// 三 · 路由注册
// ============================================================

// scada_api_register 注册组态平台路由（/api/v1.0/config/scada）。
// 主题即路径：t_permission.topic_key 与本处一一对应（deploy/iot-core-server.sql §B 29–48），
// RBAC 由 resourceTopic() 泛化推导，新增接口不需要另外登记映射。
func scada_api_register(r *gin.Engine) {
	g := r.Group("/api/v1.0/config/scada")
	{
		g.POST("/project/list", api_scada_project_list)
		g.POST("/project/save", api_scada_project_save)
		g.POST("/project/del", api_scada_project_del)
	}
	scada_scene_api_register(g)
	scada_map_api_register(g)
	scada_collector_api_register(g)
	scada_collector_admin_register(g)
}
