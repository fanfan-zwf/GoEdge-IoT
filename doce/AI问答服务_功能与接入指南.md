# AI 智能问答服务 — 功能说明与接入指南

> 适用版本：Iot-AI-Service v1.2（2026.12，含 ECharts 图表输出与事件自动定位）
> 对应实现：`Iot-AI-Service/`（Go 服务，端口 8106）、`Iot-Core-Web/src/views/ai/`（Vue3 前端）
> 接口契约事实源：`Iot-AI-Service/internal/handler/ai.md`；图表设计：`doce/AI 问答服务 · 曲线与图表输出接入设计（ECharts 增补包 v1.1）.md`；本文侧重「功能全景 + 从零接入」。

---

## 1. 功能总览

AI 智能问答把**火山方舟大模型**接入物联网平台：用户在自然语言里问「1#搅拌器昨天频率最高多少，超 45 了吗」，服务端通过 **Agent 循环 + 只读工具**去采集服务取点位字典与历史时序，再以 SSE 流式回答。

| 能力 | 说明 |
| --- | --- |
| 流式问答 | SSE 逐字输出，含进度提示（理解问题 / 查询数据 / 整理回答） |
| 深度思考 | 模型 `reasoning_content` 实时推送，**全量落库**，历史会话可回显 |
| 后台生成 | 生成任务与 HTTP 连接解耦：切换会话 / 断开连接 / 关闭页面后继续执行并落库 |
| 切回续看 | `attach` 回放已产生的思考与正文，再继续实时接收；任务已结束按数据库快照补发 |
| 主动停止 | `stop` 真正取消后台 Agent（落库中断态），不是仅断开连接 |
| 多会话并行 | 并发锁按**会话**隔离，不同会话可同时生成 |
| 历史会话 | 会话列表 / 消息查询 / 删除，消息含思考过程与本人反馈 |
| 图表输出 | 模型调 `render_chart` 输出曲线/柱状图（`action` 事件），前端按 `traceId` 回源取数用 ECharts 渲染 |
| 事件自动定位 | 用户说「画停止前后各 10 分钟曲线」但没给时刻时，模型调 `locate_event` 从数据里找停止/启动跃变并直接画图，**不再反问用户要时间** |
| 反馈闭环 | 点赞/踩 + 原因 + 纠正答案，为二期训练样本回流预留 |
| 只读安全 | 工具白名单 3 个查询工具（`get_tag_dict` / `query_ts_data` / `locate_event`）+ 1 个表现层 `render_chart`（不取数不写入）；采集器 AK 只授两个只读主题 |

**首期边界**：无 RAG、无文档入库、无写操作。AI 只能查询、解释与画图，不会下发指令、改配置、删点位。

---

## 2. 架构与数据流

```
浏览器（Iot-Core-Web /ai 页面、组态抽屉）
   │  F-User-accountToken
   ▼
Iot-AI-Service :8106 ──鉴权转发──> Iot-User-Service :8105（令牌 + IP + RBAC）
   │
   ├── MySQL iot-ai-server：ai_conversation / ai_message / ai_tool_trace / ai_feedback
   ├── Redis db7：每分钟限流、会话级生成锁
   ├── 火山方舟 /api/v3/chat/completions（stream + tool_calls + thinking）
   └── Iot-Collector-Service :8103（点位字典 / 历史时序，HMAC 只读）
```

### 一次问答的完整时序（后台生成模型）

```
POST /ai/chat
  → 限流 → 方舟凭证检查 → 建/取会话 → 会话级锁
  → 取最近 3 轮历史 → 落 user 消息 + 空 assistant 消息(status=0)
  → 启动后台 goroutine（Agent 执行）→ 写 SSE 头 + meta
  → 本连接订阅任务事件（status/reasoning/reset/delta…）
  → 客户端断开 / 切换会话：只结束订阅，任务继续
  → 任务结束：回写正文+思考+status → 发布 done/error/aborted → 释放会话锁
      · 任务结束后事件保留 5 分钟，期间 attach 可完整回放
      · 超过 5 分钟 attach 走数据库快照（snapshot）
```

### 消息状态机（ai_message.status）

| status | 含义 | 触发场景 |
| --- | --- | --- |
| 0 | 生成中 | assistant 占位行，后台任务执行中 |
| 1 | 正常 | 正常结束 |
| 2 | 中断 | 用户调 `/ai/chat/stop` |
| 3 | 错误 | 上游超时/方舟报错；进程重启遗留的 0 在启动时统一改 3 |

---

## 3. 部署接入（五步）

依赖顺序：**AI 库 → 采集器授权 → 用户服务登记 → 配置 → 启动**。

### 3.1 初始化 AI 库

```bash
mysql -u root -p < Iot-AI-Service/deploy/iot-ai-server.sql
```

建 `iot-ai-server` 与 4 张表。程序启动时 `internal/repo/mysql/schema.go` **只读比对**结构（含 `ai_message.reasoning`/`actions`、`ai_tool_trace.series_json/point_count`），不符直接 FATAL 退出，不会自动建表/加列。存量库升级：

```bash
# 思考过程列（v1 存量库）
mysql -u root -p iot-ai-server -e "ALTER TABLE ai_message ADD COLUMN reasoning MEDIUMTEXT NOT NULL COMMENT '深度思考全量文本' AFTER content;"
# 图表能力列（v1.1 存量库）
mysql -u root -p iot-ai-server < Iot-AI-Service/deploy/migrate_chart.sql
```

### 3.2 采集器侧只读授权

```bash
openssl rand -hex 32   # 生成 SK，同一个值填两处：
#   · Iot-AI-Service/deploy/collector_grant.sql 里的 <SK>
#   · Iot-AI-Service/configs/config.yaml 的 COLLECTOR.secret_key
mysql -u root -p iot-collector-server < Iot-AI-Service/deploy/collector_grant.sql
```

脚本创建 AK `ai-service`，只授两个只读主题：`/config/point/query`（含 search）与 `/history/data/query`。任何写接口都不会命中该 AK。

### 3.3 用户服务登记 AI 为内部客户端 + 权限种子

`Iot-User-Service/configs/config.yaml`：

```yaml
INTERNAL:
  clients:
    - name: "ai-service"
      access_key: "ai-service"
      secret_key: "<与 AI 服务 USER_API.secret_key 一致>"
```

存量库执行权限种子（6 条 `ai:*`，id 73–78，幂等）：

```bash
mysql -u root -p < Iot-User-Service/deploy/migrate_ai_perms.sql
```

图表能力另加 `ai:chart`（id 79，幂等）：

```bash
mysql -u root -p < Iot-User-Service/deploy/migrate_ai_chart_perm.sql
```

权限与 RBAC 主题：

| 权限码 | RBAC 主题 | 覆盖 |
| --- | --- | --- |
| `ai:chat` | `/ai/chat/#`（`#` 匹配零段或更多） | chat、attach、stop |
| `ai:conversation:query` | `/ai/conversation/query` | 会话列表 |
| `ai:conversation:messages` | `/ai/conversation/messages` | 会话消息 |
| `ai:conversation:del` | `/ai/conversation/del` | 删除会话 |
| `ai:feedback:add` | `/ai/feedback/add` | 回答反馈 |
| `ai:status` | `/ai/status` | 服务状态 |
| `ai:chart` | `/ai/tool/series` | 按 traceId 取图表数据 |

> 超管自动获得全部启用权限；普通角色需在「角色权限」页勾选。权限判定结果有 Redis 缓存（TTL 30m），改种子后最多等一个 TTL 生效。

### 3.4 AI 服务配置（`Iot-AI-Service/configs/config.yaml`）

| 段 | 关键项 | 说明 |
| --- | --- | --- |
| `MYSQL` | `dsn` | 库 `iot-ai-server` |
| `REDIS` | `database: 7` | 限流与会话锁 |
| `API` | `post: 8106` | HTTP 端口 |
| `USER_API` | `base_url` / `access_key` / `secret_key` | 与用户服务 `INTERNAL.clients[ai-service]` 一致 |
| `ARK` | `api_key` / `model_name`（或 `endpoint_id`）/ `thinking` / `timeout` | `thinking: true` 开启深度思考；`timeout: 60s` |
| `AGENT` | `max_tool_rounds: 8` / `total_timeout: 240s` / `tool_timeout: 12s` / `presentation_tools: [render_chart]` | 轮次按「轮」计数（一轮并行多设备只算 1 轮）；`presentation_tools` 不计入，且数据轮次用尽后仍单独下发（保证最后一批数据仍能画图）；多设备定位/查询/画图需要 8 轮与 240s 预算 |
| `CHART` | `enabled: true` / `max_points: 800` / `max_per_message: 6` | 图表灰度开关、单图最大点数（超出 LTTB 降采样）、单回答最大图表数；`enabled=false` 时不注册 `render_chart`、`/ai/tool/series` 返回 403 |
| `COLLECTOR` | `base_url` / `access_key` / `secret_key` | 与采集器 `api_key` 表 `ai-service` 一致 |
| `LIMIT` | `chat_per_minute: 5` | 每用户每分钟问答次数 |

缺 `ARK.api_key` 或模型标识 → 问答返回 503 `AI_CONFIG_MISSING`；缺采集器凭证 → 工具报 `COLLECTOR_NOT_CONFIGURED`。

### 3.5 启动

```bash
cd Iot-AI-Service
make build     # 结构变更后必须重新编译
./run.sh       # 后台启动（写 PID、日志保留 30 份、2s 存活检查）
./stop.sh      # 优雅停止
```

配置与日志用相对路径，**必须在服务根目录启动**。

---

## 4. 鉴权方式

- AI 服务**没有独立 RBAC**：每个请求把「令牌 + ClientIP + Method + 完整 Path」转发用户服务 `/api/v1.0/internal/auth/check` 判定。
- 请求头只认 `F-User-accountToken: <access_token>`；401 用 `F-User-refreshToken` 续签（前端 `refreshAccessToken()`）。
- 无 Token → 401；无权限 → 403；用户服务不可用 → 520（fail-closed）。
- 会话归属：`user_id` 来自鉴权结果，别人的会话/消息一律按「不存在」返回 404。

---

## 5. 接口协议

统一前缀 `/api/v1.0/ai`。除 `GET /status` 外全部 `POST` + `Content-Type: application/json`。

非 SSE 响应：

```json
{ "Code": 200, "Msg": "ok", "Data": {}, "Timestamp": "2026-12-07T15:04:05.123+08:00" }
```

`Code` 即 HTTP 状态码：200/401/403/404/409/417/429/503/520。

### 5.1 POST /ai/chat — 发起问答（SSE）

```json
{
  "conversationKey": "Xk3...",   // 可空：空=新建会话
  "message": "1#搅拌器昨天频率最高多少，超45了吗",
  "context": { "selectedTag": "/净水站/315/DB1/1#絮凝搅拌器频率反馈", "sceneName": "净水站首页" }
}
```

前置校验（SSE 头写出前，失败按普通 JSON 返回）：消息非空/≤500 字 → 限流 → 方舟凭证 → 会话归属 → 会话锁。

错误码（`error` 事件）：`AI_CONFIG_MISSING`、`AI_UPSTREAM_TIMEOUT`、`AI_UPSTREAM_ERROR`、`AI_MODEL_NOT_OPEN`。

### 5.2 SSE 事件协议（10 种）

```
event: meta        data: {"conversationKey":"...","messageId":1024,"model":"..."}
event: status      data: {"stage":"thinking|tool|writing","text":"正在理解问题","tool":""}
event: reasoning   data: {"text":"思考增量……"}
event: reset       data: {}
event: action      data: {"actionType":"render_chart","chartId":"c_1024_1796645203589","traceId":1201,"chartType":"line","title":"…","seriesName":"…","yAxisName":"…","threshold":45,"showArea":false}
event: delta       data: {"text":"回答增量 "}
event: snapshot    data: {"content":"...","reasoning":"...","actions":[],"tokensIn":0,"tokensOut":0,"latencyMs":0}
event: done        data: {"messageId":1024,"tokensIn":4520,"tokensOut":780,"latencyMs":3200}
event: error       data: {"code":"AI_UPSTREAM_TIMEOUT","message":"..."}
event: aborted     data: {}
```

正常状态机：

```
meta → status(thinking) → [reasoning…] → [status(tool) → [reset] → …] → status(writing) → delta… → done
```

- `reasoning`：模型思考增量，前端追加展示；后端全量累积，任务结束时写入 `ai_message.reasoning`。
- `reset`：工具轮中间的旁白不是最终回答——清空已展示正文，等下一轮重新输出（`reasoning` 不清）。
- `action`：结构化图表指令，**不改变生成状态**；前端按 `chartId` 去重挂图表位，用 `traceId` 调 `/ai/tool/series` 取 x/y（见 5.8）。
- `snapshot`：仅 attach 时出现，用数据库快照补全气泡（含 `actions`，随后跟 `done`/`error`/`aborted`）。
- `aborted`：回答已被停止（status=2）。
- `done`/`error`/`aborted` 必有其一（仅断开订阅除外），收到即结束本轮。

**断开语义**：客户端断开/切换会话**只结束订阅**，后台 Agent 继续执行并落库（status=1）；只有 `/ai/chat/stop` 会取消任务。

### 5.3 POST /ai/chat/attach — 切回会话续看

```json
{ "messageId": 1024 }
```

| 情况 | 行为 |
| --- | --- |
| 任务仍在内存 | `meta` → 回放全部已产生事件 → 继续实时接收直到 `done`/`error`/`aborted` |
| 任务结束 ≤5 分钟 | 同上（完整回放，最终收到终态事件） |
| 任务结束 >5 分钟 | `meta` → `snapshot`（数据库全文）→ 终态事件 |
| DB status=0 但内存无任务 | 修正为 `status=3`，`snapshot` → `error` |

校验：必须是本人会话下的 assistant 消息，否则 404；`messageId` 缺失 417。

### 5.4 POST /ai/chat/stop — 停止后台生成

```json
{ "messageId": 1024 }
```

- 仅对本人会话下 `status=0` 的消息生效；取消 Agent → 落库 `status=2` → 发布 `aborted`。
- 消息已结束或任务不在内存 → `409`。

### 5.5 会话接口

| 接口 | 入参 | 返回 |
| --- | --- | --- |
| `POST /ai/conversation/query` | `{page, pageSize, keyword}` | `{list:[{conversationKey,title,msgCount,lastTag,updatedAt}], total}` |
| `POST /ai/conversation/messages` | `{conversationKey, limit}` | `{conversation:{conversationKey,title}, list:[消息…]}` |
| `POST /ai/conversation/del` | `{keys:[...]}` | `{deleted:n}`，单次 ≤50，级联删消息/轨迹/反馈 |

消息行（`/ai/conversation/messages`）：

```json
{
  "id": 1024, "seq": 2, "role": "assistant",
  "content": "昨天最高 46.2Hz……",
  "reasoning": "先确认点位……",
  "status": 1, "createdAt": "2026-12-07 10:20:04",
  "actions": [ { "actionType": "render_chart", "chartId": "c_1024_1796645203589", "traceId": 1201,
    "chartType": "line", "title": "1#絮凝搅拌器频率反馈 · 最近1小时", "seriesName": "频率反馈",
    "yAxisName": "频率反馈", "threshold": 45, "showArea": false } ],
  "feedback": { "rating": -1, "reasonCode": "wrong_value", "comment": "应是 46.8" }
}
```

`reasoning` 为深度思考全量文本（旧数据/未开 thinking 为空串）；`actions` 为图表指令数组（无图表为 `[]`）；`feedback` 只回显当前用户的评价。

### 5.6 POST /ai/feedback/add — 回答反馈

```json
{ "messageId": 1024, "rating": -1, "reasonCode": "wrong_value", "comment": "……", "correctedAnswer": "……" }
```

`rating`: 1/-1；`reasonCode` 白名单 `wrong_value|wrong_tag|too_long|off_topic|other`；同一条回答重复提交即覆盖。

### 5.7 GET /ai/status — 服务状态

```json
{ "arkConfigured": true, "model": "doubao-…", "collectorConfigured": true, "breakerOpen": false, "limitPerMinute": 5 }
```

前端据此禁用输入框；不返回任何密钥。

### 5.8 POST /ai/tool/series — 按 traceId 取图表数据

前端收到 `action` 事件（或回放历史 `actions`）后二次取数。SSE 与 `ai_message.actions` 只传「怎么画」，x/y 永远走本接口按需拉。

```json
{ "traceId": 1201 }
```

返回（`Data`）：

```json
{
  "traceId": 1201,
  "tag": "/净水站/315/DB1/1#絮凝搅拌器频率反馈",
  "x": ["2026-12-07T19:07:35+08:00", "…"],
  "y": [36.2, 37.1, null],
  "unit": "", "agg": "raw", "interval": "1m",
  "range": { "start": "…", "end": "…" },
  "pointCount": 25, "downsampled": false, "threshold": 45,
  "overLimit": [ { "start": "…", "end": "…" } ]
}
```

- `traceId` 必须回溯到**本人会话**的 assistant 消息产生的时序轨迹，否则一律 404（不区分不存在与越权）。
- `y` 中的 `null` 是原始缺数断点，前端必须 `connectNulls: false`，**不得补 0**。
- `x` 为 ISO8601 带时区，ECharts `type:'time'` 轴直接可用；超 `CHART.max_points` 时 LTTB 降采样（`downsampled=true`）。
- 错误：401 未登录；403 图表功能未开启（`CHART.enabled=false`）；417 traceId 为空；404 记录不存在/无绘制数据；520 数据库故障。
- 鉴权：Token + RBAC `ai:chart`（见 3.3）。

---

## 6. 前端接入指南（Vue 3）

参考实现：`Iot-Core-Web/src/api/ai.ts`（协议层）+ `src/views/ai/composables/useAiStream.ts`（状态机）。

### 6.1 关键原则

1. **SSE 不能用 axios**：用裸 `fetch` + `ReadableStream` 手工解析（`event:` / `data:` + 空行分隔），401 时刷新令牌重试一次。
2. **abort ≠ 停止**：`AbortController.abort()` 只断开订阅，后台继续生成；「停止按钮」必须先调 `aiApi.chatStop({messageId})` 再 abort。
3. **切会话 = detach**：只 abort 当前订阅、不改消息状态；切回时若末尾 assistant `status===0`，自动 `attach(messageId)` 续看。
4. **历史思考默认折叠**：流式生成中（status=0 且无正文）展开，历史回显折叠，尊重用户手动展开。
5. **迟到回调防护**：用递增的流序号（seq）让已断开订阅的回调失效，避免误写新会话状态。

### 6.2 事件 → 气泡映射

| 事件 | 前端动作 |
| --- | --- |
| `meta` | 记录 `conversationKey`；新气泡写入 `id=messageId` |
| `status` | 更新进度行文案（无正文时才显示） |
| `reasoning` | `msg.reasoning += text` |
| `reset` | `msg.content = ""` |
| `action` | 按 `chartId` 去重 push 到 `msg.actions`，气泡内渲染 `<AiChartBlock>` |
| `delta` | `msg.content += text`；清空进度行 |
| `snapshot` | 覆盖 `content/reasoning/actions/tokens/latency` |
| `done` | `status=1`，写入 tokens/latency |
| `error` | `status=3` + 错误文案 |
| `aborted` | `status=2` |
| `onFinish` | 复位 sending / 停止按钮 |

### 6.3 最小接入示例

```ts
import { streamAiChat, streamAiChatAttach, aiApi } from "@/api/ai";

// 发起
const handle = streamAiChat({ conversationKey, message }, {
  onMeta: m => { messageId = m.messageId; },
  onReasoning: text => (reasoning += text),
  onReset: () => (content = ""),
  onAction: a => { if (!msg.actions.some(x => x.chartId === a.chartId)) msg.actions.push(a); },
  onDelta: text => (content += text),
  onSnapshot: s => { content = s.content; reasoning = s.reasoning; msg.actions = s.actions ?? []; },
  onDone: d => (latencyMs = d.latencyMs),
  onError: e => (errorText = e.message),
  onAborted: () => (status = 2),
  onFinish: () => (sending = false)
});

// 切走（不停止后台）
handle.abort();

// 切回续看
const h2 = streamAiChatAttach({ messageId }, handlers);

// 真正停止
await aiApi.chatStop({ messageId });
h2.abort();
```

图表块（收到 `action` 后按 `traceId` 取数渲染，参考 `src/views/ai/components/AiChartBlock.vue`）：

```ts
const series = await aiApi.toolSeries({ traceId: action.traceId });
// series.x 直接给 type:'time' 轴；series.y 含 null 断点，connectNulls:false
// series.threshold>0 → markLine 红虚线；series.overLimit → markArea 超限背景
```

### 6.4 nginx 反代（必须关缓冲）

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

## 7. 数据库表（iot-ai-server）

| 表 | 用途 | 关键点 |
| --- | --- | --- |
| `ai_conversation` | 会话 | `conversation_key` 唯一；`(user_id, updated_at)` 索引；`last_tag/last_range_*` 支持省略式追问 |
| `ai_message` | 消息 | `(conversation_id, seq)` 索引；`status` 0/1/2/3；`reasoning` 思考全文；`actions` 图表指令 JSON 数组；`citations` 二期预留 |
| `ai_tool_trace` | 工具轨迹 | 每轮工具一行；`result_snapshot` 存喂模型的聚合摘要；`series_json` 存画图用降采样曲线（≤`CHART.max_points`，不进模型上下文）、`point_count` 点数 |
| `ai_feedback` | 反馈 | 唯一键 `(message_id, user_id)`，upsert 覆盖 |

---

## 8. 关键设计说明

1. **Agent 约束**：最多 8 轮**数据工具**（按轮不按调用个数；数据轮次用尽后仍保留 `render_chart`，总轮次保险 = max+3）、整轮 240s、单工具 12s、历史 3 轮（不含 tool 消息）、单条消息 500 字。
2. **会话级锁**：`SET ai:chat:busy:{uid}:{convID} NX EX 300`，任务结束释放，客户端断开不释放；不同会话并行。获取锁后、任务启动前的失败路径会归还锁。
3. **限流**：`INCR ai:chat:rpm:{uid}:{unixMinute}`，默认 5 次/分；Redis 故障 fail-open。
4. **熔断**：进程内连续 5 次失败后 60s 直接返回 `AI_UPSTREAM_TIMEOUT`，成功一次清零（单实例口径）。
5. **任务中心**：进程内（单实例假设），事件完整保留 + notify 唤醒 + 回放；结束 5 分钟后清理；进程重启时遗留 `status=0` 统一改 3。
6. **工具错误不中断对话**：`TAG_NOT_FOUND`/`NO_DATA`/`UPSTREAM_TIMEOUT` 等以 `role:"tool"` 内容回传模型，由模型向用户解释。
7. **输出守卫**：Prompt 套取/密钥字样替换为保守回答；写操作口吻追加只读声明；图表参数 JSON 泄漏（`render_chart` / `"chartType":`）整段替换；超长截断。
8. **图表三流分离**：模型只看 `result_snapshot`（≈300 token）；画图曲线另存 `series_json`（≤800 点，LTTB 保尖峰、缺数插 null）经 `/ai/tool/series` 回源；动作指令（`chartId`/`traceId`）随 SSE `action` 与 `ai_message.actions` 回放。
9. **凭证不落日志**：方舟 Key 只在请求头；`/ai/status` 不返回密钥。

---

## 9. 排错

| 现象 | 定位 |
| --- | --- |
| 启动即退出，日志报 schema 差异 | 未执行/未升级 `deploy/iot-ai-server.sql`，按差异手工迁移（如缺 `reasoning` 列） |
| `listen tcp :8106: bind: address already in use` | 端口被旧实例占用：`fuser -k 8106/tcp` 后重新 `./run.sh` |
| 401 | `USER_API` AK/SK 与用户服务 `INTERNAL.clients` 不一致，或登录令牌过期 |
| 403 | 当前角色未勾选对应 `ai:*` 权限（或种子未执行、缓存未过期） |
| 503 `AI_CONFIG_MISSING` | `ARK.api_key` 未填或 `model_name`/`endpoint_id` 均为空 |
| `AI_MODEL_NOT_OPEN` | 方舟账号未开通该模型，需在控制台「开通模型服务」 |
| 工具报 `COLLECTOR_NOT_CONFIGURED` / `DENIED` | 采集器凭证缺失 / 未执行 `collector_grant.sql` |
| 429 | 每分钟 5 次限流，或该会话还有回答在后台生成（可先 stop） |
| 切回会话仍显示「生成中」 | 确认服务进程未重启；重启会丢失内存任务，遗留 status=0 由 attach 修正为 3 |
| 前端长时间空白后全文出现 | nginx 未关闭 `proxy_buffering` |
| 图表位置显示「暂无数据」 | `query_ts_data` 未带 `agg=raw`/`interval`（无 series_json），或 traceId 无效；查 `ai_tool_trace.series_json` |
| `/ai/tool/series` 返回 403 | `CHART.enabled=false`（灰度关闭）或角色未勾选 `ai:chart` |
| 图表请求 404 | traceId 不属于本人会话（越权口径）或记录无绘制数据 |
| 模型不画图 | `CHART.enabled=false` 时工具不注册；或 Prompt 未命中图表意图 |
| 切换历史会话时顶部闪现「新建会话」 | 已修复：`AiChatPanel` 仅在生成中（sending）才通告新会话 |

---

## 10. 文档关系

| 文档 | 定位 |
| --- | --- |
| 本文 | 功能全景 + 从零接入（部署、接口、前端、排错） |
| `Iot-AI-Service/internal/handler/ai.md` | 接口契约事实源（逐字段、逐错误码） |
| `doce/AI 问答服务 · 曲线与图表输出接入设计（ECharts 增补包 v1.1）.md` | 图表输出专项设计（三条数据流 / LTTB / action 协议） |
| `Iot-AI-Service/README.md` | 服务自身构建/启动/联调速查 |
| `doce/组态平台AI智能问答与微调闭环设计文档` | 总体设计（含二期规划） |
