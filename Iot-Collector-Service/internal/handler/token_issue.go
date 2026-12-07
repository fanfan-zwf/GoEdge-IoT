/*
* 日期: 2026.11.22
* 作者: 范范zwf
* 作用: 令牌代登签发的公共实现。原先只有内部 MQTT 的 /token 主题能"替别人登录"，
*       Iot-Core-Service 这类中控服务需要一份可通过 HTTP 调用的同类能力：
*       它用自己的 AK/SK 过 HMAC 鉴权，为指定的业务用户换发短(access)/长(refresh)令牌，
*       再把短令牌下发给浏览器直连本服务取实时值。
*
*       关键约束：这里签发的令牌 IP 一律置空。标准登录/刷新会用 newTokenInfo 把令牌
*       绑定到调用方 IP，而中控服务换令牌的是自己的进程、使用令牌的是浏览器，两者 IP
*       必然不同；一旦绑定，浏览器首次请求就会命中 ipChanged → Auth_Account_Token_Logout，
*       把该账号的所有会话整体踢下线。置空即跳过 IP 一致性校验（见 ipChanged 对空值的处理）。
 */
package handler

import (
	"collector/internal/repo/mysql"
	"collector/internal/repo/redis"
	"collector/pkg/security"
	"fmt"
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// IssueToken_Bytes 代登签发令牌的随机字节数，与 MQTT 通路原值一致
	IssueToken_Bytes = 32
	// IssueToken_Default_Access_TTL 短令牌默认有效期
	IssueToken_Default_Access_TTL = 15 * time.Minute
	// IssueToken_Default_Refresh_TTL 长令牌默认有效期
	IssueToken_Default_Refresh_TTL = 168 * time.Hour
	// IssueToken_Max_Access_TTL 短令牌上限：它是下发到浏览器的凭证，不允许配成数天
	IssueToken_Max_Access_TTL = 12 * time.Hour

	// tokenSubjectApi 令牌会话主体标记：中控服务（如 Iot-Core）只用 AK/SK 为自身接口账号
	// 代登换票时写入，请求期据此把主体按 API 客户端裁决 RBAC（详见 Auth_Middleware 访问令牌分支）。
	tokenSubjectApi = "api"
)

// TokenIssueReq 令牌换发/续签入参。HTTP 与内部 MQTT 两条通路共用同一份 JSON 语义。
// TTL 用 duration 字符串（"15m0s"/"168h"），留空回退默认值。
// WithAccessToken/WithRefreshToken 控制各签发哪种令牌：均为 nil 时两者都签发；
// 只要长令牌置 with_access_token=false，反之亦然。
// RenewToken 非空时走"长换短"续签：从中解析出会话账号，跳过 access_key 入参。
type TokenIssueReq struct {
	AccessKey       string `json:"access_key"`
	AccessTokenTTL  string `json:"access_token_ttl"`
	RefreshTokenTTL string `json:"refresh_token_ttl"`

	// Subject 代登主体类型："api"=为接口账号(api_key)换票（中控仅凭 AK/SK 自用），
	// 其余/留空=为登录用户(user_account)换票（内部 MQTT 设备代登等既有场景）。
	Subject string `json:"subject"`

	WithAccessToken  *bool `json:"with_access_token"`
	WithRefreshToken *bool `json:"with_refresh_token"`

	RenewToken string `json:"renew_token"`
}

// TokenIssueResult 签发结果。令牌明文只在响应/回执里出现，绝不入库。
type TokenIssueResult struct {
	AccessKey      string        `json:"access_key"`
	UserId         uint          `json:"user_id"`
	TokenType      string        `json:"token_type"`
	AccessToken    string        `json:"access_token,omitempty"`
	RefreshToken   string        `json:"refresh_token,omitempty"`
	ExpiresIn      int64         `json:"expires_in,omitempty"`
	RefreshExpires int64         `json:"refresh_expires,omitempty"`
	AccessTTL      time.Duration `json:"-"`
	RefreshTTL     time.Duration `json:"-"`
	WithAccess     bool          `json:"-"`
	WithRefresh    bool          `json:"-"`
	Renewed        bool          `json:"-"` // 本次是否由长令牌续签而来（仅影响审计字段）
}

// TokenIssueError 签发失败的分类错误。Code 对齐本服务响应码约定，
// 便于 HTTP 通路直接透传，MQTT 通路只取 Msg 写回执与日志。
type TokenIssueError struct {
	Code int
	Msg  string
}

func (e *TokenIssueError) Error() string { return e.Msg }

// ResponseData 组装对外返回的令牌体，HTTP 与内部 MQTT 回执共用一份，避免两条通路字段不一致。
// 未签发的令牌类型不出现对应字段（而非返回空串），与旧 MQTT 回执行为一致。
func (r *TokenIssueResult) ResponseData() map[string]any {
	data := map[string]any{
		"access_key": r.AccessKey,
		"token_type": r.TokenType,
	}
	if r.AccessToken != "" {
		data["access_token"] = r.AccessToken
		data["expires_in"] = r.ExpiresIn
	}
	// 续签场景不回传长令牌（未轮换，调用方手上那份仍然有效）
	if r.RefreshToken != "" {
		data["refresh_token"] = r.RefreshToken
		data["refresh_expires"] = r.RefreshExpires
	}
	return data
}

// IssueTokens 为 access_key 代登签发短/长令牌并直写 Redis（不落账户表）。
// userAgent 用于标记签发来源（如 internal-mqtt / core-proxy），写进会话便于追查。
// 调用方负责审计落库：本函数只做校验、签发与结果组装，不写日志表。
func IssueTokens(req TokenIssueReq, userAgent string) (*TokenIssueResult, *TokenIssueError) {
	if userAgent == "" {
		userAgent = "issue-token"
	}

	// 缺省两者都签发（向后兼容早期只传 access_key 的调用方）
	withAccess := req.WithAccessToken == nil || *req.WithAccessToken
	withRefresh := req.WithRefreshToken == nil || *req.WithRefreshToken
	if !withAccess && !withRefresh {
		return nil, &TokenIssueError{417, "with_access_token 与 with_refresh_token 不能同时为 false"}
	}

	accessKey := req.AccessKey
	renewed := false
	isApi := req.Subject == tokenSubjectApi

	// 长换短：账号身份以长令牌会话为准，避免调用方指定任意 access_key 冒名续签
	if req.RenewToken != "" {
		info, ok, err := redis.Auth_Refresh_Token_Get(req.RenewToken)
		if err != nil {
			return nil, &TokenIssueError{521, "读取续签令牌失败"}
		}
		if !ok {
			return nil, &TokenIssueError{401, "续签令牌无效或已过期"}
		}
		if accessKey != "" && accessKey != info.Access_Key {
			return nil, &TokenIssueError{417, "access_key 与续签令牌所属账号不一致"}
		}
		accessKey = info.Access_Key
		isApi = info.Subject == tokenSubjectApi // 续签沿用长令牌原主体类型，不容中途切换
		renewed = true
	}
	if accessKey == "" {
		return nil, &TokenIssueError{417, "access_key 与 renew_token 不能同时为空"}
	}

	// 令牌要内嵌主体 id（请求期 RBAC/日志直接取用、不再查库），故必须解析出签发主体。
	// api 主体查 api_key 表（中控仅凭 AK/SK 为自身接口账号换票，不触碰登录用户表），
	// 其余查 user_account（既有业务用户代登）。两者 id 空间独立，靠会话 Subject 标记区分。
	var (
		subjectId  uint
		subjectKey string
		subjectStr string
	)
	if isApi {
		k, found, err := mysql.ApiKey__Query_By_Access_Key(accessKey)
		if err != nil {
			return nil, &TokenIssueError{520, "查询接口账号失败: " + err.Error()}
		}
		if !found {
			return nil, &TokenIssueError{401, "access_key 对应的接口账号不存在"}
		}
		if k.Enable != 1 {
			return nil, &TokenIssueError{403, "接口账号已禁用"}
		}
		if !k.Expire_At.IsZero() && time.Now().After(k.Expire_At) {
			return nil, &TokenIssueError{403, "接口账号已过期"}
		}
		subjectId, subjectKey, subjectStr = k.Id, k.Access_Key, tokenSubjectApi
	} else {
		uacc, found, err := mysql.User__Query_By_Access_Key(accessKey)
		if err != nil {
			return nil, &TokenIssueError{520, "查询账号失败: " + err.Error()}
		}
		if !found {
			return nil, &TokenIssueError{401, "access_key 对应的登录用户不存在"}
		}
		// 禁用/删除的账号不再换发：长令牌本身要到 TTL 才消失，这里补一道闸，
		// 免得管理员已经停用的账号还能被中控服务持续续命。
		if deny := userStatusDeny(uacc); deny != nil {
			msg := "账号不可用"
			if len(deny) > 1 {
				if s, ok := deny[1].(string); ok {
					msg = s
				}
			}
			return nil, &TokenIssueError{403, msg}
		}
		subjectId, subjectKey = uacc.Id, uacc.Access_Key
	}

	accessTTL, err := ParseTokenTTL(req.AccessTokenTTL, IssueToken_Default_Access_TTL)
	if err != nil {
		return nil, &TokenIssueError{417, "access_token_ttl " + err.Error()}
	}
	if accessTTL > IssueToken_Max_Access_TTL {
		return nil, &TokenIssueError{417, fmt.Sprintf("access_token_ttl 不得超过 %s", IssueToken_Max_Access_TTL)}
	}
	refreshTTL, err := ParseTokenTTL(req.RefreshTokenTTL, IssueToken_Default_Refresh_TTL)
	if err != nil {
		return nil, &TokenIssueError{417, "refresh_token_ttl " + err.Error()}
	}

	session := redis.Auth_Token_Info{
		User_Id:    subjectId,
		Access_Key: subjectKey,
		Subject:    subjectStr,
		IP:         "", // 置空跳过 IP 一致性校验：签发方与使用方不是同一台机器
		User_Agent: userAgent,
		Issued_At:  time.Now(),
	}

	out := &TokenIssueResult{
		AccessKey:   subjectKey,
		UserId:      subjectId,
		TokenType:   "Bearer",
		AccessTTL:   accessTTL,
		RefreshTTL:  refreshTTL,
		WithAccess:  withAccess,
		WithRefresh: withRefresh,
		Renewed:     renewed,
	}

	if withAccess {
		token, err := security.GenKey(IssueToken_Bytes)
		if err != nil {
			return nil, &TokenIssueError{500, "生成访问令牌失败: " + err.Error()}
		}
		if err := redis.Auth_Access_Token_Add(token, session, accessTTL); err != nil {
			return nil, &TokenIssueError{521, "写入访问令牌失败"}
		}
		out.AccessToken = token
		out.ExpiresIn = int64(accessTTL.Seconds())
	}

	// 续签场景保留传入的长令牌不轮换：中控服务已存下它，轮换会让旧值瞬间失效、
	// 并发请求全部撞墙；长令牌自然到期后再走一次 AK/SK 全量换发即可。
	if withRefresh && !renewed {
		token, err := security.GenKey(IssueToken_Bytes)
		if err != nil {
			return nil, &TokenIssueError{500, "生成刷新令牌失败: " + err.Error()}
		}
		if err := redis.Auth_Refresh_Token_Add(token, session, refreshTTL); err != nil {
			return nil, &TokenIssueError{521, "写入刷新令牌失败"}
		}
		out.RefreshToken = token
		out.RefreshExpires = int64(refreshTTL.Seconds())
	} else if withRefresh && renewed {
		out.RefreshExpires = int64(refreshTTL.Seconds())
	}

	return out, nil
}

// ParseTokenTTL 解析 duration 字符串，空值回退默认，非法报错。
func ParseTokenTTL(s string, def time.Duration) (time.Duration, error) {
	if s == "" {
		return def, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("不是合法的时长(%s): %v", s, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("必须为正数，收到 %s", s)
	}
	return d, nil
}

// api_internal_issue_token 服务间令牌代登签发：调用方（Iot-Core-Service）用自己的 AK/SK
// 过 HMAC 鉴权 + RBAC，为指定业务用户换发短/长令牌，再自行把短令牌下发前端。
// 有意不做路径豁免：签发能力等同一次登录，必须同时受签名与权限点 internal/issue-token 约束。
func api_internal_issue_token(ctx *gin.Context) {
	var req TokenIssueReq
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}

	// 只凭 AK/SK 为自身接口账号换票：api 主体强制以 HMAC 已鉴权的调用方 access_key 为准，
	// 绝不允许拿着一个 AK 去冒名签发另一个接口账号的令牌（renew 场景由会话反查，不覆盖）。
	if req.Subject == tokenSubjectApi && req.RenewToken == "" {
		req.AccessKey = ctx.GetString(CtxKeyAccessKey)
		if req.AccessKey == "" {
			ctx.Set("Response", []any{401, "未取得调用方接口账号身份"})
			return
		}
	}

	res, fail := IssueTokens(req, "core-proxy")
	if fail != nil {
		log.Printf("WARN 令牌代登签发被拒 | path=%s | access_key=%s | renew=%v | code=%d | %s",
			ctx.Request.URL.Path, req.AccessKey, req.RenewToken != "", fail.Code, fail.Msg)
		ctx.Set("Response", []any{fail.Code, fail.Msg})
		return
	}

	// 签发等同一次登陆，记 Log_Operate_Login；操作人是调用方 AK/SK 账号，被代登的用户与
	// 签发种类写在 detail 里，令牌明文绝不入库。
	actor, ok := currentActor(ctx)
	if ok {
		logLogin(ctx, actor.src, actor.accountId, actor.accessKey, gin.H{
			"action":            "issue_token",
			"target_access_key": res.AccessKey,
			"user_id":           res.UserId,
			"renewed":           res.Renewed,
			"with_access":       res.WithAccess,
			"with_refresh":      res.WithRefresh,
			"access_ttl":        res.AccessTTL.String(),
			"refresh_ttl":       res.RefreshTTL.String(),
			"ip_bound":          false,
		})
	}

	data := gin.H{}
	for k, v := range res.ResponseData() {
		data[k] = v
	}
	ctx.Set("Response", []any{200, "ok", data})
}
