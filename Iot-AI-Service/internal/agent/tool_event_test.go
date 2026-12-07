package agent

import (
	"testing"
	"time"
)

// make_samples_v 按给定数值序列生成样本（1 分钟间隔）。
func make_samples_v(start time.Time, values []float64) []num_sample {
	out := make([]num_sample, 0, len(values))
	for i, v := range values {
		out = append(out, num_sample{t: start.Add(time.Duration(i) * time.Minute), v: v})
	}
	return out
}

// TestFindStateEventsDrop 电流从运行值跌到 0：只应在穿越阈值的那一步触发一次。
func TestFindStateEventsDrop(t *testing.T) {
	start := chart_test_start()
	samples := make_samples_v(start, []float64{10, 10, 10, 0.2, 0, 0})

	events := find_state_events(samples, 0.5, "drop", 10, 3, start.Add(5*time.Minute))
	if len(events) != 1 {
		t.Fatalf("应只有 1 次停止事件: got=%d", len(events))
	}
	e := events[0]
	wantTime := start.Add(3 * time.Minute).Format(time.RFC3339)
	if e.Time != wantTime {
		t.Errorf("事件时刻错误: got=%s want=%s", e.Time, wantTime)
	}
	if e.Prev != 10 || e.Curr != 0.2 {
		t.Errorf("前后值错误: prev=%v curr=%v", e.Prev, e.Curr)
	}
	if e.WindowStart != start.Add(-7*time.Minute).Format(time.RFC3339) ||
		e.WindowEnd != start.Add(13*time.Minute).Format(time.RFC3339) {
		t.Errorf("窗口错误: %s ~ %s", e.WindowStart, e.WindowEnd)
	}
}

// TestFindStateEventsRise 启动：升到恰好阈值即算启动（≥threshold）。
func TestFindStateEventsRise(t *testing.T) {
	start := chart_test_start()
	samples := make_samples_v(start, []float64{0, 0, 0.5, 8, 9})

	events := find_state_events(samples, 0.5, "rise", 5, 3, start.Add(4*time.Minute))
	if len(events) != 1 {
		t.Fatalf("应只有 1 次启动事件: got=%d", len(events))
	}
	wantTime := start.Add(2 * time.Minute).Format(time.RFC3339)
	if events[0].Time != wantTime {
		t.Errorf("事件时刻错误: got=%s want=%s", events[0].Time, wantTime)
	}
	if events[0].WindowStart != start.Add(-3*time.Minute).Format(time.RFC3339) {
		t.Errorf("窗口起点错误: %s", events[0].WindowStart)
	}
}

// TestFindStateEventsLimitNewestFirst 多次跃变取最近 limit 个、时间倒序。
func TestFindStateEventsLimitNewestFirst(t *testing.T) {
	start := chart_test_start()
	samples := make_samples_v(start, []float64{10, 0, 10, 0, 10, 0})

	events := find_state_events(samples, 0.5, "drop", 10, 2, start.Add(5*time.Minute))
	if len(events) != 2 {
		t.Fatalf("应返回最近 2 次: got=%d", len(events))
	}
	// 倒序：events[0] 是最新的（最后一个 0 在 index 5）
	if events[0].Time != start.Add(5*time.Minute).Format(time.RFC3339) {
		t.Errorf("events[0] 应为最近一次: got=%s", events[0].Time)
	}
	if events[1].Time != start.Add(3*time.Minute).Format(time.RFC3339) {
		t.Errorf("events[1] 应为倒数第二次: got=%s", events[1].Time)
	}
}

// TestFindStateEventsBoundary cur == threshold 不算跌破（严格小于才触发）。
func TestFindStateEventsBoundary(t *testing.T) {
	start := chart_test_start()
	samples := make_samples_v(start, []float64{10, 0.5, 0.4})

	events := find_state_events(samples, 0.5, "drop", 10, 5, start.Add(2*time.Minute))
	if len(events) != 1 {
		t.Fatalf("只应在 0.5→0.4 时触发: got=%d", len(events))
	}
	if events[0].Time != start.Add(2*time.Minute).Format(time.RFC3339) {
		t.Errorf("边界触发时刻错误: %s", events[0].Time)
	}
}

// TestFindStateEventsNone 无跃变时返回空，不得编造。
func TestFindStateEventsNone(t *testing.T) {
	start := chart_test_start()
	samples := make_samples_v(start, []float64{10, 11, 12, 10})

	if events := find_state_events(samples, 0.5, "drop", 10, 3, start.Add(3*time.Minute)); len(events) != 0 {
		t.Fatalf("不应有事件: got=%d", len(events))
	}
}
