/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: AI 服务状态接口 GET /ai/status。
*
*       前端用它决定是否禁用输入框并提示管理员：
*         arkConfigured=false      → 未填方舟 Key / 接入点，问答不可用；
*         collectorConfigured=false → 未填采集器只读凭证，点位与时序工具会报配置缺失；
*         breakerOpen=true         → 方舟连续失败进入熔断冷却，稍后再试。
*       只暴露"是否就绪"这类布尔量与模型标识，不返回任何密钥。
 */
package handler

import (
	"ai/internal/config"
	"ai/internal/repo/ark"

	"github.com/gin-gonic/gin"
)

// api_ai_status 服务就绪状态。
func api_ai_status(ctx *gin.Context) {
	cfg := config.Config

	ctx.Set("Response", []any{200, "ok", gin.H{
		"arkConfigured":       cfg.ArkConfigured(),
		"model":               cfg.ArkModel(),
		"collectorConfigured": cfg.CollectorConfigured(),
		"breakerOpen":         ark.Default().BreakerOpen(),
		"limitPerMinute":      cfg.LIMIT.ChatPerMinute,
	}})
}
