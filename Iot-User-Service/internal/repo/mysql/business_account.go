/*
***************账号表：user_account（网页登录，F-User-accountToken 通路）***************
 */

package mysql

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"
	"user/pkg/conv"
)

// ============================================================
// user_account —— 网页登录用户（账号密码，供 F-User-accountToken 通路使用）
// ============================================================

// user_account 令牌时效默认值（以 time.Duration 存储为 duration 字符串，如 "15m0s"）
const (
	Default_User_Access_TTL  = conv.Duration(15 * time.Minute)   // 900s  = "15m0s"
	Default_User_Refresh_TTL = conv.Duration(7 * 24 * time.Hour) // 7天 = "168h0m0s"
)

// normalizeDur 将 duration 时效转为入库字符串；0 回退默认值
func normalizeDur(ttl, def conv.Duration) string {
	if ttl == 0 {
		ttl = def
	}
	return time.Duration(ttl).String()
}

// parseDur 解析入库的 duration 字符串；空值/非法回退默认值
func parseDur(s string, def conv.Duration) conv.Duration {
	if s == "" {
		return def
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return def
	}
	return conv.Duration(d)
}

// User_type 登录用户完整结构体
type User_type struct {
	Id                uint
	Access_Key        string        // 登录用户名（唯一）
	Login_Pwd_Hash    string        // bcrypt 登录密码哈希
	Enable            int           // 1=启用 0=禁用
	Expire_At         time.Time     // 到期时间（零值=永不过期）
	Access_Token_TTL  conv.Duration // access 令牌时效
	Refresh_Token_TTL conv.Duration // refresh 令牌时效
	Create_Time       time.Time
	Update_Time       time.Time
}

// User_Add_type 登录用户新增/更新结构体（不含 Id/时间）
type User_Add_type struct {
	Access_Key        string
	Login_Pwd_Hash    string
	Enable            int
	Expire_At         time.Time     // 零值=永不过期，落库 NULL
	Access_Token_TTL  conv.Duration // 0 回退默认
	Refresh_Token_TTL conv.Duration // 0 回退默认
}

// User_List_type 登录用户列表视图（脱敏：不含密码哈希）
type User_List_type struct {
	Id                uint
	Access_Key        string
	Enable            int
	Expire_At         time.Time
	Access_Token_TTL  conv.Duration
	Refresh_Token_TTL conv.Duration
	Create_Time       time.Time
	Update_Time       time.Time
}

// User__Query_By_Access_Key 按用户名查询单条登录用户
func User__Query_By_Access_Key(accessKey string) (u User_type, found bool, err error) {
	if accessKey == "" {
		return u, false, fmt.Errorf("User__Query_By_Access_Key: access_key 不能为空")
	}
	query := `
		SELECT Id, Access_Key, Login_Pwd_Hash, Enable, Expire_At,
			   Access_Token_TTL, Refresh_Token_TTL, Create_Time, Update_Time
		FROM user_account
		WHERE Access_Key = ?
		LIMIT 1
	`
	var (
		pwdHash sql.NullString
		expire  sql.NullTime
		atStr   string
		rtStr   string
	)
	err = DB.QueryRow(query, accessKey).Scan(
		&u.Id, &u.Access_Key, &pwdHash, &u.Enable, &expire,
		&atStr, &rtStr, &u.Create_Time, &u.Update_Time,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return u, false, nil
	}
	if err != nil {
		return u, false, fmt.Errorf("[User__Query_By_Access_Key] 查询失败 | access_key=%s | err=%w", accessKey, err)
	}
	u.Login_Pwd_Hash = pwdHash.String
	u.Access_Token_TTL = parseDur(atStr, Default_User_Access_TTL)
	u.Refresh_Token_TTL = parseDur(rtStr, Default_User_Refresh_TTL)
	if expire.Valid {
		u.Expire_At = expire.Time
	}
	return u, true, nil
}

// User__Add 新增登录用户（Create_Time/Update_Time 取当前时间）
func User__Add(cfg User_Add_type) (err error) {
	if cfg.Access_Key == "" {
		return fmt.Errorf("User__Add: Access_Key 不能为空")
	}
	if cfg.Login_Pwd_Hash == "" {
		return fmt.Errorf("User__Add: Login_Pwd_Hash 不能为空")
	}
	now := time.Now()
	query := `
		INSERT INTO user_account
			(Access_Key, Login_Pwd_Hash, Enable, Expire_At,
			 Access_Token_TTL, Refresh_Token_TTL, Create_Time, Update_Time)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err = DB.Exec(query,
		cfg.Access_Key,
		cfg.Login_Pwd_Hash,
		cfg.Enable,
		sql.NullTime{Time: cfg.Expire_At, Valid: !cfg.Expire_At.IsZero()},
		normalizeDur(cfg.Access_Token_TTL, Default_User_Access_TTL),
		normalizeDur(cfg.Refresh_Token_TTL, Default_User_Refresh_TTL),
		now, now,
	)
	if err != nil {
		return fmt.Errorf("User__Add 新增登录用户失败 | access_key=%s | err=%w", cfg.Access_Key, err)
	}
	return nil
}

// User__Update_Mutable 按用户名更新可变字段（密码/启用/到期/时效），刷新 Update_Time
func User__Update_Mutable(cfg User_Add_type) (err error) {
	if cfg.Access_Key == "" {
		return fmt.Errorf("User__Update_Mutable: Access_Key 不能为空")
	}
	query := `
		UPDATE user_account SET
			Login_Pwd_Hash = ?, Enable = ?, Expire_At = ?,
			Access_Token_TTL = ?, Refresh_Token_TTL = ?, Update_Time = ?
		WHERE Access_Key = ?
	`
	_, err = DB.Exec(query,
		cfg.Login_Pwd_Hash,
		cfg.Enable,
		sql.NullTime{Time: cfg.Expire_At, Valid: !cfg.Expire_At.IsZero()},
		normalizeDur(cfg.Access_Token_TTL, Default_User_Access_TTL),
		normalizeDur(cfg.Refresh_Token_TTL, Default_User_Refresh_TTL),
		time.Now(),
		cfg.Access_Key,
	)
	if err != nil {
		return fmt.Errorf("User__Update_Mutable 更新登录用户失败 | access_key=%s | err=%w", cfg.Access_Key, err)
	}
	return nil
}

// User__Query 分页查询登录用户列表（脱敏：不返回密码哈希）
func User__Query(page uint, pageSize uint) (list []User_List_type, err error) {
	baseQuery := `
		SELECT Id, Access_Key, Enable, Expire_At,
			   Access_Token_TTL, Refresh_Token_TTL, Create_Time, Update_Time
		FROM user_account
		ORDER BY Id ASC
	`
	var args []interface{}
	if page != 0 {
		offset := (page - 1) * pageSize
		baseQuery += " LIMIT ?, ?"
		args = append(args, offset, pageSize)
	}
	rows, err := DB.Query(baseQuery, args...)
	if err != nil {
		return list, fmt.Errorf("ERROR 查询登录用户列表失败，错误:%w, SQL:%s, 参数:%v", err, baseQuery, args)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			user   User_List_type
			expire sql.NullTime
			atStr  string
			rtStr  string
		)
		err = rows.Scan(
			&user.Id, &user.Access_Key, &user.Enable, &expire,
			&atStr, &rtStr, &user.Create_Time, &user.Update_Time,
		)
		if err != nil {
			return list, fmt.Errorf("ERROR 遍历登录用户列表失败，错误:%w", err)
		}
		user.Access_Token_TTL = parseDur(atStr, Default_User_Access_TTL)
		user.Refresh_Token_TTL = parseDur(rtStr, Default_User_Refresh_TTL)
		if expire.Valid {
			user.Expire_At = expire.Time
		}
		list = append(list, user)
	}
	if err = rows.Err(); err != nil {
		return list, fmt.Errorf("ERROR 登录用户列表结果集异常，错误:%w", err)
	}
	return list, nil
}

// User__Count 统计登录用户总数
func User__Count(page uint, pageSize uint) (count uint, err error) {
	baseQuery := "SELECT COUNT(`Id`) FROM `user_account`"
	var args []interface{}
	if page != 0 {
		offset := (page - 1) * pageSize
		baseQuery += " LIMIT ?, ?"
		args = append(args, offset, pageSize)
	}
	err = DB.QueryRow(baseQuery, args...).Scan(&count)
	if errors.Is(err, sql.ErrNoRows) {
		count = 0
	} else if err != nil {
		err = fmt.Errorf("[User__Count] 查询失败 | SQL=%s | err=%w", baseQuery, err)
		log.Print(err)
	}
	return count, err
}

// User__Del 按 Id 批量删除登录用户
func User__Del(ids ...uint) (err error) {
	if len(ids) == 0 {
		return nil
	}
	for idx, id := range ids {
		if id == 0 {
			return fmt.Errorf("ERROR 第%d条登录用户ID(Id)不能为空", idx+1)
		}
		if _, execErr := DB.Exec("DELETE FROM `user_account` WHERE `Id` = ?", id); execErr != nil {
			return fmt.Errorf("ERROR 第%d条登录用户删除失败, ID:%d, 错误:%w", idx+1, id, execErr)
		}
	}
	return nil
}
