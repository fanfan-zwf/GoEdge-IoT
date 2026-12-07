/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 图表取数接口 —— POST /ai/tool/series。
*
*       前端收到 action 事件后按 traceId 二次取数：action 里只有"怎么画"
*       （图表类型 / 标题 / 阈值），真正的 x/y 点永远走本接口按需拉取。
*       这样 SSE 与 ai_message.actions 都保持轻量（KB 级），800 点曲线不会
*       把会话记录撑大，也不会进模型上下文。
*
*       越权口径：traceId 必须能回溯到"本人会话下的 assistant 消息"，
*       否则一律 404（不区分不存在与无权限，避免探测他人数据）。
 */
package handler

import (
	"ai/internal/agent"
	"ai/internal/config"
	"ai/internal/repo/mysql"

	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// aiToolSeriesRequest /ai/tool/series 入参
type aiToolSeriesRequest struct {
	TraceID uint64 `json:"traceId"`
}

// overLimitRange 超限区间（前端据此画 markArea）
type overLimitRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// aiToolSeriesResponse 绘图数据响应（与 series_json 同构，另加 traceId/tag/overLimit）。
type aiToolSeriesResponse struct {
	TraceID uint64 `json:"traceId"`
	Tag     string `json:"tag"`
	agent.Chart_Series
	OverLimit []overLimitRange `json:"overLimit,omitempty"`
}

// api_ai_tool_series 按 traceId 取某次时序查询的绘图数据。
func api_ai_tool_series(ctx *gin.Context) {
	userID := currentUserID(ctx)
	if userID == 0 {
		ctx.Set("Response", []any{401, "缺少访问凭证（" + HeaderAccountToken + "）"})
		return
	}

	// 灰度关闭时不暴露绘图数据（工具也不会注册）
	if !config.Config.CHART.Enabled {
		ctx.Set("Response", []any{http.StatusForbidden, "图表功能未开启"})
		return
	}

	var req aiToolSeriesRequest
	if err := ctx.BindJSON(&req); err != nil || req.TraceID == 0 {
		ctx.Set("Response", []any{417, "traceId 不能为空"})
		return
	}

	dbCtx := ctx.Request.Context()
	trace, err := mysql.Tool_Trace_Get_Owned_Series(dbCtx, userID, req.TraceID)
	if err != nil {
		log.Printf("ERROR 查询绘图轨迹失败 uid=%d trace=%d: %v", userID, req.TraceID, err)
		ctx.Set("Response", []any{520, "查询绘图数据失败"})
		return
	}
	if trace == nil {
		ctx.Set("Response", []any{http.StatusNotFound, "记录不存在"})
		return
	}

	var series agent.Chart_Series
	if err := json.Unmarshal([]byte(trace.Series_JSON), &series); err != nil || len(series.X) == 0 {
		ctx.Set("Response", []any{http.StatusNotFound, "该记录没有可绘制的数据"})
		return
	}

	resp := aiToolSeriesResponse{
		TraceID:      trace.Id,
		Tag:          tag_of_arguments(trace.Arguments_Json),
		Chart_Series: series,
	}
	// 超限区间由服务端算好，前端只负责画，避免两边口径不一致
	if series.Threshold > 0 {
		resp.OverLimit = calc_over_ranges(series.X, series.Y, series.Threshold)
	}

	ctx.Set("Response", []any{200, "ok", resp})
}

// tag_of_arguments 从 query_ts_data 的参数里取点位 Tag（轨迹里一定有）。
func tag_of_arguments(raw string) string {
	var args struct {
		Tag string `json:"tag"`
	}
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return ""
	}
	return strings.TrimSpace(args.Tag)
}

// calc_over_ranges 计算连续超限区间：从首个超限点起，到首个未超限点（含）止；
// null 断点视为区间结束。阈值 <=0 或点不足时返回空。
func calc_over_ranges(x []string, y []*float64, threshold float64) []overLimitRange {
	out := make([]overLimitRange, 0, 4)
	if threshold <= 0 || len(x) == 0 {
		return out
	}

	start := ""
	for i := 0; i < len(x) && i < len(y); i++ {
		over := y[i] != nil && *y[i] > threshold
		if over {
			if start == "" {
				start = x[i]
			}
			continue
		}
		if start != "" {
			out = append(out, overLimitRange{Start: start, End: x[i]})
			start = ""
		}
	}
	if start != "" {
		out = append(out, overLimitRange{Start: start, End: x[len(x)-1]})
	}
	return out
}
