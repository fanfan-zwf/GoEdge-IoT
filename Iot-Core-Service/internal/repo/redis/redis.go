package redis

import (
	"core/internal/config"

	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// ctx 包级上下文：采集器定义在队列模块，核心服务无队列，故在此提供背景上下文。
var ctx = context.Background()

var Rdb *redis.Client

func Init_rdb(Addr string, Passwd string, Database int) {

	Rdb = redis.NewClient(&redis.Options{
		Addr:     Addr,
		Password: Passwd,   // 密码为空
		DB:       Database, // 使用默认数据库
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

// key搜索
func Redis_scanKeys(pattern string, count int64) ([]string, error) {
	var allKeys []string
	var cursor uint64
	var totalIterations int

	for {
		// 执行SCAN命令
		keys, nextCursor, err := Rdb.Scan(ctx, cursor, pattern, count).Result()
		if err != nil {
			return nil, fmt.Errorf("SCAN命令执行失败: %w", err)
		}

		allKeys = append(allKeys, keys...)
		totalIterations++

		// 检查是否完成遍历 (游标为0表示结束)
		if nextCursor == 0 {
			break
		}

		// 更新游标，继续下一次迭代
		cursor = nextCursor

		// 安全措施：避免意外无限循环
		if totalIterations > 1000 {
			return nil, fmt.Errorf("超过最大迭代次数，可能陷入无限循环")
		}
	}

	return allKeys, nil
}
