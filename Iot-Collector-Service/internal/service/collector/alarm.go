/*
* 日期: 2026.6.5 PM3:49
* 作者: 范范zwf
* 作用: 报警数据库
 */

package collector

import (
	"collector/internal/model"
	"collector/internal/repo/mysql"
	"collector/pkg/conv"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"
)

const (
	// alarmCacheTTLSecs 报警配置缓存 TTL（秒），0=永久保存
	alarmCacheTTLSecs = 0

	// alarmCacheEntrySize 单条报警配置缓存大小（字节）
	alarmCacheEntrySize = 300
)

var (
	// alarmConfigById 报警配置主存储：AlarmId → 配置（一份数据，不重复）
	alarmConfigById map[uint]Alarm_Config_type
	// alarmIdsByPoint 点位索引：PointId → 该点位的所有报警 ID
	alarmIdsByPoint map[uint][]uint
	// alarmConfigRWMu 保护上述两个 map 的读写锁
	alarmConfigRWMu sync.RWMutex

	// alarmCache 报警配置缓存，使用通用 Cache 接口（底层 bigcache）
	alarmCache Cache
)

// Alarm_Config_type 报警配置内存结构体，对应 MySQL Alarm_Config 表
// 一个点位可配多条报警规则，运行时动态更新 Status 和 Time
type Alarm_Config_type struct {
	AlarmId uint      // 报警配置 id（对应 MySQL Id）
	PointId uint      // 关联点位 id
	Config  string    // 报警条件表达式（如 "x > 100"）
	Group   int       // 报警组号
	Status  string    // 运行时状态：正常/报警/恢复/错误信息
	Time    time.Time // 最后一次状态变更时间
}

func init() {
	alarmConfigById = make(map[uint]Alarm_Config_type)
	alarmIdsByPoint = make(map[uint][]uint)

	// 初始化报警配置缓存：语义为永久保存，lifeWindow 和 cleanWindow 都传 0
	// bigcache v3 校验：CleanWindow>0 时 LifeWindow 必须 >=1s；两者同为 0 则后台清理协程不启动，
	// 条目在 ring buffer 覆盖前不会主动过期，符合 alarmCacheTTLSecs=0 的意图。
	var err error
	alarmCache, err = NewCacheForSize(0, 0, 0)
	if err != nil {
		panic("failed to init alarmCache: " + err.Error())
	}

	// 使用常量 TTL
	if alarmCacheTTLSecs == 0 {
		log.Printf("INFO 报警配置缓存已启用，永久保存（无TTL）")
	} else {
		log.Printf("INFO 报警配置缓存已启用，TTL=%ds", alarmCacheTTLSecs)
	}
}

const (
	// alarmNegativeTTL 空结果（该点位确认无报警配置）的缓存时长
	// 无报警配置的点位占多数，不缓存会导致每个采集周期都回源 MySQL；
	// 这里取较短的固定值，保证未触发 Reload 的旁路写入（如 Excel 导入）最多延迟该时长生效
	alarmNegativeTTL = 60 * time.Second

	// alarmDbBackoff MySQL 查询失败后的冷却时长，冷却期内不再回源，避免持续故障时高频重试与日志刷屏
	alarmDbBackoff = 10 * time.Second

	// alarmQueryChunk 单次回源 MySQL 的点位数量上限，避免 IN 查询占位符过多
	alarmQueryChunk = 500
)

var (
	alarmDbDownUntil atomic.Int64 // 冷却截止时间（unix nano），未到该时间不回源 MySQL
	alarmDbDown      atomic.Bool  // 是否处于故障状态，保证故障与恢复各只打印一条日志
	alarmDbFails     atomic.Int64 // 故障期间累计失败次数，恢复时一并输出

	// alarmNegativeValue freecache 空结果哨兵，序列化为 "[]"
	alarmNegativeValue = []byte("[]")
)

// alarmCacheKey 生成缓存键
// 传入：pointId — 点位 ID
// 返回：缓存键字符串 "alarm:{pointId}"
func alarmCacheKey(pointId uint) string {
	return fmt.Sprintf("alarm:%d", pointId)
}

// alarmCacheLoad 读取缓存中某点位的报警配置
// 传入：pointId — 点位 ID
// 返回：cfgs — 配置切片（命中空结果哨兵时为 nil）；hit — 是否命中
func alarmCacheLoad(pointId uint) (cfgs []Alarm_Config_type, hit bool) {
	data, err := alarmCache.Get(alarmCacheKey(pointId))
	if err != nil {
		return nil, false
	}
	if json.Unmarshal(data, &cfgs) != nil {
		// 数据异常视为未命中，回源重建
		return nil, false
	}
	return cfgs, true
}

// alarmCacheStore 写入缓存
// 传入：pointId — 点位 ID；cfgs — 报警配置，为空时写入空结果哨兵
func alarmCacheStore(pointId uint, cfgs []Alarm_Config_type) {
	data := alarmNegativeValue

	if len(cfgs) > 0 {
		var err error
		if data, err = json.Marshal(cfgs); err != nil {
			return
		}
	}

	_ = alarmCache.Set(alarmCacheKey(pointId), data, 0)
}

// alarmConfigFromMemory 从内存 map 读取某点位的报警配置
// 通过 alarmIdsByPoint 索引获取报警 ID 列表，再从 alarmConfigById 取配置
func alarmConfigFromMemory(pointId uint) ([]Alarm_Config_type, bool) {
	alarmConfigRWMu.RLock()
	defer alarmConfigRWMu.RUnlock()
	alarmIds, ok := alarmIdsByPoint[pointId]
	if !ok || len(alarmIds) == 0 {
		return nil, false
	}
	cfgs := make([]Alarm_Config_type, 0, len(alarmIds))
	for _, alarmId := range alarmIds {
		if cfg, exists := alarmConfigById[alarmId]; exists {
			cfgs = append(cfgs, cfg)
		}
	}
	return cfgs, len(cfgs) > 0
}

// alarmDbCooling 是否处于 MySQL 故障冷却期
func alarmDbCooling() bool {
	return time.Now().UnixNano() < alarmDbDownUntil.Load()
}

// alarmDbFail 记录一次 MySQL 查询失败：进入冷却期，并在故障开始时打印一条日志
func alarmDbFail(err error) {
	alarmDbDownUntil.Store(time.Now().Add(alarmDbBackoff).UnixNano())
	alarmDbFails.Add(1)
	if !alarmDbDown.Swap(true) {
		log.Printf("ERROR 查询报警配置失败，%s 内不再回源 MySQL（降级使用缓存/内存配置），错误:%s", alarmDbBackoff, err)
	}
}

// alarmDbRecover 查询成功后清除故障状态，并输出故障期间的失败次数
func alarmDbRecover() {
	alarmDbDownUntil.Store(0)
	if alarmDbDown.Swap(false) {
		log.Printf("INFO 报警配置 MySQL 查询已恢复，故障期间失败 %d 次", alarmDbFails.Swap(0))
	}
}

// alarmFillFromMemory 降级路径：把未回源的点位直接从内存 map 补进结果
// 传入：result — 累积结果；pointIds — 需要补齐的点位 ID
func alarmFillFromMemory(result map[uint][]Alarm_Config_type, pointIds []uint) {
	for _, pointId := range pointIds {
		if v, ok := alarmConfigFromMemory(pointId); ok && len(v) > 0 {
			result[pointId] = v
		}
	}
}

// alarmApplyMysqlConfigs 将 MySQL 返回的报警配置按点位分组，回填 freecache 与内存 map
// 传入：result — 累积结果；pointIds — 本批查询的点位；mysqlCfgs — MySQL 返回的配置行
// 说明：未查到配置的点位沿用内存 map，仍无则写入空结果哨兵，短期内不再回源
func alarmApplyMysqlConfigs(result map[uint][]Alarm_Config_type, pointIds []uint, mysqlCfgs []mysql.Alarm_Config_Query_type) {
	// 构建新配置数据
	newById := make(map[uint]Alarm_Config_type, len(mysqlCfgs))
	newByPoint := make(map[uint][]uint)
	grouped := make(map[uint][]Alarm_Config_type, len(pointIds))

	for _, mc := range mysqlCfgs {
		cfg := Alarm_Config_type{
			AlarmId: mc.Id,
			PointId: mc.Point_Id,
			Config:  mc.Config,
			Group:   mc.Group,
			Status:  "正常",
		}
		newById[mc.Id] = cfg
		newByPoint[mc.Point_Id] = append(newByPoint[mc.Point_Id], mc.Id)
		grouped[mc.Point_Id] = append(grouped[mc.Point_Id], cfg)
	}

	// 一次性加锁同步内存 map，避免逐点加锁
	alarmConfigRWMu.Lock()
	for alarmId, cfg := range newById {
		alarmConfigById[alarmId] = cfg
	}
	for pointId, alarmIds := range newByPoint {
		alarmIdsByPoint[pointId] = alarmIds
		result[pointId] = grouped[pointId]
	}
	alarmConfigRWMu.Unlock()

	for _, pointId := range pointIds {
		if cfgs, ok := result[pointId]; ok {
			alarmCacheStore(pointId, cfgs)
			continue
		}
		if v, ok := alarmConfigFromMemory(pointId); ok && len(v) > 0 {
			result[pointId] = v
			alarmCacheStore(pointId, v)
			continue
		}
		alarmCacheStore(pointId, nil)
	}
}

// alarmConfigFetch 批量查询点位报警配置：freecache → MySQL（多个点位合并为一次 IN 查询）→ 内存 map
// 传入：pointIds — 需要查询的点位 ID（自动忽略 0 并去重）
// 返回：pointId → 该点位的报警配置，仅包含确实有配置的点位
func alarmConfigFetch(pointIds []uint) map[uint][]Alarm_Config_type {
	result := make(map[uint][]Alarm_Config_type, len(pointIds))
	seen := make(map[uint]struct{}, len(pointIds))
	var missed []uint

	for _, pointId := range pointIds {
		if pointId == 0 {
			continue
		}
		if _, dup := seen[pointId]; dup {
			continue
		}
		seen[pointId] = struct{}{}

		// 1. 优先查 freecache，命中哨兵说明该点位已知无配置，直接不回源
		if cfgs, hit := alarmCacheLoad(pointId); hit {
			if len(cfgs) > 0 {
				result[pointId] = cfgs
			}
			continue
		}
		missed = append(missed, pointId)
	}

	if len(missed) == 0 {
		return result
	}

	// 2. 故障冷却期内不回源，整体降级到内存 map
	if alarmDbCooling() {
		alarmFillFromMemory(result, missed)
		return result
	}

	// 3. 分批回源 MySQL，多点位合并成一次 IN 查询
	for start := 0; start < len(missed); start += alarmQueryChunk {
		end := min(start+alarmQueryChunk, len(missed))
		chunk := missed[start:end]

		mysqlCfgs, err := mysql.Alarm_Config__Query(chunk, 0, 0)
		if err != nil {
			alarmDbFail(err)
			// 本批及其后各批都不再回源，统一降级
			alarmFillFromMemory(result, missed[start:])
			return result
		}
		alarmDbRecover()
		alarmApplyMysqlConfigs(result, chunk, mysqlCfgs)
	}

	return result
}

// Alarm_Config__Query 单点位报警配置查询
// 功能：三级缓存查询 freecache → MySQL → 内存 map，命中后回填上层缓存；空结果与故障均有缓存/冷却保护
// 传入：pointId — 要查询的点位 ID
// 返回：该点位的报警配置切片，bool 表示是否查到
func Alarm_Config__Query(pointId uint) ([]Alarm_Config_type, bool) {
	v, ok := alarmConfigFetch([]uint{pointId})[pointId]
	return v, ok
}

// Alarm_Config__Query_list 批量查询多个点位的报警配置
// 功能：先去重并查 freecache，未命中的点位合并成一次 MySQL IN 查询，避免逐点回源
// 传入：keys — 要查询的点位 ID 列表
// 返回：所有命中的报警配置汇总切片（按 keys 原顺序，重复 key 会重复输出）
func Alarm_Config__Query_list(keys []uint) (r []Alarm_Config_type) {
	m := alarmConfigFetch(keys)
	for _, key := range keys {
		r = append(r, m[key]...)
	}
	return
}

// Alarm_Config__Add 批量写入报警配置
// 功能：将报警配置追加到内存 map（按 AlarmId 存储，按 PointId 索引），同时同步写入 freecache
// 传入：configs — 要写入的报警配置切片
// 返回：始终返回 nil
func Alarm_Config__Add(configs []Alarm_Config_type) error {
	alarmConfigRWMu.Lock()
	defer alarmConfigRWMu.Unlock()

	// 按 PointId 分组，收集所有要更新的 key
	updatedPoints := make(map[uint]struct{})
	for _, cfg := range configs {
		alarmConfigById[cfg.AlarmId] = cfg
		alarmIdsByPoint[cfg.PointId] = append(alarmIdsByPoint[cfg.PointId], cfg.AlarmId)
		updatedPoints[cfg.PointId] = struct{}{}
	}

	// 同步写入缓存
	for pointId := range updatedPoints {
		if cfgs, ok := alarmConfigFromMemory(pointId); ok && len(cfgs) > 0 {
			if data, err := json.Marshal(cfgs); err == nil {
				_ = alarmCache.Set(alarmCacheKey(pointId), data, 0)
			}
		}
	}
	return nil
}

// Alarm_Config__Status_Update 更新报警配置状态
// 功能：根据 PointId + Config 字符串匹配具体哪条报警规则，更新其 Status 和 Time，同时同步缓存
// 传入：pointId — 点位 ID；configStr — 报警表达式（用于匹配具体规则）；status — 新状态（报警/恢复/错误信息）；t — 状态变更时间
// 返回：点位不存在或规则未匹配时返回 error，否则返回 nil
func Alarm_Config__Status_Update(pointId uint, configStr string, status string, t time.Time) error {
	alarmConfigRWMu.Lock()
	defer alarmConfigRWMu.Unlock()

	alarmIds, ok := alarmIdsByPoint[pointId]
	if !ok || len(alarmIds) == 0 {
		return fmt.Errorf("point not found")
	}

	found := false
	var updatedCfg Alarm_Config_type
	for _, alarmId := range alarmIds {
		cfg := alarmConfigById[alarmId]
		if cfg.Config == configStr {
			cfg.Status = status
			cfg.Time = t
			alarmConfigById[alarmId] = cfg
			updatedCfg = cfg
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("alarm config not found: %s", configStr)
	}

	// 同步更新缓存：重新收集该点位的所有配置
	var cfgs []Alarm_Config_type
	for _, alarmId := range alarmIds {
		cfgs = append(cfgs, alarmConfigById[alarmId])
	}
	if data, err := json.Marshal(cfgs); err == nil {
		_ = alarmCache.Set(alarmCacheKey(pointId), data, 0)
	}
	_ = updatedCfg // 避免未使用警告

	return nil
}

// Alarm_Config__Reload 报警配置全量重载
// 功能：清空缓存和表达式编译缓存 → 从 MySQL 全量加载 → 原子替换内存 map → 同步缓存
//
//	前端增删改报警配置后调用，确保内存数据与 MySQL 一致
//
// 传入：无
// 返回：无（失败时打印日志并提前返回）
func Alarm_Config__Reload() {
	// 1. 清空缓存和表达式编译缓存
	_ = alarmCache.Clear()
	alarmProgramCache = sync.Map{}

	// 2. 从 MySQL 全量加载（不持锁，在内存中构建新数据）
	mysqlCfgs, err := mysql.Alarm_Config__Query(nil, 0, 0)
	if err != nil {
		log.Printf("ERROR 报警配置重载失败: %s", err)
		return
	}

	// 3. 构建新的双 map 结构
	newById := make(map[uint]Alarm_Config_type, len(mysqlCfgs))
	newByPoint := make(map[uint][]uint)
	grouped := make(map[uint][]Alarm_Config_type)

	for _, mc := range mysqlCfgs {
		cfg := Alarm_Config_type{
			AlarmId: mc.Id,
			PointId: mc.Point_Id,
			Config:  mc.Config,
			Group:   mc.Group,
			Status:  "正常",
		}
		newById[mc.Id] = cfg
		newByPoint[mc.Point_Id] = append(newByPoint[mc.Point_Id], mc.Id)
		grouped[mc.Point_Id] = append(grouped[mc.Point_Id], cfg)
	}

	// 4. 一次性原子替换内存 map，避免清空和写入之间的竞态窗口
	alarmConfigRWMu.Lock()
	alarmConfigById = newById
	alarmIdsByPoint = newByPoint
	alarmConfigRWMu.Unlock()

	// 5. 同步写入缓存
	for pointId, cfgs := range grouped {
		if data, err := json.Marshal(cfgs); err == nil {
			_ = alarmCache.Set(alarmCacheKey(pointId), data, 0)
		}
	}

	log.Printf("INFO 报警配置重载完成，共 %d 条", len(mysqlCfgs))
}

/*
******************报警模块******************
 */

// Alarm_type 报警事件结构体，报警触发时通过 alarmBus 发布
// 包含报警配置信息、当前点位值和状态（报警/恢复/错误）
type Alarm_type struct {
	Id      uint      // 报警配置 id
	PointId uint      // 触发报警的点位 id
	Time    time.Time // 触发时间
	Config  string    // 触发报警的表达式
	Group   int       // 报警组号
	Status  string    // 状态：报警/恢复/错误信息

	Type  int // 点位值类型
	Value any // 当前点位值
}

// alarmBus 报警事件总线，报警判断触发后通过此总线分发
// 订阅者：init() 中的 MySQL 写入回调
var alarmBus bus[[]Alarm_type]

// Alarm_Publisher 报警事件发布
// 功能：将触发的报警事件分发到 alarmBus 的所有订阅者（如 MySQL Alarm_Data 表写入）
// 传入：v — 本批次触发的报警事件切片
// 返回：nil 或发布过程中的首个错误
func Alarm_Publisher(v []Alarm_type) error {
	if len(v) == 0 {
		return nil
	}
	return alarmBus.Publish(v)
}

// Alarm_Subscriber 注册报警事件订阅者
// 功能：注册回调函数，当报警事件触发时被调用
// 传入：fn — 订阅回调，接收本批次触发的报警事件切片
// 返回：无（内部忽略 Subscribe 返回的 unsubscribe）
func Alarm_Subscriber(fn func([]Alarm_type) error) {
	alarmBus.Subscribe(fn)
}

/*
******************报警业务判断******************
 */

// alarmProgramCache 缓存已编译的表达式程序，key 为报警配置 AlarmId
// 每条报警配置独立缓存，即使表达式相同，不同点位的值类型可能不同，编译结果不能混用
var alarmProgramCache sync.Map // map[uint]*vm.Program

// getOrCompileAlarmProgram 获取或编译报警表达式
// 功能：从 alarmProgramCache 按 AlarmId 查找已编译的 *vm.Program，未命中则编译并缓存
// 传入：alarmId — 报警配置 id（缓存唯一标识）；config — 报警条件表达式字符串（如 "x > 100"）；env — 表达式环境变量（用于类型推断）
// 返回：编译后的 *vm.Program（可并发安全 Run），或编译错误
func getOrCompileAlarmProgram(alarmId uint, config string, env map[string]any) (*vm.Program, error) {
	if cached, ok := alarmProgramCache.Load(alarmId); ok {
		if p, castOK := cached.(*vm.Program); castOK && p != nil {
			return p, nil
		}
		// 命中但类型异常/为空：删除脏条目并重新编译，避免裸断言 panic（本函数处于报警判断热路径）
		alarmProgramCache.Delete(alarmId)
	}
	prog, err := expr.Compile(config, expr.Env(env))
	if err != nil {
		return nil, err
	}
	alarmProgramCache.Store(alarmId, prog)
	return prog, nil
}

// alarmJudgmentSingle 单条报警配置的业务判断
// 功能：用 expr 表达式引擎求值 cfg.Config，x 代表点位值
//
//	表达式结果为 true → 报警，false → 恢复，编译/执行错误 → 错误信息写入 Status
//
// 传入：new — 本条采集的点位值；cfg — 单条报警配置
// 返回：报警事件结构体 + true 表示判断完成；零值 + false 表示配置无效跳过
func alarmJudgmentSingle(new model.Value_type, cfg Alarm_Config_type) (Alarm_type, bool) {
	if cfg.Config == "" || cfg.Config == "null" {
		return Alarm_type{}, false
	}
	if cfg.Group == 0 {
		return Alarm_type{}, false
	}

	// env 用map[string]any承载，x是什么类型直接放进去
	env := map[string]any{
		"x": new.Value,
	}
	// 从缓存获取已编译的表达式程序，首次编译后缓存，后续直接复用
	program, compileErr := getOrCompileAlarmProgram(cfg.AlarmId, cfg.Config, env)

	var alarmVal bool
	var runErr error
	if compileErr != nil {
		log.Printf("ERROR 报警【%d】 点位【%d】 表达式编译失败, config: %s, error: %s", cfg.AlarmId, new.PointId, cfg.Config, compileErr)
	} else {
		var res any
		res, runErr = expr.Run(program, env)
		if runErr != nil {
			log.Printf("ERROR 报警【%d】 点位【%d】 表达式执行失败, config: %s, error: %s", cfg.AlarmId, new.PointId, cfg.Config, runErr)
		} else {
			alarmVal = conv.AnyToBool(res)
		}
	}

	r := Alarm_type{
		Id:      cfg.AlarmId, // 报警id
		PointId: new.PointId, // 点位id
		Time:    new.Time,    // 时间
		Config:  cfg.Config,  // 配置
		Group:   cfg.Group,   // 组
		Status:  "",          // 状态 报警/恢复/错误信息
		Type:    new.Type,    // 点位类型
		Value:   new.Value,   // 点位值
	}
	if compileErr != nil {
		r.Status = compileErr.Error()
	} else if runErr != nil {
		r.Status = runErr.Error()
	} else if alarmVal {
		r.Status = "报警"
	} else {
		r.Status = "恢复"
	}

	return r, true
}

// alarmJudgmentWithCfgs 使用已获取的报警配置执行单点位报警判断
// 传入：new — 本条采集的点位值；cfgs — 该点位的报警配置切片
// 返回：触发的报警事件切片 + true；配置为空或无报警时返回 nil + false
func alarmJudgmentWithCfgs(new model.Value_type, cfgs []Alarm_Config_type) ([]Alarm_type, bool) {
	if len(cfgs) == 0 {
		return nil, false
	}

	var alarms []Alarm_type
	for _, cfg := range cfgs {
		a, ok := alarmJudgmentSingle(new, cfg)
		if !ok {
			continue
		}
		// 更新状态
		Alarm_Config__Status_Update(new.PointId, cfg.Config, a.Status, new.Time)
		alarms = append(alarms, a)
	}

	if len(alarms) == 0 {
		return nil, false
	}
	return alarms, true
}

// Alarm_Judgment 单点位报警判断
// 功能：查询该点位的所有报警配置，逐条调用 alarmJudgmentSingle 判断表达式，
//
//	每条判断后更新配置状态（Alarm_Config__Status_Update），汇总所有触发的报警
//
// 传入：new — 本条采集的点位值
// 返回：触发的报警事件切片 + true；无报警或 PointId==0 时返回 nil + false
func Alarm_Judgment(new model.Value_type) ([]Alarm_type, bool) {
	if new.PointId == 0 {
		log.Printf("ERROR 获取报警配置失败: PointId==0 ")
		return nil, false
	}

	cfgs, ok := Alarm_Config__Query(new.PointId)
	if !ok {
		return nil, false
	}
	return alarmJudgmentWithCfgs(new, cfgs)
}

// Alarm_Judgment_list 批量报警判断
// 功能：先批量取回本批次点位的报警配置（未命中缓存的点位合并成一次 MySQL 查询），
//
//	再逐点判断报警，汇总后通过 Alarm_Publisher 发布
//
// 传入：new_list — 本批次采集的点位值切片
// 返回：始终返回 nil（满足 bus 订阅回调签名）；仅在产生报警数据时才实际发布
func Alarm_Judgment_list(new_list []model.Value_type) error {
	alarm_list := make([]Alarm_type, 0, len(new_list))

	// 点位去重后一次性获取配置，避免每个点位每轮都回源 MySQL
	pointIds := make([]uint, 0, len(new_list))
	for _, new := range new_list {
		pointIds = append(pointIds, new.PointId)
	}
	cfgMap := alarmConfigFetch(pointIds)

	for _, new := range new_list {
		alarms, ok := alarmJudgmentWithCfgs(new, cfgMap[new.PointId])
		if !ok {
			continue
		}
		alarm_list = append(alarm_list, alarms...)
	}

	// 只在有报警数据时才发布
	if len(alarm_list) == 0 {
		return nil
	}

	return Alarm_Publisher(alarm_list)
}

// init 报警模块初始化：
// 1. 订阅 updateBus → 值变化时触发报警判断
// 2. 订阅 alarmBus → 报警触发时写入 MySQL Alarm_Data 表
func init() {
	// 值变化 → 报警判断
	updateBus.Subscribe(func(v []model.Value_type) error {
		if len(v) == 0 {
			return nil
		}

		var a []model.Value_type
		for _, new := range v {
			if new.PointId == 0 {
				continue
			}

			if new.Value == nil {
				continue
			}

			a = append(a, new)
		}

		// 过滤后为空则无需判断，避免空切片进入批量流程
		if len(a) == 0 {
			return nil
		}

		return Alarm_Judgment_list(a)
	})

	// 报警触发 → 写入 MySQL
	alarmBus.Subscribe(func(alarm_list []Alarm_type) error {
		var alarmData []mysql.Alarm_Data_Add_type
		for _, alarm := range alarm_list {
			alarmData = append(alarmData, mysql.Alarm_Data_Add_type{
				Alarm_Id: alarm.Id,
				Status:   alarm.Status,
				Time:     alarm.Time,
			})
		}
		if len(alarmData) == 0 {
			return nil
		}
		return mysql.Alarm_Data__Add(alarmData...)
	})
}
