/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 用户口语时间预处理。
*
*       模型对「昨天」「最近三天」这类相对时间容易算错，因此在调用方把用户问题
*       落库之前，先用规则把它换算成绝对区间，并以 system 消息注入：
*         时间提示：用户所说『昨天』= 2026-12-06T00:00:00+08:00 ~ 2026-12-06T23:59:59+08:00
*       解析不出来时不注入，交给模型按 System Prompt 去追问，不做猜测。
*
*       支持：今天/昨天/前天/昨晚/今早、最近N天/近N天/最近N周、本周/上周、
*             本月/上个月、今年、N月N日|号。
*       区间口径：历史日给整日；含今天/本周/本月/今年的区间一律以「当前时刻」为右端，
*       避免 endTime 晚于当前时间被 query_ts_data 判为非法参数。
 */
package agent

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Time_Range 一次口语时间的解析结果（Raw 保留用户原话，便于提示里回显）。
type Time_Range struct {
	Raw   string
	Start time.Time
	End   time.Time
}

var (
	// 最近三天 / 近 3 日 / 过去两周 / 最近1星期
	re_recent_n = regexp.MustCompile(`(?:最近|近|过去)\s*([0-9一二三四五六七八九十两]+)\s*(天|日|周|星期)`)
	// 12月3日 / 12月3号 / 三月十五号
	re_month_day = regexp.MustCompile(`([0-9]{1,2}|[一二三四五六七八九十]{1,3})\s*月\s*([0-9]{1,2}|[一二三四五六七八九十]{1,3})\s*[日号]`)
)

// fixed_kw 固定关键词 → 区间类型（按顺序匹配，长词必须排在短词前）。
var fixed_kw = []struct {
	kw   string
	kind string
}{
	{"前天", "day-2"},
	{"昨晚", "last_night"},
	{"今早", "this_morning"},
	{"昨天", "day-1"},
	{"昨日", "day-1"},
	{"今天", "day-0"},
	{"今日", "day-0"},
	{"当天", "day-0"},
	{"上星期", "last_week"},
	{"上周", "last_week"},
	{"本星期", "this_week"},
	{"这星期", "this_week"},
	{"本周", "this_week"},
	{"这周", "this_week"},
	{"上个月", "last_month"},
	{"上月", "last_month"},
	{"本月", "this_month"},
	{"这个月", "this_month"},
	{"今年", "this_year"},
}

// Parse_Relative_Time 解析用户问题里的相对时间。
// 同一句话出现多个时间说法时只取最先匹配到的一个（按 fixed_kw → 最近N → N月N日 的顺序）。
func Parse_Relative_Time(text string, now time.Time) (Time_Range, bool) {
	now = now.In(time.Local)

	// 1) 固定关键词
	for _, item := range fixed_kw {
		if strings.Contains(text, item.kw) {
			if start, end, ok := fixed_range(item.kind, now); ok {
				return Time_Range{Raw: item.kw, Start: start, End: end}, true
			}
		}
	}

	// 2) 最近 N 天 / 周
	if m := re_recent_n.FindStringSubmatch(text); len(m) == 3 {
		if n, ok := cn_num(m[1]); ok && n > 0 {
			unit := m[2]
			days := n
			if unit == "周" || unit == "星期" {
				days = n * 7
			}
			today := day_start(now)
			start := today.AddDate(0, 0, -(days - 1))
			return Time_Range{Raw: m[0], Start: start, End: now}, true
		}
	}

	// 3) N月N日|号（默认今年；若该日期晚于当前时间则视为去年）
	if m := re_month_day.FindStringSubmatch(text); len(m) == 3 {
		month, ok1 := cn_num(m[1])
		day, ok2 := cn_num(m[2])
		if ok1 && ok2 && month >= 1 && month <= 12 && day >= 1 && day <= 31 {
			year := now.Year()
			start := time.Date(year, time.Month(month), day, 0, 0, 0, 0, now.Location())
			if start.Month() != time.Month(month) || start.Day() != day {
				return Time_Range{}, false // 2 月 30 日这类不存在的日期
			}
			if start.After(now) {
				start = time.Date(year-1, time.Month(month), day, 0, 0, 0, 0, now.Location())
			}
			end := time.Date(start.Year(), start.Month(), start.Day(), 23, 59, 59, 0, now.Location())
			return Time_Range{Raw: m[0], Start: start, End: end}, true
		}
	}

	return Time_Range{}, false
}

// fixed_range 固定关键词 → 绝对区间。
func fixed_range(kind string, now time.Time) (time.Time, time.Time, bool) {
	today := day_start(now)

	switch kind {
	case "day-0":
		return today, now, true
	case "day-1":
		s := today.AddDate(0, 0, -1)
		return s, end_of_day(s), true
	case "day-2":
		s := today.AddDate(0, 0, -2)
		return s, end_of_day(s), true
	case "last_night":
		s := today.AddDate(0, 0, -1).Add(18 * time.Hour)
		return s, end_of_day(s), true
	case "this_morning":
		s := today.Add(6 * time.Hour)
		e := today.Add(12 * time.Hour)
		if e.After(now) {
			e = now
		}
		if !s.Before(e) {
			s = today
		}
		return s, e, true
	case "this_week":
		daysSinceMonday := (int(now.Weekday()) + 6) % 7
		return today.AddDate(0, 0, -daysSinceMonday), now, true
	case "last_week":
		daysSinceMonday := (int(now.Weekday()) + 6) % 7
		thisMonday := today.AddDate(0, 0, -daysSinceMonday)
		start := thisMonday.AddDate(0, 0, -7)
		return start, thisMonday.Add(-time.Second), true
	case "this_month":
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()), now, true
	case "last_month":
		firstThisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		start := firstThisMonth.AddDate(0, -1, 0)
		return start, firstThisMonth.Add(-time.Second), true
	case "this_year":
		return time.Date(now.Year(), 1, 1, 0, 0, 0, 0, now.Location()), now, true
	}
	return time.Time{}, time.Time{}, false
}

// Time_Hint 生成注入模型的时间提示文本；区间非法时返回空串。
func Time_Hint(tr Time_Range) string {
	if !tr.Start.Before(tr.End) {
		return ""
	}
	layout := "2006-01-02T15:04:05-07:00"
	return fmt.Sprintf("时间提示：用户所说『%s』= %s ~ %s。调用 query_ts_data 时必须使用该绝对时间段。",
		tr.Raw, tr.Start.Format(layout), tr.End.Format(layout))
}

// day_start 当天 00:00:00。
func day_start(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// end_of_day 当天 23:59:59。
func end_of_day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, t.Location())
}

// cn_num 解析阿拉伯数字或 1~99 的中文数字（十二/二十/二十三/两）。
func cn_num(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}

	digits := map[rune]int{
		'零': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4,
		'五': 5, '六': 6, '七': 7, '八': 8, '九': 9,
	}

	parts := strings.Split(s, "十")
	switch len(parts) {
	case 1:
		runes := []rune(parts[0])
		if len(runes) != 1 {
			return 0, false
		}
		v, ok := digits[runes[0]]
		return v, ok
	case 2:
		tens, ones := 1, 0
		if parts[0] != "" {
			runes := []rune(parts[0])
			if len(runes) != 1 {
				return 0, false
			}
			v, ok := digits[runes[0]]
			if !ok {
				return 0, false
			}
			tens = v
		}
		if parts[1] != "" {
			runes := []rune(parts[1])
			if len(runes) != 1 {
				return 0, false
			}
			v, ok := digits[runes[0]]
			if !ok {
				return 0, false
			}
			ones = v
		}
		return tens*10 + ones, true
	}
	return 0, false
}
