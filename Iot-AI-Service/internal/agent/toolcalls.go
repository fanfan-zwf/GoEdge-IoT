/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 流式 tool_calls 分片合并。
*
*       方舟（与 OpenAI 一致）把一次工具调用拆成多个 delta：
*       首片带 id / type / function.name，后续片只带 index 与 arguments 片段。
*       因此必须按 index 归并，且 id/name 只取首个非空值（后续片为空串不代表要覆盖）。
*
*       独立成文件是为了可单测：合并逻辑不依赖网络、配置与 DB。
 */
package agent

import (
	"ai/internal/repo/ark"

	"fmt"
	"sort"
)

// tool_call_accumulator 按 index 累积工具调用分片。
type tool_call_accumulator struct {
	by_index map[int]*ark.ToolCall
}

// new_tool_call_accumulator 创建累加器。
func new_tool_call_accumulator() *tool_call_accumulator {
	return &tool_call_accumulator{by_index: make(map[int]*ark.ToolCall)}
}

// add 合并一个分片：id/type/name 只取首个非空，arguments 一律追加。
func (a *tool_call_accumulator) add(tc *ark.ToolCall) {
	if tc == nil {
		return
	}
	cur, ok := a.by_index[tc.Index]
	if !ok {
		cur = &ark.ToolCall{Index: tc.Index}
		a.by_index[tc.Index] = cur
	}
	if tc.Id != "" && cur.Id == "" {
		cur.Id = tc.Id
	}
	if tc.Type != "" && cur.Type == "" {
		cur.Type = tc.Type
	}
	if name := tc.Function.Name; name != "" && cur.Function.Name == "" {
		cur.Function.Name = name
	}
	cur.Function.Arguments += tc.Function.Arguments
}

// len 当前已累积的调用数量（按不同 index 计）。
func (a *tool_call_accumulator) len() int { return len(a.by_index) }

// list 按 index 升序输出；id/type 缺失时补稳定值，保证 role=tool 回填能对上。
func (a *tool_call_accumulator) list() []ark.ToolCall {
	indexes := make([]int, 0, len(a.by_index))
	for idx := range a.by_index {
		indexes = append(indexes, idx)
	}
	sort.Ints(indexes)

	calls := make([]ark.ToolCall, 0, len(indexes))
	for _, idx := range indexes {
		c := *a.by_index[idx]
		if c.Type == "" {
			c.Type = "function"
		}
		if c.Id == "" {
			c.Id = fmt.Sprintf("call_%d", idx)
		}
		calls = append(calls, c)
	}
	return calls
}
