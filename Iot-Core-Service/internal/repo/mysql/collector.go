/*
* 日期: 2026.11.26
* 作者: 范范zwf
* 作用: 采集服务实例数据访问层（t_collector）。
*
*       取代 config.yaml 里写死的 COLLECTORS 段：实例改为在库里动态增删改，
*       Core 用 access_key/secret_key 通过 HMAC 向该实例换发短/长令牌（见 repo/collector）。
*
*       脱敏硬约束：secret_key 只进不出。
*         - Collector_Query 走管理列表，SQL 层就不 select secret_key（返回体里恒为空）；
*         - Collector_Get / Collector_LoadEnabled 带出 secret_key，只给后端内部用
*           （编辑回填判断、令牌换发、连接测试），绝不直接回给前端。
*
*       标识不可改：collector_key 既是 Redis 令牌池 key 的一段，也是画面 tag `[采集器]`
*       前缀的取值，建成后不允许改写，update 只改名称/地址/凭据/时长/启停等可变字段。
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

// Collector_type 一行采集服务实例。
// SecretKey 仅在 Get/LoadEnabled 时被填充；Query 恒为空串（列表脱敏）。
type Collector_type struct {
	Id           uint64    `json:"-"`
	CollectorKey string    `json:"collectorKey"`
	Name         string    `json:"name"`
	BaseUrl      string    `json:"baseUrl"`
	WsUrl        string    `json:"wsUrl"`
	AccessKey    string    `json:"accessKey"`
	SecretKey    string    `json:"-"` // 永不序列化到响应：靠 json:"-" 兜住，防止误把整行塞进 Response
	AccessTTL    string    `json:"accessTtl"`
	RefreshTTL   string    `json:"refreshTtl"`
	Timeout      string    `json:"timeout"`
	Status       int       `json:"status"`
	Remark       string    `json:"remark"`
	CreateTime   time.Time `json:"createTime"`
	UpdateTime   time.Time `json:"updateTime"`
}

// collector_admin_columns 管理查询用的列清单：刻意不含 secret_key，从源头杜绝列表泄密。
const collector_admin_columns = `
		SELECT id, collector_key, name, base_url, ws_url, access_key,
			   access_ttl, refresh_ttl, timeout, status, remark, create_time, update_time
		FROM t_collector `

// collector_full_columns 后端内部用的列清单：含 secret_key（编辑/换发/测试）。
const collector_full_columns = `
		SELECT id, collector_key, name, base_url, ws_url, access_key, secret_key,
			   access_ttl, refresh_ttl, timeout, status, remark, create_time, update_time
		FROM t_collector `

// Collector_Query 分页查实例列表（脱敏，不含 secret_key）。
// status: 1=仅启用 2=仅停用 其余（含 0）=不限，与工程/画面查询同一口径。
func Collector_Query(ctx context.Context, keyword string, status int, page, pageSize uint) (list []Collector_type, total uint, err error) {
	where := "WHERE 1=1"
	args := make([]any, 0, 4)
	if kw := strings.TrimSpace(keyword); kw != "" {
		where += " AND (name LIKE ? OR collector_key LIKE ?)"
		args = append(args, likeArg(kw), likeArg(kw))
	}
	switch status {
	case 1:
		where += " AND status = 1"
	case 2:
		where += " AND status = 0"
	}

	if err = DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM t_collector "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("Collector_Query 统计失败: %w", err)
	}

	query := collector_admin_columns + where + " ORDER BY id ASC"
	if page > 0 && pageSize > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, pageSize, (page-1)*pageSize)
	}
	rows, err := DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("Collector_Query 查询失败 | SQL=%s | err=%w", query, err)
	}
	defer rows.Close()

	list = make([]Collector_type, 0, 8)
	for rows.Next() {
		var c Collector_type
		if err := rows.Scan(&c.Id, &c.CollectorKey, &c.Name, &c.BaseUrl, &c.WsUrl,
			&c.AccessKey, &c.AccessTTL, &c.RefreshTTL, &c.Timeout,
			&c.Status, &c.Remark, &c.CreateTime, &c.UpdateTime); err != nil {
			return nil, 0, fmt.Errorf("Collector_Query 遍历失败: %w", err)
		}
		list = append(list, c)
	}
	return list, total, rows.Err()
}

// Collector_Get 按 collector_key 取单条（含 secret_key，仅后端内部用）。
func Collector_Get(ctx context.Context, key string) (c Collector_type, found bool, err error) {
	err = DB.QueryRowContext(ctx, collector_full_columns+" WHERE collector_key = ? LIMIT 1", key).
		Scan(&c.Id, &c.CollectorKey, &c.Name, &c.BaseUrl, &c.WsUrl,
			&c.AccessKey, &c.SecretKey, &c.AccessTTL, &c.RefreshTTL, &c.Timeout,
			&c.Status, &c.Remark, &c.CreateTime, &c.UpdateTime)
	if errors.Is(err, sql.ErrNoRows) {
		return c, false, nil
	}
	if err != nil {
		return c, false, fmt.Errorf("Collector_Get 查询失败 | collector_key=%s | err=%w", key, err)
	}
	return c, true, nil
}

// Collector_Add 新增实例（collector_key 唯一，冲突由调用方翻译成 409）。
func Collector_Add(ctx context.Context, c Collector_type) error {
	_, err := DB.ExecContext(ctx, `
		INSERT INTO t_collector
			(collector_key, name, base_url, ws_url, access_key, secret_key,
			 access_ttl, refresh_ttl, timeout, status, remark)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.CollectorKey, c.Name, c.BaseUrl, c.WsUrl, c.AccessKey, c.SecretKey,
		c.AccessTTL, c.RefreshTTL, c.Timeout, c.Status, c.Remark)
	if err != nil {
		if isDupKey(err) {
			return fmt.Errorf("%w：采集服务标识 %s", ErrDuplicateKey, c.CollectorKey)
		}
		return fmt.Errorf("Collector_Add 新增采集服务失败 | collector_key=%s | err=%w", c.CollectorKey, err)
	}
	return nil
}

// Collector_Update 按 collector_key 更新可变字段（标识不可改）。
// secret_key 传空表示"保持原值"（粘贴模型里用户重新编辑但不想再填一遍密钥）；非空则替换。
func Collector_Update(ctx context.Context, c Collector_type) (bool, error) {
	res, err := DB.ExecContext(ctx, `
		UPDATE t_collector SET
			name = ?, base_url = ?, ws_url = ?, access_key = ?,
			secret_key = IF(? = '', secret_key, ?),
			access_ttl = ?, refresh_ttl = ?, timeout = ?, status = ?, remark = ?
		WHERE collector_key = ?`,
		c.Name, c.BaseUrl, c.WsUrl, c.AccessKey,
		c.SecretKey, c.SecretKey,
		c.AccessTTL, c.RefreshTTL, c.Timeout, c.Status, c.Remark, c.CollectorKey)
	if err != nil {
		return false, fmt.Errorf("Collector_Update 更新采集服务失败 | collector_key=%s | err=%w", c.CollectorKey, err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// Collector_Del 批量删除实例；字典表已移除，不再检查点位引用。
// 画面绑定靠 tag 的 `[采集器]` 前缀自适应，删错实例只会在运行期表现为连不上。
func Collector_Del(ctx context.Context, keys []string) (int, error) {
	if len(keys) == 0 {
		return 0, errors.New("Collector_Del: 待删除采集服务不能为空")
	}
	if len(keys) > Scada_Del_Max_Keys {
		return 0, fmt.Errorf("Collector_Del: 单次最多删除 %d 条", Scada_Del_Max_Keys)
	}
	tx, err := DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("Collector_Del 起事务失败: %w", err)
	}
	defer tx.Rollback()

	deleted := 0
	for _, k := range keys {
		res, err := tx.ExecContext(ctx, "DELETE FROM t_collector WHERE collector_key = ?", k)
		if err != nil {
			return deleted, fmt.Errorf("Collector_Del 删除采集服务失败 | collector_key=%s | err=%w", k, err)
		}
		n, _ := res.RowsAffected()
		deleted += int(n)
	}
	if err := tx.Commit(); err != nil {
		return deleted, fmt.Errorf("Collector_Del 提交失败: %w", err)
	}
	return deleted, nil
}

// Collector_LoadEnabled 读全部启用实例（含 secret_key），供 repo/collector 运行时缓存预热/重载。
// 不分页、不过敏：这份数据只在后端进程内使用，绝不出接口。
func Collector_LoadEnabled(ctx context.Context) ([]Collector_type, error) {
	rows, err := DB.QueryContext(ctx, collector_full_columns+" WHERE status = 1 ORDER BY id ASC")
	if err != nil {
		return nil, fmt.Errorf("Collector_LoadEnabled 查询失败: %w", err)
	}
	defer rows.Close()

	list := make([]Collector_type, 0, 4)
	for rows.Next() {
		var c Collector_type
		if err := rows.Scan(&c.Id, &c.CollectorKey, &c.Name, &c.BaseUrl, &c.WsUrl,
			&c.AccessKey, &c.SecretKey, &c.AccessTTL, &c.RefreshTTL, &c.Timeout,
			&c.Status, &c.Remark, &c.CreateTime, &c.UpdateTime); err != nil {
			return nil, fmt.Errorf("Collector_LoadEnabled 遍历失败: %w", err)
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

// Collector_CountAll 统计实例总数（含停用），供"一条都没配时不校验归属"的判断。
func Collector_CountAll(ctx context.Context) (int, error) {
	var n int
	if err := DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM t_collector").Scan(&n); err != nil {
		return 0, fmt.Errorf("Collector_CountAll 统计失败: %w", err)
	}
	return n, nil
}
