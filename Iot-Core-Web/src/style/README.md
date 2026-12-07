# style — 全局样式

上级：[src](../README.md)

SCSS/CSS 样式入口与主题体系。`index.scss` 是唯一被 `main.ts` 引入的总入口，其余文件通过 `@use` 串起来；工业皮肤通过 `<html data-theme="...">` 切换，不依赖构建。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.scss` | 总入口：`@use theme/transition/element-plus/sidebar/dark/industrial-skins`，并定义 `--pure-*` 全局变量、灰色/色弱模式、`pure-scale-bounce` 动画 |
| `theme.scss` | 亮色主题 CSS 变量（`--el-*`、`--pure-*` 基础色） |
| `dark.scss` | `.dark` 下的暗色变量覆盖 |
| `element-plus.scss` | Element Plus 组件样式微调（弹框、表格、菜单等） |
| `sidebar.scss` | 侧边栏/菜单布局、折叠动画、子菜单弹层样式 |
| `industrial-skins.scss` | **工业皮肤**：`industrialConsole`（深蓝黑+霓虹青，强制 dark）、`industrialBlueprint`（象牙白+工程蓝，强制 light）、`industrialPanel`（深灰金属+安全橙，强制 dark），全部 `--ind-*` 令牌；最后 `@use` 以覆盖前面同名变量 |
| `transition.scss` | 路由/折叠/淡入淡出过渡类 |
| `tailwind.css` | Tailwind v4 入口：`@layer`、`@custom-variant dark`、把 `--el-*` 映射为 `--color-*` 工具类 |
| `login.css` | 登录页专用（波浪背景 `.wave`、两栏 `.login-container`），只在登录页引入 |
| `reset.scss` | 浏览器默认样式重置（被 `element-plus.scss` 或入口间接引用） |

## 皮肤机制

- 皮肤由 `layout/hooks/useIndustrialSkin.ts` 写入 `<html data-theme="...">`，值取自 `settings` store / `platform-config.json`。
- `light` / `dark` 走 Element Plus 的 `.dark` 类；三套工业皮肤是**独立令牌体系**（`--ind-bg/--ind-fg/--ind-accent/...`），组件层用 `var(--ind-*)` 消费。
- 因为 `industrial-skins.scss` 最后引入，同名的 `--el-*` 变量会被其覆盖，新增皮肤请追加在文件末尾。

## 注意

- 新样式优先用 Tailwind 工具类；全局变量改动请改 `theme.scss`/`dark.scss`，不要散落在组件里。
- 只有 `index.scss` 在 `main.ts` 引入，其他文件不要重复 import，否则变量顺序会乱。
- `login.css` 是纯 CSS（非 scss），只给登录页用，避免进入主包。
