/*
* 日期: 2026.12.06
* 作者: 范范zwf
* 作用: 天地图组态（map_scene / map_overlay）数据访问层。
*
*       设计依据《天地图组态平台设计文档》第 2 / 5 / 6 章：
*         · map_scene 一条记录就是一张可独立运行的地图，与 project / scene 解耦；
*         · map_overlay 一个覆盖物一行，绑定规则整段存 bindings_json（不落派生表）；
*         · bbox / lng / lat / tag_list / binding_count / overlay_count 全部是派生列，
*           由本文件在保存与删除时重算，前端传了也覆盖——否则改了几何忘改 bbox，
*           视口加载会漏元素。
*
*       本文件只管 MySQL 与派生计算，不碰 HTTP；参数清洗与业务校验在 handler 层。
 */
package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// ============================================================
// 常量
// ============================================================

// 地图状态（map_scene.status）：与画面状态同名同义，但地图没有版本历史，
// 发布/下线只改 status 与 published_at。
const (
	Map_Status_Draft     = "draft"     // 草稿：从未发布或已下线后继续编辑
	Map_Status_Published = "published" // 已发布：运行页可见，禁改 map_code、禁删
	Map_Status_Offline   = "offline"   // 已下线：运行页不可见，可继续编辑
)

// 覆盖物类型：除 Image 外均与天地图类名严格同名，前端 overlay 工厂直接按名字查表。
// Image 是项目自建的点类图片图元（前端用 T.Marker + T.Icon 实现）。
const (
	Map_Overlay_Type_Marker       = "Marker"
	Map_Overlay_Type_Polyline     = "Polyline"
	Map_Overlay_Type_Polygon      = "Polygon"
	Map_Overlay_Type_Circle       = "Circle"
	Map_Overlay_Type_Label        = "Label"
	Map_Overlay_Type_Image        = "Image"
	Map_Overlay_Type_ImageOverlay = "ImageOverlay"
)

// Map_Overlay_Types 全部覆盖物类型（handler 白名单与提示文案共用）
var Map_Overlay_Types = []string{
	Map_Overlay_Type_Marker, Map_Overlay_Type_Polyline, Map_Overlay_Type_Polygon,
	Map_Overlay_Type_Circle, Map_Overlay_Type_Label, Map_Overlay_Type_Image,
	Map_Overlay_Type_ImageOverlay,
}

// Map_Overlay_Type_Valid 覆盖物类型是否合法
func Map_Overlay_Type_Valid(t string) bool {
	switch t {
	case Map_Overlay_Type_Marker, Map_Overlay_Type_Polyline, Map_Overlay_Type_Polygon,
		Map_Overlay_Type_Circle, Map_Overlay_Type_Label, Map_Overlay_Type_Image,
		Map_Overlay_Type_ImageOverlay:
		return true
	}
	return false
}

// 单次查询 / 批量删除上限。
//
//	视口按屏幕大小反推（矩形相交，不是点包含）；
//	全量按编辑器一次可载入的量，超出要求先裁剪（不做分页编辑、不做聚合）。
const (
	Map_Viewport_Max_Limit = 3000 // 视口单次最多下发
	Map_Overlay_All_Max    = 5000 // 单图覆盖物上限（编辑器全量加载）
	Map_Overlay_Max_Keys   = Scada_Del_Max_Keys
	Map_Overlay_Search_Max = 200 // TAG 反查单次上限
)

// ============================================================
// 类型定义（JSON 字段与前端 src/api/config.ts 一一对应）
// ============================================================

// Map_LngLat_type 经纬度点（与天地图 LngLat 的 lng/lat 顺序一致）
type Map_LngLat_type struct {
	Lng float64 `json:"lng"`
	Lat float64 `json:"lat"`
}

// Map_Bounds_type 矩形范围（maxBounds / ImageOverlay bounds）
type Map_Bounds_type struct {
	West  float64 `json:"west"`
	South float64 `json:"south"`
	East  float64 `json:"east"`
	North float64 `json:"north"`
}

// Map_Scene_type 地图配置：列表行与编辑器整图共用。
// Tk 是单图覆盖密钥，只供后端解析 token，任何响应都不带（json:"-"）。
type Map_Scene_type struct {
	Id           uint64           `json:"id"`
	MapCode      string           `json:"mapCode"`
	MapName      string           `json:"mapName"`
	ProjectName  string           `json:"projectName"`
	Tk           string           `json:"-"`
	Projection   string           `json:"projection"`
	MinZoom      int              `json:"minZoom"`
	MaxZoom      int              `json:"maxZoom"`
	InitZoom     int              `json:"initZoom"`
	Center       Map_LngLat_type  `json:"center"`
	MaxBounds    *Map_Bounds_type `json:"maxBounds"`
	BaseMapType  string           `json:"baseMapType"`
	MapStyle     string           `json:"mapStyle"`
	Config       json.RawMessage  `json:"config"`
	ThumbnailUrl string           `json:"thumbnailUrl"`
	Status       string           `json:"status"`
	OverlayCount int              `json:"overlayCount"`
	PublishedAt  string           `json:"publishedAt"`
	Remark       string           `json:"remark"`
	CreatedAt    string           `json:"createTime"`
	UpdatedAt    string           `json:"updateTime"`
}

// Map_Published_type 运行页下拉项：只含已发布地图
type Map_Published_type struct {
	Id           uint64 `json:"id"`
	MapCode      string `json:"mapCode"`
	MapName      string `json:"mapName"`
	ProjectName  string `json:"projectName"`
	OverlayCount int    `json:"overlayCount"`
	PublishedAt  string `json:"publishedAt"`
}

// Map_Overlay_type 覆盖物（含绑定），读模型。
// 几何 / 样式 / 绑定都以 JSON 原文下发，前端按 overlayType 自行解释。
type Map_Overlay_type struct {
	Id           uint64          `json:"id"`
	MapId        uint64          `json:"mapId"`
	OverlayKey   string          `json:"overlayKey"`
	OverlayType  string          `json:"overlayType"`
	OverlayName  string          `json:"overlayName"`
	GroupName    string          `json:"groupName"`
	DisplayZoom  int             `json:"displayZoom"`
	MinZoom      int             `json:"minZoom"`
	MaxZoom      int             `json:"maxZoom"`
	MinLng       float64         `json:"minLng"`
	MaxLng       float64         `json:"maxLng"`
	MinLat       float64         `json:"minLat"`
	MaxLat       float64         `json:"maxLat"`
	Lng          *float64        `json:"lng"`
	Lat          *float64        `json:"lat"`
	Geom         json.RawMessage `json:"geom"`
	Options      json.RawMessage `json:"options"`
	Icon         json.RawMessage `json:"icon"`
	Style        json.RawMessage `json:"style"`
	Events       json.RawMessage `json:"events"`
	InfoWindow   json.RawMessage `json:"infoWindow"`
	Bindings     json.RawMessage `json:"bindings"`
	TagList      string          `json:"tagList"`
	BindingCount int             `json:"bindingCount"`
	SortOrder    int             `json:"sortOrder"`
	Visible      bool            `json:"visible"`
	Remark       string          `json:"remark"`
	CreatedAt    string          `json:"createTime"`
	UpdatedAt    string          `json:"updateTime"`
}

// Map_OverlaySave_w 保存覆盖物（新增或覆盖）的写包。
// 派生列（bbox / lng / lat / tag_list / binding_count）由 Map_Overlay_Save 重算，
// 调用方不需要（也不应该）传。
type Map_OverlaySave_w struct {
	Id             uint64 // 0=新增
	OverlayKey     string
	OverlayType    string
	OverlayName    string
	GroupName      string
	DisplayZoom    int
	MinZoom        int
	MaxZoom        int
	GeomJson       string
	OptionsJson    string
	IconJson       string
	StyleJson      string
	EventsJson     string
	InfoWindowJson string
	BindingsJson   string
	SortOrder      int
	Visible        bool
	Remark         string

	// 以下由 mapOverlayDerive 重算
	MinLng       float64
	MaxLng       float64
	MinLat       float64
	MaxLat       float64
	Lng          *float64
	Lat          *float64
	TagList      string
	BindingCount int
}

// Map_SceneSave_w 保存地图（新增或覆盖）的写包
type Map_SceneSave_w struct {
	Id           uint64 // 0=新增
	MapCode      string
	MapName      string
	ProjectName  string
	Tk           string
	Projection   string
	MinZoom      int
	MaxZoom      int
	InitZoom     int
	CenterLng    float64
	CenterLat    float64
	MaxBounds    *Map_Bounds_type
	BaseMapType  string
	MapStyle     string
	ConfigJson   string
	ThumbnailUrl string
	Remark       string
}

// Map_List_Filter 地图列表筛选
type Map_List_Filter struct {
	Keyword     string
	ProjectName string
	Status      string
	Page        uint
	PageSize    uint
}

// Map_Viewport_Filter 视口查询：矩形相交（长线斜穿视口也能命中），不是点包含。
// Zoom 是当前地图缩放，同时约束 display_zoom（显示门槛）与 max_zoom（最大可见）。
type Map_Viewport_Filter struct {
	MapId  uint64
	Zoom   int
	MinLng float64
	MinLat float64
	MaxLng float64
	MaxLat float64
	Limit  int
}

// Map_Overlay_Ref TAG 反查结果：带地图与覆盖物定位信息，供运维页跳转
type Map_Overlay_Ref struct {
	MapId        uint64 `json:"mapId"`
	MapCode      string `json:"mapCode"`
	MapName      string `json:"mapName"`
	OverlayId    uint64 `json:"overlayId"`
	OverlayKey   string `json:"overlayKey"`
	OverlayType  string `json:"overlayType"`
	OverlayName  string `json:"overlayName"`
	GroupName    string `json:"groupName"`
	BindingCount int    `json:"bindingCount"`
	UpdatedAt    string `json:"updateTime"`
}

// ============================================================
// 地图（map_scene）
// ============================================================

// mapSceneSelect 地图整行；config_json 很小（控件/事件清单），列表一起取省一次查询
const mapSceneSelect = `
	SELECT id, map_code, map_name, project_name, tk, projection, min_zoom, max_zoom, init_zoom,
	       center_lng, center_lat, max_bounds_west, max_bounds_south, max_bounds_east, max_bounds_north,
	       base_map_type, map_style, config_json, thumbnail_url, status, overlay_count, published_at,
	       remark, created_at, updated_at
	FROM map_scene`

// scanMapScene 逐列扫描地图行
func scanMapScene(row rowScanner) (s Map_Scene_type, err error) {
	var west, south, east, north sql.NullFloat64
	var cfg sql.NullString
	var published sql.NullTime
	var created, updated time.Time
	err = row.Scan(&s.Id, &s.MapCode, &s.MapName, &s.ProjectName, &s.Tk, &s.Projection,
		&s.MinZoom, &s.MaxZoom, &s.InitZoom, &s.Center.Lng, &s.Center.Lat,
		&west, &south, &east, &north, &s.BaseMapType, &s.MapStyle, &cfg,
		&s.ThumbnailUrl, &s.Status, &s.OverlayCount, &published, &s.Remark, &created, &updated)
	if err != nil {
		return s, err
	}
	if west.Valid && south.Valid && east.Valid && north.Valid {
		s.MaxBounds = &Map_Bounds_type{West: west.Float64, South: south.Float64, East: east.Float64, North: north.Float64}
	}
	if published.Valid {
		s.PublishedAt = fmtTime(published.Time)
	}
	s.Config = mapRawJSON(cfg)
	s.CreatedAt, s.UpdatedAt = fmtTime(created), fmtTime(updated)
	return s, nil
}

// Map_Scene_List 分页查地图。keyword 匹配编码/名称/项目；status 只接受合法值，其余视为不限。
func Map_Scene_List(ctx context.Context, f Map_List_Filter) (list []Map_Scene_type, total uint, err error) {
	where := " WHERE deleted = 0"
	args := make([]any, 0, 5)
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		where += " AND (map_code LIKE ? OR map_name LIKE ? OR project_name LIKE ?)"
		args = append(args, likeArg(kw), likeArg(kw), likeArg(kw))
	}
	if pn := strings.TrimSpace(f.ProjectName); pn != "" {
		where += " AND project_name LIKE ?"
		args = append(args, likeArg(pn))
	}
	switch f.Status {
	case Map_Status_Draft, Map_Status_Published, Map_Status_Offline:
		where += " AND status = ?"
		args = append(args, f.Status)
	}

	if err = DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM map_scene"+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("Map_Scene_List 统计地图失败: %w", err)
	}

	query := mapSceneSelect + where + " ORDER BY updated_at DESC, id DESC"
	if f.Page > 0 && f.PageSize > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	}
	rows, err := DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("Map_Scene_List 查询失败 | SQL=%s | err=%w", query, err)
	}
	defer rows.Close()

	list = make([]Map_Scene_type, 0, 16)
	for rows.Next() {
		s, scanErr := scanMapScene(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("Map_Scene_List 遍历失败: %w", scanErr)
		}
		list = append(list, s)
	}
	return list, total, rows.Err()
}

// Map_Scene_Get 取地图：id 与 mapCode 二选一，id 优先（保存后立即回读用 id）。
func Map_Scene_Get(ctx context.Context, id uint64, mapCode string) (s Map_Scene_type, found bool, err error) {
	query := mapSceneSelect + " WHERE deleted = 0 AND"
	var arg any
	if id > 0 {
		query += " id = ? LIMIT 1"
		arg = id
	} else {
		query += " map_code = ? LIMIT 1"
		arg = strings.TrimSpace(mapCode)
	}
	s, err = scanMapScene(DB.QueryRowContext(ctx, query, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return s, false, nil
	}
	if err != nil {
		return s, false, fmt.Errorf("Map_Scene_Get 查询失败 | id=%d | code=%s | err=%w", id, mapCode, err)
	}
	return s, true, nil
}

// Map_Scene_Published 运行页下拉：只给已发布地图
func Map_Scene_Published(ctx context.Context, keyword string) ([]Map_Published_type, error) {
	query := `
		SELECT id, map_code, map_name, project_name, overlay_count, published_at
		FROM map_scene WHERE deleted = 0 AND status = ?`
	args := []any{Map_Status_Published}
	if kw := strings.TrimSpace(keyword); kw != "" {
		query += " AND (map_code LIKE ? OR map_name LIKE ? OR project_name LIKE ?)"
		args = append(args, likeArg(kw), likeArg(kw), likeArg(kw))
	}
	query += " ORDER BY map_name ASC, id ASC"

	rows, err := DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("Map_Scene_Published 查询失败: %w", err)
	}
	defer rows.Close()

	list := make([]Map_Published_type, 0, 16)
	for rows.Next() {
		var p Map_Published_type
		var published sql.NullTime
		if err := rows.Scan(&p.Id, &p.MapCode, &p.MapName, &p.ProjectName, &p.OverlayCount, &published); err != nil {
			return nil, fmt.Errorf("Map_Scene_Published 遍历失败: %w", err)
		}
		if published.Valid {
			p.PublishedAt = fmtTime(published.Time)
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// Map_Scene_Save 保存地图（新增或覆盖）。
// 规则：map_code 全局唯一（冲突 → ErrDuplicateKey）；已发布地图禁改 map_code（先下线）。
func Map_Scene_Save(ctx context.Context, w Map_SceneSave_w) (uint64, bool, error) {
	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, fmt.Errorf("Map_Scene_Save 起事务失败: %w", err)
	}
	defer tx.Rollback()

	var west, south, east, north any
	if w.MaxBounds != nil {
		west, south = w.MaxBounds.West, w.MaxBounds.South
		east, north = w.MaxBounds.East, w.MaxBounds.North
	}

	if w.Id == 0 {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO map_scene (map_code, map_name, project_name, tk, projection,
				min_zoom, max_zoom, init_zoom, center_lng, center_lat,
				max_bounds_west, max_bounds_south, max_bounds_east, max_bounds_north,
				base_map_type, map_style, config_json, thumbnail_url, status, remark)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?)`,
			w.MapCode, w.MapName, w.ProjectName, w.Tk, w.Projection,
			w.MinZoom, w.MaxZoom, w.InitZoom, w.CenterLng, w.CenterLat,
			west, south, east, north, w.BaseMapType, w.MapStyle, w.ConfigJson,
			w.ThumbnailUrl, Map_Status_Draft, w.Remark)
		if err != nil {
			if isDupKey(err) {
				return 0, false, fmt.Errorf("%w：地图编码 %s", ErrDuplicateKey, w.MapCode)
			}
			return 0, false, fmt.Errorf("Map_Scene_Save 新增地图失败 | map_code=%s | err=%w", w.MapCode, err)
		}
		id, _ := res.LastInsertId()
		if err := tx.Commit(); err != nil {
			return 0, false, fmt.Errorf("Map_Scene_Save 提交失败: %w", err)
		}
		return uint64(id), true, nil
	}

	// 覆盖：先锁行，已发布地图禁止改编码（编码是前端路由与覆盖物 registry 的 key）
	var curCode, curStatus string
	err = tx.QueryRowContext(ctx,
		"SELECT map_code, status FROM map_scene WHERE id = ? AND deleted = 0 FOR UPDATE", w.Id).
		Scan(&curCode, &curStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, fmt.Errorf("%w：地图 %d", ErrNotFound, w.Id)
	}
	if err != nil {
		return 0, false, fmt.Errorf("Map_Scene_Save 锁定地图失败: %w", err)
	}
	if curStatus == Map_Status_Published && w.MapCode != curCode {
		return 0, false, fmt.Errorf("%w：地图已发布，地图编码 %s 不可修改，请先下线", ErrNotDeletable, curCode)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE map_scene SET map_code = ?, map_name = ?, project_name = ?, tk = ?, projection = ?,
			min_zoom = ?, max_zoom = ?, init_zoom = ?, center_lng = ?, center_lat = ?,
			max_bounds_west = ?, max_bounds_south = ?, max_bounds_east = ?, max_bounds_north = ?,
			base_map_type = ?, map_style = ?, config_json = NULLIF(?, ''),
			thumbnail_url = IF(? = '', thumbnail_url, ?), remark = ?
		WHERE id = ? AND deleted = 0`,
		w.MapCode, w.MapName, w.ProjectName, w.Tk, w.Projection,
		w.MinZoom, w.MaxZoom, w.InitZoom, w.CenterLng, w.CenterLat,
		west, south, east, north, w.BaseMapType, w.MapStyle, w.ConfigJson,
		w.ThumbnailUrl, w.ThumbnailUrl, w.Remark, w.Id); err != nil {
		if isDupKey(err) {
			return 0, false, fmt.Errorf("%w：地图编码 %s", ErrDuplicateKey, w.MapCode)
		}
		return 0, false, fmt.Errorf("Map_Scene_Save 更新地图失败 | id=%d | err=%w", w.Id, err)
	}

	if err := tx.Commit(); err != nil {
		return 0, false, fmt.Errorf("Map_Scene_Save 提交失败: %w", err)
	}
	return w.Id, false, nil
}

// Map_Scene_Del 批量软删地图：已发布地图拒删（先下线），覆盖物一并软删。
// 不物理删除：map_code 上有唯一键，物理删会让编码可以复用，历史日志/绑定里的编码
// 就会指向新对象，排查时无法区分。
func Map_Scene_Del(ctx context.Context, ids []uint64) (int, error) {
	if len(ids) == 0 {
		return 0, errors.New("Map_Scene_Del: 待删除地图不能为空")
	}
	if len(ids) > Scada_Del_Max_Keys {
		return 0, fmt.Errorf("Map_Scene_Del: 单次最多删除 %d 条", Scada_Del_Max_Keys)
	}
	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("Map_Scene_Del 起事务失败: %w", err)
	}
	defer tx.Rollback()

	deleted := 0
	for _, id := range ids {
		var status string
		err := tx.QueryRowContext(ctx,
			"SELECT status FROM map_scene WHERE id = ? AND deleted = 0 FOR UPDATE", id).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) {
			continue // 已删或不存在：批量删除按幂等处理
		}
		if err != nil {
			return deleted, fmt.Errorf("Map_Scene_Del 锁定地图失败 | id=%d | err=%w", id, err)
		}
		if status == Map_Status_Published {
			return deleted, fmt.Errorf("%w：地图 %d 已发布，请先下线再删除", ErrNotDeletable, id)
		}
		res, err := tx.ExecContext(ctx, "UPDATE map_scene SET deleted = 1 WHERE id = ?", id)
		if err != nil {
			return deleted, fmt.Errorf("Map_Scene_Del 删除地图失败 | id=%d | err=%w", id, err)
		}
		n, _ := res.RowsAffected()
		deleted += int(n)
		if _, err := tx.ExecContext(ctx, "UPDATE map_overlay SET deleted = 1 WHERE map_id = ? AND deleted = 0", id); err != nil {
			return deleted, fmt.Errorf("Map_Scene_Del 删除覆盖物失败 | map_id=%d | err=%w", id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return deleted, fmt.Errorf("Map_Scene_Del 提交失败: %w", err)
	}
	return deleted, nil
}

// Map_Scene_Publish 发布：状态置 published 并记录发布时间。
// 校验（绑定/几何）由 handler 在调用前完成，有 error 不允许走到这里。
func Map_Scene_Publish(ctx context.Context, id uint64) (bool, error) {
	res, err := DB.ExecContext(ctx, `
		UPDATE map_scene SET status = ?, published_at = NOW() WHERE id = ? AND deleted = 0`,
		Map_Status_Published, id)
	if err != nil {
		return false, fmt.Errorf("Map_Scene_Publish 发布失败 | id=%d | err=%w", id, err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// Map_Scene_Offline 下线：运行页不再可见，可继续编辑后重新发布
func Map_Scene_Offline(ctx context.Context, id uint64) (bool, error) {
	res, err := DB.ExecContext(ctx, `
		UPDATE map_scene SET status = ? WHERE id = ? AND deleted = 0`, Map_Status_Offline, id)
	if err != nil {
		return false, fmt.Errorf("Map_Scene_Offline 下线失败 | id=%d | err=%w", id, err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ============================================================
// 覆盖物（map_overlay）
// ============================================================

// mapOverlaySelect 覆盖物整行；JSON 列原样下发，前端按类型解释
const mapOverlaySelect = `
	SELECT id, map_id, overlay_key, overlay_type, overlay_name, group_name,
	       display_zoom, min_zoom, max_zoom, min_lng, max_lng, min_lat, max_lat, lng, lat,
	       geom_json, options_json, icon_json, style_json, events_json, info_window_json, bindings_json,
	       tag_list, binding_count, sort_order, visible, remark, created_at, updated_at
	FROM map_overlay`

// scanMapOverlay 逐列扫描覆盖物行；可空 JSON 列统一转成 RawMessage（NULL → nil）
func scanMapOverlay(row rowScanner) (o Map_Overlay_type, err error) {
	var lng, lat sql.NullFloat64
	var opt, icon, style, events, win, bind sql.NullString
	var created, updated time.Time

	err = row.Scan(&o.Id, &o.MapId, &o.OverlayKey, &o.OverlayType, &o.OverlayName, &o.GroupName,
		&o.DisplayZoom, &o.MinZoom, &o.MaxZoom, &o.MinLng, &o.MaxLng, &o.MinLat, &o.MaxLat, &lng, &lat,
		&o.Geom, &opt, &icon, &style, &events, &win, &bind,
		&o.TagList, &o.BindingCount, &o.SortOrder, &o.Visible, &o.Remark, &created, &updated)
	if err != nil {
		return o, err
	}
	if lng.Valid && lat.Valid {
		x, y := lng.Float64, lat.Float64
		o.Lng, o.Lat = &x, &y
	}
	o.Options = mapRawJSON(opt)
	o.Icon = mapRawJSON(icon)
	o.Style = mapRawJSON(style)
	o.Events = mapRawJSON(events)
	o.InfoWindow = mapRawJSON(win)
	o.Bindings = mapRawJSON(bind)
	o.CreatedAt, o.UpdatedAt = fmtTime(created), fmtTime(updated)
	return o, nil
}

// Map_Overlay_List_All 编辑器全量加载（按 sort_order 排）。limit+1 判断 truncated：
// 超过单图上限时不静默截断，调用方要提示用户先裁剪。
func Map_Overlay_List_All(ctx context.Context, mapId uint64, limit int) ([]Map_Overlay_type, bool, error) {
	if limit <= 0 || limit > Map_Overlay_All_Max {
		limit = Map_Overlay_All_Max
	}
	query := mapOverlaySelect + " WHERE map_id = ? AND deleted = 0 ORDER BY sort_order ASC, id ASC LIMIT ?"
	rows, err := DB.QueryContext(ctx, query, mapId, limit+1)
	if err != nil {
		return nil, false, fmt.Errorf("Map_Overlay_List_All 查询失败 | map_id=%d | err=%w", mapId, err)
	}
	defer rows.Close()

	list := make([]Map_Overlay_type, 0, 64)
	for rows.Next() {
		o, scanErr := scanMapOverlay(rows)
		if scanErr != nil {
			return nil, false, fmt.Errorf("Map_Overlay_List_All 遍历失败: %w", scanErr)
		}
		list = append(list, o)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	truncated := len(list) > limit
	if truncated {
		list = list[:limit]
	}
	return list, truncated, nil
}

// Map_Overlay_Viewport 视口查询：矩形相交（不是点包含），长线斜穿视口也能命中。
//
//	display_zoom <= 当前缩放  显示门槛（0 = 任何级别都显示）
//	max_zoom     >= 当前缩放  最大可见级别
//	覆盖物 bbox 与视口矩形相交：min_lat <= 视口北 && max_lat >= 视口南 && min_lng <= 视口东 && max_lng >= 视口西
func Map_Overlay_Viewport(ctx context.Context, f Map_Viewport_Filter) ([]Map_Overlay_type, bool, error) {
	limit := f.Limit
	if limit <= 0 || limit > Map_Viewport_Max_Limit {
		limit = Map_Viewport_Max_Limit
	}
	query := mapOverlaySelect + `
		WHERE map_id = ? AND deleted = 0 AND visible = 1
		  AND display_zoom <= ? AND max_zoom >= ?
		  AND min_lat <= ? AND max_lat >= ? AND min_lng <= ? AND max_lng >= ?
		ORDER BY sort_order ASC, id ASC LIMIT ?`
	rows, err := DB.QueryContext(ctx, query,
		f.MapId, f.Zoom, f.Zoom, f.MaxLat, f.MinLat, f.MaxLng, f.MinLng, limit+1)
	if err != nil {
		return nil, false, fmt.Errorf("Map_Overlay_Viewport 查询失败 | map_id=%d | err=%w", f.MapId, err)
	}
	defer rows.Close()

	list := make([]Map_Overlay_type, 0, 128)
	for rows.Next() {
		o, scanErr := scanMapOverlay(rows)
		if scanErr != nil {
			return nil, false, fmt.Errorf("Map_Overlay_Viewport 遍历失败: %w", scanErr)
		}
		list = append(list, o)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	truncated := len(list) > limit
	if truncated {
		list = list[:limit]
	}
	return list, truncated, nil
}

// Map_Overlay_Get 按主键取单个覆盖物
func Map_Overlay_Get(ctx context.Context, id uint64) (o Map_Overlay_type, found bool, err error) {
	o, err = scanMapOverlay(DB.QueryRowContext(ctx, mapOverlaySelect+" WHERE id = ? AND deleted = 0 LIMIT 1", id))
	if errors.Is(err, sql.ErrNoRows) {
		return o, false, nil
	}
	if err != nil {
		return o, false, fmt.Errorf("Map_Overlay_Get 查询失败 | id=%d | err=%w", id, err)
	}
	return o, true, nil
}

// Map_Overlay_Save 保存覆盖物（新增或覆盖），事务内完成：
// 锁地图行 → 已发布地图禁改 overlay_key → 重算派生列 → 写行 → 回写 overlay_count。
//
// 唯一约束 uk_map_overlay(map_id, overlay_key) 由 DB 最终裁决，冲突返回 ErrDuplicateKey。
func Map_Overlay_Save(ctx context.Context, mapId uint64, w Map_OverlaySave_w) (uint64, error) {
	if mapId == 0 {
		return 0, errors.New("Map_Overlay_Save: 所属地图不能为空")
	}
	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("Map_Overlay_Save 起事务失败: %w", err)
	}
	defer tx.Rollback()

	// 锁地图：既确认地图存在，又让同一张图的并发保存串行化（overlay_count 不会互相覆盖）
	var status string
	err = tx.QueryRowContext(ctx,
		"SELECT status FROM map_scene WHERE id = ? AND deleted = 0 FOR UPDATE", mapId).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("%w：地图 %d", ErrNotFound, mapId)
	}
	if err != nil {
		return 0, fmt.Errorf("Map_Overlay_Save 锁定地图失败: %w", err)
	}

	if w.Id > 0 {
		var curKey string
		err = tx.QueryRowContext(ctx,
			"SELECT overlay_key FROM map_overlay WHERE id = ? AND map_id = ? AND deleted = 0 FOR UPDATE",
			w.Id, mapId).Scan(&curKey)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("%w：覆盖物 %d", ErrNotFound, w.Id)
		}
		if err != nil {
			return 0, fmt.Errorf("Map_Overlay_Save 锁定覆盖物失败: %w", err)
		}
		if status == Map_Status_Published && w.OverlayKey != curKey {
			return 0, fmt.Errorf("%w：地图已发布，覆盖物标识 %s 不可修改，请先下线", ErrNotDeletable, curKey)
		}
	}

	mapOverlayDerive(&w)

	// 释放同 key 的软删记录占用的唯一键：
	// uk_map_overlay(map_id, overlay_key) 不区分 deleted，删除后重建同名标识必须先给旧行改名，
	// 否则 INSERT/UPDATE 永远撞唯一键（老数据里已经软删的行也靠这里兜底）。
	releaseSoftDeleted := func() (bool, error) {
		res, err := tx.ExecContext(ctx, `
			UPDATE map_overlay SET overlay_key = CONCAT(LEFT(overlay_key, 40), '_d', id)
			WHERE map_id = ? AND overlay_key = ? AND deleted = 1`, mapId, w.OverlayKey)
		if err != nil {
			return false, fmt.Errorf("Map_Overlay_Save 释放软删标识失败 | key=%s | err=%w", w.OverlayKey, err)
		}
		n, _ := res.RowsAffected()
		return n > 0, nil
	}

	insertRow := func() (sql.Result, error) {
		return tx.ExecContext(ctx, `
			INSERT INTO map_overlay (map_id, overlay_key, overlay_type, overlay_name, group_name,
				display_zoom, min_zoom, max_zoom, min_lng, max_lng, min_lat, max_lat, lng, lat,
				geom_json, options_json, icon_json, style_json, events_json, info_window_json, bindings_json,
				tag_list, binding_count, sort_order, visible, remark)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''),
				NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?)`,
			mapId, w.OverlayKey, w.OverlayType, w.OverlayName, w.GroupName,
			w.DisplayZoom, w.MinZoom, w.MaxZoom, w.MinLng, w.MaxLng, w.MinLat, w.MaxLat,
			nullFloat(w.Lng), nullFloat(w.Lat),
			w.GeomJson, w.OptionsJson, w.IconJson, w.StyleJson, w.EventsJson, w.InfoWindowJson, w.BindingsJson,
			w.TagList, w.BindingCount, w.SortOrder, w.Visible, w.Remark)
	}
	updateRow := func() (sql.Result, error) {
		return tx.ExecContext(ctx, `
			UPDATE map_overlay SET overlay_key = ?, overlay_type = ?, overlay_name = ?, group_name = ?,
				display_zoom = ?, min_zoom = ?, max_zoom = ?, min_lng = ?, max_lng = ?, min_lat = ?, max_lat = ?,
				lng = ?, lat = ?, geom_json = ?, options_json = NULLIF(?, ''), icon_json = NULLIF(?, ''),
				style_json = NULLIF(?, ''), events_json = NULLIF(?, ''), info_window_json = NULLIF(?, ''),
				bindings_json = NULLIF(?, ''), tag_list = ?, binding_count = ?, sort_order = ?, visible = ?, remark = ?
			WHERE id = ? AND map_id = ? AND deleted = 0`,
			w.OverlayKey, w.OverlayType, w.OverlayName, w.GroupName,
			w.DisplayZoom, w.MinZoom, w.MaxZoom, w.MinLng, w.MaxLng, w.MinLat, w.MaxLat,
			nullFloat(w.Lng), nullFloat(w.Lat), w.GeomJson, w.OptionsJson, w.IconJson,
			w.StyleJson, w.EventsJson, w.InfoWindowJson, w.BindingsJson,
			w.TagList, w.BindingCount, w.SortOrder, w.Visible, w.Remark, w.Id, mapId)
	}

	execWrite := insertRow
	if w.Id > 0 {
		execWrite = updateRow
	}
	res, err := execWrite()
	if err != nil && isDupKey(err) {
		released, relErr := releaseSoftDeleted()
		if relErr != nil {
			return 0, relErr
		}
		if released {
			res, err = execWrite()
		}
	}
	if err != nil {
		if isDupKey(err) {
			return 0, fmt.Errorf("%w：覆盖物标识 %s 已被占用（可能是其他标签页刚创建），请换个标识或刷新页面", ErrDuplicateKey, w.OverlayKey)
		}
		if w.Id == 0 {
			return 0, fmt.Errorf("Map_Overlay_Save 新增覆盖物失败 | map_id=%d | key=%s | err=%w", mapId, w.OverlayKey, err)
		}
		return 0, fmt.Errorf("Map_Overlay_Save 更新覆盖物失败 | id=%d | err=%w", w.Id, err)
	}

	if err := mapOverlayRecount(ctx, tx, mapId); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("Map_Overlay_Save 提交失败: %w", err)
	}
	if w.Id == 0 {
		id, _ := res.LastInsertId()
		return uint64(id), nil
	}
	return w.Id, nil
}

// Map_Overlay_Del 批量软删覆盖物（限定在 mapId 下，防止跨图误删），并回写 overlay_count。
func Map_Overlay_Del(ctx context.Context, mapId uint64, ids []uint64) (int, error) {
	if mapId == 0 {
		return 0, errors.New("Map_Overlay_Del: 所属地图不能为空")
	}
	if len(ids) == 0 {
		return 0, errors.New("Map_Overlay_Del: 待删除覆盖物不能为空")
	}
	if len(ids) > Map_Overlay_Max_Keys {
		return 0, fmt.Errorf("Map_Overlay_Del: 单次最多删除 %d 条", Map_Overlay_Max_Keys)
	}
	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("Map_Overlay_Del 起事务失败: %w", err)
	}
	defer tx.Rollback()

	deleted := 0
	for _, id := range ids {
		// 软删时把 overlay_key 改名释放唯一键 uk_map_overlay(map_id, overlay_key)：
		// 该索引不区分 deleted，不改名的话「删除后重建同名标识」每次都撞 409。
		// 截断到 40 字符：40 + "_d" + bigint 最多 20 位 = 62，不会超 varchar(64)。
		res, err := tx.ExecContext(ctx,
			"UPDATE map_overlay SET deleted = 1, overlay_key = CONCAT(LEFT(overlay_key, 40), '_d', id) WHERE id = ? AND map_id = ? AND deleted = 0",
			id, mapId)
		if err != nil {
			return deleted, fmt.Errorf("Map_Overlay_Del 删除覆盖物失败 | id=%d | err=%w", id, err)
		}
		n, _ := res.RowsAffected()
		deleted += int(n)
	}
	if err := mapOverlayRecount(ctx, tx, mapId); err != nil {
		return deleted, err
	}
	if err := tx.Commit(); err != nil {
		return deleted, fmt.Errorf("Map_Overlay_Del 提交失败: %w", err)
	}
	return deleted, nil
}

// Map_Overlay_Search 按 TAG 反查覆盖物（tag_list 前缀包含匹配）。
// 一期只备好接口（运维排查用），不做页面。
func Map_Overlay_Search(ctx context.Context, tag string, limit int) ([]Map_Overlay_Ref, error) {
	t := strings.TrimSpace(tag)
	if t == "" {
		return []Map_Overlay_Ref{}, nil
	}
	if limit <= 0 || limit > Map_Overlay_Search_Max {
		limit = Map_Overlay_Search_Max
	}
	query := `
		SELECT o.id, o.map_id, m.map_code, m.map_name, o.overlay_key, o.overlay_type,
		       o.overlay_name, o.group_name, o.binding_count, o.updated_at
		FROM map_overlay o
		JOIN map_scene m ON m.id = o.map_id AND m.deleted = 0
		WHERE o.deleted = 0 AND o.tag_list LIKE ?
		ORDER BY o.updated_at DESC, o.id DESC LIMIT ?`
	rows, err := DB.QueryContext(ctx, query, likeArg(t), limit)
	if err != nil {
		return nil, fmt.Errorf("Map_Overlay_Search 查询失败 | tag=%s | err=%w", tag, err)
	}
	defer rows.Close()

	list := make([]Map_Overlay_Ref, 0, 16)
	for rows.Next() {
		var r Map_Overlay_Ref
		var updated time.Time
		if err := rows.Scan(&r.OverlayId, &r.MapId, &r.MapCode, &r.MapName, &r.OverlayKey, &r.OverlayType,
			&r.OverlayName, &r.GroupName, &r.BindingCount, &updated); err != nil {
			return nil, fmt.Errorf("Map_Overlay_Search 遍历失败: %w", err)
		}
		r.UpdatedAt = fmtTime(updated)
		list = append(list, r)
	}
	return list, rows.Err()
}

// ============================================================
// 派生计算
// ============================================================

// mapOverlayDerive 重算派生列：包围盒、点坐标、tag 清单、绑定条数。
// 几何解析失败不阻断保存（草稿可存）：bbox 归零，handler 的校验结果会提示问题，
// 发布前有 error 一律拦下，坏几何到不了运行页。
func mapOverlayDerive(w *Map_OverlaySave_w) {
	w.MinLng, w.MaxLng, w.MinLat, w.MaxLat = 0, 0, 0, 0
	w.Lng, w.Lat = nil, nil
	if b, lng, lat, ok := mapOverlayGeomBBox(w.OverlayType, w.GeomJson); ok {
		w.MinLng, w.MaxLng, w.MinLat, w.MaxLat = b.West, b.East, b.South, b.North
		w.Lng, w.Lat = lng, lat
	}
	w.TagList, w.BindingCount = mapOverlayTagMeta(w.BindingsJson)
}

// mapOverlayGeomBBox 按类型解析 geom_json 并给出包围盒；点类同时给出 lng/lat。
//
//	Marker / Label / Image  [lng, lat]
//	Polyline / Polygon [[lng, lat], ...]
//	Circle           {center: [lng,lat] | {lng,lat}, radius: 米}
//	ImageOverlay     {bounds: [[w,s],[e,n]] | {west,south,east,north}}
func mapOverlayGeomBBox(overlayType, geom string) (b Map_Bounds_type, lng, lat *float64, ok bool) {
	raw := json.RawMessage(strings.TrimSpace(geom))
	if len(raw) == 0 || !json.Valid(raw) {
		return b, nil, nil, false
	}
	switch overlayType {
	case Map_Overlay_Type_Marker, Map_Overlay_Type_Label, Map_Overlay_Type_Image:
		x, y, good := mapPointOf(raw)
		if !good {
			return b, nil, nil, false
		}
		lng, lat = &x, &y
		b = Map_Bounds_type{West: x, South: y, East: x, North: y}
		return b, lng, lat, true

	case Map_Overlay_Type_Polyline, Map_Overlay_Type_Polygon:
		pts := mapPointsOf(raw)
		if len(pts) == 0 {
			return b, nil, nil, false
		}
		b = Map_Bounds_type{West: pts[0][0], South: pts[0][1], East: pts[0][0], North: pts[0][1]}
		for _, p := range pts[1:] {
			b.West = math.Min(b.West, p[0])
			b.East = math.Max(b.East, p[0])
			b.South = math.Min(b.South, p[1])
			b.North = math.Max(b.North, p[1])
		}
		return b, nil, nil, true

	case Map_Overlay_Type_Circle:
		var g struct {
			Center json.RawMessage `json:"center"`
			Radius float64         `json:"radius"`
		}
		if json.Unmarshal(raw, &g) != nil || g.Radius <= 0 {
			return b, nil, nil, false
		}
		x, y, good := mapPointOf(g.Center)
		if !good {
			return b, nil, nil, false
		}
		// 米 → 度：1 度纬度约 111320 米，经度按当前纬度收窄（cos 下限 1e-6 防除零）
		dLat := g.Radius / 111320
		cos := math.Cos(y * math.Pi / 180)
		if cos < 1e-6 {
			cos = 1e-6
		}
		dLng := g.Radius / (111320 * cos)
		b = Map_Bounds_type{West: x - dLng, South: y - dLat, East: x + dLng, North: y + dLat}
		return b, nil, nil, true

	case Map_Overlay_Type_ImageOverlay:
		var g struct {
			Bounds json.RawMessage `json:"bounds"`
		}
		if json.Unmarshal(raw, &g) != nil {
			return b, nil, nil, false
		}
		if bb, good := mapBoundsOf(g.Bounds); good {
			return bb, nil, nil, true
		}
	}
	return b, nil, nil, false
}

// mapPointOf 解析单个经纬度：[lng, lat] 与 {lng, lat} 两种写法都接受
func mapPointOf(raw json.RawMessage) (lng, lat float64, ok bool) {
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

// mapPointsOf 解析 [[lng, lat], ...]
func mapPointsOf(raw json.RawMessage) [][2]float64 {
	var arr [][]float64
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil
	}
	out := make([][2]float64, 0, len(arr))
	for _, p := range arr {
		if len(p) >= 2 {
			out = append(out, [2]float64{p[0], p[1]})
		}
	}
	return out
}

// mapBoundsOf 解析矩形并归一化 min/max：[[w,s],[e,n]] 或 {west,south,east,north}
func mapBoundsOf(raw json.RawMessage) (b Map_Bounds_type, ok bool) {
	if len(raw) == 0 || !json.Valid(raw) {
		return b, false
	}
	var arr [][]float64
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) >= 2 && len(arr[0]) >= 2 && len(arr[1]) >= 2 {
		b = Map_Bounds_type{West: arr[0][0], South: arr[0][1], East: arr[1][0], North: arr[1][1]}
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
		b = Map_Bounds_type{West: obj.West, South: obj.South, East: obj.East, North: obj.North}
	}
	if b.West > b.East {
		b.West, b.East = b.East, b.West
	}
	if b.South > b.North {
		b.South, b.North = b.North, b.South
	}
	return b, true
}

// mapOverlayTagMeta 从 bindings_json 派生 tag_list 与 binding_count。
// tag 去空去重后逗号拼接，按 rune 截断 2000（tag_list 列宽），避免超长插入报错。
func mapOverlayTagMeta(raw string) (string, int) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "null" {
		return "", 0
	}
	var arr []struct {
		Tag string `json:"tag"`
	}
	if err := json.Unmarshal([]byte(s), &arr); err != nil {
		return "", 0
	}
	seen := make(map[string]bool, len(arr))
	tags := make([]string, 0, len(arr))
	for _, b := range arr {
		t := strings.TrimSpace(b.Tag)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		tags = append(tags, t)
	}
	joined := strings.Join(tags, ",")
	if r := []rune(joined); len(r) > 2000 {
		joined = strings.TrimRight(string(r[:2000]), ",")
	}
	return joined, len(arr)
}

// mapOverlayRecount 同一事务内回写 map_scene.overlay_count
func mapOverlayRecount(ctx context.Context, tx *sql.Tx, mapId uint64) error {
	var cnt int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM map_overlay WHERE map_id = ? AND deleted = 0", mapId).Scan(&cnt); err != nil {
		return fmt.Errorf("mapOverlayRecount 统计覆盖物失败 | map_id=%d | err=%w", mapId, err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE map_scene SET overlay_count = ? WHERE id = ?", cnt, mapId); err != nil {
		return fmt.Errorf("mapOverlayRecount 回写计数失败 | map_id=%d | err=%w", mapId, err)
	}
	return nil
}

// ============================================================
// 小工具
// ============================================================

// mapRawJSON 可空 JSON 列 → RawMessage；NULL / 空串返回 nil（序列化成 null）
func mapRawJSON(ns sql.NullString) json.RawMessage {
	if !ns.Valid || strings.TrimSpace(ns.String) == "" {
		return nil
	}
	return json.RawMessage(ns.String)
}

// nullFloat 指针 → SQL 参数（nil 写 NULL）
func nullFloat(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}
