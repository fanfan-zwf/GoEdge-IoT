# utils/http — 空目录（已废弃）

上级：[utils](../README.md)

**当前目录为空**：没有 `index.ts`、没有 axios 封装、没有任何引用。脚手架原计划在此放 HTTP 客户端，本项目已将全部请求逻辑收敛到 [`src/api/config.ts`](../../api/config.ts)。

## 现状

| 项 | 状态 |
| --- | --- |
| 源码文件 | 无 |
| axios 实例 | 不在此处，见 `api/config.ts` 的 `http` |
| 业务引用 | 无 |

## HTTP 客户端实际位置

| 能力 | 位置 |
| --- | --- |
| `http` 单例、baseURL 动态解析 | `src/api/config.ts` |
| F-User-accountToken 注入、401 单飞刷新 | `src/api/config.ts` 拦截器 |
| 统一响应 `{Code,Msg,Data,Timestamp}` | `src/api/config.ts` |
| 预签名上传（原生 XHR） | `src/api/config.ts` 的 `presignPutUpload` |

## 注意

- 不要在此目录重新造一个 axios 实例，否则会绕过令牌刷新与统一错误提示。
- 该目录可以安全删除，不影响构建；保留 README 仅为说明"这里没有代码"。
