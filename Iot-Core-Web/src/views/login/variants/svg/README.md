# login/variants/svg — 登录变体装饰图

上级：[variants](../README.md)

存放登录界面变体专用的 SVG 装饰资源，仅在对应 `Variant*.vue` 内以 `?component` 方式导入。

## 文件

| 文件 | 说明 |
| --- | --- |
| `plc-silhouette.svg` | PLC 轮廓剪影，`VariantA.vue` 引入为 `PlcSilhouette` 组件，用于深色工业风背景 |

## 注意

- 通过 `import PlcSilhouette from "./svg/plc-silhouette.svg?component"` 使用，是组件而非图片 URL，不能拼到 `<img src>` 里。
- SVG 内部若含 `id`（渐变、mask 等），同页面多次渲染需保证 id 唯一，否则会互相覆盖。
- 本目录资源只服务登录页；通用图标请放 `src/assets/svg`。
