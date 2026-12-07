/*
* 日期: 2025.12.21 16:40
* 作者: 范范zwf
* 作用: redis 令牌会话逻辑（F-User-accountToken 通路）。核心服务仅保留基于 access_key 的
*       access/refresh 令牌会话与账号级登出，采集器的 AK/SK 验签缓存 / nonce 防重放 /
*       旧版令牌 / 用户权限哈希 / 密码错误锁定等通路在此不适用，已移除。
 */

package redis

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Auth_Token_Info 令牌在 Redis 中的绑定值（JSON 格式），记录归属账号与登录环境，用于会话一致性校验
type Auth_Token_Info struct {
	User_Id    uint      `json:"user_id"` // 登录用户 user_account.Id；登录/签发时写入，请求期直接取用免查库
	Access_Key string    `json:"access_key"`
	IP         string    `json:"ip"`         // 签发时的客户端 IP
	User_Agent string    `json:"user_agent"` // 签发时的浏览器 User-Agent
	Issued_At  time.Time `json:"issued_at"`  // 签发时间，time.Time 序列化为 RFC3339Nano（如 2026-11-11T22:05:38.738129642+08:00）
}

const (
	authAccessKeyPrefix  = "auth:access_token:"
	authRefreshKeyPrefix = "auth:refresh_token:"
	// authAccountSetPrefix 账号 → 令牌 key 的索引集合，用于 IP 不匹配时将该账号全部令牌立即失效
	authAccountSetPrefix = "auth:account_tokens:"
)

// authTokenIndexAdd 将令牌 key 登记到账号索引集合，并把集合 TTL 续期到不小于令牌 TTL
func authTokenIndexAdd(accessKey, redisKey string, ttl time.Duration) error {
	if accessKey == "" || redisKey == "" {
		return nil
	}
	setKey := authAccountSetPrefix + accessKey
	if err := Rdb.SAdd(ctx, setKey, redisKey).Err(); err != nil {
		return err
	}
	return Rdb.Expire(ctx, setKey, ttl).Err()
}

// authTokenUnmarshal 解析令牌值；旧格式（纯 access_key 字符串 / 未含 user_id 的历史令牌）或数据损坏均视为无效，迫使重新登录
func authTokenUnmarshal(raw string) (Auth_Token_Info, bool) {
	var info Auth_Token_Info
	if err := json.Unmarshal([]byte(raw), &info); err != nil || info.Access_Key == "" || info.User_Id == 0 {
		return info, false
	}
	return info, true
}

// authTokenDel 删除令牌 key，并同步从账号索引集合中摘除（读不到绑定信息时仍照常删除）
func authTokenDel(prefix, token string) error {
	if token == "" {
		return nil
	}
	key := prefix + token
	if raw, err := Rdb.Get(ctx, key).Result(); err == nil {
		if info, ok := authTokenUnmarshal(raw); ok {
			_ = Rdb.SRem(ctx, authAccountSetPrefix+info.Access_Key, key).Err()
		}
	}
	return Rdb.Del(ctx, key).Err()
}

// authTokenGet 按前缀读取令牌绑定信息；ok=false 表示不存在/已过期/格式非法（此时 err=nil）
func authTokenGet(prefix, token string) (info Auth_Token_Info, ok bool, err error) {
	if token == "" {
		return info, false, nil
	}
	raw, err := Rdb.Get(ctx, prefix+token).Result()
	if errors.Is(err, goredis.Nil) {
		return info, false, nil
	}
	if err != nil {
		log.Printf("ERROR authTokenGet(%s): %v", prefix, err)
		return info, false, err
	}
	info, ok = authTokenUnmarshal(raw)
	return info, ok, nil
}

// Auth_Access_Token_Add 写入短时效 access_token，value 为 JSON 绑定信息（access_key / IP / User-Agent）
// 过期时间由调用方按账号 TTL 传入，同时将令牌 key 登录到账号索引集合
func Auth_Access_Token_Add(token string, info Auth_Token_Info, ttl time.Duration) error {
	if token == "" || info.Access_Key == "" {
		return fmt.Errorf("Auth_Access_Token_Add: 参数错误")
	}
	data, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("Auth_Access_Token_Add: 序列化失败: %v", err)
	}

	key := authAccessKeyPrefix + token
	if err := Rdb.Set(ctx, key, data, ttl).Err(); err != nil {
		return err
	}
	return authTokenIndexAdd(info.Access_Key, key, ttl)
}

// Auth_Access_Token_Get 读取 access_token 绑定的会话信息（含 IP / User-Agent）
// ok=false 表示 token 不存在或已过期（此时 err=nil）；Redis 本身故障时返回 err
func Auth_Access_Token_Get(token string) (info Auth_Token_Info, ok bool, err error) {
	return authTokenGet(authAccessKeyPrefix, token)
}

// Auth_Access_Token_Del 删除指定 access_token（刷新/登出时使旧 token 失效）
func Auth_Access_Token_Del(token string) error {
	return authTokenDel(authAccessKeyPrefix, token)
}

// Auth_Refresh_Token_Add 写入长时效 refresh_token，value 同样为 JSON 绑定信息（语义同 Auth_Access_Token_Add）
func Auth_Refresh_Token_Add(token string, info Auth_Token_Info, ttl time.Duration) error {
	if token == "" || info.Access_Key == "" {
		return fmt.Errorf("Auth_Refresh_Token_Add: 参数错误")
	}
	data, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("Auth_Refresh_Token_Add: 序列化失败: %v", err)
	}

	key := authRefreshKeyPrefix + token
	if err := Rdb.Set(ctx, key, data, ttl).Err(); err != nil {
		return err
	}
	return authTokenIndexAdd(info.Access_Key, key, ttl)
}

// Auth_Refresh_Token_Get 读取 refresh_token 绑定的会话信息（语义同 Auth_Access_Token_Get）
func Auth_Refresh_Token_Get(token string) (info Auth_Token_Info, ok bool, err error) {
	return authTokenGet(authRefreshKeyPrefix, token)
}

// Auth_Refresh_Token_Del 删除指定 refresh_token（刷新轮换时使旧 refresh token 失效）
func Auth_Refresh_Token_Del(token string) error {
	return authTokenDel(authRefreshKeyPrefix, token)
}

// Auth_Account_Token_Logout 使某账号的全部 access/refresh 令牌立即失效（登录 IP 变化时的“账号全部退出”）
func Auth_Account_Token_Logout(accessKey string) error {
	if accessKey == "" {
		return nil
	}
	setKey := authAccountSetPrefix + accessKey
	keys, err := Rdb.SMembers(ctx, setKey).Result()
	if err != nil {
		log.Printf("ERROR Auth_Account_Token_Logout: 读取账号令牌索引失败: %v", err)
		return err
	}
	if len(keys) > 0 {
		if err := Rdb.Del(ctx, keys...).Err(); err != nil {
			return err
		}
	}
	return Rdb.Del(ctx, setKey).Err()
}

// ======== 内部服务令牌（Core 等资源服务用 AK/SK 换来的长短令牌） ========
//
// 与用户会话完全隔离：本段使用 internal:* 前缀，Auth_Middleware 只读 auth:*，
// Internal_Middleware 只读 internal:*。即使请求头名相同（F-User-accountToken /
// F-User-refreshToken），用户令牌与内部令牌也互不通用。

// Internal_Token_Info 内部令牌在 Redis 中的绑定值：哪个 AK 换的、何时换的
// （内部令牌不绑定 IP/UA：服务间调用可能来自多副本，绑定反而会被误判成会话异常）
type Internal_Token_Info struct {
	Access_Key string    `json:"access_key"`
	Issued_At  time.Time `json:"issued_at"`
}

const (
	internalAccessKeyPrefix  = "internal:access_token:"
	internalRefreshKeyPrefix = "internal:refresh_token:"
	internalNonceKeyPrefix   = "internal:nonce:"
)

// internalTokenAdd / internalTokenGet / internalTokenDel 内部令牌的公共读写
func internalTokenAdd(prefix, token string, info Internal_Token_Info, ttl time.Duration) error {
	if token == "" || info.Access_Key == "" {
		return fmt.Errorf("internalTokenAdd(%s): 参数错误", prefix)
	}
	data, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("internalTokenAdd(%s): 序列化失败: %v", prefix, err)
	}
	return Rdb.Set(ctx, prefix+token, data, ttl).Err()
}

func internalTokenGet(prefix, token string) (info Internal_Token_Info, ok bool, err error) {
	if token == "" {
		return info, false, nil
	}
	raw, err := Rdb.Get(ctx, prefix+token).Result()
	if errors.Is(err, goredis.Nil) {
		return info, false, nil
	}
	if err != nil {
		log.Printf("ERROR internalTokenGet(%s): %v", prefix, err)
		return info, false, err
	}
	if err := json.Unmarshal([]byte(raw), &info); err != nil || info.Access_Key == "" {
		return info, false, nil // 值损坏视为无效，让调用方重新换票
	}
	return info, true, nil
}

// Internal_Access_Token_Add 写入内部短令牌（有效期 INTERNAL.access_ttl）
func Internal_Access_Token_Add(token string, info Internal_Token_Info, ttl time.Duration) error {
	return internalTokenAdd(internalAccessKeyPrefix, token, info, ttl)
}

// Internal_Access_Token_Get 读取内部短令牌；ok=false 表示不存在/已过期（err=nil）
func Internal_Access_Token_Get(token string) (Internal_Token_Info, bool, error) {
	return internalTokenGet(internalAccessKeyPrefix, token)
}

// Internal_Access_Token_Del 删除内部短令牌（签发回滚等场景）
func Internal_Access_Token_Del(token string) error {
	if token == "" {
		return nil
	}
	return Rdb.Del(ctx, internalAccessKeyPrefix+token).Err()
}

// Internal_Refresh_Token_Add 写入内部长令牌（有效期 INTERNAL.refresh_ttl）
func Internal_Refresh_Token_Add(token string, info Internal_Token_Info, ttl time.Duration) error {
	return internalTokenAdd(internalRefreshKeyPrefix, token, info, ttl)
}

// Internal_Refresh_Token_Get 读取内部长令牌（续签用）
func Internal_Refresh_Token_Get(token string) (Internal_Token_Info, bool, error) {
	return internalTokenGet(internalRefreshKeyPrefix, token)
}

// Internal_Refresh_Token_Del 删除内部长令牌（续签轮换时使旧值失效）
func Internal_Refresh_Token_Del(token string) error {
	if token == "" {
		return nil
	}
	return Rdb.Del(ctx, internalRefreshKeyPrefix+token).Err()
}

// Internal_Nonce_Add HMAC 签名的 nonce 防重放：SETNX 成功表示首次使用（fresh=true），
// 已存在说明重放；Redis 故障时返回 err，调用方应 fail-closed。
func Internal_Nonce_Add(accessKey, nonce string, ttl time.Duration) (bool, error) {
	if accessKey == "" || nonce == "" {
		return false, fmt.Errorf("Internal_Nonce_Add: 参数错误")
	}
	return Rdb.SetNX(ctx, internalNonceKeyPrefix+accessKey+":"+nonce, 1, ttl).Result()
}
