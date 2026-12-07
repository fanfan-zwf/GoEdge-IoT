# internal/repo/collector — 采集器实例与令牌换发

上级：[repo](../README.md) ｜ 服务根目录：[Iot-Core-Service](../../../README.md)

Core 与 Iot-Collector-Service 之间唯一的桥梁。职责三块：维护采集器实例的内存快照（取代旧 `config.yaml` 的 `COLLECTORS` 段）、用 AK/SK 走 HMAC 调采集器 `/internal/issue-token` 换令牌、把长令牌留在 Core 的令牌池、只把短令牌交给浏览器。

## 文件

| 文件 | 行数 | 职责 |
| --- | ---: | --- |
| `collector.go` | 174 | 类型 `Collector_type`、HMAC 签名客户端 `IssueTokens`、`postJSON`、`hmacSignature`、`normalizeHttpBase` / `toWsBase`、`Validate`、`TestIssue` |
| `store.go` | 276 | 实例运行时模型与内存缓存：`Reload(ctx)` 从 `t_collector` 重载、`Lookup(id)`、`ListEnabled()`、`Resolve(id)`、`Validate`、`buildInstance` |
| `tokenpool.go` | 299 | 令牌池：`GetToken(ctx, collectorId, force)`、`DropToken`、`cachedClientToken`、`needRenew`（提前续签）、`issueAndCache`、Redis 读写 `readCached` |

## 令牌链路（不可改）

```
浏览器 → Core /config/scada/collector/token
           │ 1. 查内存快照找到实例（含 AK/SK）
           │ 2. 命中 Redis 令牌池则直接返回短令牌
           │ 3. 否则 HMAC 签名调采集器 /internal/issue-token
           ▼
     采集器返回 long(refresh) + short(access)
           │ long 只写 Core Redis 令牌池；short 回浏览器
           ▼
浏览器 → 直连采集器 HTTP/WS（F-IotCollector-accountToken 短令牌）
```

- **长令牌绝不出 Core**：`ClientToken` 结构体没有 refresh 字段，漏不出去。
- **续签只走 `issue-token` 的 `renew_token`**：禁止调采集器 `/auth/refresh-token`，那会用调用方（Core）IP 重签，浏览器使用会触发对端全账号登出。
- **签名口径**：`timestamp + nonce + path + body` 四段直接拼接，HMAC-SHA256 小写 hex；path 含 `/api/v1.0`，时间窗 ±60s，nonce 120s 不重复。两侧时钟漂移会表现为持续 401。

## 缓存与刷新

| 项 | 说明 |
| --- | --- |
| 快照刷新 | 实例增删改后 handler 显式调 `Reload(ctx)`，不每请求查库 |
| 令牌池 key | 每台采集器一份，存长/短令牌与过期时间 |
| 提前续签 | `needRenew` 判断剩余时间不足则续签，避免页面加载时串行换令牌 |
| 强制重取 | 接口 `force=true` 跳过缓存（前端拿旧令牌被采集器判 401 时用） |
