package config

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ByteSize 字节容量配置类型：让 maxUploadSize 这类字段可以写成 "100MB"、"1.5GB"
// 这种人眼可读的形式，同时兼容直接写字节数（104857600）。
// 单位一律按 1024 进制解析，与程序内默认值 100<<20 同口径，避免 1000/1024 两套算法混用。
type ByteSize int64

// defaultMaxUploadSize 单文件上限默认值 100MB：配置缺省、写成 null/0/负数 均回落到它，
// 不允许把直传上限配成“无限制”。
const defaultMaxUploadSize = ByteSize(100 << 20)

// UnmarshalYAML 实现 yaml.v2 的 Unmarshaler：先取原始标量再按类型分流，
// 数字直接当字节数，字符串走 ParseByteSize，列表/映射等写法报错而不是静默忽略。
// 注意 yaml.v2 对 null 不会调用本方法（decoder 先把字段清成零值），
// 因此“漏配 / 配成 null”的兜底放在 loadConfig 里，见 defaultMaxUploadSize。
func (b *ByteSize) UnmarshalYAML(unmarshal func(any) error) error {
	var raw any
	if err := unmarshal(&raw); err != nil {
		return err
	}
	switch v := raw.(type) {
	case int:
		*b = ByteSize(v)
	case int64:
		*b = ByteSize(v)
	case float64: // 形如 1.5e3 的 YAML 标量会被解析成浮点
		*b = ByteSize(int64(v))
	case string:
		n, err := ParseByteSize(v)
		if err != nil {
			return err
		}
		*b = ByteSize(n)
	default:
		return fmt.Errorf("字节数配置无法识别: %v（应写成 104857600 或 \"100MB\"）", raw)
	}
	return nil
}

// byteSizeUnits 支持的单位，键统一小写。KB/MB 与 KiB/MiB 取同值（都是 1024 进制），
// 单字母 K/M/G 也一并接受，减少配置书写时的纠结。
var byteSizeUnits = map[string]int64{
	"":  1,
	"b": 1,
	"k": 1 << 10, "kb": 1 << 10, "kib": 1 << 10,
	"m": 1 << 20, "mb": 1 << 20, "mib": 1 << 20,
	"g": 1 << 30, "gb": 1 << 30, "gib": 1 << 30,
	"t": 1 << 40, "tb": 1 << 40, "tib": 1 << 40,
	"p": 1 << 50, "pb": 1 << 50, "pib": 1 << 50,
}

// ParseByteSize 解析 "512"、"100MB"、"1.5 GB" 这类写法为字节数。
// 允许大小写混用、数字与单位间带空格、小数容量；缺数字、未知单位、负数、溢出都直接报错，
// 宁可启动即失败也不要静默变成 0（0 会让上传限制形同放开）。
func ParseByteSize(s string) (int64, error) {
	text := strings.TrimSpace(s)
	if text == "" {
		return 0, fmt.Errorf("字节数为空")
	}

	// 从头扫出数值部分（数字、小数点、正负号、科学计数法），剩下的是单位
	i := 0
	for i < len(text) {
		c := text[i]
		if (c >= '0' && c <= '9') || c == '.' || c == '+' || c == '-' || c == 'e' || c == 'E' {
			i++
			continue
		}
		break
	}
	numText := strings.TrimSpace(text[:i])
	unitText := strings.ToLower(strings.TrimSpace(text[i:]))

	if numText == "" {
		return 0, fmt.Errorf("字节数缺少数字: %q", s)
	}
	factor, ok := byteSizeUnits[unitText]
	if !ok {
		return 0, fmt.Errorf("字节数单位不支持: %q（可用 B/KB/MB/GB/TB/PB）", strings.TrimSpace(text[i:]))
	}
	num, err := strconv.ParseFloat(numText, 64)
	if err != nil {
		return 0, fmt.Errorf("字节数格式错误: %q", s)
	}
	if num < 0 {
		return 0, fmt.Errorf("字节数不能为负: %q", s)
	}
	size := num * float64(factor)
	// 用 >= 而非 >：float64 下 MaxInt64 已向上取整，等于该值时转 int64 属于未定义行为
	if size >= float64(math.MaxInt64) {
		return 0, fmt.Errorf("字节数超出 int64 范围: %q", s)
	}
	return int64(size), nil
}
