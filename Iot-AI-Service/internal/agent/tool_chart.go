/*
* 日期: 2026.12.07
* 作用: render_chart 工具 —— 把已查到的时序数据以曲线/柱状图展示给用户。
*
*       "让模型点菜，不让模型搬数据"：模型只输出一条结构化图表指令
*       （图表类型 / 标题 / 用哪次查询的结果），真正的 x/y 数据由后端从
*       ai_tool_trace.series_json 取，ECharts option 由前端模板拼装。
*
*       本工具不查询数据、不修改数据：
*         1) 数据以 query_ts_data 那一次的快照为准，避免"文字说 46.2、图上 47.8"；
*         2) 绘图不再消耗一次采集服务调用（采集器 AK 只有两个只读主题）。
*
*       返回结构里的 Action 带 json:"-"：只由 Agent 循环抽出来推 SSE / 落库，
*       绝不回传给模型（否则模型会复述一堆前端字段）。
 */
package agent

import (
	"ai/internal/config"
	"ai/internal/repo/mysql"

	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Tool_Render_Chart 表现层工具名（不计入 AGENT.max_tool_rounds）。
const Tool_Render_Chart = config.Tool_Render_Chart

// Render_Chart_Args 模型传入的绘图参数。
type Render_Chart_Args struct {
	TraceID    int64   `json:"traceId"`
	ChartType  string  `json:"chartType"`
	Title      string  `json:"title"`
	SeriesName string  `json:"seriesName"`
	YAxisName  string  `json:"yAxisName"`
	Threshold  float64 `json:"threshold"`
	ShowArea   bool    `json:"showArea"`
}

// Render_Chart_Result 回给模型的结果；Action 不参与序列化。
type Render_Chart_Result struct {
	Ok      bool           `json:"ok,omitempty"`
	ChartID string         `json:"chartId,omitempty"`
	Error   string         `json:"error,omitempty"`
	Message string         `json:"message,omitempty"`
	Action  map[string]any `json:"-"`
}

// Chart_Action 实现 Action_Provider：Agent 循环据此推 action 事件并落库。
func (r *Render_Chart_Result) Chart_Action() map[string]any { return r.Action }

// Action_Provider 表现层工具的结果接口：返回结构化动作（图表等）。
type Action_Provider interface {
	Chart_Action() map[string]any
}

// run_render_chart 生成一条图表动作。
func run_render_chart(ctx context.Context, rawArgs string) (any, error) {
	var a Render_Chart_Args
	if err := json.Unmarshal([]byte(rawArgs), &a); err != nil {
		return &Render_Chart_Result{Error: "BAD_ARGUMENTS", Message: "绘图参数不是合法 JSON"}, nil
	}

	// 1) 类型白名单：时序数据只支持 line / bar（饼图语义不成立，见设计文档 §7）
	if a.ChartType != "line" && a.ChartType != "bar" {
		return &Render_Chart_Result{Error: "BAD_ARGUMENTS", Message: "chartType 只支持 line / bar"}, nil
	}

	// 2) 标题裁剪（防止模型写小作文）
	a.Title = truncate_runes(strings.TrimSpace(a.Title), 40)
	if a.Title == "" {
		a.Title = "查询结果"
	}
	a.SeriesName = truncate_runes(strings.TrimSpace(a.SeriesName), 40)
	a.YAxisName = truncate_runes(strings.TrimSpace(a.YAxisName), 40)

	// 3) traceId 兜底：未传则取本消息最近一次成功的时序查询
	tr, err := mysql.Tool_Trace_Resolve_Chart(ctx, tool_message_id(ctx), uint64(max64(a.TraceID, 0)))
	if err != nil {
		return &Render_Chart_Result{Error: "QUERY_FAILED", Message: "读取绘图数据失败，请稍后重试"}, nil
	}
	if tr == nil || strings.TrimSpace(tr.Series_JSON) == "" {
		return &Render_Chart_Result{
			Error:   "TRACE_NOT_FOUND",
			Message: "没有可绘制的数据，请先调用 query_ts_data 查询时序（agg=raw 或指定 interval）",
		}, nil
	}

	// 4) 组装 action：chartId 由 msgID + 毫秒确定一次，attach 回放按它去重
	action := map[string]any{
		"actionType": "render_chart",
		"chartId":    fmt.Sprintf("c_%d_%d", tool_message_id(ctx), time.Now().UnixMilli()),
		"traceId":    tr.Id,
		"chartType":  a.ChartType,
		"title":      a.Title,
		"seriesName": a.SeriesName,
		"yAxisName":  a.YAxisName,
		"threshold":  a.Threshold,
		"showArea":   a.ShowArea,
	}

	return &Render_Chart_Result{Ok: true, ChartID: action["chartId"].(string), Action: action}, nil
}

// max64 取两个 int64 的较大值（traceId 兜底用）。
func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
