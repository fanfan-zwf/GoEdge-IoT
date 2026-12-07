# ReFlowChart/src/assets — 流程图静态资源

上级：[ReFlowChart/src](../README.md)

存放流程图相关组件使用的静态资源。目前只有一套 iconfont。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [iconfont](./iconfont/README.md) | 控制面板/节点面板的图标字体 |

## 约定

- 新增图片类资源直接放本目录，`.svg` 建议用 `?component` 导入；
- 字体类资源放 `iconfont/` 并在 `iconfont.css` 中声明 `@font-face`；
- 不要在组件里写死绝对路径，统一用 `@/components/ReFlowChart/src/assets/...` 或相对路径。
