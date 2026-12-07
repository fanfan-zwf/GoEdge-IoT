# scada/view — 运行页

上级：[scada](../README.md) ｜ 实现手册：[GUIDE.md](../GUIDE.md) ｜ 引擎细节：
[runtime/README.md](../runtime/README.md) ｜ 路由：`/scada/view?code=...`（名称 `ScadaView`）

弹窗预览已废弃：预览走框架标签栏（保留侧边栏与标签栏）。两条路由都配了
`showLink:false`，**都不进菜单**（侧边栏只留「画面管理」「采集器实例」）：
`/scada/preview/:code` 给列表/编辑器的「预览」用，`/scada/view` 留给直接访问
URL 的正式运行。入口集中在 `utils/open-tab.ts`：

- `openScenePreview()`：以 `name`+`params` 手动 `handleTags("push")` 再跳转
  （页面内 `router.push` 不会自动建标签）。**不同画面各开一个预览标签**，
  按 params 去重，同一画面不重复建；标签标题「{画面名}-预览」。
- `setSceneTabTitle()`：只按 `path` 改 `multiTags` 里那一条，不动 `route.meta`。
  刷新后标签是按路由 meta 重建的（标题只剩“查看组态”），本组件
  `watch(meta.name)` 拿到画面名后把标题补回「{画面名}-预览」。

预览模式下：跳过 `loadOptions()`，顶部下拉换成「预览」标签 + 画面名；
画面编码从 `route.params.code` 读（预览路由带参）；单画面自动选中逻辑不生效。
`/scada/view` 与 `/scada/preview/:code` 共用本组件，两路由互切时实例会复用，
靠 `watch(route.fullPath)` 重新 `boot()` 装载。

## 两种打开方式

| 方式 | URL | 内容来源 |
| --- | --- | --- |
| 正式运行 | `/scada/view`（下拉选择已发布画面）或 `?code=xxx`，菜单隐藏，自行收藏/投屏 | `scene.content` 不带 preview，**只认已发布** |
| 草稿预览 | `/scada/preview/<code>`（框架标签打开，菜单隐藏路由） | `scene.content` 带 `preview:true`，读草稿 |

编辑器「预览」按钮会自动先保存草稿再开 `/scada/preview/<code>`，所以预览看到的永远是
刚才保存的内容，无需先发布。预览不再 `window.open` 浏览器新标签，也不弹窗。

## 装配流程

```
onMounted
  → loadOptions()            // 非预览：scene.published 拉下拉列表
  → load(code)
      → scene.content({ sceneCode, preview? })
      → attachSceneRuntime(content, 容器, ownerId, hooks)
          → buildPointDict(binding.points)   // 裸 tag → 类型/读写性/归属采集器
          → new BindingRunner({ binding, onIssue, onAction })
          → runner.mount(svgXml, 容器)       // 净化 + 挂载 + 事件代理
          → pointSource.start(runner.tags(), dict)   // 按 tag 前缀分组订阅
  → 断链监听：links 变化 → retry / 顶部「数据源不可达」
```

弹窗里的画面走同一个 `attachSceneRuntime`，差别只是 `ownerId`、容器与动作宿主。

## 弹窗画面（popupPanel）——全局宿主

弹窗不再挂在运行页里，而是模块级的栈 + `App.vue` 上的宿主，遮罩覆盖侧边栏/标签栏：

- `runtime/popup-service.ts`：`scadaPopups`（`shallowReactive` 数组）+ `openScadaPopup()` /
  `closeScadaPopup()` / `closeAllScadaPopups()`；同一画面再次触发只**置顶**不重挂；
  最多 **3 层**；关闭全部时 `generation` 自增，作废仍在路上的内容请求。
- `components/ScadaPopupHost.vue`：Teleport 到 `document.fullscreenElement`（全屏时
  body 子树不渲染）或 body；按栈叠层、遮罩点击不关闭、ESC 关顶层（MessageBox
  打开时让位）、多层期间锁 body 滚动。卡片按画布 `stage` **1:1** 定尺寸（600×400
  就弹 600×400 的画面，不自动放大）；只有浏览器可用区域放不下时才等比缩小，
  标题栏高度按 DOM 实测扣除，resize / 全屏切换后重算。
- `components/ScadaPopupWindow.vue`：每层一个独立 `BindingRunner` + `CollectorPointSource`，
  卸载即 `disposeSceneRuntime`；`closePanel` 只关自己那层，`openScreen` 先校验已发布；
  内容同样继承 `preview`。右上角问题角标（`{n} 个问题`）悬浮展开明细：逐条显示级别、
  元素、属性、点位 tag 与说明；采集器上定位不到的 tag 也会逐条列入（`RunnerIssue.tag`）。
- 路由切换、主画面重载、离开运行页都会 `closeAllScadaPopups()`。

## 事件动作落到页面

写值统一走 `runtime/action-runner.ts`，页面只提供 `ScadaActionHost`：

| 动作 | 页面处理 |
| --- | --- |
| `writeTag` | `source.write(tag, value)`；只读点位拒绝并提示 |
| `confirmWrite` | `ElMessageBox.confirm(message)` 后同上 |
| `promptWrite` | 弹数字输入框（可配 min/max/precision/defaultValue），校验后写值 |
| `openScreen` | 关全部弹窗 → `switchSceneView()` 同步 URL（运行页 `?code=`，预览页 `params.code` + 标签） |
| `popupPanel` | `openScadaPopup(code)` 新开/置顶一层全局弹窗 |
| `closePanel` | 弹窗内关自己那层；整屏画面提示不支持 |

同一元素同一 tag 的写动作 300ms 内只执行一次，避免双击连发。

## 只读边界

运行页不提供任何编辑入口；写值仅通过点位 `access_mode` 放行。
扫描件（SVG）挂载前必过 `sanitizeSvg`，禁止绕过直接 `innerHTML`。

## 验证

```bash
npx vue-tsc --noEmit --skipLibCheck
npx eslint src/views/scada/view
```
