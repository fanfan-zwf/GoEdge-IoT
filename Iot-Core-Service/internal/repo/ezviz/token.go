/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 萤石 accessToken 管理（按账号缓存 / 临期刷新 / 失效重取 / 失败熔断）。
*
*       设计依据《组态平台萤石云视频接入设计文档》第 3 章：
*         · token 有效期 7 天，剩余不足 tokenRefreshThreshold 时主动重新换取；
*         · 同一账号同一时刻只允许一个换取流程（进程内互斥），换取后其他等待者直接复用；
*         · 凭证类错误（10005/10017/10030）在 tokenFailureCooldown 内熔断，避免刷爆萤石接口；
*         · token 明文只写回 ezviz_account，不下发前端（播放接口按次下发播放器所需参数）。
 */
package ezviz

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"core/internal/repo/mysql"
)

// TokenManager 账号级 token 管理器（进程内单例）。
type TokenManager struct {
	cipher     *Cipher
	threshold  time.Duration // 剩余有效期低于该值主动刷新
	timeout    time.Duration // 单次请求超时
	cooldown   time.Duration // 凭证失败熔断时长
	retryLimit int           // token 失效后重试次数

	mu    sync.Mutex
	locks map[uint]*sync.Mutex
	fails map[uint]failEntry
}

type failEntry struct {
	until time.Time
	err   *BizError
}

// NewTokenManager 构造管理器；cipher 为 nil 时所有取 token 动作都会失败（接口层已拦未配置）。
func NewTokenManager(cipher *Cipher, threshold, timeout, cooldown time.Duration, retryLimit int) *TokenManager {
	if retryLimit < 0 {
		retryLimit = 0
	}
	return &TokenManager{
		cipher:     cipher,
		threshold:  threshold,
		timeout:    timeout,
		cooldown:   cooldown,
		retryLimit: retryLimit,
		locks:      make(map[uint]*sync.Mutex),
		fails:      make(map[uint]failEntry),
	}
}

// RetryLimit 业务请求遇 token 失效时的最大重试次数
func (m *TokenManager) RetryLimit() int { return m.retryLimit }

func (m *TokenManager) lockOf(accountId uint) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.locks[accountId]
	if !ok {
		l = &sync.Mutex{}
		m.locks[accountId] = l
	}
	return l
}

func (m *TokenManager) failOf(accountId uint) (failEntry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.fails[accountId]
	if !ok {
		return failEntry{}, false
	}
	if time.Now().After(f.until) {
		delete(m.fails, accountId)
		return failEntry{}, false
	}
	return f, true
}

func (m *TokenManager) markFail(accountId uint, be *BizError) {
	if be == nil || m.cooldown <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fails[accountId] = failEntry{until: time.Now().Add(m.cooldown), err: be}
}

func (m *TokenManager) clearFail(accountId uint) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.fails, accountId)
}

// Purge 账号删除 / 改动凭证时清掉本地状态（互斥锁与熔断标记）
func (m *TokenManager) Purge(accountId uint) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.fails, accountId)
}

// clientOf 解密 secret 并构造客户端；解密失败按 5002 处理（需要重新录入 appSecret）。
func (m *TokenManager) clientOf(acc *mysql.EzvizAccount) (*Client, error) {
	if acc == nil {
		return nil, NewBiz(Code_Account_Unavailable, "账号不可用（不存在或已停用）", "")
	}
	if m.cipher == nil {
		return nil, NewBiz(Code_Credential, "萤石加密密钥未配置，无法读取账号凭证", "")
	}
	secret, err := m.cipher.Decrypt(acc.AppSecretEnc)
	if err != nil {
		return nil, NewBiz(Code_Credential, "凭证密文无法解密，请重新录入 appSecret", "")
	}
	client, err := NewClient(acc.PlatformDomain, acc.AppKey, secret, m.timeout)
	if err != nil {
		return nil, NewBiz(Code_Credential, "账号配置非法："+err.Error(), "")
	}
	return client, nil
}

// Client 暴露给调用方（测试连通性、拼播放地址时用）
func (m *TokenManager) Client(acc *mysql.EzvizAccount) (*Client, error) {
	return m.clientOf(acc)
}

// Token 返回可用 token 与客户端：缓存有效直接复用，否则换锁重取。
func (m *TokenManager) Token(ctx context.Context, acc *mysql.EzvizAccount) (string, *Client, error) {
	if acc == nil || !acc.Enabled || acc.Id == 0 {
		return "", nil, NewBiz(Code_Account_Unavailable, "账号不可用（不存在或已停用）", "")
	}
	if tokenUsable(acc, m.threshold) {
		client, err := m.clientOf(acc)
		if err != nil {
			return "", nil, err
		}
		return acc.AccessToken, client, nil
	}
	if f, ok := m.failOf(acc.Id); ok {
		return "", nil, f.err
	}

	lock := m.lockOf(acc.Id)
	lock.Lock()
	defer lock.Unlock()

	// 双检：等锁期间别的请求可能已经换好，避免同一账号重复换取
	if fresh, err := mysql.Ezviz_Account_Get(acc.Id); err == nil && fresh != nil {
		acc = fresh
		if tokenUsable(acc, m.threshold) {
			client, err := m.clientOf(acc)
			if err != nil {
				return "", nil, err
			}
			return acc.AccessToken, client, nil
		}
	}

	token, client, _, err := m.refreshLocked(ctx, acc)
	if err != nil {
		return "", nil, err
	}
	return token, client, nil
}

// Refresh 强制换取一次 token（账号连通性测试用，忽略熔断）。
func (m *TokenManager) Refresh(ctx context.Context, acc *mysql.EzvizAccount) (string, *Client, int64, error) {
	if acc == nil || acc.Id == 0 {
		return "", nil, 0, NewBiz(Code_Account_Unavailable, "账号不可用（不存在或已停用）", "")
	}
	lock := m.lockOf(acc.Id)
	lock.Lock()
	defer lock.Unlock()
	return m.refreshLocked(ctx, acc)
}

// Invalidate 清空账号 token 缓存（业务接口返回 10002 / 10018 时调用，随后重新换取）。
func (m *TokenManager) Invalidate(acc *mysql.EzvizAccount) error {
	if acc == nil || acc.Id == 0 {
		return nil
	}
	if err := mysql.Ezviz_Account_ClearToken(acc.Id); err != nil {
		return err
	}
	acc.AccessToken = ""
	acc.TokenExpireTime = 0
	acc.TokenObtainTime = 0
	return nil
}

// refreshLocked 真正执行 token/get 并写回缓存；调用方必须已持有该账号的锁。
func (m *TokenManager) refreshLocked(ctx context.Context, acc *mysql.EzvizAccount) (string, *Client, int64, error) {
	client, err := m.clientOf(acc)
	if err != nil {
		if be, ok := AsBizError(err); ok {
			m.markFail(acc.Id, be)
		}
		return "", nil, 0, err
	}

	form := url.Values{}
	form.Set("appKey", acc.AppKey)
	form.Set("appSecret", client.appSecret)

	var data struct {
		AccessToken string `json:"accessToken"`
		ExpireTime  int64  `json:"expireTime"`
	}
	if err := client.Post(ctx, Path_Token, form, &data); err != nil {
		be := tokenErr(err)
		if be.Code == Code_Credential {
			m.markFail(acc.Id, be)
		}
		_ = mysql.Ezviz_Account_SetLastError(acc.Id, remoteCodeOf(err), be.Msg)
		return "", nil, 0, be
	}

	token := strings.TrimSpace(data.AccessToken)
	if token == "" {
		be := NewBiz(Code_Credential, "萤石未返回 accessToken，请检查账号凭证", "")
		m.markFail(acc.Id, be)
		_ = mysql.Ezviz_Account_SetLastError(acc.Id, "", be.Msg)
		return "", nil, 0, be
	}

	now := time.Now().UnixMilli()
	if err := mysql.Ezviz_Account_SaveToken(acc.Id, token, data.ExpireTime, now); err != nil {
		return "", nil, 0, fmt.Errorf("写回 token 缓存失败: %w", err)
	}
	acc.AccessToken = token
	acc.TokenExpireTime = data.ExpireTime
	acc.TokenObtainTime = now
	acc.LastErrorCode = ""
	acc.LastErrorMsg = ""
	m.clearFail(acc.Id)
	return token, client, data.ExpireTime, nil
}

// tokenUsable 缓存 token 是否仍可复用：非空且剩余有效期大于阈值。
func tokenUsable(acc *mysql.EzvizAccount, threshold time.Duration) bool {
	if acc == nil || strings.TrimSpace(acc.AccessToken) == "" || acc.TokenExpireTime <= 0 {
		return false
	}
	return acc.TokenExpireTime-time.Now().UnixMilli() > threshold.Milliseconds()
}

// tokenErr 把换取 token 的错误翻译成自有业务码。
func tokenErr(err error) *BizError {
	if be, ok := AsBizError(err); ok {
		return be
	}
	if errors.Is(err, ErrNetwork) {
		return NewBiz(Code_Network, "网络异常，请检查网络后重试", "")
	}
	var re *RemoteError
	if errors.As(err, &re) {
		switch re.Code {
		case "10005", "10017", "10030":
			return NewBiz(Code_Credential, "凭证配置错误，请检查 appKey / appSecret", re.Code)
		case "10006":
			return NewBiz(Code_Network, "出口 IP 未加入萤石白名单，请检查网络配置", re.Code)
		case "10007":
			return NewBiz(Code_Rate_Limited, "萤石接口调用次数已达上限，请稍后再试", re.Code)
		case "10010":
			return NewBiz(Code_Network, "萤石接口签名校验失败，请检查服务器时间", re.Code)
		case "10002", "10018":
			return NewBiz(Code_Token_Invalid, "授权已失效，请稍后重试", re.Code)
		}
		return NewBiz(Code_Credential, "萤石授权失败："+re.Msg, re.Code)
	}
	return NewBiz(Code_Network, "萤石接口调用失败", "")
}

// remoteCodeOf 取萤石原始错误码（仅用于落 last_error_code 与日志）
func remoteCodeOf(err error) string {
	var re *RemoteError
	if errors.As(err, &re) {
		return re.Code
	}
	return ""
}
