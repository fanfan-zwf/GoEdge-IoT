# views — 业务页面

上级：[src](../README.md)

所有路由页面的集合：文件名即路由模块里 `component` 指向的单文件组件。页面只负责"取数 + 展示 + 交互"，布局壳、标签页、主题由 [`layout`](../layout/README.md) 统一提供。

## 已启用页面（有路由）

| 目录 | 路由 | 说明 |
| --- | --- | --- |
| [`home/`](./home/README.md) | `/home` | 首页：欢迎卡片 + 5 套主题皮肤预览 |
| [`login/`](./login/README.md) | `/login` | 登录页（Deep Console 视觉，含服务器地址高级设置） |
| [`media/`](./media/README.md) | `/media/list` | 媒体库：RustFS 对象浏览、预签名直传/预览/下载、批量删除 |
| [`scada/`](./scada/README.md) | `/scada/screen`、`/scada/edit`、`/scada/view`、`/scada/collector` | 组态：画面管理、编辑器、运行时、采集器实例管理（全部收在 `/scada` 一个前缀下） |
| [`rbac/`](./rbac/README.md) | `/system/rbac` | RBAC：角色 / 权限字典 / 授权绑定 |
| [`user/`](./user/README.md) | `/system/user` | 登录账号（`user_account`）管理 |
| [`log/`](./log/README.md) | `/system/log` | 操作日志（`log_operate`）：多条件筛选、服务端分页、批量清理、JSON 详情 |
| [`error/`](./error/README.md) | 全屏 404（`router/utils.ts` 动态注册） | 页面不存在 |

## 页面约定

- 组件名统一 `defineOptions({ name: "..." })`，且必须与路由 `name` 一致，否则标签页/`keep-alive` 的 `include` 匹配不上。
- 取数只用 [`api/config.ts`](../api/config.ts) 中已存在的 `userApi` / `logApi` / `rbacApi` / `mediaApi` / `scadaApi`；**不要**使用 `configApi` 的 `drive/point/alarm/history/systemConfig/systemInfo` 与 `apiKeyApi`——这些分组指向 Core 后端不存在的路由。
- 按钮级权限统一 `v-perms="'域:资源:动作'"`（如 `scada:screen:publish`），页面内需要条件渲染时用 `hasPerms()`；权限码来自 `t_permission.topic_key`。
- 表格页统一结构：`el-card` + `page-toolbar` + `el-alert` 页头提示 + `el-table` + 分页；分页从 1 开始，`pageSize=0` 表示取全部（后端约定）。
- 动态标签页需把 `params` 转字符串再 `handleTags("push")`，详见 [`lay-tag`](../layout/components/lay-tag/README.md)。
- 新增页面后同步在 [`router/modules/`](../router/modules/README.md) 注册，并在本表补一行。
