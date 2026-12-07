/*
 * 日期: 2026.12.07
 * 作用: MySQL 连接初始化（连接池参数 + 启动 Ping + 只读结构比对）。
 */

package mysql

import (
	"ai/internal/config"

	"context"
	"database/sql"
	"log"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

var DB *sql.DB

func Init_sql(dsn string) error {
	var err error
	DB, err = sql.Open("mysql", dsn)
	if err != nil {
		return err
	}

	// 连接池配置：AI 服务的并发主要来自 SSE 长连接内的零星落库，
	// 池子比 Core 略小即可；不配置会打爆 MySQL max_connections、频繁重建握手。
	DB.SetMaxOpenConns(10)                  // 并发打开的最大连接数
	DB.SetMaxIdleConns(5)                   // 保留的空闲连接数
	DB.SetConnMaxLifetime(time.Hour)        // 连接最长存活，小于 MySQL wait_timeout
	DB.SetConnMaxIdleTime(10 * time.Minute) // 空闲超时回收，低负载时释放资源

	// 带超时的实际验证连接（sql.Open 不建连，Ping 才是真连接；无超时会永久阻塞启动）
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := DB.PingContext(ctx); err != nil {
		return err
	}

	return nil
}

func Example() *sql.DB {
	return DB
}

// Close 关闭 MySQL 连接池，供优雅退出调用；未初始化时安全返回。
func Close() error {
	if DB == nil {
		return nil
	}
	return DB.Close()
}

func init() {
	Config := config.Config

	err := Init_sql(Config.MYSQL.Dsn)
	if err != nil {
		log.Print("ERROR ", err)
		panic(err)
	}

	// 只读比对表结构：程序不建表、不加列、不改表，差异一律打日志后 panic
	CheckSqlStructure()
}
