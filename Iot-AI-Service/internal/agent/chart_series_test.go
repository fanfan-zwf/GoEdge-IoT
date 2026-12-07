package agent

import (
	"testing"
	"time"

	"ai/internal/config"
)

// chart_test_start 固定起点，避免依赖真实时间。
func chart_test_start() time.Time {
	return time.Date(2026, 12, 7, 0, 0, 0, 0, time.Local)
}

// make_samples 按固定间隔生成样本（count 个点）。
func make_samples(start time.Time, step time.Duration, count int) []num_sample {
	out := make([]num_sample, 0, count)
	for i := 0; i < count; i++ {
		out = append(out, num_sample{t: start.Add(time.Duration(i) * step), v: float64(i)})
	}
	return out
}

// TestBuildChartSeriesBasic 正常曲线：不降采样、ISO 时间、点数与间隔正确。
func TestBuildChartSeriesBasic(t *testing.T) {
	start := chart_test_start()
	samples := make_samples(start, time.Minute, 10)
	s := build_chart_series(samples, start, start.Add(10*time.Minute), "raw", nil)
	if s == nil {
		t.Fatal("曲线不应为空")
	}
	if s.Downsampled {
		t.Error("10 个点不应降采样")
	}
	if s.PointCount != 10 || len(s.X) != len(s.Y) {
		t.Fatalf("点数错误: got=%d x=%d y=%d", s.PointCount, len(s.X), len(s.Y))
	}
	if s.Interval != "1m" {
		t.Errorf("采样间隔错误: got=%s want=1m", s.Interval)
	}
	if _, err := time.Parse(time.RFC3339, s.X[0]); err != nil {
		t.Errorf("x 必须是 ISO8601: %v", err)
	}
}

// TestBuildChartSeriesGap 缺数区间插 null 断点，绝不补 0。
func TestBuildChartSeriesGap(t *testing.T) {
	start := chart_test_start()
	samples := make_samples(start, time.Minute, 5)
	// 中间缺一段：再追加一个 20 分钟后的点
	samples = append(samples, num_sample{t: start.Add(25 * time.Minute), v: 42})

	s := build_chart_series(samples, start, start.Add(26*time.Minute), "raw", nil)
	if s == nil {
		t.Fatal("曲线不应为空")
	}
	if len(s.X) != len(samples)+1 {
		t.Fatalf("应插入 1 个断点: got x=%d want=%d", len(s.X), len(samples)+1)
	}
	has_null := false
	for _, v := range s.Y {
		if v == nil {
			has_null = true
			break
		}
	}
	if !has_null {
		t.Error("缺数区间应有 null 断点，不能补 0")
	}
}

// TestBuildChartSeriesDownsampleKeepsPeak 超过 max_points 时降采样，但尖峰必须保留。
func TestBuildChartSeriesDownsampleKeepsPeak(t *testing.T) {
	old := config.Config.CHART.MaxPoints
	config.Config.CHART.MaxPoints = 100
	defer func() { config.Config.CHART.MaxPoints = old }()

	start := chart_test_start()
	samples := make_samples(start, time.Second, 2000)
	samples[1234].v = 9999 // 人工尖峰

	s := build_chart_series(samples, start, start.Add(2000*time.Second), "raw", nil)
	if s == nil {
		t.Fatal("曲线不应为空")
	}
	if !s.Downsampled {
		t.Fatal("2000 点应触发降采样")
	}
	if s.PointCount > 101 {
		t.Errorf("降采样后点数超限: got=%d want<=101", s.PointCount)
	}
	peak := false
	for _, v := range s.Y {
		if v != nil && *v == 9999 {
			peak = true
			break
		}
	}
	if !peak {
		t.Error("LTTB 降采样必须保留尖峰")
	}
}
