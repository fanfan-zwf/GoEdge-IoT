# layout/hooks — 布局组合式函数

上级：[layout](../README.md)

布局层的逻辑抽取：导航栏/侧边栏/标签页/设置面板都从这里取状态与动作，避免把 store、router、i18n 逻辑重复写进组件。

## 文件

| 文件 | 导出 | 职责 |
| --- | --- | --- |
| `useBoolean.ts` | `useBoolean(initValue?)` | 极简开关：`bool`、`setBool`、`setTrue`、`setFalse`、`toggle`（`lay-search` 用它控制弹窗） |
| `useDataThemeChange.ts` | `useDataThemeChange()` | 主题/皮肤核心：`themeColors`（3 套工业皮肤 + 亮色/暗色）、`setLayoutThemeColor()`（写 `<html data-theme>` 与 storage，工业皮肤按 `forceDark` 同步暗色）、`dataThemeChange()`（明暗切换）、`setEpThemeColor()`（写 `--el-color-primary` 及 1–9 级色阶）、`onReset()`（清 token/缓存 → `/login` → `resetRouter()`） |
| `useIndustrialSkin.ts` | `useIndustrialSkin()`、`INDUSTRIAL_SKINS`、`IndustrialSkinId` | 工业皮肤元数据与切换：`skin`（非工业主题归为 `classic`）、`isIndustrial`、`current`、`setSkin()`；三套皮肤 `industrialConsole`（深蓝黑+霓虹青，强制暗色）、`industrialBlueprint`（象牙白+工程蓝，强制亮色）、`industrialPanel`（深灰金属+安全橙，强制暗色） |
| `useLayout.ts` | `useLayout()` | 布局初始化：`initStorage()` 在 `$storage` 缺失时用 `platform-config.json` 的 `Layout/Theme/DarkMode/SidebarStatus/EpThemeColor/ThemeMode/Grey/Weak/HideTabs/HideFooter/ShowLogo/Watermark/TagsStyle/MultiTagsCache/Stretch` 写默认值；返回 `layout`、`layoutTheme`（整个 `$storage.layout`） |
| `useMultiFrame.ts` | `useMultiFrame()` | 模块级 `Map<fullPath, Component>`：`setMap/getMap/delMap`，为 `lay-frame` 提供 iframe 页面缓存，标签页关闭时删条目 |
| `useNav.ts` | `useNav()` | 导航栏/侧边栏公共能力：`title`、`username`/`userAvatar`（空则回退 `assets/user.jpg`）、`device`、`layout`、`isCollapse`、`toggleSideBar`、`menuSelect`、`logout`、`onPanel`（`emitter.emit("openPanel")`）、`getLogo()`（运行时拼 `BASE_URL + logo.svg`，**不可用 `new URL(..., import.meta.url)`**，Vite 会内联导致换 logo 不生效）、全屏三件套、`changeTitle` 等 |
| `useTag.ts` | `useTags()` | 标签页逻辑：`multiTags`、`tagsStyle`、`showTags`、右键菜单定位（`buttonTop/buttonLeft/visible/currentSelect`）、`getTabStyle`、`linkIsActive`/`iconIsActive`、`onContentFullScreen`、鼠标进出动画等，供 `lay-tag` 与 `lay-content` 共用 |
| `useTranslationLang.ts` | `useTranslationLang(ref?)`、`languageOptions` | 语言切换：`zh/en/fr/ru/es/ar` 六种语言，`translationLang()` 先 `await loadLocale()`（运行时 fetch `/locales/{lang}.json`）再写 `$storage.locale` 并切 `locale.value`；切换后刷新 `document.title` 与菜单宽度 |

## 使用

```ts
import { useNav } from "@/layout/hooks/useNav";
import { useTags } from "@/layout/hooks/useTag";

const { toggleSideBar, username, getLogo } = useNav();
const { multiTags, tagsStyle } = useTags();
```

## 注意

- `useDataThemeChange()` 与 `useIndustrialSkin()` 内部会读写同一份 `$storage.layout`，**不要**在组件里直接改 `localStorage`，否则主题状态会互相覆盖。
- `useLayout().initStorage()` 只在首次（`$storage` 为空）写默认值；清缓存后回登录页也依赖 `onReset()` 重新按 `platform-config.json` 落默认值。
- `useMultiFrame` 的 `MAP` 是模块级单例，跨标签页共享；手动 `setMap` 后必须保证对应标签关闭时会 `delMap`（`lay-frame` 已监听 `multiTags` 做清理）。
- 六个语言的翻译文件位于 `public/locales/`，新增语言要同时补 `languageOptions` 与 json 文件，否则 `loadLocale` 404。
