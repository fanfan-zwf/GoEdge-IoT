# Iot-Core-Web 前端源码（src）

上级：[Iot-Core-Web 项目根目录](../README.md) ｜ 配套后端：[Iot-Core-Service](../../Iot-Core-Service/README.md)

基于 vue-pure-admin 脚手架（Vue 3 + TypeScript + Vite + Element Plus + Pinia + vue-i18n）的物联网平台核心管理前端。负责登录、用户、RBAC 权限、操作日志之外的可视化部分：**媒体管理**、**组态管理**（工程 / 画面 / 可视化编辑 / 运行时预览）、**采集服务实例管理**。开发端口 8114，Hash 路由。

## 目录导航

| 目录 | 职责 | 文档 |
| --- | --- | --- |
| `api/` | 全局 HTTP 单例、拦截器、各业务 API 分组与类型 | [api](./api/README.md) |
| `assets/` | 图片、字体图标、状态图、SVG 图标 | [assets](./assets/README.md) |
| `components/` | 全局 `Re*` 通用组件（含业务组件 RePointSelector） | [components](./components/README.md) |
| `config/` | `platform-config.json` 加载与全局配置读取 | [config](./config/README.md) |
| `directives/` | 全局自定义指令（权限、复制、防抖、水波纹等） | [directives](./directives/README.md) |
| `layout/` | 整体布局、侧边栏 / 顶栏 / 标签页 / 设置抽屉 | [layout](./layout/README.md) |
| `plugins/` | Element Plus、i18n、ECharts、VxeTable 插件装配 | [plugins](./plugins/README.md) |
| `router/` | 静态路由与路由守卫 | [router](./router/README.md) |
| `store/` | Pinia 全局状态（用户 / 权限 / 标签页 / 主题） | [store](./store/README.md) |
| `style/` | 全局样式、主题、5 套工业皮肤 | [style](./style/README.md) |
| `utils/` | 工具函数（令牌、消息、采集器连接池、服务器地址…） | [utils](./utils/README.md) |
| `views/` | 业务页面 | [views](./views/README.md) |

## 根文件

| 文件 | 说明 |
| --- | --- |
| `main.ts` | 应用入口：加载 `platform-config.json` → 注册 store / i18n / router → 装指令、全局组件、Element Plus、ECharts，最后挂载 |
| `App.vue` | 根组件（`el-config-provider` + 路由出口） |

## 启动与构建

```bash
npm install          # 或 pnpm install
npm run dev          # 开发服：:8114（.env.development 的 VITE_PORT）
npm run build        # 生产构建（先 vue-tsc 类型检查）
```

## 约定

1. **HTTP 只用一个实例**：全部请求走 `api/config.ts` 的 `http`，不要在业务里新建 axios。
2. **路由懒加载**：组态编辑器体量大，只有 `/scada/edit` 引用，不能提到公共 chunk。
3. **权限双轨**：路由 `meta.roles` 控菜单可见性；按钮用 `v-perms="'config:xxx'"` 对应后端 `topic_key` 权限码。
4. **主题变量**：颜色一律用 CSS 变量（`--el-*` / 工业皮肤变量），禁止写死色值，否则 5 套皮肤会断。
