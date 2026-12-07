package ark

import (
	"errors"
	"io"
	"strings"
	"testing"
)

// dribble_reader 每次只吐出 n 字节，模拟网络分块：
// 用来验证「跨 read 的半截行 / 半截 JSON」不会解析错。
type dribble_reader struct {
	data []byte
	n    int
}

func (r *dribble_reader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := r.n
	if n > len(p) {
		n = len(p)
	}
	if n > len(r.data) {
		n = len(r.data)
	}
	copy(p, r.data[:n])
	r.data = r.data[n:]
	return n, nil
}

// sse_got 解析结果摊平后的断言载体。
type sse_got struct {
	reasoning string
	text      string
	finish    string
	usage     Usage
	calls     []ToolCall
	events    int
}

// run_sse 跑一次解析；block>0 时按固定字节数分块喂入。
func run_sse(t *testing.T, body string, block int) (sse_got, error) {
	t.Helper()

	got := sse_got{}
	var r io.Reader = strings.NewReader(body)
	if block > 0 {
		r = &dribble_reader{data: []byte(body), n: block}
	}

	usage, err := parseSSE(r, func(ev Event) error {
		got.events++
		if ev.Reasoning != "" {
			got.reasoning += ev.Reasoning
		}
		if ev.Text != "" {
			got.text += ev.Text
		}
		if ev.Finish_Reason != "" {
			got.finish = ev.Finish_Reason
		}
		if ev.Tool_Call != nil {
			got.calls = append(got.calls, *ev.Tool_Call)
		}
		if ev.Usage != nil {
			got.usage = *ev.Usage
		}
		return nil
	})
	if err == nil {
		got.usage = usage
	}
	return got, err
}

const sse_text_body = `: keep-alive

data: {"choices":[{"delta":{"content":"昨天"},"finish_reason":""}]}

data: {"choices":[{"delta":{"content":"最高 45"}}]}

data: {"choices":[{"delta":{},"finish_reason":"stop"}]}

data: {"choices":[],"usage":{"prompt_tokens":4520,"completion_tokens":780,"total_tokens":5300}}

data: [DONE]

`

// TestParseSSE_TextFinishUsage 正常文本流：注释行忽略、finish 透传、usage 取最后一帧。
func TestParseSSE_TextFinishUsage(t *testing.T) {
	got, err := run_sse(t, sse_text_body, 0)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if got.text != "昨天最高 45" {
		t.Errorf("文本增量拼接错误: got=%q", got.text)
	}
	if got.finish != Finish_Stop {
		t.Errorf("finish_reason 错误: got=%q want=%q", got.finish, Finish_Stop)
	}
	if got.usage.Prompt_Tokens != 4520 || got.usage.Completion_Tokens != 780 || got.usage.Total_Tokens != 5300 {
		t.Errorf("usage 错误: %+v", got.usage)
	}
}

// TestParseSSE_CrossChunk 同一份流按 1/3/7 字节分块喂入，结果必须与整块一致。
func TestParseSSE_CrossChunk(t *testing.T) {
	for _, block := range []int{1, 3, 7, 16} {
		got, err := run_sse(t, sse_text_body, block)
		if err != nil {
			t.Fatalf("分块 %d 解析失败: %v", block, err)
		}
		if got.text != "昨天最高 45" || got.finish != Finish_Stop || got.usage.Total_Tokens != 5300 {
			t.Errorf("分块 %d 结果不一致: text=%q finish=%q usage=%+v", block, got.text, got.finish, got.usage)
		}
	}
}

// TestParseSSE_ReasoningContent 开启 thinking 后先回 reasoning_content 再回正文：
// 两类增量必须分别透传，不能混入 text。
func TestParseSSE_ReasoningContent(t *testing.T) {
	body := `data: {"choices":[{"delta":{"reasoning_content":"先"}}]}

data: {"choices":[{"delta":{"reasoning_content":"分析"}}]}

data: {"choices":[{"delta":{"content":"答案"}}]}

data: {"choices":[{"delta":{},"finish_reason":"stop"}]}

data: [DONE]

`
	got, err := run_sse(t, body, 4)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if got.reasoning != "先分析" {
		t.Errorf("思考增量拼接错误: got=%q", got.reasoning)
	}
	if got.text != "答案" {
		t.Errorf("正文增量错误: got=%q", got.text)
	}
}

// TestParseSSE_ToolCallFragments 工具调用分片：按 index 分开转发，arguments 分片原样透传。
func TestParseSSE_ToolCallFragments(t *testing.T) {
	body := `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_abc","type":"function","function":{"name":"get_tag_dict","arguments":"{\"keyword\":"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"1#泵\"}"}}]},"finish_reason":"tool_calls"}]}

data: [DONE]

`
	got, err := run_sse(t, body, 5)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(got.calls) != 2 {
		t.Fatalf("工具分片数量错误: got=%d want=2", len(got.calls))
	}
	if got.calls[0].Index != 0 || got.calls[0].Id != "call_abc" || got.calls[0].Function.Name != "get_tag_dict" {
		t.Errorf("首片元信息错误: %+v", got.calls[0])
	}
	args := got.calls[0].Function.Arguments + got.calls[1].Function.Arguments
	if args != `{"keyword":"1#泵"}` {
		t.Errorf("arguments 分片拼接错误: got=%q", args)
	}
	if got.finish != Finish_Tool_Calls {
		t.Errorf("finish_reason 错误: got=%q", got.finish)
	}
}

// TestParseSSE_SkipDirtyFrameAndEOF 脏帧跳过不报错；末帧没有空行收尾也要能派发。
func TestParseSSE_SkipDirtyFrameAndEOF(t *testing.T) {
	body := "data: this-is-not-json\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"好\"}}]}\n"
	got, err := run_sse(t, body, 0)
	if err != nil {
		t.Fatalf("脏帧不应返回错误: %v", err)
	}
	if got.text != "好" {
		t.Errorf("末帧未派发: got=%q", got.text)
	}
}

// TestParseSSE_DoneWithoutTrailingBlank [DONE] 后直接结束也按正常收尾。
func TestParseSSE_DoneWithoutTrailingBlank(t *testing.T) {
	body := "data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\ndata: [DONE]\n"
	got, err := run_sse(t, body, 3)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if got.text != "a" {
		t.Errorf("文本错误: got=%q", got.text)
	}
}

// TestParseSSE_CallbackErrorStops 回调返回错误时立即停止读取（客户端断开的语义）。
func TestParseSSE_CallbackErrorStops(t *testing.T) {
	body := `data: {"choices":[{"delta":{"content":"a"}}]}

data: {"choices":[{"delta":{"content":"b"}}]}

data: [DONE]

`
	boom := errors.New("客户端断开")
	n := 0
	_, err := parseSSE(strings.NewReader(body), func(ev Event) error {
		n++
		return boom
	})
	if !errors.Is(err, boom) {
		t.Errorf("应原样返回回调错误: got=%v", err)
	}
	if n != 1 {
		t.Errorf("回调应只被调用一次: got=%d", n)
	}
}

// TestParseSSE_Empty 空流：无事件、无错误、usage 为零值。
func TestParseSSE_Empty(t *testing.T) {
	got, err := run_sse(t, "", 0)
	if err != nil {
		t.Fatalf("空流不应报错: %v", err)
	}
	if got.events != 0 || got.usage.Total_Tokens != 0 {
		t.Errorf("空流结果异常: %+v", got)
	}
}
