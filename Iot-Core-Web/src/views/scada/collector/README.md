# scada/collector — 采集器实例管理

上级：[scada](../README.md) ｜ 实现手册：[GUIDE.md](../GUIDE.md) ｜ 路由：`/scada/collector`
（名称 `ScadaCollector`）

## 职责

维护 Core 侧登记的采集器实例（`collectorKey` / `baseUrl` / `wsUrl` / AK / SK / 令牌 TTL）。
**AK/SK 由 Core 代持，`secret_key` 只进不出**：列表 SQL 不查它，详情接口也不返回它。

## 令牌链（不可违反）

```
浏览器/前端 ──(collectorId)──> Core /config/scada/collector/token
                                  └─ Core 用 AK/SK 走 /internal/issue-token 换短令牌
                                       └─ 返回 accessToken（expiresIn 秒）
浏览器 ──(短令牌)──> 采集器 WS/HTTP 直连
```

- 前端**永远不接触** AK/SK，也**不调用**采集器的 `/auth/refresh-token`；
  短令牌到期就再向 Core 要一次（`token(collectorId, force?)`）。
- `force=true`：前端拿旧令牌被采集器判 401 时跳过令牌池重新换发。

## 页面能力

| 能力 | 接口 | 权限 |
| --- | --- | --- |
| 列表（关键字/状态/分页） | `collector.query` | `scada:collector:query` |
| 新增 | `collector.add` | `scada:collector:add` |
| 编辑 | `collector.update` | `scada:collector:update` |
| 删除（单/批） | `collector.del` | `scada:collector:del` |
| 试换令牌 | `collector.test` | `scada:collector:test` |
| 下拉（启用实例） | `collector.list` | `scada:collector:list` |

## 表单要点

| 字段 | 说明 |
| --- | --- |
| `collectorKey` | 唯一标识，建立后不可改（点位 `collector_id` 引用它） |
| `baseUrl` / `wsUrl` | 采集器 HTTP / WebSocket 地址，运行页直连用 |
| `accessKey` / `secretKey` | AK 明文；**SK 编辑时留空 = 保持库中原值**（后端回填旧 SK 再校验） |
| `accessTtl` / `refreshTtl` | 短令牌 / 刷新令牌有效期 |
| `timeout` | 请求超时 |
| `status` | 启用/停用；停用后不出现在点位下拉里 |

`collector.test` 只返回 `reachable` 与 `accessExpiresIn`，**不回令牌本身**。

## 注意

- 修改 `baseUrl/wsUrl` 后，运行页已建立的连接不会自动切换，需要刷新或 `retry`。
- 删除采集器不检查点位引用：画面绑定靠 tag 的 `[采集器]` 前缀自适应，
  删错实例只会在运行期表现为连不上（`missing`/连接告警），需要先确认没有画面在用。
- `secret_key` 不要在前端日志/控制台打印；接口返回体里本就没有该字段。

## 验证

```bash
npx vue-tsc --noEmit --skipLibCheck
npx eslint src/views/scada/collector
```
