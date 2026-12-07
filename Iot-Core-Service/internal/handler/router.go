/*
* 日期: 2026.11.22（2026.12.05 拆分用户服务，2026.12.07 新增萤石云视频接入）
* 作用: Web API 路由注册入口。登录认证、登录用户、RBAC 与操作日志查询已迁到 Iot-User-Service，
*       本服务（资源服务）只保留媒体管理（RustFS）、组态管理与萤石云代理。
 */
package handler

import (
	"github.com/gin-gonic/gin"
)

func gui_api(r *gin.Engine) {
	// 媒体管理 API（RustFS 对象存储：列桶 + 预签名直传/直读 + 删除）
	media_api_register(r)

	// 组态管理 API（工程 / 画面与版本 / 采集器令牌代理）
	scada_api_register(r)

	// 萤石云视频接入 API（账号凭证 / 设备通道树 / 播放参数 / 云台代理）
	ezviz_api_register(r)
}
