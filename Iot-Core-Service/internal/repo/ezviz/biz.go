/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 萤石云代理层的自有错误码与错误封装。
*
*       设计依据《组态平台萤石云视频接入设计文档》5.7：
*         5001 账号不可用 / 5002 凭证错误 / 5003 授权失效 / 5004 通道不存在 /
*         5005 频次受限 / 5006 网络超时 / 5007 加密缺验证码 / 5008 不支持云台 / 5009 PTZ 失败。
*       框架的 Response_Use 直接拿 code 当 HTTP 状态（>599 会 panic），
*       因此 5001–5009 只能放在响应体 Data.ezvizCode，HTTP 状态按 HTTPStatusOf 映射。
 */
package ezviz

import "errors"

// 自有业务错误码（与设计文档 5.7 完全一致）
const (
	Code_Account_Unavailable = 5001 // 账号不存在 / 已停用
	Code_Credential          = 5002 // appKey / appSecret 配置错误
	Code_Token_Invalid       = 5003 // token 重取后仍失效
	Code_Node_NotFound       = 5004 // 设备 / 通道不存在或不属于该账号
	Code_Rate_Limited        = 5005 // 萤石接口频次受限且无缓存
	Code_Network             = 5006 // 网络 / 超时 / 出口 IP 受限
	Code_Encrypt_Required    = 5007 // 加密通道缺验证码（前端本地处理）
	Code_PTZ_Unsupported     = 5008 // 设备不支持云台
	Code_PTZ_Failed          = 5009 // 云台动作下发失败
)

// BizError 代理层对外统一的业务错误：Code 写进 Data.ezvizCode，
// Remote 保留萤石原始 code 供排查（前端不展示，日志保留）。
type BizError struct {
	Code   int
	Msg    string
	Remote string
}

func (e *BizError) Error() string {
	if e.Remote != "" {
		return e.Msg + "（remote=" + e.Remote + "）"
	}
	return e.Msg
}

// NewBiz 构造业务错误
func NewBiz(code int, msg, remote string) *BizError {
	return &BizError{Code: code, Msg: msg, Remote: remote}
}

// AsBizError 提取业务错误；非业务错误返回 ok=false
func AsBizError(err error) (*BizError, bool) {
	var be *BizError
	if errors.As(err, &be) {
		return be, true
	}
	return nil, false
}

// HTTPStatusOf 自有码 → 合法 HTTP 状态（框架拿 code 当 HTTP 状态，必须 ≤ 599）。
func HTTPStatusOf(code int) int {
	switch code {
	case Code_Account_Unavailable, Code_Node_NotFound:
		return 404
	case Code_Credential, Code_Encrypt_Required, Code_PTZ_Unsupported:
		return 400
	case Code_Rate_Limited:
		return 429
	case Code_Network:
		return 504
	case Code_Token_Invalid, Code_PTZ_Failed:
		return 502
	}
	return 400
}
