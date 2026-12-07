# plugins — 第三方库装配

上级：[src](../README.md)

把 Element Plus、ECharts、vue-i18n、vxe-table 的全局初始化集中到此目录，`main.ts` 只负责调用 `setupXxx(app)`。所有 `app.use()` 与按需注册都在这里，业务代码不直接配置库。

## 文件

| 文件 | 说明 |
| --- | --- |
| `elementPlus.ts` | **全量注册** Element Plus 组件（含 `ElConfigProvider`、全部表单/表格/反馈组件），并 `app.use(ElementPlus)`；体积换省心，新增组件无需再改 |
| `echarts.ts` | 按需 `echarts.use([...])`：Pie/Bar/Line 三类图表 + Canvas/SVG 渲染器 + Grid/Title/Polar/Legend/Graphic/Toolbox/Tooltip/DataZoom/VisualMap 组件 |
| `i18n.ts` | vue-i18n 实例与 `transformI18n` / `$t` / `loadLocale` / `setupI18n`，翻译文件**运行时 fetch** `public/locales/{locale}.json` |
| `vxeTable.ts` | 引入 `vxe-table/lib/style.css`，注册 `VxeTable` 与 `Custom` 模块，供 [ReVxeTableBar](../components/ReVxeTableBar/README.md) 使用 |

## i18n 关键行为

| 项 | 说明 |
| --- | --- |
| 语言文件位置 | `public/locales/zh.json`、`en.json`（`VITE_PUBLIC_PATH` 前缀） |
| 初始化 | `setupI18n(app)` 并行加载当前语言与 `en` 兜底 |
| 默认语言 | `responsiveStorageNameSpace() + "locale"` 中已存的值，否则 `zh` |
| `transformI18n(v)` | 对象取当前 locale 字段；含 `.` 的字符串尝试翻译，失败原样返回 |
| Element Plus 语言 | `loadLocale` 里把 `elementLocales[locale]` 合并进消息包 |
| `$t` | 仅用于 i18n Ally 插件的提示，运行时不做翻译 |

## 注意

- **菜单标题必须是 `$t("menus.xxx")` 或 `{zh,en}` 对象**，否则 `transformI18n` 无法翻译。
- 新增 ECharts 图表类型/组件需在 `echarts.ts` 的 `use([...])` 里补，否则运行时提示"Component xxx is used but not imported"。
- `elementPlus.ts` 已全量注册，模板里可直接用 `<el-*>`；按需裁剪需同步检查全局使用点。
- `vxe-table` 只注册了 `Custom`，未启用 Filter/Edit/Export 等模块，需要时在 `vxeTable.ts` 打开。
