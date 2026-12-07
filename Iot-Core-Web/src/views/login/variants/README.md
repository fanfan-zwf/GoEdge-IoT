# login/variants — 登录页视觉方案

上级：[login](../README.md)

登录页的"皮肤变体"目录。`login/index.vue` 用 `defineAsyncComponent` 异步加载 `VariantA.vue` 作为唯一渲染的登录方案，便于日后增加 B/C 变体而不改动入口。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [svg](./svg/README.md) | 变体专用 SVG 装饰图 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `VariantA.vue` | 当前唯一启用的登录界面（640 行）：Deep Console 深色工业风，`defineOptions({ name: "LoginVariantA" })` |
| `svg/plc-silhouette.svg` | 页面右侧/背景的 PLC 剪影装饰图，以 `?component` 方式引入 |

## VariantA 结构

| 区块 | 实现 |
| --- | --- |
| 标题 | `TypeIt`（`components/ReTypeit`）打字机效果，`speed: 100`、无光标 |
| 语言切换 | `languageOptions`（来自 `layout/hooks/useTranslationLang`）+ 折叠下拉 |
| 主表单 | 用户名 / 密码，规则来自 `../utils/rule` 的 `loginRules`；提交走 `../composables/useLogin` 的 `onLogin` |
| 页脚 | `va-footer` 版权/版本信息区 |

## 注意

- 后端服务地址统一在 `public/platform-config.json` 配置（`BaseServer` / `UserServer`），登录页不再提供手输地址入口。

- 新增变体时在 `login/index.vue` 的异步分发处切换，并保持 `defineOptions` name 唯一。
- i18n key（`login.*`）由运行时 `public/locales/*.json` 提供，新增文案要同步 6 个语言文件。
