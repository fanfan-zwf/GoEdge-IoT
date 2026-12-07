/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 萤石云账号凭证表（ezviz_account）数据访问层。
*
*       设计依据《组态平台萤石云视频接入设计文档》第 4 章：
*         · 只持久化账号配置与 token 缓存，设备 / 通道不建台账（运行时拉取 + 短 TTL 缓存）；
*         · app_secret_enc 存 AES-GCM 密文，明文只在本进程换取 token 时短暂存在；
*         · 本文件只管 MySQL，加密 / 解密与萤石 HTTP 调用在 internal/repo/ezviz。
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

// 单次批量删除上限，不让一个请求清库
const Ezviz_Del_Max_Keys = 50

// EzvizAccount 一行账号配置 + token 缓存（绝不包含明文 secret）。
type EzvizAccount struct {
	Id              uint
	AccountName     string
	AppKey          string
	AppSecretEnc    string // AES-GCM 密文，禁止写日志 / 下发前端
	PlatformDomain  string
	Enabled         bool
	AccessToken     string // 仅后端使用
	TokenExpireTime int64  // 毫秒时间戳，0 表示无缓存
	TokenObtainTime int64  // 毫秒时间戳
	LastErrorCode   string
	LastErrorMsg    string
	LastSyncTime    sql.NullTime
	Remark          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

const ezvizAccountColumns = "`id`,`account_name`,`app_key`,`app_secret_enc`,`platform_domain`,`enabled`," +
	"IFNULL(`access_token`,''),IFNULL(`token_expire_time`,0),IFNULL(`token_obtain_time`,0)," +
	"IFNULL(`last_error_code`,''),IFNULL(`last_error_msg`,''),`last_sync_time`,IFNULL(`remark`,'')," +
	"`created_at`,`updated_at`"

// scanEzvizAccount 统一扫一行，列顺序与 ezvizAccountColumns 一致。
func scanEzvizAccount(row interface{ Scan(...any) error }) (*EzvizAccount, error) {
	var acc EzvizAccount
	err := row.Scan(
		&acc.Id, &acc.AccountName, &acc.AppKey, &acc.AppSecretEnc, &acc.PlatformDomain, &acc.Enabled,
		&acc.AccessToken, &acc.TokenExpireTime, &acc.TokenObtainTime,
		&acc.LastErrorCode, &acc.LastErrorMsg, &acc.LastSyncTime, &acc.Remark,
		&acc.CreatedAt, &acc.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

// Ezviz_Account_Query 账号列表：keyword 匹配备注名 / appKey，includeDisabled=false 时只取启用账号。
func Ezviz_Account_Query(keyword string, includeDisabled bool) ([]EzvizAccount, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	sqlText := "SELECT " + ezvizAccountColumns + " FROM `ezviz_account`"
	var where []string
	var args []any

	if !includeDisabled {
		where = append(where, "`enabled`=1")
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + escLike(kw) + "%"
		where = append(where, "(`account_name` LIKE ? OR `app_key` LIKE ?)")
		args = append(args, like, like)
	}
	if len(where) > 0 {
		sqlText += " WHERE " + strings.Join(where, " AND ")
	}
	sqlText += " ORDER BY `id` ASC"

	rows, err := DB.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]EzvizAccount, 0)
	for rows.Next() {
		acc, err := scanEzvizAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *acc)
	}
	return out, rows.Err()
}

// Ezviz_Account_Get 按 id 取单条；不存在返回 ErrNotFound。
func Ezviz_Account_Get(id uint) (*EzvizAccount, error) {
	if id == 0 {
		return nil, fmt.Errorf("%w：账号 %d", ErrNotFound, id)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	row := DB.QueryRowContext(ctx, "SELECT "+ezvizAccountColumns+" FROM `ezviz_account` WHERE `id`=?", id)
	acc, err := scanEzvizAccount(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w：账号 %d", ErrNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	return acc, nil
}

// Ezviz_Account_Add 新增账号，返回自增 id。
func Ezviz_Account_Add(acc EzvizAccount) (uint, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	res, err := DB.ExecContext(ctx,
		"INSERT INTO `ezviz_account` (`id`,`account_name`,`app_key`,`app_secret_enc`,`platform_domain`,`enabled`,`remark`) VALUES (?,?,?,?,?,?,?)",
		acc.Id, acc.AccountName, acc.AppKey, acc.AppSecretEnc, acc.PlatformDomain, acc.Enabled, acc.Remark)
	if err != nil {
		if isDupKey(err) {
			return 0, fmt.Errorf("%w：app_key %s", ErrDuplicateKey, acc.AppKey)
		}
		return 0, err
	}
	newId, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return uint(newId), nil
}

// Ezviz_Account_Update 修改账号：updateSecret=false 时保留原密文（appSecret 留空表示不修改）。
// 凭证变化时调用方负责清 token 缓存，这里不做隐式清理。
func Ezviz_Account_Update(id uint, acc EzvizAccount, updateSecret bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	sqlText := "UPDATE `ezviz_account` SET `account_name`=?,`app_key`=?,`platform_domain`=?,`enabled`=?,`remark`=? "
	args := []any{acc.AccountName, acc.AppKey, acc.PlatformDomain, acc.Enabled, acc.Remark}
	if updateSecret {
		sqlText += ",`app_secret_enc`=? "
		args = append(args, acc.AppSecretEnc)
	}
	sqlText += "WHERE `id`=?"
	args = append(args, id)

	res, err := DB.ExecContext(ctx, sqlText, args...)
	if err != nil {
		if isDupKey(err) {
			return fmt.Errorf("%w：app_key %s", ErrDuplicateKey, acc.AppKey)
		}
		return err
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		// 值未变化时 MySQL 也返回 0，需再确认行是否存在
		if _, err := Ezviz_Account_Get(id); err != nil {
			return err
		}
	}
	return nil
}

// Ezviz_Account_Del 批量物理删除账号（token 与树缓存由调用方清理）。
func Ezviz_Account_Del(ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > Ezviz_Del_Max_Keys {
		return fmt.Errorf("单次最多删除 %d 个账号", Ezviz_Del_Max_Keys)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	_, err := DB.ExecContext(ctx, "DELETE FROM `ezviz_account` WHERE `id` IN ("+placeholders+")", args...)
	return err
}

// Ezviz_Account_SetStatus 启用 / 停用账号。
func Ezviz_Account_SetStatus(id uint, enabled bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	res, err := DB.ExecContext(ctx, "UPDATE `ezviz_account` SET `enabled`=? WHERE `id`=?", enabled, id)
	if err != nil {
		return err
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		if _, err := Ezviz_Account_Get(id); err != nil {
			return err
		}
	}
	return nil
}

// Ezviz_Account_SaveToken 写回换取到的 token（毫秒时间戳）。
func Ezviz_Account_SaveToken(id uint, token string, expireMs, obtainMs int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := DB.ExecContext(ctx,
		"UPDATE `ezviz_account` SET `access_token`=?,`token_expire_time`=?,`token_obtain_time`=?,`last_error_code`='',`last_error_msg`='' WHERE `id`=?",
		token, expireMs, obtainMs, id)
	return err
}

// Ezviz_Account_ClearToken 清空 token 缓存（10002/10018 重取前调用）。
func Ezviz_Account_ClearToken(id uint) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := DB.ExecContext(ctx,
		"UPDATE `ezviz_account` SET `access_token`='',`token_expire_time`=0,`token_obtain_time`=0 WHERE `id`=?", id)
	return err
}

// Ezviz_Account_SetLastError 记录最近一次萤石错误（只留码与描述，不含凭证）。
func Ezviz_Account_SetLastError(id uint, code, msg string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := DB.ExecContext(ctx,
		"UPDATE `ezviz_account` SET `last_error_code`=?,`last_error_msg`=? WHERE `id`=?",
		clipText(code, 32), clipText(msg, 500), id)
	return err
}

// Ezviz_Account_TouchSync 记录最近一次成功拉取设备 / 通道的时间。
func Ezviz_Account_TouchSync(id uint) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := DB.ExecContext(ctx, "UPDATE `ezviz_account` SET `last_sync_time`=NOW() WHERE `id`=?", id)
	return err
}

// clipText 按字符数截断，避免超长错误描述写爆 varchar 列。
func clipText(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max])
}
