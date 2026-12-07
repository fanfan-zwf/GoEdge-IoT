/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: query_ts_data 工具实现 —— 精确 Tag + 绝对时间区间的历史时序查询与聚合。
*
*       取数：采集器 /history/data/query 返回倒序、无聚合的原始样本，按 pageSize 分页
*       直到 total 或 COLLECTOR.max_samples（默认 2 万条）上限；随后升序重排、
*       按 (时间, 字段) 去重，再在进程内计算统计量与降采样序列。
*
*       校验顺序与设计文档一致：tag 精确存在 → start<end → end<=now+1min
*       → 跨度<=31 天 → interval>=1m。任一不满足都以 Tool_Error 回传模型。
*
*       返回给模型的始终是聚合结果（统计量 + 最多 200 点序列），
*       绝不把两万条原始样本塞进上下文。
 */
package agent

import (
	"ai/internal/config"
	"ai/internal/repo/collector"

	"context"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	max_query_span    = 31 * 24 * time.Hour // 单次查询最大跨度
	max_series_points = 200                 // 序列最多返回点数
	future_tolerance  = time.Minute         // endTime 允许超前当前时间的容差
)

// TS_Result query_ts_data 的返回结构。
// Start / End 不参与序列化，供 Agent 回写会话的 last_tag / last_range_*。
// TraceID 在落轨迹后回填（模型调 render_chart 时引用）；Chart 是画图用的降采样曲线，
// 只落 ai_tool_trace.series_json，永不进模型上下文（故 json:"-"）。
type TS_Result struct {
	Tag           string            `json:"tag"`
	TraceID       uint64            `json:"traceId,omitempty"`
	Unit          string            `json:"unit"`
	Range         TS_Range          `json:"range"`
	Agg           string            `json:"agg"`
	Max           float64           `json:"max"`
	MaxAt         string            `json:"maxAt"`
	Min           float64           `json:"min"`
	MinAt         string            `json:"minAt"`
	Avg           float64           `json:"avg"`
	Sum           float64           `json:"sum"`
	SampleCount   int               `json:"sampleCount"`
	Threshold     *float64          `json:"threshold,omitempty"`
	OverThreshold *TS_OverThreshold `json:"overThreshold,omitempty"`
	Quality       TS_Quality        `json:"quality"`
	Series        []TS_Point        `json:"series,omitempty"`

	Start time.Time     `json:"-"`
	End   time.Time     `json:"-"`
	Chart *Chart_Series `json:"-"` // 绘图数据（降采样后），随轨迹落 series_json
}

// TS_Range 查询区间（回显给模型，便于自检是否理解对了时间）。
type TS_Range struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// TS_OverThreshold 超阈值统计。
type TS_OverThreshold struct {
	Count       int     `json:"count"`       // 超限样本数
	DurationSec float64 `json:"durationSec"` // 累计超限时长（相邻超限样本间隔累加）
	FirstAt     string  `json:"firstAt,omitempty"`
}

// TS_Quality 数据质量：缺失率按采样间隔估算，valid=false 时模型应提示数据可能不完整。
type TS_Quality struct {
	MissingRate float64 `json:"missingRate"`
	Valid       bool    `json:"valid"`
	NonNumeric  int     `json:"nonNumeric"`
}

// TS_Point 降采样序列的一个点。
type TS_Point struct {
	Time  string  `json:"time"`
	Value float64 `json:"value"`
}

// num_sample 数值化后的样本（升序）。
type num_sample struct {
	t time.Time
	v float64
}

// run_query_ts_data 查询历史时序并聚合。
func run_query_ts_data(ctx context.Context, rawArgs string) (any, error) {
	var args struct {
		Tag       string   `json:"tag"`
		StartTime string   `json:"startTime"`
		EndTime   string   `json:"endTime"`
		Agg       string   `json:"agg"`
		Threshold *float64 `json:"threshold"`
		Interval  string   `json:"interval"`
	}
	if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
		return nil, tool_error(Err_Code_Invalid_Argument, "参数不是合法 JSON：%v", err)
	}

	tag := strings.TrimSpace(args.Tag)
	if tag == "" {
		return nil, tool_error(Err_Code_Invalid_Argument, "tag 不能为空")
	}

	agg := strings.ToLower(strings.TrimSpace(args.Agg))
	if agg == "" {
		agg = "avg"
	}
	if !valid_agg(agg) {
		return nil, tool_error(Err_Code_Invalid_Argument, "agg 仅支持 raw/avg/max/min/sum/count")
	}

	var interval time.Duration
	if s := strings.TrimSpace(args.Interval); s != "" {
		d, ok := parse_interval(s)
		if !ok {
			return nil, tool_error(Err_Code_Invalid_Argument, "interval 仅支持 1m/5m/15m/1h/1d")
		}
		interval = d
	}

	// 1) Tag 必须与字典精确相等，避免模型拼错后拿到别的点位数据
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

	// 2) 时间区间校验
	start, ok := parse_time_arg(args.StartTime)
	if !ok {
		return nil, tool_error(Err_Code_Invalid_Argument, "startTime 不是合法时间：%s（要求 ISO8601，如 2026-12-06T00:00:00+08:00）", args.StartTime)
	}
	end, ok := parse_time_arg(args.EndTime)
	if !ok {
		return nil, tool_error(Err_Code_Invalid_Argument, "endTime 不是合法时间：%s（要求 ISO8601，如 2026-12-06T23:59:59+08:00）", args.EndTime)
	}
	if !start.Before(end) {
		return nil, tool_error(Err_Code_Invalid_Argument, "startTime 必须早于 endTime")
	}
	if end.After(time.Now().Add(future_tolerance)) {
		return nil, tool_error(Err_Code_Invalid_Argument, "endTime 不能晚于当前时间")
	}
	if end.Sub(start) > max_query_span {
		return nil, tool_error(Err_Code_Invalid_Argument, "查询跨度不能超过 31 天，请缩小时间区间或分段查询")
	}

	// 3) 分页取原始样本
	raw, err := fetch_samples(ctx, tag, start, end)
	if err != nil {
		return nil, map_collector_error(err)
	}

	// 4) 数值化 + 升序 + 去重
	samples, nonNumeric := convert_samples(raw, start, end)
	if len(samples) == 0 {
		return nil, tool_error(Err_Code_No_Data, "区间 %s ~ %s 内没有 %s 的有效数据",
			start.Local().Format("2006-01-02 15:04:05"), end.Local().Format("2006-01-02 15:04:05"), tag)
	}

	// 5) 统计量
	out := build_ts_result(tag, start, end, agg, args.Threshold, samples, nonNumeric)

	// 6) 趋势序列：agg=raw 或显式给了 interval 才返回
	if agg == "raw" || interval > 0 {
		if interval <= 0 {
			interval = choose_interval(end.Sub(start))
		}
		if interval < time.Minute {
			interval = time.Minute
		}
		series := build_series(samples, interval, agg)
		for len(series) > max_series_points && interval < 365*24*time.Hour {
			interval *= 2
			series = build_series(samples, interval, agg)
		}
		out.Series = series
	}

	// 7) 绘图曲线：与模型摘要同源（同一份 samples），降采样后只落数据库
	out.Chart = build_chart_series(samples, start, end, agg, args.Threshold)

	return out, nil
}

// fetch_samples 分页拉取原始样本，最多 COLLECTOR.max_samples 条。
func fetch_samples(ctx context.Context, tag string, start, end time.Time) ([]collector.History_Sample, error) {
	pageSize := config.Config.COLLECTOR.PageSize
	maxSamples := config.Config.COLLECTOR.MaxSamples
	if pageSize <= 0 {
		pageSize = 1000
	}
	if maxSamples <= 0 {
		maxSamples = 20000
	}

	all := make([]collector.History_Sample, 0, pageSize)
	for page := 1; ; page++ {
		resp, err := collector.History_Query(ctx, tag, start, end, page, pageSize)
		if err != nil {
			return nil, err
		}
		if len(resp.Data) == 0 {
			break
		}
		all = append(all, resp.Data...)
		if len(all) >= maxSamples {
			break
		}
		// total 是区间内全量条数：拉满或翻完即停，避免空转一页
		if resp.Total > 0 && int64(len(all)) >= resp.Total {
			break
		}
		if ctx.Err() != nil {
			break
		}
	}
	if len(all) > maxSamples {
		all = all[:maxSamples]
	}
	return all, nil
}

// convert_samples 转数值样本：bool / 非数值字符串计入 nonNumeric，时间越界与重复样本丢弃。
func convert_samples(raw []collector.History_Sample, start, end time.Time) ([]num_sample, int) {
	samples := make([]num_sample, 0, len(raw))
	nonNumeric := 0
	seen := make(map[string]struct{}, len(raw))

	for _, s := range raw {
		if s.Time.Before(start) || s.Time.After(end) {
			continue
		}
		key := s.Time.Format(time.RFC3339Nano) + "|" + s.Field
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}

		v, ok := to_float(s.Value)
		if !ok {
			nonNumeric++
			continue
		}
		samples = append(samples, num_sample{t: s.Time, v: v})
	}

	sort.SliceStable(samples, func(i, j int) bool { return samples[i].t.Before(samples[j].t) })
	return samples, nonNumeric
}

// build_ts_result 计算极值 / 均值 / 阈值统计 / 数据质量。
func build_ts_result(tag string, start, end time.Time, agg string, threshold *float64,
	samples []num_sample, nonNumeric int) *TS_Result {

	maxV, minV := samples[0].v, samples[0].v
	maxAt, minAt := samples[0].t, samples[0].t
	sum := 0.0
	for _, s := range samples {
		sum += s.v
		if s.v > maxV {
			maxV, maxAt = s.v, s.t
		}
		if s.v < minV {
			minV, minAt = s.v, s.t
		}
	}

	estInterval := estimate_interval(samples)
	missingRate := 0.0
	if estInterval > 0 {
		expected := float64(end.Sub(start)) / float64(estInterval)
		if expected > 0 {
			missingRate = 1 - float64(len(samples))/expected
		}
	}
	if missingRate < 0 {
		missingRate = 0
	}
	if missingRate > 1 {
		missingRate = 1
	}

	out := &TS_Result{
		Tag:         tag,
		Unit:        "",
		Range:       TS_Range{Start: start.Local().Format("2006-01-02 15:04:05"), End: end.Local().Format("2006-01-02 15:04:05")},
		Agg:         agg,
		Max:         round4(maxV),
		MaxAt:       maxAt.Local().Format("2006-01-02 15:04:05"),
		Min:         round4(minV),
		MinAt:       minAt.Local().Format("2006-01-02 15:04:05"),
		Avg:         round4(sum / float64(len(samples))),
		Sum:         round4(sum),
		SampleCount: len(samples),
		Quality: TS_Quality{
			MissingRate: round4(missingRate),
			Valid:       len(samples) >= 2 && missingRate <= 0.5,
			NonNumeric:  nonNumeric,
		},
		Start: start,
		End:   end,
	}

	if threshold != nil {
		out.Threshold = threshold
		out.OverThreshold = over_threshold_stats(samples, *threshold, estInterval)
	}
	return out
}

// over_threshold_stats 统计超限样本数、累计时长与首次出现时间。
// 时长口径：相邻两个超限样本的间隔累加；首个超限点按与前一样本的间隔估算，
// 没有前一样本时用中位采样间隔估算。
func over_threshold_stats(samples []num_sample, threshold float64, estInterval time.Duration) *TS_OverThreshold {
	stat := &TS_OverThreshold{}
	prevOver := -1
	for i, s := range samples {
		if s.v <= threshold {
			prevOver = -1
			continue
		}
		if stat.Count == 0 {
			stat.FirstAt = s.t.Local().Format("2006-01-02 15:04:05")
		}
		stat.Count++
		switch {
		case prevOver >= 0:
			stat.DurationSec += s.t.Sub(samples[prevOver].t).Seconds()
		case i > 0:
			stat.DurationSec += s.t.Sub(samples[i-1].t).Seconds()
		default:
			stat.DurationSec += estInterval.Seconds()
		}
		prevOver = i
	}
	stat.DurationSec = round2(stat.DurationSec)
	return stat
}

// estimate_interval 相邻样本间隔的中位数，作为采样间隔估计。
func estimate_interval(samples []num_sample) time.Duration {
	if len(samples) < 2 {
		return 0
	}
	diffs := make([]int64, 0, len(samples)-1)
	for i := 1; i < len(samples); i++ {
		if d := samples[i].t.Sub(samples[i-1].t); d > 0 {
			diffs = append(diffs, int64(d))
		}
	}
	if len(diffs) == 0 {
		return 0
	}
	sort.Slice(diffs, func(i, j int) bool { return diffs[i] < diffs[j] })
	return time.Duration(diffs[len(diffs)/2])
}

// ======== 降采样 ========

// agg_bucket 一个时间桶的累加器。
type agg_bucket struct {
	t     time.Time
	sum   float64
	count int
	max   float64
	min   float64
}

// build_series 按桶聚合（agg=raw 时按均值），桶内按 agg 计算代表值。
func build_series(samples []num_sample, interval time.Duration, agg string) []TS_Point {
	buckets := make(map[int64]*agg_bucket, 64)
	order := make([]int64, 0, 64)

	for _, s := range samples {
		bt := bucket_start(s.t, interval)
		key := bt.Unix()
		b, ok := buckets[key]
		if !ok {
			b = &agg_bucket{t: bt, max: s.v, min: s.v}
			buckets[key] = b
			order = append(order, key)
		}
		b.sum += s.v
		b.count++
		if s.v > b.max {
			b.max = s.v
		}
		if s.v < b.min {
			b.min = s.v
		}
	}

	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	out := make([]TS_Point, 0, len(order))
	for _, key := range order {
		b := buckets[key]
		out = append(out, TS_Point{
			Time:  b.t.Local().Format("2006-01-02 15:04:05"),
			Value: round4(bucket_value(b, agg)),
		})
	}
	return out
}

// bucket_value 桶代表值：max/min/sum/count 按语义，其余（raw/avg）用均值。
func bucket_value(b *agg_bucket, agg string) float64 {
	switch agg {
	case "max":
		return b.max
	case "min":
		return b.min
	case "sum":
		return b.sum
	case "count":
		return float64(b.count)
	}
	return b.sum / float64(b.count)
}

// bucket_start 桶起点：小于 1 天按绝对时间截断；1 天及以上按本地日界对齐。
func bucket_start(t time.Time, interval time.Duration) time.Time {
	if interval < 24*time.Hour {
		return t.Truncate(interval)
	}

	days := int(interval / (24 * time.Hour))
	if days <= 1 {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	}
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	epochDay := day.Unix() / 86400
	aligned := epochDay - epochDay%int64(days)
	return time.Unix(aligned*86400, 0).In(t.Location())
}

// choose_interval 按跨度选一个整齐的初始间隔，保证桶数接近但不超过 200。
func choose_interval(span time.Duration) time.Duration {
	target := span / max_series_points
	for _, c := range []time.Duration{
		time.Minute, 5 * time.Minute, 15 * time.Minute,
		time.Hour, 6 * time.Hour, 24 * time.Hour, 7 * 24 * time.Hour,
	} {
		if c >= target {
			return c
		}
	}
	return 30 * 24 * time.Hour
}

// ======== 参数与错误映射 ========

// valid_agg 聚合方式白名单。
func valid_agg(agg string) bool {
	switch agg {
	case "raw", "avg", "max", "min", "sum", "count":
		return true
	}
	return false
}

// parse_interval 降采样间隔白名单（最小 1m）。
func parse_interval(s string) (time.Duration, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1m":
		return time.Minute, true
	case "5m":
		return 5 * time.Minute, true
	case "15m":
		return 15 * time.Minute, true
	case "1h":
		return time.Hour, true
	case "1d":
		return 24 * time.Hour, true
	}
	return 0, false
}

// parse_time_arg 放宽时间解析：RFC3339 / "2006-01-02 15:04:05" / "2006-01-02"，
// 无时区的按服务器本地时区理解。
func parse_time_arg(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// map_collector_error 采集服务错误 → 工具业务错误（回传模型，不中断对话）。
func map_collector_error(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, collector.ErrNotConfigured) {
		return tool_error(Err_Code_Collector_Not_Configured, "未配置采集服务只读凭证，暂时无法查询点位与历史数据")
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return tool_error(Err_Code_Upstream_Timeout, "采集服务响应超时，请稍后重试或缩小查询范围")
	}

	var ce *collector.Error
	if errors.As(err, &ce) {
		switch ce.Status {
		case 401, 403:
			return tool_error(Err_Code_Collector_Denied, "采集服务拒绝访问（AK 未授权只读主题）：%s", ce.Msg)
		}
		return tool_error(Err_Code_Query_Failed, "采集服务返回错误：%s", ce.Msg)
	}
	return tool_error(Err_Code_Query_Failed, "查询采集服务失败：%v", err)
}

// to_float Value 转 float64；bool / 非数值字符串视为非数值样本。
func to_float(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f, true
		}
	case string:
		// 采集器偶发把数值写成字符串，仍然尝试解析；"true"/"false" 等按非数值处理
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
			return f, true
		}
	}
	return 0, false
}

// round2 / round4 保留 2 / 4 位小数，避免浮点尾巴进模型上下文。
func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
