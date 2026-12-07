/*
* 日期: 2026.11.29
* 作者: 范范zwf
* 作用: 组态平台 v2 数据访问层（project / scene / scene_version）。
*
*       设计依据《组态平台设计文档 v2.0》第 6 章：
*         · 画面载体是标准 SVG XML（scene.svg_xml），绑定是独立 JSON（scene.binding_json），
*           两者直接存 MySQL，不再写对象存储；
*         · 绑定不落派生表：scene.binding_json 是唯一真相（v4 已删 scene_binding）。
*
*       本文件只管 MySQL 与 JSON 结构，不碰 HTTP；参数清洗与业务校验在 handler 层。
*       画面与版本的事务（保存/发布/回滚）在 scada_scene.go。
 */
package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	mysqldrv "github.com/go-sql-driver/mysql"
)

// ErrDuplicateKey 业务标识（project_code / scene_code / point_id）已存在。
// 调用方据此返回 409 而不是 520：重复提交是常态（编辑器双开、重试），不该伪装成数据库故障。
var ErrDuplicateKey = errors.New("标识已存在")

// ErrNotDeletable 业务规则拒绝删除（项目下仍有画面等）。
var ErrNotDeletable = errors.New("存在引用，不能删除")

// ErrNotFound 目标行不存在（物理删除后再次保存/发布）。
var ErrNotFound = errors.New("对象不存在")

// isDupKey 判 1062：唯一键冲突在驱动里是一串文本，只有拿结构化错误才能区分开
func isDupKey(err error) bool {
	var me *mysqldrv.MySQLError
	return errors.As(err, &me) && me.Number == 1062
}

// 单次批量删除上限，不让一个请求清库
const Scada_Del_Max_Keys = 100

// 画面状态（scene.status）
const (
	Scada_Status_Draft     = "draft"     // 草稿：从未发布或已下线后继续编辑
	Scada_Status_Published = "published" // 已发布：运行页可见
	Scada_Status_Offline   = "offline"   // 已下线：运行页不可见，版本历史保留
)

// 画面类型（scene.scene_type）：3D 不是新系统，是同一张 scene 表的新类型。
// 2D 以 svg_xml 为唯一真相，3D 以 doc_json 为唯一真相（svg_xml 写空串占位），
// 两者共用 project / 版本 / 发布 / 权限 / 列表，跨画面跳转只看 scene_code。
const (
	Scada_Type_2D     = "2d"     // SVG 组态画面
	Scada_Type_3D     = "3d"     // three.js 场景
	Scada_Type_Hybrid = "hybrid" // 3D 场景 + CSS2D 标注（枚举保留，前端暂未开放）
)

// Scada_Type_Valid 画面类型是否合法（空串由调用方先归一到 2d）
func Scada_Type_Valid(t string) bool {
	switch t {
	case Scada_Type_2D, Scada_Type_3D, Scada_Type_Hybrid:
		return true
	}
	return false
}

// 时间统一按文档 §7.1 的 "YYYY-MM-DD HH:mm:ss" 输出。
// @formatter:off
const scadaTimeLayout = "2006-01-02 15:04:05"

// @formatter:on

// escLike 转义 LIKE 通配符：用户输入里的 % 和 _ 该按字面匹配，
// 否则搜 "a%" 会把整库都捞出来。反斜杠必须先转，顺序不能换。
func escLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "%", `\%`)
	s = strings.ReplaceAll(s, "_", `\_`)
	return s
}

// likeArg 包一层 %…%
func likeArg(s string) string {
	return "%" + escLike(strings.TrimSpace(s)) + "%"
}

// fmtTime 把 time.Time 钳成文档口径的字符串
func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(scadaTimeLayout)
}

// ============================================================
// 类型定义（JSON 字段与前端 src/api/config.ts 一一对应）
// ============================================================

// Scada_Project_type 项目
type Scada_Project_type struct {
	Id          uint64 `json:"id"`
	ProjectCode string `json:"projectCode"`
	ProjectName string `json:"projectName"`
	Description string `json:"description"`
	Sort        int    `json:"sort"`
	SceneCount  uint64 `json:"sceneCount"` // 列表展示用，非必填
	CreatedAt   string `json:"createTime"`
	UpdatedAt   string `json:"updateTime"`
}

// Scada_Scene_type 画面列表行（不含正文，列表页不搬大文本）
type Scada_Scene_type struct {
	Id           uint64 `json:"id"`
	ProjectId    uint64 `json:"projectId"`
	ProjectCode  string `json:"projectCode"`
	ProjectName  string `json:"projectName"`
	SceneCode    string `json:"sceneCode"`
	SceneName    string `json:"sceneName"`
	SceneType    string `json:"sceneType"` // 2d | 3d | hybrid
	StageWidth   int    `json:"stageWidth"`
	StageHeight  int    `json:"stageHeight"`
	BgColor      string `json:"bgColor"`
	ThumbnailUrl string `json:"thumbnailUrl"`
	Status       string `json:"status"`
	VersionNo    int    `json:"versionNo"`
	NodeCount    int    `json:"nodeCount"`    // 3D 节点数；2D 为 0
	BindingCount int    `json:"bindingCount"` // 绑定条数
	Sort         int    `json:"sort"`
	PublishedAt  string `json:"publishedAt"`
	CreatedAt    string `json:"createTime"`
	UpdatedAt    string `json:"updateTime"`
}

// Scada_Stage_type 画布参数（scene 的三列在这里凑成一个对象，前端直接用）
type Scada_Stage_type struct {
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	BgColor string `json:"bgColor"`
}

// Scada_SceneContent_type 编辑器 / 运行页拿到的完整画面
type Scada_SceneContent_type struct {
	Id          uint64           `json:"id"`
	ProjectId   uint64           `json:"projectId"`
	ProjectCode string           `json:"projectCode"`
	SceneCode   string           `json:"sceneCode"`
	SceneName   string           `json:"sceneName"`
	SceneType   string           `json:"sceneType"`
	Status      string           `json:"status"`
	VersionNo   int              `json:"versionNo"`
	IsDraft     bool             `json:"isDraft"` // status != published
	Stage       Scada_Stage_type `json:"stage"`
	SvgXml      string           `json:"svgXml"`
	Doc         string           `json:"-"` // 3D 主文档原文，handler 转成 JSON 对象下发；2D 为空
	Binding     string           `json:"-"` // 原文，handler 转成 JSON 对象下发
	PublishedAt string           `json:"publishedAt"`
}

// Scada_SceneVersion_type 版本快照行（列表不返回正文）
type Scada_SceneVersion_type struct {
	Id           uint64 `json:"id"`
	SceneId      uint64 `json:"sceneId"`
	VersionNo    int    `json:"versionNo"`
	ChangeNote   string `json:"changeNote"`
	SnapshotMeta string `json:"snapshotMeta"`
	CreatedBy    string `json:"createdBy"`
	CreatedAt    string `json:"createTime"`
}

// Scada_Published_type 运行页下拉项：只含已发布画面
type Scada_Published_type struct {
	Id          uint64 `json:"id"`
	ProjectId   uint64 `json:"projectId"`
	SceneCode   string `json:"sceneCode"`
	SceneName   string `json:"sceneName"`
	SceneType   string `json:"sceneType"` // 2d | 3d | hybrid，前端据此选运行器
	ProjectName string `json:"projectName"`
	VersionNo   int    `json:"versionNo"`
	PublishedAt string `json:"publishedAt"`
}

// Scada_SceneSave_w 保存画面（新增或覆盖）的写包；场景相关事务见 scada_scene.go。
type Scada_SceneSave_w struct {
	SceneId       uint64 // 0=新增
	ProjectId     uint64
	SceneCode     string
	SceneName     string
	SceneType     string // 2d | 3d | hybrid；建立后不可改（handler 校验）
	StageWidth    int
	StageHeight   int
	BgColor       string
	SvgXml        string // 2D 正文；3D 写空串
	DocJson       string // 3D 主文档；2D 写空串
	BindingJson   string
	ModelManifest string // 3D 模型清单 JSON；空串写 NULL
	NodeCount     int
	BindingCount  int
	ThumbnailUrl  string
	ChangeNote    string
	Operator      string // access_key，写 created_by / updated_by
	SnapshotMeta  string // JSON 文本；空串则写 NULL
	Sort          int
}

// Scada_SceneSaveResult 保存结果：新 id 与新版本号
type Scada_SceneSaveResult struct {
	Id        uint64 `json:"id"`
	VersionNo int    `json:"versionNo"`
	Created   bool   `json:"created"`
}

// ============================================================
// 项目
// ============================================================

// Scada_Project_Query 分页查项目。keyword 匹配编码/名称/描述；page/pageSize 任一为 0 取全量。
func Scada_Project_Query(ctx context.Context, keyword string, page, pageSize uint) (list []Scada_Project_type, total uint, err error) {
	where := " WHERE p.deleted = 0"
	args := make([]any, 0, 3)
	if kw := strings.TrimSpace(keyword); kw != "" {
		where += " AND (p.project_code LIKE ? OR p.project_name LIKE ? OR p.description LIKE ?)"
		args = append(args, likeArg(kw), likeArg(kw), likeArg(kw))
	}

	if err = DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM `project` p"+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("Scada_Project_Query 统计项目失败: %w", err)
	}

	query := `
		SELECT p.id, p.project_code, p.project_name, p.description, p.sort,
		       (SELECT COUNT(*) FROM ` + "`scene`" + ` s WHERE s.project_id = p.id AND s.deleted = 0) AS scene_count,
		       p.created_at, p.updated_at
		FROM ` + "`project`" + ` p` + where + `
		ORDER BY p.sort ASC, p.id ASC`
	if page > 0 && pageSize > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, pageSize, (page-1)*pageSize)
	}
	rows, err := DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("Scada_Project_Query 查询失败 | SQL=%s | err=%w", query, err)
	}
	defer rows.Close()

	list = make([]Scada_Project_type, 0, 16)
	for rows.Next() {
		var p Scada_Project_type
		var created, updated time.Time
		if err := rows.Scan(&p.Id, &p.ProjectCode, &p.ProjectName, &p.Description, &p.Sort,
			&p.SceneCount, &created, &updated); err != nil {
			return nil, 0, fmt.Errorf("Scada_Project_Query 遍历失败: %w", err)
		}
		p.CreatedAt, p.UpdatedAt = fmtTime(created), fmtTime(updated)
		list = append(list, p)
	}
	return list, total, rows.Err()
}

// Scada_Project_Get 按主键取项目
func Scada_Project_Get(ctx context.Context, id uint64) (p Scada_Project_type, found bool, err error) {
	var created, updated time.Time
	err = DB.QueryRowContext(ctx, `
		SELECT id, project_code, project_name, description, sort, created_at, updated_at
		FROM `+"`project`"+` WHERE id = ? AND deleted = 0 LIMIT 1`, id).
		Scan(&p.Id, &p.ProjectCode, &p.ProjectName, &p.Description, &p.Sort, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, nil
	}
	if err != nil {
		return p, false, fmt.Errorf("Scada_Project_Get 查询失败 | id=%d | err=%w", id, err)
	}
	p.CreatedAt, p.UpdatedAt = fmtTime(created), fmtTime(updated)
	return p, true, nil
}

// Scada_Project_Add 新增项目（project_code 唯一，冲突由调用方翻译成 409）
func Scada_Project_Add(ctx context.Context, p Scada_Project_type) (uint64, error) {
	res, err := DB.ExecContext(ctx, `
		INSERT INTO `+"`project`"+` (project_code, project_name, description, sort)
		VALUES (?, ?, ?, ?)`,
		p.ProjectCode, p.ProjectName, p.Description, p.Sort)
	if err != nil {
		if isDupKey(err) {
			return 0, fmt.Errorf("%w：项目编码 %s", ErrDuplicateKey, p.ProjectCode)
		}
		return 0, fmt.Errorf("Scada_Project_Add 新增项目失败 | project_code=%s | err=%w", p.ProjectCode, err)
	}
	id, _ := res.LastInsertId()
	return uint64(id), nil
}

// Scada_Project_Update 按主键更新可变字段（project_code 建立后不可改：
// 它被引用在 scene 所属关系与运维脚本里，改编码等于换标识）。
func Scada_Project_Update(ctx context.Context, p Scada_Project_type) (bool, error) {
	res, err := DB.ExecContext(ctx, `
		UPDATE `+"`project`"+` SET project_name = ?, description = ?, sort = ?
		WHERE id = ? AND deleted = 0`,
		p.ProjectName, p.Description, p.Sort, p.Id)
	if err != nil {
		return false, fmt.Errorf("Scada_Project_Update 更新项目失败 | id=%d | err=%w", p.Id, err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// Scada_Project_Del 批量删除项目；仍有画面的项目一律拒删，不做级联删除——
// 级联会连带把画面与版本历史一起清掉，误删成本太高。
func Scada_Project_Del(ctx context.Context, ids []uint64) (int, error) {
	if len(ids) == 0 {
		return 0, errors.New("Scada_Project_Del: 待删除项目不能为空")
	}
	if len(ids) > Scada_Del_Max_Keys {
		return 0, fmt.Errorf("Scada_Project_Del: 单次最多删除 %d 条", Scada_Del_Max_Keys)
	}
	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("Scada_Project_Del 起事务失败: %w", err)
	}
	defer tx.Rollback()

	deleted := 0
	for _, id := range ids {
		var cnt int
		if err := tx.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM `scene` WHERE project_id = ? AND deleted = 0", id).Scan(&cnt); err != nil {
			return deleted, fmt.Errorf("Scada_Project_Del 检查画面失败 | id=%d | err=%w", id, err)
		}
		if cnt > 0 {
			return deleted, fmt.Errorf("%w：项目 %d 下还有 %d 个画面，请先删除画面", ErrNotDeletable, id, cnt)
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM `project` WHERE id = ?", id)
		if err != nil {
			return deleted, fmt.Errorf("Scada_Project_Del 删除项目失败 | id=%d | err=%w", id, err)
		}
		n, _ := res.RowsAffected()
		deleted += int(n)
	}
	if err := tx.Commit(); err != nil {
		return deleted, fmt.Errorf("Scada_Project_Del 提交失败: %w", err)
	}
	return deleted, nil
}

// ============================================================
// 小工具
// ============================================================

// nullUint 0 写成 SQL NULL（project_id 用 NULL 表示不限项目）
func nullUint(v uint64) any {
	if v == 0 {
		return nil
	}
	return v
}

// rowScanner 抽象 *sql.Rows / *sql.Row 的 Scan，便于复用
type rowScanner interface {
	Scan(dest ...any) error
}
