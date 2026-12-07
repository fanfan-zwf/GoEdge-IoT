# ReFlowChart/src/assets/iconfont — 流程图图标字体

上级：[ReFlowChart/src/assets](../README.md) ｜ 组件根：[ReFlowChart](../../README.md)

为 LogicFlow 控制面板与节点面板提供图标字体（如 `icon-zoom-out-hs`、`icon-enlarge-hs`、`icon-full-screen-hs`、`icon-previous-hs`、`icon-next-step-hs`）。`Control.vue`/`NodePanel.vue` 通过 `<i class="iconfont icon-xxx">` 使用。

## 文件

| 文件 | 说明 |
| --- | --- |
| `iconfont.css` | `@font-face` 声明 + `.icon-*` 类名映射 |
| `iconfont.js` | iconfont symbol 模式脚本（可选使用） |
| `iconfont.json` | 图标元数据（名称、unicode） |
| `iconfont.svg` | SVG 字体源文件 |
| `iconfont.ttf` / `.woff` / `.woff2` / `.eot` | 各浏览器字体格式 |

## 注意

- 使用前必须在入口或组件内 `import "./assets/iconfont/iconfont.css"`，否则图标显示为方块。
- 与 `src/assets/iconfont`（全局图标库）是两套字体，类名前缀/内容不同，不要混用。
- 更新图标请从 iconfont.cn 项目重新下载整套覆盖，`.css` 与字体文件必须同批次，否则 unicode 映射会错位。
