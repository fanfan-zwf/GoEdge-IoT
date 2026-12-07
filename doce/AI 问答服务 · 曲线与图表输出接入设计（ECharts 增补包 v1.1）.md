# AI 问答服务 · 曲线与图表输出接入设计（ECharts 增补包 v1.1）

> 适用基线：`Iot-AI-Service v1`（Go，:8106）+ `Iot-Core-Web`（Vue 3）
> 对应原文档：《AI 问答服务 — 功能说明与接入指南》（v1，2026.12）
> 本文定位：**在原服务上增量增加「AI 输出曲线/图表」能力**，不推翻既有 SSE 协议、不改变鉴权模型、不引入新服务。可把本文各节按标注的章节号直接并入原文档。
> 图表库：**Apache ECharts 5.x**（官方默认主题与默认交互，不做视觉定制）

---

## 0. 一句话方案

**让模型"点菜"，不让模型"搬数据"。**

模型只输出一条结构化的图表指令（图表类型、标题、用哪次查询的结果），真正的 X/Y 数据由后端从已落库的时序快照里取，ECharts 配置由前端模板拼装。

这样做的三个直接好处：

1. **不会因为模型输出几万个数据点把 SSE 撑爆**，也不会因为模型手写 ECharts option JSON 拼错一个括号导致整条回答解析失败；
2. **数据与结论同源**：图上的曲线就是模型看到的那份数据，不会出现"文字说 46.2、图上最高 47.8"这种现场最不能接受的情况；
3. **历史会话可回放**：图表指令落库后，三个月后翻回这条会话，曲线照样能画出来。

---

## 1. 现状盘点（改造前必须先对齐的事实）

| 事实 | 对本次改造的影响 |
| --- | --- |
| SSE 已有 9 种事件：`meta/status/reasoning/reset/delta/snapshot/done/error/aborted` | **新增第 10 种 `action`**，语义与既有事件正交，不修改任何已有事件 |
| `ai_message` 表已预留 `citations/actions` 字段 | 图表指令直接落 `actions`，**无需新增列**（若基线库尚未建该列，见 7.1） |
| `ai_tool_trace.result_snapshot` 存的是"喂给模型的聚合摘要" | 摘要里**没有**完整曲线点；需**新增 `series_json` 列**专门存绘图数据，两者分离 |
| Agent 约束：最多 4 轮工具、整轮 120s、单工具 8s | 画图会多一次工具调用，**必须把"绘图工具"排除在轮次计数之外**，否则"查字典 + 查时序 + 画图"就把 4 轮吃满 |
| 工具错误以 `role:"tool"` 回传，不中断对话 | 绘图工具失败也照此处理，模型会自己说"图没画出来" |
| `schema.go` **只读比对**表结构，不符直接 FATAL | 改表必须**同步改 schema 定义并重新 `make build`**，这是最容易踩的坑 |
| 输出守卫会把"套取提示词/密钥"替换为保守回答 | 图表指令走工具通道，**不经过正文文本**，天然绕开守卫误伤 |
| 前端 `useAiStream.ts` 是手工解析 SSE 的状态机 | 增加一个 `onAction` 回调即可，事件解析框架不动 |

---

## 2. 总体设计

### 2.1 为什么用"工具调用"而不是"文本标记"

两种做法都能让模型表达"我要画图"，但代价差别很大：

| 方案 | 做法 | 问题 |
| --- | --- | --- |
| A. 文本标记 | 在回答里输出 `<<ACTION:{...}>>`，后端用正则剥离 | 要改 Prompt 教模型写特殊语法；流式下标记会被切成碎片（`<<ACT` / `ION:{`），必须做跨 chunk 的缓冲匹配；模型偶尔漏写 `>>`，标记就会原样漏给用户；JSON 手写容易少引号 |
| **B. 工具调用（采用）** | 注册第三个工具 `render_chart`，模型正常发起 tool_call | 结构由 JSON Schema 约束，不可能写坏括号；流式聚合逻辑已有；参数可校验；不污染正文 |

本项目模型是 `doubao-seed-2-1` 系列，Function Calling 稳定，**没有任何理由选 A**。

> 例外：若将来切换到不支持 tool_calls 的模型，再退回 A 方案作为兜底，届时在 `guard` 层加标记剥离即可。本文不展开。

### 2.2 三条数据流（必须分清，不能混）

```
① 模型看到的          → 聚合摘要（max/min/avg/超限时长）≈ 300 token
② 图上要画的          → 降采样曲线点（≤ 800 点）≈ 5~20 KB
③ 用户读到的          → 自然语言结论 + 引用 + 图表
```

**三者同源、不同形态、分三条链路走**：

- ① 进 `result_snapshot`，随 `role:"tool"` 消息回给模型；
- ② 进 `series_json`，**永远不进模型上下文**；
- ③ 由前端组装。

这条设计的价值：一个 3 天的分钟级曲线有 4320 个点，塞给模型约 3 万 token（约 0.024 元/次，且模型根本读不了那么多点），而画在图上只需要 800 个点。

### 2.3 端到端时序

```
用户：画出 1#絮凝搅拌器最近 3 天的频率曲线
  │
  ├─ 轮1  tool_call: get_tag_dict {keyword:"1#絮凝搅拌器 频率"}
  │        → {"traceId":1187,"candidates":[...]}
  │
  ├─ 轮2  tool_call: query_ts_data {tag:"/净水站/315/DB1/1#絮凝搅拌器频率反馈",
  │                                  start:..., end:..., agg:"raw", interval:"5m"}
  │        ├─ 后端调采集器拿原始点
  │        ├─ 降采样到 ≤800 点 → 写 ai_tool_trace.series_json
  │        ├─ 生成聚合摘要（max/min/avg/超限）→ 写 result_snapshot
  │        └─ 回给模型：{"traceId":1201,"max":46.2,"min":38.1,"avg":42.37,...}  ← 不含曲线点
  │
  ├─ 轮3  tool_call: render_chart {traceId:1201, chartType:"line",
  │                                 title:"1#絮凝搅拌器频率 · 近3天",
  │                                 yAxisName:"频率 (Hz)", seriesName:"频率反馈"}
  │        ├─ 后端校验 traceId 归属本消息、类型是时序、series_json 存在
  │        ├─ 立即推 SSE: event: action {...}
  │        └─ 回给模型 {"ok":true,"chartId":"c_1"}
  │
  └─ 轮4  模型输出正文（不带 tools，强制总结）
          "近 3 天最高 46.2Hz（12-06 14:32），最低 38.1Hz……"

前端收到 action：GET/POST /ai/tool/series {traceId:1201}
  → 拿到 {x:[...], y:[...], threshold:45, unit:"Hz"}
  → 用模板拼 ECharts option → 渲染
```

> 注意轮次：真正的"数据获取"只有 2 轮，第 3 轮的 `render_chart` 是**表现层工具**，必须不计入 `max_tool_rounds`，否则 4 轮上限会被"查字典 → 查时序 → 画图 → 总结"直接耗光，模型永远走不到总结。**这是本次改造必须同步调整的唯一一处 Agent 参数。**

### 2.4 组件改动清单

| 层 | 文件 | 改动 |
| --- | --- | --- |
| 工具 | `internal/agent/tools/render_chart.go` | **新增**：绘图指令工具 |
| 工具 | `internal/agent/tools/query_ts_data.go` | 增加 `series_json` 落库、返回体带 `traceId` |
| 工具 | `internal/agent/registry.go` | 注册 `render_chart`，标记 `Presentation: true` |
| 循环 | `internal/agent/loop.go` | 轮次计数跳过 `Presentation` 工具；工具返回后推 `action` 事件 |
| 协议 | `internal/handler/sse.go` | 新增 `action` 事件类型与 `EmitAction` |
| 处理器 | `internal/handler/chat.go` | action 事件同步写入 `ai_message.actions` |
| 接口 | `internal/handler/tool.go` | **新增** `POST /ai/tool/series` |
| 存储 | `internal/repo/mysql/trace.go` | 新增 `series_json` 读写 |
| 存储 | `internal/repo/mysql/message.go` | `actions` 字段读写 |
| 模型 | `internal/repo/mysql/schema.go` | **必须**加两处列定义，否则启动 FATAL |
| 配置 | `configs/config.yaml` | `AGENT.max_tool_rounds: 5`（含 1 次表现层工具余量） |
| 前端 | `src/api/ai.ts` | 新增 `getToolSeries()` |
| 前端 | `src/views/ai/composables/useAiStream.ts` | 新增 `onAction` |
| 前端 | `src/views/ai/components/AiChartBlock.vue` | **新增**：ECharts 封装组件 |
| 前端 | `src/views/ai/components/AiMessageBubble.vue` | 渲染 `msg.actions` 中的图表 |
| 前端 | `src/views/ai/types.ts` | `AiAction`、`ChartPayload` 类型 |

---

## 3. 后端改造 · 绘图工具

### 3.1 工具 Schema（给模型的）

```json
{
  "type": "function",
  "function": {
    "name": "render_chart",
    "description": "把已经查到的时序数据以曲线或柱状图展示给用户。只能在成功调用 query_ts_data 之后使用；本工具不查询数据、不修改数据，只决定图怎么画。用户说『画出来』『看曲线』『看趋势』『对比一下』时必须调用。",
    "parameters": {
      "type": "object",
      "properties": {
        "traceId": {
          "type": "integer",
          "description": "要绘制的数据来自哪一次 query_ts_data 调用，取该次调用返回体中的 traceId。省略则默认取本次回答中最近一次成功的时序查询。"
        },
        "chartType": {
          "type": "string",
          "enum": ["line", "bar"],
          "description": "line：连续时间序列曲线（最常用）；bar：离散区间或分类对比柱状图。"
        },
        "title": {
          "type": "string",
          "description": "图表标题，包含点位名与时间范围，例如『1#絮凝搅拌器频率 · 近3天』。不超过 40 字。"
        },
        "seriesName": {
          "type": "string",
          "description": "图例名称，一般是点位简称，例如『频率反馈』。"
        },
        "yAxisName": {
          "type": "string",
          "description": "Y 轴名称与单位，例如『频率 (Hz)』。单位必须来自点位字典，不确定就只写名称。"
        },
        "threshold": {
          "type": "number",
          "description": "可选。用户提到的限值，用于在图上画一条红色阈值参考线，例如 45。"
        },
        "showArea": {
          "type": "boolean",
          "description": "可选。line 类型是否填充曲线下方区域，默认 false。"
        }
      },
      "required": ["chartType", "title"]
    }
  }
}
```

**Schema 设计要点：**

- `traceId` 不是必填——模型有时会在多轮后忘记 ID，此时后端自动兜底到"本条回答中最近一次成功的时序查询"，比让模型瞎编一个 ID 更好；
- `chartType` 只给 `line`/`bar` 两个枚举，**不给 pie**：饼图需要的是"分类占比"数据，而 `query_ts_data` 返回的是时间序列，硬画饼图必然是错的。分类占比场景（如各设备能耗占比）应由后续的 `query_group_stat` 工具配 `pie`，二期再加；
- `threshold` 是可选，且**只用于画线，不参与结论判断**——判断超限的逻辑仍在 `query_ts_data` 的 `overThreshold` 里，避免两套口径打架。

### 3.2 工具实现（Go）

```go
// internal/agent/tools/render_chart.go
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"iot-ai-service/internal/repo/mysql"
)

type RenderChartArgs struct {
	TraceID    int64   `json:"traceId"`
	ChartType  string  `json:"chartType"`
	Title      string  `json:"title"`
	SeriesName string  `json:"seriesName"`
	YAxisName  string  `json:"yAxisName"`
	Threshold  float64 `json:"threshold"`
	ShowArea   bool    `json:"showArea"`
}

type RenderChartTool struct {
	TraceRepo *mysql.TraceRepo
}

// Presentation 标记：不参与 max_tool_rounds 计数
func (t *RenderChartTool) Presentation() bool { return true }

func (t *RenderChartTool) Name() string { return "render_chart" }

func (t *RenderChartTool) Run(ctx context.Context, msgID int64, raw json.RawMessage) (any, error) {
	var a RenderChartArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return map[string]any{"error": "BAD_ARGUMENTS", "message": "绘图参数不是合法 JSON"}, nil
	}

	// 1. 类型白名单
	if a.ChartType != "line" && a.ChartType != "bar" {
		return map[string]any{"error": "BAD_ARGUMENTS", "message": "只支持 line / bar"}, nil
	}

	// 2. 标题裁剪（防止模型写小作文）
	a.Title = truncateRunes(strings.TrimSpace(a.Title), 40)
	if a.Title == "" {
		a.Title = "查询结果"
	}

	// 3. traceId 兜底：未传则取本消息最近一次成功的时序查询
	tr, err := t.TraceRepo.ResolveChartTrace(msgID, a.TraceID)
	if err != nil || tr == nil {
		return map[string]any{
			"error":   "TRACE_NOT_FOUND",
			"message": "没有可绘制的数据，请先调用 query_ts_data 查询时序",
		}, nil
	}

	// 4. 必须有曲线数据，且是时序类型
	if tr.ToolName != "query_ts_data" || len(tr.SeriesJSON) == 0 {
		return map[string]any{
			"error":   "NO_SERIES",
			"message": "该次查询没有可用于绘图的时间序列，请用 agg=raw 并指定 interval 重新查询",
		}, nil
	}

	// 5. 组装 action，交给上层推 SSE 并落库
	action := map[string]any{
		"actionType": "render_chart",
		"chartId":    fmt.Sprintf("c_%d_%d", msgID, time.Now().UnixMilli()),
		"traceId":    tr.ID,
		"chartType":  a.ChartType,
		"title":      a.Title,
		"seriesName": a.SeriesName,
		"yAxisName":  a.YAxisName,
		"threshold":  a.Threshold,
		"showArea":   a.ShowArea,
	}

	return map[string]any{
		"ok":      true,
		"chartId": action["chartId"],
		"_action": action, // 下划线前缀：由 loop 内部消费，不回传给模型
	}, nil
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
```

> `_action` 是内部字段。**回传给模型前必须剥掉**（见 3.4），否则模型会看到一堆前端用的字段，可能被诱导复述。

### 3.3 为什么绘图工具要"不查询数据"

有人会问：干脆让 `render_chart` 自己再查一次数据库不就行了？

不行，两个原因：

1. **数据可能已经变了**。查的时候是 46.2，画的时候变成 46.3，用户会立刻质疑"你刚才说的和图上不一样"。必须以 `query_ts_data` 那一次的快照为准。
2. **权限与时序 API 调用次数**。绘图不该再消耗一次采集服务调用；采集器 AK 只有两个只读主题，调用次数是有限资源。

### 3.4 Agent 循环的三处改动

```go
// internal/agent/loop.go（关键片段）

for round := 0; ; {
    // 只在"真正的数据工具"上累加轮次
    if round >= maxToolRounds {
        tools = nil // 最后一轮强制总结
    }

    resp := callModel(...)

    if len(resp.ToolCalls) == 0 {
        break
    }

    for _, call := range resp.ToolCalls {
        // 追加 assistant 的 tool_calls 消息（原有逻辑，不能漏）
        tool := registry.Get(call.Function.Name)
        result := runToolWithTimeout(call, toolTimeout)

        // ① 表现层工具：抽出 _action，推 SSE，落库 actions
        if tool != nil && tool.Presentation() {
            if act, ok := extractAction(result); ok {
                sse.EmitAction(act)                    // 推前端
                messageRepo.AppendAction(msgID, act)   // 落 ai_message.actions
            }
            deleteInternalFields(result)               // 剥掉 _action
        } else {
            round++                                    // ② 只有数据工具计数
        }

        messages = append(messages, ToolMessage(call.ID, result))
    }
}
```

**三处改动，一处都不能少：**

1. `tool.Presentation()` 为真时 **不 `round++`**；
2. 推完 `action` 事件后**立刻**剥掉 `_action` 再回给模型（否则下一轮模型会复述这些字段）；
3. `AppendAction` 要与消息落库**同一事务或至少同一时刻**，否则 attach 回放时图表会丢。

### 3.5 时序工具的两个小改

`query_ts_data` 需要配合改两处：

```go
// 1) 返回体加 traceId（模型画图时要引用它）
return map[string]any{
	"traceId":   traceID,
	"tag":       tag,
	"unit":      unit,
	"max":       stat.Max,
	"maxAt":     stat.MaxAt,
	"min":       stat.Min,
	"minAt":     stat.MinAt,
	"avg":       stat.Avg,
	"sampleCount": stat.Count,
	"overThreshold": stat.Over, // 传了 threshold 才有
	"quality":   map[string]any{"missingRate": stat.Missing, "valid": stat.Valid},
	// 注意：这里没有 series，曲线点不喂模型
}, nil
```

```go
// 2) 落库时同时写两份
trace.ResultSnapshot = summaryJSON        // 喂模型的那份
trace.SeriesJSON     = seriesJSON         // 画图的那份（降采样后）
trace.PointCount     = len(points)
```

**系列数据格式（`series_json`）：**

```json
{
  "x": ["2026-12-04T00:00:00+08:00", "2026-12-04T00:05:00+08:00", "..."],
  "y": [43.2, 43.5, 44.1, "..."],
  "unit": "Hz",
  "agg": "raw",
  "interval": "5m",
  "range": { "start": "2026-12-04T00:00:00+08:00", "end": "2026-12-06T23:59:59+08:00" },
  "pointCount": 864,
  "downsampled": true,
  "threshold": 45
}
```

**时间一律用带时区的 ISO8601 字符串**，不要用毫秒时间戳。原因：前端 `type:'time'` 轴能直接认 ISO 字符串，而毫秒数需要额外处理；且日志里人能读懂。

### 3.6 降采样策略

| 时间跨度 | 采集粒度 | 目标点数 | 做法 |
| --- | --- | --- | --- |
| ≤ 2 小时 | 原始 | 全部（≤ 720） | 不降采样 |
| 2 小时 ~ 24 小时 | 1 分钟 | ≤ 600 | 5 分钟桶均值 |
| 1 ~ 7 天 | 5 分钟 | ≤ 700 | 15 分钟桶均值 |
| 7 ~ 31 天 | 15 分钟 | ≤ 800 | 1 小时桶均值 |

超过 800 点的曲线，屏幕上根本分辨不出差别，只会让浏览器卡。

**降采样算法用 LTTB（Largest Triangle Three Buckets）** 而不是简单等间隔抽样：等间隔抽样会**丢掉尖峰**——而工业曲线最重要的恰恰是尖峰（超限往往就发生在那一两个点）。LTTB 能保留视觉上的极值形态。

```go
// internal/agent/tools/lttb.go
func LTTB(x []int64, y []float64, threshold int) ([]int64, []float64) {
	n := len(x)
	if threshold >= n || threshold <= 2 {
		return x, y
	}
	sampledX := make([]int64, 0, threshold)
	sampledY := make([]float64, 0, threshold)
	bucketSize := float64(n-2) / float64(threshold-2)

	sampledX = append(sampledX, x[0])
	sampledY = append(sampledY, y[0])
	a := 0

	for i := 0; i < threshold-2; i++ {
		// 下一个桶的平均点（作为三角形第三点）
		avgStart := int(float64(i+1)*bucketSize) + 1
		avgEnd := int(float64(i+2)*bucketSize) + 1
		if avgEnd > n {
			avgEnd = n
		}
		var avgX, avgY float64
		for j := avgStart; j < avgEnd; j++ {
			avgX += float64(x[j])
			avgY += y[j]
		}
		cnt := float64(avgEnd - avgStart)
		if cnt == 0 {
			cnt = 1
		}
		avgX /= cnt
		avgY /= cnt

		// 当前桶里找面积最大的点
		rangeStart := int(float64(i)*bucketSize) + 1
		rangeEnd := int(float64(i+1)*bucketSize) + 1
		if rangeEnd > n-1 {
			rangeEnd = n - 1
		}
		maxArea := -1.0
		nextA := rangeStart
		for j := rangeStart; j < rangeEnd; j++ {
			area := math.Abs(
				(float64(x[a])-avgX)*(y[j]-float64(y[a])) -
					(float64(x[a])-float64(x[j]))*(avgY-float64(y[a])),
			)
			if area > maxArea {
				maxArea = area
				nextA = j
			}
		}
		sampledX = append(sampledX, x[nextA])
		sampledY = append(sampledY, y[nextA])
		a = nextA
	}

	sampledX = append(sampledX, x[n-1])
	sampledY = append(sampledY, y[n-1])
	return sampledX, sampledY
}
```

> 若不想引入算法，退一步用"每桶保留 min/max 两个点"也能保住尖峰，点数约 2×桶数，实现更简单。**但不要用"每 N 个取一个"**。

### 3.7 SSE 新增事件 `action`

事件体：

```
event: action
data: {"actionType":"render_chart","chartId":"c_1024_1765...","traceId":1201,"chartType":"line","title":"1#絮凝搅拌器频率 · 近3天","seriesName":"频率反馈","yAxisName":"频率 (Hz)","threshold":45,"showArea":false}
```

**与既有协议的关系：**

- 位置：在对应 `query_ts_data` 之后、`done` 之前；与 `delta` 可交错出现（模型可能先写一句"图在下面"，再调绘图工具）；
- **不影响状态机**：`action` 不改变 `status`，前端不必为它暂停或切换气泡状态；
- **可重复**：一条回答可以有多张图（比如对比 1#/2# 两台泵），`chartId` 不同；
- **幂等**：同一 `chartId` 重复到达（attach 回放）时前端按 `chartId` 覆盖，不重复插入。

Go 侧：

```go
// internal/handler/sse.go
func (w *SSEWriter) EmitAction(a map[string]any) error {
	b, _ := json.Marshal(a)
	return w.writeEvent("action", b)
}
```

### 3.8 attach 回放的三种情况（容易漏）

| 情况 | action 从哪来 |
| --- | --- |
| 任务在内存中（≤5 分钟） | 任务事件缓冲区里已含 action，按原顺序回放 |
| 任务结束 ≤5 分钟 | 同上（完整回放，最后收到终态） |
| 任务结束 >5 分钟（走 DB 快照） | `snapshot` 事件中**必须带 `actions` 数组**，否则历史会话打开后图全没了 |

因此 `snapshot` 的事件体要扩展为：

```json
{
  "content": "...",
  "reasoning": "...",
  "actions": [ { "actionType": "render_chart", "chartId": "...", "traceId": 1201, "...": "..." } ],
  "tokensIn": 4520,
  "tokensOut": 780,
  "latencyMs": 3200
}
```

> **向后兼容**：`actions` 允许为空数组或缺失，前端按"没有图表"处理。老数据（改造前产生的消息）本来就没有 `actions`，不能因此报错。

### 3.9 新增接口：取绘图数据

```
POST /api/v1.0/ai/tool/series
Content-Type: application/json
F-User-accountToken: <token>

{ "traceId": 1201 }
```

响应：

```json
{
  "Code": 200,
  "Msg": "ok",
  "Data": {
    "traceId": 1201,
    "tag": "/净水站/315/DB1/1#絮凝搅拌器频率反馈",
    "unit": "Hz",
    "agg": "raw",
    "interval": "5m",
    "range": { "start": "2026-12-04T00:00:00+08:00", "end": "2026-12-06T23:59:59+08:00" },
    "pointCount": 864,
    "downsampled": true,
    "threshold": 45,
    "x": ["2026-12-04T00:00:00+08:00", "..."],
    "y": [43.2, "..."],
    "overLimit": [ { "start": "2026-12-06T14:28:40+08:00", "end": "2026-12-06T16:45:40+08:00" } ]
  },
  "Timestamp": "2026-12-07T15:04:05.123+08:00"
}
```

**设计要点：**

| 项 | 说明 |
| --- | --- |
| 为什么用 POST 不用 GET | 与现有 `/ai/**` 全部 POST 的风格一致；`traceId` 不暴露在 URL 里，日志更干净 |
| 鉴权 | 复用 `F-User-accountToken`，转发用户服务判定 `ai:chart`（见 5.2） |
| 越权 | `traceId` 必须能回溯到"本人会话下的消息"；否则一律 **404**，不区分"不存在"与"无权限"（避免探测） |
| 二次校验 | 只允许取 `tool_name = query_ts_data` 且 `series_json` 非空的轨迹；其他返回 404 |
| `overLimit` | 后端按 `threshold` 在服务端算好超限区间，前端直接画 `markArea`，避免前端再算一遍算错 |
| 响应体积 | 800 点约 20~40 KB，gzip 后 < 8 KB；不需要分页 |

Go 侧处理器：

```go
// internal/handler/tool.go
func (h *ToolHandler) Series(c *gin.Context) {
	var req struct {
		TraceID int64 `json:"traceId"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.TraceID <= 0 {
		fail(c, 417, "traceId 不能为空")
		return
	}

	uid := auth.UserID(c) // 鉴权中间件已写入

	tr, err := h.traceRepo.GetOwnedSeries(uid, req.TraceID)
	if err != nil || tr == nil {
		fail(c, 404, "记录不存在")
		return
	}

	var s SeriesData
	if err := json.Unmarshal(tr.SeriesJSON, &s); err != nil {
		fail(c, 404, "该记录没有可绘制的数据")
		return
	}

	// 服务端算超限区间（前端只负责画）
	if s.Threshold > 0 {
		s.OverLimit = calcOverRanges(s.X, s.Y, s.Threshold)
	}

	ok(c, s)
}
```

> `GetOwnedSeries` 的 SQL 必须带 `JOIN ai_message m ON m.id = t.message_id JOIN ai_conversation c ON c.id = m.conversation_id WHERE c.user_id = ?`。**只按 traceId 查、不校验 user_id，是这类接口最常见的越权漏洞。**

### 3.10 输出守卫的联动

现有守卫章节（`8.7`）需要补一条：

> **图表动作不进正文**。若模型在 `delta` 正文里写出了形如 `render_chart`、`"chartType"`、`traceId` 的字段串，说明它没有走工具而是试图"用文字描述 JSON"，守卫应将其替换为「（图表指令格式异常，请重新提问以生成图表）」并记一条 warn 日志。正常情况下正文里不该出现这些字样。

这条规则成本极低，但能防住一类很难查的问题：模型偶发"学舌"，把工具参数写进回答里。

---

## 4. 后端改造 · 提示词（Prompt）

在原 System Prompt 末尾追加一段。**不要重写整个 Prompt**，只追加，减少对既有行为的扰动。

```text
# 图表输出规则

1. 用户明确要求"画出来 / 看曲线 / 看趋势 / 对比一下 / 生成图表"时，必须在成功调用
   query_ts_data 之后，再调用 render_chart，不要用文字描述"你可以去平台查看曲线"。

2. render_chart 的 traceId 必须取最近一次 query_ts_data 返回体里的 traceId；
   不记得就省略该参数，系统会自动关联最近一次查询结果，禁止编造数字。

3. 图表类型选择：
   - 连续时间上的变化（近几小时、近几天）→ line；
   - 离散区间或分类对比（每天一个值、不同设备对比）→ bar；
   - 没有时间序列数据时不要调用 render_chart。

4. title 必须包含"点位简称 + 时间范围"，例如"1#絮凝搅拌器频率 · 近3天"，不超过 40 字。
   yAxisName 必须带单位，单位只能来自点位字典或查询结果，不确定就只写名称。

5. 用户提到限值（如"超过 45 了吗"）时，把该数值填入 threshold，图上会画一条参考线。

6. 无论是否画图，正文都必须给出结论（最大值、最小值、是否超限、建议）。
   不要只画图不解释，也不要在正文里粘贴数据点、不要输出 JSON。

7. 一条回答最多三张图；同一张图不要重复调用 render_chart。
```

**为什么第 6 条要写死"必须给结论"**：实测中最容易出现的退化是——一旦有了图表，模型就开始偷懒，只写"如上图所示"。值班员看的是数字，不是一眼扫过就忘的曲线。

---


## 5. 数据库与配置改造

### 5.1 表结构变更（DDL）

本次只动两张表，**不新建表**。

#### 5.1.1 `ai_tool_trace` 增加绘图数据列

```sql
-- 绘图数据（降采样后的点，永不进模型上下文）
ALTER TABLE ai_tool_trace
  ADD COLUMN series_json   MEDIUMTEXT NULL COMMENT '降采样曲线数据 JSON（仅图表用）' AFTER result_snapshot,
  ADD COLUMN point_count   INT NOT NULL DEFAULT 0 COMMENT 'series_json 中的点数' AFTER series_json;
```

字段说明：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `result_snapshot` | MEDIUMTEXT（既有） | **喂模型的聚合摘要**，约 300 token |
| `series_json` | MEDIUMTEXT（新增） | **画图用的曲线点**，≤800 点，约 5~40 KB |
| `point_count` | INT（新增） | 便于统计与排查"为什么图是空的" |

> 为什么不把曲线塞进 `result_snapshot`：一列两用会让"发给模型的上下文"随数据量膨胀，且回放历史时会话列表查询会拖慢（`result_snapshot` 在多处被 SELECT）。

#### 5.1.2 `ai_message` 的 `actions` 列

基线版已预留该字段。若存量库没有，执行：

```sql
ALTER TABLE ai_message
  ADD COLUMN actions JSON NULL COMMENT '回答中的结构化动作（图表等）' AFTER citations;
```

`actions` 存的是**动作数组**，与 SSE `action` 事件体同构：

```json
[
  {
    "actionType": "render_chart",
    "chartId": "c_1024_1765084800123",
    "traceId": 1201,
    "chartType": "line",
    "title": "1#絮凝搅拌器频率 · 近3天",
    "seriesName": "频率反馈",
    "yAxisName": "频率 (Hz)",
    "threshold": 45,
    "showArea": false
  }
]
```

**规范：**

- 每条 assistant 消息的 `actions` 是**整体覆盖写入**，不做"追加合并"（避免并发写乱序）；
- 空数组写 `[]` 而不是 `NULL`，前端少一层判空；
- 单条消息 `actions` 上限 **3 条**（与 Prompt 约束一致），超出的丢弃并记 warn。

#### 5.1.3 索引

本次**不需要**新增索引。理由：`series` 接口按主键 `traceId` 定位，`actions` 随消息行一起读，没有新的查询维度。

> 如果后续要做"图表打开率统计"，再考虑对 `actions` 建虚拟列 + 索引，届时再说。

### 5.2 权限种子

新增一个权限码，用于保护 `/ai/tool/series`：

| 权限码 | RBAC 主题 | 覆盖 |
| --- | --- | --- |
| `ai:chart` | `/ai/tool/series` | 取绘图数据 |

```sql
-- Iot-User-Service/deploy/migrate_ai_chart_perm.sql
INSERT INTO sys_permission (id, name, code, type, parent_id, sort, status)
VALUES (79, 'AI-取图表数据', 'ai:chart', 2, 0, 79, 1)
ON DUPLICATE KEY UPDATE code = VALUES(code), name = VALUES(name);

INSERT INTO sys_permission_api (permission_id, method, path)
VALUES (79, 'POST', '/ai/tool/series')
ON DUPLICATE KEY UPDATE path = VALUES(path);
```

> 权限判定有 Redis 缓存（TTL 30m），改完种子**最多等 30 分钟**生效，测试时可用 `FLUSHDB` 或重启用户服务。
> 超管自动获得全部启用权限，所以联调阶段用超管账号不会遇到 403——**必须另外用一个普通角色账号验一次 403**，否则上线才发现漏配。

### 5.3 `schema.go` 必须同步（否则起不来）

原文档 3.1 节明确：`internal/repo/mysql/schema.go` **只读比对**表结构，不符直接 FATAL 退出。改完 DDL 后必须同步这里的列定义：

```go
// internal/repo/mysql/schema.go
var ToolTraceColumns = []Column{
	{Name: "id", Type: "bigint"},
	{Name: "message_id", Type: "bigint"},
	{Name: "round", Type: "int"},
	{Name: "tool_name", Type: "varchar"},
	{Name: "args_json", Type: "mediumtext"},
	{Name: "result_snapshot", Type: "mediumtext"},
	{Name: "series_json", Type: "mediumtext"},   // 新增
	{Name: "point_count", Type: "int"},          // 新增
	{Name: "latency_ms", Type: "int"},
	{Name: "created_at", Type: "datetime"},
}

var MessageColumns = []Column{
	// ...既有...
	{Name: "actions", Type: "json"},             // 确认存在
}
```

**上线顺序（严格按此，不能颠倒）：**

1. 停 AI 服务（`./stop.sh`）；
2. 执行 DDL（5.1）；
3. 改 `schema.go`；
4. `make build`（改结构必须重编译，二进制里带的是旧 schema 定义）；
5. `./run.sh`；
6. 看日志确认没有 `schema mismatch` 字样。

> 顺序颠倒的典型后果：先跑二进制再改表 → 服务能起来（比对的是旧定义，表里多了列不影响），但代码读不到新列，`series_json` 永远是空。这种"能启动但功能不生效"最难查。

### 5.4 配置调整

```yaml
AGENT:
  max_tool_rounds: 5        # 原 4 → 5，给"查字典 + 查时序 + 绘图 + 总结"留余量
  total_timeout: 120s       # 不变
  tool_timeout: 8s          # 不变（render_chart 是纯内存操作，1ms 级）
  presentation_tools:       # 新增：不计入轮次的表现层工具
    - render_chart

CHART:                      # 新增段
  enabled: true
  max_points: 800           # 单图最大点数，超出走 LTTB
  max_per_message: 3        # 单条回答最多图表数
  default_agg: raw
  lttb: true                # false 则退化为 min/max 双点抽样
```

> `presentation_tools` 用配置而不是硬编码 `if tool=="render_chart"`：二期加 `jump_scene`（跳转组态画面）、`open_video`（打开摄像头）时不用再改循环。

### 5.5 灰度开关

`CHART.enabled: false` 时：

- 不注册 `render_chart` 工具（模型根本看不到它）；
- `/ai/tool/series` 返回 403 `CHART_DISABLED`；
- 前端 `actions` 为空，行为与改造前完全一致。

这样出问题时可以**只改配置重启**回退，不用回滚二进制。

---

## 6. 前端改造 · ECharts 接入（Vue 3）

### 6.1 依赖与体积

```bash
npm install echarts
```

ECharts 全量包约 **1.0 MB（gzip 后 340 KB）**，对一个已经跑了 three.js 的平台不算致命，但没必要。

**按需引入**（本项目采用）：

```ts
// src/views/ai/components/echarts.ts
import * as echarts from 'echarts/core'
import { LineChart, BarChart } from 'echarts/charts'
import {
  TitleComponent, TooltipComponent, GridComponent,
  LegendComponent, DataZoomComponent, MarkLineComponent,
  MarkAreaComponent, ToolboxComponent
} from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'

echarts.use([
  LineChart, BarChart,
  TitleComponent, TooltipComponent, GridComponent,
  LegendComponent, DataZoomComponent, MarkLineComponent,
  MarkAreaComponent, ToolboxComponent,
  CanvasRenderer
])

export default echarts
export type { EChartsOption } from 'echarts'
```

体积：约 **280 KB（gzip 92 KB）**。而且这块代码应当做**路由级懒加载**，只有用户真的打开了带图表的回答才下载：

```ts
// AiChartBlock.vue 内
const echarts = (await import('./echarts')).default
```

### 6.2 协议层

```ts
// src/api/ai.ts（新增）
export interface ToolSeriesResp {
  traceId: number
  tag: string
  unit: string
  agg: string
  interval: string
  range: { start: string; end: string }
  pointCount: number
  downsampled: boolean
  threshold: number
  x: string[]
  y: number[]
  overLimit: Array<{ start: string; end: string }>
}

export function getToolSeries(traceId: number) {
  return http.post<ToolSeriesResp>('/api/v1.0/ai/tool/series', { traceId })
}
```

### 6.3 状态机：新增 `onAction`

`useAiStream.ts` 的解析循环里加一个分支即可，**不动既有 9 种事件的处理**：

```ts
// 事件分发处
switch (eventName) {
  // ...既有 meta/status/reasoning/reset/delta/snapshot/done/error/aborted
  case 'action': {
    const a = JSON.parse(data) as AiAction
    if (a.actionType === 'render_chart') {
      const list = msg.actions ?? (msg.actions = [])
      const i = list.findIndex(x => x.chartId === a.chartId)
      if (i >= 0) list[i] = a          // 幂等：同 chartId 覆盖，防 attach 重复
      else list.push(a)
    }
    break
  }
}
```

`snapshot` 事件处理也要补一行：

```ts
onSnapshot: s => {
  content = s.content
  reasoning = s.reasoning
  msg.actions = s.actions ?? []       // 历史会话从这里恢复图表
  // ...
}
```

### 6.4 类型定义

```ts
// src/views/ai/types.ts
export interface AiAction {
  actionType: 'render_chart' | 'jump_scene' | 'open_video'  // 后两个预留
  chartId: string
  traceId?: number
  chartType?: 'line' | 'bar'
  title?: string
  seriesName?: string
  yAxisName?: string
  threshold?: number
  showArea?: boolean
}
```

`actionType` 用联合类型的好处：二期加"跳转画面"时，TS 会在所有 switch 处报"未处理的分支"，不会漏改。

### 6.5 图表组件 `AiChartBlock.vue`

```vue
<template>
  <div class="ai-chart-block">
    <div class="ai-chart-head">
      <span class="ai-chart-title">{{ action.title }}</span>
      <span v-if="meta" class="ai-chart-sub">
        {{ meta.tag.split('/').pop() }} · {{ pointLabel }}
      </span>
    </div>

    <div v-if="state === 'loading'" class="ai-chart-skeleton">图表加载中…</div>
    <div v-else-if="state === 'empty'" class="ai-chart-empty">
      该时间段没有可绘制的数据
    </div>
    <div v-else-if="state === 'error'" class="ai-chart-empty">
      图表加载失败 <a @click="load">重试</a>
    </div>
    <div v-show="state === 'ready'" ref="chartEl" class="ai-chart-canvas" />
  </div>
</template>

<script setup lang="ts">
import { ref, shallowRef, onMounted, onBeforeUnmount, watch, nextTick } from 'vue'
import { getToolSeries, type ToolSeriesResp } from '@/api/ai'
import type { AiAction } from '../types'

const props = defineProps<{ action: AiAction; active?: boolean }>()

const chartEl = ref<HTMLDivElement>()
const chart = shallowRef<any>()   // 必须 shallowRef：ECharts 实例不要被 Vue 深度代理
const state = ref<'loading' | 'ready' | 'empty' | 'error'>('loading')
const meta = ref<ToolSeriesResp | null>(null)
const pointLabel = ref('')
let ro: ResizeObserver | null = null

async function load() {
  if (!props.action.traceId) { state.value = 'empty'; return }
  state.value = 'loading'
  try {
    const data = await getToolSeries(props.action.traceId)
    if (!data.x?.length) { state.value = 'empty'; return }
    meta.value = data
    pointLabel.value = `${data.pointCount} 点${data.downsampled ? '（已降采样）' : ''}`
    state.value = 'ready'
    await nextTick()
    render(data)
  } catch {
    state.value = 'error'
  }
}

async function render(data: ToolSeriesResp) {
  const echarts = (await import('./echarts')).default
  if (!chartEl.value) return
  if (!chart.value) {
    chart.value = echarts.init(chartEl.value, null, { renderer: 'canvas' })
  }
  chart.value.setOption(buildOption(data, props.action), true)
}

function buildOption(data: ToolSeriesResp, a: AiAction) {
  const isBar = a.chartType === 'bar'
  const showArea = !!a.showArea && !isBar

  // 阈值参考线
  const markLine = data.threshold > 0 ? {
    silent: true,
    symbol: 'none',
    lineStyle: { color: '#e74c3c', type: 'dashed', width: 1 },
    label: {
      formatter: `限值 ${data.threshold}${data.unit ? ' ' + data.unit : ''}`,
      position: 'insideEndTop',
      color: '#e74c3c',
      fontSize: 11
    },
    data: [{ yAxis: data.threshold }]
  } : undefined

  // 超限区间底纹（后端已算好区间）
  const markArea = data.overLimit?.length ? {
    silent: true,
    itemStyle: { color: 'rgba(231,76,60,0.08)' },
    data: data.overLimit.map(r => [{ xAxis: r.start }, { xAxis: r.end }])
  } : undefined

  return {
    // 默认主题即可，只做少量必要调整
    animation: data.pointCount <= 400,          // 点多了关动画，否则肉眼可见卡顿
    grid: { left: 12, right: 20, top: 28, bottom: 44, containLabel: true },
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: isBar ? 'shadow' : 'line' },
      valueFormatter: (v: number) =>
        v == null ? '-' : `${Number(v).toFixed(2)}${data.unit ? ' ' + data.unit : ''}`
    },
    legend: a.seriesName ? { top: 0, right: 8, itemWidth: 14, itemHeight: 8 } : undefined,
    xAxis: {
      type: 'time',
      boundaryGap: isBar,
      axisLine: { lineStyle: { color: '#4a5160' } },
      axisLabel: { color: '#98a2b3', hideOverlap: true, fontSize: 11 },
      splitLine: { show: false }
    },
    yAxis: {
      type: 'value',
      name: a.yAxisName || data.unit || '',
      nameTextStyle: { color: '#98a2b3', fontSize: 11, padding: [0, 0, 0, 0] },
      scale: true,                               // 不强制从 0 开始，波动更清晰
      axisLabel: { color: '#98a2b3', fontSize: 11 },
      splitLine: { lineStyle: { color: 'rgba(255,255,255,0.06)' } }
    },
    dataZoom: data.pointCount > 200
      ? [{ type: 'inside' }, { type: 'slider', height: 14, bottom: 6 }]
      : undefined,
    series: [{
      name: a.seriesName || data.tag,
      type: isBar ? 'bar' : 'line',
      showSymbol: false,
      symbol: 'circle',
      symbolSize: 4,
      smooth: false,                             // 工业曲线不平滑，平滑会掩盖突变
      sampling: isBar ? undefined : 'lttb',      // 前端再兜一层
      lineStyle: isBar ? undefined : { width: 1.5 },
      areaStyle: showArea ? { opacity: 0.12 } : undefined,
      barMaxWidth: 18,
      markLine,
      markArea,
      data: data.x.map((t, i) => [t, data.y[i]])
    }]
  }
}

function resize() { chart.value?.resize() }

onMounted(() => {
  load()
  ro = new ResizeObserver(() => resize())
  if (chartEl.value) ro.observe(chartEl.value)
})

onBeforeUnmount(() => {
  ro?.disconnect()
  ro = null
  chart.value?.dispose()     // 必须 dispose，否则切换会话会泄漏 canvas 与定时器
  chart.value = null
})

// 主题切换（跟随平台深/浅色）
watch(() => props.active, v => { if (v) nextTick(resize) })
</script>
```

**几个不能省的细节：**

| 细节 | 为什么 |
| --- | --- |
| `shallowRef` 存实例 | Vue 的 `ref` 会深度遍历对象做 Proxy，ECharts 实例内部有大量循环引用，代理后会出现"图表渲染一半卡死/事件错乱" |
| `onBeforeUnmount` 里 `dispose()` | 不 dispose 只 `null`，canvas 与 requestAnimationFrame 仍在跑。切十个会话后内存涨 200 MB 是常见事故 |
| `ResizeObserver` 而非 `window.resize` | 侧边抽屉展开/收起、分栏拖动都不会触发 window resize，图会一直保持旧尺寸 |
| `setOption(option, true)` 第二个参数 `true` | notMerge 模式。切换图表类型（line→bar）时不清理旧 series 会叠加出双线 |
| `scale: true` | 频率在 43~46 之间波动，从 0 开始画就是一条直线，看不出任何信息 |
| `smooth: false` | 平滑曲线会抹掉真实的尖峰和振荡，工业场景里这是失真，不是美化 |
| `animation: pointCount <= 400` | 800 点开动画，低配工控机拖窗口会明显掉帧 |

### 6.6 气泡中挂载图表

```vue
<!-- AiMessageBubble.vue -->
<div class="bubble-body">
  <div class="bubble-text" v-html="renderMarkdown(msg.content)" />

  <template v-if="msg.actions?.length">
    <AiChartBlock
      v-for="a in msg.actions"
      :key="a.chartId"
      :action="a"
      :active="isActive"
    />
  </template>

  <details v-if="msg.reasoning" class="bubble-reasoning">
    <summary>深度思考</summary>
    <div class="reasoning-text">{{ msg.reasoning }}</div>
  </details>
</div>
```

**布局顺序**：正文 → 图表 → 思考折叠 → 反馈按钮。

理由：值班员先看结论，再看图验证，思考过程是给排查用，放最后。

### 6.7 与"后台生成 / 切回续看"的配合

这块最容易出问题，三个场景必须都对：

| 场景 | 期望行为 |
| --- | --- |
| 生成过程中图表出现，用户立刻切走 | 订阅断开，后台继续；切回时 `attach` 回放已产生的 `action`，前端按 `chartId` 去重，**不重复插两张图** |
| 切回时会话已结束 >5 分钟 | 走 `snapshot`，`actions` 从 DB 恢复；此时 `traceId` 仍在，图表接口能取到数据 |
| 图表加载中用户又发了一条新问题 | 旧图表的异步请求返回时要判断组件是否已卸载（`chart.value` 为空则直接 return），**不能往已销毁实例 setOption** |

第三种情况的防护：

```ts
async function render(data) {
  const echarts = (await import('./echarts')).default
  if (!chartEl.value) return      // 组件已卸载，直接放弃，不要建实例
  // ...
}
```

异步 `import()` 是有耗时的，几百毫秒内组件完全可能已经销毁。**没有这一行，控制台会持续出现 `Cannot read properties of null`。**

### 6.8 样式

```css
.ai-chart-block {
  margin: 12px 0;
  border: 1px solid var(--border-color, rgba(255,255,255,.08));
  border-radius: 8px;
  background: var(--panel-bg, rgba(255,255,255,.02));
  overflow: hidden;
}
.ai-chart-head {
  display: flex; align-items: baseline; gap: 8px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--border-color, rgba(255,255,255,.06));
}
.ai-chart-title { font-size: 13px; font-weight: 600; }
.ai-chart-sub   { font-size: 11px; opacity: .55; }
.ai-chart-canvas { height: 260px; width: 100%; }
.ai-chart-skeleton,
.ai-chart-empty {
  height: 120px; display: flex; align-items: center; justify-content: center;
  font-size: 12px; opacity: .5;
}
```

**高度固定 260px**，不要用 `height: auto`——ECharts 在高度为 0 的容器里初始化会得到 0×0 canvas，之后即使容器变大也不会自己重算（除非 resize）。

### 6.9 组态抽屉里的复用

平台在组态页面有一个 AI 抽屉（引用原文档 2 章架构图：`/ai 页面、组态抽屉`）。抽屉宽度通常只有 380~420px，图表要另外处理：

```vue
<AiChartBlock :action="a" class="is-compact" />
```

```css
.ai-chart-block.is-compact .ai-chart-canvas { height: 180px; }
.ai-chart-block.is-compact .ai-chart-head { padding: 6px 10px; }
```

并且抽屉里**默认关闭 dataZoom slider**（横向空间不够，滑块会把绘图区压得很扁），只保留 `inside` 滚轮缩放：

```ts
dataZoom: data.pointCount > 200
  ? (compact ? [{ type: 'inside' }] : [{ type: 'inside' }, { type: 'slider', height: 14, bottom: 6 }])
  : undefined
```

### 6.10 导出与全屏（可选但很实用）

值班员经常要把曲线截图发到班组群。加两个按钮成本很低：

```ts
// 导出 PNG
function exportPng() {
  const url = chart.value?.getDataURL({
    type: 'png', pixelRatio: 2, backgroundColor: '#0f1319'
  })
  const a = document.createElement('a')
  a.href = url
  a.download = `${props.action.title || 'chart'}.png`
  a.click()
}
```

> `pixelRatio: 2` 让导出的图在手机上不发虚；`backgroundColor` 必须显式给，否则深色主题导出的是透明底，贴到白底文档里看不见线。

全屏用一个 `position: fixed` 的容器 + `resize()` 即可，不需要引入 `screenfull`。

---


## 7. 图表语义规则（模型侧与前端侧的一致性）

模型说"画曲线"，前端不能猜。**图表长什么样，必须由 `action` 字段唯一决定**。下表是唯一口径，模型、后端、前端三方都按它执行。

| 用户问法 | 模型决策 | 前端表现 |
| --- | --- | --- |
| "最近几小时的频率" | `line`，`showArea:false` | 折线，无填充，X 轴时间刻度 |
| "这三天的趋势" | `line`，`showArea:true` | 折线 + 淡色面积，趋势更直观 |
| "每天的平均值对比" | `bar` | 柱状图，`boundaryGap:true` |
| "有没有超过 45" | `line` + `threshold:45` | 红色虚线 + 超限区间淡红底纹 |
| "1# 和 2# 对比" | 两次 `render_chart`（各一张） | 两张独立图，标题分别标明设备 |
| "各设备用电占比" | **不画**（无分类统计工具） | 正文给数字，说明"当前不支持占比图" |
| "画个饼图" | **不画饼图**，改用 `bar` 对比 | 柱状图 + 正文解释"时序数据用柱状对比更准确" |

**为什么坚决不做饼图（本期）**：饼图要求"各部分之和等于整体"，而 `query_ts_data` 返回的是某点位的时间序列，对时间求和没有任何业务含义。硬画出来是错误信息，比不画更糟。等二期有了 `query_group_stat`（按设备/区域聚合）再开 `pie`，在 `chartType` 枚举里加一个值即可，前端模板加一个分支。

**多曲线（同一张图多条线）本期也不做**：`series_json` 是单点位结构。多线需要 `query_ts_data` 支持 `tags:[]` 批量并返回 `seriesList`，牵动采集服务批量接口。若要，属二期，另行设计。当前"对比两台设备"用两张图并排，业务上完全够用，且每张图有自己的 Y 轴刻度，比挤在一张图上更清楚。

---

## 8. 数据质量与边界处理

### 8.1 断点（缺数）怎么画

工业时序必然有缺数（采集器重启、网络中断、点位离线）。

**做法：`y` 数组里对应位置放 `null`，不要补 0，不要前值填充。**

ECharts 的 `line` 系列遇到 `null` 会**自动断线**，这是正确表达——曲线断开的地方就是数据缺失的地方。补 0 会在图上砸出一个深坑，值班员会误判"设备瞬间掉到 0"。

```ts
data: data.x.map((t, i) => [t, data.y[i] ?? null])
```

后端在 `series_json` 里也要保留 `null`，并在摘要里给 `missingRate`。模型据此可以主动说明"该时段有 12% 的数据缺失"。

### 8.2 点位无效

沿用全平台统一口径（原文档工具错误处理）：

- TAG 不存在 → `TAG_NOT_FOUND`，不画图；
- `Msg !== "ok"` → 该点视为无效；
- `Value` 为空 → 视为缺失；
- `Time` 超时（`staleTimeoutMs = 10000`）→ 近期数据视为无效。

**若整段全部无效**：`series_json` 不写，`series` 接口返回 404 "该记录没有可绘制的数据"，前端显示"该时间段没有可绘制的数据"。绝不能画一张全是断点的空图——用户会以为系统坏了。

### 8.3 时间范围过大

用户说"画一年的曲线"：

- 一年分钟级 = 52.5 万点，即使降采样到 800 点，**采集服务查询会超时**（工具超时 8s）；
- 后端应在 `query_ts_data` 入口限制：**单次查询跨度 ≤ 31 天**，超出直接返回工具错误 `RANGE_TOO_LARGE`，由模型向用户解释"时间范围过大，请缩小到 31 天以内"。
- 同时建议把年度趋势引导到"按月聚合"（`interval=1d` 或 `1M`），31 天限制对聚合粒度可放宽到 366 天。

### 8.4 单点数据

只有 1 个点画不出曲线。此时：

- `line` 类型强制 `showSymbol: true`，让那一个点显示为圆点，否则图上什么都没有；
- 前端判断 `pointCount === 1` 时给一句提示"仅 1 个数据点"。

```ts
showSymbol: data.pointCount <= 2 ? true : false
```

### 8.5 数值范围异常

若 `y` 中出现明显异常值（如 `1e9`、负频率），图会被压成一条贴底的线。处理：

- **不自动剔除**（自动化系统没有权力判断哪个是真故障哪个是脏数据）；
- `yAxis.scale: true` 让它自适应，异常值会顶到顶部，用户能一眼看出来；
- 正文由模型说明"存在异常值 1.2e9，疑似采集异常，建议核查"。

这是工业场景的底线：**可以不好看，不能悄悄改数**。

---

## 9. 性能与稳定性

### 9.1 后端

| 关注点 | 措施 |
| --- | --- |
| 大 JSON 落库 | `series_json` 上限 800 点约 40 KB；`MEDIUMTEXT` 足够，不会触发行溢出 |
| 序列化开销 | 只在 `query_ts_data` 里序列化一次，`series` 接口直接透传字符串（不再 unmarshal→marshal 一轮），只在需要算 `overLimit` 时才解析 |
| 内存 | 任务中心会缓存事件 5 分钟，一条 40 KB 的 `action` 事件 ×N 条会话，量级可接受；但**事件里不要放 `x/y` 数组**（只放 `traceId`），这是关键 |
| 并发 | 绘图是纯内存操作，不加锁；`series` 接口是只读查询，走连接池 |

> **最容易犯的错：把曲线点塞进 SSE 事件体。** 一条 40 KB 的 SSE 事件在弱网下会卡住整个流，而且 attach 回放时要把这 40 KB 再发一遍。事件里只放 `traceId`，前端按需拉。

### 9.2 前端

| 关注点 | 措施 |
| --- | --- |
| 首屏 | ECharts 动态 `import()`，不进主包 |
| 多图并存 | 一个会话最多 3 张图；每条消息独立实例，切会话时随组件卸载 dispose |
| 长列表 | 消息虚拟滚动（若已有）对图表组件要做特殊处理——**虚拟滚动会卸载不可见项，导致切回来图没了**。若列表用了虚拟滚动，需给 `AiChartBlock` 加 `keep-alive` 或缓存 `getDataURL` 缩略图 |
| 低配机器 | `devicePixelRatio` 限制在 2 以内，避免 4K 屏上 canvas 过大 |

```ts
echarts.init(el, null, { renderer: 'canvas', devicePixelRatio: Math.min(window.devicePixelRatio, 2) })
```

### 9.3 内存泄漏自检

打开一个含 5 张图的会话，来回切换 20 次，观察 Chrome 任务管理器内存：

- 正常：稳定在某个值附近波动（±20 MB）；
- 异常：持续上涨（每次 +10 MB 以上）→ 说明某处没 dispose。

排查顺序：`AiChartBlock` 的 `onBeforeUnmount` 是否执行（加日志）→ `ResizeObserver` 是否 disconnect → 是否有 `setInterval` 未清（dataZoom 内部定时器在 dispose 时才会清）。

---

## 10. 排错（增补到原文档第 9 章）

| 现象 | 定位 |
| --- | --- |
| 回答里说了"图在下面"，但没有图 | ① 查 SSE 是否收到 `action` 事件（DevTools → Network → EventStream）；② 没收到 → 模型没调 `render_chart`，查 `ai_tool_trace` 有无该 `tool_name`，无则看 Prompt 是否生效、`CHART.enabled` 是否为 true；③ 收到了但没渲染 → `actionType` 拼写不对或前端 switch 未处理 |
| 图出现但一直"加载中" | `/ai/tool/series` 报错。查 Network：404 = traceId 越权或 `series_json` 为空；403 = 角色没勾 `ai:chart`；500 = JSON 解析失败 |
| 图是空白的（有框没线） | `x/y` 长度为 0 或全 `null`。查 `ai_tool_trace.point_count`；为 0 说明降采样阶段把数据丢了（检查 `agg`/`interval` 参数） |
| 曲线只有一段，右边全空 | 时间轴被 `null` 撑开。确认 `x` 与 `y` 等长；不等长时 ECharts 会按短的截断 |
| 切回历史会话图全没了 | `snapshot` 事件未带 `actions`。查 `ai_message.actions` 列是否真的写入了（`SELECT id, actions FROM ai_message WHERE id=...`） |
| 图表重复出现两份 | `chartId` 生成时用了随机数而非稳定值，导致 attach 回放时去重失败。`chartId` 必须由 `msgID + 时间戳` 在**生成时确定一次**并落库 |
| 内存持续上涨 | 未 `dispose()`，见 9.3 |
| 服务启动即 FATAL `schema mismatch` | `schema.go` 未同步，或未 `make build`，见 5.3 |
| 模型一直画不出图，只反复查数据 | `max_tool_rounds` 仍是 4，轮到画图时已被强制总结。改配置为 5 并重启 |
| 图表文字与结论数字不一致 | `render_chart` 自己查了数据，而不是用 `query_ts_data` 的快照。回看 3.3，绘图工具必须只读 `series_json` |
| 深色主题下坐标轴看不见 | ECharts 默认主题是浅色，需按 6.5 的 `axisLabel.color` 显式给色，或注册深色主题后 `init(el, 'dark')` |

---

## 11. 验收清单

按顺序逐条过，每条都能"看得见"才算过。

### 11.1 后端

- [ ] `make build` 通过，`./run.sh` 启动无 `schema mismatch`
- [ ] `ai_tool_trace` 表存在 `series_json`、`point_count` 两列
- [ ] `ai_message` 表存在 `actions` 列
- [ ] 问"画出 1#絮凝搅拌器最近 3 天的频率曲线"，SSE 流中出现 `event: action`
- [ ] 该 `action` 事件的 `traceId` 与同一条回答里 `query_ts_data` 的 `traceId` 一致
- [ ] `ai_message.actions` 落库内容与 SSE 事件体一致
- [ ] `POST /ai/tool/series` 用本人账号返回 200 且 `x.length === y.length > 0`
- [ ] 用**另一个账号**的 token 请求同一 `traceId` → **404**（不是 403，避免探测）
- [ ] 普通角色账号未勾 `ai:chart` → 403
- [ ] `CHART.enabled: false` 重启后，模型不再调 `render_chart`，`/ai/tool/series` 返回 403 `CHART_DISABLED`
- [ ] 一条回答要求画两张图（对比 1#/2#），`actions` 长度为 2，`chartId` 不同

### 11.2 前端

- [ ] 图表在正文之后、思考折叠之前渲染
- [ ] 曲线 X 轴是时间刻度（不是序号），Y 轴有单位
- [ ] 传了 `threshold` 时有红色虚线，且超限区间有淡红底纹
- [ ] 点数 > 200 时出现 dataZoom 滑块，拖动流畅
- [ ] 抽屉（窄屏）下图表高度 180px，无横向溢出
- [ ] 导出 PNG 背景不透明、线条清晰
- [ ] 切换会话再切回，图表仍在且**只有一张**
- [ ] 关闭页面重开，历史会话的图表仍能加载（走 DB 快照）
- [ ] 图表加载中立刻切走，控制台无 `Cannot read properties of null`
- [ ] 来回切换含图会话 20 次，内存无明显上涨
- [ ] 深色/浅色主题切换后坐标轴文字清晰可读

### 11.3 业务口径

- [ ] 图上的最大值、最小值与正文描述**完全一致**（这是最重要的一条）
- [ ] 断点处曲线断开，没有补 0
- [ ] 全无数据的时段显示"该时间段没有可绘制的数据"，不是空白图
- [ ] 问"画一年的曲线"，模型回复"时间范围过大"而不是转圈超时

---

## 12. 实施步骤（建议按此顺序，两天可完成）

### 第一天：后端打通

1. 停服务 → 执行 DDL（5.1）→ 改 `schema.go` → `make build` → 启动（5.3）
2. 改 `query_ts_data`：加 `traceId` 到返回体、写 `series_json`（3.5）
3. 新增 `render_chart.go` + `lttb.go`（3.2 / 3.6），在 registry 注册并打 `Presentation` 标记
4. 改 `loop.go` 轮次计数 + 推 `action`（3.4）
5. 改 `sse.go` 加 `EmitAction`；改 `chat.go` 落 `actions`；扩展 `snapshot` 带 `actions`（3.7 / 3.8）
6. 新增 `/ai/tool/series`（3.9）+ 权限种子（5.2）
7. 改配置（5.4）+ Prompt（4）
8. **用 curl 手工验一遍 SSE**，确认 `action` 出现在流里、`traceId` 对得上

```bash
curl -N -X POST http://127.0.0.1:8106/api/v1.0/ai/chat \
  -H "F-User-accountToken: $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"message":"画出 1#絮凝搅拌器最近3天的频率曲线"}'
```

### 第二天：前端渲染

9. `npm i echarts`，建 `echarts.ts`（6.1）
10. `api/ai.ts` 加 `getToolSeries`（6.2），`types.ts` 加 `AiAction`（6.4）
11. `useAiStream.ts` 加 `case 'action'` 与 snapshot 的 `actions`（6.3）
12. 写 `AiChartBlock.vue`（6.5），挂进气泡（6.6）
13. 样式与抽屉适配（6.8 / 6.9）
14. 过一遍 11.2 验收清单

### 上线后观察项

- `ai_tool_trace.series_json` 的平均大小（正常 5~40 KB，异常膨胀说明降采样没生效）
- 含图回答的 `latencyMs` 相比纯文本回答的增量（正常 +200~600ms，主要花在降采样与落库）
- 图表接口的 404 比例（偏高说明前端传错 `traceId` 或 attach 回放有问题）

---

## 13. 附录

### 附录 A：SSE 事件总表（改造后 10 种）

| 事件 | 方向 | 触发 | 本次是否新增 |
| --- | --- | --- | --- |
| `meta` | S→C | 流开始 | 否 |
| `status` | S→C | 阶段变化 | 否 |
| `reasoning` | S→C | 思考增量 | 否 |
| `reset` | S→C | 工具轮清理旁白 | 否 |
| `delta` | S→C | 正文增量 | 否 |
| `snapshot` | S→C | attach 走 DB 快照 | **是（体扩展 actions）** |
| `done` | S→C | 正常结束 | 否 |
| `error` | S→C | 异常结束 | 否 |
| `aborted` | S→C | 用户停止 | 否 |
| `action` | S→C | 结构化动作（图表） | **是（新增）** |

### 附录 B：`action` 字段对照表

| 字段 | 类型 | 必填 | 来源 | 说明 |
| --- | --- | --- | --- | --- |
| `actionType` | string | 是 | 工具内常量 | 本期仅 `render_chart` |
| `chartId` | string | 是 | `c_{msgID}_{ms}` | 前端去重键，必须稳定 |
| `traceId` | int64 | 是 | `query_ts_data` 轨迹主键 | 用于二次取数 |
| `chartType` | string | 是 | 模型 | `line` / `bar` |
| `title` | string | 是 | 模型 | ≤40 字 |
| `seriesName` | string | 否 | 模型 | 图例名 |
| `yAxisName` | string | 否 | 模型 | 含单位 |
| `threshold` | number | 否 | 模型 | 0 或缺失 = 不画线 |
| `showArea` | bool | 否 | 模型 | 仅 line 生效 |

### 附录 C：`series_json` 字段对照表

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `x` | string[] | ISO8601 带时区，升序 |
| `y` | (number\|null)[] | 与 `x` 等长，缺数为 `null` |
| `unit` | string | 来自点位字典 |
| `agg` | string | `raw`/`avg`/`max`/`min` |
| `interval` | string | `5m`/`15m`/`1h`/`1d` |
| `range.start` / `range.end` | string | 查询时间范围 |
| `pointCount` | int | 实际点数（降采样后） |
| `downsampled` | bool | 是否降采样 |
| `threshold` | number | 冗余存一份，`series` 接口直接用 |

### 附录 D：改造涉及文件总览

```
Iot-AI-Service/
├── configs/config.yaml                      [改] AGENT.max_tool_rounds=5, CHART 段
├── deploy/
│   └── migrate_chart.sql                    [新] DDL
├── internal/
│   ├── agent/
│   │   ├── loop.go                          [改] 轮次计数 + 推 action
│   │   ├── registry.go                      [改] 注册 render_chart
│   │   └── tools/
│   │       ├── query_ts_data.go             [改] traceId + series_json
│   │       ├── render_chart.go              [新] 绘图工具
│   │       └── lttb.go                      [新] 降采样
│   ├── handler/
│   │   ├── chat.go                          [改] actions 落库
│   │   ├── sse.go                           [改] EmitAction
│   │   └── tool.go                          [新] /ai/tool/series
│   └── repo/mysql/
│       ├── schema.go                        [改] 两处列定义（必改，否则 FATAL）
│       ├── trace.go                         [改] series_json 读写 + GetOwnedSeries
│       └── message.go                       [改] actions 读写
└── prompt/system.txt                        [改] 追加图表规则

Iot-User-Service/
└── deploy/migrate_ai_chart_perm.sql         [新] ai:chart 权限种子

Iot-Core-Web/
└── src/
    ├── api/ai.ts                            [改] getToolSeries
    └── views/ai/
        ├── types.ts                         [改] AiAction
        ├── composables/useAiStream.ts       [改] case 'action'
        └── components/
            ├── echarts.ts                   [新] 按需引入
            ├── AiChartBlock.vue             [新] 图表组件
            └── AiMessageBubble.vue          [改] 挂载图表
```

### 附录 E：与原文档的章节映射

本文内容并入《AI 问答服务 — 功能说明与接入指南》时，按下表插入，原章节号不变：

| 本文节 | 并入位置 |
| --- | --- |
| 1、2 | 原第 1 章"功能总览"后新增"1.1 图表输出能力" |
| 3.7、3.8 | 原 5.2"SSE 事件协议"补第 10 种事件，并把事件数从"9 种"改为"10 种" |
| 3.9 | 原 5.7 之后新增"5.8 POST /ai/tool/series" |
| 4 | 原第 8 章"关键设计说明"补 8.9"图表输出约束" |
| 5.1–5.3 | 原第 7 章"数据库表"补 7.1"图表相关字段" |
| 5.2 | 原 3.3"权限种子"补 `ai:chart` 一行 |
| 5.4 | 原 3.4"AI 服务配置"补 `CHART` 段与 `max_tool_rounds` 变更 |
| 6 | 原第 6 章"前端接入指南"补 6.5–6.10 |
| 8–10 | 原第 9 章"排错"补图表相关行 |
| 11 | 新增"验收清单"章 |

> 提醒：原文档 1 章表格里"首期边界：无 RAG、无文档入库、无写操作"这句仍然成立——图表是**读**能力的延伸，不是写操作，不需要改这句。

---

**文档版本**：v1.1 · 2026-12-07
**适配基线**：Iot-AI-Service v1 / Iot-Core-Web（Vue 3）
**图表库**：Apache ECharts 5.x（默认主题）
