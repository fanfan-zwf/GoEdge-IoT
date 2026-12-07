# src/assets/login — 登录页视觉资源

上级：[assets](../README.md)

登录页（`views/login/index.vue` 及其 variants）使用的背景与插画。当前登录页默认走 `variants/VariantA.vue`，会引用这里的素材。

## 文件

| 文件 | 说明 |
| --- | --- |
| `bg.png` | 登录页整屏背景图 |
| `illustration.svg` | 左侧/右侧装饰插画（工业设备线稿风格） |
| `avatar.svg` | 默认用户头像（无头像时占位） |

## 使用

```vue
<img src="@/assets/login/bg.png" class="login-bg" />
<img src="@/assets/login/avatar.svg" class="avatar" />
```

## 注意

- 背景图较大会直接进入构建产物，替换时注意压缩（建议 WebP/压缩 PNG，控制在 300KB 内）。
- 登录页配色需与 `style/industrial-skins.scss` 的工业皮肤协调，换图后请在深色 / 浅色两套主题下各看一遍。
