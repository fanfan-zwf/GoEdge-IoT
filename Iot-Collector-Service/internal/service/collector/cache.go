/*
* 日期: 2026.11.24
* 作者: 范范zwf
* 作用: 通用 bigcache 缓存封装
*       提供统一的缓存接口，供报警配置缓存、点位实时值缓存等模块使用
*       利用 bigcache 的分片锁和预分配 []byte 存储，避免 GC 毛刺
 */

package collector

import (
	"time"

	"github.com/allegro/bigcache/v3"
)

// Cache 通用缓存接口
// 提供 Get/Set/Delete/Len/Range/Clear 操作，底层使用 bigcache 实现
type Cache interface {
	// Get 获取缓存值
	// 传入：key — 缓存键
	// 返回：值字节切片 + nil，或 nil + error（未命中或出错）
	Get(key string) ([]byte, error)

	// Set 设置缓存值
	// 传入：key — 缓存键；value — 值字节切片；ttl — 过期时长（0=使用全局 TTL）
	// 返回：error（成功时为 nil）
	Set(key string, value []byte, ttl time.Duration) error

	// Delete 删除缓存
	// 传入：key — 缓存键
	// 返回：error（成功时为 nil）
	Delete(key string) error

	// Len 返回缓存条目数量
	Len() int

	// Range 遍历所有条目
	// 传入：fn — 回调函数，接收 key 和 value；返回 false 停止遍历
	Range(fn func(key string, value []byte) bool)

	// Clear 清空所有缓存
	Clear() error
}

// bigCacheWrapper bigcache 的封装实现
type bigCacheWrapper struct {
	cache *bigcache.BigCache
}

// NewCache 创建新的缓存实例
// 传入：shards — 分片数（建议根据数据量调整，小数据量用 16-64，大数据量用 256-1024）；lifeWindow — 全局过期时长（0=永不过期）；cleanWindow — 清理间隔
// 返回：Cache 接口实例 + error
func NewCache(shards int, lifeWindow, cleanWindow time.Duration) (Cache, error) {
	config := bigcache.DefaultConfig(lifeWindow)
	config.Shards = shards
	config.StatsEnabled = false
	config.CleanWindow = cleanWindow
	config.Verbose = false // 关闭详细日志

	cache, err := bigcache.NewBigCache(config)
	if err != nil {
		return nil, err
	}
	return &bigCacheWrapper{cache: cache}, nil
}

// CacheShardConfig 分片配置
type CacheShardConfig struct {
	Threshold int // 条目数阈值
	Shards    int // 对应的分片数
}

// DefaultShardConfigs 默认分片配置（从小到大），可直接修改调整
var DefaultShardConfigs = []CacheShardConfig{
	{Threshold: 0, Shards: 16},         // < 1000 条
	{Threshold: 1000, Shards: 32},      // 1000+ 条
	{Threshold: 5000, Shards: 64},      // 5000+ 条
	{Threshold: 10000, Shards: 128},    // 1万+ 条
	{Threshold: 50000, Shards: 256},    // 5万+ 条
	{Threshold: 100000, Shards: 512},   // 10万+ 条
	{Threshold: 500000, Shards: 1024},  // 50万+ 条
	{Threshold: 1000000, Shards: 2048}, // 100万+ 条
}

// NewCacheForSize 根据数据量自动选择分片数创建缓存实例
// 传入：itemCount — 预期条目数量；lifeWindow — 全局过期时长；cleanWindow — 清理间隔
// 分片数按 DefaultShardConfigs 自动匹配，可直接修改该变量调整
// 返回：Cache 接口实例 + error
func NewCacheForSize(itemCount int, lifeWindow, cleanWindow time.Duration) (Cache, error) {
	shards := DefaultShardConfigs[0].Shards
	for _, c := range DefaultShardConfigs {
		if itemCount >= c.Threshold {
			shards = c.Shards
		}
	}
	return NewCache(shards, lifeWindow, cleanWindow)
}

// Get 获取缓存值
func (w *bigCacheWrapper) Get(key string) ([]byte, error) {
	return w.cache.Get(key)
}

// Set 设置缓存值
// 注意：bigcache 的 TTL 是全局的，这里的 ttl 参数被忽略，使用创建时的 lifeWindow
func (w *bigCacheWrapper) Set(key string, value []byte, ttl time.Duration) error {
	return w.cache.Set(key, value)
}

// Delete 删除缓存
func (w *bigCacheWrapper) Delete(key string) error {
	return w.cache.Delete(key)
}

// Len 返回缓存条目数量
func (w *bigCacheWrapper) Len() int {
	return w.cache.Len()
}

// Range 遍历所有条目
func (w *bigCacheWrapper) Range(fn func(key string, value []byte) bool) {
	iter := w.cache.Iterator()
	for iter.SetNext() {
		entry, err := iter.Value()
		if err != nil {
			continue
		}
		if !fn(entry.Key(), entry.Value()) {
			break
		}
	}
}

// Clear 清空所有缓存
func (w *bigCacheWrapper) Clear() error {
	return w.cache.Reset()
}
