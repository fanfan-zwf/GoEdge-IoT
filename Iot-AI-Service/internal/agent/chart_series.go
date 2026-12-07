/*
* 日期: 2026.12.07
* 作用: 图表曲线数据的构建与降采样（ECharts 增补包）。
*
*       三条数据流严格分离：
*         ① 模型看到的聚合摘要 → ai_tool_trace.result_snapshot（约 300 token）
*         ② 图上要画的曲线点   → ai_tool_trace.series_json（≤ CHART.max_points，永不进模型上下文）
*         ③ 用户看到的结论     → 正文 + action 指令（前端按 traceId 二次取数）
*
*       降采样用 LTTB（Largest Triangle Three Buckets）而不是等间隔抽样：
*       工业曲线最重要的恰恰是尖峰，等间隔抽样会把超限的那一两个点丢掉。
*       断点（采集器重启 / 网络中断造成的缺数）在曲线中插入 null，让 ECharts 自动断线，
*       绝不补 0 —— 补 0 会在图上砸出深坑，值班员会误判“设备瞬间掉到 0”。
 */
package agent

import (
	"ai/internal/config"

	"fmt"
	"math"
	"time"
)

// Chart_Series series_json 的结构（与前端 /ai/tool/series 的响应同构）。
type Chart_Series struct {
	X           []string   `json:"x"`          // ISO8601 带时区，升序
	Y           []*float64 `json:"y"`          // 与 x 等长，缺数为 null
	Unit        string     `json:"unit"`       // 来自点位字典（当前字典无单位字段，通常为空）
	Agg         string     `json:"agg"`        // raw / avg / max / min / sum / count
	Interval    string     `json:"interval"`   // 估计采样间隔，如 1m / 5m / 1h
	Range       TS_Range   `json:"range"`      // 查询时间范围
	PointCount  int        `json:"pointCount"` // x 的实际长度
	Downsampled bool       `json:"downsampled"`
	Threshold   float64    `json:"threshold,omitempty"`
}

// build_chart_series 从数值样本构建绘图曲线。
// 点数超过 CHART.max_points 时走 LTTB；缺数区间插入 null 断点。
func build_chart_series(samples []num_sample, start, end time.Time, agg string, threshold *float64) *Chart_Series {
	if len(samples) == 0 {
		return nil
	}

	maxPoints := config.Config.CHART.MaxPoints
	if maxPoints < 10 {
		maxPoints = 800
	}

	n := len(samples)
	xs := make([]int64, n)
	ys := make([]float64, n)
	for i, s := range samples {
		xs[i] = s.t.UnixMilli()
		ys[i] = s.v
	}

	// 断点必须在降采样前基于原始分辨率检测：LTTB 后的点间距是原始间隔的数十倍，
	// 若拿降采样后的间距做判断，正常曲线会被误切成碎段。
	med := estimate_interval(samples)
	gaps := detect_gaps(xs, med)

	downsampled := false
	if n > maxPoints {
		xs, ys = lttb(xs, ys, maxPoints)
		downsampled = true
	}

	out := &Chart_Series{
		X:           make([]string, 0, len(xs)+4),
		Y:           make([]*float64, 0, len(xs)+4),
		Agg:         agg,
		Interval:    format_interval(med),
		Range:       TS_Range{Start: start.Format(time.RFC3339), End: end.Format(time.RFC3339)},
		Downsampled: downsampled,
	}
	var prevMs int64
	gap_idx := 0
	for i := range xs {
		if i > 0 {
			// 相邻两个绘图点之间若完整包含一段原始缺数，插一个 null 断点
			for gap_idx < len(gaps) && gaps[gap_idx][1] <= xs[i] {
				g := gaps[gap_idx]
				if g[0] >= prevMs {
					mid := prevMs + (xs[i]-prevMs)/2
					out.X = append(out.X, time.UnixMilli(mid).Format(time.RFC3339))
					out.Y = append(out.Y, nil)
				}
				gap_idx++
			}
		}
		v := ys[i]
		out.X = append(out.X, time.UnixMilli(xs[i]).Format(time.RFC3339))
		out.Y = append(out.Y, &v)
		prevMs = xs[i]
	}
	out.PointCount = len(out.X)

	if threshold != nil {
		out.Threshold = *threshold
	}
	return out
}

// detect_gaps 基于原始样本的中位间隔找出缺数区间（相邻样本间隔超过 3 倍视为缺数）。
// xs 是毫秒时间戳，med 是采样间隔。
func detect_gaps(xs []int64, med time.Duration) [][2]int64 {
	if med <= 0 || len(xs) < 2 {
		return nil
	}
	limit := (3 * med).Milliseconds()
	if limit <= 0 {
		limit = 1
	}
	gaps := make([][2]int64, 0, 4)
	for i := 1; i < len(xs); i++ {
		if xs[i]-xs[i-1] > limit {
			gaps = append(gaps, [2]int64{xs[i-1], xs[i]})
		}
	}
	return gaps
}

// lttb Largest Triangle Three Buckets 降采样：保留视觉上的极值形态。
func lttb(x []int64, y []float64, threshold int) ([]int64, []float64) {
	n := len(x)
	if threshold >= n || threshold <= 2 {
		return x, y
	}
	sampledX := make([]int64, 0, threshold)
	sampledY := make([]float64, 0, threshold)
	bucketSize := float64(n-2) / float64(threshold-2)

	sampledX = append(sampledX, x[0])
	sampledY = append(sampledY, y[0])
	a := 0

	for i := 0; i < threshold-2; i++ {
		// 下一个桶的平均点（作为三角形第三点）
		avgStart := int(float64(i+1)*bucketSize) + 1
		avgEnd := int(float64(i+2)*bucketSize) + 1
		if avgEnd > n {
			avgEnd = n
		}
		var avgX, avgY float64
		for j := avgStart; j < avgEnd; j++ {
			avgX += float64(x[j])
			avgY += y[j]
		}
		cnt := float64(avgEnd - avgStart)
		if cnt == 0 {
			cnt = 1
		}
		avgX /= cnt
		avgY /= cnt

		// 当前桶里找面积最大的点
		rangeStart := int(float64(i)*bucketSize) + 1
		rangeEnd := int(float64(i+1)*bucketSize) + 1
		if rangeEnd > n-1 {
			rangeEnd = n - 1
		}
		maxArea := -1.0
		nextA := rangeStart
		for j := rangeStart; j < rangeEnd; j++ {
			area := math.Abs(
				(float64(x[a])-avgX)*(y[j]-y[a]) -
					(float64(x[a])-float64(x[j]))*(avgY-y[a]),
			)
			if area > maxArea {
				maxArea = area
				nextA = j
			}
		}
		sampledX = append(sampledX, x[nextA])
		sampledY = append(sampledY, y[nextA])
		a = nextA
	}

	sampledX = append(sampledX, x[n-1])
	sampledY = append(sampledY, y[n-1])
	return sampledX, sampledY
}

// format_interval 采样间隔 → 图表元信息文案（1m / 5m / 1h / 1d）。
func format_interval(d time.Duration) string {
	switch {
	case d <= 0:
		return ""
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}
