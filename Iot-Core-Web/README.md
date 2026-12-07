# Iot-Core-Web — 工业物联网组态平台管理台（Vue 3）

上级：[GoEdge-IoT 平台根目录](../README.md) ｜ 资源后端：[Iot-Core-Service](../Iot-Core-Service/README.md) ｜ 身份中心：[Iot-User-Service](../Iot-User-Service/README.md) ｜ AI 服务：[Iot-AI-Service](../Iot-AI-Service/README.md)

基于 `vue-pure-admin`（Vue 3 + Vite + TypeScript + Element Plus + Pinia）精简改造的**组态可视化平台前端**，对接 Core / User / AI 三个后端，提供：

- **组态画面**：2D SVG 编辑器、运行页、预览、版本发布 / 回滚、采集器实例管理；
- **3D 组态**：three.js + GLB 模型 + 节点树 + 轨道控制；
- **地图组态**：天地图底图 + 七类覆盖物 + 点位绑定；
- **媒体库**：RustFS 对象浏览、预签名直传、预览 / 下载 / 批量删除；
- **AI 智能问答**：SSE 流式对话、深度思考、ECharts 图表、分享链接、回答反馈；
- **萤石云视频**：账号管理、设备 / 通道树、实时播放、云台控制；
- **系统管理**：登录账号、RBAC 角色 / 权限 / 授权、操作日志。

> 本文件是**前端总览入口**。框架、页面与组态内核都有独立 README，请从 [🧭 模块导航](#-模块导航) 进入；组态实现细节见 [scada/GUIDE.md](./src/views/scada/GUIDE.md)。

## 📋 目录

- [技术栈](#-技术栈)
- [页面与路由](#-页面与路由)
- [模块导航](#-模块导航)
- [项目结构](#-项目结构)
- [快速开始](#-快速开始)
- [运行时服务器地址配置](#-运行时服务器地址配置)
- [鉴权与权限](#-鉴权与权限)
- [与后端的约定](#-与后端的约定)
- [许可证](#-许可证)

## 🔧 技术栈

| 类别 | 技术 | 说明 |
| --- | --- | --- |
| 框架 | Vue 3（组合式 API + `<script setup>`） | 主框架 |
| 构建 | Vite | 开发 / 打包；`vite.config.ts` |
| 语言 | TypeScript（严格模式） | `tsconfig.json`，类型检查 `vue-tsc` |
| UI | Element Plus + vxe-table | 组件库与高性能表格 |
| 状态 | Pinia | `src/store` |
| 路由 | vue-router（hash 模式） | `VITE_ROUTER_HISTORY="hash"`，动态路由按权限注入 |
| 国际化 | vue-i18n | 运行时加载 `public/locales/*.json` |
| HTTP | axios（全局单例） | `src/api/config.ts`，按路径前缀分发三个后端 |
| 图表 | ECharts 6 | 组态趋势、AI 图表 |
| 2D 组态 | 原生 SVG + `@svgdotjs/svg.js` | 画面正文直接存 MySQL |
| 3D 组态 | three.js + GLTFLoader | 只支持 GLB（贴图 / 动画内嵌） |
| 地图 | 天地图 JS API 4.0 | 浏览器 tk 由 Core 下发，控制台绑定域名白名单 |
| 视频 | ezuikit-js | 萤石云实时预览 / 云台 |
| 包管理 | **pnpm**（`only-allow pnpm`） | `package.json` name=`iot-core-web`，version=`7.0.0` |

## 🧭 页面与路由

| 路由 | 页面 | 说明 | 文档 |
| --- | --- | --- | --- |
| `/login` | 登录 | 账号 / 密码登录，服务器地址由 `platform-config.json` 提供 | [login](./src/views/login/README.md) |
| `/home` | 首页 | 欢迎卡片 + 5 套工业皮肤预览 | [home](./src/views/home/README.md) |
| `/scada/screen` | 画面管理 | 工程 CRUD、画面新建 / 复制 / 发布 / 下线 / 删除，编辑与预览入口 | [screen](./src/views/scada/screen/README.md) |
| `/scada/edit/:target?` | 2D 编辑器 | 画布编辑、属性面板、绑定规则、事件、版本、预览 | [edit](./src/views/scada/edit/README.md) |
| `/scada/view` | 2D 运行页 | 加载已发布画面，订阅采集器实时值，执行事件 | [view](./src/views/scada/view/README.md) |
| `/scada/preview/:code` | 2D 预览 | 与运行页同组件，读草稿 | [view](./src/views/scada/view/README.md) |
| `/scada/edit3d/:target?` | 3D 编辑器 | 场景节点树、GLB 模型、绑定与事件 | [scada](./src/views/scada/README.md) |
| `/scada/view3d` | 3D 运行页 | 已发布 3D 画面，模型加载进度、节点点击跳转 | — |
| `/scada/preview3d/:code` | 3D 预览 | 读草稿，与运行页共用组件 | — |
| `/scada/collector` | 采集器实例 | 实例 AK/SK 增删改查、连通性测试、令牌状态 | [collector](./src/views/scada/collector/README.md) |
| `/scada/map` | 地图管理 | 地图场景列表、发布 / 下线、编辑器与运行页入口 | — |
| `/scada/map/edit/:target?` | 地图编辑器 | 天地图底图、覆盖物绘制、属性绑定、校验 | — |
| `/scada/map/view?code=` | 地图运行页 | 已发布地图 + 覆盖物实时绑定，可投屏 | — |
| `/scada/map/preview/:code` | 地图预览 | 读草稿 | — |
| `/media/list` | 媒体库 | 目录树、上传队列、预签名直传、预览 / 下载 / 删除 | [media](./src/views/media/README.md) |
| `/ai/chat` | AI 问答 | 会话列表、SSE 流式回答、深度思考、图表、停止 / 续看、分享、反馈 | — |
| `/ai/share/:key` | AI 分享 | 匿名只读查看分享会话 | — |
| `/video/ezviz` | 萤石云视频 | 账号、设备 / 通道树、实时播放、云台、操作日志 | — |
| `/system/user` | 登录账号 | `user_account` 增删改查、启停、重置密码 | [user](./src/views/user/README.md) |
| `/system/rbac` | 角色权限 | 角色、权限字典、角色↔权限、主体↔角色 / 直接权限 | [rbac](./src/views/rbac/README.md) |
| `/system/log` | 操作日志 | 多条件筛选、服务端分页、批量清理、JSON 详情 | [log](./src/views/log/README.md) |

> 组态、地图、3D 的编辑器 / 预览 / 运行页**不进侧边栏菜单**，统一从对应管理列表打开，并支持框架内多标签页。

## 🧭 模块导航

### 框架与基础设施

| 模块 | 职责 | 文档 |
| --- | --- | --- |
| `src/README.md` | src 总览、根文件、启动与约定 | [src](./src/README.md) |
| `src/api` | HTTP 单例、三后端分发、令牌刷新、全部 API 分组与类型 | [api](./src/api/README.md) |
| `src/config` | `platform-config.json` 加载、默认配置、运行时覆盖 | [config](./src/config/README.md) |
| `src/router` | 静态 / 动态路由、守卫、菜单排序、标签页 | [router](./src/router/README.md) |
| `src/store` | Pinia：app / user / permission / multiTags / settings / epTheme | [store](./src/store/README.md) |
| `src/layout` | 侧边栏 / 顶栏 / 标签页 / 设置抽屉 | [layout](./src/layout/README.md) |
| `src/plugins` | Element Plus / ECharts / i18n / VxeTable 装配 | [plugins](./src/plugins/README.md) |
| `src/components` | 全局 `Re*` 组件（含采集器选点器 `RePointSelector`） | [components](./src/components/README.md) |
| `src/utils` | 令牌、采集器连接池、配置格式校验、树 / 消息 / 存储工具 | [utils](./src/utils/README.md) |
| `src/directives` | `v-perms` / 复制 / 防抖 / 水波纹 / 长按等指令 | [directives](./src/directives/README.md) |
| `src/style` | 全局样式、5 套工业皮肤、主题变量 | [style](./src/style/README.md) |
| `src/assets` | 图片、SVG、字体图标 | [assets](./src/assets/README.md) |

### 业务页面

| 模块 | 职责 | 文档 |
| --- | --- | --- |
| `src/views` | 全部页面索引与页面约定 | [views](./src/views/README.md) |
| `views/scada` | 2D / 3D / 地图组态、采集器实例 | [scada](./src/views/scada/README.md) · [GUIDE](./src/views/scada/GUIDE.md) |
| `views/scada/edit` | 编辑器内核：store / history / canvas / factory / 组件 | [edit](./src/views/scada/edit/README.md) |
| `views/scada/runtime` | 运行时引擎：求值 / 绑定 / 点位源 / 动作 / 弹窗 | [runtime](./src/views/scada/runtime/README.md) |
| `views/media` | 媒体库 | [media](./src/views/media/README.md) |
| `views/ai` | AI 问答、分享、图表、SSE 组合式函数 | — |
| `views/video/ezviz` | 萤石云账号 / 通道 / 播放 / 云台 | — |
| `views/rbac` | RBAC 角色 / 权限 / 授权 | [rbac](./src/views/rbac/README.md) |
| `views/user` | 登录账号管理 | [user](./src/views/user/README.md) |
| `views/log` | 操作日志 | [log](./src/views/log/README.md) |
| `views/login` | 登录页（Deep Console 视觉） | [login](./src/views/login/README.md) |
| `views/home` | 首页与皮肤预览 | [home](./src/views/home/README.md) |

## 📁 项目结构

```
Iot-Core-Web/
├── src/
│   ├── api/               # http 单例 + 三后端分发 + 业务 API（config.ts 为核心）
│   ├── assets/            # 静态资源
│   ├── components/        # 全局 Re* 组件（27 个）
│   ├── config/            # 平台配置加载与默认值
│   ├── directives/        # 权限 / 复制 / 防抖等指令
│   ├── layout/            # 主布局（navbar / sidebar / tag / setting）
│   ├── plugins/           # elementPlus / echarts / i18n / vxeTable
│   ├── router/            # 路由实例与 modules（home / scada / media / ai / video / system）
│   ├── store/             # Pinia 全局状态
│   ├── style/             # 全局样式与 5 套工业皮肤
│   ├── utils/             # auth / collectorPool / configFormat / tree / message ...
│   ├── views/
│   │   ├── scada/         # 画面列表 / 2D 编辑 / 运行 / 3D / 地图 / 采集器实例
│   │   ├── media/         # 媒体库
│   │   ├── ai/            # AI 问答与分享
│   │   ├── video/ezviz/   # 萤石云视频
│   │   ├── rbac / user / log / login / home / error
│   ├── App.vue            # 根组件（全局弹窗宿主挂载）
│   └── main.ts            # 入口
├── public/
│   ├── platform-config.json   # 运行时可改的后端地址
│   └── locales/               # 运行时语言包
├── types/                 # 全局 .d.ts（含天地图 / ezuikit 声明）
├── build/                 # Vite 构建脚本
├── .env / .env.development / .env.production
├── vite.config.ts / tsconfig.json / package.json
└── Dockerfile
```

## 🚀 快速开始

```bash
# 安装依赖（必须用 pnpm，only-allow 钩子会拦截 npm install）
pnpm install

# 开发（.env.development 的 VITE_PORT=8114）
pnpm dev          # 或 npm run dev

# 类型检查（vue-tsc）
pnpm typecheck

# 生产构建（rimraf dist → vite build → dist/version）
pnpm build

# 预览构建产物
pnpm preview

# 代码检查
pnpm lint
```

> `only-allow pnpm` 只拦 `npm install`，`npm run dev/build/typecheck` 均可直接执行。
> 构建内存不足时脚本已内置 `NODE_OPTIONS=--max-old-space-size=8192`。
> `vite build` 出现 `[INEFFECTIVE_DYNAMIC_IMPORT]` 属于已知可忽略提示。

## 🔌 运行时服务器地址配置

前端连接后端的地址**构建后可改**，统一写在 `public/platform-config.json`：

```json
{
  "BaseServer": "192.168.1.10:8104",
  "UserServer": "192.168.1.10:8105",
  "AiServer": "192.168.1.10:8106"
}
```

| 字段 | 说明 | 缺省行为 |
| --- | --- | --- |
| `BaseServer` | 资源服务（Core：媒体 / 组态 / 地图 / 萤石云） | 留空回退 `VITE_BASE_SERVER`，再回退同源 |
| `UserServer` | 用户服务（认证 / 账号 / RBAC / 日志） | 留空按 Core 同主机 + 8105 推导 |
| `AiServer` | AI 服务（`/ai/*`） | 留空按 Core 同主机 + 8106 推导 |

优先级：`platform-config.json` > 构建期 `VITE_BASE_SERVER` / `VITE_USER_SERVER` / `VITE_AI_SERVER` > 同源回退。修改 JSON 后刷新浏览器即生效，无需重新构建。

`src/api/config.ts` 会按请求路径前缀自动分发：`/auth/*`、`/config/user/*`、`/config/rbac/*`、`/config/log/*` 走 User 服务；`/ai/*` 走 AI 服务；其余走 Core 服务。详见 [api 文档](./src/api/README.md)。

## 🔐 鉴权与权限

- **令牌头**：访问令牌 `F-User-accountToken`，刷新令牌 `F-User-refreshToken`（连字符命名，nginx 无需开启 `underscores_in_headers`）。
- **401 处理**：非登录接口自动单飞刷新并重放一次；刷新失败才登出（`src/api/config.ts`）。
- **菜单权限**：动态路由由用户服务返回的角色 / 权限生成。
- **按钮权限**：`v-perms="'scada:screen:publish'"` 或 `hasPerms()`，权限码来自 `t_permission.topic_key`。
- **常用权限域**：`scada:*`（组态 / 地图 / 采集器）、`config:media:*`（媒体）、`ai:*`（问答 / 图表 / 分享）、`ezviz:*`（视频）、`config:user:*` / `config:rbac:*` / `config:log:*`（系统管理）。

## 🤝 与后端的约定

| 关注点 | 约定 |
| --- | --- |
| 响应信封 | 统一 `{Code,Msg,Data,Timestamp}`；`Code` 2xx 成功，其余由拦截器弹消息并 reject |
| 分页 | `page` / `pageSize` 任一为 0 表示取全量（下拉候选用） |
| 媒体上传 | 预签名 URL 自带凭证，**不能**复用带令牌的 axios 实例，必须用原生 XHR 直传 |
| 组态内容 | 画面 `svg_xml` / `binding_json` 直接存 MySQL，图片以 `/config/media/download?...` 相对地址保存，运行时补 origin |
| 实时值 | 浏览器不经过 Core：用 Core 换发的短令牌，经 `utils/collectorPool.ts` 直连 Collector 的 HTTP / WebSocket |
| 字段校验 | `utils/configFormat.ts` 是采集服务字段正则的前端镜像，两侧必须同步 |
| 主题 | 颜色一律用 CSS 变量（`--el-*` / `--ind-*`），禁止写死色值，否则 5 套皮肤会断 |
| 编辑器分包 | 组态编辑器体量大，只被编辑页懒加载引用，不能提到公共 chunk |

## 📄 许可证

本项目基于 [vue-pure-admin](https://github.com/pure-admin/vue-pure-admin)（MIT）改造，上游版权：© 2020-present, pure-admin。

平台整体（含本前端）采用仓库根目录 [LICENSE](../LICENSE) 中的 **GNU AGPL-3.0** 许可证；第三方依赖许可见 [THIRD_PARTY_LICENSES.md](../THIRD_PARTY_LICENSES.md)。
