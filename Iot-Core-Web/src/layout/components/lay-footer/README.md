# lay-footer — 页脚

上级：[components](../README.md)

极简页脚：版权年份 + 项目名链接，链接指向 `https://github.com/fanfan-zwf/GoEdge-IoT`。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 单文件组件，无 props、无事件、无状态 |

## 使用

由 [`lay-content`](../lay-content/README.md) 在两处渲染，且都受 `$storage.configure.hideFooter` 控制（默认 `true`，即隐藏）：

- `fixedHeader = true`：放在 `el-scrollbar` 内容末尾；
- `fixedHeader = false`：放在 `section` 末尾，整页滚动时跟随内容。

## 注意

- 字号 14px、居中、底部 8px 内边距已在 scoped 样式内固定；颜色走 `dark:` 变体，不要在此写死背景色。
- 修改仓库地址只需改 `REPO_URL` 常量。
- 若某页面需要"全屏无页脚"，不要改本组件，改 `settings` 面板里的"隐藏页脚"开关（写入 `configure.hideFooter`）。
