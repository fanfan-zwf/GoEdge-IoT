# lay-tag — 多标签页

上级：[components](../README.md)

布局顶部的多标签页（页签）栏：页面访问即生成标签、支持滚动/拖拽横向滚动、右键菜单批量关闭、内容区全屏，并提供三种视觉风格。逻辑在 [`layout/hooks/useTag.ts`](../../hooks/useTag.ts) 的 `useTags()`，本目录负责渲染与交互。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 标签栏主体：横向滚动（`translateX` + 左右箭头）、`el-tag`/自定义标签、右键菜单（`el-dropdown` 定位到 `buttonTop/buttonLeft`）、`emitter` 监听 `tagOnClick`/`tagOnClose` 等 |
| `index.scss` | 三种风格的样式：`smart`（圆角药丸）、`card`（卡片）、`chrome`（谷歌浏览器凸起页签，依赖 `TagChrome` 的 SVG 背景）；含 `card-in/card-out`、`schedule-in/out` 等进出动画类 |
| `components/TagChrome.vue` | 纯展示 SVG：用 `symbol` + `clipPath` 拼出 Chrome 页签左右两侧的弧形背景，填充 `currentColor`，由 `index.scss` 着色 |

## 右键菜单（`tagsViews` 索引）

| key | 菜单项 | 说明 |
| --- | --- | --- |
| 0 | 刷新 | 走 `redirect` 路由重新挂载当前页（`onFresh()`） |
| 1 | 关闭当前 | 只剩一个标签时禁用 |
| 2 | 关闭左侧 | 当前标签是第一个/左侧是固定标签时隐藏或禁用 |
| 3 | 关闭右侧 | 当前是最后一个时隐藏 |
| 4 | 关闭其他 | 标签数 ≤2 时禁用 |
| 5 | 关闭全部 | 保留 `meta.fixedTag` 的固定标签，跳回首页 |
| 6 | 内容全屏 | 切换 `settings.hiddenSideBar`（隐藏侧边栏与标题栏），图标/文案随之切换 |

## 标签页数据

- 数据源：`useMultiTagsStoreHook().multiTags`（持久化 key 受 `configure.multiTagsCache` 控制）。
- 激活判断：`linkIsActive` / `iconIsActive`；同 `name` 不同 `params` 视为不同标签（`showLink: false` 时按 `path + query + params` 匹配）。
- 固定标签：`meta.fixedTag === true` 的标签不可关闭，关闭全部时保留。
- 关闭标签时同步 `permission.cachePageList`（`handleAliveRoute`），避免 `keep-alive` 缓存泄漏。

## 注意

- 新增业务页面若需要"点菜单总是新标签"，路由 `meta` 不要设置 `fixedTag`，且 `name` 必须唯一；同 `name` 会被复用到已有标签。
- 动态参数路由（如 `/xxx/:id`）必须把 `params` 值转成**字符串**再 `handleTags("push")`，数字与字符串在 `isEqual` 下不相等，会重复开标签。
- 右键菜单的显示/禁用由 `showMenuModel()` 计算，`fixedTag` 会让"关闭左侧"等项隐藏；改规则时只改这个函数，不要散落在模板里。
- `tagsStyle` 存在 `configure.tagsStyle`，默认 `chrome`；`lay-content` 的顶部留白按 85px（chrome）/81px（其他）计算，改高度要同步。
- 标签栏只在 `configure.hideTabs === false` 时显示；隐藏后内容区留白降为 48px。
