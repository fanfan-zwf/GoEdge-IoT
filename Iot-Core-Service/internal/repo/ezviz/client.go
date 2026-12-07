/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 萤石开放平台 HTTP 客户端（form-urlencoded + 统一响应解析 + 翻页）。
*
*       对接口径见《组态平台萤石云视频接入设计文档》第 2 章：
*         · 全部接口 POST application/x-www-form-urlencoded；
*         · 响应壳 {code,msg,data}，code=200 成功，其余为萤石业务错误；
*         · device/list 与 camera/list 必须翻页取完 page.total（pageStart 从 0、pageSize ≤ 50）。
*       本文件不记日志：请求体含 appSecret / accessToken，任何日志都不得打印表单。
 */
package ezviz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// 萤石开放平台接口路径
const (
	Path_Token              = "/api/lapp/token/get"
	Path_Device_List        = "/api/lapp/device/list"
	Path_Camera_List        = "/api/lapp/camera/list"
	Path_Device_Camera_List = "/api/lapp/device/camera/list"
	Path_PTZ_Start          = "/api/lapp/device/ptz/start"
	Path_PTZ_Stop           = "/api/lapp/device/ptz/stop"
	ezviz_page_size         = 50
	ezviz_max_pages         = 200
	ezviz_max_body          = 8 << 20 // 单次响应体上限，防异常大包
	ezviz_http_okCode       = "200"
)

// ErrNetwork 网络 / 超时类错误（不含萤石业务码）
var ErrNetwork = errors.New("萤石网络请求失败")

// RemoteCode 萤石 code 兼容字符串与数字两种写法
type RemoteCode string

func (c *RemoteCode) UnmarshalJSON(b []byte) error {
	*c = RemoteCode(strings.Trim(strings.TrimSpace(string(b)), `"`))
	return nil
}

// RemoteError 萤石返回的业务错误（保留原始 code / msg 供排查）
type RemoteError struct {
	Code string
	Msg  string
}

func (e *RemoteError) Error() string {
	return fmt.Sprintf("萤石接口错误 code=%s msg=%s", e.Code, e.Msg)
}

// IsRemoteCode 判断是否为指定萤石业务码
func IsRemoteCode(err error, codes ...string) bool {
	var re *RemoteError
	if !errors.As(err, &re) {
		return false
	}
	for _, code := range codes {
		if re.Code == code {
			return true
		}
	}
	return false
}

// Client 单个萤石账号的 HTTP 客户端；每次请求都按账号新建，开销可忽略。
type Client struct {
	domain    string
	appKey    string
	appSecret string
	http      *http.Client
}

// NewClient 构造客户端：domain 统一走 NormalizeDomain 校验（https + 白名单后缀）。
func NewClient(domain, appKey, appSecret string, timeout time.Duration) (*Client, error) {
	d, err := NormalizeDomain(domain, "")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(appKey) == "" {
		return nil, fmt.Errorf("appKey 不能为空")
	}
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	return &Client{
		domain:    d,
		appKey:    appKey,
		appSecret: appSecret,
		http:      &http.Client{Timeout: timeout},
	}, nil
}

// Domain 归一后的开放平台域名（用于拼 ezopen 地址）
func (c *Client) Domain() string { return c.domain }

type remotePage struct {
	Total int `json:"total"`
	Page  int `json:"page"`
	Size  int `json:"size"`
}

type remoteEnvelope struct {
	Code RemoteCode      `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
	Page *remotePage     `json:"page"`
}

// postEnvelope 发一次表单请求并解析响应壳（不处理业务失败判定）。
func (c *Client) postEnvelope(ctx context.Context, path string, form url.Values) (*remoteEnvelope, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.domain+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNetwork, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, ezviz_max_body))
	if err != nil {
		return nil, fmt.Errorf("%w: 读取响应失败: %v", ErrNetwork, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: HTTP %d", ErrNetwork, resp.StatusCode)
	}

	var env remoteEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("%w: 响应解析失败: %v", ErrNetwork, err)
	}
	if env.Code != ezviz_http_okCode {
		return nil, &RemoteError{Code: string(env.Code), Msg: env.Msg}
	}
	return &env, nil
}

// Post 调一次接口并把 data 解到 out（out 为 nil 时忽略 data）。
func (c *Client) Post(ctx context.Context, path string, form url.Values, out any) error {
	env, err := c.postEnvelope(ctx, path, form)
	if err != nil {
		return err
	}
	if out == nil || len(env.Data) == 0 || string(env.Data) == "null" {
		return nil
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return fmt.Errorf("%w: data 解析失败: %v", ErrNetwork, err)
	}
	return nil
}

// List 翻页拉全量，每个元素以原始 JSON 交给 fn；fn 内部按业务结构解析。
// 终止条件：取满 page.total / 返回条数不足一页 / 空页（最多 ezviz_max_pages 页兜底）。
func (c *Client) List(ctx context.Context, path string, form url.Values, pageSize int, fn func(json.RawMessage) error) error {
	if pageSize <= 0 || pageSize > ezviz_page_size {
		pageSize = ezviz_page_size
	}
	base := url.Values{}
	for k, vs := range form {
		for _, v := range vs {
			base.Add(k, v)
		}
	}

	got := 0
	total := 0
	for page := 0; page < ezviz_max_pages; page++ {
		q := cloneValues(base)
		q.Set("pageStart", strconv.Itoa(page))
		q.Set("pageSize", strconv.Itoa(pageSize))

		env, err := c.postEnvelope(ctx, path, q)
		if err != nil {
			return err
		}
		items, pageTotal, err := splitList(env.Data)
		if err != nil {
			return err
		}
		if env.Page != nil && env.Page.Total > 0 {
			pageTotal = env.Page.Total
		}
		if pageTotal > 0 {
			total = pageTotal
		}

		for _, item := range items {
			if err := fn(item); err != nil {
				return err
			}
		}
		got += len(items)

		if len(items) == 0 || len(items) < pageSize {
			break
		}
		if total > 0 && got >= total {
			break
		}
	}
	return nil
}

// splitList 把 data 解成数组：兼容 data 直接是数组、以及 data={page,data[]} 两种历史写法。
func splitList(raw json.RawMessage) ([]json.RawMessage, int, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, 0, nil
	}
	switch trimmed[0] {
	case '[':
		var arr []json.RawMessage
		if err := json.Unmarshal(trimmed, &arr); err != nil {
			return nil, 0, fmt.Errorf("%w: data 数组解析失败: %v", ErrNetwork, err)
		}
		return arr, 0, nil
	case '{':
		var obj struct {
			Page *remotePage     `json:"page"`
			Data json.RawMessage `json:"data"`
			List json.RawMessage `json:"list"`
		}
		if err := json.Unmarshal(trimmed, &obj); err != nil {
			return nil, 0, fmt.Errorf("%w: data 对象解析失败: %v", ErrNetwork, err)
		}
		total := 0
		if obj.Page != nil {
			total = obj.Page.Total
		}
		inner := obj.Data
		if len(bytes.TrimSpace(inner)) == 0 {
			inner = obj.List
		}
		items, _, err := splitList(inner)
		return items, total, err
	}
	return nil, 0, fmt.Errorf("%w: data 结构未知", ErrNetwork)
}

func cloneValues(src url.Values) url.Values {
	out := make(url.Values, len(src))
	for k, vs := range src {
		out[k] = append([]string(nil), vs...)
	}
	return out
}

// NormalizeDomain 归一 / 校验开放平台域名：
// 必须 https，主机名限 ys7.com / ezvizlife.com 后缀（或与配置默认域名同主机，兼容私有部署）。
func NormalizeDomain(raw, fallback string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		v = strings.TrimSpace(fallback)
	}
	if v == "" {
		v = "https://open.ys7.com"
	}

	u, err := url.Parse(v)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("开放平台域名非法：%s", v)
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", fmt.Errorf("开放平台域名必须使用 https")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", fmt.Errorf("开放平台域名缺少主机名")
	}

	allowed := host == "ys7.com" || strings.HasSuffix(host, ".ys7.com") || strings.HasSuffix(host, ".ezvizlife.com")
	if !allowed {
		// 私有部署：允许与配置文件里的默认域名同主机，避免把部署方自己的域名一刀切拦掉
		if fb, err := url.Parse(strings.TrimSpace(fallback)); err == nil && strings.EqualFold(fb.Hostname(), host) {
			allowed = true
		}
	}
	if !allowed {
		return "", fmt.Errorf("开放平台域名不在允许范围（仅 ys7.com / ezvizlife.com 或配置默认域名）")
	}
	return "https://" + u.Host, nil
}

// PlayURL 按第 7 章规则拼 ezopen 实时预览地址；地址只由后端生成，前端不拼字符串。
func PlayURL(domain, deviceSerial string, channelNo int, quality string) (string, error) {
	d, err := NormalizeDomain(domain, "")
	if err != nil {
		return "", err
	}
	u, err := url.Parse(d)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("开放平台域名非法")
	}
	serial := strings.TrimSpace(deviceSerial)
	if serial == "" {
		return "", fmt.Errorf("设备序列号不能为空")
	}
	if channelNo <= 0 {
		return "", fmt.Errorf("通道号非法")
	}
	level := "hd"
	if strings.EqualFold(strings.TrimSpace(quality), "sd") {
		level = "sd"
	}
	return fmt.Sprintf("ezopen://%s/%s/%d.%s.live", u.Host, serial, channelNo, level), nil
}
