/*
* 日期: 2026.11.26
* 作者: 范范zwf
* 作用: 采集服务实例的运行时模型与内存缓存，取代原先写死在 config.yaml 的 COLLECTORS 段。
*
*       为什么迁到本包：Collector_type 曾经住在 config 包，但实例来源改成数据库后，
*       config 包只该描述"静态配置"，而实例是"运行期可变数据"，两者语义不同。
*       把它连同归一化/校验逻辑一起搬进 repo/collector，让"接入一台采集器"这件事
*       自包含在读库→归一化→缓存→换发令牌这一条链上，不牵动 config 加载。
*
*       缓存而非每请求查库：取令牌、列实例、点位归属校验都是热路径，
*       读一份内存快照即可；库变更（增删改）后由 handler 显式调 Reload 刷新，
*       并对被改/删的实例 DropToken，避免"库里停了、内存还在发令牌"。
*
*       安全边界：本缓存里的 SecretKey 只在进程内用于 HMAC 签名，绝不出任何接口；
*       对外列实例一律走 handler 的显式视图结构，不用这个类型。
 */
package collector

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"core/internal/repo/mysql"
)

// 采集服务实例的取值边界：与 Iot-Collector-Service 侧 handler/token_issue.go 的常量同口径，
// 改一边必须改另一边，否则 Core 请求会被采集器以 417 拒绝。
const (
	defaultCollectorAccessTTL  = 15 * time.Minute // 短令牌默认有效期
	maxCollectorAccessTTL      = 12 * time.Hour   // 短令牌上限：它会下发到浏览器
	defaultCollectorRefreshTTL = 168 * time.Hour  // 长令牌默认一周
	defaultCollectorTimeout    = 10 * time.Second // 单次 HTTP 请求超时
)

// Collector_type 一台采集服务实例的运行时视图。
// Id 即库里的 collector_key：画面 tag 的 `[采集器]` 前缀与 Redis 令牌池 key 都引用它。
type Collector_type struct {
	Id        string // 实例唯一标识（= collector_key）
	Name      string // 显示名
	BaseUrl   string // 浏览器可达的 HTTP 地址（已补 scheme、去尾斜杠）
	WsUrl     string // 浏览器可达的 WS 地址，留空由 BaseUrl 推导（http→ws / https→wss）
	AccessKey string // HMAC AK，仅后端可见；同时作为换票主体（api 主体即该 AK 对应的接口账号）
	SecretKey string // HMAC SK，仅后端可见

	AccessTTL  time.Duration // 短令牌有效期，默认 15m，上限 12h
	RefreshTTL time.Duration // 长令牌有效期，默认 168h
	Timeout    time.Duration // 单次 HTTP 请求超时，默认 10s
}

// normalizeHttpBase 补齐 scheme 并去掉尾部斜杠；已带 ws/wss 的写回原样（有些部署只给了 WS 地址）。
// 返回空串表示未配置，由调用方决定回退。
func normalizeHttpBase(raw string) (string, error) {
	s := strings.Trim(strings.TrimSpace(raw), "/")
	if s == "" {
		return "", nil
	}
	switch {
	case strings.HasPrefix(s, "http://"), strings.HasPrefix(s, "https://"),
		strings.HasPrefix(s, "ws://"), strings.HasPrefix(s, "wss://"):
	case strings.Contains(s, "://"):
		return "", fmt.Errorf("协议头无法识别(%s)，仅支持 http/https/ws/wss 或裸 host:port", raw)
	default:
		s = "http://" + s
	}
	if !strings.Contains(s, "://") {
		return "", fmt.Errorf("地址缺少主机名: %s", raw)
	}
	return s, nil
}

// toWsBase 由 HTTP 地址推导 WS 地址，只换协议头，主机与端口沿用。
func toWsBase(httpBase string) string {
	switch {
	case strings.HasPrefix(httpBase, "https://"):
		return "wss://" + strings.TrimPrefix(httpBase, "https://")
	case strings.HasPrefix(httpBase, "http://"):
		return "ws://" + strings.TrimPrefix(httpBase, "http://")
	default:
		return httpBase
	}
}

// parseTTL 解析 time.Duration 字符串；空或非法回落默认值，供 buildInstance 兜底。
func parseTTL(s string, def time.Duration) time.Duration {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return def
	}
	return d
}

// buildInstance 把一行库记录归一化成运行时实例：补默认、校验必填、推导地址、约束 TTL。
// 库里能写进来的数据理论上已通过接口层校验，这里再兜一层是防"直接改库"绕过接口，
// 单行不合法只跳过该实例（记 WARN），绝不让一整份缓存加载失败拖垮其它实例的可用性。
func buildInstance(r mysql.Collector_type) (Collector_type, error) {
	id := strings.TrimSpace(r.CollectorKey)
	if id == "" {
		return Collector_type{}, fmt.Errorf("collector_key 为空")
	}
	for _, item := range []struct{ field, value string }{
		{"base_url", r.BaseUrl},
		{"access_key", r.AccessKey},
		{"secret_key", r.SecretKey},
	} {
		if strings.TrimSpace(item.value) == "" {
			return Collector_type{}, fmt.Errorf("id=%s 缺少 %s", id, item.field)
		}
	}

	base, err := normalizeHttpBase(r.BaseUrl)
	if err != nil {
		return Collector_type{}, fmt.Errorf("id=%s base_url: %w", id, err)
	}
	ws, err := normalizeHttpBase(r.WsUrl)
	if err != nil {
		return Collector_type{}, fmt.Errorf("id=%s ws_url: %w", id, err)
	}
	if ws == "" {
		ws = toWsBase(base)
	}

	c := Collector_type{
		Id:         id,
		Name:       strings.TrimSpace(r.Name),
		BaseUrl:    base,
		WsUrl:      ws,
		AccessKey:  strings.TrimSpace(r.AccessKey),
		SecretKey:  strings.TrimSpace(r.SecretKey),
		AccessTTL:  parseTTL(r.AccessTTL, defaultCollectorAccessTTL),
		RefreshTTL: parseTTL(r.RefreshTTL, defaultCollectorRefreshTTL),
		Timeout:    parseTTL(r.Timeout, defaultCollectorTimeout),
	}
	if c.Name == "" {
		c.Name = c.Id
	}
	if c.AccessTTL > maxCollectorAccessTTL {
		return Collector_type{}, fmt.Errorf("id=%s access_ttl 不得超过 %s（当前 %s）", id, maxCollectorAccessTTL, c.AccessTTL)
	}
	if c.RefreshTTL <= c.AccessTTL {
		return Collector_type{}, fmt.Errorf("id=%s refresh_ttl(%s) 必须长于 access_ttl(%s)，否则无法续签", id, c.RefreshTTL, c.AccessTTL)
	}
	return c, nil
}

// ---------- 内存缓存 ----------

// collectorStore 采集器实例的进程内快照。只装启用（status=1）且归一化通过的实例。
// configured 标记库里是否存在任意实例（含停用）：点位归属校验据此决定"要不要卡 collector_id"，
// 保留旧逻辑里"一条都没配时允许先建画面/字典"的宽容。
type collectorStore struct {
	mu         sync.RWMutex
	byId       map[string]Collector_type
	order      []Collector_type
	configured bool
}

var store collectorStore

// Reload 从库里重载启用实例并原子换掉快照。CRUD 成功后由 handler 调用。
// configured 单独查全表计数（含停用），保证"停用某实例后仍视为已配置"。
func Reload(ctx context.Context) error {
	rows, err := mysql.Collector_LoadEnabled(ctx)
	if err != nil {
		return err
	}
	total, err := mysql.Collector_CountAll(ctx)
	if err != nil {
		return err
	}

	byId := make(map[string]Collector_type, len(rows))
	order := make([]Collector_type, 0, len(rows))
	for _, r := range rows {
		inst, err := buildInstance(r)
		if err != nil {
			log.Printf("WARN 跳过非法采集服务实例（不阻断其它实例加载）| collector_key=%s | err=%v", r.CollectorKey, err)
			continue
		}
		if _, dup := byId[inst.Id]; dup {
			log.Printf("WARN 采集服务实例标识重复，仅保留先到的一条 | id=%s", inst.Id)
			continue
		}
		byId[inst.Id] = inst
		order = append(order, inst)
	}

	store.mu.Lock()
	store.byId = byId
	store.order = order
	store.configured = total > 0
	store.mu.Unlock()
	return nil
}

// Lookup 按 id 取一个已启用的实例；未命中（不存在或已停用/未通过校验）返回 false。
func Lookup(id string) (Collector_type, bool) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	c, ok := store.byId[id]
	return c, ok
}

// ListEnabled 返回全部启用实例的快照副本，供 /collector/list 下发前端（handler 侧再脱敏）。
func ListEnabled() []Collector_type {
	store.mu.RLock()
	defer store.mu.RUnlock()
	out := make([]Collector_type, len(store.order))
	copy(out, store.order)
	return out
}

// Resolve 报告某 id 是否为启用实例，以及库里是否已配置过任意实例。
// 供点位归属校验使用：未配置任何实例时放行（允许先建字典/画面），已配置则必须是启用实例。
func Resolve(id string) (enabled, configured bool) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	_, enabled = store.byId[id]
	return enabled, store.configured
}

// Validate 校验一台实例的原始字段并就地归一化（BaseUrl/WsUrl 补协议去尾斜杠、
// 空 WsUrl 由 BaseUrl 推导、空 Name 回落 id、TTL 空则补默认并转规范串）。
// 写库前由接口层调用，保证库里存的都是可直接构建运行实例的规范值；
// 复用 buildInstance 的同一套规则，校验口径与运行期加载完全一致、不会两处漂移。
func Validate(c *mysql.Collector_type) error {
	inst, err := buildInstance(*c)
	if err != nil {
		return err
	}
	c.Name = inst.Name
	c.BaseUrl = inst.BaseUrl
	c.WsUrl = inst.WsUrl
	c.AccessTTL = inst.AccessTTL.String()
	c.RefreshTTL = inst.RefreshTTL.String()
	c.Timeout = inst.Timeout.String()
	return nil
}

// TestIssue 用给定实例即时向采集器试换一次短令牌，验证 baseUrl + AK/SK 是否可用。
// 不读写 Redis 令牌缓存，也不落库；只返回短令牌剩余秒数，令牌本身绝不回给调用方（防泄露）。
func TestIssue(ctx context.Context, r mysql.Collector_type) (expiresIn int64, err error) {
	inst, err := buildInstance(r)
	if err != nil {
		return 0, err
	}
	res, err := IssueTokens(ctx, inst, issueTokenRequest{
		AccessKey:       inst.AccessKey,
		Subject:         "api",
		AccessTokenTTL:  inst.AccessTTL.String(),
		RefreshTokenTTL: inst.RefreshTTL.String(),
	})
	if err != nil {
		return 0, err
	}
	return res.ExpiresIn, nil
}

func init() {
	// mysql 包 init 先于本包执行（本包 import 了 mysql），此时 DB 已连好且结构已比对通过。
	// 预热失败不 panic：数据库里有残留脏数据不该让整服务起不来，记日志即可，
	// 后续任何一次写操作或 Reload 都会再尝试。
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := Reload(ctx); err != nil {
		log.Printf("WARN 启动预热采集服务实例缓存失败（可为空表，非致命）: %v", err)
	}
}
