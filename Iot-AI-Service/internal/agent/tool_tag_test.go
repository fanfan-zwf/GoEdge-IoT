package agent

import (
	"testing"

	"ai/internal/repo/collector"
)

// TestScorePointMultiWord 多词关键词按「全部命中」打分：
// 「314 1号泵 电流」之前整串子串匹配为 0，导致明明存在的点位搜不到。
func TestScorePointMultiWord(t *testing.T) {
	p := collector.Point_Config{Tag: "/净水站/314/临时变量/1号泵电流反馈"}

	if got := score_point(p, "314 1号泵 电流"); got <= 0 {
		t.Fatalf("多词关键词应命中: got=%v", got)
	}
	// 缺任一词都不得命中（防止 2 号泵被 1 号泵关键词带出）
	if got := score_point(p, "314 2号泵 电流"); got != 0 {
		t.Fatalf("缺词不应命中: got=%v", got)
	}
	if got := score_point(p, "315 1号泵 电流"); got != 0 {
		t.Fatalf("错站号不应命中: got=%v", got)
	}
}

// TestTokenizeKeyword 分隔符拆词：#、全角空格、横线都算边界。
func TestTokenizeKeyword(t *testing.T) {
	tokens := tokenize_keyword("314  1#进水泵-电流")
	want := []string{"314", "1", "进水泵", "电流"}
	if len(tokens) != len(want) {
		t.Fatalf("拆词数量错误: got=%v", tokens)
	}
	for i := range want {
		if tokens[i] != want[i] {
			t.Errorf("第 %d 词错误: got=%s want=%s", i, tokens[i], want[i])
		}
	}
}
