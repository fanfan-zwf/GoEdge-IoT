# log — 操作日志

上级：[views](../README.md)

路由 `/system/log`（`name: "SystemLog"`），查看与清理 `log_operate` 表（归属 [Iot-User-Service](../../../Iot-User-Service/README.md)）。对应后端 `/config/log/*`（[`api/config.ts`](../../api/config.ts) 的 `logApi`）。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 单页日志视图：工具栏（刷新、批量删除）+ 筛选栏（对象 / 方式 / 关键字 / 时间范围）+ 表格 + 服务端分页 + 详情弹窗 |

## 取数与展示

| 项 | 说明 |
| --- | --- |
| 分页 | 服务端分页：`logApi.query({ page, pageSize })` + `logApi.count(同筛选条件)` 并行，`total` 来自 count 接口（pageSize 默认 20，可选 10/20/50/100） |
| 筛选 | `types`（all/log/account/system/media/scada）与 `operates`（add/del/update/query/login/logout）多选，值为后端英文标识；`keyword` 匹配操作人/详情；`start`/`end` 用 `YYYY-MM-DD HH:mm:ss` |
| 中文名 | 行数据自带 `type_name` / `operate_name`，前端不维护映射表；筛选下拉的中文标签走 i18n `log.types.*` / `log.operates.*` |
| 列表摘要 | `content` 为 JSON：优先取 `detail` 字段截断 140 字展示，无 detail 时截断原始 JSON |
| 详情 | 弹窗内 `el-descriptions` 展示基本信息 + `pre` 格式化 JSON（`JSON.stringify(parse, null, 2)`） |
| 删除 | 单条/批量均调 `logApi.del(ids)`，`ElMessageBox` 二次确认；删除动作本身会再记一条"日志/删"日志 |

## 注意

- 删除按钮带 `v-perms="'config:log:del'"`（权限码来自 `t_permission.topic_key`）；查询/统计走登录鉴权 + 后端 RBAC 兜底。
- 日志**不可修改**，页面只提供查询与清理；`config:log:query` / `config:log:count` 在权限表中已存在。
- 时间展示统一 `YYYY-MM-DD HH:mm:ss`（`formatTime`），后端返回 RFC3339，非法值原样显示。
- 切换筛选、重置、修改 pageSize 都会回到第 1 页再取数。
