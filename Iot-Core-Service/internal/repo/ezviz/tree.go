/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 萤石设备 / 通道树（运行时拉取 + 进程内短 TTL 缓存）与云台代理。
*
*       设计依据《组态平台萤石云视频接入设计文档》第 5/8/9 章：
*         · 设备、通道不建台账：权威源在萤石侧，本平台只做短 TTL 缓存（默认 60s）；
*         · device/list 必须翻页取完 page.total；通道优先 camera/list 全量、失败退化逐设备；
*         · 设备无通道时按单机 IPC 兜底合成 channelNo=1（避免树里出现"空设备"）；
*         · 10007 频次受限时若有缓存则降级返回旧数据；
*         · 归属校验按「账号 + 序列号」双键，播放 / PTZ 前必须先命中本账号的树。
 */
package ezviz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"core/internal/repo/mysql"
)

// Channel 通道节点（树第 3 层）
type Channel struct {
	DeviceSerial string `json:"deviceSerial"`
	ChannelNo    int    `json:"channelNo"`
	ChannelName  string `json:"channelName"`
	Status       int    `json:"status"` // 1 在线 / 0 离线 / -1 未上报
	IsEncrypt    int    `json:"isEncrypt"`
	PicUrl       string `json:"picUrl"`
	VideoLevel   int    `json:"videoLevel"`
}

// Device 设备节点（树第 2 层：录像机 / 单机 IPC）
type Device struct {
	DeviceSerial string    `json:"deviceSerial"`
	DeviceName   string    `json:"deviceName"`
	DeviceType   string    `json:"deviceType"`
	Status       int       `json:"status"`
	NetAddress   string    `json:"netAddress"`
	Channels     []Channel `json:"channels"`
}

// TreeService 设备 / 通道树服务
type TreeService struct {
	tokens *TokenManager
	ttl    time.Duration

	mu    sync.Mutex
	cache map[uint]cacheEntry
}

type cacheEntry struct {
	devices  []Device
	expireAt time.Time
}

// NewTreeService 构造树服务
func NewTreeService(tokens *TokenManager, ttl time.Duration) *TreeService {
	if ttl <= 0 {
		ttl = 60 * time.Second
	}
	return &TreeService{tokens: tokens, ttl: ttl, cache: make(map[uint]cacheEntry)}
}

// Purge 清掉某账号的树缓存（账号停用 / 删除 / 凭证变化时调用）
func (s *TreeService) Purge(accountId uint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cache, accountId)
}

// Devices 取账号下全部设备（含通道）；refresh=true 跳过缓存强制回源。
func (s *TreeService) Devices(ctx context.Context, acc *mysql.EzvizAccount, refresh bool) ([]Device, error) {
	if acc == nil || acc.Id == 0 {
		return nil, NewBiz(Code_Account_Unavailable, "账号不可用（不存在或已停用）", "")
	}
	if !refresh {
		if d, ok := s.cached(acc.Id); ok {
			return d, nil
		}
	}

	devices, err := s.fetch(ctx, acc)
	if err != nil {
		// 频次受限时降级用旧缓存（哪怕已过期），避免整页不可用
		if be, ok := AsBizError(err); ok && be.Code == Code_Rate_Limited {
			if d, ok := s.cachedAny(acc.Id); ok {
				return d, nil
			}
		}
		return nil, err
	}

	s.store(acc.Id, devices)
	_ = mysql.Ezviz_Account_TouchSync(acc.Id)
	return devices, nil
}

// Channels 取单设备通道；设备不属于该账号时返回 5004。
func (s *TreeService) Channels(ctx context.Context, acc *mysql.EzvizAccount, deviceSerial string, refresh bool) ([]Channel, error) {
	serial := strings.TrimSpace(deviceSerial)
	if serial == "" {
		return nil, NewBiz(Code_Node_NotFound, "设备不存在或已被移除", "")
	}
	devices, err := s.Devices(ctx, acc, refresh)
	if err != nil {
		return nil, err
	}
	for _, d := range devices {
		if d.DeviceSerial == serial {
			return d.Channels, nil
		}
	}
	return nil, NewBiz(Code_Node_NotFound, "设备不存在或已被移除", "")
}

// Channel 取通道并做归属校验（账号 + 序列号 + 通道号）。
func (s *TreeService) Channel(ctx context.Context, acc *mysql.EzvizAccount, deviceSerial string, channelNo int) (*Channel, error) {
	channels, err := s.Channels(ctx, acc, deviceSerial, false)
	if err != nil {
		return nil, err
	}
	for i := range channels {
		if channels[i].ChannelNo == channelNo {
			return &channels[i], nil
		}
	}
	return nil, NewBiz(Code_Node_NotFound, "通道不存在或已被移除", "")
}

// PTZ 下发云台 / 变焦动作（start / stop 两段式，原样透传萤石）。
func (s *TreeService) PTZ(ctx context.Context, acc *mysql.EzvizAccount, deviceSerial string, channelNo int, action string, direction, speed int) error {
	path := Path_PTZ_Start
	if action == "stop" {
		path = Path_PTZ_Stop
	}

	var lastErr error
	for attempt := 0; ; attempt++ {
		token, client, err := s.tokens.Token(ctx, acc)
		if err != nil {
			return mapPtzErr(err)
		}
		form := url.Values{}
		form.Set("accessToken", token)
		form.Set("deviceSerial", deviceSerial)
		form.Set("channelNo", fmt.Sprintf("%d", channelNo))
		form.Set("direction", fmt.Sprintf("%d", direction))
		if action != "stop" {
			form.Set("speed", fmt.Sprintf("%d", speed))
		}

		err = client.Post(ctx, path, form, nil)
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt >= s.tokens.RetryLimit() || !IsRemoteCode(err, "10002", "10018") {
			break
		}
		if ierr := s.tokens.Invalidate(acc); ierr != nil {
			break
		}
	}
	return mapPtzErr(lastErr)
}

// fetch 回源拉设备与通道并组装；token 失效时自动重取后重试一次。
func (s *TreeService) fetch(ctx context.Context, acc *mysql.EzvizAccount) ([]Device, error) {
	var devices []Device
	channelsBySerial := make(map[string][]Channel)

	err := s.withToken(ctx, acc, func(token string, client *Client) error {
		devices = nil
		channelsBySerial = make(map[string][]Channel)

		deviceForm := url.Values{}
		deviceForm.Set("accessToken", token)
		if err := client.List(ctx, Path_Device_List, deviceForm, ezviz_page_size, func(raw json.RawMessage) error {
			var rd remoteDevice
			if err := json.Unmarshal(raw, &rd); err != nil {
				return fmt.Errorf("%w: 设备字段解析失败: %v", ErrNetwork, err)
			}
			serial := strings.TrimSpace(rd.DeviceSerial)
			if serial == "" {
				return nil
			}
			devices = append(devices, Device{
				DeviceSerial: serial,
				DeviceName:   strings.TrimSpace(rd.DeviceName),
				DeviceType:   strings.TrimSpace(rd.DeviceType),
				Status:       rd.Status,
				NetAddress:   strings.TrimSpace(rd.NetAddress),
			})
			return nil
		}); err != nil {
			return err
		}

		// 优先全量监控点，一次拿完所有通道
		cameraForm := url.Values{}
		cameraForm.Set("accessToken", token)
		cameraErr := client.List(ctx, Path_Camera_List, cameraForm, ezviz_page_size, func(raw json.RawMessage) error {
			cam, err := decodeCamera(raw)
			if err != nil {
				return err
			}
			channelsBySerial[cam.DeviceSerial] = append(channelsBySerial[cam.DeviceSerial], cam)
			return nil
		})
		if cameraErr == nil {
			return nil
		}
		// token / 网络类错误必须冒泡，让外层重取或报错；其余错误退化为逐设备拉通道
		if IsRemoteCode(cameraErr, "10002", "10018") || errors.Is(cameraErr, ErrNetwork) {
			return cameraErr
		}
		for _, d := range devices {
			perForm := url.Values{}
			perForm.Set("accessToken", token)
			perForm.Set("deviceSerial", d.DeviceSerial)
			var list []Channel
			if err := client.List(ctx, Path_Device_Camera_List, perForm, ezviz_page_size, func(raw json.RawMessage) error {
				cam, err := decodeCamera(raw)
				if err != nil {
					return err
				}
				if cam.DeviceSerial == "" {
					cam.DeviceSerial = d.DeviceSerial
				}
				list = append(list, cam)
				return nil
			}); err != nil {
				// 单设备失败不影响其他设备；通道缺失时下面按 IPC 兜底
				continue
			}
			if len(list) > 0 {
				channelsBySerial[d.DeviceSerial] = list
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	for i := range devices {
		channels := channelsBySerial[devices[i].DeviceSerial]
		if len(channels) == 0 {
			// 单机 IPC / NVR 未上报通道：合成本机通道，避免树里出现空设备
			name := devices[i].DeviceName
			if name == "" {
				name = devices[i].DeviceSerial
			}
			channels = []Channel{{
				DeviceSerial: devices[i].DeviceSerial,
				ChannelNo:    1,
				ChannelName:  name,
				Status:       devices[i].Status,
			}}
		}
		sort.Slice(channels, func(a, b int) bool { return channels[a].ChannelNo < channels[b].ChannelNo })
		devices[i].Channels = channels
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].DeviceSerial < devices[j].DeviceSerial })
	return devices, nil
}

// withToken 业务请求包装：token 失效（10002/10018）时清缓存重取并重试一次。
func (s *TreeService) withToken(ctx context.Context, acc *mysql.EzvizAccount, fn func(token string, client *Client) error) error {
	var lastErr error
	for attempt := 0; ; attempt++ {
		token, client, err := s.tokens.Token(ctx, acc)
		if err != nil {
			return err
		}
		err = fn(token, client)
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt >= s.tokens.RetryLimit() || !IsRemoteCode(err, "10002", "10018") {
			break
		}
		if ierr := s.tokens.Invalidate(acc); ierr != nil {
			return fmt.Errorf("清理 token 缓存失败: %w", ierr)
		}
	}
	return mapTreeErr(lastErr)
}

// mapTreeErr 把树 / 通道接口错误翻译成自有业务码。
func mapTreeErr(err error) *BizError {
	if be, ok := AsBizError(err); ok {
		return be
	}
	if errors.Is(err, ErrNetwork) {
		return NewBiz(Code_Network, "网络异常，请检查网络后重试", "")
	}
	var re *RemoteError
	if errors.As(err, &re) {
		switch re.Code {
		case "10002", "10018":
			return NewBiz(Code_Token_Invalid, "授权已失效，请稍后重试", re.Code)
		case "10005", "10017", "10030":
			return NewBiz(Code_Credential, "凭证配置错误，请检查 appKey / appSecret", re.Code)
		case "10006":
			return NewBiz(Code_Network, "出口 IP 未加入萤石白名单，请检查网络配置", re.Code)
		case "10007":
			return NewBiz(Code_Rate_Limited, "通道繁忙，请稍后再试", re.Code)
		case "10001":
			return NewBiz(Code_Node_NotFound, "设备 / 通道不存在或参数错误", re.Code)
		}
		return NewBiz(Code_Network, "萤石接口调用失败："+re.Msg, re.Code)
	}
	return NewBiz(Code_Network, "萤石接口调用失败", "")
}

// mapPtzErr 云台错误映射：10001 视为不支持云台（5008），其余下发失败统一 5009。
func mapPtzErr(err error) *BizError {
	if be, ok := AsBizError(err); ok {
		switch be.Code {
		case Code_Network:
			return NewBiz(Code_PTZ_Failed, "云台控制失败：网络异常，请稍后重试", be.Remote)
		case Code_Rate_Limited:
			return be
		case Code_Credential, Code_Token_Invalid:
			return be
		}
		return be
	}
	if errors.Is(err, ErrNetwork) {
		return NewBiz(Code_Network, "网络异常，请检查网络后重试", "")
	}
	var re *RemoteError
	if errors.As(err, &re) {
		switch re.Code {
		case "10001":
			return NewBiz(Code_PTZ_Unsupported, "该设备不支持云台控制", re.Code)
		case "10002", "10018":
			return NewBiz(Code_PTZ_Failed, "云台控制失败：授权已失效，请稍后重试", re.Code)
		case "10005", "10017", "10030":
			return NewBiz(Code_PTZ_Failed, "云台控制失败：设备凭证异常", re.Code)
		case "10007":
			return NewBiz(Code_Rate_Limited, "接口频次受限，请稍后再试", re.Code)
		case "10006":
			return NewBiz(Code_Network, "出口 IP 未加入萤石白名单", re.Code)
		}
		return NewBiz(Code_PTZ_Failed, "云台控制失败，请稍后再试", re.Code)
	}
	return NewBiz(Code_PTZ_Failed, "云台控制失败，请稍后再试", "")
}

// ---------------- 内部结构 ----------------

type remoteDevice struct {
	DeviceSerial string `json:"deviceSerial"`
	DeviceName   string `json:"deviceName"`
	DeviceType   string `json:"deviceType"`
	Status       int    `json:"status"`
	NetAddress   string `json:"netAddress"`
}

type remoteCamera struct {
	DeviceSerial     string `json:"deviceSerial"`
	ChannelNo        int    `json:"channelNo"`
	ChannelName      string `json:"channelName"`
	LocalChannelName string `json:"localChannelName"`
	Status           int    `json:"status"`
	IsEncrypt        int    `json:"isEncrypt"`
	PicUrl           string `json:"picUrl"`
	VideoLevel       int    `json:"videoLevel"`
}

// decodeCamera 解析通道对象并做名称兜底（channelName → localChannelName → 通道 {no}）。
func decodeCamera(raw json.RawMessage) (Channel, error) {
	var rc remoteCamera
	if err := json.Unmarshal(raw, &rc); err != nil {
		return Channel{}, fmt.Errorf("%w: 通道字段解析失败: %v", ErrNetwork, err)
	}
	serial := strings.TrimSpace(rc.DeviceSerial)
	name := strings.TrimSpace(rc.ChannelName)
	if name == "" {
		name = strings.TrimSpace(rc.LocalChannelName)
	}
	if name == "" && rc.ChannelNo > 0 {
		name = fmt.Sprintf("通道 %d", rc.ChannelNo)
	}
	return Channel{
		DeviceSerial: serial,
		ChannelNo:    rc.ChannelNo,
		ChannelName:  name,
		Status:       rc.Status,
		IsEncrypt:    rc.IsEncrypt,
		PicUrl:       strings.TrimSpace(rc.PicUrl),
		VideoLevel:   rc.VideoLevel,
	}, nil
}

// cached 读取未过期缓存（返回副本，避免调用方修改缓存内容）。
func (s *TreeService) cached(accountId uint) ([]Device, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.cache[accountId]
	if !ok || time.Now().After(entry.expireAt) {
		return nil, false
	}
	return copyDevices(entry.devices), true
}

// cachedAny 忽略过期时间读取缓存（10007 降级用）。
func (s *TreeService) cachedAny(accountId uint) ([]Device, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.cache[accountId]
	if !ok {
		return nil, false
	}
	return copyDevices(entry.devices), true
}

func (s *TreeService) store(accountId uint, devices []Device) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache[accountId] = cacheEntry{devices: copyDevices(devices), expireAt: time.Now().Add(s.ttl)}
}

func copyDevices(src []Device) []Device {
	out := make([]Device, len(src))
	for i := range src {
		out[i] = src[i]
		out[i].Channels = append([]Channel(nil), src[i].Channels...)
	}
	return out
}
