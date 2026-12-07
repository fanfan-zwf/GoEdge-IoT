package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-yaml/yaml"
)

const (
	Version = "v1.0.0"

	RFC_FAN = "2006-01-02 15:04:05.000000"
)

// Config_type 核心服务配置：仅保留登录/权限管理所需段落（APP / API / MYSQL / REDIS / LOG / RBAC）。
// 采集器的 Influxdb / Internal_Mqtt / ALARM / Config_Service 等业务段在此不适用，已移除。
type Config_type struct {
	APP struct {
		Version string `yaml:"version"` // 版本号
		SN      string `yaml:"sn"`      // 设备id
		Label   string `yaml:"label"`   // 标识符
	} `yaml:"APP"` // 程序主要参数

	API struct {
		Enable bool   `yaml:"enable"`
		Ip     string `yaml:"ip"`
		Post   uint16 `yaml:"post"`
		Header []struct {
			Key   string `yaml:"key"`
			Value string `yaml:"value"`
		} `yaml:"header"` // 跨域等响应头
	} `yaml:"API"` // 接口服务

	MYSQL struct {
		Dsn string `yaml:"dsn"`
	} `yaml:"MYSQL"` // 关系库

	REDIS struct {
		Ip       string `yaml:"ip"`
		Post     uint16 `yaml:"post"`
		Passwd   string `yaml:"passwd"`
		Database int    `yaml:"database"`
	} `yaml:"REDIS"` // 令牌会话 / 权限判定缓存

	LOG struct {
		Enable   bool   `yaml:"enable"`
		Path     string `yaml:"path"`
		CacheTTL uint   `yaml:"cacheTTL"`
		Flags    string `yaml:"flags"`
	} `yaml:"LOG"` // 运行日志落盘

	// RBAC 极简权限系统（主体复用 user_account=业务用户）。
	// 无启用/拦截开关——RBAC 恒开启并强制拦截，无权限一律 403；无超管旁路，
	// 管理员靠 super_admin 角色走真实权限链路（见 deploy/iot-user-server.sql）。
	RBAC struct {
		TTL time.Duration `yaml:"cache_ttl"` // 有效权限规则 Redis 缓存 TTL，过期后回源重建
	} `yaml:"RBAC"`

	// INTERNAL 服务间内部接口（供 Core / AI 等资源服务调用令牌校验 / 权限判定 / 日志写入）。
	// 调用方用 AK/SK 做 HMAC-SHA256 签名调 /internal/token 换取内部长短令牌，
	// 后续内部请求带短令牌（请求头 F-User-accountToken），过期用长令牌续签；
	// access_key / secret_key 为空则拒绝全部内部请求（fail-closed）。
	// clients 支持多个内部调用方（如 core-service / ai-service）：按请求头 AK 命中，
	// 换发的内部令牌在 Redis 里记录实际 AK，续签时沿用；留空则只认上面单对 AK/SK（向后兼容）。
	INTERNAL struct {
		Access_Key  string                 `yaml:"access_key"`  // 默认/旧版内部调用方 AK（如 core-service）
		Secret_Key  string                 `yaml:"secret_key"`  // 对应 SK，HMAC 验签用
		Access_TTL  time.Duration          `yaml:"access_ttl"`  // 内部短令牌有效期
		Refresh_TTL time.Duration          `yaml:"refresh_ttl"` // 内部长令牌有效期
		Clients     []Internal_Client_type `yaml:"clients"`     // 多内部客户端（可选）
	} `yaml:"INTERNAL"`
}

// Internal_Client_type 单个内部调用方凭证。
type Internal_Client_type struct {
	Name       string `yaml:"name"`
	Access_Key string `yaml:"access_key"`
	Secret_Key string `yaml:"secret_key"`
}

// Internal_Credential 按 AK 取对应 SK：先查 clients，未命中再回落旧单对配置。
func Internal_Credential(ak string) (string, bool) {
	ak = strings.TrimSpace(ak)
	if ak == "" {
		return "", false
	}
	for _, c := range Config.INTERNAL.Clients {
		if strings.TrimSpace(c.Access_Key) == ak {
			sk := strings.TrimSpace(c.Secret_Key)
			return sk, sk != ""
		}
	}
	if ak == strings.TrimSpace(Config.INTERNAL.Access_Key) {
		sk := strings.TrimSpace(Config.INTERNAL.Secret_Key)
		return sk, sk != ""
	}
	return "", false
}

var Config Config_type

// ConfigFilePath 配置文件路径（相对程序工作目录）
const ConfigFilePath = "configs/config.yaml"

func init() {
	loadConfig()
	init_log()
}

// loadConfig 加载配置文件：先置程序内默认值，再用 yaml 覆盖，最后校验版本。
func loadConfig() {
	data, err := os.ReadFile(ConfigFilePath)
	if err != nil {
		log.Panic("ERR", "读取配置文件错误", err)
		return
	}

	// API 默认值（用户服务端口，错开采集器 8103 / Core 8104）
	Config.API.Ip = "0.0.0.0"
	Config.API.Post = 8105

	// RBAC 默认值：有效权限规则 Redis 缓存 30 分钟
	Config.RBAC.TTL = 30 * time.Minute

	// INTERNAL 默认值：内部短令牌 15 分钟、长令牌 7 天
	Config.INTERNAL.Access_TTL = 15 * time.Minute
	Config.INTERNAL.Refresh_TTL = 168 * time.Hour

	// LOG 默认值
	Config.LOG.Path = "./logs"
	Config.LOG.CacheTTL = 30
	Config.LOG.Flags = "Ldate Lmicroseconds Llongfile"

	err = yaml.Unmarshal(data, &Config)
	if err != nil {
		log.Panic("ERR", "解析配置文件错误", err)
		return
	}

	if err := checkAppVersion(Config.APP.Version); err != nil {
		log.Panic("ERR", err)
		return
	}

}

// leadingInt 取出字符串开头的十进制数字，遇到非数字即结束，
// 因此允许修订号/预发布后缀（如 "0"、"12-rc1"）；无开头数字或溢出返回 ok=false。
func leadingInt(s string) (int, bool) {
	s = strings.TrimSpace(s)

	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}

	n, err := strconv.Atoi(s[:end])
	if err != nil { // 位数过多导致溢出
		return 0, false
	}
	return n, true
}

// parseMinor 提取版本号的前两段（主版本.次版本）。段数不限，第三段往后的修订号忽略；
// 至少两段且每段非空、前两段以数字开头，否则判非法。
func parseMinor(v string) (major, minor int, ok bool) {
	s := strings.TrimSpace(v)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")

	parts := strings.Split(s, ".")
	if len(parts) < 2 {
		return 0, 0, false
	}
	for _, p := range parts {
		if strings.TrimSpace(p) == "" {
			return 0, 0, false
		}
	}

	major, ok = leadingInt(parts[0])
	if !ok {
		return 0, 0, false
	}
	minor, ok = leadingInt(parts[1])
	if !ok {
		return 0, 0, false
	}
	return major, minor, true
}

// checkAppVersion 校验配置 APP.version 与内置 Version 是否兼容：主/次版本号必须一致，修订号及之后不要求。
func checkAppVersion(cfgVersion string) error {
	if strings.TrimSpace(cfgVersion) == "" {
		return fmt.Errorf("配置文件缺少 APP.version（软件版本 %s，请填写与之匹配的配置版本）", Version)
	}

	sMajor, sMinor, ok := parseMinor(Version)
	if !ok {
		return fmt.Errorf("软件版本号格式非法: %s", Version)
	}
	cMajor, cMinor, ok := parseMinor(cfgVersion)
	if !ok {
		return fmt.Errorf("配置文件 APP.version 格式非法: %s（至少两段且以数字开头，如 vX.Y / vX.Y.Z）", cfgVersion)
	}

	if sMajor != cMajor || sMinor != cMinor {
		return fmt.Errorf("配置文件版本 %s 与软件版本 %s 不兼容，主/次版本号必须一致（本软件接受 %d.%d.x 的配置）",
			cfgVersion, Version, sMajor, sMinor)
	}

	return nil
}
