# login/utils — 登录页工具

上级：[login](../README.md)

登录页的校验规则、验证码倒计时、动效封装、静态资源与遗留枚举。

## 文件

| 文件 | 导出 | 说明 |
| --- | --- | --- |
| `rule.ts` | `REGEXP_SIX`、`REGEXP_PWD`、`loginRules`、`phoneRules`、`updateRules` | 校验：6 位数字验证码；密码 8–18 位且为数字/字母/符号任意两种组合（不含中文）；`loginRules` 只校验密码（账号密码登录已移除图形验证码）；`phoneRules`/`updateRules` 供未启用的手机登录/注册/找回密码使用 |
| `verifyCode.ts` | `useVerifyCode()` | 验证码倒计时：`start(formEl, props, time=60)` 先 `validateField`，通过后每秒递减，`end()` 立即复位；返回 `isDisabled/timer/text` |
| `motion.ts` | `default` 组件 `Motion` | 封装 `v-motion`：`initial {opacity:0,y:100}` → `enter {opacity:1,y:0, transition:{delay}}`，`delay` prop 默认 50ms |
| `static.ts` | `bg`、`avatar`、`illustration` | 登录素材：`assets/login/bg.png`、`avatar.svg?component`、`illustration.svg?component`（当前 VariantA 未使用） |
| `enums.ts` | `operates`、`thirdParty` | 脚手架遗留：手机/扫码/注册标签，微信/支付宝/QQ/微博第三方登录项；**当前无引用** |

## 注意

- `loginRules` 只对 `password` 生效，用户名的非空校验直接写在 `VariantA.vue` 的模板 `rules` 里；改规则时两处都要看。
- `REGEXP_PWD` 明确排除中文与纯数字/纯字母/纯符号，前后端必须一致，否则会出现"前端过、后端拒"。
- `verifyCode` 的 `timer` 是模块级 `ref`，**多个登录组件同时存在会共享倒计时**；现在只有一个页面使用，暂无影响。
- `static.ts` 引入的是 `?component` SVG，只能当组件用，不能当图片 URL。
- 启用 `enums.ts` 前先确认 `login.purePhoneLogin` 等 i18n key 仍在 `public/locales/*.json` 中。
