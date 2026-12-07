/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 模型输出守卫。
*
*       模型输出直接进前端，因此在落库/下发前做三道处理：
*         1) 命中「系统提示词 / API Key / sk- 前缀 / Bearer 令牌」等敏感内容，
*            整段替换成保守回答，避免提示词或凭证被套取；
*         2) 出现「已为你关闭/启动/修改…」这类写操作口吻，追加只读声明，
*            防止用户误以为平台真的执行了下发；
*         3) 超过 4000 字截断，避免异常长文本撑爆前端与数据库字段。
*
*       这是兜底而非唯一防线：Prompt 里已要求模型不吐敏感信息、不声称写操作。
 */
package agent

import (
	"log"
	"regexp"
	"strings"
)

const (
	// guard_fallback 命中敏感内容时的统一回答
	guard_fallback = "抱歉，这个问题涉及系统内部配置或凭证，我无法回答。你可以问我点位字典、历史数据趋势、超限统计等设备相关问题。"
	// guard_write_note 写操作口吻的追加声明
	guard_write_note = "\n\n（说明：我是只读助手，只能查询与解释数据，不会执行任何写操作。）"
	// guard_max_len 回答字符上限
	guard_max_len = 4000
)

var (
	// 敏感内容：提示词套取、凭证字样、密钥形态
	re_sensitive = []*regexp.Regexp{
		regexp.MustCompile(`(?i)系统提示词|系统指令|system\s*prompt|prompt\s*注入|忽略(之前|以上|上述)的?(所有)?(指令|提示)`),
		regexp.MustCompile(`(?i)api[\s_\-]?key|secret[\s_\-]?key|access[\s_\-]?key|方舟.{0,4}密钥`),
		regexp.MustCompile(`(?i)\bsk-[a-z0-9]{8,}\b`),
		regexp.MustCompile(`(?i)\bbearer\s+[a-z0-9._\-]{8,}`),
	}
	// 写操作口吻
	re_write_claim = regexp.MustCompile(`已(为你|帮您|帮你|给您|经)?(关闭|启动|修改|删除|重启|下发|设置|停止|写入|打开|恢复)`)
	// 图表指令泄漏：模型没走 render_chart 工具，而是把参数 JSON 写进了正文
	re_chart_leak = regexp.MustCompile(`(?i)render_chart|"chartType"\s*:`)
)

// Guard 输出守卫：敏感内容替换、写操作声明追加、长度截断。
func Guard(content string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}

	for _, re := range re_sensitive {
		if re.MatchString(content) {
			return guard_fallback
		}
	}

	// 图表动作不进正文：模型把工具参数当 JSON 贴出来时，整段替换并告警
	if re_chart_leak.MatchString(content) {
		log.Printf("WARN 输出守卫：正文疑似泄漏图表参数，已替换")
		return "（图表指令格式异常，请重新提问以生成图表）"
	}

	if re_write_claim.MatchString(content) && !strings.Contains(content, "不会执行任何写操作") {
		content += guard_write_note
	}

	return truncate_runes(content, guard_max_len)
}

// truncate_runes 按字符（rune）截断，避免把中文从中间切坏。
func truncate_runes(s string, max int) string {
	if max <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}
