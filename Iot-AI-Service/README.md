# Iot-AI-Service — 物联网平台 AI 智能问答服务（Go）

上级：[GoEdge-IoT 平台根目录](../README.md) ｜ 身份来源：[Iot-User-Service](../Iot-User-Service/README.md) ｜ 数据来源：[Iot-Collector-Service](../Iot-Collector-Service/README.md) ｜ 前端：[Iot-Core-Web](../Iot-Core-Web/README.md)（`/ai/chat`、`/ai/share/:key`）

独立于 Core / User / Collector 的第五个服务：把**火山方舟（OpenAI 兼容）大模型**接到平台，让用户在自然语言里问「1#搅拌器昨天频率最高多少，超 45 了吗」这类问题，服务端用 **Agent 循环 + 只读工具**去采集服务取点位字典与历史时序，再流式（SSE）回答。

首期为**在线问答 MVP**：无 RAG、无文档入库、无写操作。AI 只能查询、解释与**画图**（v1.1 起的曲线/柱状图输出），不会下发指令、改配置、删点位。

生成任务与 HTTP 连接**解耦**：切走会话/断开订阅后 Agent 继续在后台执行并把正文与深度思考一并落库，切回历史会话可回放续看；「停止」走 `/ai/chat/stop` 真正取消后台任务。

## 技术栈

| 项 | 说明 |
| --- | --- |
| 语言 / 模块 | Go 1.27，module 名 `ai`，二进制 `bin/ai-service` |
| Web 框架 | Gin v1.11（统一 `Response_Use` 响应范式 `{Code,Msg,Data,Timestamp}`） |
| 大模型 | 火山方舟 `/api/v3/chat/completions`（`stream:true` + `tool_calls` 函数调用） |
| MySQL | go-sql-driver/mysql（库 `iot-ai-server`，4 张表：会话 / 消息 / 工具轨迹 / 反馈） |
| Redis | go-redis/v9（**db 7**，只做每分钟限流与会话级生成锁，不存业务数据） |
| 鉴权 | 委托 `Iot-User-Service`：AK/SK 换内部令牌 → 请求级 `/internal/auth/check` + RBAC |
| 只读取数 | `Iot-Collector-Service` HTTP + HMAC 直连（点位字典 / 历史时序） |
| 监听端口 | HTTP 8106（见 `configs/config.yaml` 的 `API.post`） |

## 目录结构

```
Iot-AI-Service/
├── cmd/server/            # 进程入口：配置/日志/MySQL/Redis 初始化 + 优雅退出
├── configs/config.yaml    # 全部运行配置（APP/MYSQL/REDIS/LOG/API/USER_API/ARK/AGENT/CHART/COLLECTOR/LIMIT）
├── deploy/
│   ├── iot-ai-server.sql  # 建库 + 4 张表（硬前提，程序只读比对不建表）
│   ├── migrate_chart.sql  # 存量库升级：ai_tool_trace 加 series_json / point_count
│   ├── migrate_share.sql  # 存量库升级：ai_conversation 加 share_key / share_expire_at
│   ├── migrate_feedback_correct.sql # 存量库升级：ai_feedback 加 is_correct（回复是否正确）
│   └── collector_grant.sql# 采集器侧只读授权（api_key + 权限 + API 角色 + 绑定）
├── internal/
│   ├── config/            # YAML 解析、默认值回填、按天日志
│   ├── handler/           # 路由、鉴权、SSE 问答、后台任务中心、续传/停止、会话/反馈/状态、图表取数、ai.md
│   ├── agent/             # Agent 循环、工具、时间预处理、输出守卫、Prompt、图表降采样
│   └── repo/
│       ├── ark/           # 方舟流式客户端（SSE 解析 + 重试 + 进程内熔断）
│       ├── collector/     # 采集器只读客户端（HMAC + 字典缓存）
│       ├── mysql/         # 4 张表的 SQL + 只读 schema 比对
│       └── redis/         # 限流计数与生成锁
├── pkg/security/          # 随机 key / 令牌工具
├── Makefile run.sh stop.sh
└── bin/ logs/
```

接口契约、SSE 事件协议、工具返回结构、错误码与安全说明见 **[internal/handler/ai.md](./internal/handler/ai.md)**（本服务的接口事实源）。

从零接入（部署顺序、鉴权、10 种 SSE 事件、attach/stop、图表输出、前端接入与排错）见 **[AI 问答服务功能与接入指南](../doce/AI问答服务_功能与接入指南.md)**。图表专项设计见 **[图表输出接入设计（ECharts 增补包 v1.1）](<../doce/AI 问答服务 · 曲线与图表输出接入设计（ECharts 增补包 v1.1）.md>)**。

## 部署步骤

依赖顺序：**用户服务（已支持 `INTERNAL.clients`）→ 采集服务（只读授权）→ AI 服务**。四个库的建库顺序与平台启动顺序见 [平台架构与部署指南](../doce/平台架构与部署指南.md)。

### 1) 初始化 AI 库

```bash
mysql -u root -p < deploy/iot-ai-server.sql
```

建 `iot-ai-server` 与 4 张表。程序启动时 `internal/repo/mysql/schema.go` **只读比对**（类型 / 非空 / 默认值 / 主键），缺表或结构不符直接 FATAL 退出，**不会自动建表或加列**；改结构只能改脚本 + 手工迁移。

### 2) 采集器侧只读授权

```bash
openssl rand -hex 32          # 生成 SK
# 把同一个 SK 填到两处：
#   · deploy/collector_grant.sql 里的 <SK>
#   · configs/config.yaml 的 COLLECTOR.secret_key
mysql -u root -p iot-collector-server < deploy/collector_grant.sql
```

脚本创建 AK `ai-service` 与 API 角色 `ai_service`，只授予两个只读主题：`/config/point/query`（含 `/config/point/search`）与 `/history/data/query`。任何写接口（下发 / 改配置 / 删点位）都不会命中这个 AK，即使被提示词攻击也无法越权。脚本幂等，可重复执行；采集器 RBAC 结果有 TTL 缓存（默认 30m），授权变更后需等一个 TTL 或重启采集服务。

### 3) 用户服务登记 AI 为内部客户端

在 `Iot-User-Service/configs/config.yaml` 的 `INTERNAL.clients` 增加一条（与 AI 服务 `USER_API` 完全一致），重启用户服务：

```yaml
INTERNAL:
  clients:
    - name: "ai-service"
      access_key: "ai-service"
      secret_key: "<与 AI 服务 USER_API.secret_key 一致>"
```

存量库还需执行权限种子（6 条 `ai:*` 权限，id 73–78，幂等）：

```bash
mysql -u root -p < ../Iot-User-Service/deploy/migrate_ai_perms.sql
# 存量库升级分享（仅首次升级需要）
mysql -u root -p iot-ai-server < deploy/migrate_share.sql
# 存量库升级反馈双维度（ai_feedback 加 is_correct，仅首次升级需要）
mysql -u root -p iot-ai-server < deploy/migrate_feedback_correct.sql
# 图表能力另加 ai:chart（id 79，幂等）
mysql -u root -p < ../Iot-User-Service/deploy/migrate_ai_chart_perm.sql
```

超管自动获得全部启用权限；**普通角色需在「角色权限」页勾选这 9 项**后才能打开 AI 页面并使用图表/分享/继续。

### 4) 填写 AI 服务配置

`configs/config.yaml` 至少补齐三处，缺任一项功能会按 `AI_CONFIG_MISSING` / `COLLECTOR_NOT_CONFIGURED` 报错：

| 段 | 键 | 说明 |
| --- | --- | --- |
| `ARK` | `api_key` / `model_name`（或 `endpoint_id`）/ `thinking` | 方舟 API Key 与模型标识：`model_name` 直填模型 ID（如 `doubao-seed-2-1-pro-260915`，优先），也可填 `endpoint_id`（`ep-xxx`）；`thinking: true` 开启深度思考（前端展示思考过程） |
| `USER_API` | `secret_key` | 与用户服务 `INTERNAL.clients[ai-service]` 一致 |
| `COLLECTOR` | `secret_key` | 与采集器库 `api_key` 表 `ai-service` 一致 |

其它常用项：`ARK.temperature`(0.3) / `ARK.max_tokens`(1024) / `ARK.timeout`(60s)、`AGENT.max_tool_rounds`(8) / `AGENT.total_timeout`(240s) / `AGENT.tool_timeout`(12s) / `AGENT.history_rounds`(3) / `AGENT.max_message_len`(500) / `AGENT.presentation_tools`([render_chart]，不计轮次且数据轮次用尽后仍下发)、`CHART.enabled`(true) / `CHART.max_points`(800) / `CHART.max_per_message`(6)、`COLLECTOR.timeout`(10s) / `COLLECTOR.page_size`(1000) / `COLLECTOR.max_samples`(20000)、`LIMIT.chat_per_minute`(5)。

### 5) 启动与停止

```bash
./run.sh      # 后台启动：缺少 bin/ai-service 时先编译，写 PID，run-*.log 保留 30 份，2s 存活检查
./stop.sh     # 优雅停止
make run      # 前台调试
make build    # 只编译
```

配置与日志都用相对路径，**必须在服务根目录启动**。

## 单元测试

```bash
make test     # 依次跑 internal/agent（时间预处理/聚合/Guard/工具分片/图表降采样）与 internal/repo/ark（SSE 解析）
```

> `internal/config` 的 `init()` 按相对路径读 `configs/config.yaml`、`internal/repo/mysql` 的 `init()` 会连库并比对表结构，
> 而 `go test` 启动的测试进程工作目录是被测包目录，直接 `go test ./...` 会 init 失败 panic。
> `make test` 因此先 `go test -c` 编译测试二进制，再回到模块根目录逐个执行（本地 MySQL 需已执行 `deploy/iot-ai-server.sql`）。

## 接口一览

| 方法 | 路径 | 权限码 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/v1.0/ai/chat` | `ai:chat` | 流式问答，`text/event-stream`；生成在后台执行 |
| POST | `/api/v1.0/ai/chat/attach` | `ai:chat` | 切回会话：回放并续订阅后台任务 |
| POST | `/api/v1.0/ai/chat/stop` | `ai:chat` | 真正停止后台生成（落库 status=2） |
| POST | `/api/v1.0/ai/conversation/query` | `ai:conversation:query` | 我的会话列表 |
| POST | `/api/v1.0/ai/conversation/messages` | `ai:conversation:messages` | 会话消息 |
| POST | `/api/v1.0/ai/conversation/del` | `ai:conversation:del` | 批量删除会话 |
| POST | `/api/v1.0/ai/conversation/fork` | `ai:conversation:fork` | 在新对话中继续（复制历史问答，含思考过程） |
| POST | `/api/v1.0/ai/conversation/share` | `ai:conversation:share` | 生成/覆盖分享链接（随机 key + 1~30 天） |
| POST | `/api/v1.0/ai/conversation/share/cancel` | `ai:conversation:share` | 取消分享（旧链接失效） |
| POST | `/api/v1.0/ai/feedback/add` | `ai:feedback:add` | 是否有帮助 / 回复是否正确（两个维度独立落库） |
| GET | `/api/v1.0/ai/status` | `ai:status` | 模型 / 采集器 / 熔断 / 限流状态 |
| POST | `/api/v1.0/ai/tool/series` | `ai:chart` | 按 traceId 取图表降采样数据（前端画图） |
| POST | `/api/v1.0/ai/share/view` | **匿名** | 只读查看分享会话（IP 60 次/分钟限流） |

## 联调

```bash
BASE=http://127.0.0.1:8106
TOKEN=<登录用户服务拿到的 access_token>

# 0) 先看配置是否就绪（arkConfigured / collectorConfigured 应为 true）
curl -s "$BASE/api/v1.0/ai/status" -H "F-User-accountToken: $TOKEN"

# 1) 流式问答（-N 关闭 curl 缓冲，才能逐事件看到输出）
curl -N -X POST "$BASE/api/v1.0/ai/chat" \
  -H 'Content-Type: application/json' \
  -H "F-User-accountToken: $TOKEN" \
  -d '{"message":"1#搅拌器昨天频率最高多少，超45了吗"}'

# 预期依次收到：meta → status(thinking) → status(tool) → status(writing) → delta… → done

# 1.1) 断开订阅后后台继续：直接 Ctrl+C 终止上面 curl，查库可见该回答稍后变为 status=1 且 reasoning 非空

# 1.2) 切回续看（messageId 取 meta 事件里的值）：回放已产生事件后继续实时接收
curl -N -X POST "$BASE/api/v1.0/ai/chat/attach" \
  -H 'Content-Type: application/json' -H "F-User-accountToken: $TOKEN" -d '{"messageId":1024}'

# 1.3) 真正停止后台生成
curl -s -X POST "$BASE/api/v1.0/ai/chat/stop" \
  -H 'Content-Type: application/json' -H "F-User-accountToken: $TOKEN" -d '{"messageId":1024}'

# 2) 会话与消息（conversationKey 取上一步 meta 事件里的值）
curl -s -X POST "$BASE/api/v1.0/ai/conversation/query" \
  -H 'Content-Type: application/json' -H "F-User-accountToken: $TOKEN" -d '{"page":1,"pageSize":20}'

curl -s -X POST "$BASE/api/v1.0/ai/conversation/messages" \
  -H 'Content-Type: application/json' -H "F-User-accountToken: $TOKEN" \
  -d '{"conversationKey":"<key>","limit":50}'

# 3) 反馈（rating=是否有帮助 1/-1；isCorrect=是否正确 1/-1；两个维度可分开提交）
curl -s -X POST "$BASE/api/v1.0/ai/feedback/add" \
  -H 'Content-Type: application/json' -H "F-User-accountToken: $TOKEN" \
  -d '{"messageId":1024,"rating":-1,"isCorrect":1,"reasonCode":"wrong_value","comment":"应为 46.8"}'

# 4) 图表取数（traceId 取 SSE action 事件或 ai_tool_trace.id）
curl -s -X POST "$BASE/api/v1.0/ai/tool/series" \
  -H 'Content-Type: application/json' -H "F-User-accountToken: $TOKEN" -d '{"traceId":1201}'
```

落库校验：`ai_message` 有 user/assistant 两行（assistant `status=1`、`reasoning` 为深度思考全文、`actions` 有图表指令时非空）、`ai_tool_trace` 有本轮的 `get_tag_dict` / `query_ts_data` / `locate_event` / `render_chart` 轨迹（`query_ts_data` 行的 `series_json`/`point_count` 非空）、`ai_feedback` 有反馈行。

## 反向代理（重要）

SSE 必须**关掉代理缓冲**，否则事件会被攒到最后一起返回，前端表现为「长时间空白后突然全文出现」：

```nginx
location /api/v1.0/ai/ {
    proxy_pass http://127.0.0.1:8106;
    proxy_http_version 1.1;
    proxy_set_header Connection '';
    proxy_buffering off;
    proxy_read_timeout 300s;
}
```

## 关键设计约束

1. **无独立 RBAC**：每次请求都把「令牌 + ClientIP + Method + 完整 Path」转发用户服务判定，权限单一事实源在用户服务；本服务不存用户表，只有 `user_id` 引用。
2. **只读边界**：工具白名单只有 `get_tag_dict` / `query_ts_data` / `locate_event` 三个查询工具 + `render_chart` 表现层工具（只生成图表指令，不取数不写入）；采集器 AK 也只授两个只读主题。模型幻觉出的工具名一律拒绝执行。
3. **工具错误不中断对话**：`TAG_NOT_FOUND` / `NO_DATA` / `UPSTREAM_TIMEOUT` 等以 `role:"tool"` 内容回传模型，由模型向用户解释。
4. **有界生成**：最多 8 轮**数据工具**（表现层工具不入计数，且数据轮次用尽后仍保留 `render_chart`；模型再要数据工具会收到 `ROUND_LIMIT` 引导总结；总轮次保险 = max+3）、整轮 240s（开启深度思考后约需多轮思考+工具预算）、单工具 12s、历史 3 轮（不含 tool 消息）、单条消息 500 字。
5. **后台生成与落库**：先插 `status=0` 的 assistant 占位行并立刻发 `meta`，Agent 在后台 goroutine 执行；客户端断开/切换会话只结束订阅，任务继续并回写正文与 `reasoning`；上游故障按 `status=3`、用户调 `/ai/chat/stop` 按 `status=2`；进程崩溃遗留的 `status=0` 在下次启动时统一改 3。任务中心在进程内（单实例假设），事件保留 5 分钟供 attach 回放，超时后 attach 回数据库快照。
6. **限流与并发**：每用户 5 次/分钟 + **会话级**生成锁（`ai:chat:busy:{uid}:{convID}`，300s，大于整轮 240s 超时）；不同会话可并行生成；Redis 故障时 fail-open。
7. **凭证不落日志**：方舟 Key 只在请求头；错误日志只记状态码与响应体前 500 字节；`/ai/status` 不返回任何密钥。
8. **图表三流分离**：模型只看 `result_snapshot`（≈300 token）；画图曲线另存 `ai_tool_trace.series_json`（≤`CHART.max_points`，LTTB 保尖峰、缺数插 null）经 `/ai/tool/series` 回源；动作指令随 SSE `action` 与 `ai_message.actions` 回放。`CHART.enabled=false` 时工具不注册、接口 403，行为回到改造前。

## 排错

| 现象 | 定位 |
| --- | --- |
| 启动即退出，日志报 schema 差异 | 未执行 `deploy/iot-ai-server.sql` 或表结构被改动，按日志列出的差异手工迁移 |
| 401 | `USER_API` 的 AK/SK 与用户服务 `INTERNAL.clients` 不一致，或登录令牌过期 |
| 403 | 当前角色未勾选对应 `ai:*` 权限 |
| 503 `AI_CONFIG_MISSING` | `ARK.api_key` 未填，或 `ARK.model_name` 与 `ARK.endpoint_id` 同时为空 |
| 问答报 `AI_MODEL_NOT_OPEN` | 方舟 404 `ModelNotOpen`：API Key 所属账号未开通该模型，需在方舟控制台「开通模型服务」 |
| 工具报 `COLLECTOR_NOT_CONFIGURED` | `COLLECTOR.access_key` / `secret_key` 为空 |
| 工具报 `COLLECTOR_DENIED` | 采集器未执行 `collector_grant.sql`，或授权变更后 TTL 未过 |
| 429 | 触发每分钟 5 次限流，或该会话还有回答在后台生成（可先调 `/ai/chat/stop`） |
| 前端长时间无输出后全文出现 | nginx 未关闭 `proxy_buffering` |
| 图表位置显示「暂无数据」 | `query_ts_data` 未产生 `series_json`（未带 `agg=raw`/`interval`）或 traceId 无效 |
| `/ai/tool/series` 403 | `CHART.enabled=false` 或角色未勾选 `ai:chart` |
| 启动报 schema 差异含 `series_json` | 存量库未执行 `deploy/migrate_chart.sql` |
| 启动报 schema 差异含 `share_key` | 存量库未执行 `deploy/migrate_share.sql` |
| 启动报 schema 差异含 `is_correct` | 存量库未执行 `deploy/migrate_feedback_correct.sql` |

## 许可证

平台整体采用仓库根目录 [LICENSE](../LICENSE) 中的 **GNU AGPL-3.0**；第三方依赖许可见 [THIRD_PARTY_LICENSES.md](../THIRD_PARTY_LICENSES.md)。
