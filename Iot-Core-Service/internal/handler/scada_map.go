/*
* 日期: 2026.12.06
* 作者: 范范zwf
* 作用: 天地图组态平台的 HTTP 层（/api/v1.0/config/scada/map/*）。
*
*       设计依据《天地图组态平台设计文档》第 4 / 5 / 7 章：
*         · 地图（map_scene）与覆盖物（map_overlay）两组资源，覆盖物通过 mapId 归属地图；
*         · 覆盖物类型只有七种（Marker/Polyline/Polygon/Circle/Label/Image/ImageOverlay），
*           可绑定属性按类型白名单（mapOverlayProps），不存在的 prop 一律记 error；
*         · 保存与发布分级：overlay/save 的校验结论只回显（草稿可存），
*           publish 有 error 即 409，与组态画面同一口径；
*         · 天地图浏览器 JS API 只有一个 tk（明文下发，靠控制台域名白名单保护），
*           map/token 是唯一出口，且不写操作日志。
*
*       统一口径（与 scada.go 一致）：
*         417 入参不合法 · 404 对象不存在 · 409 标识冲突或业务规则拒绝 · 520 数据库故障
*         列表把 total 与当页数据一起回（page/pageSize 任一为 0 = 不分页取全量）
*         写操作一律 logOperate(Log_Type_Scada, ...) 留痕，详情里不塞几何/绑定正文
 */
package handler

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"core/internal/config"
	"core/internal/repo/mysql"

	"github.com/gin-gonic/gin"
)

// ============================================================
// 一 · 常量与目标类型白名单
// ============================================================

// 底图类型：天地图 MapType 常量（前端用 T.TMAP_* 同名常量建图）
var mapBaseTypes = map[string]bool{
	"TMAP_NORMAL_MAP":    true,
	"TMAP_SATELLITE_MAP": true,
	"TMAP_HYBRID_MAP":    true,
	"TMAP_TERRAIN_MAP":   true,
}

// 地图样式：Map.setStyle 只认 black / indigo，空串 = 默认
var mapStyles = map[string]bool{"": true, "black": true, "indigo": true}

// 可绑定的目标值类型（与前端 map/types.ts 的 MapTargetType 一一对应）
var mapTargetTypes = map[string]bool{
	"number": true, "boolean": true, "string": true, "color": true, "enum": true,
	"lnglat": true, "point": true, "array": true, "bounds": true, "object": true,
}

// mapPolylineProps 线类可绑定属性（面/圆在此基础上追加填充与中心）
var mapPolylineProps = map[string]string{
	"lngLats": "array", "color": "color", "weight": "number",
	"opacity": "number", "lineStyle": "enum", "visible": "boolean",
}

// mapOverlayProps 覆盖物类型 → (属性 → 目标类型) 白名单。
// 与设计文档 §3.3 一一对应；不在此表里的 prop 一律记 error，防止前端拼错属性名后静默失效。
var mapOverlayProps = map[string]map[string]string{
	mysql.Map_Overlay_Type_Marker: {
		"iconUrl": "string", "iconSize": "point", "iconAnchor": "point", "icon": "object",
		"lngLat": "lnglat", "zIndexOffset": "number", "opacity": "number", "visible": "boolean",
	},
	mysql.Map_Overlay_Type_Polyline: mapPolylineProps,
	mysql.Map_Overlay_Type_Polygon: {
		"lngLats": "array", "color": "color", "weight": "number",
		"opacity": "number", "lineStyle": "enum", "visible": "boolean",
		"fillColor": "color", "fillOpacity": "number",
	},
	mysql.Map_Overlay_Type_Circle: {
		"center": "lnglat", "radius": "number",
		"lngLats": "array", "color": "color", "weight": "number",
		"opacity": "number", "lineStyle": "enum", "visible": "boolean",
		"fillColor": "color", "fillOpacity": "number",
	},
	mysql.Map_Overlay_Type_Label: {
		"label": "string", "lngLat": "lnglat", "offset": "point", "fontSize": "number",
		"fontColor": "color", "backgroundColor": "color", "borderLine": "number", "borderColor": "color",
		"opacity": "number", "visible": "boolean",
	},
	// Image：点类图片图元，imageUrl 可绑定变量切图（媒体库 key → 302 预签名下载）
	mysql.Map_Overlay_Type_Image: {
		"imageUrl": "string", "lngLat": "lnglat", "imageSize": "point", "imageAnchor": "point",
		"zIndexOffset": "number", "opacity": "number", "visible": "boolean",
	},
	mysql.Map_Overlay_Type_ImageOverlay: {
		"imageUrl": "string", "bounds": "bounds", "opacity": "number", "visible": "boolean",
	},
}

// ============================================================
// 二 · 请求 / 响应类型
// ============================================================

type mapListRequest struct {
	Keyword     string `json:"keyword"`
	ProjectName string `json:"projectName"`
	Status      string `json:"status"` // draft | published | offline；空=不限
	Page        uint   `json:"page"`
	PageSize    uint   `json:"pageSize"`
}

type mapGetRequest struct {
	Id      uint64 `json:"id"`
	MapCode string `json:"mapCode"`
	Preview bool   `json:"preview"` // true=编辑器取草稿；false=运行页只认已发布
}

// mapSaveRequest 保存地图。config/maxBounds 用 RawMessage 区分「不传」与「显式清空」：
//
//	字段缺省      → 沿用库里的值
//	字段为 null   → 清空（config 落 NULL，maxBounds 不限制）
//	字段为对象/数组 → 覆盖
type mapSaveRequest struct {
	Id           *uint64                `json:"id"`
	MapCode      string                 `json:"mapCode"`
	MapName      string                 `json:"mapName"`
	ProjectName  string                 `json:"projectName"`
	Projection   string                 `json:"projection"`
	MinZoom      *int                   `json:"minZoom"`
	MaxZoom      *int                   `json:"maxZoom"`
	InitZoom     *int                   `json:"initZoom"`
	Center       *mysql.Map_LngLat_type `json:"center"`
	MaxBounds    json.RawMessage        `json:"maxBounds"`
	BaseMapType  string                 `json:"baseMapType"`
	MapStyle     string                 `json:"mapStyle"`
	Config       json.RawMessage        `json:"config"`
	ThumbnailUrl string                 `json:"thumbnailUrl"`
	Remark       string                 `json:"remark"`
}

type mapTokenRequest struct {
	MapId   uint64 `json:"mapId"`
	MapCode string `json:"mapCode"`
}

type mapViewportRequest struct {
	MapId   uint64  `json:"mapId"`
	Preview bool    `json:"preview"`
	Zoom    int     `json:"zoom"`
	MinLng  float64 `json:"minLng"`
	MinLat  float64 `json:"minLat"`
	MaxLng  float64 `json:"maxLng"`
	MaxLat  float64 `json:"maxLat"`
	Limit   int     `json:"limit"`
}

type mapIdRequest struct {
	MapId uint64 `json:"mapId"`
}

// mapOverlayRequest 覆盖物入参：几何/样式/绑定全部是 JSON 原文，按 overlayType 解释
type mapOverlayRequest struct {
	Id          *uint64         `json:"id"`
	OverlayKey  string          `json:"overlayKey"`
	OverlayType string          `json:"overlayType"`
	OverlayName string          `json:"overlayName"`
	GroupName   string          `json:"groupName"`
	DisplayZoom *int            `json:"displayZoom"`
	MinZoom     *int            `json:"minZoom"`
	MaxZoom     *int            `json:"maxZoom"`
	Geom        json.RawMessage `json:"geom"`
	Options     json.RawMessage `json:"options"`
	Icon        json.RawMessage `json:"icon"`
	Style       json.RawMessage `json:"style"`
	Events      json.RawMessage `json:"events"`
	InfoWindow  json.RawMessage `json:"infoWindow"`
	Bindings    json.RawMessage `json:"bindings"`
	SortOrder   *int            `json:"sortOrder"`
	Visible     *bool           `json:"visible"`
	Remark      string          `json:"remark"`
}

type mapOverlaySaveRequest struct {
	MapId   uint64             `json:"mapId"`
	Overlay *mapOverlayRequest `json:"overlay"`
}

type mapOverlayValidateRequest struct {
	MapId    uint64              `json:"mapId"`
	Overlay  *mapOverlayRequest  `json:"overlay"`
	Overlays []mapOverlayRequest `json:"overlays"`
}

type mapOverlayIdRequest struct {
	Id uint64 `json:"id"`
}

type mapOverlaySearchRequest struct {
	Tag   string `json:"tag"`
	Limit int    `json:"limit"`
}

// mapCheckResult 校验结论：error 阻断发布，warn 只提示。字段名与前端 validator 对齐。
type mapCheckResult struct {
	Errors   []scadaCheckIssue `json:"errors"`
	Warnings []scadaCheckIssue `json:"warnings"`
	Overlays int               `json:"overlays"`
	Bindings int               `json:"bindings"`
	Tags     int               `json:"tags"`
}

func (r *mapCheckResult) add(level, field string, index int, format string, a ...any) {
	issue := scadaCheckIssue{Level: level, Field: field, Index: index, Msg: fmt.Sprintf(format, a...)}
	if level == "error" {
		r.Errors = append(r.Errors, issue)
		return
	}
	r.Warnings = append(r.Warnings, issue)
}

// mapFirstError 把校验结果压成一句可读的提示（与 scadaFirstError 同口径）
func mapFirstError(res *mapCheckResult) string {
	if res == nil || len(res.Errors) == 0 {
		return ""
	}
	if len(res.Errors) == 1 {
		return res.Errors[0].Msg
	}
	return fmt.Sprintf("%s（另有 %d 个问题）", res.Errors[0].Msg, len(res.Errors)-1)
}

// ============================================================
// 三 · 地图接口
// ============================================================

// api_scada_map_list 分页查地图
func api_scada_map_list(ctx *gin.Context) {
	var req mapListRequest
	if !scadaBind(ctx, &req) {
		return
	}
	list, total, err := mysql.Map_Scene_List(ctx.Request.Context(), mysql.Map_List_Filter{
		Keyword: req.Keyword, ProjectName: req.ProjectName, Status: req.Status,
		Page: req.Page, PageSize: req.PageSize,
	})
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	ctx.Set("Response", []any{200, "ok", scadaPage{List: list, Total: total}})
}

// api_scada_map_get 取地图配置。preview=false 时只认已发布：运行页拿不到草稿。
func api_scada_map_get(ctx *gin.Context) {
	var req mapGetRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.Id == 0 && strings.TrimSpace(req.MapCode) == "" {
		scadaBadReq(ctx, "地图 id 与 mapCode 至少给一个")
		return
	}
	scene, found, err := mysql.Map_Scene_Get(ctx.Request.Context(), req.Id, req.MapCode)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	if !found {
		scadaNotFound(ctx, "地图 %s 不存在", mapRefText(req.Id, req.MapCode))
		return
	}
	if !req.Preview && scene.Status != mysql.Map_Status_Published {
		scadaNotFound(ctx, "地图 %s 未发布或已下线", scene.MapCode)
		return
	}
	ctx.Set("Response", []any{200, "ok", scene})
}

// api_scada_map_save 新建或保存地图；map_code 发布后不可改（先下线）
func api_scada_map_save(ctx *gin.Context) {
	var req mapSaveRequest
	if !scadaBind(ctx, &req) {
		return
	}
	name, err := scadaText("地图名称", req.MapName, Scada_Name_Max, true)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	projectName, err := scadaText("所属项目", req.ProjectName, Scada_Name_Max, false)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	remark, err := scadaText("备注", req.Remark, Scada_Desc_Max, false)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	thumbnail, err := scadaText("缩略图地址", req.ThumbnailUrl, 1024, false)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}

	// 修改：先确认存在；已发布地图禁改编码（编码是前端路由与覆盖物 registry 的 key）
	var cur *mysql.Map_Scene_type
	if req.Id != nil && *req.Id > 0 {
		row, found, err := mysql.Map_Scene_Get(ctx.Request.Context(), *req.Id, "")
		if err != nil {
			ctx.Set("Response", []any{StatusMysql, err.Error()})
			return
		}
		if !found {
			scadaNotFound(ctx, "地图 %d 不存在", *req.Id)
			return
		}
		cur = &row
	}

	mapCode := strings.TrimSpace(req.MapCode)
	if cur != nil {
		if mapCode == "" {
			mapCode = cur.MapCode
		}
		if mapCode != cur.MapCode && cur.Status == mysql.Map_Status_Published {
			ctx.Set("Response", []any{409, fmt.Sprintf("地图已发布，地图编码 %s 不可修改，请先下线", cur.MapCode)})
			return
		}
	}
	if mapCode, err = scadaCheckKey("地图编码", mapCode); err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}

	projection := strings.TrimSpace(req.Projection)
	if projection == "" {
		projection = "EPSG:900913"
	}
	if projection != "EPSG:900913" && projection != "EPSG:4326" {
		scadaBadReq(ctx, "投影只支持 EPSG:900913 / EPSG:4326，收到 %q", req.Projection)
		return
	}
	if base := strings.TrimSpace(req.BaseMapType); base != "" && !mapBaseTypes[base] {
		scadaBadReq(ctx, "底图类型不合法：%q", req.BaseMapType)
		return
	}
	if !mapStyles[strings.TrimSpace(req.MapStyle)] {
		scadaBadReq(ctx, "地图样式只支持 black / indigo / 空，收到 %q", req.MapStyle)
		return
	}

	// 缺省值 + 用库里的值兜底，前端只改一项时不会把其它配置清掉
	minZoom, maxZoom, initZoom := 4, 18, 12
	center := mysql.Map_LngLat_type{Lng: 118.796, Lat: 32.058}
	var maxBounds *mysql.Map_Bounds_type
	baseMapType := "TMAP_NORMAL_MAP"
	mapStyle := ""
	configRaw := ""
	if cur != nil {
		minZoom, maxZoom, initZoom = cur.MinZoom, cur.MaxZoom, cur.InitZoom
		center = cur.Center
		maxBounds = cur.MaxBounds
		baseMapType, mapStyle = cur.BaseMapType, cur.MapStyle
		if len(cur.Config) > 0 {
			configRaw = string(cur.Config)
		}
	}
	if req.MinZoom != nil {
		minZoom = *req.MinZoom
	}
	if req.MaxZoom != nil {
		maxZoom = *req.MaxZoom
	}
	if req.InitZoom != nil {
		initZoom = *req.InitZoom
	}
	if req.Center != nil {
		center = *req.Center
	}
	if base := strings.TrimSpace(req.BaseMapType); base != "" {
		baseMapType = base
	}
	// 编辑器保存全量配置：空串就是「回到默认样式」，直接覆盖
	mapStyle = strings.TrimSpace(req.MapStyle)
	if minZoom < 1 || maxZoom > 22 || minZoom > maxZoom || initZoom < minZoom || initZoom > maxZoom {
		scadaBadReq(ctx, "缩放级别不合法：min=%d init=%d max=%d（要求 1≤min≤init≤max≤22）",
			minZoom, initZoom, maxZoom)
		return
	}
	if center.Lng < -180 || center.Lng > 180 || center.Lat < -90 || center.Lat > 90 {
		scadaBadReq(ctx, "中心点超出范围：lng=%.6f lat=%.6f", center.Lng, center.Lat)
		return
	}

	// maxBounds：缺省沿用，null 清空，对象/数组覆盖
	if len(req.MaxBounds) > 0 {
		if s := strings.TrimSpace(string(req.MaxBounds)); s == "null" {
			maxBounds = nil
		} else {
			b, ok := mapParseBounds(req.MaxBounds)
			if !ok {
				scadaBadReq(ctx, "maxBounds 必须是 {west,south,east,north} 或 [[w,s],[e,n]]")
				return
			}
			if b.West >= b.East || b.South >= b.North {
				scadaBadReq(ctx, "maxBounds 必需 west<east 且 south<north")
				return
			}
			if b.West < -180 || b.East > 180 || b.South < -90 || b.North > 90 {
				scadaBadReq(ctx, "maxBounds 超出经纬度范围")
				return
			}
			maxBounds = &b
		}
	}

	// config：缺省沿用，null 清空，对象覆盖
	if len(req.Config) > 0 {
		s := strings.TrimSpace(string(req.Config))
		if s == "null" {
			configRaw = ""
		} else if !json.Valid([]byte(s)) {
			scadaBadReq(ctx, "地图扩展配置 config 不是合法 JSON")
			return
		} else {
			configRaw = s
		}
	}

	w := mysql.Map_SceneSave_w{
		MapCode: mapCode, MapName: name, ProjectName: projectName,
		Projection: projection, MinZoom: minZoom, MaxZoom: maxZoom, InitZoom: initZoom,
		CenterLng: center.Lng, CenterLat: center.Lat, MaxBounds: maxBounds,
		BaseMapType: baseMapType, MapStyle: mapStyle, ConfigJson: configRaw,
		ThumbnailUrl: thumbnail, Remark: remark,
	}
	if cur != nil {
		w.Id = cur.Id
		w.Tk = cur.Tk // 单图覆盖密钥编辑器不暴露，原样保留
	}

	id, created, err := mysql.Map_Scene_Save(ctx.Request.Context(), w)
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	action := mysql.Log_Operate_Update
	if created {
		action = mysql.Log_Operate_Add
	}
	logOperate(ctx, mysql.Log_Type_Scada, action, gin.H{
		"action": "scada_map_save", "id": id, "mapCode": mapCode, "mapName": name, "created": created,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"id": id, "mapCode": mapCode, "created": created}})
}

// api_scada_map_del 批量删地图（已发布须先下线；覆盖物一并软删）
func api_scada_map_del(ctx *gin.Context) {
	var req scadaIdsRequest
	if !scadaBind(ctx, &req) {
		return
	}
	ids, err := scadaIds("待删除地图", req.Ids)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	deleted, err := mysql.Map_Scene_Del(ctx.Request.Context(), ids)
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Del, gin.H{
		"action": "scada_map_del", "ids": ids, "count": deleted,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"deleted": deleted}})
}

// api_scada_map_publish 发布：先按当前覆盖物重算校验，有 error 即 409（不落状态）
func api_scada_map_publish(ctx *gin.Context) {
	var req mapIdRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.MapId == 0 {
		scadaBadReq(ctx, "地图不能为空")
		return
	}
	scene, found, err := mysql.Map_Scene_Get(ctx.Request.Context(), req.MapId, "")
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	if !found {
		scadaNotFound(ctx, "地图 %d 不存在", req.MapId)
		return
	}

	overlays, truncated, err := mysql.Map_Overlay_List_All(ctx.Request.Context(), scene.Id, mysql.Map_Overlay_All_Max)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	if truncated {
		ctx.Set("Response", []any{409, fmt.Sprintf("覆盖物超过单图上限 %d，请先裁剪再发布", mysql.Map_Overlay_All_Max)})
		return
	}
	if len(overlays) == 0 {
		ctx.Set("Response", []any{409, "发布前校验未通过：地图里至少需要一个覆盖物"})
		return
	}
	res := &mapCheckResult{Errors: make([]scadaCheckIssue, 0), Warnings: make([]scadaCheckIssue, 0)}
	for i := range overlays {
		mapCheckOverlayRepo(res, &overlays[i], i)
	}
	if len(res.Errors) > 0 {
		ctx.Set("Response", []any{409, "发布前校验未通过：" + mapFirstError(res)})
		return
	}

	ok, err := mysql.Map_Scene_Publish(ctx.Request.Context(), scene.Id)
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	if !ok {
		scadaNotFound(ctx, "地图 %d 不存在", scene.Id)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Update, gin.H{
		"action": "scada_map_publish", "id": scene.Id, "mapCode": scene.MapCode,
		"overlays": len(overlays), "warnings": len(res.Warnings),
	})
	ctx.Set("Response", []any{200, "ok", gin.H{
		"id": scene.Id, "status": mysql.Map_Status_Published, "check": res,
	}})
}

// api_scada_map_offline 下线：运行页不再可见，可继续编辑后重新发布
func api_scada_map_offline(ctx *gin.Context) {
	var req mapIdRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.MapId == 0 {
		scadaBadReq(ctx, "地图不能为空")
		return
	}
	ok, err := mysql.Map_Scene_Offline(ctx.Request.Context(), req.MapId)
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	if !ok {
		scadaNotFound(ctx, "地图 %d 不存在", req.MapId)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Update, gin.H{
		"action": "scada_map_offline", "id": req.MapId,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"id": req.MapId, "status": mysql.Map_Status_Offline}})
}

// api_scada_map_published 运行页下拉：只返回已发布地图
func api_scada_map_published(ctx *gin.Context) {
	var req mapListRequest
	if !scadaBind(ctx, &req) {
		return
	}
	list, err := mysql.Map_Scene_Published(ctx.Request.Context(), req.Keyword)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	ctx.Set("Response", []any{200, "ok", list})
}

// api_scada_map_token 下发天地图浏览器 tk（唯一出口，不记日志）。
// tk 是明文交给浏览器的，安全边界靠天地图控制台的域名白名单，不是靠后端保密。
func api_scada_map_token(ctx *gin.Context) {
	var req mapTokenRequest
	if !scadaBind(ctx, &req) {
		return
	}
	tk := ""
	if req.MapId > 0 || strings.TrimSpace(req.MapCode) != "" {
		scene, found, err := mysql.Map_Scene_Get(ctx.Request.Context(), req.MapId, req.MapCode)
		if err != nil {
			ctx.Set("Response", []any{StatusMysql, err.Error()})
			return
		}
		if !found {
			scadaNotFound(ctx, "地图 %s 不存在", mapRefText(req.MapId, req.MapCode))
			return
		}
		tk = strings.TrimSpace(scene.Tk) // 单图覆盖；空则回落全局
	}
	if tk == "" {
		tk = strings.TrimSpace(config.Config.TIANDITU.Tk)
	}

	cfg := config.Config.TIANDITU
	version := strings.TrimSpace(cfg.Version)
	if version == "" {
		version = "4.0"
	}
	resp := gin.H{
		"configured":      false,
		"tk":              "",
		"jsApiUrl":        "",
		"imageOverlayUrl": "",
		"version":         version,
	}
	if cfg.Enable && tk != "" {
		base := strings.TrimRight(strings.TrimSpace(cfg.ApiUrl), "?&")
		js := fmt.Sprintf("%s?v=%s&tk=%s", base, version, tk)
		resp["configured"] = true
		resp["tk"] = tk
		resp["jsApiUrl"] = js
		// ImageOverlay 是扩展类，需要额外脚本；没有它时前端禁用该类型并提示
		resp["imageOverlayUrl"] = js + "&type=imageoverlay"
	}
	ctx.Set("Response", []any{200, "ok", resp})
}

// mapRefText 404 文案：id 优先，其次编码
func mapRefText(id uint64, code string) string {
	if id > 0 {
		return strconv.FormatUint(id, 10)
	}
	return strings.TrimSpace(code)
}

// ============================================================
// 四 · 覆盖物接口
// ============================================================

// api_scada_map_overlays 视口查询：矩形相交，长线斜穿视口也能命中；超限返回 truncated
func api_scada_map_overlays(ctx *gin.Context) {
	var req mapViewportRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.MapId == 0 {
		scadaBadReq(ctx, "地图不能为空")
		return
	}
	if req.Zoom < 0 || req.Zoom > 22 {
		scadaBadReq(ctx, "缩放级别需在 0-22 之间，收到 %d", req.Zoom)
		return
	}
	if req.MinLng >= req.MaxLng || req.MinLat >= req.MaxLat {
		scadaBadReq(ctx, "视口范围不合法：min 必须小于 max")
		return
	}
	if req.MinLng < -180 || req.MaxLng > 180 || req.MinLat < -90 || req.MaxLat > 90 {
		scadaBadReq(ctx, "视口范围超出经纬度边界")
		return
	}
	if !req.Preview {
		scene, found, err := mysql.Map_Scene_Get(ctx.Request.Context(), req.MapId, "")
		if err != nil {
			ctx.Set("Response", []any{StatusMysql, err.Error()})
			return
		}
		if !found || scene.Status != mysql.Map_Status_Published {
			scadaNotFound(ctx, "地图 %d 未发布或已下线", req.MapId)
			return
		}
	}

	list, truncated, err := mysql.Map_Overlay_Viewport(ctx.Request.Context(), mysql.Map_Viewport_Filter{
		MapId: req.MapId, Zoom: req.Zoom,
		MinLng: req.MinLng, MinLat: req.MinLat, MaxLng: req.MaxLng, MaxLat: req.MaxLat,
		Limit: req.Limit,
	})
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	ctx.Set("Response", []any{200, "ok", gin.H{"list": list, "truncated": truncated}})
}

// api_scada_map_overlays_all 编辑器全量加载；超单图上限时提示先裁剪
func api_scada_map_overlays_all(ctx *gin.Context) {
	var req mapIdRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.MapId == 0 {
		scadaBadReq(ctx, "地图不能为空")
		return
	}
	if _, found, err := mysql.Map_Scene_Get(ctx.Request.Context(), req.MapId, ""); err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	} else if !found {
		scadaNotFound(ctx, "地图 %d 不存在", req.MapId)
		return
	}
	list, truncated, err := mysql.Map_Overlay_List_All(ctx.Request.Context(), req.MapId, mysql.Map_Overlay_All_Max)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	ctx.Set("Response", []any{200, "ok", gin.H{"list": list, "truncated": truncated}})
}

// api_scada_map_overlay_get 取单个覆盖物（编辑/预览定位用）
func api_scada_map_overlay_get(ctx *gin.Context) {
	var req mapOverlayIdRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.Id == 0 {
		scadaBadReq(ctx, "覆盖物不能为空")
		return
	}
	o, found, err := mysql.Map_Overlay_Get(ctx.Request.Context(), req.Id)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	if !found {
		scadaNotFound(ctx, "覆盖物 %d 不存在", req.Id)
		return
	}
	ctx.Set("Response", []any{200, "ok", o})
}

// api_scada_map_overlay_save 保存覆盖物（含绑定）。校验 error 只回显不阻断：草稿可存。
func api_scada_map_overlay_save(ctx *gin.Context) {
	var req mapOverlaySaveRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.MapId == 0 {
		scadaBadReq(ctx, "所属地图不能为空")
		return
	}
	if req.Overlay == nil {
		scadaBadReq(ctx, "覆盖物不能为空")
		return
	}
	ov := req.Overlay

	// 硬校验（无法落库的输入）：标识、类型、JSON 语法
	key, err := scadaCheckKey("覆盖物标识", ov.OverlayKey)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	ovType := strings.TrimSpace(ov.OverlayType)
	if !mysql.Map_Overlay_Type_Valid(ovType) {
		scadaBadReq(ctx, "覆盖物类型必须是 %s，收到 %q",
			strings.Join(mysql.Map_Overlay_Types, " / "), ov.OverlayType)
		return
	}
	name, err := scadaText("覆盖物名称", ov.OverlayName, Scada_Name_Max, false)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	group, err := scadaText("分组", ov.GroupName, Scada_Key_Max, false)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	remark, err := scadaText("备注", ov.Remark, Scada_Desc_Max, false)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	if s := strings.TrimSpace(string(ov.Geom)); s == "" || s == "null" || !json.Valid([]byte(s)) {
		scadaBadReq(ctx, "几何 geom 不能为空且必须是合法 JSON")
		return
	}
	for label, raw := range map[string]json.RawMessage{
		"options": ov.Options, "icon": ov.Icon, "style": ov.Style,
		"events": ov.Events, "infoWindow": ov.InfoWindow, "bindings": ov.Bindings,
	} {
		if s := strings.TrimSpace(string(raw)); s != "" && s != "null" && !json.Valid([]byte(s)) {
			scadaBadReq(ctx, "%s 不是合法 JSON", label)
			return
		}
	}
	if _, err := mapParseBindings(ov.Bindings); err != nil {
		scadaBadReq(ctx, "绑定 bindings 解析失败：%v", err)
		return
	}
	dZoom, minZoom, maxZoom := mapZoomDefaults(ov)
	if dZoom < 0 || dZoom > 22 || minZoom < 0 || minZoom > 22 || maxZoom < 0 || maxZoom > 22 {
		scadaBadReq(ctx, "缩放门槛需在 0-22 之间：display=%d min=%d max=%d", dZoom, minZoom, maxZoom)
		return
	}
	if minZoom > maxZoom {
		scadaBadReq(ctx, "最小可见缩放不能大于最大可见缩放（%d > %d）", minZoom, maxZoom)
		return
	}
	sortOrder := 0
	if ov.SortOrder != nil {
		sortOrder = *ov.SortOrder
	}
	visible := true
	if ov.Visible != nil {
		visible = *ov.Visible
	}

	res := newMapCheckResult()
	mapCheckOverlayRequest(res, ov, 0)

	w := mysql.Map_OverlaySave_w{
		OverlayKey: key, OverlayType: ovType, OverlayName: name, GroupName: group,
		DisplayZoom: dZoom, MinZoom: minZoom, MaxZoom: maxZoom,
		GeomJson:       mapJSONText(ov.Geom),
		OptionsJson:    mapJSONText(ov.Options),
		IconJson:       mapJSONText(ov.Icon),
		StyleJson:      mapJSONText(ov.Style),
		EventsJson:     mapJSONText(ov.Events),
		InfoWindowJson: mapJSONText(ov.InfoWindow),
		BindingsJson:   mapJSONText(ov.Bindings),
		SortOrder:      sortOrder, Visible: visible, Remark: remark,
	}
	if ov.Id != nil {
		w.Id = *ov.Id
	}
	id, err := mysql.Map_Overlay_Save(ctx.Request.Context(), req.MapId, w)
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Update, gin.H{
		"action": "scada_map_overlay_save", "mapId": req.MapId, "id": id, "overlayKey": key,
		"overlayType": ovType, "bindings": res.Bindings,
		"errors": len(res.Errors), "warnings": len(res.Warnings),
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"id": id, "overlayKey": key, "check": res}})
}

// api_scada_map_overlay_del 批量删覆盖物（限定在 mapId 下）
func api_scada_map_overlay_del(ctx *gin.Context) {
	var req struct {
		MapId uint64   `json:"mapId"`
		Ids   []uint64 `json:"ids"`
	}
	if !scadaBind(ctx, &req) {
		return
	}
	if req.MapId == 0 {
		scadaBadReq(ctx, "所属地图不能为空")
		return
	}
	ids, err := scadaIds("待删除覆盖物", req.Ids)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	deleted, err := mysql.Map_Overlay_Del(ctx.Request.Context(), req.MapId, ids)
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Del, gin.H{
		"action": "scada_map_overlay_del", "mapId": req.MapId, "ids": ids, "count": deleted,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"deleted": deleted}})
}

// api_scada_map_overlay_validate 校验覆盖物：可用编辑器当前草稿（overlay/overlays），
// 也可按 mapId 从库里重算（发布前自检）。
func api_scada_map_overlay_validate(ctx *gin.Context) {
	var req mapOverlayValidateRequest
	if !scadaBind(ctx, &req) {
		return
	}
	res := newMapCheckResult()
	switch {
	case req.Overlay != nil:
		mapCheckOverlayRequest(res, req.Overlay, 0)
	case len(req.Overlays) > 0:
		for i := range req.Overlays {
			mapCheckOverlayRequest(res, &req.Overlays[i], i)
		}
	case req.MapId > 0:
		if _, found, err := mysql.Map_Scene_Get(ctx.Request.Context(), req.MapId, ""); err != nil {
			ctx.Set("Response", []any{StatusMysql, err.Error()})
			return
		} else if !found {
			scadaNotFound(ctx, "地图 %d 不存在", req.MapId)
			return
		}
		overlays, _, err := mysql.Map_Overlay_List_All(ctx.Request.Context(), req.MapId, mysql.Map_Overlay_All_Max)
		if err != nil {
			ctx.Set("Response", []any{StatusMysql, err.Error()})
			return
		}
		for i := range overlays {
			mapCheckOverlayRepo(res, &overlays[i], i)
		}
	default:
		scadaBadReq(ctx, "overlay / overlays / mapId 至少给一个")
		return
	}
	ctx.Set("Response", []any{200, "ok", res})
}

// api_scada_map_overlay_search 按 TAG 反查覆盖物（运维排查用，一期只备接口）
func api_scada_map_overlay_search(ctx *gin.Context) {
	var req mapOverlaySearchRequest
	if !scadaBind(ctx, &req) {
		return
	}
	tag := strings.TrimSpace(req.Tag)
	if tag == "" {
		scadaBadReq(ctx, "TAG 不能为空")
		return
	}
	list, err := mysql.Map_Overlay_Search(ctx.Request.Context(), tag, req.Limit)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	ctx.Set("Response", []any{200, "ok", gin.H{"list": list, "total": len(list)}})
}

// ============================================================
// 五 · 校验
// ============================================================

func newMapCheckResult() *mapCheckResult {
	return &mapCheckResult{Errors: make([]scadaCheckIssue, 0), Warnings: make([]scadaCheckIssue, 0)}
}

// mapZoomDefaults 取三个缩放门槛的缺省值（display=0 / min=0 / max=22）
func mapZoomDefaults(ov *mapOverlayRequest) (display, min, max int) {
	display, min, max = 0, 0, 22
	if ov.DisplayZoom != nil {
		display = *ov.DisplayZoom
	}
	if ov.MinZoom != nil {
		min = *ov.MinZoom
	}
	if ov.MaxZoom != nil {
		max = *ov.MaxZoom
	}
	return display, min, max
}

// mapCheckOverlayRepo 把库里的行还原成入参结构后复用同一套校验
func mapCheckOverlayRepo(res *mapCheckResult, o *mysql.Map_Overlay_type, index int) {
	mapCheckOverlayRequest(res, &mapOverlayRequest{
		Id: &o.Id, OverlayKey: o.OverlayKey, OverlayType: o.OverlayType,
		OverlayName: o.OverlayName, GroupName: o.GroupName,
		DisplayZoom: &o.DisplayZoom, MinZoom: &o.MinZoom, MaxZoom: &o.MaxZoom,
		Geom: o.Geom, Options: o.Options, Icon: o.Icon, Style: o.Style,
		Events: o.Events, InfoWindow: o.InfoWindow, Bindings: o.Bindings,
		SortOrder: &o.SortOrder, Visible: &o.Visible, Remark: o.Remark,
	}, index)
}

// mapCheckOverlayRequest 单个覆盖物的字段级校验：几何结构、缩放门槛、绑定白名单与值类型。
func mapCheckOverlayRequest(res *mapCheckResult, ov *mapOverlayRequest, index int) {
	field := fmt.Sprintf("overlay[%d]", index)
	res.Overlays++
	ovType := strings.TrimSpace(ov.OverlayType)
	if !mysql.Map_Overlay_Type_Valid(ovType) {
		res.add("error", field, index, "覆盖物类型 %q 不合法", ov.OverlayType)
		return
	}
	if strings.TrimSpace(ov.OverlayKey) == "" {
		res.add("error", field, index, "覆盖物标识不能为空")
	}

	display, minZoom, maxZoom := mapZoomDefaults(ov)
	if display < 0 || display > 22 || minZoom < 0 || minZoom > 22 || maxZoom < 0 || maxZoom > 22 {
		res.add("error", field, index, "缩放门槛需在 0-22 之间：display=%d min=%d max=%d", display, minZoom, maxZoom)
	} else {
		if minZoom > maxZoom {
			res.add("error", field, index, "最小可见缩放 %d 大于最大可见缩放 %d", minZoom, maxZoom)
		}
		if display > maxZoom {
			res.add("warn", field, index, "显示门槛 %d 高于最大可见缩放 %d，该覆盖物将永远不会显示", display, maxZoom)
		}
	}

	bbox, isPoint, ok := mapCheckGeom(res, ovType, ov.Geom, field, index)
	if ok && !isPoint && (bbox[2]-bbox[0] <= 0 || bbox[3]-bbox[1] <= 0) {
		res.add("warn", field, index, "包围盒面积为 0，视口查询可能漏掉该覆盖物")
	}

	// Marker 图标参数：缺 iconSize/iconAnchor 时天地图会用默认值，画面可能与编辑器不一致
	if ovType == mysql.Map_Overlay_Type_Marker {
		var icon struct {
			IconSize   []float64 `json:"iconSize"`
			IconAnchor []float64 `json:"iconAnchor"`
		}
		iconOk := false
		if s := strings.TrimSpace(string(ov.Icon)); s != "" && s != "null" && json.Unmarshal(ov.Icon, &icon) == nil {
			iconOk = true
		}
		if !iconOk || len(icon.IconSize) < 2 {
			res.add("warn", field, index, "Marker 缺少 iconSize，图标尺寸可能与预期不一致")
		}
		if !iconOk || len(icon.IconAnchor) < 2 {
			res.add("warn", field, index, "Marker 缺少 iconAnchor，图标锚点可能与预期不一致")
		}
	}

	binds, err := mapParseBindings(ov.Bindings)
	if err != nil {
		res.add("error", field, index, "绑定 bindings 不是合法数组：%v", err)
		return
	}

	// Image 图元：静态没选图也没绑定 imageUrl 时，运行期只剩默认占位图标
	if ovType == mysql.Map_Overlay_Type_Image {
		var opt struct {
			ImageUrl string `json:"imageUrl"`
		}
		_ = json.Unmarshal(ov.Options, &opt)
		hasImageBind := false
		for i := range binds {
			if strings.TrimSpace(binds[i].Prop) == "imageUrl" {
				hasImageBind = true
				break
			}
		}
		if strings.TrimSpace(opt.ImageUrl) == "" && !hasImageBind {
			res.add("warn", field, index, "图片图元还没有选择图片（也未绑定 imageUrl），运行期只会显示默认占位图标")
		}
	}

	if len(binds) == 0 {
		res.add("warn", field, index, "还没有配置数据绑定，运行期只会显示静态样式")
		return
	}
	props := mapOverlayProps[ovType]
	tags := make(map[string]bool, len(binds))
	for i := range binds {
		mapCheckBinding(res, props, field, i, &binds[i])
		if t := strings.TrimSpace(binds[i].Tag); t != "" {
			tags[scadaTagBare(t)] = true
		}
		res.Bindings++
	}
	res.Tags += len(tags)
}

// mapBindEntry 覆盖物绑定的服务端视图（与前端 map/types.ts 的 MapBinding 对齐）
type mapBindEntry struct {
	Prop       string          `json:"prop"`
	TargetType string          `json:"targetType"`
	Tag        string          `json:"tag"`
	Calc       string          `json:"calc"`
	Conditions []scadaBindCond `json:"conditions"`
	Default    json.RawMessage `json:"default"`
	Invalid    json.RawMessage `json:"invalid"`
	Format     json.RawMessage `json:"format"`
	Enabled    *bool           `json:"enabled"`
	Priority   int             `json:"priority"`
	Remark     string          `json:"remark"`
}

// mapParseBindings 解析 bindings_json；空/null 视为没有绑定
func mapParseBindings(raw json.RawMessage) ([]mapBindEntry, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil, nil
	}
	var arr []mapBindEntry
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, err
	}
	return arr, nil
}

// mapCheckBinding 单条绑定：属性白名单（类型 → prop → targetType）、算子、值范围。
func mapCheckBinding(res *mapCheckResult, props map[string]string, field string, i int, b *mapBindEntry) {
	bf := fmt.Sprintf("%s.bindings[%d]", field, i)
	prop := strings.TrimSpace(b.Prop)
	if prop == "" {
		res.add("error", bf, i, "prop 不能为空")
		return
	}
	want, ok := props[prop]
	if !ok {
		res.add("error", bf, i, "属性 %s 不支持绑定（可用：%s）", prop, mapPropsText(props))
		return
	}
	target := strings.TrimSpace(b.TargetType)
	if target == "" {
		target = want // 前端可省略，缺省按白名单推导
	}
	if !mapTargetTypes[target] {
		res.add("error", bf, i, "目标类型 %q 不合法", b.TargetType)
		return
	}
	if target != want {
		res.add("error", bf, i, "属性 %s 需要目标类型 %s，收到 %s", prop, want, target)
		return
	}
	if b.Enabled != nil && !*b.Enabled {
		return // 已停用的绑定不参与校验
	}
	if strings.TrimSpace(b.Tag) == "" {
		res.add("warn", bf, i, "未绑定点位，只会输出静态默认值")
	}
	if len(b.Default) == 0 {
		res.add("warn", bf, i, "缺少兜底默认值 default")
	}

	for ci, c := range b.Conditions {
		cf := fmt.Sprintf("%s.conditions[%d]", bf, ci)
		op := strings.TrimSpace(c.Op)
		if !scadaConditionOps[op] {
			res.add("error", cf, i, "算子 %q 不支持", c.Op)
			continue
		}
		if len(c.Result) == 0 {
			res.add("error", cf, i, "缺少命中值 result")
		} else {
			mapCheckScalar(res, cf, i, prop, target, c.Result)
		}
		if op == "regex" {
			if _, err := regexp.Compile(scadaScalar(c.Val)); err != nil {
				res.add("error", cf, i, "正则表达式不合法：%v", err)
			}
		}
	}
	mapCheckScalar(res, bf+".default", i, prop, target, b.Default)
	mapCheckScalar(res, bf+".invalid", i, prop, target, b.Invalid)
}

// mapPropsText 把白名单压成提示文案（稳定顺序由 mapOverlayProps 的手写顺序决定不了，排序后输出）
func mapPropsText(props map[string]string) string {
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, "/")
}

// mapCheckScalar 目标值类型检查：数值范围、线型枚举、经纬度/点/坐标数组/bounds 结构。
// 这些错误在保存时只回显，发布时阻断——与 2D 的 save/publish 分级一致。
func mapCheckScalar(res *mapCheckResult, field string, index int, prop, target string, raw json.RawMessage) {
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return
	}
	switch target {
	case "number":
		v, ok := mapNumberValue(raw)
		if !ok {
			res.add("error", field, index, "%s 的目标值必须是数字", prop)
			return
		}
		switch prop {
		case "opacity", "fillOpacity":
			if v < 0 || v > 1 {
				res.add("error", field, index, "%s 需在 0-1 之间，收到 %v", prop, v)
			}
		case "weight":
			if v < 1 {
				res.add("error", field, index, "weight 不能小于 1，收到 %v", v)
			}
		}
	case "enum":
		if prop == "lineStyle" {
			if s := scadaScalar(raw); s != "solid" && s != "dashed" {
				res.add("error", field, index, "lineStyle 只支持 solid / dashed，收到 %q", s)
			}
		}
	case "lnglat":
		if lng, lat, ok := mapPointValue(raw); !ok {
			res.add("error", field, index, "%s 的坐标必须是 [经度,纬度] 或 {lng,lat}", prop)
		} else if lng < -180 || lng > 180 || lat < -90 || lat > 90 {
			res.add("error", field, index, "%s 坐标超出范围：lng=%.6f lat=%.6f", prop, lng, lat)
		}
	case "array":
		pts, ok := mapPointsValue(raw)
		if !ok || len(pts) == 0 {
			res.add("error", field, index, "%s 的目标值必须是 [[经度,纬度],...] 且至少一个点", prop)
			return
		}
		for _, p := range pts {
			if p[0] < -180 || p[0] > 180 || p[1] < -90 || p[1] > 90 {
				res.add("error", field, index, "%s 含超出范围的坐标：lng=%.6f lat=%.6f", prop, p[0], p[1])
				break
			}
		}
	case "bounds":
		b, ok := mapParseBounds(raw)
		if !ok {
			res.add("error", field, index, "%s 必须是 {west,south,east,north} 或 [[w,s],[e,n]]", prop)
		} else if b.West >= b.East || b.South >= b.North {
			res.add("error", field, index, "%s 需 west<east 且 south<north", prop)
		}
	}
}

// mapCheckGeom 几何结构校验，返回包围盒（[west,east,south,north]）与是否点类。
// 结构合法但坐标越界也记 error；返回 ok=false 时包围盒不可用。
func mapCheckGeom(res *mapCheckResult, ovType string, raw json.RawMessage, field string, index int) (bbox [4]float64, isPoint bool, ok bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		res.add("error", field, index, "几何 geom 不能为空")
		return bbox, false, false
	}
	if !json.Valid([]byte(s)) {
		res.add("error", field, index, "几何 geom 不是合法 JSON")
		return bbox, false, false
	}

	switch ovType {
	case mysql.Map_Overlay_Type_Marker, mysql.Map_Overlay_Type_Label, mysql.Map_Overlay_Type_Image:
		lng, lat, good := mapPointValue(raw)
		if !good {
			res.add("error", field, index, "点坐标必须是 [经度,纬度] 或 {lng,lat}")
			return bbox, true, false
		}
		if lng < -180 || lng > 180 || lat < -90 || lat > 90 {
			res.add("error", field, index, "坐标超出范围：lng=%.6f lat=%.6f", lng, lat)
			return bbox, true, false
		}
		return [4]float64{lng, lng, lat, lat}, true, true

	case mysql.Map_Overlay_Type_Polyline, mysql.Map_Overlay_Type_Polygon:
		pts, good := mapPointsValue(raw)
		if !good || len(pts) == 0 {
			res.add("error", field, index, "线/面几何必须是 [[经度,纬度],...]")
			return bbox, false, false
		}
		if ovType == mysql.Map_Overlay_Type_Polyline && len(pts) < 2 {
			res.add("error", field, index, "折线至少需要 2 个点")
		}
		if ovType == mysql.Map_Overlay_Type_Polygon && len(pts) < 3 {
			res.add("error", field, index, "多边形至少需要 3 个点")
		}
		bbox = [4]float64{pts[0][0], pts[0][0], pts[0][1], pts[0][1]}
		bad := ""
		for _, p := range pts {
			if p[0] < -180 || p[0] > 180 || p[1] < -90 || p[1] > 90 {
				bad = fmt.Sprintf("坐标超出范围：lng=%.6f lat=%.6f", p[0], p[1])
				continue
			}
			if p[0] < bbox[0] {
				bbox[0] = p[0]
			}
			if p[0] > bbox[1] {
				bbox[1] = p[0]
			}
			if p[1] < bbox[2] {
				bbox[2] = p[1]
			}
			if p[1] > bbox[3] {
				bbox[3] = p[1]
			}
		}
		if bad != "" {
			res.add("error", field, index, "%s", bad)
		}
		return bbox, false, true

	case mysql.Map_Overlay_Type_Circle:
		var g struct {
			Center json.RawMessage `json:"center"`
			Radius float64         `json:"radius"`
		}
		if err := json.Unmarshal(raw, &g); err != nil {
			res.add("error", field, index, "圆几何必须是 {center:[经度,纬度], radius:米}")
			return bbox, false, false
		}
		lng, lat, good := mapPointValue(g.Center)
		if !good {
			res.add("error", field, index, "圆心坐标必须是 [经度,纬度] 或 {lng,lat}")
			return bbox, false, false
		}
		if lng < -180 || lng > 180 || lat < -90 || lat > 90 {
			res.add("error", field, index, "圆心超出范围：lng=%.6f lat=%.6f", lng, lat)
		}
		if g.Radius <= 0 {
			res.add("error", field, index, "半径 radius 必须大于 0")
			return bbox, false, false
		}
		dLat := g.Radius / 111320
		cos := math.Cos(lat * math.Pi / 180)
		if cos < 1e-6 {
			cos = 1e-6
		}
		dLng := g.Radius / (111320 * cos)
		return [4]float64{lng - dLng, lng + dLng, lat - dLat, lat + dLat}, false, true

	case mysql.Map_Overlay_Type_ImageOverlay:
		var g struct {
			Bounds json.RawMessage `json:"bounds"`
		}
		if err := json.Unmarshal(raw, &g); err != nil {
			res.add("error", field, index, "图片覆盖几何必须是 {bounds:[[w,s],[e,n]]}")
			return bbox, false, false
		}
		b, good := mapParseBounds(g.Bounds)
		if !good {
			res.add("error", field, index, "bounds 必须是 {west,south,east,north} 或 [[w,s],[e,n]]")
			return bbox, false, false
		}
		if b.West >= b.East || b.South >= b.North {
			res.add("error", field, index, "bounds 需 west<east 且 south<north")
		}
		if b.West < -180 || b.East > 180 || b.South < -90 || b.North > 90 {
			res.add("error", field, index, "bounds 超出经纬度范围")
		}
		return [4]float64{b.West, b.East, b.South, b.North}, false, true
	}
	res.add("error", field, index, "未知覆盖物类型 %q", ovType)
	return bbox, false, false
}

// mapPointValue 解析 [lng,lat] 或 {lng,lat}
func mapPointValue(raw json.RawMessage) (lng, lat float64, ok bool) {
	var arr []float64
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) >= 2 {
		return arr[0], arr[1], true
	}
	var obj struct {
		Lng float64 `json:"lng"`
		Lat float64 `json:"lat"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return obj.Lng, obj.Lat, true
	}
	return 0, 0, false
}

// mapPointsValue 解析 [[lng,lat],...]
func mapPointsValue(raw json.RawMessage) ([][2]float64, bool) {
	var arr [][]float64
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, false
	}
	out := make([][2]float64, 0, len(arr))
	for _, p := range arr {
		if len(p) < 2 {
			return nil, false
		}
		out = append(out, [2]float64{p[0], p[1]})
	}
	return out, true
}

// mapParseBounds 解析并归一化矩形：{west,south,east,north} 或 [[w,s],[e,n]]
func mapParseBounds(raw json.RawMessage) (b mysql.Map_Bounds_type, ok bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || !json.Valid([]byte(s)) {
		return b, false
	}
	var arr [][]float64
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) >= 2 && len(arr[0]) >= 2 && len(arr[1]) >= 2 {
		b = mysql.Map_Bounds_type{West: arr[0][0], South: arr[0][1], East: arr[1][0], North: arr[1][1]}
	} else {
		var obj struct {
			West  float64 `json:"west"`
			South float64 `json:"south"`
			East  float64 `json:"east"`
			North float64 `json:"north"`
		}
		if err := json.Unmarshal(raw, &obj); err != nil {
			return b, false
		}
		b = mysql.Map_Bounds_type{West: obj.West, South: obj.South, East: obj.East, North: obj.North}
	}
	if b.West > b.East {
		b.West, b.East = b.East, b.West
	}
	if b.South > b.North {
		b.South, b.North = b.North, b.South
	}
	return b, true
}

// mapNumberValue 数字或数字字符串 → float64
func mapNumberValue(raw json.RawMessage) (float64, bool) {
	var n float64
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			return v, true
		}
	}
	return 0, false
}

// mapJSONText JSON 原文 → 落库字符串；空 / null 落 NULL（NULLIF）
func mapJSONText(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	return s
}

// ============================================================
// 六 · 路由注册
// ============================================================

// scada_map_api_register 注册天地图组态路由（挂载在 /api/v1.0/config/scada 下）。
// 主题即路径：15 个接口与 t_permission 的 scada:map:* 一一对应，新增接口须同步权限 SQL。
func scada_map_api_register(g *gin.RouterGroup) {
	g.POST("/map/list", api_scada_map_list)
	g.POST("/map/get", api_scada_map_get)
	g.POST("/map/save", api_scada_map_save)
	g.POST("/map/del", api_scada_map_del)
	g.POST("/map/publish", api_scada_map_publish)
	g.POST("/map/offline", api_scada_map_offline)
	g.POST("/map/published", api_scada_map_published)
	g.POST("/map/token", api_scada_map_token)
	g.POST("/map/overlays", api_scada_map_overlays)
	g.POST("/map/overlays/all", api_scada_map_overlays_all)
	g.POST("/map/overlay/get", api_scada_map_overlay_get)
	g.POST("/map/overlay/save", api_scada_map_overlay_save)
	g.POST("/map/overlay/del", api_scada_map_overlay_del)
	g.POST("/map/overlay/validate", api_scada_map_overlay_validate)
	g.POST("/map/overlay/search", api_scada_map_overlay_search)
}
