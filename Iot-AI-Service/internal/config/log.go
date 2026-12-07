/*
 * 日期: 2026.12.07
 * 作用: 运行日志落盘（精确去重 + 按天轮转）。
 *
 *       与 Core / 用户服务同一实现口径：标准库 log 包同时写 stdout 与按天文件
 *       （logs/YYYY-MM-DD.log），冷却期内完全相同的消息只留一条（把时间戳、路径、
 *       IP、端口、数字归一化后比对），避免刷屏日志把磁盘写满；
 *       超过 LOG.cacheTTL 天的日志文件在启动时清理。
 */

package config

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// cacheEntry 一条去重缓存：最近一次出现的时间与重复次数。
type cacheEntry struct {
	timestamp   time.Time
	count       int    // 重复次数
	lastMessage string // 原始消息（用于调试）
}

// DedupDailyLogger 按天轮转 + 冷却期去重的文件日志器，实现 io.Writer。
type DedupDailyLogger struct {
	mu          sync.Mutex
	logDir      string
	prefix      string
	currentFile *os.File
	currentDate string
	cooldown    time.Duration // 去重冷却时间
	patternMap  map[string]*regexp.Regexp

	cache         map[string]cacheEntry
	cacheMutex    sync.RWMutex
	cacheTTL      time.Duration
	cleanupTicker *time.Ticker
	stopChan      chan struct{}
}

// NewDedupDailyLogger 创建日志器。目录创建失败只告警不阻断：
// 文件日志不可用时仍要保留 stdout，否则现场故障时无任何可观测手段。
func NewDedupDailyLogger(logDir, prefix string, cacheTTL time.Duration) *DedupDailyLogger {
	if err := os.MkdirAll(logDir, 0755); err != nil {
		log.Printf("ERROR 日志目录创建失败: %v, 路径【%s】, 文件日志将不可用", err, logDir)
	}

	// 预编译常见日志模式（归一化用：不同请求的同类日志视为重复）
	patterns := map[string]*regexp.Regexp{
		"timestamp":  regexp.MustCompile(`\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}\.\d+`),
		"filepath":   regexp.MustCompile(`/[^ ]+\.go:\d+`),
		"ip_address": regexp.MustCompile(`\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}`),
		"port":       regexp.MustCompile(`:\d{1,5}`),
		"any_number": regexp.MustCompile(`\b\d+\b`),
	}

	logger := &DedupDailyLogger{
		logDir:     logDir,
		prefix:     prefix,
		cooldown:   cacheTTL,
		patternMap: patterns,
		cache:      make(map[string]cacheEntry),
		cacheTTL:   cacheTTL,
		stopChan:   make(chan struct{}),
	}

	logger.startCacheCleanup()
	return logger
}

// startCacheCleanup 每 5 分钟清理一次过期的去重缓存。
func (d *DedupDailyLogger) startCacheCleanup() {
	d.cleanupTicker = time.NewTicker(5 * time.Minute)
	go func() {
		for {
			select {
			case <-d.cleanupTicker.C:
				d.cleanupExpiredCache()
			case <-d.stopChan:
				return
			}
		}
	}()
}

// cleanupExpiredCache 删除冷却期已过的缓存条目，避免 map 无限增长。
func (d *DedupDailyLogger) cleanupExpiredCache() {
	d.cacheMutex.Lock()
	defer d.cacheMutex.Unlock()

	now := time.Now()
	for key, entry := range d.cache {
		if now.Sub(entry.timestamp) > d.cacheTTL {
			delete(d.cache, key)
		}
	}
}

// getFilename 当前日期的日志文件名。
func (d *DedupDailyLogger) getFilename(date string) string {
	return filepath.Join(d.logDir, fmt.Sprintf("%s%s.log", d.prefix, date))
}

// rotate 跨天时切换日志文件。
func (d *DedupDailyLogger) rotate() error {
	today := time.Now().Format("2006-01-02")

	if d.currentFile != nil && d.currentDate == today {
		return nil
	}
	if d.currentFile != nil {
		d.currentFile.Close()
	}

	f, err := os.OpenFile(d.getFilename(today), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	d.currentFile = f
	d.currentDate = today
	return nil
}

// normalizeMessage 把时间戳 / 文件路径 / IP / 端口 / 数字统一替换为占位符，
// 使"同一条日志的不同次打印"归一成同一 key 用于去重。
func (d *DedupDailyLogger) normalizeMessage(msg string) string {
	for _, pattern := range []string{
		"timestamp", "filepath", "ip_address", "port", "any_number",
	} {
		if re, ok := d.patternMap[pattern]; ok {
			msg = re.ReplaceAllString(msg, "["+strings.ToUpper(pattern)+"]")
		}
	}
	return strings.Join(strings.Fields(msg), " ")
}

// isDuplicate 冷却期内是否已打过同一条日志；首次出现登记进缓存。
func (d *DedupDailyLogger) isDuplicate(msg string) bool {
	normalized := d.normalizeMessage(msg)
	now := time.Now()

	d.cacheMutex.Lock()
	defer d.cacheMutex.Unlock()

	if entry, exists := d.cache[normalized]; exists {
		if now.Sub(entry.timestamp) <= d.cooldown {
			d.cache[normalized] = cacheEntry{timestamp: now, count: entry.count + 1, lastMessage: msg}
			return true
		}
		delete(d.cache, normalized) // 超过冷却期，旧条目作废
	}

	d.cache[normalized] = cacheEntry{timestamp: now, count: 1, lastMessage: msg}
	return false
}

// Write 实现 io.Writer：重复消息直接吞掉，其余按天落盘。
func (d *DedupDailyLogger) Write(p []byte) (n int, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.isDuplicate(string(bytes.TrimSpace(p))) {
		return len(p), nil
	}
	if err := d.rotate(); err != nil {
		return 0, err
	}
	if _, err := d.currentFile.Write(p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// CleanupOldLogs 删除文件名日期早于 retentionDays 的日志文件；解析不出日期的按修改时间判断。
func (d *DedupDailyLogger) CleanupOldLogs(retentionDays int) {
	files, err := os.ReadDir(d.logDir)
	if err != nil {
		return
	}

	cutoffTime := time.Now().Add(-time.Duration(retentionDays) * 24 * time.Hour)
	for _, file := range files {
		if file.IsDir() {
			continue
		}

		filename := file.Name()
		if !strings.HasPrefix(filename, d.prefix) || !strings.HasSuffix(filename, ".log") {
			continue
		}

		dateStr := strings.TrimSuffix(strings.TrimPrefix(filename, d.prefix), ".log")
		var logDate time.Time
		for _, layout := range []string{"2006-01-02", "20060102", "2006_01_02"} {
			if t, err := time.Parse(layout, dateStr); err == nil {
				logDate = t
				break
			}
		}
		if logDate.IsZero() {
			if info, err := file.Info(); err == nil {
				logDate = info.ModTime()
			} else {
				continue
			}
		}

		if logDate.Before(cutoffTime) {
			os.Remove(filepath.Join(d.logDir, filename))
		}
	}
}

// Close 停止清理协程并关闭当前文件，供进程退出调用。
func (d *DedupDailyLogger) Close() error {
	if d.cleanupTicker != nil {
		d.cleanupTicker.Stop()
		close(d.stopChan)
	}
	if d.currentFile != nil {
		return d.currentFile.Close()
	}
	return nil
}

// init_log 初始化日志落盘（由 config.init() 调用）。
func init_log() {
	if !Config.LOG.Enable {
		return
	}

	// 将字符串标志转换为 log.Lflags
	var flags int
	for _, flag := range strings.Fields(Config.LOG.Flags) {
		switch flag {
		case "date", "Ldate":
			flags |= log.Ldate
		case "time", "Ltime":
			flags |= log.Ltime
		case "microseconds", "Lmicroseconds":
			flags |= log.Lmicroseconds
		case "longfile", "Llongfile":
			flags |= log.Llongfile
		case "shortfile", "Lshortfile":
			flags |= log.Lshortfile
		case "UTC", "LUTC":
			flags |= log.LUTC
		case "msgprefix", "Lmsgprefix":
			flags |= log.Lmsgprefix
		}
	}

	logger := NewDedupDailyLogger(Config.LOG.Path, "", time.Duration(Config.LOG.CacheTTL)*time.Second)
	logger.CleanupOldLogs(int(Config.LOG.CacheTTL))

	// stdout 与文件双写：前台调试看 stdout，现场排障看 logs/日期.log
	log.SetOutput(io.MultiWriter(os.Stdout, logger))
	log.SetFlags(flags)
}
