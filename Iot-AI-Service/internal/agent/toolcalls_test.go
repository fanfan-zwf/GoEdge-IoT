package agent

import (
	"testing"

	"ai/internal/repo/ark"
)

// new_frag 造一个工具调用分片（首片带 id/name，后续片只带 arguments）。
func new_frag(index int, id, name, args string) *ark.ToolCall {
	tc := &ark.ToolCall{Index: index, Id: id}
	if name != "" {
		tc.Function.Name = name
	}
	tc.Function.Arguments = args
	return tc
}

// TestToolCallAccumulator_MergeFragments 同 index 分片合并：id/name 取首片，arguments 追加。
func TestToolCallAccumulator_MergeFragments(t *testing.T) {
	acc := new_tool_call_accumulator()
	acc.add(new_frag(0, "call_abc", "query_ts_data", `{"tag":`))
	acc.add(new_frag(0, "", "", `"1#泵"`))
	acc.add(new_frag(0, "call_later", "other_name", `,"agg":"max"}`))

	if acc.len() != 1 {
		t.Fatalf("应归并为 1 个调用: got=%d", acc.len())
	}

	calls := acc.list()
	if len(calls) != 1 {
		t.Fatalf("list 长度错误: got=%d", len(calls))
	}
	c := calls[0]
	if c.Id != "call_abc" {
		t.Errorf("id 应取首片: got=%q", c.Id)
	}
	if c.Function.Name != "query_ts_data" {
		t.Errorf("name 应取首片: got=%q", c.Function.Name)
	}
	if c.Function.Arguments != `{"tag":"1#泵","agg":"max"}` {
		t.Errorf("arguments 拼接错误: got=%q", c.Function.Arguments)
	}
	if c.Type != "function" {
		t.Errorf("type 缺省应补 function: got=%q", c.Type)
	}
}

// TestToolCallAccumulator_SortAndFill 多个 index 乱序到达 → 按 index 升序输出，并补稳定 id。
func TestToolCallAccumulator_SortAndFill(t *testing.T) {
	acc := new_tool_call_accumulator()
	acc.add(new_frag(2, "", "tool_c", `{}`))
	acc.add(new_frag(0, "", "tool_a", `{}`))
	acc.add(new_frag(1, "call_x", "tool_b", `{}`))

	calls := acc.list()
	if len(calls) != 3 {
		t.Fatalf("list 长度错误: got=%d", len(calls))
	}
	for i, want := range []string{"tool_a", "tool_b", "tool_c"} {
		if calls[i].Index != i {
			t.Errorf("第 %d 个 index 错误: got=%d", i, calls[i].Index)
		}
		if calls[i].Function.Name != want {
			t.Errorf("第 %d 个 name 错误: got=%q want=%q", i, calls[i].Function.Name, want)
		}
		if calls[i].Type != "function" {
			t.Errorf("第 %d 个 type 未补全: got=%q", i, calls[i].Type)
		}
	}
	if calls[0].Id != "call_0" || calls[1].Id != "call_x" || calls[2].Id != "call_2" {
		t.Errorf("缺失 id 未补稳定值: %+v", calls)
	}
}

// TestToolCallAccumulator_Nil 空分片忽略，不影响计数。
func TestToolCallAccumulator_Nil(t *testing.T) {
	acc := new_tool_call_accumulator()
	acc.add(nil)
	if acc.len() != 0 {
		t.Errorf("nil 分片不应计数: got=%d", acc.len())
	}
	if calls := acc.list(); len(calls) != 0 {
		t.Errorf("nil 分片不应产出调用: %+v", calls)
	}
}

// TestToolCallAccumulator_KeepType 首片带 type 时保留原值。
func TestToolCallAccumulator_KeepType(t *testing.T) {
	acc := new_tool_call_accumulator()
	tc := new_frag(0, "call_a", "get_tag_dict", `{}`)
	tc.Type = "function"
	acc.add(tc)

	calls := acc.list()
	if len(calls) != 1 || calls[0].Type != "function" {
		t.Fatalf("type 处理错误: %+v", calls)
	}
}
