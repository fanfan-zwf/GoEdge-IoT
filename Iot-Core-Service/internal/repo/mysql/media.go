/*
* 日期: 2026.11.29
* 作者: 范范zwf
* 作用: 媒体对象元数据（对象存储路径映射）仓储层。
*
* 桶仍是文件内容的唯一事实源，本表只做"路径索引"：
*   - 列表 / 目录树 / 排序 / 计数全部读本表，不再逐次 ListObjects 扫桶；
*   - 上传（预签名直传）先落 Status=0 待上传，PUT 完成后 confirm 回写真实大小 / ETag；
*   - 建文件夹、删除由本服务同步维护；
*   - 绕过本服务直接写进桶的对象，用 Media_Sync 全量对齐（新增 / 更新 / 清理孤儿）。
 */

package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// ---------------------- 1. 常量与模型 ----------------------

// 媒体对象状态；列表只返回已就绪，待上传记录对用户不可见
const (
	Media_Status_Pending = 0 // 预签名已发、PUT 尚未确认
	Media_Status_Ready   = 1 // 已就绪（对象确实在桶里）
)

// media_sync_batch 同步时每批 upsert / delete 的行数，避免单条 SQL 过长
const media_sync_batch = 100

// Media_Object_type 媒体对象元数据行（与 t_media_object 一列对应一个字段）
type Media_Object_type struct {
	Id           uint64    // 主键；写入时传 0 走库内自增
	Key          string    // 完整对象 key（含受管根前缀）
	Dir          string    // 所在目录前缀，根为空串，其余以 / 结尾
	Name         string    // 末段名称
	Size         int64     // 字节数，目录恒 0
	ContentType  string    // MIME，目录为 application/x-directory
	IsDir        bool      // 0 文件 1 目录
	Status       int       // Media_Status_*
	ETag         string    // 存储 ETag
	LastModified time.Time // 对象最后修改时间
}

// Media_Query_type 列表查询条件；Recursive=true 按 Key 前缀全量过滤，
// Recursive=false 只取当前层（Dir=Prefix，目录记录与直接文件天然同层）
type Media_Query_type struct {
	Prefix    string
	Recursive bool
	Page      int
	PageSize  int
	SortBy    string // name/prefix/size/contentType/lastModified，空按 Key 升序
	SortOrder string // asc/desc
}

// media_select_cols SELECT 与 Scan 必须同源的列清单
const media_select_cols = "`Id`,`Key`,`Dir`,`Name`,`Size`,`ContentType`,`IsDir`,`Status`,`ETag`,`LastModified`"

// ---------------------- 2. 路径辅助 ----------------------

// Media_Split_Key 把完整 key 拆成所在目录与末段名称；key 以 / 结尾时视为目录记录
func Media_Split_Key(key string) (dir, name string) {
	k := strings.Trim(key, "/")
	if k == "" {
		return "", ""
	}
	if i := strings.LastIndex(k, "/"); i >= 0 {
		return k[:i+1], k[i+1:]
	}
	return "", k
}

// media_escape_like 转义 LIKE 通配符，避免名称里的 % _ 把前缀过滤放大成全表
func media_escape_like(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "%", `\%`)
	s = strings.ReplaceAll(s, "_", `\_`)
	return s
}

// media_order_by 排序白名单：只允许固定字段，杜绝 SQL 注入。
// 目录恒排文件前，且目录内部固定按 Key 升序（与 rustfs 侧规则一致，切换排序时不跳动）。
func media_order_by(sortBy, sortOrder string) string {
	field := "`Key`"
	switch strings.TrimSpace(sortBy) {
	case "name":
		field = "`Name`"
	case "prefix":
		field = "`Key`"
	case "size":
		field = "`Size`"
	case "contentType":
		field = "`ContentType`"
	case "lastModified":
		field = "`LastModified`"
	}
	dir := "ASC"
	if strings.EqualFold(strings.TrimSpace(sortOrder), "desc") {
		dir = "DESC"
	}
	return fmt.Sprintf("`IsDir` DESC, (CASE WHEN `IsDir`=1 THEN `Key` END) ASC, %s %s, `Key` ASC", field, dir)
}

// media_where 生成列表 WHERE：恒只返回已就绪记录
func media_where(q Media_Query_type) (string, []any) {
	conds := []string{"`Status`=?"}
	args := []any{Media_Status_Ready}
	if q.Recursive {
		if q.Prefix != "" {
			conds = append(conds, "`Key` LIKE ?")
			args = append(args, media_escape_like(q.Prefix)+"%")
		}
	} else {
		conds = append(conds, "`Dir`=?")
		args = append(args, q.Prefix)
	}
	return strings.Join(conds, " AND "), args
}

// scan_media_rows 把结果集扫成切片；列顺序与 media_select_cols 一致
func scan_media_rows(rows *sql.Rows) ([]Media_Object_type, error) {
	list := make([]Media_Object_type, 0, 32)
	for rows.Next() {
		var o Media_Object_type
		if err := rows.Scan(&o.Id, &o.Key, &o.Dir, &o.Name, &o.Size, &o.ContentType, &o.IsDir, &o.Status, &o.ETag, &o.LastModified); err != nil {
			return nil, err
		}
		list = append(list, o)
	}
	return list, rows.Err()
}

// ---------------------- 3. 查询 ----------------------

// Media_Query 分页查询已就绪对象；total 为同一条件的总数，分页与排序都在库里完成
func Media_Query(ctx context.Context, q Media_Query_type) (list []Media_Object_type, total int, err error) {
	where, args := media_where(q)

	if err := DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM `t_media_object` WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("统计媒体对象失败: %w", err)
	}

	sqlText := "SELECT " + media_select_cols + " FROM `t_media_object` WHERE " + where +
		" ORDER BY " + media_order_by(q.SortBy, q.SortOrder)
	queryArgs := args
	if q.PageSize > 0 {
		offset := 0
		if q.Page > 1 {
			offset = (q.Page - 1) * q.PageSize
		}
		sqlText += " LIMIT ? OFFSET ?"
		queryArgs = append(append([]any{}, args...), q.PageSize, offset)
	}

	rows, err := DB.QueryContext(ctx, sqlText, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("查询媒体对象失败: %w", err)
	}
	defer rows.Close()
	list, err = scan_media_rows(rows)
	return list, total, err
}

// Media_Get 按 key 取一条记录；found=false 表示库里没有
func Media_Get(ctx context.Context, key string) (o Media_Object_type, found bool, err error) {
	err = DB.QueryRowContext(ctx,
		"SELECT "+media_select_cols+" FROM `t_media_object` WHERE `Key`=?", key).
		Scan(&o.Id, &o.Key, &o.Dir, &o.Name, &o.Size, &o.ContentType, &o.IsDir, &o.Status, &o.ETag, &o.LastModified)
	if err == sql.ErrNoRows {
		return o, false, nil
	}
	if err != nil {
		return o, false, fmt.Errorf("读取媒体对象失败: %w", err)
	}
	return o, true, nil
}

// Media_Count 表内记录数（启动时判断是否需要首次全量同步）
func Media_Count(ctx context.Context) (int, error) {
	var n int
	if err := DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM `t_media_object`").Scan(&n); err != nil {
		return 0, fmt.Errorf("统计媒体表失败: %w", err)
	}
	return n, nil
}

// ---------------------- 4. 写入 ----------------------

// Media_Add 插入一条记录（Id 传 0 走自增）；key 冲突时返回错误，由调用方决定提示文案
func Media_Add(ctx context.Context, o Media_Object_type) error {
	_, err := DB.ExecContext(ctx,
		"INSERT INTO `t_media_object` (`Id`,`Key`,`Dir`,`Name`,`Size`,`ContentType`,`IsDir`,`Status`,`ETag`,`LastModified`,`Create_Time`) VALUES (?,?,?,?,?,?,?,?,?,?,?)",
		o.Id, o.Key, o.Dir, o.Name, o.Size, o.ContentType, o.IsDir, o.Status, o.ETag, o.LastModified, time.Now())
	if err != nil {
		return fmt.Errorf("写入媒体记录失败: %w", err)
	}
	return nil
}

// Media_Upsert_Ready 写入或刷新一条已就绪记录（建目录、确认时补索引使用），key 冲突不报错
func Media_Upsert_Ready(ctx context.Context, o Media_Object_type) error {
	_, err := DB.ExecContext(ctx,
		"INSERT INTO `t_media_object` (`Id`,`Key`,`Dir`,`Name`,`Size`,`ContentType`,`IsDir`,`Status`,`ETag`,`LastModified`,`Create_Time`) VALUES (0,?,?,?,?,?,?,?,?,?,?) "+
			"ON DUPLICATE KEY UPDATE `Dir`=VALUES(`Dir`), `Name`=VALUES(`Name`), `Size`=VALUES(`Size`), "+
			"`ContentType`=VALUES(`ContentType`), `IsDir`=VALUES(`IsDir`), `Status`=VALUES(`Status`), "+
			"`ETag`=VALUES(`ETag`), `LastModified`=VALUES(`LastModified`)",
		o.Key, o.Dir, o.Name, o.Size, o.ContentType, o.IsDir, o.Status, o.ETag, o.LastModified, time.Now())
	if err != nil {
		return fmt.Errorf("写入媒体记录失败: %w", err)
	}
	return nil
}

// Media_Ensure_Dirs 确保目录链存在（上传到未建过的目录时，树里也能看到父级）。
// dir 以 / 结尾；逐级 upsert，已有记录不覆盖（ON DUPLICATE KEY UPDATE Id=Id 为无操作更新）。
func Media_Ensure_Dirs(ctx context.Context, dir string) error {
	d := strings.Trim(dir, "/")
	if d == "" {
		return nil
	}
	now := time.Now()
	cur := ""
	for _, part := range strings.Split(d, "/") {
		cur += part + "/"
		parent, name := Media_Split_Key(strings.TrimSuffix(cur, "/"))
		if _, err := DB.ExecContext(ctx,
			"INSERT INTO `t_media_object` (`Id`,`Key`,`Dir`,`Name`,`Size`,`ContentType`,`IsDir`,`Status`,`ETag`,`LastModified`,`Create_Time`) "+
				"VALUES (0,?,?,?,0,'application/x-directory',1,1,'', ?,?) ON DUPLICATE KEY UPDATE `Id`=`Id`",
			cur, parent, name, now, now); err != nil {
			return fmt.Errorf("补齐目录链失败: %w", err)
		}
	}
	return nil
}

// Media_Add_Pending 上传换票时落一条待上传记录；同 key 重复换票用 upsert 刷新，不报冲突
func Media_Add_Pending(ctx context.Context, key, contentType string) error {
	dir, name := Media_Split_Key(key)
	now := time.Now()
	_, err := DB.ExecContext(ctx,
		"INSERT INTO `t_media_object` (`Id`,`Key`,`Dir`,`Name`,`Size`,`ContentType`,`IsDir`,`Status`,`ETag`,`LastModified`,`Create_Time`) VALUES (0,?,?,?,0,?,0,?,?,?,?) "+
			"ON DUPLICATE KEY UPDATE `ContentType`=VALUES(`ContentType`), `LastModified`=VALUES(`LastModified`)",
		key, dir, name, contentType, Media_Status_Pending, "", now, now)
	if err != nil {
		return fmt.Errorf("登记待上传记录失败: %w", err)
	}
	// 目标目录可能是手输的新路径：补全目录链，上传成功后树里能直接看到
	return Media_Ensure_Dirs(ctx, dir)
}

// Media_Mark_Ready 上传确认：回写真实元数据并置为已就绪；返回 false 表示库里没有该 key
func Media_Mark_Ready(ctx context.Context, key string, size int64, contentType, etag string, lastModified time.Time) (bool, error) {
	res, err := DB.ExecContext(ctx,
		"UPDATE `t_media_object` SET `Size`=?, `ContentType`=?, `ETag`=?, `LastModified`=?, `Status`=? WHERE `Key`=?",
		size, contentType, etag, lastModified, Media_Status_Ready, key)
	if err != nil {
		return false, fmt.Errorf("确认上传失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// Media_Del 按 key 批量删除记录；返回实际删除行数（存储对象由调用方先删）
func Media_Del(ctx context.Context, keys []string) (int, error) {
	if len(keys) == 0 {
		return 0, nil
	}
	holders := make([]string, 0, len(keys))
	args := make([]any, 0, len(keys))
	for _, k := range keys {
		holders = append(holders, "?")
		args = append(args, k)
	}
	res, err := DB.ExecContext(ctx,
		"DELETE FROM `t_media_object` WHERE `Key` IN ("+strings.Join(holders, ",")+")", args...)
	if err != nil {
		return 0, fmt.Errorf("删除媒体记录失败: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// Media_Del_Prefix 删除目录自身及其下全部索引记录（目录递归删除时使用）。
// prefix 必须以 / 结尾；返回删除行数。
func Media_Del_Prefix(ctx context.Context, prefix string) (int, error) {
	res, err := DB.ExecContext(ctx,
		"DELETE FROM `t_media_object` WHERE `Key` = ? OR `Key` LIKE ?",
		prefix, media_escape_like(prefix)+"%")
	if err != nil {
		return 0, fmt.Errorf("删除媒体目录记录失败: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// ---------------------- 5. 全量同步 ----------------------

// Media_Sync 用存储侧扫描结果对齐本表：
//   - 扫描结果里有、表里没有 → 新增
//   - 两边都有 → 更新元数据（含待上传记录转已就绪）
//   - 表里有、扫描结果里没有 → 删除（外部已删掉的孤儿记录、失败的上传占位）
//
// 整个对齐在一个事务里完成，避免中途失败留下半套数据。
func Media_Sync(ctx context.Context, rows []Media_Object_type) (added, updated, removed int, err error) {
	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("开启同步事务失败: %w", err)
	}
	defer tx.Rollback()

	// 1) 读现有 key 全集，用于判定新增 / 孤儿
	existing := make(map[string]struct{}, len(rows))
	{
		rs, qerr := tx.QueryContext(ctx, "SELECT `Key` FROM `t_media_object`")
		if qerr != nil {
			return 0, 0, 0, fmt.Errorf("读取现有记录失败: %w", qerr)
		}
		for rs.Next() {
			var k string
			if serr := rs.Scan(&k); serr != nil {
				rs.Close()
				return 0, 0, 0, serr
			}
			existing[k] = struct{}{}
		}
		if serr := rs.Err(); serr != nil {
			rs.Close()
			return 0, 0, 0, serr
		}
		rs.Close()
	}

	// 2) 分批 upsert；RowsAffected 对不上新增/更新，统计在前一步算好
	inStorage := make(map[string]struct{}, len(rows))
	for _, o := range rows {
		inStorage[o.Key] = struct{}{}
		if _, ok := existing[o.Key]; ok {
			updated++
		} else {
			added++
		}
	}
	for i := 0; i < len(rows); i += media_sync_batch {
		end := i + media_sync_batch
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[i:end]
		holders := make([]string, 0, len(batch))
		args := make([]any, 0, len(batch)*8)
		for _, o := range batch {
			holders = append(holders, "(0,?,?,?,?,?,?,?,?,?,?)")
			args = append(args, o.Key, o.Dir, o.Name, o.Size, o.ContentType, o.IsDir,
				Media_Status_Ready, o.ETag, o.LastModified, time.Now())
		}
		_, uerr := tx.ExecContext(ctx,
			"INSERT INTO `t_media_object` (`Id`,`Key`,`Dir`,`Name`,`Size`,`ContentType`,`IsDir`,`Status`,`ETag`,`LastModified`,`Create_Time`) VALUES "+
				strings.Join(holders, ",")+
				" ON DUPLICATE KEY UPDATE `Dir`=VALUES(`Dir`), `Name`=VALUES(`Name`), `Size`=VALUES(`Size`), "+
				"`ContentType`=VALUES(`ContentType`), `IsDir`=VALUES(`IsDir`), `Status`=VALUES(`Status`), "+
				"`ETag`=VALUES(`ETag`), `LastModified`=VALUES(`LastModified`)",
			args...)
		if uerr != nil {
			return 0, 0, 0, fmt.Errorf("同步写入失败: %w", uerr)
		}
	}

	// 3) 清理孤儿记录（含上传确认失败留下的待上传占位）
	orphans := make([]string, 0)
	for k := range existing {
		if _, ok := inStorage[k]; !ok {
			orphans = append(orphans, k)
		}
	}
	for i := 0; i < len(orphans); i += media_sync_batch {
		end := i + media_sync_batch
		if end > len(orphans) {
			end = len(orphans)
		}
		batch := orphans[i:end]
		holders := make([]string, 0, len(batch))
		args := make([]any, 0, len(batch))
		for _, k := range batch {
			holders = append(holders, "?")
			args = append(args, k)
		}
		if _, derr := tx.ExecContext(ctx,
			"DELETE FROM `t_media_object` WHERE `Key` IN ("+strings.Join(holders, ",")+")", args...); derr != nil {
			return 0, 0, 0, fmt.Errorf("清理孤儿记录失败: %w", derr)
		}
	}
	removed = len(orphans)

	if err := tx.Commit(); err != nil {
		return 0, 0, 0, fmt.Errorf("提交同步事务失败: %w", err)
	}
	return added, updated, removed, nil
}
