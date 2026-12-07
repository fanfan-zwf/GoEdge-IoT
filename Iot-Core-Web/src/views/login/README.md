# login — 登录页

上级：[views](../README.md)

路由 `/login`（`name: "Login"`，`showLink: false`，在 `remaining.ts` 中常驻）。当前只保留一套定稿视觉 **VariantA（Deep Console：深蓝黑 + 霓虹青 + 工程网格 + PLC 剪影）**，A/B/C 预览切换与 `?v=` 参数已移除。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 分发页：`defineAsyncComponent(() => import("./variants/VariantA.vue"))`，外面套 `.login-dispatch` 占满全屏 |
| `README.md` | 本文件 |
| [components/](./components/README.md) | 手机登录 / 扫码 / 注册 / 找回密码四个脚手架组件，**当前无引用** |
| [composables/](./composables/README.md) | `useLogin()`：表单、登录动作、主题、语言、布局 hooks |
| [utils/](./utils/README.md) | 校验规则、验证码倒计时、动效指令封装、静态资源、遗留枚举 |
| [variants/](./variants/README.md) | 现役视觉 `VariantA.vue` 与其 PLC 剪影资源 |

## 登录流程

```
VariantA 表单（默认 admin / admin123）
    → useLogin().onLogin() → userStore.loginByUsername()
    → await initRouter()                 // 动态路由注入
    → disabled = true
    → router.push(getTopMenu(true).path) // 首个可见菜单（通常是 /home）
```

- `Enter` 由 `useEventListener(document, "keydown")` 触发，**1s 防抖**（`debounce(..., 1000, true)`），避免误触重复登录。
- 登录失败由 `message(err.message)` 提示，`loading/disabled` 在 `finally` 复位。
- `initRouter()` 失败会走路由守卫的"分包失效"提示，登录页不额外处理。

## 服务器地址

后端服务地址统一在 `public/platform-config.json` 配置（`BaseServer` 资源服务 / `UserServer` 用户服务），登录页不再提供手输入口；改完刷新页面即生效。

## 注意

- 页面没有主题切换按钮（浅/深色开关已移除），主题由登录前的 localStorage 决定，`useLogin` 内部仍会 `dataThemeChange(themeMode)` 保证一致。
- 语言下拉支持 6 种语言，切换走 `translationLang()`（运行时 fetch `public/locales/*.json`）。
- 默认账号密码只用于开发便利，**生产必须改掉**（`useLogin.ts` 的 `ruleForm`）。
- 登录页不属于布局（无侧边栏/标签页），`Layout` 不会被加载。
