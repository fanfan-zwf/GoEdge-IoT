# src/api — 后端接口封装与全局 HTTP 实例

上级：[src](../README.md) ｜ 后端：[Iot-Core-Service](../../../Iot-Core-Service/README.md)（媒体/组态）+ [Iot-User-Service](../../../Iot-User-Service/README.md)（认证/用户/RBAC/日志）

与后端通信的唯一入口。**所有请求复用 `config.ts` 里的 `http` 单例**，它统一处理 baseURL 动态解析（按路径前缀分发到两个后端）、F-User-accountToken 注入、401 单飞刷新与重放、`{Code,Msg,Data}` 信封解包、 按 code 弹消息、blob 下载。

访问令牌（短）走 `F-User-accountToken` 请求头，刷新令牌（长）走 `F-User-refreshToken` 请求头，不使用 `Authorization`。

## 文件

| 文件 | 行数 | 职责 |
| --- | ---: | --- |
| `config.ts` | 923 | `http` 实例 + 拦截器；双后端地址解析与路径前缀分发；`authApi` / `userApi` / `logApi` / `rbacApi` / `mediaApi` / `scadaApi`；媒体上传 XHR；组态全部 TypeScript 类型 |
| `user.ts` | 42 | 仅 `UserResult` / `RefreshTokenResult` 类型（store 使用），**不含请求逻辑** |

## 已对接后端的 API 分组

| 导出 | 前缀 | 覆盖 | 归属服务 |
| --- | --- | --- | --- |
| `authApi` | `/auth/*` | `login` / `refresh` / `logout` | User（8105） |
| `userApi` | `/config/user/*` | query/count/add/update/del（密码仅新增/改密提交） | User（8105 ） |
| `logApi` | `/config/log/*` | query/count/del；type/operate 传英文标识，返回行带 `type_name` / `operate_name` 中文名 | User（8105） |
| `rbacApi` | `/config/rbac/*` | 角色、权限字典、角色↔权限、主体↔角色、主体↔权限（绑定为"集合替换"） | User（8105） |
| `mediaApi` | `/config/media/*` | query/add(预签名上传)/download(302)/hrefs/del；`presignPutUpload` 用原生 XHR 直传 RustFS | Core（8104） |
| `scadaApi` | `/config/scada/*` | project（list/save/del）/ scene（list/published/content/save/copy/del/publish/offline/versions/rollback）/ collector（list/token/query/add/update/del/test） | Core（8104） |

## ⚠️ 历史遗留分组（Core 后端无对应路由）

`config.ts` 顶部还保留了从采集器前端沿用的分组：`configApi.drive`、`point`、`alarm`、`alarmData`、`history`、`historyData`、`tagTree`、`systemConfig`、`systemInfo`，以及 `apiKeyApi`、`exportConfig` / `importConfig`。这些接口在 Core 服务里**没有注册路由**，调用会 404 / 520，仅作为后续迁移参考，不要在新页面里使用。需要采集器数据时走 `utils/collectorPool.ts`（浏览器直连采集器）。

## 拦截器行为（务必了解）

| 场景 | 行为 |
| --- | --- |
| `AUTH_FREE_PATHS` | `/auth/login`、`/auth/refresh-token` 不注入访问令牌、不触发 刷新（否则死循环） |
| 401 | 非鉴权接口且未重放 → `refreshAccessToken()` 单飞刷新 → 带新 token 重放一次；刷新失败真正 `logOut()` |
| 业务 code | 2xx 直接 `return res`（业务自取 `.Data`）；其它按区间弹 success/info/warning/error 并 reject |
| `responseType: "blob"` | 透传整个 response，不走信封解包（导出 Excel） |
| baseURL 分发 | `/auth/`、`/config/user/`、`/config/rbac/`、`/config/log/` 走用户服务；其余走 Core（`resolveBaseURL()`） |
| Core 地址 | `platform-config.json BaseServer > VITE_BASE_SERVER > window.location.host`；同源时用相对路径 `/api/v1.0` |
| 用户服务地址 | `platform-config.json UserServer` / `VITE_USER_SERVER` > Core 地址同主机 + 8105；同源部署由 Nginx 按前缀分流 |

## 约定

1. 新增接口：在 `config.ts` 对应分组加 `http.post(...)`，不要新建实例、不要自带 baseURL；认证 / 用户 / RBAC / 日志类接口会自动分发到用户服务，其余到 Core。
2. 登录返回是 snake_case（`access_token` / `expires_in`），store 组装后才变 camelCase，别混用。
3. 媒体上传**不能**复用 `http`：预签名 URL 自带凭证，带 F-User-accountToken 会跨域预检失败。
4. 分页约定：`page`、`pageSize` 任一为 0 = 取全量（下拉候选用）。
