/*
* 日期: 2026.12.07
* 作用: 采集服务（Iot-Collector-Service）只读客户端。
*
*       AI 服务不直连采集器数据库/InfluxDB：点位字典与历史时序一律通过采集器
*       HTTP 接口读取，凭证是采集器侧 api_key 表里的 ai-service（AK/SK）。
*
*       HMAC 口径与采集器 handler/auth.go 的 hmacSign 逐字节一致：
*       原文 = timestamp + nonce + request path + request body 四段直接拼接（无分隔符），
*       小写 hex；path 含 /api/v1.0 前缀；timestamp 为 Unix 秒十进制串，窗口 ±60s；
*       nonce 120s 内不得重复。每次请求现取时间戳、现生成 nonce。
*
*       权限：采集器 RBAC 只给该 api_key 授予 /config/point/query（通配，覆盖 search）
*       与 /history/data/query 两个只读主题，任何写接口都会被 403 拒绝。
 */
package collector

import (
	"ai/internal/config"
	"ai/pkg/security"

	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// ApiPrefix 采集器接口前缀，参与签名原文，改动必须与对端一致
	ApiPrefix = "/api/v1.0"

	// 只读接口路径
	PathPointSearch  = ApiPrefix + "/config/point/search" // 按 Tag 模糊搜索（quantity<=30）
	PathPointQuery   = ApiPrefix + "/config/point/query"  // 分页查点位（page=0 返回全量）
	PathHistoryQuery = ApiPrefix + "/history/data/query"  // 历史时序（倒序、无聚合）

	nonceBytes = 16  // 与采集器同量级的随机 nonce
	maxBodyLog = 256 // 错误响应体截断长度
)

// 全量字典缓存：5 分钟/次、上限 5000 点，供中文描述模糊匹配用。
const (
	dictTTL    = 5 * time.Minute
	dictMax    = 5000
	dictPageSz = 500
)

// httpClient 全实例共用一个连接池；超时由每次请求的 context 控制（取 COLLECTOR.timeout）。
var httpClient = &http.Client{}

// 对外错误
var (
	// ErrNotConfigured 采集器只读凭证未配置
	ErrNotConfigured = errors.New("采集服务凭证未配置")
)

// envelope 采集器统一响应封套（字段首字母大写源于对端 gin.H 的写法）。
type envelope struct {
	Code int             `json:"Code"`
	Msg  string          `json:"Msg"`
	Data json.RawMessage `json:"Data"`
}

// Error 采集器返回非 200 业务码（或响应体无法解析）。
type Error struct {
	Status int
	Msg    string
}

func (e *Error) Error() string { return fmt.Sprintf("采集服务返回 %d: %s", e.Status, e.Msg) }

// Configured 只读凭证是否就绪。
func Configured() bool {
	return config.Config.CollectorConfigured()
}

// Point_Search 按 Tag 模糊搜索（采集器只支持 Tag LIKE，不支持中文描述）。
// quantity 由服务端截断到 30，超出无意义。
func Point_Search(ctx context.Context, keyword string, quantity int) ([]Point_Config, error) {
	var out []Point_Config
	body := map[string]any{"tag": "%" + strings.TrimSpace(keyword) + "%"}
	if quantity > 0 {
		body["quantity"] = quantity
	}
	if err := postJSON(ctx, PathPointSearch, body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Point_Query_All 分页拉全量点位字典（pageSize=500，最多 dictMax 点）。
func Point_Query_All(ctx context.Context) ([]Point_Config, error) {
	all := make([]Point_Config, 0, 256)
	for page := 1; ; page++ {
		var batch []Point_Config
		body := map[string]any{"page": page, "pageSize": dictPageSz}
		if err := postJSON(ctx, PathPointQuery, body, &batch); err != nil {
			return nil, err
		}
		if len(batch) == 0 {
			break
		}
		all = append(all, batch...)
		if len(batch) < dictPageSz || len(all) >= dictMax {
			break
		}
	}
	if len(all) > dictMax {
		all = all[:dictMax]
	}
	return all, nil
}

// ======== 全量字典缓存 ========

var (
	dictMu     sync.Mutex
	dictCache  []Point_Config
	dictExpire time.Time
)

// Tag_Dict 取全量点位字典（进程内 5 分钟缓存）；失败不写缓存。
func Tag_Dict(ctx context.Context) ([]Point_Config, error) {
	dictMu.Lock()
	defer dictMu.Unlock()

	if len(dictCache) > 0 && time.Now().Before(dictExpire) {
		return dictCache, nil
	}

	list, err := Point_Query_All(ctx)
	if err != nil {
		return nil, err
	}
	dictCache = list
	dictExpire = time.Now().Add(dictTTL)
	return dictCache, nil
}

// Tag_Dict_Invalidate 主动失效字典缓存（点位增删改后由运维重启或二期接口触发）。
func Tag_Dict_Invalidate() {
	dictMu.Lock()
	dictCache = nil
	dictExpire = time.Time{}
	dictMu.Unlock()
}

// ======== 历史数据 ========

// History_Query 查一页历史数据（page 从 1 开始）。采集器返回倒序、无聚合的原始样本。
func History_Query(ctx context.Context, tag string, start, end time.Time, page, pageSize int) (History_Data_Resp, error) {
	var out History_Data_Resp
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = config.Config.COLLECTOR.PageSize
	}

	req := History_Data_Req{
		Tag:       tag,
		StartTime: start,
		EndTime:   end,
		Page:      uint(page),
		PageSize:  uint(pageSize),
	}
	if err := postJSON(ctx, PathHistoryQuery, req, &out); err != nil {
		return out, err
	}
	return out, nil
}

// ======== HTTP 底层 ========

// postJSON 发起一次带 HMAC 签名的 POST，并把 Data 解进 out。
func postJSON(ctx context.Context, path string, body any, out any) error {
	if !Configured() {
		return ErrNotConfigured
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("请求体序列化失败: %w", err)
	}

	base := strings.TrimRight(strings.TrimSpace(config.Config.COLLECTOR.BaseURL), "/")
	reqCtx, cancel := context.WithTimeout(ctx, config.Config.COLLECTOR.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, base+path, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("请求构造失败: %w", err)
	}
	sign := hmacSignature(strings.TrimSpace(config.Config.COLLECTOR.SecretKey), time.Now().Unix(), path, payload)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-AccessKey", strings.TrimSpace(config.Config.COLLECTOR.AccessKey))
	req.Header.Set("X-Timestamp", sign.timestamp)
	req.Header.Set("X-Nonce", sign.nonce)
	req.Header.Set("X-Signature", sign.value)

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("请求采集服务失败(%s): %w", base, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("读取采集服务响应失败: %w", err)
	}

	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		clip := data
		if len(clip) > maxBodyLog {
			clip = clip[:maxBodyLog]
		}
		return fmt.Errorf("采集服务响应不是合法 JSON(HTTP %d): %s", resp.StatusCode, string(clip))
	}
	if env.Code != 200 {
		return &Error{Status: env.Code, Msg: env.Msg}
	}
	if out == nil || len(env.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return fmt.Errorf("解析采集服务数据失败: %w", err)
	}
	return nil
}

// signResult 一次签名的三个头值。
type signResult struct {
	timestamp string
	nonce     string
	value     string
}

// hmacSignature 复刻采集器 hmacSign：timestamp + nonce + path + body 顺序写入 HMAC-SHA256，小写 hex。
func hmacSignature(secretKey string, nowUnix int64, path string, body []byte) signResult {
	ts := strconv.FormatInt(nowUnix, 10)
	nonce, err := security.GenKey(nonceBytes)
	if err != nil {
		// 系统随机源异常时签名本身无从保证，直接 panic 比发出可预测的 nonce 安全
		panic("生成 nonce 失败: " + err.Error())
	}

	mac := hmac.New(sha256.New, []byte(secretKey))
	mac.Write([]byte(ts))
	mac.Write([]byte(nonce))
	mac.Write([]byte(path))
	mac.Write(body)

	return signResult{timestamp: ts, nonce: nonce, value: hex.EncodeToString(mac.Sum(nil))}
}
