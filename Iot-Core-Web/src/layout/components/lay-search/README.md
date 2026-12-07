# lay-search — 菜单全局搜索（示例组件）

上级：[components](../README.md)

"搜索菜单"入口 + 弹窗：支持拼音匹配、键盘上下选择/回车跳转、搜索历史与收藏（localStorage）。**当前未被布局引用**（`lay-navbar` 里没有挂载），属于脚手架保留能力。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 入口图标（`ri/search-line`）+ `useBoolean` 控制显隐，渲染 `<SearchModal v-model:value="show" />` |
| `types.ts` | `optionsItem`（`path`/`type: "history" \| "collect"`/`meta`）、`dragItem`、`Props(value, options)` |
| `components/SearchModal.vue` | 搜索主体，见下 |

## SearchModal 行为

| 项 | 说明 |
| --- | --- |
| 数据源 | `permission.wholeMenus` 深拷贝，递归拍平成可搜索项 |
| 匹配 | `pinyin-pro` 的 `match()`，支持全拼/首字母；输入防抖 300ms |
| 历史 | localStorage key `menu-search-history`，数量上限 `$config.MenuSearchHistory` |
| 收藏 | localStorage key `menu-search-collect` |
| 键盘 | `onKeyStroke`：`↑/↓` 移动、`Enter` 跳转、`Esc` 关闭；`SearchFooter` 展示快捷键提示 |
| 跳转 | `router.push(path)` 后关闭弹窗 |

## 子目录

| 目录 | 说明 |
| --- | --- |
| [`components/`](./components/README.md) | 弹窗拆分的 5 个组件（结果、历史、历史项、底部提示、弹窗本体） |

## 注意

- `MenuSearchHistory` 在 `platform-config.json` 中配置，缺失时取默认值，改小后旧历史不会自动截断，下次搜索才会清理。
- 历史/收藏 key 不带语言后缀，切换语言后标题会变但 key 仍是 path，属于预期行为。
- 拼音匹配依赖 `pinyin-pro`，新增生僻字菜单标题时若搜不到，先确认该库版本。
- 若要启用：在 `lay-navbar` 的 `vertical-header-right` 中引入本组件即可，无其他副作用。
