/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: Agent 主循环（方法调用 → 工具执行 → 再调用 → 输出守卫）。
*
*       一轮问答的约束：
*         - 最多 AGENT.max_tool_rounds 轮工具调用；到上限后的最后一轮请求不再带
*           tools，强制模型基于已有结果总结；
*         - 整轮 AGENT.total_timeout（默认 45s），单个工具 AGENT.tool_timeout（8s）；
*         - 工具按 index 升序顺序执行，结果以 role=tool + tool_call_id 回填；
*         - 模型重复调用同一工具同一参数时直接复用本次结果，不重复打采集器；
*         - 工具错误一律作为 tool 内容回传，不中断对话；
*         - 文本增量实时 emit 给 SSE，落库由 handler 负责（Agent 只回写工具轨迹）。
*
*       客户端断开：emit 返回 error → 立刻停止（不再调方舟、不再执行工具），
*       已生成内容原样返回给 handler 落库为 status=2。
 */
package agent

import (
	"ai/internal/config"
	"ai/internal/repo/ark"
	"ai/internal/repo/mysql"

	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// 事件类型与阶段（HTTP 层据此写 SSE）
const (
	Event_Status    = "status"
	Event_Delta     = "delta"
	Event_Reasoning = "reasoning" // 思考过程增量（reasoning_content）
	Event_Reset     = "reset"     // 丢弃工具轮已流式下发的中间旁白，正文重新开始
	Event_Action    = "action"    // 结构化动作（图表等），由表现层工具产生

	Stage_Thinking = "thinking"
	Stage_Tool     = "tool"
	Stage_Writing  = "writing"
)

// Agent 对外错误码（HTTP 层映射成 SSE error 事件）
const (
	Error_AI_Config_Missing   = "AI_CONFIG_MISSING"
	Error_AI_Upstream_Timeout = "AI_UPSTREAM_TIMEOUT"
	Error_AI_Upstream_Error   = "AI_UPSTREAM_ERROR"
	Error_AI_Model_Not_Open   = "AI_MODEL_NOT_OPEN"
)

// Event 交给 HTTP 层转 SSE 的增量事件。
type Event struct {
	Type   string         // status / delta / reasoning / reset / action
	Stage  string         // thinking / tool / writing（status 时有值）
	Text   string         // 增量文本或进度文案
	Tool   string         // 工具名（status=tool 时有值）
	Action map[string]any // Type=action 时的结构化动作（图表指令）
}

// Emit_Func 事件下发；返回 error 表示事件通道不可用，Agent 立即停止。
type Emit_Func func(Event) error

// Run_Input 一次问答的全部输入。
type Run_Input struct {
	Conversation_ID  uint64
	Message_ID       uint64 // 本轮 assistant 消息 id（工具轨迹关联用）
	History          []mysql.Message_type
	User_Message     string
	Time_Hint        string // timeparse 生成的绝对区间提示（可空）
	Selected_Tag     string // 组态画面选中的点位（可空）
	Scene_Name       string // 组态画面名称（可空）
	Last_Tag         string // 会话上一轮查询的点位
	Last_Range_Start *time.Time
	Last_Range_End   *time.Time
	Now              time.Time
}

// Run_Result 一轮问答的结果，落库与 SSE 收尾都由 handler 按此完成。
type Run_Result struct {
	Content       string
	Reasoning     string // 本轮全部思考过程（reasoning_content，含多轮工具调用）
	Tokens_In     int
	Tokens_Out    int
	Latency_Ms    int
	Model         string
	Interrupted   bool   // 生成被主动取消（/ai/chat/stop）
	Error_Code    string // 非空表示上游失败
	Error_Message string
	Last_Tag      string
	Last_Start    *time.Time
	Last_End      *time.Time
	Last_Intent   string
	Actions       []map[string]any // 本轮结构化动作（图表），随 ai_message.actions 落库
}

// emit_abort 包装 emit 失败，用于把它与上游错误区分开。
type emit_abort struct{ err error }

func (e *emit_abort) Error() string { return "前端连接已断开: " + e.err.Error() }
func (e *emit_abort) Unwrap() error { return e.err }

// Run 执行一轮完整问答。
func Run(ctx context.Context, in Run_Input, emit Emit_Func) Run_Result {
	start := time.Now()
	res := Run_Result{Model: config.Config.ArkModel()}
	if in.Now.IsZero() {
		in.Now = time.Now()
	}

	if !config.Config.ArkConfigured() {
		res.Error_Code = Error_AI_Config_Missing
		res.Error_Message = "AI 服务尚未配置方舟凭证"
		return res
	}

	rctx, cancel := context.WithTimeout(ctx, config.Config.AGENT.TotalTimeout)
	defer cancel()

	msgs := build_messages(in)
	tool_defs := Definitions()
	presentation_defs := Presentation_Definitions()
	max_rounds := config.Config.AGENT.MaxToolRounds
	cache := make(map[string]string) // (工具名, 规范化参数) → 结果

	var content strings.Builder
	var reasoning strings.Builder
	wrote := false // 是否已向前端输出过正文增量

	// round 是「发给模型的总轮次」，data_rounds 是「数据工具占用轮次」：
	// 表现层工具（render_chart）只点菜不取数，不计入 AGENT.max_tool_rounds，
	// 否则「查字典 → 查时序 → 画图 → 总结」会直接耗光上限，模型走不到总结。
	data_rounds := 0
	round := 0
	for {
		// 数据轮次用满后不再给数据工具，但保留表现层工具（图表不查数据、不占轮次）；
		// 否则模型查完最后一批数据后连 render_chart 都拿不到，只能空手总结。
		defs := tool_defs
		if data_rounds >= max_rounds {
			defs = presentation_defs
		}

		calls, round_text, finish, usage, err := stream_round(rctx, msgs, defs, &content, &reasoning, &wrote, emit)
		res.Tokens_In += usage.Prompt_Tokens
		res.Tokens_Out += usage.Completion_Tokens

		if err != nil {
			var ea *emit_abort
			switch {
			case errors.As(err, &ea):
				res.Interrupted = true
			case errors.Is(err, context.Canceled):
				res.Interrupted = true
			case errors.Is(err, context.DeadlineExceeded):
				res.Error_Code = Error_AI_Upstream_Timeout
				res.Error_Message = "AI 服务响应超时，请稍后再试"
			default:
				res.Error_Code, res.Error_Message = map_ark_error(err)
				log.Printf("WARN 方舟请求失败 conv=%d msg=%d round=%d: %v",
					in.Conversation_ID, in.Message_ID, round, err)
			}
			break
		}

		// 还有工具调用：执行后继续（数据轮次已满时只允许表现层工具，见下方拦截）
		if finish == ark.Finish_Tool_Calls && len(calls) > 0 {
			msgs = append(msgs, ark.Message{
				Role:       ark.Role_Assistant,
				Content:    round_text,
				Tool_Calls: calls,
			})

			// 模型在工具轮可能先输出旁白（如“我再查一下”），这不是最终回答：
			// 已流式下发过正文时通知前端清空，并重置正文缓冲，避免混入最终答案。
			if content.Len() > 0 {
				if err := emit(Event{Type: Event_Reset}); err != nil {
					res.Interrupted = true
					break
				}
				content.Reset()
				wrote = false
			}

			aborted := false
			has_data_tool := false
			for _, call := range calls {
				if err := emit(Event{
					Type:  Event_Status,
					Stage: Stage_Tool,
					Text:  tool_status_text(call.Function.Name),
					Tool:  call.Function.Name,
				}); err != nil {
					res.Interrupted = true
					aborted = true
					break
				}

				// 数据轮次已用尽：拒绝模型继续要数据工具的请求，回错误引导总结，
				// 防止模型拿到未下发的工具后把整个回合变成空回答。
				if t, found := lookup_tool(call.Function.Name); found && !t.Presentation && data_rounds >= max_rounds {
					te := tool_error("ROUND_LIMIT", "数据工具轮次已用尽，本轮不再提供数据工具；请基于已有查询结果直接总结，若已有数据需展示可调用 render_chart")
					payload := marshal_tool_payload(te)
					insert_trace(rctx, in, round+1, call.Function.Name, normalize_args(call.Function.Arguments), call.Function.Arguments, payload, false, te.Code, 0, "", 0)
					msgs = append(msgs, ark.Message{
						Role:         ark.Role_Tool,
						Content:      payload,
						Tool_Call_Id: call.Id,
					})
					continue
				}

				payload := execute_tool(rctx, in, round+1, call, cache, &res, emit)
				msgs = append(msgs, ark.Message{
					Role:         ark.Role_Tool,
					Content:      payload,
					Tool_Call_Id: call.Id,
				})

				// 只有数据工具占用轮次；表现层工具（图表）不计数。
				// 按「轮」而非「调用次数」计：一轮里并行 5 个工具（多设备查点位/定位）只算 1 轮。
				if t, found := lookup_tool(call.Function.Name); found && t.Presentation {
					continue
				}
				has_data_tool = true
			}
			if aborted {
				break
			}
			if has_data_tool {
				data_rounds++
			}

			round++
			// 保险：表现层工具理论上不占轮次，但防止模型无限点菜（总超时之外的第二道闸）
			if round > max_rounds+3 {
				log.Printf("WARN 工具轮次超保险上限 conv=%d msg=%d round=%d", in.Conversation_ID, in.Message_ID, round)
				break
			}
			continue
		}

		if finish == ark.Finish_Length && content.Len() > 0 {
			content.WriteString("\n\n（回答过长已截断）")
		}
		break
	}

	body := content.String()
	res.Reasoning = strings.TrimSpace(reasoning.String())
	switch {
	case res.Interrupted:
		// 已生成内容原样保留，由 handler 落库为「中断」
		res.Content = truncate_runes(strings.TrimSpace(body), guard_max_len)
	case res.Error_Code != "":
		res.Content = truncate_runes(strings.TrimSpace(body), guard_max_len)
	default:
		body = Guard(body)
		if strings.TrimSpace(body) == "" {
			// 模型没吐出任何内容（极少见）：给一句兜底文案，仍按正常消息落库，
			// 前端不需要区分「空回答」与「回答失败」。
			log.Printf("WARN 模型未返回有效内容 conv=%d msg=%d", in.Conversation_ID, in.Message_ID)
			body = "抱歉，我暂时没有生成有效回答，请换个问法或补充点位与时间后再试。"
		}
		res.Content = body
	}

	res.Latency_Ms = int(time.Since(start).Milliseconds())
	return res
}

// stream_round 发起一轮流式补全，累积工具调用、正文与思考过程；文本增量直接 emit。
func stream_round(ctx context.Context, msgs []ark.Message, defs []ark.ToolDef,
	content *strings.Builder, reasoning *strings.Builder, wrote *bool, emit Emit_Func,
) ([]ark.ToolCall, string, string, ark.Usage, error) {

	req := ark.ChatRequest{
		Model:          config.Config.ArkModel(),
		Messages:       msgs,
		Tools:          defs,
		Temperature:    config.Config.ARK.Temperature,
		Max_Tokens:     config.Config.ARK.MaxTokens,
		Stream:         true,
		Stream_Options: &ark.StreamOptions{Include_Usage: true},
	}
	if config.Config.ARK.Thinking {
		req.Thinking = &ark.Thinking{Type: "enabled"}
	}

	var usage ark.Usage
	var round_text strings.Builder
	finish := ""
	reasoning_started := false
	acc := new_tool_call_accumulator()

	_, err := ark.Default().Stream(ctx, req, func(ev ark.Event) error {
		if ev.Usage != nil {
			usage = *ev.Usage
		}
		if ev.Finish_Reason != "" {
			finish = ev.Finish_Reason
		}

		if ev.Reasoning != "" {
			// 深度思考开启时，正文前会先流式吐 reasoning_content；提示切到「深度思考中」
			reasoning.WriteString(ev.Reasoning)
			if !reasoning_started {
				reasoning_started = true
				if err := emit(Event{Type: Event_Status, Stage: Stage_Thinking, Text: "正在深度思考"}); err != nil {
					return &emit_abort{err: err}
				}
			}
			if err := emit(Event{Type: Event_Reasoning, Text: ev.Reasoning}); err != nil {
				return &emit_abort{err: err}
			}
		}

		if ev.Text != "" {
			if !*wrote {
				*wrote = true
				if err := emit(Event{Type: Event_Status, Stage: Stage_Writing, Text: "正在整理回答"}); err != nil {
					return &emit_abort{err: err}
				}
			}
			content.WriteString(ev.Text)
			round_text.WriteString(ev.Text)
			if err := emit(Event{Type: Event_Delta, Text: ev.Text}); err != nil {
				return &emit_abort{err: err}
			}
		}

		if ev.Tool_Call != nil {
			acc.add(ev.Tool_Call)
		}
		return nil
	})

	// 工具调用按 index 升序输出（id/type 缺失时由累加器补稳定值）
	return acc.list(), round_text.String(), finish, usage, err
}

// execute_tool 执行一个工具调用并落轨迹，返回回填给模型的内容。
// 表现层工具（图表）的 action 在这里抽出：推 action 事件 + 记入 res.Actions；
// Action 字段不参与序列化，模型看不到前端用的字段。
func execute_tool(ctx context.Context, in Run_Input, round_no int, call ark.ToolCall,
	cache map[string]string, res *Run_Result, emit Emit_Func) string {

	name := strings.TrimSpace(call.Function.Name)
	raw := call.Function.Arguments
	normalized := normalize_args(raw)

	key := name + "|" + normalized
	if cached, hit := cache[key]; hit {
		log.Printf("INFO 工具结果命中缓存 conv=%d tool=%s", in.Conversation_ID, name)
		return cached
	}

	tool, found := lookup_tool(name)
	if !found {
		te := tool_error(Err_Code_Invalid_Argument, "未知工具 %q，可用工具只有 get_tag_dict / query_ts_data / locate_event / render_chart", name)
		payload := marshal_tool_payload(te)
		insert_trace(ctx, in, round_no, name, normalized, raw, payload, false, te.Code, 0, "", 0)
		return payload
	}

	// 把本轮 assistant 消息 id 注入 ctx：render_chart 用它定位 query_ts_data 的轨迹
	tool_ctx, cancel := context.WithTimeout(with_tool_message(ctx, in.Message_ID), config.Config.AGENT.ToolTimeout)
	defer cancel()

	begin := time.Now()
	result, err := tool.Run(tool_ctx, raw)
	duration := time.Since(begin)

	var (
		payload    string
		ok         = false
		err_code   = ""
		seriesJSON string
		pointCount int
		ts         *TS_Result
	)
	if err != nil {
		var te *Tool_Error
		if errors.As(err, &te) {
			err_code = te.Code
			payload = marshal_tool_payload(te)
		} else {
			err_code = Err_Code_Query_Failed
			payload = marshal_tool_payload(tool_error(Err_Code_Query_Failed, "工具执行失败：%v", err))
		}
	} else {
		// 时序查询附带绘图曲线：降采样后落 ai_tool_trace.series_json，绝不进模型上下文
		if v, isTS := result.(*TS_Result); isTS {
			ts = v
			if v.Chart != nil {
				if b, mErr := json.Marshal(v.Chart); mErr == nil {
					seriesJSON = string(b)
					pointCount = v.Chart.PointCount
				}
			}
		}
		data, mErr := json.Marshal(result)
		if mErr != nil {
			err_code = Err_Code_Query_Failed
			payload = marshal_tool_payload(tool_error(Err_Code_Query_Failed, "工具结果序列化失败"))
		} else {
			ok = true
			payload = string(data)
		}
	}

	// 成功查到时序：记录点位与区间，供 handler 回写会话、下一轮省略式追问
	if ts != nil && ok {
		start, end := ts.Start, ts.End
		res.Last_Tag = ts.Tag
		res.Last_Start = &start
		res.Last_End = &end
		res.Last_Intent = "ts_query"
	}

	// 表现层工具：抽出图表动作（先于落轨迹，超限/重复时改写回给模型的内容）
	if tool.Presentation {
		payload = harvest_action(res, result, payload, emit)
	}

	// 落轨迹拿自增 id；query_ts_data 的 id 就是 traceId，回填后再序列化一次
	trace_id := insert_trace(ctx, in, round_no, name, normalized, raw, payload, ok, err_code, duration, seriesJSON, pointCount)
	if ts != nil && ok && trace_id > 0 {
		ts.TraceID = trace_id
		if data, mErr := json.Marshal(ts); mErr == nil {
			payload = string(data)
			update_trace_result(ctx, in, trace_id, payload)
		}
	}

	if ok {
		cache[key] = payload
	}
	return payload
}

// harvest_action 表现层工具 → 结构化动作：记入 res.Actions 并推 SSE。
// 超过 CHART.max_per_message 或 chartId 重复时改写回给模型的内容（前端只认第一次）。
func harvest_action(res *Run_Result, result any, payload string, emit Emit_Func) string {
	ap, isProvider := result.(Action_Provider)
	if !isProvider {
		return payload
	}
	action := ap.Chart_Action()
	if action == nil {
		return payload
	}

	chart_id, _ := action["chartId"].(string)
	limit := config.Config.CHART.MaxPerMessage
	if limit <= 0 {
		limit = 6
	}
	if len(res.Actions) >= limit {
		log.Printf("WARN 本轮图表数超上限(%d)，忽略 chartId=%s", limit, chart_id)
		return marshal_tool_payload(tool_error("CHART_LIMIT",
			"本轮最多生成 %d 张图，剩余内容请直接用文字说明", limit))
	}
	if has_action(res.Actions, chart_id) {
		return payload
	}

	res.Actions = append(res.Actions, action)
	if err := emit(Event{Type: Event_Action, Action: action}); err != nil {
		// 前端已断开：动作已记入 res.Actions，仍会随消息落库，attach 回放时补
		res.Interrupted = true
	}
	return payload
}

// insert_trace 落一条工具轨迹，返回自增 id（query_ts_data 的 traceId）；
// 失败只告警，不影响对话。
func insert_trace(ctx context.Context, in Run_Input, round_no int,
	tool_name, normalized, raw, payload string, ok bool, err_code string, duration time.Duration,
	series_json string, point_count int) uint64 {

	trace := mysql.Tool_Trace_type{
		Conversation_Id: in.Conversation_ID,
		Message_Id:      in.Message_ID,
		Round_No:        round_no,
		Tool_Name:       tool_name,
		Arguments_Json:  normalized,
		Arguments_Raw:   raw,
		Result_Json:     payload,
		Result_Snapshot: payload,
		Series_JSON:     series_json,
		Point_Count:     point_count,
		Ok:              ok,
		Error_Code:      err_code,
		Duration_Ms:     int(duration.Milliseconds()),
	}

	// 即使前端断开也要把轨迹写完，故脱离原 ctx 的取消信号
	tctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	id, err := mysql.Tool_Trace_Insert(tctx, trace)
	if err != nil {
		log.Printf("WARN 写工具轨迹失败 conv=%d tool=%s: %v", in.Conversation_ID, tool_name, err)
		return 0
	}
	return id
}

// tool_ctx_key 工具执行上下文的私有键。
type tool_ctx_key struct{}

// with_tool_message 把本轮 assistant 消息 id 注入工具 ctx（render_chart 依赖它定位轨迹）。
func with_tool_message(ctx context.Context, id uint64) context.Context {
	return context.WithValue(ctx, tool_ctx_key{}, id)
}

// tool_message_id 取当前工具执行所属的消息 id；未注入时返回 0。
func tool_message_id(ctx context.Context) uint64 {
	id, _ := ctx.Value(tool_ctx_key{}).(uint64)
	return id
}

// has_action 判断本轮动作里是否已有同一张图（chartId 幂等）。
func has_action(list []map[string]any, chart_id string) bool {
	for _, a := range list {
		if s, _ := a["chartId"].(string); s == chart_id {
			return true
		}
	}
	return false
}

// update_trace_result 把回填了 traceId 的最终结果写回轨迹（失败只告警）。
func update_trace_result(ctx context.Context, in Run_Input, id uint64, payload string) {
	tctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := mysql.Tool_Trace_Update_Result(tctx, id, payload); err != nil {
		log.Printf("WARN 更新工具轨迹失败 conv=%d trace=%d: %v", in.Conversation_ID, id, err)
	}
}

// build_messages 拼请求消息：系统提示 → 当前时间 → 历史轮次 → 本轮问题 → 上下文/时间提示。
func build_messages(in Run_Input) []ark.Message {
	msgs := make([]ark.Message, 0, len(in.History)+5)
	msgs = append(msgs,
		ark.Message{Role: ark.Role_System, Content: System_Prompt},
		ark.Message{Role: ark.Role_System, Content: Current_Time_Prompt(in.Now)},
	)

	for _, m := range in.History {
		role := strings.TrimSpace(m.Role)
		if role != ark.Role_User && role != ark.Role_Assistant {
			continue
		}
		text := truncate_runes(strings.TrimSpace(m.Content), history_message_max_len)
		if text == "" {
			continue
		}
		msgs = append(msgs, ark.Message{Role: role, Content: text})
	}

	msgs = append(msgs, ark.Message{Role: ark.Role_User, Content: in.User_Message})

	if ctx_text := Context_Prompt(in); ctx_text != "" {
		msgs = append(msgs, ark.Message{Role: ark.Role_System, Content: ctx_text})
	}
	if hint := strings.TrimSpace(in.Time_Hint); hint != "" {
		msgs = append(msgs, ark.Message{Role: ark.Role_System, Content: hint})
	}
	return msgs
}

// map_ark_error 方舟错误 → 对外错误码与用户可读文案（不泄露内部细节）。
func map_ark_error(err error) (string, string) {
	switch {
	case errors.Is(err, ark.ErrNotConfigured):
		return Error_AI_Config_Missing, "AI 服务尚未配置方舟凭证"
	case errors.Is(err, ark.ErrBreakerOpen):
		return Error_AI_Upstream_Timeout, "AI 服务暂时不可用，请稍后再试"
	}

	var ue *ark.UpstreamError
	if errors.As(err, &ue) {
		// 404 + 模型类错误码：账号未开通模型 / 接入点不存在，配置层面可修，提示要明确
		if ue.Status == http.StatusNotFound &&
			(ue.Code == "ModelNotOpen" || ue.Code == "InvalidEndpointOrModel.NotFound") {
			return Error_AI_Model_Not_Open, "AI 模型未开通或不存在，请在方舟控制台开通模型服务后重试"
		}
		return Error_AI_Upstream_Error, fmt.Sprintf("AI 上游返回异常（HTTP %d），请稍后再试", ue.Status)
	}
	return Error_AI_Upstream_Timeout, "AI 服务响应超时，请稍后再试"
}

// normalize_args 参数规范化：解成 map 再序列化（键有序），用于结果缓存与轨迹去重。
func normalize_args(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "{}"
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return raw
	}
	b, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return string(b)
}

// marshal_tool_payload 工具结果/错误序列化，极端情况下给兜底 JSON。
func marshal_tool_payload(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"error":"QUERY_FAILED","message":"工具结果序列化失败"}`
	}
	return string(b)
}
