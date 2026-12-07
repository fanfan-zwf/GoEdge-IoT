/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: locate_event 工具 —— 在历史时序里定位「状态跃变」时刻（停止/启动/跳闸等）。
*
*       用户要「画停止前后各 10 分钟的电流曲线」但没给停止时刻时，模型不应反问用户，
*       而应先调本工具从数据里找到电流跌到 0 的时刻。返回体直接带好
*       windowStart / windowEnd（锚点前后各 N 分钟），模型原样传给 query_ts_data
*       即可，避免模型自己做时间加减引入误差。
*
*       本工具只读：复用 query_ts_data 的分页取数 + 数值化链路，不写任何数据。
*       搜索跨度限制 3 天（要拉原始样本，31 天大窗口会超采集器超时）。
 */
package agent

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"ai/internal/repo/collector"
)

// Tool_Locate_Event 事件定位工具名（计入 AGENT.max_tool_rounds）。
const Tool_Locate_Event = "locate_event"

const (
	// locate_max_span 定位搜索最大跨度：采集器分页在内存完成，每次翻页都会重扫整个区间，
	// 密集点位（1s 采样）翻页过多会撞超时；24h 配合大页 + 提前停止可在超时内完成。
	locate_max_span     = 24 * time.Hour
	locate_default_span = 6 * time.Hour // 未给时间时的默认搜索窗口
	// locate_page_size 单页样本数：采集器的分页是内存切片，页越大重复扫描越少。
	locate_page_size = 5000
	// locate_max_samples 翻页保险，防止超大区间无限翻页（真正约束是 AGENT.tool_timeout）。
	locate_max_samples = 200000
)

// Locate_Event_Args 模型传入的参数。
type Locate_Event_Args struct {
	Tag           string  `json:"tag"`
	StartTime     string  `json:"startTime"`
	EndTime       string  `json:"endTime"`
	Threshold     float64 `json:"threshold"`
	Direction     string  `json:"direction"`
	Limit         int     `json:"limit"`
	WindowMinutes int     `json:"windowMinutes"`
}

// Locate_Event 一次状态跃变。
type Locate_Event struct {
	Time        string  `json:"time"`        // 跃变时刻（精度受 resolutionSec 限制）
	Prev        float64 `json:"prev"`        // 跃变前一个样本值
	Curr        float64 `json:"curr"`        // 跃变后一个样本值
	WindowStart string  `json:"windowStart"` // 事件前 N 分钟（ISO8601，可直接传给 query_ts_data）
	WindowEnd   string  `json:"windowEnd"`   // 事件后 N 分钟
	OffsetSec   int     `json:"offsetSec"`   // 事件相对搜索结束时刻的秒数（越小越新）
}

// Locate_Event_Result locate_event 返回体。
// 无跃变时带 FallbackStart/FallbackEnd（以搜索结束时刻为锚的最近 1 小时），
// 模型可直接用该窗口查数据画参考图，避免空手而归。
type Locate_Event_Result struct {
	Tag           string         `json:"tag"`
	Threshold     float64        `json:"threshold"`
	Direction     string         `json:"direction"`
	Range         TS_Range       `json:"range"`
	SampleCount   int            `json:"sampleCount"`
	ResolutionSec int            `json:"resolutionSec"`         // 中位采样间隔（事件时刻精度）
	ScannedFrom   string         `json:"scannedFrom,omitempty"` // 实际扫描到的最早时刻（截断时晚于 range.start）
	Truncated     bool           `json:"truncated,omitempty"`   // true=样本上限或超时截断，未覆盖整个区间
	Events        []Locate_Event `json:"events"`
	FallbackStart string         `json:"fallbackStart,omitempty"` // 无事件时的参考查询窗口
	FallbackEnd   string         `json:"fallbackEnd,omitempty"`
	Note          string         `json:"note,omitempty"`
}

// run_locate_event 定位状态跃变时刻。
func run_locate_event(ctx context.Context, rawArgs string) (any, error) {
	var args Locate_Event_Args
	if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
		return nil, tool_error(Err_Code_Invalid_Argument, "参数不是合法 JSON：%v", err)
	}

	tag := strings.TrimSpace(args.Tag)
	if tag == "" {
		return nil, tool_error(Err_Code_Invalid_Argument, "tag 不能为空")
	}

	direction := strings.ToLower(strings.TrimSpace(args.Direction))
	if direction == "" {
		direction = "drop"
	}
	if direction != "drop" && direction != "rise" {
		return nil, tool_error(Err_Code_Invalid_Argument, "direction 仅支持 drop / rise")
	}

	// 1) Tag 必须与字典精确相等（与 query_ts_data 同口径）
	dict, err := collector.Tag_Dict(ctx)
	if err != nil {
		return nil, map_collector_error(err)
	}
	exists := false
	for _, p := range dict {
		if p.Tag == tag {
			exists = true
			break
		}
	}
	if !exists {
		te := tool_error(Err_Code_Tag_Not_Found, "点位 %s 不存在，请用 get_tag_dict 确认精确 Tag", tag)
		te.Candidates = suggest_tags(dict, tag, 5)
		return nil, te
	}

	// 2) 时间区间：默认最近 6 小时；跨度过大直接拒绝（原始样本分页扛不住）
	now := time.Now()
	end := now
	start := now.Add(-locate_default_span)
	if s := strings.TrimSpace(args.StartTime); s != "" {
		v, ok := parse_time_arg(s)
		if !ok {
			return nil, tool_error(Err_Code_Invalid_Argument, "startTime 不是合法时间：%s（要求 ISO8601，如 2026-12-06T08:00:00+08:00）", s)
		}
		start = v
	}
	if s := strings.TrimSpace(args.EndTime); s != "" {
		v, ok := parse_time_arg(s)
		if !ok {
			return nil, tool_error(Err_Code_Invalid_Argument, "endTime 不是合法时间：%s（要求 ISO8601，如 2026-12-06T12:00:00+08:00）", s)
		}
		end = v
	}
	if !start.Before(end) {
		return nil, tool_error(Err_Code_Invalid_Argument, "startTime 必须早于 endTime")
	}
	if end.After(now.Add(future_tolerance)) {
		return nil, tool_error(Err_Code_Invalid_Argument, "endTime 不能晚于当前时间")
	}
	if end.Sub(start) > locate_max_span {
		return nil, tool_error(Err_Code_Invalid_Argument, "事件定位搜索跨度不能超过 24 小时：先对最近 6~12 小时定位；若事件更早，按用户给出的日期分段（每段≤24小时）查")
	}

	window := args.WindowMinutes
	if window <= 0 {
		window = 10
	}
	if window > 120 {
		window = 120
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 3
	}
	if limit > 10 {
		limit = 10
	}

	// 3) 从新到旧分页扫描，凑满 limit 个跃变立即停止（避免整区间全量拉取）
	scan, err := scan_state_events(ctx, tag, start, end, args.Threshold, direction, window, limit)
	if err != nil {
		return nil, map_collector_error(err)
	}
	if scan.Scanned == 0 {
		return nil, tool_error(Err_Code_No_Data, "区间 %s ~ %s 内没有 %s 的有效数据",
			start.Local().Format("2006-01-02 15:04:05"), end.Local().Format("2006-01-02 15:04:05"), tag)
	}

	// 4) 组装结果
	res := &Locate_Event_Result{
		Tag:           tag,
		Threshold:     args.Threshold,
		Direction:     direction,
		Range:         TS_Range{Start: start.Local().Format(time.RFC3339), End: end.Local().Format(time.RFC3339)},
		SampleCount:   scan.Scanned,
		ResolutionSec: int(median_delta(scan.Deltas).Seconds()),
		Events:        scan.Events,
		Truncated:     scan.Truncated,
	}
	if !scan.OldestScanned.IsZero() {
		res.ScannedFrom = scan.OldestScanned.Local().Format(time.RFC3339)
	}
	if len(res.Events) == 0 {
		// 无事件时给出现成的参考窗口（以搜索终点为锚的最近 1 小时），
		// 模型直接拿去查数据画图，不再需要自己算时间或只说「将改查」。
		fbStart := end.Add(-time.Hour)
		if fbStart.Before(start) {
			fbStart = start
		}
		res.FallbackStart = fbStart.Local().Format(time.RFC3339)
		res.FallbackEnd = end.Local().Format(time.RFC3339)
		res.Note = "区间内未发现跃变。用户明确要图时必须继续：用 fallbackStart/fallbackEnd 调 query_ts_data（interval=1m）并 render_chart 画参考曲线，正文说明未发现停止事件；禁止只回复「将改查」而不调工具。"
		if res.Truncated {
			res.Note = "数据量过大、仅扫描到 " + res.ScannedFrom + "（未覆盖整个区间）且未发现跃变；若用户指明更早时段，把 endTime 设为 " + res.ScannedFrom + " 再调一次本工具。" + res.Note
		}
	} else {
		res.Note = "把 windowStart/windowEnd 原样传给 query_ts_data（interval=1m），成功后再调 render_chart 画图；正文说明定位到的时刻与前后值。"
		if res.Truncated {
			res.Note += "注意：本次仅扫描到 " + res.ScannedFrom + "，更早时段未覆盖。"
		}
	}
	if res.ResolutionSec > 120 {
		res.Note += "注意：该点位采样间隔较大（约 " + strconv.Itoa(res.ResolutionSec) + " 秒），事件时刻精度受此限制。"
	}
	return res, nil
}

// locate_scan 一次流式扫描的产出。
type locate_scan struct {
	Events        []Locate_Event // 时间倒序，最多 limit 个
	Scanned       int
	OldestScanned time.Time // 已扫描到的最早样本时刻
	Truncated     bool      // 样本上限或超时截断，未覆盖到 start
	Deltas        []time.Duration
}

// scan_state_events 从新到旧分页扫描，凑满 limit 个跃变立即停止。
// 采集器按时间倒序返回（Influx sort desc），page 1 是最新一页；
// 跨页边界用上一页最老样本与当前页最新样本补一对，避免漏判或重复。
func scan_state_events(ctx context.Context, tag string, start, end time.Time,
	threshold float64, direction string, windowMin, limit int) (locate_scan, error) {

	var out locate_scan
	out.Events = make([]Locate_Event, 0, limit)
	var prevOldest *num_sample

	for page := 1; ; page++ {
		if ctx.Err() != nil {
			out.Truncated = true // 超时：已扫到的部分结果仍可交付
			break
		}
		if out.Scanned >= locate_max_samples {
			out.Truncated = true
			break
		}

		resp, err := collector.History_Query(ctx, tag, start, end, page, locate_page_size)
		if err != nil {
			if out.Scanned > 0 {
				out.Truncated = true
				break
			}
			return out, err
		}

		// 采集器倒序 → 反转成升序，并只保留区间内可转数值的样本
		asc := make([]num_sample, 0, len(resp.Data)+1)
		if prevOldest != nil {
			asc = append(asc, *prevOldest)
		}
		cur := make([]num_sample, 0, len(resp.Data))
		for i := len(resp.Data) - 1; i >= 0; i-- {
			s := resp.Data[i]
			if s.Time.Before(start) || s.Time.After(end) {
				continue
			}
			v, ok := to_float(s.Value)
			if !ok {
				continue
			}
			cur = append(cur, num_sample{t: s.Time, v: v})
		}
		if len(cur) == 0 {
			if len(resp.Data) == 0 {
				break
			}
			continue // 本页全是非数值样本，继续翻页
		}

		for i := 1; i < len(cur) && len(out.Deltas) < 1000; i++ {
			out.Deltas = append(out.Deltas, cur[i].t.Sub(cur[i-1].t))
		}
		out.Scanned += len(cur)
		oldest := cur[0]
		prevOldest = &oldest
		out.OldestScanned = oldest.t

		asc = append(asc, cur...)
		events := find_state_events(asc, threshold, direction, windowMin, limit, end)
		need := limit - len(out.Events)
		if len(events) > need {
			events = events[:need] // 时间倒序，保留最新的
		}
		out.Events = append(out.Events, events...)
		if len(out.Events) >= limit {
			break
		}

		if len(resp.Data) < locate_page_size {
			break // 已到最早一页
		}
		if resp.Total > 0 && int64(page*locate_page_size) >= resp.Total {
			break
		}
	}
	return out, nil
}

// median_delta 采样间隔中位数；无数据时返回 0。
func median_delta(d []time.Duration) time.Duration {
	if len(d) == 0 {
		return 0
	}
	cp := append([]time.Duration(nil), d...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	return cp[len(cp)/2]
}

// find_state_events 扫描相邻样本找跃变，返回最近 limit 个（时间倒序）。
//   - drop：prev >= threshold 且 cur < threshold（停止/掉线）
//   - rise：prev < threshold 且 cur >= threshold（启动）
//
// 事件时刻取跃变后的样本时刻（数据已经变化的那一刻），并基于 end 计算新旧偏移。
func find_state_events(samples []num_sample, threshold float64, direction string, windowMin, limit int, end time.Time) []Locate_Event {
	const layout = time.RFC3339
	out := make([]Locate_Event, 0, limit)
	for i := 1; i < len(samples); i++ {
		prev, cur := samples[i-1], samples[i]
		hit := false
		if direction == "rise" {
			hit = prev.v < threshold && cur.v >= threshold
		} else {
			hit = prev.v >= threshold && cur.v < threshold
		}
		if !hit {
			continue
		}
		span := time.Duration(windowMin) * time.Minute
		// 统一转本地时区：采集器样本 t 可能是 UTC，直接 Format 会输出 Z 时刻，
		// 与 query_ts_data 的 +08:00 窗口不一致，模型转述会差 8 小时。
		eventAt := cur.t.Local()
		out = append(out, Locate_Event{
			Time:        eventAt.Format(layout),
			Prev:        prev.v,
			Curr:        cur.v,
			WindowStart: eventAt.Add(-span).Format(layout),
			WindowEnd:   eventAt.Add(span).Format(layout),
			OffsetSec:   int(end.Sub(cur.t).Seconds()),
		})
	}

	// 取最近 limit 个（扫描是时间正序，从尾部取）
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	// 反转成时间倒序：events[0] 为最近一次
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}
