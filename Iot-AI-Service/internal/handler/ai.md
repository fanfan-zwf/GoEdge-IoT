# AI 智能问答接口文档（ai.go）

> 对应实现：`internal/handler/ai.go`（SSE 问答）、`internal/handler/genhub.go`（后台生成任务中心）、`internal/handler/chat_attach.go`（续传/停止）、`internal/handler/tool_series.go`（按 traceId 取图表数据）、`internal/agent/*`（Agent 循环 / 工具 / 时间预处理 / 输出守卫 / 图表降采样）、`internal/repo/ark/*`（火山方舟流式客户端）、`internal/repo/collector/*`（采集器只读客户端）、`internal/repo/mysql/*`（4 张落库表）。
> 统一前缀：`/api/v1.0/ai`。除 `GET /ai/status` 外全部是 `POST` + `Content-Type: application/json`，并携带登录令牌请求头 `F-User-accountToken: <access_token>`。
> 本文对应首期「在线问答 MVP」：无 RAG、无文档入库、无 `citation` 事件、无 `projectId`、`get_alarm_list` 预留；**已支持 `action` 事件输出曲线/柱状图**（ECharts 增补包 v1.1，见 §3.4），**已支持 `locate_event` 自动定位停止/启动时刻并直接画图**（v1.2，见 §3.3）。

---

## 0. 快速索引

| # | 方法与路径 | 鉴权 | 一句话说明 |
| --- | --- | --- | --- |
| 1 | `POST /ai/chat` | Token + RBAC(`ai:chat`) | 发起问答，`text/event-stream` 流式返回；生成在后台执行 |
| 2 | `POST /ai/chat/attach` | Token + RBAC(`ai:chat`) | 切回会话：回放后台任务已产生的事件并继续实时接收 |
| 3 | `POST /ai/chat/stop` | Token + RBAC(`ai:chat`) | 真正停止后台生成（取消 Agent，落库 status=2） |
| 4 | `POST /ai/conversation/query` | Token + RBAC(`ai:conversation:query`) | 我的会话列表（按更新时间倒序） |
| 5 | `POST /ai/conversation/messages` | Token + RBAC(`ai:conversation:messages`) | 某个会话的消息（含思考过程与我的反馈回显） |
| 6 | `POST /ai/conversation/del` | Token + RBAC(`ai:conversation:del`) | 批量删除我的会话（级联删消息/轨迹/反馈） |
| 7 | `POST /ai/conversation/fork` | Token + RBAC(`ai:conversation:fork`) | 在新对话中继续（复制历史问答，含思考过程） |
| 8 | `POST /ai/conversation/share` | Token + RBAC(`ai:conversation:share`) | 生成/覆盖分享 key + 过期时间（1~30 天） |
| 9 | `POST /ai/conversation/share/cancel` | Token + RBAC(`ai:conversation:share`) | 取消分享（旧链接立即失效） |
| 10 | `POST /ai/feedback/add` | Token + RBAC(`ai:feedback:add`) | 是否有帮助 + 回复是否正确 + 原因 + 纠正答案（upsert） |
| 11 | `GET /ai/status` | Token + RBAC(`ai:status`) | 服务就绪状态（模型/采集器/熔断/限流） |
| 12 | `POST /ai/tool/series` | Token + RBAC(`ai:chart`) | 按 `traceId` 取图表降采样数据（前端画图专用） |
| 13 | `POST /ai/share/view` | **匿名**（无令牌，IP 限流） | 只读查看分享会话（仅正文，不含思考过程） |

权限码与 RBAC 主题（种子在 `Iot-User-Service/deploy/iot-user-server.sql`，id 73–81）：

| 权限码 | RBAC 主题（topic_key） | 覆盖接口 |
| --- | --- | --- |
| `ai:chat` | `/ai/chat/#`（`#` 匹配零段或更多） | 流式问答、attach、stop |
| `ai:conversation:query` | `/ai/conversation/query` | 会话列表 |
| `ai:conversation:messages` | `/ai/conversation/messages` | 会话消息 |
| `ai:conversation:del` | `/ai/conversation/del` | 删除会话 |
| `ai:conversation:fork` | `/ai/conversation/fork` | 在新对话中继续 |
| `ai:conversation:share` | `/ai/conversation/share/#` | 生成/取消分享 |
| `ai:feedback:add` | `/ai/feedback/add` | 回答反馈 |
| `ai:status` | `/ai/status` | 服务状态 |
| `ai:chart` | `/ai/tool/series` | 图表数据（traceId 二次取数） |
| （无） | `/ai/share/view` | 匿名只读查看分享（不鉴权、不验 RBAC） |

> 超级管理员动态绑定全部启用权限，自动获得 AI 相关权限；普通角色需要在「角色权限」页手工勾选后才能使用 AI 页面。
> 存量库升级：执行 `Iot-User-Service/deploy/migrate_ai_chart_perm.sql` 补齐 `ai:chart`。
> 没有独立 RBAC 实现：本服务每次请求都把「令牌 + ClientIP + Method + 完整 Path」转发给用户服务 `/api/v1.0/internal/auth/check`。

---

## 1. 通用约定

### 1.1 响应格式（非 SSE 接口）

```json
{ "Code": 200, "Msg": "ok", "Data": { }, "Timestamp": "2026-12-07T15:04:05.123456+08:00" }
```

- `Code` 同时是 HTTP 状态码：200 成功、401 未登录/令牌失效、403 无权限、404 资源不存在、417 参数不合法、429 触发限流、503 未配置模型、520 本服务/下游故障。
- 所有错误都带中文 `Msg`，前端可直接提示。
- **401/403 由鉴权中间件原样透传**（用户服务判定），其余内部故障统一映射 520。

### 1.2 鉴权链路

```
浏览器 ──F-User-accountToken──> AI 服务
                                   │  无令牌 → 401
                                   └─ 内部令牌/AK-SK ──> 用户服务 /api/v1.0/internal/auth/check
                                                          （令牌校验 + IP 一致性 + RBAC 判定）
```

- AI 服务仅有 **一个豁免路径**：`/ai/share/view`（匿名只读查看分享，按 IP 限流）；其余接口（含 `/ai/chat`）都先过鉴权，再读请求体。
- 内部调用凭证是 `USER_API.access_key = ai-service` 与对应 SK，必须在用户服务 `INTERNAL.clients` 里存在（见 `Iot-User-Service/configs/config.yaml`）。
- 会话归属：`user_id` 来自鉴权结果，所有会话读写都带 `user_id`；别人的会话一律按「不存在」返回 404。

### 1.3 SSE 协议（`/ai/chat` 与 `/ai/chat/attach`）

响应头：

```
Content-Type: text/event-stream; charset=utf-8
Cache-Control: no-cache
Connection: keep-alive
X-Accel-Buffering: no
```

事件共 10 种（`citation` 为二期预留，前端应忽略未知事件）：

```
event: meta
data: {"conversationKey":"Xk3...","messageId":1024,"model":"doubao-seed-2-1-pro-260915"}

event: status
data: {"stage":"thinking|tool|writing","text":"正在理解问题","tool":""}

event: reasoning
data: {"text":"用户想知道 9.11 和 9.9 哪个大，先比较整数部分……"}

event: reset
data: {}

event: action
data: {"actionType":"render_chart","chartId":"c_1024_1796645203589","traceId":1201,"chartType":"line","title":"1#絮凝搅拌器频率反馈 · 最近1小时","seriesName":"频率反馈","yAxisName":"频率反馈","threshold":45,"showArea":false}

event: delta
data: {"text":"昨天最高 "}

event: snapshot
data: {"content":"昨天最高 46.2Hz……","reasoning":"先确认点位……","actions":[{"actionType":"render_chart","chartId":"c_1024_1796645203589","traceId":1201,"chartType":"line","title":"……"}],"tokensIn":4520,"tokensOut":780,"latencyMs":3200}

event: done
data: {"messageId":1024,"tokensIn":4520,"tokensOut":780,"latencyMs":3200}

event: error
data: {"code":"AI_UPSTREAM_TIMEOUT","message":"AI 服务响应超时，请稍后再试"}

event: aborted
data: {}
```

状态机（正常路径）：

```
meta → status(thinking) → [reasoning …] → [status(tool) → [reset] → …] → status(writing) → delta … → done
```

- `status` 只是进度提示，同一阶段可能重复出现；`tool` 字段仅在 `stage=tool` 时有值。
- `reasoning` 是模型思考过程增量（方舟 `reasoning_content`），仅 `ARK.thinking=true` 且模型支持时出现；前端追加展示，**后端全量累积并在生成结束时随正文一起写入 `ai_message.reasoning`**，历史会话直接回显。
- `reset` 表示**丢弃本轮已展示的正文**：模型在工具轮可能先输出旁白（如“我再查一下”），这不是最终回答；后端会同步清空本轮正文缓冲，前端收到后应清空当前气泡的 `content`，等待下一轮重新流式输出。`reasoning` 不清空。
- `action` 是结构化图表指令（本期只 `actionType=render_chart`），**不改变生成状态**：模型、正文、`done` 照常；前端收到后记录 `chartId`（幂等去重）并向气泡挂一个图表位，渲染时用 `traceId` 调 `POST /ai/tool/series` 取 x/y（见 2.9）。`chartId` 形如 `c_{messageId}_{毫秒}`，同一条回答内不重复；`showArea` 提示是否画面积、`threshold`>0 时前端画阈值虚线。
- `delta` 是增量文本，前端必须按到达顺序**追加**，不能覆盖。
- `snapshot` 只在 `attach` 时出现：任务已结束或进程内已清理时，按数据库最终内容补发一次完整气泡（`content`/`reasoning`/`actions`/tokens/latency），随后跟一条 `done`/`error`/`aborted`。`actions` 为历史图表指令数组，空则 `[]`；前端回放时同样按 `chartId` 去重。
- `aborted` 表示回答已被停止（`/ai/chat/stop` 或遗留中断），落库 `status=2`。
- `done` / `error` / `aborted` 三者必有其一（仅断开订阅除外），收到即结束本轮。

### 1.4 后台生成模型与落库顺序

```
建/取会话 → 会话级并发锁 → 取最近 3 轮历史 → 插 user 消息 → 插空 assistant 消息(status=0)
→ 发 meta → 启动后台 goroutine 执行 Agent → 发 SSE 头 → 订阅事件并转发
→ （任务结束）回写正文/思考/actions/status/tokens/latency → msg_count += 2 → 释放会话锁
```

- **生成与 HTTP 连接解耦**：`/ai/chat` 请求只负责创建任务与订阅；客户端断开、切换会话、刷新页面都只结束订阅，Agent 继续在后台执行并落库。
- 任务中心在进程内（`genhub.go`）：事件完整保留，`attach` 先回放再实时转发；任务结束后保留 5 分钟供迟到订阅回放，超时后 `attach` 直接回复数据库快照。
- 单实例部署假设：进程重启会导致内存任务丢失，启动时把遗留 `status=0` 统一改成 3。

| `ai_message.status` | 含义 | 触发场景 |
| --- | --- | --- |
| 0 | 生成中 | assistant 占位行；后台任务仍在执行 |
| 1 | 正常 | 正常结束（含兜底文案） |
| 2 | 中断 | 用户调 `/ai/chat/stop` 主动停止 |
| 3 | 错误 | 上游超时、方舟报错、进程重启前的遗留 status=0 |

### 1.5 相关配置（`configs/config.yaml`）

| 段 | 关键项 | 说明 |
| --- | --- | --- |
| `USER_API` | `base_url` / `access_key` / `secret_key` / `timeout` | 用户服务内部接口（AK 固定 `ai-service`） |
| `ARK` | `base_url` / `api_key` / `model_name` / `endpoint_id` / `thinking` / `temperature` / `max_tokens` / `timeout` | 方舟模型；`api_key` 与模型标识（`model_name` 优先，留空取 `endpoint_id`）缺一即 `AI_CONFIG_MISSING`；`thinking=true` 开启深度思考并流式下发 `reasoning` 事件 |
| `AGENT` | `max_tool_rounds`=8 / `total_timeout`=240s / `tool_timeout`=12s / `history_rounds`=3 / `max_message_len`=500 / `presentation_tools` | Agent 行为约束；`presentation_tools`（默认 `[render_chart]`）是表现层工具，**不计入数据工具轮次**，且数据轮次用尽后仍单独下发给模型（否则最后一批数据查完就没法画图）；8 轮为多设备「定位→查询→画图」留余量 |
| `CHART` | `enabled`=true / `max_points`=800 / `max_per_message`=6 | 图表输出：`enabled=false` 时不注册 `render_chart` 且 `/ai/tool/series` 返回 403（行为回到改造前）；`max_points` 为单图点数上限（超出走 LTTB 降采样）；`max_per_message` 为单条回答最多图表数 |
| `COLLECTOR` | `base_url` / `access_key` / `secret_key` / `timeout`=10s / `page_size`=1000 / `max_samples`=20000 | 采集器只读；`timeout` 需覆盖密集点位单页查询耗时 |
| `LIMIT` | `chat_per_minute`=5 | 每用户每分钟问答次数 |
| `REDIS` | `database`=7 | 仅限流与生成锁，不存业务数据 |

### 1.6 限流与并发

1. **每分钟限流**：Redis `INCR ai:chat:rpm:{uid}:{unixMinute}`，超过 `LIMIT.chat_per_minute` → `429`；
2. **会话级生成锁**：`SET ai:chat:busy:{uid}:{convID} NX EX 150` 失败 → `429`「该会话还有回答在生成」；锁由后台任务结束时释放，客户端断开不释放。**不同会话可以并行生成**；
3. **分享查看限流**：匿名接口 `/ai/share/view` 按 IP 限流 `INCR ai:share:rpm:{ip}:{unixMinute}`，超过 60 次/分钟 → `429`，防枚举探测；同样 fail-open。
4. Redis 故障时以上机制都 **fail-open**（记 WARN 放行），问答不因缓存不可用而整体不可用。

---

## 2. 接口详情

### 2.1 POST /ai/chat — 流式问答

入参：

```json
{
  "conversationKey": "Xk3...",          // 可空：空=新建会话
  "message": "1#搅拌器昨天频率最高多少，超45了吗",
  "context": {                          // 可空：组态运行页会带
    "selectedTag": "/净水站/315/DB1/1#絮凝搅拌器频率反馈",
    "sceneName": "净水站首页"
  }
}
```

前置校验（**任何 SSE 头写出之前**，失败按普通 JSON 返回）：

| 顺序 | 校验 | 失败返回 |
| --- | --- | --- |
| 1 | `message` 去空白后非空 | 417 |
| 2 | `message` ≤ 500 字（按字符） | 417 |
| 3 | 每分钟计数 ≤ 5 | 429 |
| 4 | 方舟 `api_key` + 模型标识（`model_name` 或 `endpoint_id`）已配置 | 503 `AI_CONFIG_MISSING` |
| 5 | `conversationKey` 存在且属于本人 | 404 |
| 6 | 该会话无「生成中」后台任务（会话级锁） | 429 |

请求体上限 64KB（`http.MaxBytesReader`）。

curl 联调（`-N` 关闭缓冲才能逐事件看到输出）：

```bash
BASE=http://127.0.0.1:8106
TOKEN=<登录拿到的 access_token>

curl -N -X POST "$BASE/api/v1.0/ai/chat" \
  -H 'Content-Type: application/json' \
  -H "F-User-accountToken: $TOKEN" \
  -d '{"message":"1#搅拌器昨天频率最高多少，超45了吗"}'
```

预期输出（节选）：

```
event: meta
data: {"conversationKey":"...","messageId":1024,"model":"ep-..."}

event: status
data: {"stage":"thinking","text":"正在理解问题","tool":""}

event: status
data: {"stage":"tool","text":"正在查询点位字典","tool":"get_tag_dict"}

event: status
data: {"stage":"tool","text":"正在查询时序数据","tool":"query_ts_data"}

event: status
data: {"stage":"writing","text":"正在整理回答","tool":""}

event: delta
data: {"text":"昨天"}

event: done
data: {"messageId":1024,"tokensIn":4520,"tokensOut":780,"latencyMs":3200}
```

错误码（`error` 事件）：

| code | 含义 | 前端建议 |
| --- | --- | --- |
| `AI_CONFIG_MISSING` | 未配置方舟 Key / 模型标识（`model_name` 或 `endpoint_id`） | 提示联系管理员 |
| `AI_UPSTREAM_TIMEOUT` | 方舟超时、网络异常或熔断中 | 提示稍后再试，保留已生成文本 |
| `AI_UPSTREAM_ERROR` | 方舟返回非 2xx（如 400/401） | 提示稍后再试并反馈管理员 |
| `AI_MODEL_NOT_OPEN` | 方舟 404：账号未开通该模型（`ModelNotOpen`）或接入点/模型不存在 | 提示联系管理员在方舟控制台开通模型服务 |

客户端断开：**只结束本次订阅，后台 Agent 继续执行并落库**（`status=1`）；前端可用 `/ai/chat/attach` 继续看。只有调 `/ai/chat/stop` 才会取消后台任务并按 `status=2` 落库。
熔断：进程内连续 5 次失败后 60s 内直接返回 `AI_UPSTREAM_TIMEOUT`，成功一次清零（单实例口径）。

### 2.2 POST /ai/chat/attach — 切回会话续看

切回一个正在后台生成的会话时，回放已产生的全部事件（`status`/`reasoning`/`reset`/`delta`）再继续实时接收；已结束则先发 `snapshot`（数据库快照）再以 `done`/`error`/`aborted` 收尾。

入参：

```json
{ "messageId": 1024 }
```

- `messageId` 必须是**本人会话**下的 assistant 消息，否则 404（不区分越权）。
- 无 `messageId` → 417。
- 任务在内存中：先补 `meta` 再回放事件，连接保持到任务结束；客户端可随时断开（再次只结束订阅）。
- 任务已结束：`meta` → `snapshot` → `done`/`error`/`aborted`。
- 单实例下若数据库仍为 `status=0` 但内存任务不存在（进程重启/异常丢失），按错误修正：`snapshot` → `error`，同时把该消息置 `status=3`，避免前端永远停在「生成中」。

```bash
curl -N -X POST "$BASE/api/v1.0/ai/chat/attach" \
  -H 'Content-Type: application/json' \
  -H "F-User-accountToken: $TOKEN" \
  -d '{"messageId":1024}'
```

### 2.3 POST /ai/chat/stop — 停止后台生成

```json
{ "messageId": 1024 }
```

- 只对**本人会话**下 `status=0` 的 assistant 消息生效，否则 404。
- 内存任务存在 → 取消 Agent，任务收尾时落库 `status=2` 并发布 `aborted`；返回 `{ "Code": 200 }`。
- 消息已结束或任务已不在内存 → `409`（「回答已结束，无需停止」/「生成任务已结束」）。

```bash
curl -X POST "$BASE/api/v1.0/ai/chat/stop" \
  -H 'Content-Type: application/json' \
  -H "F-User-accountToken: $TOKEN" \
  -d '{"messageId":1024}'
```

### 2.4 POST /ai/conversation/query — 会话列表

```json
{ "page": 1, "pageSize": 20, "keyword": "" }
```

返回（`Data`）：

```json
{
  "list": [
    { "conversationKey": "Xk3...", "title": "1#搅拌器昨天频率最高多少", "msgCount": 6,
      "lastTag": "/净水站/315/DB1/1#絮凝搅拌器频率反馈", "updatedAt": "2026-12-07 10:21:33",
      "shareKey": "", "shareExpireAt": "" }
  ],
  "total": 1
}
```

- `page` 默认 1；`pageSize` 默认 20、上限 100。
- 按 `updated_at` 倒序；`keyword` 对标题做 `LIKE` 模糊过滤。
- `lastTag` 为该会话最近一次成功查询的点位（可能为空串）。
- `shareKey/shareExpireAt` 仅本人可见：空串=未分享；已分享时返回 key 与过期时间（过期后仍返回旧值，前端按时间判断）。

### 2.5 POST /ai/conversation/messages — 会话消息

```json
{ "conversationKey": "Xk3...", "limit": 50 }
```

返回（`Data`）：

```json
{
  "conversation": { "conversationKey": "Xk3...", "title": "..." },
  "list": [
    { "id": 1023, "seq": 1, "role": "user", "content": "1#搅拌器昨天频率最高多少",
      "status": 1, "createdAt": "2026-12-07 10:20:02" },
    { "id": 1024, "seq": 2, "role": "assistant", "content": "昨天最高 46.2Hz……",
      "reasoning": "先确认点位……", "status": 1, "createdAt": "2026-12-07 10:20:04",
      "actions": [ { "actionType": "render_chart", "chartId": "c_1024_1796645203589", "traceId": 1201,
        "chartType": "line", "title": "1#絮凝搅拌器频率反馈 · 最近1小时", "seriesName": "频率反馈",
        "yAxisName": "频率反馈", "threshold": 45, "showArea": false } ],
      "feedback": { "rating": -1, "isCorrect": 1, "reasonCode": "wrong_value", "comment": "应是 46.8" } }
  ]
}
```

- `limit` 默认 50、上限 200，取最近 N 条后按 `seq` 正序返回。
- `reasoning` 为深度思考过程全量文本（生成结束时落库）；未开启 thinking 或旧数据为空串。
- `actions` 为图表指令数组（来自 `ai_message.actions`）；无图表或旧数据为 `[]`，前端按 `chartId` 渲染图表（见 2.12）。
- `feedback` 只回显**当前用户**的反馈，未评价则整个字段缺省；`rating`=是否有帮助（1/-1/0），`isCorrect`=回复是否正确（1/-1/0），两个维度独立保存。
- 会话不存在/不属于本人 → 404。

### 2.6 POST /ai/conversation/del — 删除会话

```json
{ "keys": ["Xk3...", "Ab9..."] }
```

返回 `{ "deleted": 2 }`。

- 单次最多 50 个 key；空数组 → 417。
- 只删本人会话；单事务级联删除 `ai_message` / `ai_tool_trace` / `ai_feedback`。

### 2.7 POST /ai/conversation/fork — 在新对话中继续

```json
{ "conversationKey": "Xk3..." }
```

返回（`Data`）：

```json
{ "conversationKey": "Nw7...", "title": "1#搅拌器昨天频率最高多少（续）", "msgCount": 12 }
```

- 以本人会话为起点，复制全部「正常完成」的 user/assistant 消息到新会话（上限 100 条，按最近优先），`seq` 从 1 重新编号。
- 复制正文、`reasoning`（思考过程）与 `actions`（图表卡片）；不复制工具轨迹与反馈。
- 新会话 title = 原标题 + `（续）`，超过 120 字按字符截断。
- 源会话不存在/不属于本人 → 404。

### 2.8 POST /ai/conversation/share — 生成/覆盖分享链接

```json
{ "conversationKey": "Xk3...", "expireDays": 7 }
```

返回（`Data`）：

```json
{ "shareKey": "pQ9...", "expireAt": "2026-12-14 10:30:00", "expireDays": 7 }
```

- `expireDays` 缺省 7，范围 1~30；超出 → 417。
- `shareKey` 为服务端随机生成（base64url，22 字符），写入 `ai_conversation.share_key`（唯一索引）。
- **重复调用覆盖旧 key**：重新生成后旧链接立即失效；分享链接格式由前端拼：`{origin}/ai/share/{shareKey}`。
- 单会话只保留一个分享 key；取消分享调 `POST /ai/conversation/share/cancel`（`{ "conversationKey": "..." }`，清空 key 与过期时间）。
- 会话不存在/不属于本人 → 404。

### 2.9 POST /ai/share/view — 匿名只读查看分享

```json
{ "shareKey": "pQ9..." }
```

返回（`Data`）：

```json
{
  "title": "1#搅拌器昨天频率最高多少",
  "updatedAt": "2026-12-07 10:21:33",
  "list": [
    { "role": "user", "content": "1#搅拌器昨天频率最高多少", "createdAt": "2026-12-07 10:20:02" },
    { "role": "assistant", "content": "昨天最高 46.2Hz……", "createdAt": "2026-12-07 10:20:04" }
  ]
}
```

- **免登录**（唯一豁免路径），但按 IP 限流 60 次/分钟（`429`）。
- 只返回「正常完成」的 user/assistant 正文：**不含 reasoning、工具轨迹、反馈**，也不返回 conversationKey。
- 单次最多 200 条；key 不存在、已取消或已过期 → 404「分享不存在或已过期」。

### 2.10 POST /ai/feedback/add — 回答反馈

```json
{
  "messageId": 1024,
  "rating": -1,
  "isCorrect": 1,
  "reasonCode": "wrong_value",
  "comment": "最高应该是 46.8，不是 46.2",
  "correctedAnswer": "昨天最高 46.8Hz，在 14:35 左右"
}
```

返回 `{ "messageId": 1024, "rating": -1, "isCorrect": 1 }`。

- 两个独立维度：`rating`=是否有帮助（1 有帮助 / -1 没帮助）、`isCorrect`=回复是否正确（1 正确 / -1 不正确）；传 `0` 或不传表示该维度不修改，但两者不能同时缺省。
- 只提交某一维度时，另一维度与原因字段保持原值（不会互相覆盖）。
- `reasonCode` 白名单：`wrong_value` / `wrong_tag` / `too_long` / `off_topic` / `other`；`comment` ≤ 500 字；`correctedAnswer` ≤ 4000 字。
- 只能评价**本人会话的 assistant 消息**，否则 404；重复提交按 `(message_id, user_id)` 覆盖（upsert）。

### 2.11 GET /ai/status — 服务状态

```json
{
  "arkConfigured": true,
  "model": "doubao-seed-2-1-lite-260915",
  "collectorConfigured": true,
  "breakerOpen": false,
  "limitPerMinute": 5
}
```

前端据此决定是否禁用输入框：`arkConfigured=false` 时问答不可用；`collectorConfigured=false` 时工具会报 `COLLECTOR_NOT_CONFIGURED`；`breakerOpen=true` 时提示稍后再试。不返回任何密钥。

### 2.12 POST /ai/tool/series — 按 traceId 取图表数据

前端收到 `action` 事件（或回放历史 `actions`）后按 `traceId` 二次取数。SSE 与 `ai_message.actions` 只传“怎么画”，x/y 点永远走本接口按需拉，800 点曲线不进模型上下文、不撑大会话记录。

入参：

```json
{ "traceId": 1201 }
```

返回（`Data`，与 `ai_tool_trace.series_json` 同构）：

```json
{
  "traceId": 1201,
  "tag": "/净水站/315/DB1/1#絮凝搅拌器频率反馈",
  "x": ["2026-12-07T19:07:35+08:00", "2026-12-07T19:08:35+08:00", "2026-12-07T19:20:35+08:00"],
  "y": [36.2, 37.1, null],
  "unit": "",
  "agg": "raw",
  "interval": "1m",
  "range": { "start": "2026-12-07T19:07:00+08:00", "end": "2026-12-07T20:07:00+08:00" },
  "pointCount": 25,
  "downsampled": false,
  "threshold": 45,
  "overLimit": [ { "start": "2026-12-07T19:20:35+08:00", "end": "2026-12-07T19:32:35+08:00" } ]
}
```

- `traceId` 必须能回溯到**本人会话**下 assistant 消息产生的时序轨迹（`ai_tool_trace` JOIN 消息/会话校验 `user_id`），否则一律 404（不区分不存在与越权，避免探测他人数据）。
- `y` 中的 `null` 表示原始数据缺数（断点），前端必须 `connectNulls=false`，**不得补 0**。
- `x` 为 ISO8601 带时区字符串，ECharts `type:'time'` 轴直接可用；超过 `CHART.max_points` 时后端 LTTB 降采样（保尖峰），`downsampled=true`。
- `threshold` 来自 `query_ts_data` 参数；`overLimit` 为后端算好的连续超限区间（前端画 markArea），未传阈值时不返回。
- 错误：401 未登录；403 `CHART.enabled=false`（灰度关闭，工具也未注册）；417 `traceId` 为空；404 记录不存在/无绘制数据；520 数据库故障。

```bash
curl -X POST "$BASE/api/v1.0/ai/tool/series" \
  -H 'Content-Type: application/json' \
  -H "F-User-accountToken: $TOKEN" \
  -d '{"traceId":1201}'
```

---

## 3. 工具契约

注册 4 个工具（白名单硬编码，模型幻觉出的工具名一律拒绝执行）：3 个**只读数据工具**（`get_tag_dict` / `query_ts_data` / `locate_event`，计入 `AGENT.max_tool_rounds`）+ 1 个**表现层工具** `render_chart`（不取数、不计轮次，受 `CHART.enabled` 开关控制）。
工具错误不会中断对话：错误 JSON 以 `role:"tool"` 内容回传模型，由模型向用户解释。

### 3.1 `get_tag_dict` — 关键词 → 精确 Tag

参数：

| 参数 | 必填 | 说明 |
| --- | --- | --- |
| `keyword` | 是 | Tag 片段或中文描述关键词（如「搅拌器」「频率」） |
| `limit` | 否 | 默认 5，最大 10 |

返回：

```json
{
  "keyword": "1#搅拌器频率",
  "candidates": [
    { "tag": "/净水站/315/DB1/1#絮凝搅拌器频率反馈", "name": "1#絮凝搅拌器频率反馈",
      "dataType": "float", "readWrite": "read", "matchScore": 0.85 }
  ],
  "ambiguous": false
}
```

检索过程：采集器 `/config/point/search`（只支持 Tag `LIKE`，服务端最多 30 条）→ 命中不足时用进程内全量字典缓存（5 分钟、上限 5000 点）按 Tag / Description 不区分大小写模糊匹配补齐 → 按 Tag 去重、分数降序取前 `limit`。

`matchScore` 口径：Tag 精确 1.0、Tag 前缀 0.92、Tag 包含 0.85、**多词全命中 0.9**（空格/#/横线/下划线拆词，如「314 1号泵 电流」→ `[314,1号泵,电流]`，每个词都出现在 Tag 或描述里才算命中）、描述精确 0.8、描述包含 0.7。多词 AND 匹配解决了整串关键词在 Tag 中不存在导致明明有点位却 0 命中的问题。
`ambiguous=true` 当首两名分差 < 0.1，Prompt 要求模型列候选向用户确认而不是猜。

`dataType` 由采集器 `Value_Type` 数字枚举映射：1=bool、2..11=int8…uint、12..14=float32/float64/float、15=string。
`readWrite` 由 `RW_Cancel` 映射：1=none、2=read、3=write、4=readwrite。

### 3.2 `query_ts_data` — 历史时序聚合

参数：

| 参数 | 必填 | 说明 |
| --- | --- | --- |
| `tag` | 是 | 必须与字典 Tag **精确相等** |
| `startTime` / `endTime` | 是 | ISO8601，带时区；也接受 `2006-01-02 15:04:05` / `2006-01-02`（按服务器本地时区） |
| `agg` | 否 | `raw` / `avg`（默认）/ `max` / `min` / `sum` / `count` |
| `threshold` | 否 | 阈值：统计超过该值的样本数、累计时长、首次出现时间 |
| `interval` | 否 | `1m` / `5m` / `15m` / `1h` / `1d`，给出后返回 `series` |

校验顺序：Tag 必须存在于字典 → `start < end` → `end ≤ now+1min` → 跨度 ≤ 31 天 → `interval ≥ 1m`。

返回（成功）：

```json
{
  "tag": "/净水站/315/DB1/1#絮凝搅拌器频率反馈",
  "traceId": 1201,
  "unit": "",
  "range": { "start": "2026-12-06 00:00:00", "end": "2026-12-06 23:59:59" },
  "agg": "max",
  "max": 46.2, "maxAt": "2026-12-06 14:32:10",
  "min": 30.1, "minAt": "2026-12-06 03:11:02",
  "avg": 38.4, "sum": 331776,
  "sampleCount": 8640,
  "threshold": 45,
  "overThreshold": { "count": 132, "durationSec": 780, "firstAt": "2026-12-06 14:05:00" },
  "quality": { "missingRate": 0, "valid": true, "nonNumeric": 0 },
  "series": [ { "time": "2026-12-06 00:00:00", "value": 36.2 } ]
}
```

- 取数：`/history/data/query` 按 `pageSize=1000` 分页，最多拉 `COLLECTOR.max_samples`（20000）条原始样本；升序重排、按 `(时间, 字段)` 去重。
- `Value` 转 float64；bool / 非数值字符串计入 `quality.nonNumeric`，不参与统计。
- `overThreshold.durationSec`：相邻超限样本间隔累加；首个超限点按与前一样本的间隔估算，无前一样本时用中位采样间隔。
- `series` 仅在 `agg=raw` 或给了 `interval` 时返回；桶内按 `agg`（raw 视为均值）取值，**最多 200 点**，超出自动加倍桶宽。这是给模型看的数据摘要。
- **`traceId` 是本条工具轨迹的自增 id**（回填在模型结果里），模型调 `render_chart` 时引用它；画图用的降采样曲线（≤`CHART.max_points`、LTTB、缺数插 null）另存 `ai_tool_trace.series_json`，**不进模型上下文**，前端经 `/ai/tool/series` 按 traceId 拉取（见 2.9）。
- `quality.missingRate` 按「区间长度 / 中位采样间隔」估算期望条数后计算；`valid = 样本数≥2 且 missingRate≤0.5`。

错误返回（仍是 tool 内容，不中断对话）：

| `error` | 语义 | 模型应如何回答 |
| --- | --- | --- |
| `INVALID_ARGUMENT` | 参数不合法（缺 tag、时间格式错、跨度超 31 天等） | 指出要改哪个参数 |
| `TAG_NOT_FOUND` | 点位不存在，附 `candidates` | 请用户从候选中确认 |
| `NO_DATA` | 区间内没有有效样本 | 建议扩大时间区间 |
| `UPSTREAM_TIMEOUT` | 采集器超时 | 提示稍后再试 |
| `QUERY_FAILED` | 采集器返回业务错误 | 提示数据服务异常 |
| `COLLECTOR_NOT_CONFIGURED` | 未配置采集器只读凭证 | 提示联系管理员 |
| `COLLECTOR_DENIED` | 采集器 401/403（AK 未授权只读主题） | 提示联系管理员 |

示例（`TAG_NOT_FOUND`）：

```json
{
  "error": "TAG_NOT_FOUND",
  "message": "点位 /净水站/1#搅拌器频率 不存在，请用 get_tag_dict 确认精确 Tag",
  "candidates": [
    { "tag": "/净水站/315/DB1/1#絮凝搅拌器频率反馈", "name": "1#絮凝搅拌器频率反馈",
      "dataType": "float", "readWrite": "read", "matchScore": 0.85 }
  ]
}
```

### 3.3 `locate_event` — 自动定位停止/启动时刻（v1.2）

用户要「画停止前后各 10 分钟的电流曲线」但没给停止时刻时，模型**不得反问用户**，先调本工具从历史数据里找状态跃变，再拿返回的查询窗口去取数画图。参数：

| 参数 | 必填 | 说明 |
| --- | --- | --- |
| `tag` | 是 | 必须与字典 Tag 精确相等 |
| `threshold` | 是 | 状态分界值，电流/功率类取接近 0 而略高于噪声的值（如 0.5） |
| `direction` | 否 | `drop`（默认，停止/掉线：prev≥threshold 且 curr<threshold）/ `rise`（启动：prev<threshold 且 curr≥threshold） |
| `startTime` / `endTime` | 否 | 默认最近 6 小时；跨度最大 24 小时（更早按时段分段查）；`endTime` 不得晚于当前时间 |
| `limit` | 否 | 返回最近多少次跃变，默认 3、最大 10 |
| `windowMinutes` | 否 | 事件前后各取多少分钟，默认 10、最大 120 |

返回：

```json
{
  "tag": "/净水站/314/临时变量/1号泵电流反馈",
  "threshold": 0.5, "direction": "drop",
  "range": { "start": "2026-12-06T00:00:00+08:00", "end": "2026-12-06T23:59:59+08:00" },
  "sampleCount": 6526, "resolutionSec": 1,
  "scannedFrom": "2026-12-06T00:00:02+08:00", "truncated": false,
  "events": [{
    "time": "2026-12-06T06:25:06+08:00", "prev": 23.94, "curr": 0.14,
    "windowStart": "2026-12-06T06:15:06+08:00", "windowEnd": "2026-12-06T06:35:06+08:00",
    "offsetSec": 20093
  }],
  "note": "把 windowStart/windowEnd 原样传给 query_ts_data（interval=1m），成功后再调 render_chart 画图；正文说明定位到的时刻与前后值。"
}
```

- **扫描策略**：采集器按时间倒序返回，本工具从新到旧分页（`pageSize=5000`）边扫边找跃变，凑满 `limit` 个立即停止；跨页用上一页最老样本与下一页最新样本补一对，不漏判不重复。
- **截断如实上报**：密集点位（1s 采样）大区间可能扫不完，返回 `truncated=true` 与 `scannedFrom`（已扫描到的最早时刻），note 会指引模型把 `endTime` 设为 `scannedFrom` 继续向前查；绝不静默截断。
- **无事件兜底**：返回 `fallbackStart/fallbackEnd`（以搜索终点为锚的最近 1 小时）+ note 强指令，用户要图时仍要画参考曲线并如实说明未发现停止事件。
- **时间统一本地时区**：事件时刻与窗口一律 `.Local()` 格式化为 RFC3339（+08:00），与 `query_ts_data` 的入参时区一致；`query_ts_data` 的 `maxAt/minAt/firstAt/series` 同样统一 `.Local()`，避免模型转述差 8 小时。
- 本工具只读，复用 `query_ts_data` 的字典校验与错误映射；Tag 不存在时同样返回 `TAG_NOT_FOUND` + 候选。

### 3.4 `render_chart` — 把查询结果画成曲线/柱状图

表现层工具，“让模型点菜，不让模型搬数据”：模型只输出图表类型与标题，x/y 由前端按 `traceId` 回源取。参数：

| 参数 | 必填 | 说明 |
| --- | --- | --- |
| `traceId` | 否 | 用哪次 `query_ts_data` 的结果；不传则自动取**本消息最近一次成功的时序查询** |
| `chartType` | 是 | 只支持 `line` / `bar`（时序数据不支持饼图） |
| `title` | 否 | 图表标题，默认「查询结果」，超 40 字截断 |
| `seriesName` | 否 | 图例名，建议用点位名，超 40 字截断 |
| `yAxisName` | 否 | Y 轴名，建议带单位 |
| `threshold` | 否 | 阈值参考线（>0 时前端画红虚线 + 超限区间背景） |
| `showArea` | 否 | 是否画面积（折线下方填充） |

返回（给模型）：

```json
{ "ok": true, "chartId": "c_1024_1796645203589" }
```

- 成功时 Agent 循环把动作 JSON 抽出（`Action_Provider` 接口）推 `action` 事件并落 `ai_message.actions`；返回体中的 `Action` 字段 `json:"-"`，**绝不回传给模型**（否则模型会复述一堆前端字段）。
- `CHART_MAX_PER_MESSAGE`（默认 6，`CHART.max_per_message`）超限时返回 `{ "error": "CHART_LIMIT" }`；`chartId` 按 `c_{messageId}_{毫秒}` 生成，同一消息内去重。
- 错误：`BAD_ARGUMENTS`（参数非法/图表类型不支持）、`TRACE_NOT_FOUND`（没有可绘制的数据，需先调 `query_ts_data`，非 `raw` 且无 `interval` 时无系列）、`QUERY_FAILED`（读轨迹失败）。
- 不查询采集器、不修改任何数据；`CHART.enabled=false` 时工具不注册（模型看不到）。

### 3.5 Agent 循环约束

| 约束 | 值 | 行为 |
| --- | --- | --- |
| 数据工具轮数上限 | 8 | 只对非表现层工具计数，**按轮不按调用个数**（一轮并行 5 个工具只算 1 轮）；到达上限后请求只保留 `presentation_tools`（`render_chart` 仍可用，否则最后一批数据查完就画不了图），模型若再要数据工具会收到 `ROUND_LIMIT` 错误引导总结；总轮次保险 = max+3 |
| 整轮超时 | 240s | 超时发 `AI_UPSTREAM_TIMEOUT`，已生成内容按 `status=3` 落库 |
| 单工具超时 | 12s | 超时按 `UPSTREAM_TIMEOUT` 工具错误回传，继续对话；`locate_event` 密集点位多页扫描依赖此上限 |
| 工具执行顺序 | 按 `tool_calls[].index` 升序 | 顺序执行，不并发打采集器 |
| 结果缓存 | 单次请求内 `(tool_name, 规范化参数)` | 重复调用直接复用，不重复取数 |
| 历史上下文 | 最近 3 轮 user/assistant，各截断 4000 字 | **不含 tool 消息**，工具结果只在本轮有效 |

请求消息顺序：`system`(Prompt) → `system`(当前时间) → 历史 3 轮 → 本轮 `user` → 可选 `system`(组态上下文/上一轮点位区间) → 可选 `system`(时间提示)。

时间预处理：正则识别 今天/昨天/前天/昨晚/今早/最近N天/近N周/本周/上周/本月/上个月/今年/N月N日|号，换算成绝对区间后注入：

```
时间提示：用户所说『昨天』= 2026-12-06T00:00:00+08:00 ~ 2026-12-06T23:59:59+08:00。调用 query_ts_data 时必须使用该绝对时间段。
```

解析不出来时不注入，交给模型追问。

输出守卫（`agent.Guard`）：

1. 命中 `系统提示词 / API Key / sk- 前缀 / Bearer 令牌` → 整段替换成保守回答（不落库原始命中内容）；
2. 命中「已(为你|帮您)?(关闭|启动|修改|删除|重启|下发…)」→ 追加「我是只读助手，不会执行任何写操作」；
3. 命中图表参数 JSON 泄漏（`render_chart` / `"chartType":`）→ 整段替换为「（图表指令格式异常，请重新提问以生成图表）」并记日志；
4. 超过 4000 字按字符截断。

---

## 4. 数据库表（`deploy/iot-ai-server.sql`）

| 表 | 用途 | 关键约束 |
| --- | --- | --- |
| `ai_conversation` | 会话 | `conversation_key` 唯一；索引 `(user_id, updated_at)`；`last_tag/last_range_*/last_intent` 支持省略式追问；`share_key`（唯一，NULL=未分享）/`share_expire_at` 存分享状态 |
| `ai_message` | 消息 | 索引 `(conversation_id, seq)`；`status` 0/1/2/3；`reasoning` 存深度思考全量文本；`actions` 存图表指令 JSON 数组（供 attach/历史消息回放）；`citations` 二期预留 |
| `ai_tool_trace` | 工具轨迹 | 索引 `(conversation_id)`、`(tool_name, created_at)`；`result_snapshot` 存喂给模型的聚合结果；`series_json` 存画图用降采样曲线（≤`CHART.max_points`，**永不进模型上下文**）、`point_count` 为其点数 |
| `ai_feedback` | 回答反馈 | 唯一键 `(message_id, user_id)`；`rating`=是否有帮助、`is_correct`=是否正确（两个维度独立）；`reason_code` 见 2.10 |

启动时 `internal/repo/mysql/schema.go` 只读比对以上 4 张表（类型/非空/默认值/主键），不建表、不加列；任一不符直接 panic 并打印完整差异清单。

---

## 5. 部署与联调（摘要，详见 `README.md`）

```bash
# 1) AI 库
mysql -u root -p < deploy/iot-ai-server.sql
# 存量库升级图表能力（ai_tool_trace 加 series_json / point_count）
mysql -u root -p iot-ai-server < deploy/migrate_chart.sql
# 存量库升级会话分享（ai_conversation 加 share_key / share_expire_at + 唯一索引）
mysql -u root -p iot-ai-server < deploy/migrate_share.sql
# 存量库升级反馈双维度（ai_feedback 加 is_correct）
mysql -u root -p iot-ai-server < deploy/migrate_feedback_correct.sql

# 2) 采集器库授权（先把 <SK> 换成 openssl rand -hex 32）
mysql -u root -p iot-collector-server < deploy/collector_grant.sql

# 3) 用户服务：配置 INTERNAL.clients 增加 ai-service，重启；存量库执行
mysql -u root -p < Iot-User-Service/deploy/migrate_ai_perms.sql
mysql -u root -p < Iot-User-Service/deploy/migrate_ai_chart_perm.sql   # 图表权限 ai:chart

# 4) AI 服务：填 ARK.api_key / ARK.model_name（或 endpoint_id）/ COLLECTOR.secret_key 后启动
cd Iot-AI-Service && ./run.sh
```

nginx 反代 `/ai/` 时必须关闭缓冲，否则事件会被攒着一起返回：

```nginx
location /api/v1.0/ai/ {
    proxy_pass http://127.0.0.1:8106;
    proxy_http_version 1.1;
    proxy_set_header Connection '';
    proxy_buffering off;
    proxy_read_timeout 300s;
}
```

---

## 6. 与设计文档的差异（v1 边界）

| 设计文档 | 首期实现 | 原因 |
| --- | --- | --- |
| RAG 知识库 + `get_oss_doc` | 未实现 | 文档入库/切片/向量检索单独排期 |
| `get_alarm_list` 工具 | 预留，不注册 | 采集器告警接口契约未定 |
| `citation` 事件 | 预留，不发 | 无 RAG |
| `action` 事件（图表） | **已实现**（v1.1）：`render_chart` + `/ai/tool/series` + `ai_message.actions` | ECharts 增补包 |
| 事件定位（停止/启动时刻） | **已实现**（v1.2）：`locate_event` 自动定位跃变并给出查询窗口，不再反问用户 | 用户反馈「不会画曲线」后的闭环 |
| `projectId` 参数 | 去掉 | 平台点位无项目归属模型（组态 v4 已解绑） |
| 多采集器路由 | 单实例 | 复用 Core `t_collector` 放二期 |
| 熔断状态存 Redis | 进程内 | 单实例部署；多实例时再迁 Redis |
| markdown 渲染 | 纯文本 | 避免 XSS，二期上渲染器 |
| 训练样本/数据集/精调/灰度 | 未实现 | 二期闭环 |

---

## 7. 源码对照

| 关注点 | 文件 |
| --- | --- |
| SSE 问答入口、后台任务启动、SSE 事件编码 | `internal/handler/ai.go` |
| 后台生成任务中心（事件回放 / notify / 取消 / 5 分钟清理） | `internal/handler/genhub.go` |
| 续传与停止接口 | `internal/handler/chat_attach.go` |
| 会话 / 消息 / 删除接口 | `internal/handler/conversation.go` |
| fork / 分享 / 匿名查看接口 | `internal/handler/conversation_share.go` |
| 反馈接口 | `internal/handler/feedback.go` |
| 状态接口 | `internal/handler/status.go` |
| 路由与权限码映射 | `internal/handler/router.go` |
| Agent 主循环、工具执行、轨迹落库 | `internal/agent/agent.go` |
| 工具注册表与错误码 | `internal/agent/registry.go` |
| `get_tag_dict` / `query_ts_data` | `internal/agent/tool_tag.go` / `tool_ts.go` |
| `render_chart` 表现层工具 | `internal/agent/tool_chart.go` |
| 图表降采样（LTTB / 断点 / ISO 时间） | `internal/agent/chart_series.go` |
| 图表取数接口（`/ai/tool/series`） | `internal/handler/tool_series.go` |
| 时间预处理 | `internal/agent/timeparse.go` |
| 输出守卫 | `internal/agent/guard.go` |
| System Prompt / 上下文拼装 | `internal/agent/prompt.go` |
| 方舟流式客户端（重试 + 熔断） | `internal/repo/ark/*` |
| 采集器只读客户端（HMAC + 字典缓存） | `internal/repo/collector/*` |
| 表结构比对基准 | `internal/repo/mysql/schema.go` |

单测：`internal/repo/ark/sse_test.go`（跨块半截 JSON、`[DONE]`、usage）、`internal/agent/{timeparse,guard,tool_ts,toolcalls,chart_series}_test.go`（时间预处理、输出守卫、聚合与降采样、工具分片合并、图表序列断点/LTTB 保尖峰）。运行 `make test`（需先建库；因 `internal/config` 与 `internal/repo/mysql` 的 `init()` 依赖工作目录，测试二进制统一在模块根目录执行，说明见 `README.md`）。

---

## 8. 安全说明

1. **只读边界**：采集器只授予 `/config/point/query` 与 `/history/data/query` 两个只读主题；AI 侧工具白名单只有 3 个查询工具（`get_tag_dict` / `query_ts_data` / `locate_event`）+ 1 个表现层 `render_chart`（不取数不写入），任何写操作既无工具也无权限。
2. **凭证不落日志**：方舟 `api_key` 只在请求头；错误日志只记状态码与响应体前 500 字节；`/ai/status` 不返回密钥。
3. **归属校验**：会话、消息、反馈、fork、分享全部带 `user_id`；越权一律 404，不泄露资源是否存在。匿名分享查看只按 `share_key + 未过期` 精确命中，且只返回正文（无 reasoning/工具/反馈）。
4. **输出守卫**：Prompt 套取/密钥字样直接替换为保守回答；写操作口吻追加只读声明；超长截断。
5. **限流与锁**：每用户 5 次/分钟 + 会话级生成锁（TTL 300s，覆盖整轮 240s 超时），防止刷量；不同会话可并行。分享查看额外按 IP 60 次/分钟限流。Redis 故障 fail-open。
