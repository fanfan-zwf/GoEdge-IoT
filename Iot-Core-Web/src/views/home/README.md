# home — 首页

上级：[views](../README.md)

路由 `/home`（`router/modules/home.ts`，`name: "HomePage"`，`meta.fixedTag: true` 固定标签）。无后端依赖，纯展示页。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 两张卡片：欢迎卡（`Monitor` 图标 + `home.welcome/subtitle/description` i18n 文案）与主题皮肤展示卡（5 个色块） |

## 内容

| 区块 | 数据来源 |
| --- | --- |
| 欢迎卡 | `useI18n()` 的 `home.*` 文案；图标/背景使用 `--ind-*` 工业皮肤变量，未定义时回退 Element Plus 变量 |
| 皮肤预览 | 本地 `computed` 数组：`industrialConsole`、`industrialBlueprint`、`industrialPanel`、`light`、`dark`，每项含渐变 `preview` 与 `label`；**仅展示，不具切换能力**，实际切换在右侧设置抽屉（[`lay-setting`](../../layout/components/lay-setting/README.md)） |

## 注意

- 页面标题写死"5"，新增/删除皮肤时要同步数组与文案。
- 色块使用内联 `linear-gradient`，与 `industrial-skins.scss` 的真实配色是两套值，改主题色时两处都要改。
- `--ind-*` 变量只在工业皮肤下存在，`light/dark` 主题走回退值，因此首页在经典主题下也能正常显示。
- 首页是固定标签（`fixedTag`），"关闭全部"时不会被关掉。
