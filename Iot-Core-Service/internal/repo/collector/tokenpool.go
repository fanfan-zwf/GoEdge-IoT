/*
* 日期: 2026.11.22
* 作者: 范范zwf
* 作用: 采集器令牌的进程外缓存（每台实例一份）。
*
*       为什么要缓存：短令牌有效期默认 15m，而组态画面打开就可能几十次取令牌；
*       每次都用 AK/SK 调 /internal/issue-token 会在采集器侧落大量登陆审计、并让
*       HMAC 验签与 Redis 写成为页面加载的串行前置。
*
*       为什么长令牌留在 Core：它是"能用接口账号(AK/SK)反复换发短时令牌"的凭证，绝不能进浏览器；
*       续签一律走 issue-token 的 renew_token，绝不调采集器的 /auth/refresh-token——
*       那个接口会用调用方(Core)IP 重新绑定新令牌，浏览器拿去用会触发采集器的
*       "IP 已变化 → 该账号全部下线"，把一个只读账号打成整体不可用。
*
*       Redis 而非进程内存：Core 若多副本部署，共享一份令牌可避免每个副本各自换发、
*       互相把对方的关注点搅乱；Redis 不可用时降级为直接换发（功能不受阻，只是审计变多）。
 */
package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	redisrepo "core/internal/repo/redis"

	goredis "github.com/redis/go-redis/v9"
)

const (
	tokenKeyPrefix = "scada:collector_token:"
	lockKeyPrefix  = "scada:collector_token_lock:"

	lockTTL = 20 * time.Second // 锁自动过期，防止持有者崩溃后永久卡在换发上
	// lockWait / lockPoll 拿不到锁时的等待策略：别人正在换，短暂等它的结果
	lockWait = 5 * time.Second
	lockPoll = 100 * time.Millisecond

	// renewRatio 剩余有效期低于总时长的这个比例就提前续签，避免前端拿到一个马上就要死的令牌
	renewRatio = 0.2
	// renewMinLeft 无论总时长多少，剩余低于此值一律续签（对付被配成极短 TTL 的实例）
	renewMinLeft = 60 * time.Second
)

// cachedToken 令牌池里的一份缓存值。到期时间按 Core 本地时钟记录，因为采集器只回传
// "还有多少秒"；AccessTotal 存下配置里的总时长，用来算提前续签阈值，
// 不必从当前时间反推（反推会把已消耗时长误算进比例）。
type cachedToken struct {
	Access       string    `json:"access"`
	Refresh      string    `json:"refresh"`
	SubjectKey   string    `json:"subject_key"` // 换票时用的 AK（api 主体），变了则旧令牌作废重新换发
	AccessTotal  int64     `json:"access_total_ns"`
	AccessExpAt  time.Time `json:"access_exp_at"`
	RefreshExpAt time.Time `json:"refresh_exp_at"`
}

// ClientToken 交给前端的令牌：只有短令牌与它的剩余秒数，长令牌绝不出这里。
type ClientToken struct {
	CollectorId string `json:"collectorId"`
	Name        string `json:"name"`
	AccessToken string `json:"accessToken"`
	TokenType   string `json:"tokenType"`
	ExpiresIn   int64  `json:"expiresIn"`
	WsUrl       string `json:"wsUrl"`
	BaseUrl     string `json:"baseUrl"`
}

// ErrNoCollector 配置里没有该实例，或实例被停用。
var ErrNoCollector = errors.New("采集服务实例未配置或已停用")

// GetToken 取一个可直接给浏览器用的短令牌：命中且未到续签阈值则复用，否则换发。
// force=true 跳过缓存（前端持令牌被采集器判 401 时回来强制重来一次）。
func GetToken(ctx context.Context, collectorId string, force bool) (*ClientToken, error) {
	inst, ok := Lookup(collectorId)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoCollector, collectorId)
	}

	if !force {
		if ct, ok, err := cachedClientToken(inst); ok {
			return ct, nil
		} else if err != nil {
			// 读缓存失败不影响正确性，只影响换发次数，记一笔继续走换发
			log.Printf("WARN 读取采集器令牌缓存失败 | id=%s | err=%v", collectorId, err)
		}
	}

	tok, err := acquire(ctx, inst, force)
	if err != nil {
		return nil, err
	}
	return toClientToken(inst, tok), nil
}

// DropToken 丢弃某实例的缓存令牌。前端报"令牌被拒"时调用，避免拿着一个已被
// 采集器整体登出的令牌反复撞 401 直到自然过期。
func DropToken(ctx context.Context, collectorId string) error {
	return redisrepo.Rdb.Del(ctx, tokenKeyPrefix+collectorId).Err()
}

// cachedClientToken 读缓存并在命中且未到续签阈值时组装成对外令牌；
// 第二个返回值 false 表示需要换发（未命中/即将到期/Redis 异常）。
func cachedClientToken(inst Collector_type) (*ClientToken, bool, error) {
	raw, err := redisrepo.Rdb.Get(context.Background(), tokenKeyPrefix+inst.Id).Bytes()
	if err != nil {
		if errors.Is(err, goredis.Nil) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var tok cachedToken
	if err := json.Unmarshal(raw, &tok); err != nil {
		return nil, false, nil // 值损坏：视为未命中，重新换发覆盖
	}
	if tok.Access == "" || tok.SubjectKey != inst.AccessKey {
		return nil, false, nil // 配置里换过 AK，旧令牌作废
	}
	now := time.Now()
	if !now.Before(tok.AccessExpAt) || needRenew(&tok, now) {
		return nil, false, nil
	}
	return toClientToken(inst, &tok), true, nil
}

// needRenew 判断是否提前续签：剩余时长低于总时长的 renewRatio，或低于 renewMinLeft，
// 两个阈值取宽者，避免把 TTL 配得很短时比例阈值形同不存在。
func needRenew(tok *cachedToken, now time.Time) bool {
	left := time.Until(tok.AccessExpAt)
	if left <= renewMinLeft {
		return true
	}
	if tok.AccessTotal <= 0 {
		return false
	}
	return left <= time.Duration(float64(tok.AccessTotal)*renewRatio)
}

func toClientToken(inst Collector_type, tok *cachedToken) *ClientToken {
	left := time.Until(tok.AccessExpAt)
	if left < 0 {
		left = 0
	}
	return &ClientToken{
		CollectorId: inst.Id,
		Name:        inst.Name,
		AccessToken: tok.Access,
		TokenType:   "Bearer",
		ExpiresIn:   int64(left.Seconds()),
		WsUrl:       inst.WsUrl,
		BaseUrl:     inst.BaseUrl,
	}
}

// acquire 拿一份新鲜令牌：优先用长令牌续签，长令牌不可用则 AK/SK 全量换发。
// 并发下用 Redis SETNX 串行化；等不到锁的协程在轮询到别人写好的结果后直接复用，
// 仍等不到就自己换发一次（宁可多发一次，也不让页面卡死在锁上）。
func acquire(ctx context.Context, inst Collector_type, force bool) (*cachedToken, error) {
	key := tokenKeyPrefix + inst.Id
	lockKey := lockKeyPrefix + inst.Id

	locked, err := redisrepo.Rdb.SetNX(ctx, lockKey, inst.AccessKey, lockTTL).Result()
	if err != nil {
		// Redis 异常：没有锁可用，直接换发（功能优先，重复签发无副作用）
		log.Printf("WARN 采集器令牌锁不可用，改为直接换发 | id=%s | err=%v", inst.Id, err)
		return issueAndCache(ctx, inst, key, force)
	}
	if !locked {
		deadline := time.Now().Add(lockWait)
		for time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(lockPoll):
			}
			if _, usable, err := cachedClientToken(inst); usable {
				return readCached(inst.Id)
			} else if err != nil {
				return nil, err
			}
		}
		log.Printf("WARN 等待采集器令牌锁超时，自行换发 | id=%s", inst.Id)
		return issueAndCache(ctx, inst, key, force)
	}
	defer func() {
		if err := redisrepo.Rdb.Del(ctx, lockKey).Err(); err != nil {
			log.Printf("WARN 释放采集器令牌锁失败 | id=%s | err=%v", inst.Id, err)
		}
	}()

	// 拿到锁后先复查：可能上一个持锁者刚刚写好
	if !force {
		if raw, err := redisrepo.Rdb.Get(ctx, key).Bytes(); err == nil {
			var tok cachedToken
			if json.Unmarshal(raw, &tok) == nil && tok.Access != "" &&
				tok.SubjectKey == inst.AccessKey && time.Now().Before(tok.AccessExpAt) && !needRenew(&tok, time.Now()) {
				return &tok, nil
			}
		}
	}
	return issueAndCache(ctx, inst, key, force)
}

// readCached 直接读回缓存值（不做到期判断），仅在等锁成功后用于返回。
func readCached(collectorId string) (*cachedToken, error) {
	raw, err := redisrepo.Rdb.Get(context.Background(), tokenKeyPrefix+collectorId).Bytes()
	if err != nil {
		return nil, err
	}
	var tok cachedToken
	if err := json.Unmarshal(raw, &tok); err != nil {
		return nil, fmt.Errorf("采集器令牌缓存内容异常: %w", err)
	}
	return &tok, nil
}

// issueAndCache 向采集器换发并写回 Redis。force 或长令牌缺失/已过期时走全量换发。
func issueAndCache(ctx context.Context, inst Collector_type, key string, force bool) (*cachedToken, error) {
	var prev *cachedToken
	if !force {
		if got, err := readCached(inst.Id); err == nil {
			prev = got
		}
	}

	accessTTL := inst.AccessTTL.String()
	refreshTTL := inst.RefreshTTL.String()
	refreshUsable := prev != nil && prev.Refresh != "" && prev.SubjectKey == inst.AccessKey && time.Now().Before(prev.RefreshExpAt)

	var req issueTokenRequest
	if refreshUsable {
		// 长换短：只要新的短令牌，长令牌保持不动（对端不会轮换它）
		noRefresh := false
		req = issueTokenRequest{
			AccessKey:        inst.AccessKey,
			Subject:          "api",
			AccessTokenTTL:   accessTTL,
			RenewToken:       prev.Refresh,
			WithRefreshToken: &noRefresh,
		}
	} else {
		req = issueTokenRequest{
			AccessKey:       inst.AccessKey,
			Subject:         "api",
			AccessTokenTTL:  accessTTL,
			RefreshTokenTTL: refreshTTL,
		}
	}

	res, err := IssueTokens(ctx, inst, req)
	if err != nil {
		// 长令牌可能已被采集器侧登出或删除：清掉缓存，下次自动回到 AK/SK 全量换发
		if refreshUsable {
			_ = DropToken(ctx, inst.Id)
		}
		return nil, err
	}

	now := time.Now()
	tok := cachedToken{
		Access:      res.AccessToken,
		Refresh:     res.RefreshToken,
		SubjectKey:  inst.AccessKey,
		AccessTotal: int64(inst.AccessTTL),
		AccessExpAt: now.Add(time.Duration(res.ExpiresIn) * time.Second),
	}
	if refreshUsable {
		tok.Refresh = prev.Refresh
		tok.RefreshExpAt = prev.RefreshExpAt
	} else if res.RefreshToken != "" {
		tok.RefreshExpAt = now.Add(time.Duration(res.RefreshExpires) * time.Second)
	}
	if tok.Access == "" {
		return nil, fmt.Errorf("采集服务未返回短令牌")
	}

	// 缓存寿命跟着长令牌走：长令牌没了这份缓存也就没有续签能力，让它一起过期
	cacheTTL := time.Until(tok.AccessExpAt)
	if !tok.RefreshExpAt.IsZero() {
		if until := time.Until(tok.RefreshExpAt); until > cacheTTL {
			cacheTTL = until
		}
	}
	if cacheTTL <= 0 {
		cacheTTL = time.Minute
	}

	data, err := json.Marshal(tok)
	if err != nil {
		return nil, fmt.Errorf("令牌序列化失败: %w", err)
	}
	if err := redisrepo.Rdb.Set(ctx, key, data, cacheTTL).Err(); err != nil {
		// 写缓存失败只影响下一次要重新换发，不影响本次返回
		log.Printf("WARN 写入采集器令牌缓存失败 | id=%s | err=%v", inst.Id, err)
	}
	return &tok, nil
}
