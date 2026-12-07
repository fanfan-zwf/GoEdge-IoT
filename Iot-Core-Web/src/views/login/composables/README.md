# login/composables — 登录逻辑

上级：[login](../README.md)

登录页的公共逻辑封装，供 `variants/VariantA.vue` 使用（其他 variants 若恢复也可直接复用）。

## 文件

| 文件 | 导出 | 说明 |
| --- | --- | --- |
| `useLogin.ts` | `useLogin()` | 表单状态 + 登录动作 + 主题/语言/布局 |

## useLogin 返回

| 分类 | 字段 |
| --- | --- |
| 表单 | `ruleForm`（默认 `admin/admin123`）、`ruleFormRef`、`loading`、`disabled`、`onLogin` |
| 主题 | `dataTheme`、`themeMode`、`dataThemeChange` |
| 语言 | `locale`、`currentLangLabel`、`translationLang` |
| 布局 | `title`、`getDropdownItemStyle`、`getDropdownItemClass` |
| i18n | `t` |

## 内部流程

1. `useLayout().initStorage()`：首次进入时按 `platform-config.json` 初始化 `$storage`。
2. `dataThemeChange(themeMode.value)`：保证登录页主题与已保存配置一致（登录页没有切换开关）。
3. `onLogin(formEl)`：`formEl.validate` → `userStore.loginByUsername` → `await initRouter()` → `router.push(getTopMenu(true).path)`；成功后 `message(t("login.pureLoginSuccess"))`。
4. `Enter` 监听：`useEventListener(document, "keydown")`，命中 `Enter/NumpadEnter` 且非 loading/disabled 时走 1s 防抖的 `onLogin`。

## 注意

- `getTopMenu(true)` 取"第一个可见菜单"，不是硬编码 `/home`；改菜单排序会影响登录后的落地页。
- `disabled` 在跳转前就置 true，防止路由切换期间重复提交；`finally` 会复位。
- 默认账号密码写死在 `ruleForm`，仅便于开发；生产部署前应清空或改由环境变量控制。
- `initStorage()` 会写 localStorage，若在 SSR/单元测试中调用需先 mock `useGlobal`。
