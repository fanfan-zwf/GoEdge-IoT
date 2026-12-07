# lay-setting — 设置面板内容

上级：[components](../README.md)

右侧设置抽屉里的全部选项。外层是 [`lay-panel`](../lay-panel/README.md)（负责滑出、遮罩、清缓存按钮），本组件只写设置项与写入逻辑。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 无 props；通过 `useDataThemeChange` / `useIndustrialSkin` / `useAppStoreHook` / `useSettingStoreHook` 读写配置 |

## 设置项

| 分组 | 项 | 落点 |
| --- | --- | --- |
| 皮肤 | 3 套工业皮肤（Deep Console / Blueprint / HMI Panel）+ 经典亮色 / 暗色 | `$storage.layout.theme`、`<html data-theme>`、`darkMode/themeMode` |
| 菜单布局 | `vertical` / `horizontal` / `mix`（移动端只留 `vertical`） | `$storage.layout.layout` + `<body layout>` |
| 内容宽度 | `stretch` 开关；开启后可输入 1280–1600px（仅视口宽 > 1280 时显示） | `$storage.configure.stretch` |
| 标签页风格 | `smart` / `card` / `chrome`（`ReSegmented`） | `$storage.configure.tagsStyle` |
| 水印 | 开关 + 文案 | `$storage.configure.watermark` / `watermarkText` |
| 界面显示 | 隐藏标签页、隐藏页脚、多标签缓存、Logo 显隐、灰色模式、色弱模式 | `$storage.configure.hideTabs / hideFooter / multiTagsCache / showLogo / grey / weak` |
| 重置 | 由 `LayPanel` 底部的"清空缓存"触发 `onReset()` | 清 localStorage + 回登录页 |

## 交互细节

- 皮肤切换：工业皮肤会按元数据里的 `forceDark` 强制同步暗色（`dataThemeChange("dark"|"light")`），经典亮/暗只动 `darkMode`，不强制切主题。
- 布局切换同时写 `<body layout="...">`，`sidebar.scss` 依赖该属性选择器；窄屏（≤760）会被 `layout/index.vue` 的 resize 逻辑强制改回 `vertical`。
- `stretch` 为数字时表示固定像素宽度，为 `true` 时是 1440px，为 `false` 时 100%。
- 标签页风格切换后需要刷新/重新进入页面才能完全生效（`index.scss` 中的样式块按 class 切换）。

## 注意

- 所有开关最终都写进 `responsive-core-configure` / `responsive-core-layout`，**不要**在別处直接改这两个 key。
- 移动端隐藏了 `horizontal` / `mix` 选项，但 storage 里可能仍保留旧值；`layout/index.vue` 会自动纠正。
- 新增设置项请沿用 `settings` 响应式对象 + `changeSetting`（`useSettingStoreHook`）的模式，便于 `lay-panel` 的重置逻辑统一处理。
