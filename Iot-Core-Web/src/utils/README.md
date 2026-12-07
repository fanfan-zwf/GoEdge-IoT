# utils — 通用工具

上级：[src](../README.md)

跨模块复用的工具函数。除常规格式化/存储/树处理外，本项目有两个**业务核心工具**：采集器连接池 `collectorPool.ts` 与采集器配置转换 `configFormat.ts`，组态与采集器页面都依赖它们。

## 文件

| 文件 | 说明 |
| --- | --- |
| `auth.ts` | 登录态：`userKey/TokenKey/multipleTabsKey`（均带 `iot-core-` 前缀，与采集器的 `iot-collector-*` 隔离，避免同 host 不同端口/同域部署时互相覆盖）、`getToken/setToken/removeToken`、`hasPerms`（权限判定，`*:*:*` 通配） |
| `collectorPool.ts` | **采集器连接池**（约 640 行）：按采集器维护 HTTP 短令牌与 WebSocket，`subscribe` 合并同 tag 订阅、`write` 写值、`listTagTree/listPointsUnderPath/searchPoints` 读点位、`setRoutes` 接收 Core 下发路由、401 强制换令牌；实时值首屏直接用 WS 首帧全量快照，**不再**额外调 `/point/read/value` |
| `configFormat.ts` | 采集器配置格式校验/转换：`TAG_FORMAT`、`CONVERSION_FORMAT`、`CONFIG_FORBIDDEN`、`CONFIG_MAX_LENGTH`、`isValidTag/isValidConversion/...` |
| `sso.ts` | 前端简版单点登录：URL 同时带 `username/roles/accessToken` 时清旧 token、写入新 token、去掉参数并 `location.replace` |
| `chinaArea.ts` | 省市区数据与 `CodeToText/TextToCode/regionData/provinceAndCityData`、`convertTextToCode` |
| `tree.ts` | 树工具：`extractPathList`、`deleteChildren`、`buildHierarchyTree`、`getNodeByUniqueId`、`appendFieldByUniqueId`、`handleTree` |
| `message.ts` | `ElMessage` 封装 `message(text, params)` 与 `closeAllMessage()`，统一类型/时长 |
| `mitt.ts` | 全局事件总线 `emitter`（`mitt`），用于跨组件通知（如标签页刷新） |
| `propTypes.ts` | props 类型助手（`propTypes.string.def()` 等），组件 props 广泛使用 |
| `responsive.ts` | `injectResponsiveStorage(app, config)`：初始化 `locale/layout` 等响应式持久化 |
| `print.ts` | `Print(dom, options)`：局部打印（隐藏 iframe 方式），带样式注入 |
| `preventDefault.ts` | `addPreventDefault()`：阻止图片拖拽/右键等默认行为 |
| `globalPolyfills.ts` | 兼容性 polyfill 占位（`export {}`），供旧浏览器补丁 |
| [http](./http/README.md) | **空目录**（HTTP 单例实际在 `src/api/config.ts`） |
| [localforage](./localforage/README.md) | IndexedDB/localStorage 封装，支持过期时间 |
| [progress](./progress/README.md) | NProgress 配置实例 |

## 使用

```ts
import { hasPerms } from "@/utils/auth";
import { collectorPool } from "@/utils/collectorPool";
import { isValidTag } from "@/utils/configFormat";

if (hasPerms("config:scada:screen:add")) { /* ... */ }
const collectors = await collectorPool.collectors();
```

## 注意

- `utils/http` 是复制采集器前端留下的空目录，**本项目没有 `utils/http/index.ts`**；所有 HTTP 请求从 `@/api/config` 的 `http` 实例发出。
- `collectorPool` 是单例，订阅由 `ownerId` 区分；组件卸载必须 `unsubscribe(ownerId)`，否则 WS 连接不会释放。
- `configFormat.ts` 的正则与后端采集器的点位命名规则同源，改动需与后端一并评估。
- `sso.ts` 是**副作用模块**（import 即执行），`router/index.ts` 顶部引入，不要在别处重复 import。
- `chinaArea.ts` 体积较大（全国省市区），只在需要的页面动态引入，避免进主包。
