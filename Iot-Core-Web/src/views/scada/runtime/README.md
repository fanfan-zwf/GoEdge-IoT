# scada/runtime — 运行时引擎

上级：[scada](../README.md) ｜ 实现手册：[GUIDE.md](../GUIDE.md) ｜ 被
[view](../view/README.md) 引用；edit 的预览复用同一套

> 硬约束：引擎（`evaluate` / `binding-runner` / `point-source` / `sanitize` / `scene-runtime` /
> `action-runner`）**不依赖 Vue、不依赖 svg.js**，只用原生 DOM；只有 `popup-service`
> 用 Vue 的 `shallowReactive` 保存弹窗栈。页面通过 `scene-runtime` / `action-runner` /
> `popup-service` 三个门面接入，不直接拼装实例。

## 七个文件

| 文件 | 职责 | 关键导出 |
| --- | --- | --- |
| `evaluate.ts` | 纯函数求值：无效判定 → 条件匹配 → calc → format | `invalidReason` / `matchCondition` / `formatValue` / `resolveBinding` |
| `binding-runner.ts` | 把求值结果写进 DOM、事件代理、过期回退 | `BindingRunner` / `writeProp` / `RunnerIssue` |
| `point-source.ts` | 采集器适配：短令牌直连 WS，裸值 → `PointPack` | `CollectorPointSource` |
| `sanitize.ts` | 运行页 SVG 净化（白名单减法） | `sanitizeSvg` / `sanitizeSvgElement` |
| `scene-runtime.ts` | 装配：字典 → runner → source → 首屏 → 订阅；主画面与弹窗共用 | `attachSceneRuntime` / `disposeSceneRuntime` / `buildPointDict` |
| `action-runner.ts` | 事件写值/跳转/弹窗/关窗的统一执行器 | `runScadaAction` / `ScadaActionHost` |
| `popup-service.ts` | 全局弹窗栈（与页面实例无关） | `scadaPopups` / `openScadaPopup` / `closeAllScadaPopups` |

`RunnerIssue` 为 `level + elementId + prop + msg`，可选 `tag`（绑定原文，带 `[采集器]` 前缀）；
弹窗右上角问题角标与运行页问题抽屉据此显示具体点位。

## 生命周期

```ts
const runner = new BindingRunner({ binding, onIssue, onAction });
                                     // staleTimeoutMs / batchFlushMs 写在 binding.runtime
runner.tags();                       // 绑定里出现的全部 TAG（预订阅）
runner.mount(svgXml, container);     // 净化 + 挂载，返回净化日志
runner.setPacks(initialPacks);       // 整包灌入（含质量码/时间），可选
runner.setRawValues(batch);          // WS 裸值入口
runner.reset(); runner.dispose();    // 切画面 / 销毁
```

## 刷新策略（性能三件套）

1. **同 tick 合并**：`batchFlushMs`（默认 100ms）内的多次推送合成一次求值。
2. **写前比对**：每条绑定记住上次写进 DOM 的字符串，值没变就不碰 DOM。
3. **断线清值**：过期定时器 `staleTimeoutMs` **默认 0（关闭）**——值帧只在变化时推
   （首帧是全量快照），协议层 ping 保活不携带值，稳定点位本来就不会有新推送，
   “无变化”不能当过期。断线改由 `point-source.downAll()` 判定，页面调 `reset()` 回退 `invalid ?? default`。

## 求值顺序

```
enabled=false 跳过
→ 点位无效（无数据 / Msg≠ok / 配了 staleTimeoutMs 且超时）→ invalid ?? default
→ calc（变量 value，失败回 default）
→ 条件顺序匹配，命中第一条返回 result；无条件时直接用 calc 后的值
→ 全部未命中 → default
→ format（precision/prefix/unit/thousand）
→ 类型校验后 setAttribute（text → textContent）
```

## 数据源约定

- **先 `collectorPool.collectors()` 再订阅**：实例列表、`fallbackId`、`CollectorLink`
  都在那里建；没拉列表就 `subscribe` 会静默跳过（不报错也没数据）。
  `CollectorPointSource.start()` 已内置 `await collectors()`。
- 不同 `collector_id` 分组订阅；tags 既无 `[采集器]` 前缀且画面 `binding.points`
  也没有 `collectorId` 时进 `missing` 并在控制台告警。
  → 现口径：路由优先级 **tag 前缀 `[采集器标识]` → `binding.points[].collectorId` →
  池子 `fallbackId`**；裸 tag 撞名且前缀不同时报 warn 并只按前者订阅。
- 令牌：`scadaApi.collector.token` 拿短令牌；AK/SK 永不出 Core，
  **前端不调用**采集器的 `/auth/refresh-token`。
- 写值：`writable(tag)` 先判 `binding.points[].accessMode`（`read` 或缺省拒绝），类型映射为
  `int64/float64/bool/string`；`dataTypeOf(tag)` 给事件执行器判断 bool/数值/文本。
- 元信息：全局字典已移除，运行时字典由画面 `binding.points` 清单构建
  （`scene-runtime.buildPointDict`）；无需再兼容停用状态（`disabled`）与未登记（`unregistered`）两个字段。
- 断链：`links()` 暴露每条连接状态，`retry()` 手动重连，`downAll()` 判本画面实例是否全断。

## 事件六种动作

动作统一交给 `action-runner.runScadaAction()`：写值在本文件内完成，跳转/弹窗/关窗回调
宿主（运行页、弹窗各自实现 `ScadaActionHost`）。

| 动作 | 行为 |
| --- | --- |
| `writeTag` | 直接下发固定值（bool 归一 true/false） |
| `confirmWrite` | 弹确认框后下发 |
| `promptWrite` | 弹数字输入框（min/max/precision/defaultValue），确认后下发 |
| `openScreen` | 关全部弹窗 → 同步 URL → 由路由 watch 重载画面 |
| `popupPanel` | 压入全局弹窗栈，由 `App.vue` 的 `ScadaPopupHost` 渲染（最多 3 层） |
| `closePanel` | 关闭触发它的那一层弹窗；整屏画面忽略 |

写值前统一过 `writable()` / `dataTypeOf()`；同一 ownerId + 元素 + tag 的写动作 300ms 内只执行一次。
事件用根节点代理（`closest('[id^=elem_]')`），不给每个图元单独挂监听。

事件图元另有悬停反馈（`applyHoverFeedback()`）：向 SVG 注入 `<style>` 与唯一 class，统一
`cursor:pointer!important`（含子元素）；`binding.hovers` 没颜色时走 `filter:brightness(0.82)` 变深，
配了 `#rgb/#rrggbb` 时用 `feFlood + feComposite(SourceAlpha) + feMerge` 做 40% 罩染。

## 净化规则

删标签 `script/foreignObject/iframe/object/embed`；删所有 `on*` 属性；
删 `javascript:`；删 `style` 里的 `expression()`。编辑器导入与运行页挂载共用同一函数。

## 验证

```bash
npx vue-tsc --noEmit --skipLibCheck
npx eslint src/views/scada/runtime
```
