/*
* 日期: 2026.12.07
* 作用: 火山方舟（OpenAI 兼容 /api/v3/chat/completions）请求 / 响应类型。
*
*       只定义本服务用到的子集：消息、工具定义、流式 chunk、用量。
*       字段名保持方舟的 snake_case 原样，避免二次映射出错。
 */
package ark

import "encoding/json"

// Role 消息角色
const (
	Role_System    = "system"
	Role_User      = "user"
	Role_Assistant = "assistant"
	Role_Tool      = "tool"
)

// Message 一条对话消息。
// assistant 带工具调用时 content 可为空，Tool_Calls 承载调用列表；
// 工具结果用 Role=tool + Tool_Call_Id 回填给模型。
type Message struct {
	Role         string     `json:"role"`
	Content      string     `json:"content"`
	Tool_Calls   []ToolCall `json:"tool_calls,omitempty"`
	Tool_Call_Id string     `json:"tool_call_id,omitempty"`
}

// ToolCall 模型返回的工具调用（流式下按 index 分片返回，arguments 逐片拼接）。
type ToolCall struct {
	Index    int    `json:"index"`
	Id       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// ToolDef 工具定义（请求体 tools 数组的元素）。
type ToolDef struct {
	Type     string `json:"type"` // 固定 "function"
	Function struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Parameters  json.RawMessage `json:"parameters"` // JSON Schema
	} `json:"function"`
}

// Thinking 深度思考开关：doubao-seed-2.x 等模型开启后流式返回 reasoning_content。
type Thinking struct {
	Type string `json:"type"` // enabled / disabled / auto
}

// StreamOptions 流式选项：要求最后一帧带上 usage。
type StreamOptions struct {
	Include_Usage bool `json:"include_usage"`
}

// ChatRequest 请求体。
type ChatRequest struct {
	Model          string         `json:"model"`
	Messages       []Message      `json:"messages"`
	Tools          []ToolDef      `json:"tools,omitempty"`
	Thinking       *Thinking      `json:"thinking,omitempty"`
	Temperature    float64        `json:"temperature"`
	Max_Tokens     int            `json:"max_tokens"`
	Stream         bool           `json:"stream"`
	Stream_Options *StreamOptions `json:"stream_options,omitempty"`
}

// Usage 用量统计（tokens 计费口径）。
type Usage struct {
	Prompt_Tokens     int `json:"prompt_tokens"`
	Completion_Tokens int `json:"completion_tokens"`
	Total_Tokens      int `json:"total_tokens"`
}

// Event 解析后转发给调用方的一个增量事件（五类互斥，按需填充）：
//   - Reasoning 非空：思考过程增量（只要请求开了 thinking 才有）；
//   - Text 非空：正文增量；
//   - Tool_Call 非空：工具调用分片（按 Index 累积）；
//   - Finish_Reason 非空：本帧结束（stop / tool_calls / length）；
//   - Usage 非空：用量（最后一帧）。
type Event struct {
	Reasoning     string
	Text          string
	Tool_Call     *ToolCall
	Finish_Reason string
	Usage         *Usage
}

// chunk 流式响应的一帧（只取本服务关心的字段）。
type chunk struct {
	Choices []struct {
		Delta struct {
			Reasoning_Content string     `json:"reasoning_content"`
			Content           string     `json:"content"`
			Tool_Calls        []ToolCall `json:"tool_calls"`
		} `json:"delta"`
		Finish_Reason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *Usage `json:"usage"`
}

// 结束原因
const (
	Finish_Stop       = "stop"
	Finish_Tool_Calls = "tool_calls"
	Finish_Length     = "length"
)
