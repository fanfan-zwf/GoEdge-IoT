# login/components — 登录方式组件（未启用）

上级：[login](../README.md)

vue-pure-admin 脚手架自带的四种登录方式组件。**当前登录页只渲染 `variants/VariantA.vue`，这四个组件没有任何引用**，保留作为后续接手机号/扫码/注册/找回密码的起点。

## 文件

| 文件 | 说明 |
| --- | --- |
| `LoginPhone.vue` | 手机号 + 6 位验证码登录：`phoneRules` 校验、`useVerifyCode().start(ruleFormRef, "phone")` 60s 倒计时、`userStore.loginByPhone` |
| `LoginQrCode.vue` | 扫码登录：`ReQrcode` 渲染 `login.pureTest` 文本，无真实轮询逻辑 |
| `LoginRegist.vue` | 注册：用户名/手机号/验证码/密码 + 协议勾选，`updateRules` 校验，`userStore.register` |
| `LoginUpdate.vue` | 找回/修改密码：手机号 + 验证码 + 新密码，`updateRules` 校验 |

## 共同依赖

- 动效：`../utils/motion`（`v-motion` 封装，`delay` prop）
- 表单规则：`../utils/rule`（`phoneRules` / `updateRules`）
- 验证码：`../utils/verifyCode`
- 图标：`useRenderIcon` + `~icons/*`
- store：`useUserStoreHook()`（`loginByPhone` / `register` / `updatePassword` 等 action 需与 [`store/modules/user.ts`](../../../store/modules/user.ts) 对齐）

## 注意

- 这些组件调用的 store action 若在 Core 版本被裁剪，直接引入会运行时报错；启用前先确认 `user.ts` 是否仍有对应方法。
- 登录后端只提供账号密码（`/login`），手机号/扫码/注册需要后端补接口。
- 复用时保持 `Motion` 包裹顺序，否则入场动画会叠加错位。
