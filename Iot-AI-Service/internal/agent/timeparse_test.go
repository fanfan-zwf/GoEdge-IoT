package agent

import (
	"strings"
	"testing"
	"time"
)

// tp_now 固定“当前时间”：2026-12-07 周一 10:30（CST）。
func tp_now() time.Time {
	return time.Date(2026, 12, 7, 10, 30, 0, 0, time.Local)
}

// tp_at 便于写期望值。
func tp_at(y int, m time.Month, d, hh, mm, ss int) time.Time {
	return time.Date(y, m, d, hh, mm, ss, 0, time.Local)
}

// TestParseRelativeTime 口语时间 → 绝对区间。
func TestParseRelativeTime(t *testing.T) {
	now := tp_now()

	cases := []struct {
		text      string
		wantRaw   string
		wantStart time.Time
		wantEnd   time.Time
	}{
		{"1#搅拌器昨天频率最高多少", "昨天", tp_at(2026, 12, 6, 0, 0, 0), tp_at(2026, 12, 6, 23, 59, 59)},
		{"前天有报警吗", "前天", tp_at(2026, 12, 5, 0, 0, 0), tp_at(2026, 12, 5, 23, 59, 59)},
		{"昨晚泵站几点停机", "昨晚", tp_at(2026, 12, 6, 18, 0, 0), tp_at(2026, 12, 6, 23, 59, 59)},
		{"今早温度多少", "今早", tp_at(2026, 12, 7, 6, 0, 0), tp_at(2026, 12, 7, 10, 30, 0)},
		{"今天运行情况", "今天", tp_at(2026, 12, 7, 0, 0, 0), tp_at(2026, 12, 7, 10, 30, 0)},
		{"最近三天温度趋势", "最近三天", tp_at(2026, 12, 5, 0, 0, 0), tp_at(2026, 12, 7, 10, 30, 0)},
		{"近 3 天有没有超限", "近 3 天", tp_at(2026, 12, 5, 0, 0, 0), tp_at(2026, 12, 7, 10, 30, 0)},
		{"最近两周的均值", "最近两周", tp_at(2026, 11, 24, 0, 0, 0), tp_at(2026, 12, 7, 10, 30, 0)},
		{"上周的峰值", "上周", tp_at(2026, 11, 30, 0, 0, 0), tp_at(2026, 12, 6, 23, 59, 59)},
		{"上个月用了多少电", "上个月", tp_at(2026, 11, 1, 0, 0, 0), tp_at(2026, 11, 30, 23, 59, 59)},
		{"今年累计产量", "今年", tp_at(2026, 1, 1, 0, 0, 0), tp_at(2026, 12, 7, 10, 30, 0)},
		{"12月3号的水温", "12月3号", tp_at(2026, 12, 3, 0, 0, 0), tp_at(2026, 12, 3, 23, 59, 59)},
		// 晚于当前时间的日期视为去年
		{"12月20日的水温", "12月20日", tp_at(2025, 12, 20, 0, 0, 0), tp_at(2025, 12, 20, 23, 59, 59)},
	}

	for _, c := range cases {
		got, ok := Parse_Relative_Time(c.text, now)
		if !ok {
			t.Errorf("Parse_Relative_Time(%q) 应解析成功", c.text)
			continue
		}
		if got.Raw != c.wantRaw {
			t.Errorf("Parse_Relative_Time(%q) Raw 错误: got=%q want=%q", c.text, got.Raw, c.wantRaw)
		}
		if !got.Start.Equal(c.wantStart) || !got.End.Equal(c.wantEnd) {
			t.Errorf("Parse_Relative_Time(%q) 区间错误: got=%v ~ %v want=%v ~ %v",
				c.text, got.Start, got.End, c.wantStart, c.wantEnd)
		}
	}
}

// TestParseRelativeTime_Invalid 非法/无关文本不解析，交给模型追问。
func TestParseRelativeTime_Invalid(t *testing.T) {
	now := tp_now()
	for _, text := range []string{
		"2月30日有数据吗", // 不存在的日期
		"最近0天",      // 数量为 0
		"1#泵频率最高多少", // 没有时间说法
		"",
	} {
		if _, ok := Parse_Relative_Time(text, now); ok {
			t.Errorf("Parse_Relative_Time(%q) 不应解析成功", text)
		}
	}
}

// TestTimeHint 提示文本包含原话与绝对区间；非法区间返回空串。
func TestTimeHint(t *testing.T) {
	tr, ok := Parse_Relative_Time("昨天频率最高多少", tp_now())
	if !ok {
		t.Fatalf("昨天应解析成功")
	}
	hint := Time_Hint(tr)
	if !strings.Contains(hint, "『昨天』") ||
		!strings.Contains(hint, "2026-12-06T00:00:00") ||
		!strings.Contains(hint, "2026-12-06T23:59:59") {
		t.Errorf("时间提示内容不符: %q", hint)
	}

	now := tp_now()
	if got := Time_Hint(Time_Range{Raw: "昨天", Start: now, End: now}); got != "" {
		t.Errorf("非法区间应返回空串: got=%q", got)
	}
}
