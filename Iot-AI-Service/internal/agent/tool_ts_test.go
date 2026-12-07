package agent

import (
	"testing"
	"time"

	"ai/internal/repo/collector"
)

// ts_test_start 固定起点，避免依赖真实时间。
func ts_test_start() time.Time {
	return time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local)
}

// TestConvertSamples 去重、时间越界过滤、非数值计数、按时间升序。
func TestConvertSamples(t *testing.T) {
	start := ts_test_start()
	end := start.Add(10 * time.Minute)

	raw := []collector.History_Sample{
		{Time: start.Add(2 * time.Minute), Tag: "t1", Field: "value", Value: 3.0},
		{Time: start, Tag: "t1", Field: "value", Value: "1.5"},                     // 字符串数值
		{Time: start.Add(time.Minute), Tag: "t1", Field: "value", Value: 2},        // int 也接受
		{Time: start.Add(time.Minute), Tag: "t1", Field: "value", Value: 2},        // 重复样本
		{Time: start.Add(3 * time.Minute), Tag: "t1", Field: "value", Value: true}, // bool 非数值
		{Time: start.Add(4 * time.Minute), Tag: "t1", Field: "value", Value: "abc"},
		{Time: start.Add(-time.Minute), Tag: "t1", Field: "value", Value: 9.0}, // 早于区间
		{Time: end.Add(time.Second), Tag: "t1", Field: "value", Value: 9.0},    // 晚于区间
	}

	samples, nonNumeric := convert_samples(raw, start, end)

	if len(samples) != 3 {
		t.Fatalf("样本数错误: got=%d want=3", len(samples))
	}
	if nonNumeric != 2 {
		t.Errorf("非数值计数错误: got=%d want=2", nonNumeric)
	}
	want := []float64{1.5, 2, 3}
	for i := range samples {
		if samples[i].v != want[i] {
			t.Errorf("第 %d 个样本值错误: got=%v want=%v", i, samples[i].v, want[i])
		}
		if i > 0 && !samples[i].t.After(samples[i-1].t) {
			t.Errorf("样本未按时间升序: %v", samples)
		}
	}
}

// TestBuildTSResult 极值 / 均值 / 质量统计。
func TestBuildTSResult(t *testing.T) {
	start := ts_test_start()
	end := start.Add(3 * time.Minute)

	samples := []num_sample{
		{t: start, v: 10},
		{t: start.Add(time.Minute), v: 20},
		{t: start.Add(2 * time.Minute), v: 30},
	}

	res := build_ts_result("1#泵频率", start, end, "avg", nil, samples, 1)

	if res.Max != 30 || res.Min != 10 || res.Avg != 20 || res.Sum != 60 {
		t.Errorf("聚合值错误: %+v", res)
	}
	if res.MaxAt != "2026-12-07 10:02:00" || res.MinAt != "2026-12-07 10:00:00" {
		t.Errorf("极值时间错误: maxAt=%q minAt=%q", res.MaxAt, res.MinAt)
	}
	if res.SampleCount != 3 || res.Quality.NonNumeric != 1 {
		t.Errorf("样本数/非数值错误: %+v", res.Quality)
	}
	if res.Quality.MissingRate != 0 || !res.Quality.Valid {
		t.Errorf("质量判断错误: %+v", res.Quality)
	}
	if res.OverThreshold != nil || res.Threshold != nil {
		t.Errorf("未传阈值不应有超限统计: %+v", res.OverThreshold)
	}
}

// TestBuildTSResult_WithThreshold 带阈值时同时产出超限统计。
func TestBuildTSResult_WithThreshold(t *testing.T) {
	start := ts_test_start()
	end := start.Add(3 * time.Minute)
	samples := []num_sample{
		{t: start, v: 10},
		{t: start.Add(time.Minute), v: 20},
		{t: start.Add(2 * time.Minute), v: 30},
	}
	threshold := 25.0

	res := build_ts_result("1#泵频率", start, end, "avg", &threshold, samples, 0)

	if res.Threshold == nil || *res.Threshold != 25 {
		t.Fatalf("阈值未回显: %+v", res.Threshold)
	}
	ot := res.OverThreshold
	if ot == nil {
		t.Fatalf("缺少超限统计")
	}
	if ot.Count != 1 || ot.DurationSec != 60 || ot.FirstAt != "2026-12-07 10:02:00" {
		t.Errorf("超限统计错误: %+v", ot)
	}
}

// TestOverThresholdStats 相邻超限间隔累加；中间回落则重新起算，首个超限点用前一样本间隔估算。
func TestOverThresholdStats(t *testing.T) {
	start := ts_test_start()
	values := []float64{10, 50, 55, 20, 60}
	samples := make([]num_sample, 0, len(values))
	for i, v := range values {
		samples = append(samples, num_sample{t: start.Add(time.Duration(i) * time.Minute), v: v})
	}

	stat := over_threshold_stats(samples, 40, time.Minute)

	if stat.Count != 3 {
		t.Errorf("超限数量错误: got=%d want=3", stat.Count)
	}
	// 60s(首个超限，按前一样本) + 60s(相邻超限) + 60s(回落后重新起算) = 180s
	if stat.DurationSec != 180 {
		t.Errorf("超限时长错误: got=%v want=180", stat.DurationSec)
	}
	if stat.FirstAt != "2026-12-07 10:01:00" {
		t.Errorf("首次超限时间错误: got=%q", stat.FirstAt)
	}
}

// TestEstimateInterval 中位间隔；样本不足返回 0。
func TestEstimateInterval(t *testing.T) {
	start := ts_test_start()
	three := []num_sample{
		{t: start, v: 1},
		{t: start.Add(time.Minute), v: 1},
		{t: start.Add(3 * time.Minute), v: 1},
	}
	if got := estimate_interval(three); got != 2*time.Minute {
		t.Errorf("中位间隔错误: got=%v want=2m", got)
	}
	if got := estimate_interval(three[:1]); got != 0 {
		t.Errorf("单样本应返回 0: got=%v", got)
	}
}

// TestBuildSeries 桶聚合：max/min/sum/count 按语义，raw/avg 用均值；桶按时间升序。
func TestBuildSeries(t *testing.T) {
	start := ts_test_start()
	samples := []num_sample{
		{t: start.Add(10 * time.Second), v: 1},
		{t: start.Add(50 * time.Second), v: 5},
		{t: start.Add(70 * time.Second), v: 3},
	}

	cases := []struct {
		agg  string
		want []float64
	}{
		{"max", []float64{5, 3}},
		{"min", []float64{1, 3}},
		{"sum", []float64{6, 3}},
		{"count", []float64{2, 1}},
		{"avg", []float64{3, 3}},
		{"raw", []float64{3, 3}},
	}
	for _, c := range cases {
		series := build_series(samples, time.Minute, c.agg)
		if len(series) != len(c.want) {
			t.Errorf("%s 桶数错误: got=%d want=%d", c.agg, len(series), len(c.want))
			continue
		}
		for i := range c.want {
			if series[i].Value != c.want[i] {
				t.Errorf("%s 第 %d 桶值错误: got=%v want=%v", c.agg, i, series[i].Value, c.want[i])
			}
		}
		if series[0].Time != "2026-12-07 10:00:00" {
			t.Errorf("%s 桶时间错误: got=%q", c.agg, series[0].Time)
		}
	}
}

// TestBucketStart 小于 1 天按绝对时间截断；≥1 天按本地日界对齐。
func TestBucketStart(t *testing.T) {
	ts := time.Date(2026, 12, 7, 15, 4, 5, 0, time.Local)

	if got := bucket_start(ts, time.Hour); !got.Equal(time.Date(2026, 12, 7, 15, 0, 0, 0, time.Local)) {
		t.Errorf("1h 桶起点错误: got=%v", got)
	}
	if got := bucket_start(ts, 24*time.Hour); !got.Equal(time.Date(2026, 12, 7, 0, 0, 0, 0, time.Local)) {
		t.Errorf("1d 桶起点错误: got=%v", got)
	}
}

// TestChooseInterval 按跨度选出「桶数接近但不超过 200」的整齐间隔。
func TestChooseInterval(t *testing.T) {
	cases := []struct {
		span time.Duration
		want time.Duration
	}{
		{100 * time.Minute, time.Minute},
		{5 * time.Hour, 5 * time.Minute},
		{48 * time.Hour, 15 * time.Minute},
		{40 * 24 * time.Hour, 6 * time.Hour},
		{365 * 24 * time.Hour, 7 * 24 * time.Hour},
		{5000 * 24 * time.Hour, 30 * 24 * time.Hour},
	}
	for _, c := range cases {
		if got := choose_interval(c.span); got != c.want {
			t.Errorf("跨度 %v 间隔错误: got=%v want=%v", c.span, got, c.want)
		}
	}
}

// TestSeriesCap 1000 个一分钟样本降采样后点数不超过 200。
func TestSeriesCap(t *testing.T) {
	start := ts_test_start()
	samples := make([]num_sample, 0, 1000)
	for i := 0; i < 1000; i++ {
		samples = append(samples, num_sample{t: start.Add(time.Duration(i) * time.Minute), v: float64(i)})
	}

	span := samples[len(samples)-1].t.Sub(samples[0].t)
	series := build_series(samples, choose_interval(span), "max")

	if len(series) > max_series_points {
		t.Errorf("序列超上限: got=%d max=%d", len(series), max_series_points)
	}
	if len(series) < 190 {
		t.Errorf("序列点数过少，间隔选得过大: got=%d", len(series))
	}
	if series[0].Value != 4 {
		t.Errorf("首个桶最大值错误: got=%v want=4", series[0].Value)
	}
}

// TestToFloat 数值转换：数值/数值字符串可用，bool 与非数值字符串拒绝。
func TestToFloat(t *testing.T) {
	ok := []any{1.5, float32(2.5), 3, int64(4), "5.5", " 6 "}
	for _, v := range ok {
		if _, got := to_float(v); !got {
			t.Errorf("应可转数值: %v(%T)", v, v)
		}
	}
	bad := []any{true, false, "abc", "", nil}
	for _, v := range bad {
		if _, got := to_float(v); got {
			t.Errorf("不应可转数值: %v(%T)", v, v)
		}
	}
}
