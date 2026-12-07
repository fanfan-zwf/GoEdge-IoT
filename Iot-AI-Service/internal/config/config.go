/*
 * 日期: 2026.12.07
 * 作用: AI 智能问答服务运行配置（火山方舟 / 采集器只读 / Agent 约束 / 限流）。
 *
 *       共十段：APP / API / MYSQL / REDIS / LOG / USER_API / ARK / AGENT / COLLECTOR / LIMIT。
 *       配置只在启动时加载一次，修改后需重启服务。
 */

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

// Config_type AI 服务配置：只保留问答链路所需段落。
// 登录 / RBAC / 操作日志全部委托 Iot-User-Service，故没有 RBAC 段；
// 会话与消息落本服务自己的库 iot-ai-server，Redis 只做限流与并发锁。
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
	} `yaml:"MYSQL"` // 会话 / 消息 / 工具轨迹 / 反馈

	REDIS struct {
		Ip       string `yaml:"ip"`
		Post     uint16 `yaml:"post"`
		Passwd   string `yaml:"passwd"`
		Database int    `yaml:"database"`
	} `yaml:"REDIS"` // 限流计数 / 生成中并发锁

	LOG struct {
		Enable   bool   `yaml:"enable"`
		Path     string `yaml:"path"`
		CacheTTL uint   `yaml:"cacheTTL"`
		Flags    string `yaml:"flags"`
	} `yaml:"LOG"` // 运行日志落盘

	// USER_API 用户服务内部接口（请求级鉴权）。凭证只用 AK/SK：
	// 用 HMAC 签名调 /internal/token 换内部长短令牌，再调 /internal/auth/check。
	// 与 Core 的 USER_API 模型完全一致，区别仅在 access_key = ai-service。
	USER_API struct {
		BaseURL   string        `yaml:"base_url"`   // 用户服务地址，如 http://127.0.0.1:8105
		AccessKey string        `yaml:"access_key"` // 内部调用方 AK（ai-service）
		SecretKey string        `yaml:"secret_key"` // 对应 SK（与用户服务 INTERNAL.clients 一致）
		Timeout   time.Duration `yaml:"timeout"`    // 单次内部调用超时
	} `yaml:"USER_API"`

	// ARK 火山方舟（OpenAI 兼容 /api/v3/chat/completions）。
	// api_key 与「模型标识」任一为空时问答接口返回 AI_CONFIG_MISSING，其余接口不受影响。
	ARK struct {
		BaseURL     string        `yaml:"base_url"`    // 服务地址（含 /api/v3）
		ApiKey      string        `yaml:"api_key"`     // 方舟 API Key，不落日志
		EndpointID  string        `yaml:"endpoint_id"` // 推理接入点 ID（ep-xxx），model_name 留空时作为请求体 model
		ModelName   string        `yaml:"model_name"`  // 模型 ID（如 doubao-seed-2-1-lite-260915），优先作为请求体 model
		Thinking    bool          `yaml:"thinking"`    // 是否开启深度思考（reasoning_content 流式展示）
		Temperature float64       `yaml:"temperature"`
		MaxTokens   int           `yaml:"max_tokens"`
		Timeout     time.Duration `yaml:"timeout"` // 单次模型 HTTP 超时
	} `yaml:"ARK"`

	// AGENT Agent 循环约束：工具轮数、整轮超时、单工具超时、历史轮数、消息长度上限。
	AGENT struct {
		MaxToolRounds     int           `yaml:"max_tool_rounds"`    // 最多几轮「数据工具」调用（表现层工具不计入）
		TotalTimeout      time.Duration `yaml:"total_timeout"`      // 整轮（含全部工具）总超时
		ToolTimeout       time.Duration `yaml:"tool_timeout"`       // 单个工具总上限（含分页）
		HistoryRounds     int           `yaml:"history_rounds"`     // 带入模型的历史轮数
		MaxMessageLen     int           `yaml:"max_message_len"`    // 单条用户消息字符上限
		PresentationTools []string      `yaml:"presentation_tools"` // 不计入轮次的表现层工具（render_chart 等）
	} `yaml:"AGENT"`

	// CHART 图表输出（ECharts 增补包）。
	// enabled=false 时：不注册 render_chart 工具、/ai/tool/series 返回 403，行为与改造前一致。
	CHART struct {
		Enabled       bool `yaml:"enabled"`         // 灰度开关
		MaxPoints     int  `yaml:"max_points"`      // 单图最大点数，超出走 LTTW 降采样
		MaxPerMessage int  `yaml:"max_per_message"` // 单条回答最多图表数
	} `yaml:"CHART"`

	// COLLECTOR 采集服务只读接入（AK/SK HMAC 直连，令牌由采集器签发）。
	// access_key / secret_key 为空时点位与历史工具返回 COLLECTOR_NOT_CONFIGURED。
	COLLECTOR struct {
		BaseURL    string        `yaml:"base_url"`
		AccessKey  string        `yaml:"access_key"`
		SecretKey  string        `yaml:"secret_key"`
		Timeout    time.Duration `yaml:"timeout"`     // 单页 HTTP 超时
		PageSize   int           `yaml:"page_size"`   // 历史数据单页条数
		MaxSamples int           `yaml:"max_samples"` // 单次查询最多拉取的原始样本数
	} `yaml:"COLLECTOR"`

	// LIMIT 问答限流：每用户每分钟问答次数（Redis 计数）。
	LIMIT struct {
		ChatPerMinute int `yaml:"chat_per_minute"`
	} `yaml:"LIMIT"`
}

var Config Config_type

// Tool_Render_Chart 表现层工具名（不计入 AGENT.max_tool_rounds）。
const Tool_Render_Chart = "render_chart"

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

	// API 默认值（AI 服务端口，错开采集器 8103 / Core 8104 / 用户服务 8105）
	Config.API.Ip = "0.0.0.0"
	Config.API.Post = 8106

	// USER_API 默认值：本机用户服务，超时 5s
	Config.USER_API.BaseURL = "http://127.0.0.1:8105"
	Config.USER_API.AccessKey = "ai-service"
	Config.USER_API.Timeout = 5 * time.Second

	// LOG 默认值
	Config.LOG.Path = "./logs"
	Config.LOG.CacheTTL = 30
	Config.LOG.Flags = "Ldate Lmicroseconds Llongfile"

	// ARK 默认值：方舟北京地域；Key 与接入点必须由部署方填写
	Config.ARK.BaseURL = "https://ark.cn-beijing.volces.com/api/v3"
	Config.ARK.Temperature = 0.3
	Config.ARK.MaxTokens = 1024
	Config.ARK.Timeout = 30 * time.Second

	// AGENT 默认值：8 轮数据工具（含 1 次表现层工具余量）/ 240s 总超时 / 单工具 12s / 3 轮历史 / 500 字消息
	Config.AGENT.MaxToolRounds = 8
	Config.AGENT.TotalTimeout = 240 * time.Second
	Config.AGENT.ToolTimeout = 12 * time.Second
	Config.AGENT.HistoryRounds = 3
	Config.AGENT.MaxMessageLen = 500
	Config.AGENT.PresentationTools = []string{Tool_Render_Chart}

	// CHART 默认值：开启 / 单图 800 点 / 单条回答最多 6 张图（多泵逐一对比刚需）
	Config.CHART.Enabled = true
	Config.CHART.MaxPoints = 800
	Config.CHART.MaxPerMessage = 6

	// COLLECTOR 默认值：本机采集服务，单页 10s / 1000 条 / 最多 2 万样本
	Config.COLLECTOR.BaseURL = "http://127.0.0.1:8103"
	Config.COLLECTOR.AccessKey = "ai-service"
	Config.COLLECTOR.Timeout = 10 * time.Second
	Config.COLLECTOR.PageSize = 1000
	Config.COLLECTOR.MaxSamples = 20000

	// LIMIT 默认值：每用户每分钟 5 次
	Config.LIMIT.ChatPerMinute = 5

	err = yaml.Unmarshal(data, &Config)
	if err != nil {
		log.Panic("ERR", "解析配置文件错误", err)
		return
	}

	// 数值兜底：yaml.v2 遇 null / 漏配会把字段归零，而 0 会让轮数/条数形同放开
	if Config.AGENT.MaxToolRounds <= 0 {
		Config.AGENT.MaxToolRounds = 8
	}
	if len(Config.AGENT.PresentationTools) == 0 {
		Config.AGENT.PresentationTools = []string{Tool_Render_Chart}
	}
	if Config.CHART.MaxPoints <= 0 {
		Config.CHART.MaxPoints = 800
	}
	if Config.CHART.MaxPerMessage <= 0 {
		Config.CHART.MaxPerMessage = 6
	}
	if Config.AGENT.MaxMessageLen <= 0 {
		Config.AGENT.MaxMessageLen = 500
	}
	if Config.AGENT.HistoryRounds < 0 {
		Config.AGENT.HistoryRounds = 0
	}
	if Config.ARK.MaxTokens <= 0 {
		Config.ARK.MaxTokens = 1024
	}
	if Config.COLLECTOR.PageSize <= 0 {
		Config.COLLECTOR.PageSize = 1000
	}
	if Config.COLLECTOR.MaxSamples <= 0 {
		Config.COLLECTOR.MaxSamples = 20000
	}
	if Config.LIMIT.ChatPerMinute <= 0 {
		Config.LIMIT.ChatPerMinute = 5
	}

	// 时长兜底：漏配的 0 会让请求无超时
	if Config.USER_API.Timeout <= 0 {
		Config.USER_API.Timeout = 5 * time.Second
	}
	if Config.ARK.Timeout <= 0 {
		Config.ARK.Timeout = 30 * time.Second
	}
	if Config.AGENT.TotalTimeout <= 0 {
		Config.AGENT.TotalTimeout = 45 * time.Second
	}
	if Config.AGENT.ToolTimeout <= 0 {
		Config.AGENT.ToolTimeout = 8 * time.Second
	}
	if Config.COLLECTOR.Timeout <= 0 {
		Config.COLLECTOR.Timeout = 3 * time.Second
	}

	if strings.TrimSpace(Config.ARK.BaseURL) == "" {
		Config.ARK.BaseURL = "https://ark.cn-beijing.volces.com/api/v3"
	}
	if strings.TrimSpace(Config.USER_API.BaseURL) == "" {
		Config.USER_API.BaseURL = "http://127.0.0.1:8105"
	}
	if strings.TrimSpace(Config.COLLECTOR.BaseURL) == "" {
		Config.COLLECTOR.BaseURL = "http://127.0.0.1:8103"
	}

	if err := checkAppVersion(Config.APP.Version); err != nil {
		log.Panic("ERR", err)
		return
	}
}

// PresentationTool 工具是否属于表现层（不计入工具轮次）。
func (c Config_type) PresentationTool(name string) bool {
	for _, n := range c.AGENT.PresentationTools {
		if n == name {
			return true
		}
	}
	return false
}

// ArkModel 请求体 model 字段，同时用于 meta 事件展示。
// 优先 model_name（可直填模型 ID，无需先创建推理接入点），留空回落 endpoint_id。
func (c Config_type) ArkModel() string {
	if v := strings.TrimSpace(c.ARK.ModelName); v != "" {
		return v
	}
	return strings.TrimSpace(c.ARK.EndpointID)
}

// ArkConfigured 方舟凭证是否就绪（Key + 模型标识必须同时存在）。
func (c Config_type) ArkConfigured() bool {
	return strings.TrimSpace(c.ARK.ApiKey) != "" && c.ArkModel() != ""
}

// CollectorConfigured 采集器只读凭证是否就绪。
func (c Config_type) CollectorConfigured() bool {
	return strings.TrimSpace(c.COLLECTOR.BaseURL) != "" &&
		strings.TrimSpace(c.COLLECTOR.AccessKey) != "" &&
		strings.TrimSpace(c.COLLECTOR.SecretKey) != ""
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
