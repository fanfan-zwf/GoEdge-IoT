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

	// USER_API 用户服务（Iot-User-Service）内部接口。
	// Core 拆分后不再直连用户库 / 会话 Redis：令牌校验、RBAC 判定与操作日志落库
	// 全部通过该地址的 /api/v1.0/internal/* 接口完成。凭证只用 AK/SK：
	// 用 HMAC 签名调 /internal/token 换取内部长短令牌，不存任何静态共享令牌。
	USER_API struct {
		BaseURL   string        `yaml:"base_url"`   // 用户服务地址，如 http://127.0.0.1:8105
		AccessKey string        `yaml:"access_key"` // 内部调用方 AK（与用户服务 INTERNAL.access_key 一致）
		SecretKey string        `yaml:"secret_key"` // 对应 SK（与用户服务 INTERNAL.secret_key 一致，HMAC 验签）
		Timeout   time.Duration `yaml:"timeout"`    // 单次内部调用超时
	} `yaml:"USER_API"`

	// RUSTFS 对象存储（媒体文件）。RustFS 走 S3 兼容协议，用 minio-go 接入。
	// 媒体元数据不落 MySQL，列表直接扫桶；上传/下载走预签名 URL 由浏览器直连存储，
	// 因此 Endpoint（后端侧）与 PublicEndpoint（浏览器侧）可能不同。
	// enable=false 时相关接口直接返回错误，登录/RBAC 不受影响。
	RUSTFS struct {
		Enable         bool          `yaml:"enable"`         // 关闭后媒体接口不可用
		Endpoint       string        `yaml:"endpoint"`       // S3 API 地址（后端可达），host:port，不带 scheme
		PublicEndpoint string        `yaml:"publicEndpoint"` // 浏览器可达的对外地址；留空则由 Core 代理字节流
		AccessKey      string        `yaml:"accessKey"`
		SecretKey      string        `yaml:"secretKey"`
		Bucket         string        `yaml:"bucket"`
		Region         string        `yaml:"region"`
		UseSSL         bool          `yaml:"useSSL"`        // 是否 https
		PathStyle      bool          `yaml:"pathStyle"`     // 路径式寻址，RustFS/MinIO 一般需要 true
		Prefix         string        `yaml:"prefix"`        // 受管根前缀，所有对象 key 必须落在其下
		CreateBucket   bool          `yaml:"createBucket"`  // 桶不存在时自动创建
		PresignTTL     time.Duration `yaml:"presignTTL"`    // 预签名 URL 有效期
		ListMaxKeys    int           `yaml:"listMaxKeys"`   // 单次列桶上限
		MaxUploadSize  ByteSize      `yaml:"maxUploadSize"` // 单文件上限，可写 "100MB" 这类容量字符串，也可直接写字节数
	} `yaml:"RUSTFS"`

	// TIANDITU 天地图浏览器 JS API 参数。
	// 浏览器端只认单个 tk（浏览器密钥），由 Core 的 /config/scada/map/token 下发；
	// tk 会明文出现在前端，必须在天地图控制台绑域名白名单。
	// map_scene.tk 可做单图覆盖，为空时回落此处。
	TIANDITU struct {
		Enable  bool   `yaml:"enable"`  // 关闭后 map/token 返回未配置，页面给阻断提示
		Tk      string `yaml:"tk"`      // 浏览器密钥
		ApiUrl  string `yaml:"apiUrl"`  // JS API 地址（不带查询参数）
		Version string `yaml:"version"` // JS API 版本
	} `yaml:"TIANDITU"`

	// EZVIZ 萤石云开放平台代理（见《组态平台萤石云视频接入设计文档》）。
	// appSecret 以 AES-256-GCM 加密存库，密钥只来自本配置：不落库、不下发、不进日志；
	// 更换 SecretKey 会导致已存密文不可解，需要重新录入账号。
	// 设备 / 通道不建台账：按账号做进程内短 TTL 缓存，过期重新拉取。
	EZVIZ struct {
		Enable                bool          `yaml:"enable"`                // 关闭后 ezviz 接口统一返回未配置
		DefaultDomain         string        `yaml:"defaultDomain"`         // 开放平台默认域名
		SecretKey             string        `yaml:"secretKey"`             // AES 主密钥（不落库、不下发）
		TokenRefreshThreshold time.Duration `yaml:"tokenRefreshThreshold"` // 剩余有效期低于该值主动换 token
		RequestTimeout        time.Duration `yaml:"requestTimeout"`        // 单次代理萤石请求超时
		DeviceCacheTTL        time.Duration `yaml:"deviceCacheTTL"`        // 设备 / 通道树缓存 TTL
		TokenFailureCooldown  time.Duration `yaml:"tokenFailureCooldown"`  // 换取失败后的熔断时长
		TokenRetryLimit       int           `yaml:"tokenRetryLimit"`       // token 失效后重取并重试业务请求次数
		LazyLoadThreshold     int           `yaml:"lazyLoadThreshold"`     // 设备数超过该值时前端切两级懒加载
	} `yaml:"EZVIZ"`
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

	// API 默认值（核心资源服务端口，错开采集器 8103 / 用户服务 8105）
	Config.API.Ip = "0.0.0.0"
	Config.API.Post = 8104

	// USER_API 默认值：本机用户服务，超时 5s
	Config.USER_API.BaseURL = "http://127.0.0.1:8105"
	Config.USER_API.Timeout = 5 * time.Second

	// LOG 默认值
	Config.LOG.Path = "./logs"
	Config.LOG.CacheTTL = 30
	Config.LOG.Flags = "Ldate Lmicroseconds Llongfile"

	// RUSTFS 默认值：本地单机 RustFS（S3 API 默认 9000 端口），路径式寻址
	Config.RUSTFS.Endpoint = "127.0.0.1:9000"
	Config.RUSTFS.Bucket = "media"
	Config.RUSTFS.Region = "us-east-1"
	Config.RUSTFS.PathStyle = true
	Config.RUSTFS.CreateBucket = true
	Config.RUSTFS.Prefix = "media/"
	Config.RUSTFS.PresignTTL = 15 * time.Minute
	Config.RUSTFS.ListMaxKeys = 200
	Config.RUSTFS.MaxUploadSize = defaultMaxUploadSize

	// TIANDITU 默认值：官方 JS API 4.0；tk 必须由部署方填写，留空时 token 接口返回未配置
	Config.TIANDITU.Enable = true
	Config.TIANDITU.ApiUrl = "https://api.tianditu.gov.cn/api"
	Config.TIANDITU.Version = "4.0"

	// EZVIZ 默认值：token 总有效期 7 天，剩余不足 24h 主动刷新；
	// secretKey 必须由部署方填写，留空时 ezviz 接口返回未配置，不影响其他模块。
	Config.EZVIZ.Enable = true
	Config.EZVIZ.DefaultDomain = "https://open.ys7.com"
	Config.EZVIZ.TokenRefreshThreshold = 24 * time.Hour
	Config.EZVIZ.RequestTimeout = 8 * time.Second
	Config.EZVIZ.DeviceCacheTTL = 60 * time.Second
	Config.EZVIZ.TokenFailureCooldown = 5 * time.Minute
	Config.EZVIZ.TokenRetryLimit = 1
	Config.EZVIZ.LazyLoadThreshold = 20

	err = yaml.Unmarshal(data, &Config)
	if err != nil {
		log.Panic("ERR", "解析配置文件错误", err)
		return
	}

	// 容量兜底：yaml.v2 遇 null / 漏配会把字段归零，而 0 会让单文件上限形同放开，
	// 因此非正值一律回落到默认值（格式非法的报错已在 ParseByteSize 阶段拦下）。
	if Config.RUSTFS.MaxUploadSize <= 0 {
		Config.RUSTFS.MaxUploadSize = defaultMaxUploadSize
	}

	// EZVIZ 时长兜底：漏配的 0 会让缓存立即过期 / 请求无超时，统一回落默认值。
	if strings.TrimSpace(Config.EZVIZ.DefaultDomain) == "" {
		Config.EZVIZ.DefaultDomain = "https://open.ys7.com"
	}
	if Config.EZVIZ.TokenRefreshThreshold <= 0 {
		Config.EZVIZ.TokenRefreshThreshold = 24 * time.Hour
	}
	if Config.EZVIZ.RequestTimeout <= 0 {
		Config.EZVIZ.RequestTimeout = 8 * time.Second
	}
	if Config.EZVIZ.DeviceCacheTTL <= 0 {
		Config.EZVIZ.DeviceCacheTTL = 60 * time.Second
	}
	if Config.EZVIZ.TokenFailureCooldown <= 0 {
		Config.EZVIZ.TokenFailureCooldown = 5 * time.Minute
	}
	if Config.EZVIZ.TokenRetryLimit <= 0 {
		Config.EZVIZ.TokenRetryLimit = 1
	}
	if Config.EZVIZ.LazyLoadThreshold <= 0 {
		Config.EZVIZ.LazyLoadThreshold = 20
	}

	if err := checkAppVersion(Config.APP.Version); err != nil {
		log.Panic("ERR", err)
		return
	}

	// 采集服务实例已从本配置迁到数据库 t_collector（见 internal/repo/collector），
	// 运行期由该包 warm/Reload，配置加载不再涉及采集器。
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
