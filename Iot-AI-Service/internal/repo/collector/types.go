/*
* 日期: 2026.12.07
* 作用: 采集服务只读客户端的数据类型。
*
*       采集器的数据结构体没有 json tag，序列化后就是 Go 原字段名（PascalCase），
*       因此这里的字段名必须与 Iot-Collector-Service 的
*       mysql.Point_Config_type / influxdb 查询结果逐字一致。
 */
package collector

import "time"

// Point_Config 点位字典条目（/config/point/search 与 /config/point/query 的元素）。
// RW_Cancel 读写方式：1=禁止 2=只读 3=只写 4=读写；Value_Type 为数字枚举。
type Point_Config struct {
	Id            uint
	Drive_Id      uint
	Tag           string
	Description   string
	Config        string
	Conversion    string
	RW_Cancel     int
	Value_Type    int
	Creation_Time time.Time
}

// History_Data_Req /history/data/query 入参（字段名与采集器 handler 一一对应）。
// Page 从 1 开始（0 会算出负偏移，采集器侧会 panic，因此本客户端强制 >=1）。
type History_Data_Req struct {
	Tag       string    `json:"tag"`
	StartTime time.Time `json:"startTime"`
	EndTime   time.Time `json:"endTime"`
	Page      uint      `json:"page"`
	PageSize  uint      `json:"pageSize"`
}

// History_Sample 一条历史样本：采集器按时间点聚合该时刻的 value_* 字段。
// Value 可能是 float64 / bool / string，由使用方自行转换。
type History_Sample struct {
	Time  time.Time `json:"Time"`
	Tag   string    `json:"Tag"`
	Field string    `json:"Field"`
	Value any       `json:"Value"`
	Msg   string    `json:"Msg"`
}

// History_Data_Resp /history/data/query 的 Data 结构。
type History_Data_Resp struct {
	Data  []History_Sample `json:"data"`
	Total int64            `json:"total"`
}
