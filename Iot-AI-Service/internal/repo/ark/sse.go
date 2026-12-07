/*
* 日期: 2026.12.07
* 作用: 方舟流式响应（SSE）解析。
*
*       方舟与 OpenAI 一致：每个事件以空行分隔，`data:` 行携带 JSON，
*       `: ` 开头是注释行（心跳），`data: [DONE]` 表示结束。
*       本解析器只负责「拆事件 + 反序列化 + 转发」，是否累积文本 / 工具分片由调用方决定；
*       保留 buffer 语义（跨 read 的半截行），所以可以稳定处理任意网络分块。
 */
package ark

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// errSSEDone 内部哨兵：收到 [DONE] 后用于跳出读取循环。
var errSSEDone = errors.New("sse done")

// parseSSE 从流中逐事件解析并回调；返回最后一帧携带的 usage（没有则为零值）。
//
// 约定：回调返回 error 立即终止读取（调用方用于中断转发，如客户端断开）。
func parseSSE(r io.Reader, onEvent func(Event) error) (Usage, error) {
	var usage Usage

	reader := bufio.NewReaderSize(r, 16*1024)
	var dataBuf bytes.Buffer

	// dispatch 解析一个完整事件（dataBuf 里的 JSON）并转发
	dispatch := func() error {
		if dataBuf.Len() == 0 {
			return nil
		}
		payload := strings.TrimSpace(dataBuf.String())
		dataBuf.Reset()
		if payload == "" {
			return nil
		}
		if payload == "[DONE]" {
			return errSSEDone
		}

		var ck chunk
		if err := json.Unmarshal([]byte(payload), &ck); err != nil {
			// 单帧脏数据不该打断整条流：跳过并继续（方舟偶发会插入非 JSON 注释帧）
			return nil
		}

		if ck.Usage != nil {
			usage = *ck.Usage
			if err := onEvent(Event{Usage: ck.Usage}); err != nil {
				return err
			}
		}
		if len(ck.Choices) == 0 {
			return nil
		}

		choice := ck.Choices[0]
		if choice.Delta.Reasoning_Content != "" {
			if err := onEvent(Event{Reasoning: choice.Delta.Reasoning_Content}); err != nil {
				return err
			}
		}
		if choice.Delta.Content != "" {
			if err := onEvent(Event{Text: choice.Delta.Content}); err != nil {
				return err
			}
		}
		for i := range choice.Delta.Tool_Calls {
			tc := choice.Delta.Tool_Calls[i] // 复制一份，避免回调持有循环变量
			if err := onEvent(Event{Tool_Call: &tc}); err != nil {
				return err
			}
		}
		if choice.Finish_Reason != "" {
			if err := onEvent(Event{Finish_Reason: choice.Finish_Reason}); err != nil {
				return err
			}
		}
		return nil
	}

	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimRight(line, "\r\n")

			switch {
			case line == "":
				// 空行 = 事件边界
				if dErr := dispatch(); dErr != nil {
					if errors.Is(dErr, errSSEDone) {
						return usage, nil
					}
					return usage, dErr
				}
			case strings.HasPrefix(line, ":"):
				// 注释/心跳行，忽略
			case strings.HasPrefix(line, "data:"):
				payload := strings.TrimPrefix(line, "data:")
				payload = strings.TrimPrefix(payload, " ")
				// 多行 data 按 SSE 规范用换行拼接
				if dataBuf.Len() > 0 {
					dataBuf.WriteByte('\n')
				}
				dataBuf.WriteString(payload)
			default:
				// event: / id: / retry: 等字段本服务不使用
			}
		}

		if err != nil {
			if errors.Is(err, io.EOF) {
				// 流末尾可能没有空行收尾，补一次 dispatch
				if dErr := dispatch(); dErr != nil {
					if errors.Is(dErr, errSSEDone) {
						return usage, nil
					}
					return usage, dErr
				}
				return usage, nil
			}
			return usage, fmt.Errorf("读取方舟流失败: %w", err)
		}
	}
}
