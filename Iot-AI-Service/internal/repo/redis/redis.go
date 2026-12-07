/*
 * 日期: 2026.12.07
 * 作用: Redis 连接初始化。AI 服务只把 Redis 用于「限流计数」与「生成中并发锁」
 *       （db 7 与 Core 的 5、用户服务的 6 隔离），不存任何会话真相：
 *       会话与消息全部落 MySQL，Redis 故障时限流 fail-open（放行并记 WARN）。
 */

package redis

import (
	"ai/internal/config"

	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// ctx 包级背景上下文（与 Core 口径一致）
var ctx = context.Background()

var Rdb *redis.Client

func Init_rdb(Addr string, Passwd string, Database int) {
	Rdb = redis.NewClient(&redis.Options{
		Addr:     Addr,
		Password: Passwd,
		DB:       Database,
	})

	if _, err := Rdb.Ping(ctx).Result(); err != nil {
		panic("连接失败: " + err.Error())
	}
}

// Close 关闭 Redis 连接池，供优雅退出调用；未初始化时安全返回。
func Close() error {
	if Rdb == nil {
		return nil
	}
	return Rdb.Close()
}

func init() {
	Config := config.Config

	Init_rdb(
		fmt.Sprintf("%s:%d", Config.REDIS.Ip, Config.REDIS.Post),
		Config.REDIS.Passwd,
		Config.REDIS.Database,
	)
}
