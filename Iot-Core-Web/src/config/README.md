# config — 平台运行时配置

上级：[src](../README.md)

负责加载 `public/platform-config.json` 并注入 `app.config.globalProperties.$config`。

**platform-config.json 只保留后端服务地址**（部署期唯一需要改的内容，改完刷新即生效）；标题、主题、布局、地图等界面配置全部内联在 `src/config/index.ts` 的 `DEFAULT_PLATFORM_CONFIG` 中，文件里没写的字段一律使用默认值。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts`（99 行） | `DEFAULT_PLATFORM_CONFIG` / `getPlatformConfig(app)` / `getConfig(key?)` / `setConfig(cfg)` / `responsiveStorageNameSpace()` |

## 关键函数

| 函数 | 说明 |
| --- | --- |
| `getPlatformConfig(app)` | `axios.get(${VITE_PUBLIC_PATH}platform-config.json)`，成功后与默认值合并写入 `$config` 与模块内 `config`；文件缺失时 `throw "请在public文件夹下添加platform-config.json配置文件"` |
| `getConfig(key?)` | 支持 `"MapConfigure.amapKey"` 点路径取值，取不到返回 `null` |
| `setConfig(cfg)` | `Object.assign` 合并，供运行时覆盖 |
| `responsiveStorageNameSpace()` | 返回 `ResponsiveStorageNameSpace`，即 localStorage/sessionStorage 的 key 前缀（默认 `responsive-core-`） |

## platform-config.json 字段（只有两个）

| 字段 | 说明 |
| --- | --- |
| `BaseServer` | 资源服务（Core，媒体/组态）地址，`IP:端口`，默认 8104；留空则同源回退 |
| `UserServer` | 用户服务（认证/用户/RBAC/日志）地址，默认 8105；缺省时按 `BaseServer` 同主机 + 8105 推导 |

`src/api/config.ts` 按请求路径前缀把 baseURL 分发到这两个地址，优先级：`platform-config.json` > 构建期 `VITE_BASE_SERVER` / `VITE_USER_SERVER` > 同源回退（相对路径 `/api/v1.0`）。登录页不再提供手输服务器地址入口。

## 注意

- 该文件在**构建后**仍可修改，是部署期唯一的"环境变量入口"；`VITE_` 开头的变量则必须在构建时确定。
- 修改界面默认值（标题、主题、布局、高德 Key、存储命名空间等）请改 `index.ts` 的 `DEFAULT_PLATFORM_CONFIG`，不要在 platform-config.json 里堆参数，保持部署文件极简（文件里写了也会覆盖默认值，属于兼容行为）。
- `getConfig()` 在应用启动前返回 `DEFAULT_PLATFORM_CONFIG`（不再是空对象），store / 布局等模块的顶层读取也有默认值兜底。
- 新增字段请同时更新 `types/` 下的 `PlatformConfigs` 声明，否则 TS 取不到类型。
