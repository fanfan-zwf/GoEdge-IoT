/*
* 日期: 2026.12.07
* 作用: 问答限流与「生成中」并发锁。
*
*       限流：每用户每分钟 N 次（Redis INCR + 90s 过期），键按分钟分桶，
*       自然滚动、无需额外清理。并发锁：同一会话同时只允许一条回答在生成，
*       避免连点造成多路 SSE 抢同一会话；不同会话可并行（切走后台继续）。
*       两处都对 Redis 故障 fail-open：记 WARN 并放行，宁可少限流也不能让问答整体不可用。
 */
package redis

import (
	"fmt"
	"log"
	"time"
)

// 限流与并发锁的键前缀 / TTL（协议级常量）
const (
	keyChatRPMFormat  = "ai:chat:rpm:%d:%d"  // uid, unixMinute
	keyChatBusyFormat = "ai:chat:busy:%d:%d" // uid, conversationID
	keyShareRPMFormat = "ai:share:rpm:%s:%d" // ip, unixMinute
	rpmKeyTTL         = 90 * time.Second     // 分钟桶多留 30s，避免边界丢计数
	busyLockTTL       = 300 * time.Second    // 需大于 AGENT.total_timeout（240s），留 60s 余量
)

// Chat_Rate_Limit 每分钟问答计数 +1，返回是否仍在配额内。
// Redis 故障时 fail-open（返回 allowed=true, count=0, err!=nil），由调用方记 WARN。
func Chat_Rate_Limit(userID uint64, perMinute int) (allowed bool, count int64, err error) {
	if perMinute <= 0 {
		return true, 0, nil
	}

	key := fmt.Sprintf(keyChatRPMFormat, userID, time.Now().Unix()/60)
	cnt, err := Rdb.Incr(ctx, key).Result()
	if err != nil {
		return true, 0, err
	}
	if cnt == 1 {
		// 首次命中该分钟桶才设置过期：INCR 与 EXPIRE 非原子，
		// 极端情况下漏设只影响一个桶，90s 后由下次请求重建。
		if err := Rdb.Expire(ctx, key, rpmKeyTTL).Err(); err != nil {
			log.Printf("WARN 问答限流键设置过期失败 key=%s: %v", key, err)
		}
	}
	return cnt <= int64(perMinute), cnt, nil
}

// Share_View_Rate_Limit 匿名分享查看按 IP 每分钟限流（防枚举探测），fail-open。
func Share_View_Rate_Limit(ip string, perMinute int) (allowed bool, count int64, err error) {
	if perMinute <= 0 {
		return true, 0, nil
	}

	key := fmt.Sprintf(keyShareRPMFormat, ip, time.Now().Unix()/60)
	cnt, err := Rdb.Incr(ctx, key).Result()
	if err != nil {
		return true, 0, err
	}
	if cnt == 1 {
		if err := Rdb.Expire(ctx, key, rpmKeyTTL).Err(); err != nil {
			log.Printf("WARN 分享查看限流键设置过期失败 key=%s: %v", key, err)
		}
	}
	return cnt <= int64(perMinute), cnt, nil
}

// Chat_Busy_Lock_Acquire 尝试占用会话级「生成中」锁（SET NX EX）。
// 返回 true 表示抢占成功，后台任务结束必须 Release；Redis 故障 fail-open（返回 true）。
func Chat_Busy_Lock_Acquire(userID, conversationID uint64) (bool, error) {
	key := fmt.Sprintf(keyChatBusyFormat, userID, conversationID)
	ok, err := Rdb.SetNX(ctx, key, time.Now().Unix(), busyLockTTL).Result()
	if err != nil {
		return true, err
	}
	return ok, nil
}

// Chat_Busy_Lock_Release 释放会话级「生成中」锁；锁已过期或 Redis 故障都只记日志。
func Chat_Busy_Lock_Release(userID, conversationID uint64) {
	key := fmt.Sprintf(keyChatBusyFormat, userID, conversationID)
	if err := Rdb.Del(ctx, key).Err(); err != nil {
		log.Printf("WARN 释放问答并发锁失败 key=%s: %v", key, err)
	}
}
