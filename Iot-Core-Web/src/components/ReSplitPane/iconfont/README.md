# ReSplitPane/iconfont — 分栏手柄图标

上级：[ReSplitPane](../README.md)

为分割条（resizer）提供拖拽手柄图标字体，显示为分割线中间的小圆点/箭头。

## 文件

| 文件 | 说明 |
| --- | --- |
| `iconfont.css` | `@font-face` 与 `.icon-*` 类名定义 |
| `iconfont.js` | symbol 模式脚本（可选） |
| `iconfont.json` | 图标元数据 |
| `iconfont.svg` | SVG 字体源 |
| `iconfont.ttf` / `.woff` / `.woff2` / `.eot` | 字体文件 |

## 注意

- 由 `resizer.css` 通过 `font-family: "iconfont"` 引用，业务侧无需单独引入。
- 与 `src/assets/iconfont`、`ReFlowChart/src/assets/iconfont` 是三套独立字体，不要互相替换文件。
- 更换图标需整套覆盖（css + 字体同批次），否则 unicode 会错位。
