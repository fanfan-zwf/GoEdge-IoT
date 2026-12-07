/*
* 日期: 2026.11.29
* 作者: 范范zwf
* 作用: 组态画面与版本的数据访问层（scene / scene_version）。
*
*       v2 语义（与 v1 的"草稿行 + 发布指针"不同，改代码前先读）：
*         · scene 行就是当前内容（svg_xml + binding_json），没有独立草稿副本；
*         · 每次保存 → version_no + 1，并向 scene_version 写一行完整快照；
*         · 发布/下线只改 status 与 published_at，不再重复落快照（当前内容在最近一次
*           保存时已快照过，再写一条只是同内容重复）；
*         · 回滚 = 把指定版本的正文复制回 scene，再记一条"回滚自版本 x"的新快照。
*       保存/回滚都在事务里用 SELECT ... FOR UPDATE 锁画面行，避免两个编辑器同时
*       把 version_no 推到同一个号（scene_version 上有 (scene_id, version_no) 唯一键）。
 */
package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// scadaSceneSelect 画面列表行；project 联表保证所属项目未被删除
const scadaSceneSelect = `
	SELECT s.id, s.project_id, p.project_code, p.project_name, s.scene_code, s.scene_name, s.scene_type,
	       s.stage_width, s.stage_height, s.bg_color, s.thumbnail_url, s.status, s.version_no,
	       s.node_count, s.binding_count, s.sort, s.published_at,
	       s.created_at, s.updated_at
	FROM scene s
	JOIN project p ON p.id = s.project_id AND p.deleted = 0`

// Scada_Scene_Query 分页查画面。projectId=0 不限；status/sceneType 只接受合法值，其余视为不限。
func Scada_Scene_Query(ctx context.Context, projectId uint64, keyword, status, sceneType string, page, pageSize uint) (list []Scada_Scene_type, total uint, err error) {
	where := " WHERE s.deleted = 0"
	args := make([]any, 0, 7)
	if projectId > 0 {
		where += " AND s.project_id = ?"
		args = append(args, projectId)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		where += " AND (s.scene_code LIKE ? OR s.scene_name LIKE ?)"
		args = append(args, likeArg(kw), likeArg(kw))
	}
	switch status {
	case Scada_Status_Draft, Scada_Status_Published, Scada_Status_Offline:
		where += " AND s.status = ?"
		args = append(args, status)
	}
	if t := strings.TrimSpace(sceneType); Scada_Type_Valid(t) {
		where += " AND s.scene_type = ?"
		args = append(args, t)
	}

	countSQL := "SELECT COUNT(*) FROM scene s JOIN project p ON p.id = s.project_id AND p.deleted = 0" + where
	if err = DB.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("Scada_Scene_Query 统计画面失败: %w", err)
	}

	query := scadaSceneSelect + where + " ORDER BY p.sort ASC, s.sort ASC, s.id ASC"
	if page > 0 && pageSize > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, pageSize, (page-1)*pageSize)
	}
	rows, err := DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("Scada_Scene_Query 查询失败 | SQL=%s | err=%w", query, err)
	}
	defer rows.Close()

	list = make([]Scada_Scene_type, 0, 16)
	for rows.Next() {
		s, scanErr := scanScene(rows)
		if scanErr != nil {
			return nil, 0, fmt.Errorf("Scada_Scene_Query 遍历失败: %w", scanErr)
		}
		list = append(list, s)
	}
	return list, total, rows.Err()
}

// Scada_Scene_Published 运行页下拉：只给已发布画面；sceneType 空/非法视为不限
func Scada_Scene_Published(ctx context.Context, projectId uint64, keyword, sceneType string) ([]Scada_Published_type, error) {
	query := `
		SELECT s.id, s.project_id, s.scene_code, s.scene_name, s.scene_type, p.project_name, s.version_no, s.published_at
		FROM scene s
		JOIN project p ON p.id = s.project_id AND p.deleted = 0
		WHERE s.deleted = 0 AND s.status = ?`
	args := []any{Scada_Status_Published}
	if projectId > 0 {
		query += " AND s.project_id = ?"
		args = append(args, projectId)
	}
	if t := strings.TrimSpace(sceneType); Scada_Type_Valid(t) {
		query += " AND s.scene_type = ?"
		args = append(args, t)
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		query += " AND (s.scene_code LIKE ? OR s.scene_name LIKE ?)"
		args = append(args, likeArg(kw), likeArg(kw))
	}
	query += " ORDER BY p.sort ASC, s.sort ASC, s.id ASC"

	rows, err := DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("Scada_Scene_Published 查询失败: %w", err)
	}
	defer rows.Close()

	list := make([]Scada_Published_type, 0, 16)
	for rows.Next() {
		var p Scada_Published_type
		var published sql.NullTime
		if err := rows.Scan(&p.Id, &p.ProjectId, &p.SceneCode, &p.SceneName, &p.SceneType, &p.ProjectName,
			&p.VersionNo, &published); err != nil {
			return nil, fmt.Errorf("Scada_Scene_Published 遍历失败: %w", err)
		}
		if published.Valid {
			p.PublishedAt = fmtTime(published.Time)
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// Scada_Scene_Get 按主键取画面列表行（不含正文）
func Scada_Scene_Get(ctx context.Context, id uint64) (s Scada_Scene_type, found bool, err error) {
	row := DB.QueryRowContext(ctx, scadaSceneSelect+" WHERE s.deleted = 0 AND s.id = ? LIMIT 1", id)
	s, err = scanScene(row)
	if errors.Is(err, sql.ErrNoRows) {
		return s, false, nil
	}
	if err != nil {
		return s, false, fmt.Errorf("Scada_Scene_Get 查询失败 | id=%d | err=%w", id, err)
	}
	return s, true, nil
}

// Scada_Scene_Content 取画面正文（编辑器 / 运行页）。
// id 与 sceneCode 二选一：id 优先，便于保存后立即回读。
func Scada_Scene_Content(ctx context.Context, id uint64, sceneCode string) (c Scada_SceneContent_type, found bool, err error) {
	query := `
		SELECT s.id, s.project_id, p.project_code, s.scene_code, s.scene_name, s.scene_type, s.status, s.version_no,
		       s.stage_width, s.stage_height, s.bg_color, s.svg_xml, s.doc_json, s.binding_json, s.published_at
		FROM scene s
		JOIN project p ON p.id = s.project_id AND p.deleted = 0
		WHERE s.deleted = 0 AND`
	var arg any
	if id > 0 {
		query += " s.id = ? LIMIT 1"
		arg = id
	} else {
		query += " s.scene_code = ? LIMIT 1"
		arg = strings.TrimSpace(sceneCode)
	}

	var published sql.NullTime
	var doc sql.NullString
	err = DB.QueryRowContext(ctx, query, arg).Scan(&c.Id, &c.ProjectId, &c.ProjectCode, &c.SceneCode,
		&c.SceneName, &c.SceneType, &c.Status, &c.VersionNo, &c.Stage.Width, &c.Stage.Height, &c.Stage.BgColor,
		&c.SvgXml, &doc, &c.Binding, &published)
	if errors.Is(err, sql.ErrNoRows) {
		return c, false, nil
	}
	if err != nil {
		return c, false, fmt.Errorf("Scada_Scene_Content 查询失败 | id=%d | code=%s | err=%w", id, sceneCode, err)
	}
	if published.Valid {
		c.PublishedAt = fmtTime(published.Time)
	}
	if doc.Valid {
		c.Doc = doc.String
	}
	if c.SceneType == "" {
		c.SceneType = Scada_Type_2D // 历史数据兜底
	}
	c.IsDraft = c.Status != Scada_Status_Published
	return c, true, nil
}

// Scada_Scene_Save 保存画面（新增或覆盖）。事务内完成：
// 写 scene → version_no+1 → 写 scene_version 快照（绑定不落派生表）。
func Scada_Scene_Save(ctx context.Context, w Scada_SceneSave_w) (Scada_SceneSaveResult, error) {
	out := Scada_SceneSaveResult{Id: w.SceneId, Created: w.SceneId == 0}
	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return out, fmt.Errorf("Scada_Scene_Save 起事务失败: %w", err)
	}
	defer tx.Rollback()

	if w.SceneId == 0 {
		// 新增：项目必须存在且未删（项目是画面的归属，不允许挂到空项目下）
		var pid uint64
		err := tx.QueryRowContext(ctx,
			"SELECT id FROM project WHERE id = ? AND deleted = 0", w.ProjectId).Scan(&pid)
		if errors.Is(err, sql.ErrNoRows) {
			return out, fmt.Errorf("%w：项目 %d", ErrNotFound, w.ProjectId)
		}
		if err != nil {
			return out, fmt.Errorf("Scada_Scene_Save 检查项目失败: %w", err)
		}

		res, err := tx.ExecContext(ctx, `
			INSERT INTO scene (project_id, scene_code, scene_name, scene_type, stage_width, stage_height, bg_color,
				svg_xml, doc_json, binding_json, model_manifest, node_count, binding_count,
				thumbnail_url, status, version_no, sort, created_by, updated_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?, ?, ?, ?, 1, ?, ?, ?)`,
			w.ProjectId, w.SceneCode, w.SceneName, w.SceneType, w.StageWidth, w.StageHeight, w.BgColor,
			w.SvgXml, w.DocJson, w.BindingJson, w.ModelManifest, w.NodeCount, w.BindingCount,
			w.ThumbnailUrl, Scada_Status_Draft, w.Sort, w.Operator, w.Operator)
		if err != nil {
			if isDupKey(err) {
				return out, fmt.Errorf("%w：画面编码 %s", ErrDuplicateKey, w.SceneCode)
			}
			return out, fmt.Errorf("Scada_Scene_Save 新增画面失败 | scene_code=%s | err=%w", w.SceneCode, err)
		}
		id, _ := res.LastInsertId()
		out.Id, out.VersionNo = uint64(id), 1
	} else {
		// 覆盖：先锁行取当前版本号，避免并发保存拿到同一个新版本号
		var curVersion int
		err := tx.QueryRowContext(ctx,
			"SELECT version_no FROM scene WHERE id = ? AND deleted = 0 FOR UPDATE", w.SceneId).Scan(&curVersion)
		if errors.Is(err, sql.ErrNoRows) {
			return out, fmt.Errorf("%w：画面 %d", ErrNotFound, w.SceneId)
		}
		if err != nil {
			return out, fmt.Errorf("Scada_Scene_Save 锁定画面失败: %w", err)
		}
		out.VersionNo = curVersion + 1

		if _, err := tx.ExecContext(ctx, `
			UPDATE scene SET project_id = ?, scene_name = ?, scene_type = ?, stage_width = ?, stage_height = ?,
				bg_color = ?, svg_xml = ?, doc_json = NULLIF(?, ''), binding_json = ?,
				model_manifest = NULLIF(?, ''), node_count = ?, binding_count = ?,
				thumbnail_url = IF(? = '', thumbnail_url, ?),
				sort = IF(? = 0, sort, ?),
				version_no = ?, updated_by = ?
			WHERE id = ? AND deleted = 0`,
			w.ProjectId, w.SceneName, w.SceneType, w.StageWidth, w.StageHeight,
			w.BgColor, w.SvgXml, w.DocJson, w.BindingJson,
			w.ModelManifest, w.NodeCount, w.BindingCount,
			w.ThumbnailUrl, w.ThumbnailUrl, w.Sort, w.Sort, out.VersionNo, w.Operator, w.SceneId); err != nil {
			return out, fmt.Errorf("Scada_Scene_Save 更新画面失败 | id=%d | err=%w", w.SceneId, err)
		}
	}

	// 版本快照：每次保存一条，正文一起存（2D 存 svg_xml、3D 存 doc_json），回滚才有内容可复制
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO scene_version (scene_id, version_no, svg_xml, doc_json, binding_json, snapshot_meta, change_note, created_by)
		VALUES (?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?, ?)`,
		out.Id, out.VersionNo, w.SvgXml, w.DocJson, w.BindingJson, w.SnapshotMeta, w.ChangeNote, w.Operator); err != nil {
		return out, fmt.Errorf("Scada_Scene_Save 写版本快照失败 | scene_id=%d | version=%d | err=%w",
			out.Id, out.VersionNo, err)
	}

	// 绑定 JSON 原文随画面一起落库，不派生汇总表

	if err := tx.Commit(); err != nil {
		return out, fmt.Errorf("Scada_Scene_Save 提交失败: %w", err)
	}
	return out, nil
}

// Scada_Scene_Copy 复制画面：正文与画布参数整套拷一份，编码/名称由调用方给。
// 3D 画面的 nodeId/modelId 保持不变（与 2D 重生元素 id 相反，见设计文档 §13.3）。
func Scada_Scene_Copy(ctx context.Context, id uint64, sceneCode, sceneName, operator string) (uint64, error) {
	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("Scada_Scene_Copy 起事务失败: %w", err)
	}
	defer tx.Rollback()

	var src Scada_SceneSave_w
	var thumbnail string
	var doc, manifest sql.NullString
	err = tx.QueryRowContext(ctx, `
		SELECT project_id, scene_type, stage_width, stage_height, bg_color, svg_xml, doc_json, binding_json,
		       model_manifest, node_count, binding_count, thumbnail_url
		FROM scene WHERE id = ? AND deleted = 0`, id).
		Scan(&src.ProjectId, &src.SceneType, &src.StageWidth, &src.StageHeight, &src.BgColor,
			&src.SvgXml, &doc, &src.BindingJson, &manifest, &src.NodeCount, &src.BindingCount, &thumbnail)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("%w：画面 %d", ErrNotFound, id)
	}
	if err != nil {
		return 0, fmt.Errorf("Scada_Scene_Copy 读取源画面失败: %w", err)
	}
	if doc.Valid {
		src.DocJson = doc.String
	}
	if manifest.Valid {
		src.ModelManifest = manifest.String
	}
	if src.SceneType == "" {
		src.SceneType = Scada_Type_2D
	}

	res, err := tx.ExecContext(ctx, `
		INSERT INTO scene (project_id, scene_code, scene_name, scene_type, stage_width, stage_height, bg_color,
			svg_xml, doc_json, binding_json, model_manifest, node_count, binding_count,
			thumbnail_url, status, version_no, sort, created_by, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?, ?, ?, ?, 1, 0, ?, ?)`,
		src.ProjectId, sceneCode, sceneName, src.SceneType, src.StageWidth, src.StageHeight, src.BgColor,
		src.SvgXml, src.DocJson, src.BindingJson, src.ModelManifest, src.NodeCount, src.BindingCount,
		thumbnail, Scada_Status_Draft, operator, operator)
	if err != nil {
		if isDupKey(err) {
			return 0, fmt.Errorf("%w：画面编码 %s", ErrDuplicateKey, sceneCode)
		}
		return 0, fmt.Errorf("Scada_Scene_Copy 新增画面失败 | scene_code=%s | err=%w", sceneCode, err)
	}
	newId64, _ := res.LastInsertId()
	newId := uint64(newId64)

	// 复制出的内容与源画面当时一致，直接作为 1 号快照留下
	snapshot := fmt.Sprintf(`{"width":%d,"height":%d,"bgColor":%q,"sceneType":%q,"nodeCount":%d,"copiedFrom":%d}`,
		src.StageWidth, src.StageHeight, src.BgColor, src.SceneType, src.NodeCount, id)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO scene_version (scene_id, version_no, svg_xml, doc_json, binding_json, snapshot_meta, change_note, created_by)
		VALUES (?, 1, ?, NULLIF(?, ''), ?, ?, ?, ?)`,
		newId, src.SvgXml, src.DocJson, src.BindingJson, snapshot, fmt.Sprintf("复制自画面 %d", id), operator); err != nil {
		return 0, fmt.Errorf("Scada_Scene_Copy 写版本快照失败: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("Scada_Scene_Copy 提交失败: %w", err)
	}
	return newId, nil
}

// Scada_Scene_Del 批量删除画面：版本一并清掉（正文与绑定都在 scene 行里，留着没有意义）
func Scada_Scene_Del(ctx context.Context, ids []uint64) (int, error) {
	if len(ids) == 0 {
		return 0, errors.New("Scada_Scene_Del: 待删除画面不能为空")
	}
	if len(ids) > Scada_Del_Max_Keys {
		return 0, fmt.Errorf("Scada_Scene_Del: 单次最多删除 %d 条", Scada_Del_Max_Keys)
	}
	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("Scada_Scene_Del 起事务失败: %w", err)
	}
	defer tx.Rollback()

	deleted := 0
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, "DELETE FROM scene_version WHERE scene_id = ?", id); err != nil {
			return deleted, fmt.Errorf("Scada_Scene_Del 清理版本失败 | id=%d | err=%w", id, err)
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM scene WHERE id = ?", id)
		if err != nil {
			return deleted, fmt.Errorf("Scada_Scene_Del 删除画面失败 | id=%d | err=%w", id, err)
		}
		n, _ := res.RowsAffected()
		deleted += int(n)
	}
	if err := tx.Commit(); err != nil {
		return deleted, fmt.Errorf("Scada_Scene_Del 提交失败: %w", err)
	}
	return deleted, nil
}

// Scada_Scene_Publish 发布：状态置 published 并记录发布时间。
// 不另写版本快照——当前内容在最近一次保存时已经快照过，重复写只是同内容多一条。
func Scada_Scene_Publish(ctx context.Context, id uint64, operator string) (bool, error) {
	res, err := DB.ExecContext(ctx, `
		UPDATE scene SET status = ?, published_at = NOW(), updated_by = ?
		WHERE id = ? AND deleted = 0`, Scada_Status_Published, operator, id)
	if err != nil {
		return false, fmt.Errorf("Scada_Scene_Publish 发布失败 | id=%d | err=%w", id, err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// Scada_Scene_Offline 下线：运行页不再可见，历史版本仍保留
func Scada_Scene_Offline(ctx context.Context, id uint64, operator string) (bool, error) {
	res, err := DB.ExecContext(ctx, `
		UPDATE scene SET status = ?, updated_by = ? WHERE id = ? AND deleted = 0`,
		Scada_Status_Offline, operator, id)
	if err != nil {
		return false, fmt.Errorf("Scada_Scene_Offline 下线失败 | id=%d | err=%w", id, err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// Scada_Scene_Versions 版本历史（新→旧），不搬正文
func Scada_Scene_Versions(ctx context.Context, sceneId uint64) ([]Scada_SceneVersion_type, error) {
	rows, err := DB.QueryContext(ctx, `
		SELECT id, scene_id, version_no, change_note, snapshot_meta, created_by, created_at
		FROM scene_version WHERE scene_id = ? ORDER BY version_no DESC`, sceneId)
	if err != nil {
		return nil, fmt.Errorf("Scada_Scene_Versions 查询失败: %w", err)
	}
	defer rows.Close()

	list := make([]Scada_SceneVersion_type, 0, 16)
	for rows.Next() {
		var v Scada_SceneVersion_type
		var meta sql.NullString
		var created time.Time
		if err := rows.Scan(&v.Id, &v.SceneId, &v.VersionNo, &v.ChangeNote, &meta, &v.CreatedBy, &created); err != nil {
			return nil, fmt.Errorf("Scada_Scene_Versions 遍历失败: %w", err)
		}
		if meta.Valid {
			v.SnapshotMeta = meta.String
		}
		v.CreatedAt = fmtTime(created)
		list = append(list, v)
	}
	return list, rows.Err()
}

// Scada_Scene_VersionContent 取指定版本的正文（回滚用）。doc 为 3D 主文档，2D 版本为空串。
func Scada_Scene_VersionContent(ctx context.Context, sceneId uint64, versionNo int) (svg, doc, binding string, found bool, err error) {
	var docCol sql.NullString
	err = DB.QueryRowContext(ctx, `
		SELECT svg_xml, doc_json, binding_json FROM scene_version WHERE scene_id = ? AND version_no = ?`,
		sceneId, versionNo).Scan(&svg, &docCol, &binding)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", false, nil
	}
	if err != nil {
		return "", "", "", false, fmt.Errorf("Scada_Scene_VersionContent 查询失败 | scene=%d | version=%d | err=%w",
			sceneId, versionNo, err)
	}
	if docCol.Valid {
		doc = docCol.String
	}
	return svg, doc, binding, true, nil
}

// Scada_Scene_Rollback 回滚：把指定版本的正文复制回 scene，并记一条新快照。
// 返回新版本号；不改 status（回滚后仍需重新发布才对外生效）。
func Scada_Scene_Rollback(ctx context.Context, sceneId uint64, versionNo int, svg, doc, binding, snapshotMeta,
	changeNote, operator string) (int, error) {
	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("Scada_Scene_Rollback 起事务失败: %w", err)
	}
	defer tx.Rollback()

	var cur int
	err = tx.QueryRowContext(ctx,
		"SELECT version_no FROM scene WHERE id = ? AND deleted = 0 FOR UPDATE", sceneId).Scan(&cur)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("%w：画面 %d", ErrNotFound, sceneId)
	}
	if err != nil {
		return 0, fmt.Errorf("Scada_Scene_Rollback 锁定画面失败: %w", err)
	}
	newNo := cur + 1

	if _, err := tx.ExecContext(ctx, `
		UPDATE scene SET svg_xml = ?, doc_json = NULLIF(?, ''), binding_json = ?, version_no = ?, updated_by = ?
		WHERE id = ? AND deleted = 0`,
		svg, doc, binding, newNo, operator, sceneId); err != nil {
		return 0, fmt.Errorf("Scada_Scene_Rollback 更新画面失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO scene_version (scene_id, version_no, svg_xml, doc_json, binding_json, snapshot_meta, change_note, created_by)
		VALUES (?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?, ?)`,
		sceneId, newNo, svg, doc, binding, snapshotMeta, changeNote, operator); err != nil {
		return 0, fmt.Errorf("Scada_Scene_Rollback 写版本快照失败: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("Scada_Scene_Rollback 提交失败: %w", err)
	}
	return newNo, nil
}

// scanScene 扫描一行画面（scadaSceneSelect 的列序）
func scanScene(row rowScanner) (Scada_Scene_type, error) {
	var s Scada_Scene_type
	var published sql.NullTime
	var created, updated time.Time
	if err := row.Scan(&s.Id, &s.ProjectId, &s.ProjectCode, &s.ProjectName, &s.SceneCode, &s.SceneName,
		&s.SceneType, &s.StageWidth, &s.StageHeight, &s.BgColor, &s.ThumbnailUrl, &s.Status, &s.VersionNo,
		&s.NodeCount, &s.BindingCount, &s.Sort, &published, &created, &updated); err != nil {
		return s, err
	}
	if s.SceneType == "" {
		s.SceneType = Scada_Type_2D // 历史数据兜底
	}
	if published.Valid {
		s.PublishedAt = fmtTime(published.Time)
	}
	s.CreatedAt, s.UpdatedAt = fmtTime(created), fmtTime(updated)
	return s, nil
}
