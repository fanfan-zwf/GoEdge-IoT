# 火山方舟 AI 服务接入（在线问答 MVP）

## 摘要

新建与 Core / User / Collector 并列的独立服务 `Iot-AI-Service`：Go 1.27 + Gin，端口 **8106**，库 `iot-ai-server`，Redis **db 7**。复用 `Iot-User-Service` 的令牌校验与 RBAC（AK/SK 换内部令牌 → `/internal/auth/check`），复用 `Iot-Collector-Service` 的点位字典与历史数据（AK/SK HMAC 直连）。前端在 `Iot-Core-Web` 增加 `/ai/chat` 页面与组态运行页 AI 抽屉。

首期交付：`POST /ai/chat`（SSE 流式）+ `get_tag_dict`/`query_ts_data` 两个工具 + Agent 循环（≤4 轮/45s）+ 会话与消息落库 + 会话/反馈接口 + 前端聊天 UI + 权限种子 + 文档。
首期不做：RAG 知识库、文档入库、训练样本/精调/灰度、`get_alarm_list`、`citation`/`action` 事件、项目级隔离、多采集器路由。
**不改动 `Iot-Core-Service` 任何代码**（仅根 README 增补一条文档链接）。

---

## 1. 架构与调用链

```
浏览器 /ai/chat ──(F-User-accountToken, fetch+SSE)──> Iot-AI-Service:8106
                                                        ├─ 内部令牌/AK-SK ─> Iot-User-Service:8105 /internal/*
                                                        ├─ 点位字典/历史数据 ─> Iot-Collector-Service:8103
                                                        └─ OpenAI 兼容 SSE ─> ark.cn-beijing.volces.com/api/v3
```

- AI 服务无独立 RBAC 实现：每次请求把 `令牌 + ClientIP + Method + 完整 Path` 转发用户服务 `/api/v1.0/internal/auth/check`，主题为 `/ai/chat` 等。
- 用户服务新增内部客户端 `ai-service`（AK/SK），与 Core 的 `core-service` 并存。
- 采集器为 AI 单独建 `api_key = ai-service` + API 角色，只授只读主题。

| 项 | 值 |
|---|---|
| 端口 | 8106 |
| MySQL | `iot-ai-server` |
| Redis | db 7（仅限流/并发锁） |
| 模块名 / 二进制 | `module ai` / `bin/ai-service` |
| 依赖 | gin、go-sql-driver/mysql、go-redis/v9、go-yaml/yaml（与 Core 同版本） |

---

## 2. 新建 `Iot-AI-Service`

### 2.1 目录结构

```
Iot-AI-Service/
├── cmd/server/main.go
├── configs/config.yaml
├── deploy/iot-ai-server.sql          # 建库 + 4 张表
├── deploy/collector_grant.sql        # 采集器侧 api_key + API 角色 + 授权（含占位 SK）
├── internal/config/{config.go,log.go}
├── internal/handler/{server.go,router.go,userauth.go,auth.go,ai.go,conversation.go,feedback.go,status.go,ai.md}
├── internal/agent/{agent.go,prompt.go,timeparse.go,guard.go,registry.go,tool_tag.go,tool_ts.go}
├── internal/repo/ark/{client.go,sse.go,types.go}
├── internal/repo/collector/{client.go,types.go}
├── internal/repo/mysql/{mysql.go,conversation.go,message.go,feedback.go,schema.go}
├── internal/repo/redis/{redis.go,limit.go}
├── pkg/security/key.go               # 复制 Core 的随机 key 生成
├── Makefile run.sh stop.sh README.md
└── bin/ logs/
```

`run.sh`/`stop.sh`/`Makefile` 逐条照抄 `Iot-Core-Service` 的同名文件，只改 `BIN_NAME=ai-service`、注释、模块名；`run.sh` 保持“PID 防重复、二进制缺失才编译、run 日志保留 30 份、启动后 2s 存活检查”。

### 2.2 `configs/config.yaml`（完整键）

```yaml
APP: {version: v1.0, sn: "0", label: ai}
MYSQL: {dsn: "root:123456@tcp(127.0.0.1:3306)/iot-ai-server?charset=utf8mb4&parseTime=True&loc=Local"}
REDIS: {ip: 127.0.0.1, post: 6379, passwd: "", database: 7}
LOG: {enable: true, path: ./logs, cacheTTL: 30, flags: Ldate Lmicroseconds Llongfile}
API:
  enable: true
  ip: 0.0.0.0
  post: 8106
  header:
    - {key: Access-Control-Allow-Origin, value: "*"}
    - {key: Access-Control-Allow-Methods, value: "POST, GET"}
    - {key: Access-Control-Allow-Headers, value: "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, F-User-accountToken, F-User-refreshToken"}
USER_API: {base_url: "http://127.0.0.1:8105", access_key: "ai-service", secret_key: "<与用户服务 INTERNAL.clients 一致>", timeout: 5s}
ARK:
  base_url: "https://ark.cn-beijing.volces.com/api/v3"
  api_key: "<方舟 API Key>"
  endpoint_id: "ep-xxxxxxxx"     # 作为请求体 model 字段
  model_name: ""                 # 仅 meta 展示，留空取 endpoint_id
  temperature: 0.3
  max_tokens: 1024
  timeout: 30s                   # 单次模型 HTTP 超时
AGENT:
  max_tool_rounds: 4
  total_timeout: 45s
  tool_timeout: 8s               # 单个工具总上限（含分页，单页受 COLLECTOR.timeout 约束）
  history_rounds: 3
  max_message_len: 500
COLLECTOR:
  base_url: "http://127.0.0.1:8103"
  access_key: "ai-service"
  secret_key: "<采集器后台生成>"
  timeout: 3s                    # 单页 HTTP 超时
  page_size: 1000
  max_samples: 20000             # 单次查询最多拉取的原始样本数
LIMIT: {chat_per_minute: 5}      # 每用户每分钟问答次数
```

`config.go` 提供与现有服务一致的默认值回填 + `checkAppVersion`；`log.go` 复制 Core 的按天日志实现。

### 2.3 鉴权中间件（复制并裁剪 Core）

- `userauth.go`：照搬 Core 的 `userServiceCheck / userServiceRbacCheck / userServiceTokenIssue / userServiceTokenRefresh / hmacSignature`，只改配置来源。
- `auth.go`：无令牌 401；调 `/internal/auth/check`；200 通过并把 `access_key`、`user_id`（`Data.User_Id`）写入 `ctx`；401/403 原样透传；其他映射 520。**不读 body**（SSE 请求体留给 handler）。
- 所有 `/api/v1.0/ai/*` 都在鉴权中间件之后，无豁免路径；`OPTIONS` 由 CORS 中间件提前 200。

---

## 3. 数据库设计（`deploy/iot-ai-server.sql`）

建库 `iot-ai-server`（utf8mb4），4 张表（列名与设计文档 §8 保持一致，补 `user_id` 与 `status`）：

| 表 | 字段 |
|---|---|
| `ai_conversation` | `id`、`conversation_key VARCHAR(64) UNIQUE`、`user_id BIGINT`、`title VARCHAR(120)`、`last_tag VARCHAR(255)`、`last_range_start/last_range_end DATETIME`、`last_intent VARCHAR(32)`、`model_used VARCHAR(64)`、`msg_count INT`、`created_at`、`updated_at`；索引 `(user_id, updated_at)` |
| `ai_message` | `id`、`conversation_id`、`seq INT`、`role VARCHAR(16)`、`content MEDIUMTEXT`、`content_type VARCHAR(16) default 'text'`、`status TINYINT`（0=生成中 1=正常 2=中断 3=错误）、`citations JSON`、`actions JSON`、`tokens_in/tokens_out INT`、`latency_ms INT`、`created_at`；索引 `(conversation_id, seq)` |
| `ai_tool_trace` | `id`、`conversation_id`、`message_id`、`round_no INT`、`tool_name VARCHAR(64)`、`arguments_json JSON`、`arguments_raw TEXT`、`result_json JSON`、`result_snapshot MEDIUMTEXT`、`ok TINYINT`、`error_code VARCHAR(32)`、`duration_ms INT`、`created_at`；索引 `(conversation_id)`、`(tool_name, created_at)` |
| `ai_feedback` | `id`、`conversation_id`、`message_id`、`user_id`、`rating TINYINT`、`reason_code VARCHAR(32)`、`comment VARCHAR(500)`、`corrected_answer MEDIUMTEXT`、`created_at`；唯一键 `(message_id, user_id)` |

- `internal/repo/mysql/schema.go`：仿 Core 的 `TableRule/ColumnRule`，启动时只读比对 4 张表，缺表/缺列直接 FATAL 退出，**不自动建表**。
- 启动时执行一次 `UPDATE ai_message SET status=3 WHERE status=0`，清理上次崩溃遗留的“生成中”消息。

---

## 4. `Iot-User-Service` 改造（支持多内部客户端）

### 4.1 配置与配置结构

`INTERNAL` 增加 `clients` 列表，保留旧 `access_key/secret_key` 兼容 Core：

```yaml
INTERNAL:
  access_key: "core-service"
  secret_key: "2c4a..."
  access_ttl: 15m
  refresh_ttl: 168h
  clients:
    - name: "ai-service"
      access_key: "ai-service"
      secret_key: "<openssl rand -hex 32>"
```

`config.go`：新增 `Internal_Client_type{Name, Access_Key, Secret_Key}` 与 `Clients []Internal_Client_type`；新增 `Internal_Credential(ak) (sk string, ok bool)`（先查 clients，再回落旧单对）。

### 4.2 换票与续签记录真实 AK

- `internal_token.go`：
  - `internalHmacVerify` 返回值改为 `(ak string, reason string, ok bool)`；AK 不再与唯一值比较，改为 `Internal_Credential(ak)` 取 SK 验签。
  - `issueInternalToken(ak string)`：Redis `Internal_Token_Info.Access_Key` 写实际 AK，不再写死配置值。
  - 新增 `CtxKeyInternalAccessKey`；换票/续签 handler 从 ctx 取 AK 调用。
- `internal.go` `Internal_Middleware`：
  - `PathInternalToken`：验签通过后 `ctx.Set(CtxKeyInternalAccessKey, ak)`。
  - `PathInternalTokenRefresh`：`Internal_Refresh_Token_Get` 拿到 info 后 `ctx.Set(CtxKeyInternalAccessKey, info.Access_Key)`（旧令牌无 AK 时回退旧配置值）。
  - 其他内部接口不变。
- 兼容性：`clients` 为空时行为与现在完全一致，Core 无需改动、无需重启后重新换票。

### 4.3 AI 权限种子

`deploy/iot-user-server.sql` §B 追加 6 条（id 73–78），并同步新增 `deploy/migrate_ai_perms.sql`（给存量库，包含种子 + 重跑 §C.2 的超管动态绑定，全幂等）：

| id | perm_code | topic_key | remark |
|---|---|---|---|
| 73 | `ai:chat` | `/ai/chat` | 发起 AI 问答（SSE） |
| 74 | `ai:conversation:query` | `/ai/conversation/query` | 查询本人会话列表 |
| 75 | `ai:conversation:messages` | `/ai/conversation/messages` | 读取本人会话消息 |
| 76 | `ai:conversation:del` | `/ai/conversation/del` | 删除本人会话 |
| 77 | `ai:feedback:add` | `/ai/feedback/add` | 提交回答反馈 |
| 78 | `ai:status` | `/ai/status` | 查询 AI 服务状态 |

普通角色需在「角色权限」页勾选这 6 项后才能使用 AI 页面。

---

## 5. 采集服务接入准备（`deploy/collector_grant.sql`）

在 `iot-collector-server` 库执行（SK 占位，部署时替换为 `openssl rand -hex 32`，并同步写入 AI 服务 `COLLECTOR.secret_key`）：

```sql
INSERT INTO api_key (Access_Key,Name,Secret_Key,Enable,Access_Token_TTL,Refresh_Token_TTL,Create_Time,Update_Time)
VALUES ('ai-service','AI 智能问答服务','<SK>',1,'15m0s','168h0m0s',NOW(),NOW())
ON DUPLICATE KEY UPDATE Secret_Key=VALUES(Secret_Key),Enable=1,Update_Time=NOW();

INSERT INTO t_permission (perm_code,topic_key,match_sort,effect,remark,status) VALUES
 ('ai:history:query','/history/data/query',0,1,'AI 读取历史时序数据',1),
 ('ai:point:query','/config/point/query',0,1,'AI 读取点位字典',1)
ON DUPLICATE KEY UPDATE topic_key=VALUES(topic_key),status=1;

INSERT INTO t_api_role (role_code,role_name,sort,status,remark)
VALUES ('ai_service','AI 智能问答服务',0,1,'采集器只读：点位字典 + 历史数据')
ON DUPLICATE KEY UPDATE role_name=VALUES(role_name),status=1;

INSERT INTO t_role_permission (role_type,role_id,perm_id,is_enabled)
SELECT 2,r.id,p.id,1 FROM t_api_role r JOIN t_permission p
 WHERE r.role_code='ai_service' AND p.perm_code IN ('ai:history:query','ai:point:query')
ON DUPLICATE KEY UPDATE is_enabled=1;

INSERT INTO t_api_client_role (client_id,role_id,is_enabled)
SELECT k.Id,r.id,1 FROM api_key k JOIN t_api_role r
 WHERE k.Access_Key='ai-service' AND r.role_code='ai_service'
ON DUPLICATE KEY UPDATE is_enabled=1;
```

采集器接口契约（AI 侧只读调用，HMAC 头 `X-AccessKey/X-Timestamp/X-Nonce/X-Signature`，签名原文 `timestamp+nonce+path+body`，窗口 ±60s）：

- `POST /api/v1.0/config/point/search`：入参 `{tag:"%kw%", quantity:≤30}`，返回 `Point_Config[]`（PascalCase：`Id/Tag/Description/Value_Type/RW_Cancel`）。**只按 Tag LIKE**，不支持中文描述。
- `POST /api/v1.0/config/point/query`：入参 `{page,pageSize}`，`page=0` 返回全量；AI 用 `pageSize=500` 分页拉全量并做进程内 5 分钟缓存（上限 5000 点），用于中文名/描述匹配。
- `POST /api/v1.0/history/data/query`：入参 `{tag, startTime, endTime, page, pageSize}`，返回 `{data:[{Time,Tag,Field,Value,Msg}],total}`，**倒序、无聚合**。

---

## 6. AI 服务实现

### 6.1 方舟客户端 `internal/repo/ark`

- `POST {base_url}/chat/completions`，`Authorization: Bearer {api_key}`，`stream:true`，`stream_options:{include_usage:true}`，`temperature:0.3`，`max_tokens:1024`，`model:endpoint_id`。
- SSE 解析：按 `\n\n` 切事件，忽略 `:` 注释行；`data: [DONE]` 结束；逐块反序列化 `choices[0].delta`（`content`、`tool_calls[{index,id,type,function:{name,arguments}}]`）与 `finish_reason`，最后一帧取 `usage`。
- 对外 API：`Stream(ctx, req, onEvent func(Event) error) (Usage, error)`，由调用方决定如何累积；客户端只负责“解析 + 转发”。
- 重试：429/500/502/503/504 重试 2 次（500ms、1500ms），**仅在本轮尚未向前端输出任何 delta 时重试**；已输出则直接报错，避免重复文本。
- 熔断：进程内状态机，连续 5 次失败后熔断 60s，期间直接返回 `AI_UPSTREAM_TIMEOUT`；成功一次清零。单实例部署，多实例时再迁 Redis（写进 ai.md）。
- 不记录 API Key、不打印完整请求头；错误日志只记状态码与响应体前 500 字节。

### 6.2 Agent 编排 `internal/agent`

请求消息顺序：`system`（§6.6 工业 Prompt 全文，raw string 常量）→ `system`（当前时间 `2006-01-02 15:04:05 周一 +08:00`）→ 历史最近 3 轮 `user/assistant`（各截断 4000 字，**不带历史 tool 消息**）→ 本轮 `user`（预处理后的内容）→ 可选 `system`（`context.selectedTag` / `sceneName` / 上一轮 `last_tag`+`last_range_*` 提示）。

预处理 `timeparse.go`：正则识别 `今天/昨天/前天/最近N天/近N天/本周/上周/本月/上个月/今年/昨晚/今早/N月N日|号`，换算成绝对区间并追加一条 `system`「时间提示：用户所说『昨天』= 2026-12-06T00:00:00+08:00 ~ 2026-12-06T23:59:59+08:00」；无法解析时不注入，交给模型按 System Prompt 追问。

循环 `agent.Run(ctx, conv, userMsg, emit)`：

1. 调方舟流式；文本 delta 立即 `emit(status/delta)`；`tool_calls` 按 `index` 累积 `arguments`，`id` 取第一片，缺失则生成 `call_<index>`。
2. `finish_reason == tool_calls` → 按 index 升序执行工具（顺序执行，逐个 3s/8s 超时）；每次执行前 `status`：`{stage:"tool", text:"正在查询点位字典"/"正在查询时序数据", tool:name}`。
3. 工具结果以 `role:"tool"` + `tool_call_id` 回填，继续下一轮；工具错误（含 TAG 不存在、无权限、跨度超限、无数据）**一律作为 tool 内容回传，不中断对话**。
4. 同一请求内按 `(tool_name, 规范化 arguments)` 缓存结果，重复调用直接复用。
5. 第 4 轮仍要求工具时，最后一轮请求不再带 `tools`，强制模型总结已有结果。
6. 整轮 `context.WithTimeout(45s)`；超时发 `error{code:"AI_UPSTREAM_TIMEOUT"}` 并保存已生成内容（status=2）。
7. 结束：`Guard` 后校验（命中 `系统提示词|prompt|API ?Key|sk-|Bearer ` 等替换为保守回答；命中 `已(为你|帮您)?(关闭|启动|修改|删除|重启|下发)` 追加“AI 仅能查询与解释，不会执行写操作”；≤4000 字）→ `done` 事件 → 落库。
8. 成功工具调用后更新会话 `last_tag / last_range_start / last_range_end / last_intent='ts_query'`；所有轮次写 `ai_tool_trace`（`result_snapshot` 存聚合后的 JSON，不存 2 万条原始点）。

### 6.3 工具定义与实现

`registry.go` 定义 `Tool{Name, Definition() json.RawMessage, Run(ctx, args) (any, error)}`，白名单只注册 2 个（不做配置化，二期再抽）。

**`get_tag_dict`**（对齐设计文档 §4.4，v1 去掉 `projectId`，文档注明原因）：
参数 `keyword:string 必填`、`limit:number 默认 5 最大 10`。
流程：`/config/point/search`（`%keyword%`）→ 命中不足则用全量字典缓存按 Tag/Description 不区分大小写模糊匹配 → 合并去重取前 limit。
返回 `{keyword, candidates:[{tag,name,dataType,readWrite,matchScore}], ambiguous}`；`ambiguous=true` 当首两个候选分数差 <0.1，Prompt 要求模型反问。

**`query_ts_data`**（参数与返回严格对齐 §4.2）：
参数：`tag`（必填）、`startTime`/`endTime`（ISO8601）、`agg` 枚举 `raw|avg|max|min|sum|count`（默认 avg）、`threshold:number`（可选）、`interval` 枚举 `1m|5m|15m|1h|1d`（可选）。
校验顺序：tag 必须与字典 Tag **精确相等**（否则 `{"error":"TAG_NOT_FOUND",...,"candidates":[...]}`）；`start<end`；`end ≤ now+1min`；跨度 ≤31 天；`interval` 最小 1m。
取数：调用 `/history/data/query` 分页（pageSize=1000）直到 `total` 或 20000 条上限；按 Time 升序重排；`Value` 转 float64（bool/字符串计入 `nonNumeric`）。
聚合：统计 `max/maxAt/min/minAt/avg/sum/count`；`threshold` 存在时统计 `overThreshold{count,durationSec,firstAt}`（相邻超限样本间隔累加，单点按采样间隔估算）；`raw` 或带 `interval` 时按桶聚合降采样，**序列最多 200 点**。
返回：`{tag,unit:"",range,agg,max,maxAt,min,minAt,avg,sampleCount,threshold,overThreshold,quality:{missingRate,valid},series?}`；无数据返回 `{"error":"NO_DATA"}`；上游超时 `{"error":"UPSTREAM_TIMEOUT"}`。

### 6.4 接口契约（全部挂在 `/api/v1.0`）

| 方法 | 路径 | 入参 | 出参 |
|---|---|---|---|
| POST | `/ai/chat` | `{conversationKey?, message, context?:{selectedTag?, sceneName?}}` | `text/event-stream` |
| POST | `/ai/conversation/query` | `{page, pageSize, keyword?}` | `{list:[{conversationKey,title,msgCount,lastTag,updatedAt}],total}` |
| POST | `/ai/conversation/messages` | `{conversationKey, limit?}` | `{conversation:{conversationKey,title}, list:[{id,seq,role,content,status,createdAt,feedback?}]}` |
| POST | `/ai/conversation/del` | `{keys:[]}` | 删除本人会话 + 消息 + 轨迹（级联） |
| POST | `/ai/feedback/add` | `{messageId,rating,reasonCode?,comment?,correctedAnswer?}` | upsert（`message_id,user_id` 唯一） |
| GET | `/ai/status` | — | `{arkConfigured,model,collectorConfigured,breakerOpen,limitPerMinute}` |

`/ai/chat` 前置校验（任何 SSE 头写出之前，失败按普通 JSON 返回 `{Code,Msg,Data}`）：
1. 消息长度 ≤500 字，否则 417。
2. Redis 每分钟计数 `ai:chat:rpm:{uid}:{unixMinute}` > 5 → 429 `AI_RATE_LIMIT`。
3. Redis `SET ai:chat:busy:{uid} NX EX 120` 失败 → 429「上一条回答仍在生成」；defer 释放。Redis 故障时记 WARN 并放行（fail-open）。
4. `ARK.api_key/endpoint_id` 为空 → 503 `AI_CONFIG_MISSING`。

SSE 响应头：`Content-Type: text/event-stream; charset=utf-8`、`Cache-Control: no-cache`、`Connection: keep-alive`、`X-Accel-Buffering: no`。事件只发 5 种（`citation`/`action` 预留，前端忽略未知事件）：

```
event: meta    data: {"conversationKey":"...","messageId":123,"model":"ep-..."}
event: status  data: {"stage":"thinking|tool|writing","text":"正在理解问题","tool":""}
event: delta   data: {"text":"昨天最高 "}
event: done    data: {"messageId":123,"tokensIn":4520,"tokensOut":780,"latencyMs":3200}
event: error   data: {"code":"AI_UPSTREAM_TIMEOUT","message":"AI 服务响应超时，请稍后再试"}
```

客户端断开：监听 `ctx.Request.Context().Done()`，取消方舟请求，已生成内容按 status=2 落库，不发 `done`。

落库顺序：建/取会话（校验 `user_id` 归属）→ 插入 user 消息 → 插入 assistant 空消息（status=0）→ 立刻发 `meta`（messageId 即该行 id）→ 流式结束更新 content/status/tokens/latency → `msg_count += 2`。

会话标题：首条用户消息前 20 个字符。历史上下文只取最近 3 轮，不含 tool 消息。

---

## 7. 前端 `Iot-Core-Web`

### 7.1 地址解析与请求分发（`src/api/config.ts`）

- `platform-config.json` 增加 `"AiServer": "192.168.220.40:8106"`。
- 仿用户服务：`DEFAULT_AI_PORT=8106`、`getAiBaseServer()`（`AiServer`/`VITE_AI_SERVER` → Core 主机换 8106 → 同源返回空串）、`resolveAiBaseURL()`、`isAiServiceUrl()`（前缀 `/ai/`）。
- 请求拦截器改为三分支：AI → `resolveAiBaseURL()`；用户服务 → `resolveUserBaseURL()`；其余 → `resolveBaseURL()`。
- 导出 `refreshAccessToken()`（当前为私有），供流式 401 重试复用。

### 7.2 新增文件

```
src/api/ai.ts                 # 流式 fetch + 5 个普通接口
src/views/ai/index.vue        # 页面骨架：左侧会话列表 + 右侧聊天区
src/views/ai/types.ts
src/views/ai/composables/useAiStream.ts
src/views/ai/components/{AiChatPanel.vue,AiMessageItem.vue,AiInputBar.vue}
src/router/modules/ai.ts
```

- `useAiStream.ts`：`fetch(resolveAiBaseURL()+"/ai/chat")`，带 `ACCOUNT_TOKEN_HEADER`；401 时 `refreshAccessToken()` 后重试一次；`ReadableStream` + `TextDecoder(stream:true)`，**保留 buffer 尾巴**、`\r\n` 归一为 `\n`、按空行切事件；`AbortController` 支持停止；只更新当前 assistant 气泡的 `content`。
- `AiChatPanel` props：`embedded?: boolean`、`context?: {selectedTag?, sceneName?}`；内部持有消息列表、发送/停止/重试、加载历史会话。
- 呈现：assistant 文本用 `white-space: pre-wrap` 纯文本（**不引入 markdown 依赖**，避免 XSS，二期再上渲染器）；`status` 行显示“正在查询点位字典…”，结束后显示耗时；消息操作：复制、点赞/踩（打开原因选择）。
- 输入：≤500 字、Enter 发送 / Shift+Enter 换行、流式中禁用并显示“停止”。
- 快捷 chips（只填充输入框，不自动发送）：“昨天有哪些点位超限”“1#泵昨天运行多久”“最近三天温度趋势”“这个画面有哪些点位”。

### 7.3 路由 / 菜单 / i18n / 权限

- `src/router/enums.ts` 增加 `ai = 9` 并导出。
- `src/router/modules/ai.ts`：`/ai`（Layout，`meta.icon="ep/chat-dot-round"`、`title=$t("menus.pureAi")`、`rank=ai`）→ 子路由 `/ai/chat`（`views/ai/index.vue`，`menus.pureAiChat`）。不设 `roles`，登录即可见；能否使用由 `ai:*` 权限决定。
- 6 个语言包 `public/locales/*.json` 的 `menus` 增加 `pureAi`、`pureAiChat`（中文：AI 智能问答 / 在线问答）。
- 页面内用权限码控制：发送 `ai:chat`、删除会话 `ai:conversation:del`、反馈 `ai:feedback:add`；无权限时输入框禁用并提示联系管理员授权。

### 7.4 组态运行页 AI 抽屉（`src/views/scada/view/index.vue`）

- 顶部工具栏右侧新增「AI 助手」按钮（`v-auth="'ai:chat'"`，图标 `ep/chat-dot-round`）。
- 点击打开 `el-drawer`（width 460，`append-to-body`，`destroy-on-close`），内容为 `<AiChatPanel embedded :context="{ sceneName }" />`；抽屉关闭时中止流式请求。

---

## 8. 文档

1. `Iot-AI-Service/internal/handler/ai.md`：严格仿 `media.md` 结构 —— 快速索引表、鉴权与权限、SSE 事件协议与状态机、工具契约与错误码、`curl -N` 示例、数据库表、配置项、源码对照、安全说明（Key 不落日志、Guard、限流）、与设计文档的差异清单。
2. `Iot-AI-Service/README.md`：服务定位、依赖、建库与采集器授权步骤、配置说明、启动/停止、联调 curl（含 `F-User-accountToken`）、nginx 需关闭 `proxy_buffering`。
3. 根 `README.md`「其它服务文档」增加 `Iot-AI-Service/internal/handler/ai.md` 链接。
4. `ai.md` 明确写出 v1 与设计文档的差异：无 RAG、无 `citation/action`、无 `projectId`、`get_alarm_list` 预留、单采集器、单实例熔断。

---

## 9. 验证与联调

1. **编译/静态检查**：`cd Iot-AI-Service && go mod tidy && go build ./... && go vet ./... && go test ./...`；`cd Iot-User-Service && go build ./... && go test ./...`；`cd Iot-Core-Web && pnpm typecheck && pnpm build`。
2. **单元测试**（`go test`）：SSE 解析（跨块半截 JSON、`[DONE]`、usage）、tool_calls 分片按 index 合并、时间预处理（昨天/最近三天/12月3号）、聚合与降采样（阈值统计、200 点上限）、Guard 拦截。
3. **链路联调**：
   - 建库执行 `iot-ai-server.sql`；用户服务更新配置并重启；采集器库执行 `collector_grant.sql`（替换 SK）；AI 服务填 ARK Key / ep / 采集器 SK 后 `./run.sh`。
   - 浏览器登录 → 角色勾选 6 个 `ai:*` 权限 → 打开 `/ai/chat` → `GET /ai/status` 返回 `arkConfigured:true`。
   - `curl -N -X POST http://127.0.0.1:8106/api/v1.0/ai/chat -H 'Content-Type: application/json' -H "F-User-accountToken: $TOKEN" -d '{"message":"1#搅拌器昨天频率最高多少，超45了吗"}'`，确认依次收到 `meta → status(tool) → delta → done`，且 `ai_message/mi_tool_trace` 有数据。
   - 刷新页面能看到历史会话与消息；点赞/踩写入 `ai_feedback`。
   - 断开方舟网络：确认 `error` 事件、消息 status=3、无进程崩溃；中途点“停止”：确认服务端取消并落库 status=2。

---

## 10. 假设与二期边界

- 方舟凭证已就绪，`ARK.endpoint_id` 为推理接入点；开发期直接真实调用。
- 平台点位无“项目归属”模型（组态 v4 已解绑），故 v1 不做 `projectId` 过滤；点位权限由采集器 AK 的通配只读权限统一兜底（平台侧到 `ai:chat` 为止）。
- 采集器按单实例配置；多采集器路由（复用 Core `t_collector`）放二期。
- 二期：RAG（`get_oss_doc` + 知识库表）、`get_alarm_list`、`citation/action`、训练样本/数据集/精调/灰度、月度预算熔断、markdown 渲染、多实例熔断迁 Redis。