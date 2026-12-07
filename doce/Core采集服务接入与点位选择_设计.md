# Core 采集服务动态接入 + 点位选择器落地（设计）

> 目标：把采集服务实例从写死的 config.yaml `COLLECTORS` 段改为数据库动态管理，
> 在 Iot-Core-Web 提供"增加采集服务"的能力（粘贴采集器侧手建的 AK/SK）；
> 并让 RePointSelector 点位选择器在 Iot-Core-Web 真正可用（选采集器→换短令牌→
> 直连该采集器读点位），接入编辑器绑定面板做选点回填。
>
> **v3 更新**：点位字典表 `point_dict` 与 `/scada/tag` 页面已删除；选点器回传的元信息
> 只写编辑器本地（随画面 `binding.points` 落库），不再调 `scadaApi.point.save`。

## 一、已定决策
- **存储**：纯数据库，新建 `t_collector` 表动态增删改，**彻底废弃** YAML `COLLECTORS` 段与 `internal/config/collector.go`。
- **AK/SK 来源**：运维在采集器"AK/SK 管理"页手工创建 access_key、授予 `internal/issue-token` 权限、建好只读业务用户，再把 accessKey/secretKey/userKey 粘贴进 Core 的"新增采集服务"表单。Core 只保管、绝不下发前端，也不自动创建。
- **点位选择器**：选采集器 → 经 Core 换短令牌 → 裸 axios 带 `F-IotCollector-accountToken` 请求头直连该采集器读 tagTree/搜索点位；挂在编辑器绑定面板，选点后回填 `[采集器]裸tag` 与元信息。

## 二、不变的架构约束（沿用现状）
- 令牌通路只走采集器 issue-token 的 `renew_token` 分支（签发时会话 IP 恒置空串），
  **绝不**调采集器标准 `/auth/refresh-token`（会绑定调用方 IP，触发全账号登出）。
- 长令牌(refresh)只留 Core Redis（键 `scada:collector_token:{id}`），短令牌(access)才下发浏览器。
- secret_key / 长令牌 / userKey 只存 Core、只进后端；列表与测试响应、操作日志一律脱敏。
- `internal/repo/mysql/schema.go` 是只读比对基准，改列必须与 `deploy/iot-core-server.sql` 同步，否则启动 panic。

## 三、后端 Iot-Core-Service

### 3.1 数据表 t_collector（第 12 张表）
业务标识列 `collector_key`（= 现 COLLECTORS[].id，被 t_tag.collector_id 引用、被令牌池 key 用）。
| 列 | 类型 | 说明 |
|---|---|---|
| id | bigint unsigned PK auto | 自增主键 |
| collector_key | varchar(64) UNIQUE | 实例标识，被 t_tag.collector_id 引用 |
| name | varchar(128) | 显示名 |
| base_url | varchar(255) | 浏览器可达 HTTP 地址 |
| ws_url | varchar(255) | 浏览器可达 WS 地址，空则由 base 推导 |
| access_key | varchar(128) | HMAC AK，仅后端 |
| secret_key | varchar(255) | HMAC SK，仅后端，列表/日志脱敏 |
| user_key | varchar(128) | 代登业务用户 access_key，仅后端 |
| access_ttl | varchar(32) 默认 '15m0s' | 短令牌时长（time.Duration 串）|
| refresh_ttl | varchar(32) 默认 '168h0m0s' | 长令牌时长 |
| timeout | varchar(32) 默认 '10s' | 单次 HTTP 超时 |
| status | tinyint 默认 1 | 1 启用 0 停用 |
| remark | varchar(255) | 备注 |
| create_time / update_time | datetime | update_time ON UPDATE |

- `schema.go` 新增 t_collector 规则；`t_tag.collector_id` 注释改指 `t_collector.collector_key`。
- `deploy/iot-core-server.sql` §A 加建表 DDL，§B 加权限 id 50–54（见下），§D 计数注释 11→12 表 / 49→54 权限。

### 3.2 权限字典新增（§B，id 连续；§C 动态绑定自动纳入）
`scada:collector:query`(50)/`add`(51)/`update`(52)/`del`(53)/`test`(54)，
topic = `/config/scada/collector/{query,add,update,del,test}`。保留既有 47 list / 48 token。

### 3.3 运行时提供层（替代 config）
- 删除 `config/collector.go`，把 `Collector_type`、TTL 边界常量、`normalizeHttpBase`/`toWsBase`/校验迁移到 `internal/repo/collector`。
- `config.go` 去掉 `COLLECTORS` 字段与 `normalizeCollectors()` 调用；`config.yaml` 删除 `COLLECTORS` 段。
- 新增 `internal/repo/collector/store.go`：从 t_collector 读启用项→归一化+校验→内存缓存（RWMutex）。
  提供 `Lookup(id) (Collector_type,bool)`、`ListEnabled() []Collector_type`、`Reload()`。
- 改造引用方：`tokenpool.GetToken`/`cachedClientToken`、`collector.go`（去 config 依赖）、
  `collector_token.go` 的 list、`scada.go` 的 `scadaCheckCollectorId` 全部改走 store / 库。

### 3.4 CRUD 数据访问 `internal/repo/mysql/collector.go`
`Collector_Query`（SQL 层不 select secret_key，脱敏）/`Collector_Get`/`Collector_Add`/`Collector_Update`/`Collector_Del`；
风格对齐 scada.go（ErrDuplicateKey/ErrNotDeletable、批量上限）。
- update：secret_key 传空 → 保留原值；非空 → 替换（粘贴模型）。
- del：删除前检查是否被 t_tag.collector_id 引用，有引用 → ErrNotDeletable（409）。

### 3.5 管理接口 `internal/handler/scada_collector_admin.go`（挂 /config/scada/collector 组）
- 复用 scada 公共件；新增校验：collector_key 走 key 规则、base_url/ws_url 走 normalizeHttpBase、
  TTL 边界（accessTTL≤12h、refreshTTL>accessTTL）。
- `query/add/update/del/test`：写操作 `logOperate(Log_Type_Scada,...)` 且不记录 secret_key；
  成功后 `collector.Reload()`，改/删的 id 额外 `DropToken`。
- `test`：用提交的（或库中已存的）AK/SK/userKey 试调 issue-token，返回可达/鉴权结果，不回传令牌本身。

## 四、前端 Iot-Core-Web
- **API 层** `api/config.ts`：`scadaApi.collector` 补 query/add/update/del/test；新增类型 `ScadaCollectorAdmin`（secret 仅写入、列表不带）。
- **新页** `views/scada/collector/index.vue`：列表 + 新增/编辑弹窗（base_url/ws_url/access_key/secret_key/user_key 均 password / TTL / status / remark）+ 删除 + 测试连接；`v-perms="'scada:collector:*'"`。
- **路由** `router/modules/scada.ts`：新增 `/scada/collector` → `ScadaCollector`，title `menus.pureScadaCollector`。
- **重写** `components/RePointSelector/src/index.vue`：移除 configApi 依赖；加采集器下拉；
  经 `collectorPool` 新增 `listTagTree`/`searchPoints`（换短令牌 + 裸 axios 带 `F-IotCollector-accountToken` 直连采集器，复用令牌缓存与 401 强制续签）；confirm 回传含 tag/name/unit/dataType 的点位数组；补 `index.ts`。
- **绑定面板** `views/scada/edit/components/BindingPanel.vue`：绑定卡片里的【选点】→打开 RePointSelector→confirm 后回填 `[采集器]裸tag`，元信息只写编辑器本地（随 `binding.points` 落库）。
- **i18n** `public/locales/{zh-CN,en}.json`：补 `menus.pureScadaCollector`、`scada.collector*`、`pointSelector.collectorPick/noCollectorHint` 等键。

## 五、验证闸门
- 后端：`go build ./... && go vet ./... && gofmt -l` 全绿。
- SQL：临时库导入校验 12 表 / 54 权限 / orphan 0，随后 DROP。
- 前端：`vue-tsc --noEmit --skipLibCheck` 与 `vite build` EXIT=0。
- 冒烟：t_collector 建一条启用记录→`/collector/list` 返回不含凭据→`/collector/token` 走 store；无真实采集器时按 502/404 降级、不误 panic。

## 六、联调前需运维在采集器侧准备（三项）
1. 采集器"AK/SK 管理"新建 access_key，授予 `internal/issue-token` 权限；
2. 建一个只读业务用户（其权限决定前端能读到哪些点位）；
3. 把 accessKey / secretKey / userKey 粘贴进 Core 的"新增采集服务"表单。
