/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: Agent 工具注册表。
*
*       一期只注册两个只读工具（白名单硬编码，不做配置化）：
*         get_tag_dict   —— 按关键词查点位候选（Tag / 中文描述）；
*         query_ts_data  —— 按精确 Tag + 绝对时间区间查历史时序并聚合。
*
*       工具执行业务错误（点位不存在 / 无数据 / 上游超时）不走 Go error 链路上的
*       "请求失败"语义，而是包装成 Tool_Error 序列化后以 role=tool 内容回传模型，
*       让模型自己向用户解释缺什么，对话不中断。
 */
package agent

import (
	"ai/internal/config"
	"ai/internal/repo/ark"

	"context"
	"encoding/json"
	"fmt"
)

// 工具错误码：随 tool 消息回传给模型，同时落 ai_tool_trace.error_code。
const (
	Err_Code_Invalid_Argument         = "INVALID_ARGUMENT"         // 模型给的参数不合法
	Err_Code_Tag_Not_Found            = "TAG_NOT_FOUND"            // 点位不存在（附候选）
	Err_Code_No_Data                  = "NO_DATA"                  // 区间内无样本
	Err_Code_Upstream_Timeout         = "UPSTREAM_TIMEOUT"         // 采集服务超时
	Err_Code_Query_Failed             = "QUERY_FAILED"             // 采集服务返回业务错误 / 网络失败
	Err_Code_Collector_Not_Configured = "COLLECTOR_NOT_CONFIGURED" // 未配置采集器只读凭证
	Err_Code_Collector_Denied         = "COLLECTOR_DENIED"         // 采集器 401/403（AK 未授权）
)

// Tag_Candidate 点位候选（get_tag_dict 的返回元素，也是 TAG_NOT_FOUND 的提示）。
type Tag_Candidate struct {
	Tag        string  `json:"tag"`        // 精确 Tag，后续 query_ts_data 必须原样使用
	Name       string  `json:"name"`       // 中文描述
	DataType   string  `json:"dataType"`   // bool / int32 / float / string ...
	ReadWrite  string  `json:"readWrite"`  // none / read / write / readwrite
	MatchScore float64 `json:"matchScore"` // 0~1，越大越可信
}

// Tool_Error 工具业务错误：序列化后作为 tool 消息内容回传模型。
type Tool_Error struct {
	Code       string          `json:"error"`
	Message    string          `json:"message,omitempty"`
	Candidates []Tag_Candidate `json:"candidates,omitempty"`
}

func (e *Tool_Error) Error() string {
	if e.Message == "" {
		return e.Code
	}
	return e.Code + ": " + e.Message
}

// tool_error 构造一条工具业务错误。
func tool_error(code, format string, args ...any) *Tool_Error {
	return &Tool_Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Tool 一个可被模型调用的工具。
// Run 成功时返回任意可 JSON 序列化的结构（*Tag_Dict_Result / *TS_Result / *Render_Chart_Result），
// 失败时返回 error（*Tool_Error 或其包装），由 Agent 统一序列化回传。
// Presentation=true 表示表现层工具（如图表）：不查询数据、不计入 AGENT.max_tool_rounds。
type Tool struct {
	Name         string
	Description  string
	Parameters   json.RawMessage
	Run          func(ctx context.Context, rawArgs string) (any, error)
	Presentation bool
}

// tool_order 注册顺序即发给模型的顺序（保持稳定，便于排查）。
var tool_order = []string{
	Tool_Get_Tag_Dict,
	Tool_Query_TS_Data,
	Tool_Locate_Event,
	Tool_Render_Chart,
}

// 工具名常量
const (
	Tool_Get_Tag_Dict  = "get_tag_dict"
	Tool_Query_TS_Data = "query_ts_data"
)

// tools 工具白名单：三个只读工具 + 一个表现层工具，新增工具必须同时补 Prompt 使用说明。
var tools = map[string]Tool{
	Tool_Get_Tag_Dict: {
		Name:        Tool_Get_Tag_Dict,
		Description: "按关键词查询点位候选。用户用中文设备名/描述描述对象（如「1#搅拌器频率」）时先调用本工具拿到精确 Tag，不要凭空猜 Tag。返回 candidates 与 ambiguous；ambiguous=true 或候选分差很小时应先向用户确认是哪个点位。",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"keyword": {"type": "string", "description": "点位 Tag 片段或中文描述关键词，如「搅拌器」「FIC101」「频率」"},
				"limit": {"type": "number", "description": "返回候选数量，默认 5，最大 10"}
			},
			"required": ["keyword"]
		}`),
		Run: run_get_tag_dict,
	},
	Tool_Query_TS_Data: {
		Name:        Tool_Query_TS_Data,
		Description: "查询单个点位的指定时间区间历史数据并做统计聚合。tag 必须是 get_tag_dict 返回的精确 Tag；时间必须是绝对时间（带时区），跨度不超过 31 天。返回 max/min/avg/sum/count 与超阈值统计，需要趋势时传 interval 或 agg=raw 取降采样序列。",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"tag": {"type": "string", "description": "精确点位 Tag，必须与 get_tag_dict 的 tag 完全一致"},
				"startTime": {"type": "string", "description": "开始时间，ISO8601 带时区，如 2026-12-06T00:00:00+08:00"},
				"endTime": {"type": "string", "description": "结束时间，ISO8601 带时区，如 2026-12-06T23:59:59+08:00"},
				"agg": {"type": "string", "enum": ["raw", "avg", "max", "min", "sum", "count"], "description": "聚合方式，默认 avg"},
				"threshold": {"type": "number", "description": "可选阈值：统计超过该值的样本数、持续时长与首次出现时间"},
				"interval": {"type": "string", "enum": ["1m", "5m", "15m", "1h", "1d"], "description": "可选降采样间隔，给出后返回 series（最多 200 点）"}
			},
			"required": ["tag", "startTime", "endTime"]
		}`),
		Run: run_query_ts_data,
	},
	Tool_Locate_Event: {
		Name: Tool_Locate_Event,
		Description: "在历史时序里定位状态跃变时刻（如泵停止/启动），用户要「停止前后」「启动前后」的曲线但没给时刻时先调本工具，不要反问用户。" +
			"drop：从 ≥threshold 跌到 <threshold（停止/掉线）；rise：从 <threshold 升到 ≥threshold（启动）。" +
			"返回的 windowStart/windowEnd 就是每个事件前后各 windowMinutes 分钟的查询窗口，可直接原样传给 query_ts_data。" +
			"区间最长 1 天；密集点位数据量大时可能只扫到部分区间，返回 truncated=true 与 scannedFrom，可把 endTime 设为 scannedFrom 继续向前查。",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"tag": {"type": "string", "description": "精确点位 Tag，必须与 get_tag_dict 的 tag 完全一致"},
				"startTime": {"type": "string", "description": "搜索开始时间，ISO8601 带时区；省略默认最近 6 小时；跨度最多 1 天（更早按日期分段查）"},
				"endTime": {"type": "string", "description": "搜索结束时间，ISO8601 带时区；省略默认当前时间"},
				"threshold": {"type": "number", "description": "状态分界值（必填）：电流/功率类取接近 0 的值（如 0.5），须与点位量纲一致"},
				"direction": {"type": "string", "enum": ["drop", "rise"], "description": "drop 找停止（默认），rise 找启动"},
				"limit": {"type": "number", "description": "返回最近多少次跃变，默认 3，最大 10"},
				"windowMinutes": {"type": "number", "description": "事件前后各取多少分钟（生成 windowStart/windowEnd），默认 10"}
			},
			"required": ["tag", "threshold"]
		}`),
		Run: run_locate_event,
	},
	Tool_Render_Chart: {
		Name: Tool_Render_Chart,
		Description: "把已经查到的时序数据以曲线或柱状图展示给用户。只能在成功调用 query_ts_data 之后使用；" +
			"本工具不查询数据、不修改数据，只决定图怎么画。用户说「画出来」「看曲线」「看趋势」「对比一下」时必须调用。",
		Parameters: json.RawMessage(`{
			"type": "object",
			"properties": {
				"traceId": {"type": "integer", "description": "要绘制的数据来自哪一次 query_ts_data 调用，取该次返回体中的 traceId；省略则默认取本次回答中最近一次成功的时序查询"},
				"chartType": {"type": "string", "enum": ["line", "bar"], "description": "line：连续时间序列曲线（最常用）；bar：离散区间或分类对比柱状图"},
				"title": {"type": "string", "description": "图表标题，包含点位名与时间范围，例如「1#絮凝搅拌器频率 · 近3天」，不超过 40 字"},
				"seriesName": {"type": "string", "description": "图例名称，一般是点位简称，例如「频率反馈」"},
				"yAxisName": {"type": "string", "description": "Y 轴名称与单位，例如「频率 (Hz)」；单位必须来自点位字典，不确定就只写名称"},
				"threshold": {"type": "number", "description": "可选。用户提到的限值，用于在图上画一条红色阈值参考线，例如 45"},
				"showArea": {"type": "boolean", "description": "可选。line 类型是否填充曲线下方区域，默认 false"}
			},
			"required": ["chartType", "title"]
		}`),
		Run:          run_render_chart,
		Presentation: true,
	},
}

// Definitions 生成请求体的 tools 数组（顺序固定；灰度关闭时不注册表现层工具）。
func Definitions() []ark.ToolDef {
	defs := make([]ark.ToolDef, 0, len(tool_order))
	for _, name := range tool_order {
		t, ok := tools[name]
		if !ok {
			continue
		}
		if t.Presentation && !config.Config.CHART.Enabled {
			continue
		}
		def := ark.ToolDef{Type: "function"}
		def.Function.Name = t.Name
		def.Function.Description = t.Description
		def.Function.Parameters = t.Parameters
		defs = append(defs, def)
	}
	return defs
}

// Presentation_Definitions 只含表现层工具（图表）。
// 数据工具轮次用尽后仍要向模型提供它：画图不查数据、不占轮次，
// 否则模型查完最后一批数据后无法出图只能空手总结。
func Presentation_Definitions() []ark.ToolDef {
	defs := make([]ark.ToolDef, 0, 1)
	for _, name := range tool_order {
		t, ok := tools[name]
		if !ok || !t.Presentation || !config.Config.CHART.Enabled {
			continue
		}
		def := ark.ToolDef{Type: "function"}
		def.Function.Name = t.Name
		def.Function.Description = t.Description
		def.Function.Parameters = t.Parameters
		defs = append(defs, def)
	}
	return defs
}

// lookup_tool 按名取工具；未注册或已被灰度关闭的，一律拒绝。
func lookup_tool(name string) (Tool, bool) {
	t, ok := tools[name]
	if !ok {
		return Tool{}, false
	}
	if t.Presentation && !config.Config.CHART.Enabled {
		return Tool{}, false
	}
	return t, true
}

// tool_status_text 工具执行期间展示给用户的进度文案。
func tool_status_text(name string) string {
	switch name {
	case Tool_Get_Tag_Dict:
		return "正在查询点位字典"
	case Tool_Locate_Event:
		return "正在定位状态变化时刻"
	case Tool_Query_TS_Data:
		return "正在查询时序数据"
	case Tool_Render_Chart:
		return "正在生成图表"
	}
	return "正在调用工具"
}
