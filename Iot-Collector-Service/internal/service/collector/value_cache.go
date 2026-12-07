/*
* 日期: 2026.11.24
* 作者: 范范zwf
* 作用: 点位实时值的缓存层
*       使用通用 Cache 接口（底层 bigcache），替代原 Value_Map (Go map + RWMutex)
*       利用 bigcache 的分片锁和预分配 []byte 存储，避免大量点位时的 GC 毛刺
 */

package collector

import (
	"collector/internal/model"
	"collector/pkg/conv"
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"time"
)

const (
	// valueCacheLifeWindow 点位实时值缓存过期时长（每次 polling 都会刷新，不会真正过期）
	valueCacheLifeWindow = 10 * time.Minute

	// valueCacheCleanWindow 缓存清理间隔
	valueCacheCleanWindow = 1 * time.Minute
)

// valueCache 点位实时值缓存实例
var valueCache Cache

// initValueCache 初始化缓存，分片数根据点位数量自动匹配（见 cache.go DefaultShardConfigs）
// 传入：pointCount — 预期点位数量
func initValueCache(pointCount int) {
	var err error
	valueCache, err = NewCacheForSize(pointCount, valueCacheLifeWindow, valueCacheCleanWindow)
	if err != nil {
		panic("failed to init valueCache: " + err.Error())
	}
	log.Printf("INFO 点位实时值缓存已初始化，预期点位数: %d", pointCount)
}

// valueCacheKey 生成缓存键
// 传入：pointId — 点位 ID
// 返回：键字符串 "v:{pointId}"
func valueCacheKey(pointId uint) string {
	return fmt.Sprintf("v:%d", pointId)
}

// ============== 二进制编解码 ==============
// 格式：
// [PointId:8][Tag_len:2][Tag:n][Time:8][Type:4][Value:var][Msg_len:2][Msg:n][Last_Value:var][Last_Time:8]
// Value 编码根据 Type 字段决定长度和类型

// encodeUpdateValue 将 Update_Value_type 序列化为二进制
// 传入：v — 要序列化的实时值
// 返回：二进制字节切片
func encodeUpdateValue(v Update_Value_type) []byte {
	// 预估大小：固定字段 ~50 字节 + 字符串长度
	estimatedSize := 50 + len(v.Tag) + len(v.Msg) + 32 // Value + Last_Value
	buf := make([]byte, 0, estimatedSize)

	// PointId: 8 bytes
	buf = binary.LittleEndian.AppendUint64(buf, uint64(v.PointId))

	// Tag: 2 bytes len + data
	buf = binary.LittleEndian.AppendUint16(buf, uint16(len(v.Tag)))
	buf = append(buf, v.Tag...)

	// Time: 8 bytes (unix nano)
	buf = binary.LittleEndian.AppendUint64(buf, uint64(v.Time.UnixNano()))

	// Type: 4 bytes
	buf = binary.LittleEndian.AppendUint32(buf, uint32(v.Type))

	// Value: 根据 Type 编码
	buf = encodeValue(buf, v.Value, v.Type)

	// Msg: 2 bytes len + data
	buf = binary.LittleEndian.AppendUint16(buf, uint16(len(v.Msg)))
	buf = append(buf, v.Msg...)

	// Last_Value: 根据 Type 编码
	buf = encodeValue(buf, v.Last_Value, v.Type)

	// Last_Time: 8 bytes (unix nano)
	buf = binary.LittleEndian.AppendUint64(buf, uint64(v.Last_Time.UnixNano()))

	return buf
}

// encodeValue 编码 any 类型的值
// 传入：buf — 目标缓冲区；val — 值；typeCode — 类型编码
// 返回：追加后的缓冲区
func encodeValue(buf []byte, val any, typeCode int) []byte {
	switch typeCode {
	case conv.TYPE_BOOL:
		if b, ok := val.(bool); ok && b {
			buf = append(buf, 1)
		} else {
			buf = append(buf, 0)
		}
	case conv.TYPE_INT8:
		buf = append(buf, 0) // placeholder
		if v, ok := val.(int8); ok {
			buf[len(buf)-1] = byte(v)
		}
	case conv.TYPE_UINT8:
		buf = append(buf, 0)
		if v, ok := val.(uint8); ok {
			buf[len(buf)-1] = v
		}
	case conv.TYPE_INT16:
		v := int16(0)
		if n, ok := val.(int16); ok {
			v = n
		}
		buf = binary.LittleEndian.AppendUint16(buf, uint16(v))
	case conv.TYPE_UINT16:
		v := uint16(0)
		if n, ok := val.(uint16); ok {
			v = n
		}
		buf = binary.LittleEndian.AppendUint16(buf, v)
	case conv.TYPE_INT32:
		v := int32(0)
		if n, ok := val.(int32); ok {
			v = n
		}
		buf = binary.LittleEndian.AppendUint32(buf, uint32(v))
	case conv.TYPE_UINT32:
		v := uint32(0)
		if n, ok := val.(uint32); ok {
			v = n
		}
		buf = binary.LittleEndian.AppendUint32(buf, v)
	case conv.TYPE_INT64:
		v := int64(0)
		if n, ok := val.(int64); ok {
			v = n
		}
		buf = binary.LittleEndian.AppendUint64(buf, uint64(v))
	case conv.TYPE_UINT64:
		v := uint64(0)
		if n, ok := val.(uint64); ok {
			v = n
		}
		buf = binary.LittleEndian.AppendUint64(buf, v)
	case conv.TYPE_INT:
		v := int64(0)
		if n, ok := val.(int); ok {
			v = int64(n)
		}
		buf = binary.LittleEndian.AppendUint64(buf, uint64(v))
	case conv.TYPE_UINT:
		v := uint64(0)
		if n, ok := val.(uint); ok {
			v = uint64(n)
		}
		buf = binary.LittleEndian.AppendUint64(buf, v)
	case conv.TYPE_FLOAT32:
		v := float32(0)
		if n, ok := val.(float32); ok {
			v = n
		}
		buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(v))
	case conv.TYPE_FLOAT64, conv.TYPE_FLOAT:
		v := float64(0)
		if n, ok := val.(float64); ok {
			v = n
		}
		buf = binary.LittleEndian.AppendUint64(buf, math.Float64bits(v))
	case conv.TYPE_STRING:
		s := ""
		if str, ok := val.(string); ok {
			s = str
		}
		buf = binary.LittleEndian.AppendUint16(buf, uint16(len(s)))
		buf = append(buf, s...)
	default:
		// 未知类型，存 0 字节
		buf = append(buf, 0)
	}
	return buf
}

// decodeUpdateValue 从二进制反序列化为 Update_Value_type
// 传入：data — 二进制数据
// 返回：反序列化后的实时值 + 错误
func decodeUpdateValue(data []byte) (Update_Value_type, error) {
	var v Update_Value_type
	pos := 0

	if len(data) < 8 {
		return v, fmt.Errorf("data too short for PointId")
	}

	// PointId
	v.PointId = uint(binary.LittleEndian.Uint64(data[pos:]))
	pos += 8

	// Tag
	if pos+2 > len(data) {
		return v, fmt.Errorf("data too short for Tag length")
	}
	tagLen := int(binary.LittleEndian.Uint16(data[pos:]))
	pos += 2
	if pos+tagLen > len(data) {
		return v, fmt.Errorf("data too short for Tag")
	}
	v.Tag = string(data[pos : pos+tagLen])
	pos += tagLen

	// Time
	if pos+8 > len(data) {
		return v, fmt.Errorf("data too short for Time")
	}
	v.Time = time.Unix(0, int64(binary.LittleEndian.Uint64(data[pos:])))
	pos += 8

	// Type
	if pos+4 > len(data) {
		return v, fmt.Errorf("data too short for Type")
	}
	v.Type = int(int32(binary.LittleEndian.Uint32(data[pos:])))
	pos += 4

	// Value
	val, n, err := decodeValue(data[pos:], v.Type)
	if err != nil {
		return v, fmt.Errorf("decode Value: %w", err)
	}
	v.Value = val
	pos += n

	// Msg
	if pos+2 > len(data) {
		return v, fmt.Errorf("data too short for Msg length")
	}
	msgLen := int(binary.LittleEndian.Uint16(data[pos:]))
	pos += 2
	if pos+msgLen > len(data) {
		return v, fmt.Errorf("data too short for Msg")
	}
	v.Msg = string(data[pos : pos+msgLen])
	pos += msgLen

	// Last_Value
	lastVal, n, err := decodeValue(data[pos:], v.Type)
	if err != nil {
		return v, fmt.Errorf("decode Last_Value: %w", err)
	}
	v.Last_Value = lastVal
	pos += n

	// Last_Time
	if pos+8 > len(data) {
		return v, fmt.Errorf("data too short for Last_Time")
	}
	v.Last_Time = time.Unix(0, int64(binary.LittleEndian.Uint64(data[pos:])))

	return v, nil
}

// decodeValue 解码 any 类型的值
// 传入：data — 二进制数据；typeCode — 类型编码
// 返回：解码后的值 + 消耗的字节数 + 错误
func decodeValue(data []byte, typeCode int) (any, int, error) {
	switch typeCode {
	case conv.TYPE_BOOL:
		if len(data) < 1 {
			return nil, 0, fmt.Errorf("too short for bool")
		}
		return data[0] != 0, 1, nil
	case conv.TYPE_INT8:
		if len(data) < 1 {
			return nil, 0, fmt.Errorf("too short for int8")
		}
		return int8(data[0]), 1, nil
	case conv.TYPE_UINT8:
		if len(data) < 1 {
			return nil, 0, fmt.Errorf("too short for uint8")
		}
		return data[0], 1, nil
	case conv.TYPE_INT16:
		if len(data) < 2 {
			return nil, 0, fmt.Errorf("too short for int16")
		}
		return int16(binary.LittleEndian.Uint16(data)), 2, nil
	case conv.TYPE_UINT16:
		if len(data) < 2 {
			return nil, 0, fmt.Errorf("too short for uint16")
		}
		return binary.LittleEndian.Uint16(data), 2, nil
	case conv.TYPE_INT32:
		if len(data) < 4 {
			return nil, 0, fmt.Errorf("too short for int32")
		}
		return int32(binary.LittleEndian.Uint32(data)), 4, nil
	case conv.TYPE_UINT32:
		if len(data) < 4 {
			return nil, 0, fmt.Errorf("too short for uint32")
		}
		return binary.LittleEndian.Uint32(data), 4, nil
	case conv.TYPE_INT64:
		if len(data) < 8 {
			return nil, 0, fmt.Errorf("too short for int64")
		}
		return int64(binary.LittleEndian.Uint64(data)), 8, nil
	case conv.TYPE_UINT64:
		if len(data) < 8 {
			return nil, 0, fmt.Errorf("too short for uint64")
		}
		return binary.LittleEndian.Uint64(data), 8, nil
	case conv.TYPE_INT:
		if len(data) < 8 {
			return nil, 0, fmt.Errorf("too short for int")
		}
		return int(int64(binary.LittleEndian.Uint64(data))), 8, nil
	case conv.TYPE_UINT:
		if len(data) < 8 {
			return nil, 0, fmt.Errorf("too short for uint")
		}
		return uint(binary.LittleEndian.Uint64(data)), 8, nil
	case conv.TYPE_FLOAT32:
		if len(data) < 4 {
			return nil, 0, fmt.Errorf("too short for float32")
		}
		return math.Float32frombits(binary.LittleEndian.Uint32(data)), 4, nil
	case conv.TYPE_FLOAT64, conv.TYPE_FLOAT:
		if len(data) < 8 {
			return nil, 0, fmt.Errorf("too short for float64")
		}
		return math.Float64frombits(binary.LittleEndian.Uint64(data)), 8, nil
	case conv.TYPE_STRING:
		if len(data) < 2 {
			return nil, 0, fmt.Errorf("too short for string length")
		}
		strLen := int(binary.LittleEndian.Uint16(data))
		if len(data) < 2+strLen {
			return nil, 0, fmt.Errorf("too short for string data")
		}
		return string(data[2 : 2+strLen]), 2 + strLen, nil
	default:
		return nil, 0, fmt.Errorf("unknown type code: %d", typeCode)
	}
}

// ============== 缓存操作封装 ==============

// valueCacheGet 从缓存获取点位实时值
// 传入：pointId — 点位 ID
// 返回：实时值 + 是否存在
func valueCacheGet(pointId uint) (Update_Value_type, bool) {
	data, err := valueCache.Get(valueCacheKey(pointId))
	if err != nil {
		return Update_Value_type{}, false
	}
	v, err := decodeUpdateValue(data)
	if err != nil {
		return Update_Value_type{}, false
	}
	return v, true
}

// valueCacheSet 向缓存写入点位实时值
// 传入：pointId — 点位 ID；v — 要写入的实时值
func valueCacheSet(pointId uint, v Update_Value_type) {
	data := encodeUpdateValue(v)
	_ = valueCache.Set(valueCacheKey(pointId), data, 0)
}

// valueCacheLen 返回缓存中的条目数量
func valueCacheLen() int {
	return valueCache.Len()
}

// ValueCacheAllValues 返回所有点位的实时值（仅 Value_type 部分）
// 用于 publishAllData 等需要遍历所有值的场景
func ValueCacheAllValues() []model.Value_type {
	var values []model.Value_type
	valueCache.Range(func(key string, data []byte) bool {
		v, err := decodeUpdateValue(data)
		if err != nil {
			return true // 继续遍历
		}
		values = append(values, v.Value_type)
		return true
	})
	return values
}
