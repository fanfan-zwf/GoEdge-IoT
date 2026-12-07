/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 萤石代理层单例初始化（按配置构造 Cipher / TokenManager / TreeService）。
*
*       设计依据《组态平台萤石云视频接入设计文档》第 3/4 章：
*         · 主密钥只来自配置 EZVIZ.secretKey：不落库、不下发、不进日志；
*         · 未启用或未配置主密钥时接口统一返回 501「未配置」，其他模块不受影响；
*         · token / 设备树缓存都是进程内的，这里只建一份，handler 直接用。
*       Init 由 handler.Web 在注册路由前调用一次（sync.Once 幂等）。
 */
package ezviz

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"

	"core/internal/config"
)

// ErrUnconfigured 模块未启用 / 未配置主密钥：接口层统一映射 501。
var ErrUnconfigured = errors.New("萤石云未配置（EZVIZ.enable=false 或 EZVIZ.secretKey 为空）")

var (
	// SecretCipher appSecret 加解密器；未配置主密钥时为 nil（保存账号 / 换取 token 会返回 5002）。
	SecretCipher *Cipher
	// Tokens 账号级 token 管理器（进程内单例）
	Tokens *TokenManager
	// Trees 设备 / 通道树服务（进程内单例，自带短 TTL 缓存）
	Trees *TreeService

	initOnce          sync.Once
	initErr           error
	enabled           bool
	defaultDomain     string
	lazyLoadThreshold int
)

// Init 按配置初始化代理层单例；重复调用只生效一次（返回首次结果）。
func Init() error {
	initOnce.Do(func() {
		cfg := config.Config.EZVIZ
		enabled = cfg.Enable
		lazyLoadThreshold = cfg.LazyLoadThreshold

		if d, err := NormalizeDomain(cfg.DefaultDomain, ""); err == nil {
			defaultDomain = d
		} else {
			defaultDomain = "https://open.ys7.com"
			log.Printf("WARN 萤石默认域名非法(%v)，回落到 %s", err, defaultDomain)
		}

		if enabled {
			if key := strings.TrimSpace(cfg.SecretKey); key != "" {
				c, err := NewCipher(key)
				if err != nil {
					// 密钥非法只影响萤石模块：记录下来，接口层按 501 拒绝
					initErr = fmt.Errorf("EZVIZ.secretKey 非法: %w", err)
					log.Printf("ERROR 萤石加密密钥初始化失败: %v", err)
				} else {
					SecretCipher = c
				}
			} else {
				log.Print("WARN 萤石云未配置 secretKey，相关接口返回 501")
			}
		}

		// 单例始终构造：未配置时 Cipher 为 nil，取 token 的动作会返回 5002，
		// 不会因为空指针把进程带倒。
		Tokens = NewTokenManager(SecretCipher, cfg.TokenRefreshThreshold, cfg.RequestTimeout,
			cfg.TokenFailureCooldown, cfg.TokenRetryLimit)
		Trees = NewTreeService(Tokens, cfg.DeviceCacheTTL)

		if initErr == nil && enabled && SecretCipher != nil {
			log.Printf("INFO 萤石云代理已启用（domain=%s, 树缓存=%s）", defaultDomain, cfg.DeviceCacheTTL)
		}
	})
	return initErr
}

// Ready 判断模块是否可用：未启用 / 未配置主密钥 / 密钥非法时返回错误（接口层 501）。
func Ready() error {
	if err := Init(); err != nil {
		return err
	}
	if !enabled || SecretCipher == nil {
		return ErrUnconfigured
	}
	return nil
}

// Enabled 萤石模块是否在配置中启用（不看主密钥）
func Enabled() bool {
	_ = Init()
	return enabled
}

// DefaultDomain 配置里的开放平台默认域名（已归一）
func DefaultDomain() string {
	_ = Init()
	return defaultDomain
}

// LazyLoadThreshold 设备数超过该值时前端切两级懒加载
func LazyLoadThreshold() int {
	_ = Init()
	return lazyLoadThreshold
}
