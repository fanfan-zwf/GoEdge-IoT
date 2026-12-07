/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: get_tag_dict 工具实现 —— 把用户口语描述映射到精确点位 Tag。
*
*       两段式检索：
*         1) 采集器 /config/point/search 只支持 Tag LIKE（中文描述查不到）；
*         2) 不足 limit 时用进程内全量字典缓存（5 分钟）按 Tag / Description
*            不区分大小写模糊匹配补齐，这样「1#搅拌器频率」这类中文描述也能命中。
*
*       返回候选同时给出 matchScore：给模型判断是否要先反问，不替模型做决定，
*       只在首两名分差 < 0.1 时置 ambiguous=true 提示确认。
 */
package agent

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"ai/internal/repo/collector"
)

// Tag_Dict_Result get_tag_dict 的返回结构。
type Tag_Dict_Result struct {
	Keyword    string          `json:"keyword"`
	Candidates []Tag_Candidate `json:"candidates"`
	Ambiguous  bool            `json:"ambiguous"`
}

// run_get_tag_dict 按关键词检索点位候选。
func run_get_tag_dict(ctx context.Context, rawArgs string) (any, error) {
	var args struct {
		Keyword string `json:"keyword"`
		Limit   int    `json:"limit"`
	}
	if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
		return nil, tool_error(Err_Code_Invalid_Argument, "参数不是合法 JSON：%v", err)
	}

	keyword := strings.TrimSpace(args.Keyword)
	if keyword == "" {
		return nil, tool_error(Err_Code_Invalid_Argument, "keyword 不能为空")
	}

	limit := args.Limit
	if limit <= 0 {
		limit = 5
	}
	if limit > 10 {
		limit = 10
	}

	// 1) 采集器 Tag LIKE 模糊搜索（服务端最多返回 30 条）
	points, searchErr := collector.Point_Search(ctx, keyword, 30)
	if searchErr != nil {
		points = nil
	}

	// 2) 命中不足时用全量字典按中文描述补齐
	if len(points) < limit {
		dict, dictErr := collector.Tag_Dict(ctx)
		if dictErr == nil {
			for _, p := range dict {
				if score_point(p, keyword) > 0 {
					points = append(points, p)
				}
			}
		} else if searchErr != nil {
			// 两条检索通道都失败才报错；单条失败仍可能返回可用结果
			return nil, map_collector_error(dictErr)
		}
	}
	if searchErr != nil && len(points) == 0 {
		return nil, map_collector_error(searchErr)
	}

	candidates := merge_candidates(points, keyword, limit)
	ambiguous := len(candidates) >= 2 &&
		candidates[0].MatchScore-candidates[1].MatchScore < 0.1

	return &Tag_Dict_Result{
		Keyword:    keyword,
		Candidates: candidates,
		Ambiguous:  ambiguous,
	}, nil
}

// merge_candidates 按 Tag 去重（保留高分）、按分数降序取前 limit 条。
func merge_candidates(points []collector.Point_Config, keyword string, limit int) []Tag_Candidate {
	best := make(map[string]Tag_Candidate, len(points))
	for _, p := range points {
		tag := strings.TrimSpace(p.Tag)
		if tag == "" {
			continue
		}
		score := score_point(p, keyword)
		if score <= 0 {
			// 采集器 Tag LIKE 已命中，只是大小写/空白导致本地打分未命中
			score = 0.5
		}
		cur := Tag_Candidate{
			Tag:        tag,
			Name:       strings.TrimSpace(p.Description),
			DataType:   data_type_name(p.Value_Type),
			ReadWrite:  read_write_name(p.RW_Cancel),
			MatchScore: round2(score),
		}
		if old, ok := best[tag]; !ok || cur.MatchScore > old.MatchScore {
			best[tag] = cur
		}
	}

	list := make([]Tag_Candidate, 0, len(best))
	for _, c := range best {
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].MatchScore != list[j].MatchScore {
			return list[i].MatchScore > list[j].MatchScore
		}
		return list[i].Tag < list[j].Tag
	})
	if len(list) > limit {
		list = list[:limit]
	}
	return list
}

// score_point 关键词与点位的匹配度：Tag 精确 > Tag 前缀 > Tag 包含 > 多词全命中 > 描述精确 > 描述包含。
// 多词关键词（空格/#/横线分隔，如「314 1号泵 电流」）要求每个词都出现在 Tag 或描述里，
// 否则整串不会出现在任何 Tag 中，会导致明明存在的点位搜不到。
func score_point(p collector.Point_Config, keyword string) float64 {
	kw := strings.ToLower(strings.TrimSpace(keyword))
	if kw == "" {
		return 0
	}
	tag := strings.ToLower(strings.TrimSpace(p.Tag))
	name := strings.ToLower(strings.TrimSpace(p.Description))

	switch {
	case tag == kw:
		return 1
	case strings.HasPrefix(tag, kw):
		return 0.92
	case strings.Contains(tag, kw):
		return 0.85
	case name == kw:
		return 0.8
	case strings.Contains(name, kw):
		return 0.7
	}

	// 多词 AND 匹配：「314 1号泵 电流」→ [314,1号泵,电流]，全部命中才算命中
	tokens := tokenize_keyword(keyword)
	if len(tokens) > 1 {
		hit := 0
		for _, t := range tokens {
			if strings.Contains(tag, t) || strings.Contains(name, t) {
				hit++
			}
		}
		if hit == len(tokens) {
			return 0.9
		}
	}
	return 0
}

// tokenize_keyword 关键词拆词：空白与常见分隔符（# ＃ 横线 下划线）都当分词边界。
func tokenize_keyword(keyword string) []string {
	repl := strings.NewReplacer("#", " ", "＃", " ", "-", " ", "_", " ", "　", " ")
	fields := strings.Fields(repl.Replace(strings.TrimSpace(keyword)))
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f = strings.ToLower(strings.TrimSpace(f)); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// suggest_tags 取与关键词最接近的若干点位（TAG_NOT_FOUND 时给模型纠错用）。
func suggest_tags(dict []collector.Point_Config, keyword string, limit int) []Tag_Candidate {
	if limit <= 0 {
		limit = 5
	}
	matched := make([]collector.Point_Config, 0, len(dict))
	for _, p := range dict {
		if score_point(p, keyword) > 0 {
			matched = append(matched, p)
		}
	}
	return merge_candidates(matched, keyword, limit)
}

// ======== 枚举映射 ========

// value_type_names 采集器 Value_Type 数字枚举（与 pkg/conv/convertType.go 的 iota+1 顺序一致）。
var value_type_names = map[int]string{
	1:  "bool",
	2:  "int8",
	3:  "uint8",
	4:  "int16",
	5:  "uint16",
	6:  "int32",
	7:  "uint32",
	8:  "int64",
	9:  "uint64",
	10: "int",
	11: "uint",
	12: "float32",
	13: "float64",
	14: "float",
	15: "string",
}

// data_type_name Value_Type → 可读类型名；未知值原样标注，避免模型误判。
func data_type_name(valueType int) string {
	if name, ok := value_type_names[valueType]; ok {
		return name
	}
	return "unknown"
}

// read_write_name RW_Cancel → 读写方式：1=禁止 2=只读 3=只写 4=读写。
func read_write_name(rwCancel int) string {
	switch rwCancel {
	case 1:
		return "none"
	case 2:
		return "read"
	case 3:
		return "write"
	case 4:
		return "readwrite"
	}
	return "unknown"
}
