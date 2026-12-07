/*
* 日期: 2026-11-25
* 作者: 范范zwf
* 描述: driveripc 的消息契约层——各 Call/Event 的 payload 结构体 + JSON 往返后的类型还原。
* 关键坑：model.Value_type.Value 是 any，JSON 反序列化后数字全部变成 json.Number/float64，
* 而下游 InfluxDB 写入按 Value 的**实际 Go 类型**选字段名（bool/int/float…），类型漂变会直接
* 造成 field type conflict。因此两侧收包后都必须按 Type 编码把 Value 还原成声明的 Go 类型。
 */

package driveripc

import (
	"bytes"
	"collector/internal/model"
	"collector/internal/repo/mysql"
	"collector/pkg/conv"
	"encoding/json"
	"strconv"
	"time"
)

// ---- 请求 payload ----

// NewReq 初始化驱动：驱动配置 + 全量点位（与 driverEntry.New 入参一一对应）
type NewReq struct {
	Drive  mysql.Drive_Config_Query_type
	Points []mysql.Point_Config_Query_type
}

// UpdatePointsReq 热更新点位（与 driverEntry.UpdatePoints 入参对应）
type UpdatePointsReq struct {
	Points []mysql.Point_Config_Query_type
}

// WriteReq 写值请求（与 driverEntry.Write 入参对应）
type WriteReq struct {
	Values []model.Value_type
}

// ---- 事件 payload ----

// BatchEvent 采集结果回传（子→主），Values 已完成组包拆包与换算，语义等同进程内回调入参
type BatchEvent struct {
	Values []model.Value_type
}

// HeartbeatEvent 心跳（子→主）。主侧以"收到任意帧"为活性依据，心跳兜底无数据场景（如连接失败期）
type HeartbeatEvent struct {
	PID       int
	DriveId   uint
	SentAt    time.Time
	ConfigVer int64 // 子进程已生效的配置版本（一期恒 0，预留一致性校验）
}

// HelloEvent 握手（子→主，连上通道后第一帧）
type HelloEvent struct {
	PID     int
	DriveId uint
	Version int // ProtocolVersion
}

// LogEvent 结构化日志（子→主，一期未启用，stderr 管道已覆盖；保留契约避免将来改帧格式）
type LogEvent struct {
	Level   string // debug/info/warn/error
	Module  string
	Message string
}

// ---- JSON 工具 ----

// DecodePayload 反序列化帧 payload 到目标结构。UseNumber 保证数字以 json.Number 形态
// 进入 Value any 字段，交由 FixValueTypes 按类型编码精确还原（float64 直解会丢 int64 精度）。
func DecodePayload(data []byte, target any) error {
	if len(data) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	return dec.Decode(target)
}

// FixValueTypes 把 JSON 往返后的 Value 还原为 Type 编码声明的 Go 类型（就地修改切片）。
// 双向都要用：主收 BatchEvent、子收 WriteReq。约定与 pkg/conv 类型表一致：
// 1=bool 2=int8 3=uint8 4=int16 5=uint16 6=int32 7=uint32 8=int64 9=uint64
// 10=int 11=uint 12=float32 13=float64 14=float(=float64) 15=string。
// 还原失败（值与声明类型不符）不改动原值，交由下游按 Msg/类型不符路径处理。
func FixValueTypes(vals []model.Value_type) {
	for i := range vals {
		vals[i].Value = fixValue(vals[i].Value, vals[i].Type)
	}
}

func fixValue(v any, typeCode int) any {
	switch t := v.(type) {
	case json.Number:
		return fixNumber(t, typeCode)
	case bool:
		if typeCode == conv.TYPE_BOOL {
			return t
		}
		return v
	case string:
		if typeCode == conv.TYPE_STRING {
			return t
		}
		return v
	default:
		return v // float64 等（未启用 UseNumber 的路径兜底）
	}
}

func fixNumber(n json.Number, typeCode int) any {
	// json.Number 只有 Int64/Float64，无符号位宽走 strconv 解析（负数会报错落入兜底分支）
	uint64Val := func() (uint64, error) { return strconv.ParseUint(n.String(), 10, 64) }
	switch typeCode {
	case conv.TYPE_BOOL:
		i, err := n.Int64()
		if err == nil {
			return i != 0
		}
	case conv.TYPE_INT8:
		if i, err := n.Int64(); err == nil {
			return int8(i)
		}
	case conv.TYPE_UINT8:
		if i, err := uint64Val(); err == nil {
			return uint8(i)
		}
	case conv.TYPE_INT16:
		if i, err := n.Int64(); err == nil {
			return int16(i)
		}
	case conv.TYPE_UINT16:
		if i, err := uint64Val(); err == nil {
			return uint16(i)
		}
	case conv.TYPE_INT32:
		if i, err := n.Int64(); err == nil {
			return int32(i)
		}
	case conv.TYPE_UINT32:
		if i, err := uint64Val(); err == nil {
			return uint32(i)
		}
	case conv.TYPE_INT64, conv.TYPE_INT:
		if i, err := n.Int64(); err == nil {
			if typeCode == conv.TYPE_INT {
				return int(i)
			}
			return i
		}
	case conv.TYPE_UINT64, conv.TYPE_UINT:
		if i, err := uint64Val(); err == nil {
			if typeCode == conv.TYPE_UINT {
				return uint(i)
			}
			return i
		}
	case conv.TYPE_FLOAT32:
		if f, err := n.Float64(); err == nil {
			return float32(f)
		}
	case conv.TYPE_FLOAT64, conv.TYPE_FLOAT:
		if f, err := n.Float64(); err == nil {
			return f
		}
	case conv.TYPE_STRING:
		return n.String()
	}
	// 类型缺失/非法：退回数值本形，保证至少不丢数据
	if i, err := n.Int64(); err == nil {
		return i
	}
	if f, err := n.Float64(); err == nil {
		return f
	}
	return n.String()
}
