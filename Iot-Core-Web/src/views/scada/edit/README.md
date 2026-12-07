# scada/edit — SVG 组态编辑器

上级：[scada](../README.md) ｜ 实现手册：[GUIDE.md](../GUIDE.md) ｜ 路由：`/scada/edit/:target?`
（名称 `ScadaEdit`，`showLink:false` 不进菜单，由画面管理列表打开）

> 原生 SVG + `@svgdotjs/svg.js@3.2.8`。旧版 webtopo 内核与
> `converter.ts` / `library.ts` / `rules.vue` / `canvas-guide.ts` / `canvas-size.ts`
> 已全部删除。

## 进入方式与标签页

侧边栏没有「编辑组态」菜单，只能从【画面管理】进来，标签由
[`../utils/open-tab.ts`](../utils/open-tab.ts) 手动推入（页面内 `router.push` 不会建标签）：

| 要点 | 做法 |
| --- | --- |
| 画面标识 | `route.params.target`：纯数字按 `id` 取，否则按 `sceneCode` 取；按 id 取不到会再用编码试一次 |
| 旧链接 | 回落 `route.query.id` / `query.sceneCode` / `query.code`（路由参数可选，不会 404） |
| 标签标题 | 「{画面名}-编辑」，由列表 `openSceneEditor` 创建；`watch(store.meta.sceneName)` 同步改名 |
| 多标签 | 可以同时开多个画面的编辑标签（path = `/scada/edit/<target>`，同画面复用）。编辑器 store/画布是全局单例，切标签必然重挂并重新 `boot()`，有未保存改动时由 `onBeforeRouteLeave` 兜底（保存并离开 / 放弃） |
| 刷新 | `MultiTagsCache:false` 会按路由 meta 重建标签（标题只剩“编辑组态”），boot 后由 `setSceneTabTitle` 补回画面名 |
| 预览 | `openPreview` 先存草稿再开 `/scada/preview/<code>`；编辑标签仍在栏里，点它就回到编辑 |
| 非法编码 | `ensureSceneCode` 只改 store（不改地址栏，避免重挂丢画布）；保存成功后 `retargetSceneEditor` 才把标签与地址栏挪到新路径 |

## 文件分工

```
index.vue          页面编排：splitter 三栏 / boot / save / publish / rollback / preview / 快捷键 / 离开守卫
store.ts           Pinia：meta / stage / binding / points / selection / dirty / issues / 历史状态位
history.ts         EditorHistory：整幅快照撤销栈（非响应式，栈深 60）
canvas.ts          画布内核：选择 / 拖拽 / 八手柄 / 框选 / 对齐 / 层级 / 网格 / 导入 / 序列化
factory.ts         工具箱八种图元的默认外观（rect circle ellipse line polyline polygon text image）
components/
  SvgCanvas.vue    宿主：容器、缩放条、统一接管 canvas hooks 再 emit
  ToolBox.vue      左侧图元面板（点一下落在画布左上角 (0,0)）
  ToolBar.vue      撤销重做 / 对齐 / 等宽高 / 分布 / 层级 / 复制粘贴 / 删除 / 网格
  BindingPanel.vue 右侧：顶部「外观」折叠块 + 绑定规则卡片 + 事件区块（三块共用一个滚动容器）
  EventEditor.vue  事件区块：触发方式 × 动作列表（写数据 / 弹窗画面 / 切换画面 / 关闭弹窗）
  PropertyPanel.vue  外观块：静态属性（PROP_META 分组）+ 文本内容 + 图片
  ConditionalRow.vue 单条条件：算子（按点位类型过滤）+ 值 + 结果
  ValueEditor.vue    按 targetType 切换控件（数字/开关/文本/颜色/枚举）
  ImagePicker.vue    图片：缩略图 + 选择/更换/清除 + preserveAspectRatio
  ImageValueEditor.vue 图片地址值：缩略图按钮 + 弹窗复用 ImagePicker（条件结果/兜底/无效值）
  MediaPicker.vue    选图弹窗：列【文件列表】里的图片，点一下回传对象 key
```

工作区用 Element Plus `el-splitter` 分三栏：左工具箱（默认 76px，可拖 64–240px）、
中画布（最小 320px）、右绑定/属性面板（默认 336px，可拖 280–560px）。

## 数据流

```
boot:  scene.content(id|sceneCode, preview?) → canvas.load(stage, svgXml)
       → store.applyScene / setBindingFile（均自动 mergePointMeta 预填本地元信息）→ history.reset()

编辑:  拖拽/对齐/面板修改 → onCommit(label)
       store.syncPointRefs() + history.push(快照) + markDirty() + setElementIds()

save:  canvas.serialize()（剔除 data-helper）+ store.binding → scene.save
       成功后 markClean() + history.push("保存")；新建时回写 URL ?id=
```

**真相两份**：SVG 在画布 DOM，绑定在 store；其余全是派生。

## 事件配置

事件存在 `BindingFile.events`（`elementId + event` 唯一，`actions` 按数组顺序执行），
UI 在 `EventEditor.vue`，数据读写走 store 的事件 CRUD：

| 能力 | 说明 |
| --- | --- |
| 触发方式 | `click` / `dblclick` / `contextmenu`，一个元素每种只允许一条；「按下写 1/0」就是 `click` |
| 写数据 | 选点后按 `dataType` 自动定形态：`bool` → 固定写 `true/false`（可开二次确认）；`int/float` → `promptWrite` 点击后输入；`string` 提示暂不支持 |
| 输入框参数 | `prompt` 的标题/占位/最小值/最大值/小数位/默认值全部可选，空值不落库 |
| 目标画面 | 弹窗/切画面共用 `scadaApi.scene.list` 下拉，显示草稿/已发布；弹窗动作可【预览】直接看草稿 |
| 选点 | 复用 `RePointSelector`，回传后 `store.upsertPointMeta` 并入 `binding.points` |
| 悬停反馈 | 有事件的图元运行期显示手型光标；颜色默认整图变深，可在事件区块开关自定义罩染色（存 `BindingFile.hovers`） |
| 校验 | `validator` 拦：只读点位、`promptWrite` 配到非数值点位、缺 tag/code、参数越界；自引用/未发布/元信息缺失仅 warn |

输入过程中的输入框更新不压历史（`updateEventAction` 只改值），`change`/选项变更才 `emit("commit")`。
复制图元时 `prompt` 会深拷贝，避免两个图元共用一个对象；悬停配色随图元复制/删除同步清理。

图片地址属性（`href`）比较特殊：条件行的箭头右侧是命中后写入的原始值，必须是
`/download?Path=<key>` 地址、`data:image/…`、`http(s)://` 或站内路径，不能是裸媒体库 key；
结果 / 兜底 / 无效值统一用 `ImageValueEditor` 选图。历史 `xlink:href` 在选中回显与
写入时统一归一到 `href`。

选图只写「获取文件」地址，不写 base64、不写签名：`ImagePicker` 选中后把
`mediaHrefOf(key)`（`/api/v1.0/config/media/download?Path=<key>`）回写给面板与画布，
显示由全局 axios 拉 blob 完成；保存时 `serialize()` 的 `storeMediaHrefs` 收成相对
`/download?Path=<key>`，所以库里没有域名、端口和令牌。
导入 / 挂载时由 `../utils/media-url.ts` 给整棵子树的相对地址补 origin
（跨主机部署时用），再调 `loadMediaImages()` 换成 blob URL 显图。
改属性、绑定运行时写值统一走 `writeMediaHref()`：先落 `/download` 地址，
再异步换 blob；同一个 key 的并发下载会合并成一次请求。
`canvas.attrMap` / `canvas.attrOf` 直接读 DOM 原值（blob 地址），面板经
`displayHrefOf()` 回显成 `/download` 地址；`serialize()` 负责把地址还原成相对路径。
导出文件走 `canvas.exportXml()`，先换成带完整 origin 的绝对地址再落盘。

## 不做的五件事（有意为之）

1. **不用 svg.select/resize/draggable/panzoom 插件**——插件的 bbox/transform 模型与
   「用户坐标 + 属性补丁」冲突，且手柄会被序列化进 svg_xml。
2. **不设独立「图元属性」面板**——外观并入绑定面板顶部可折叠区块，现场在一栏看完。
3. **不写 `style`**——静态与动态都写 SVG 属性，避免内联样式覆盖运行时 setAttribute。
4. **不做 SVG 路径编辑**——`path` 只能来自导入的 SVG；工具箱只有八种基础图元。
5. **文本不用 `<tspan x>` 定位**——tspan 的 x/y 优先于外层 `<text>`，写死后拖拽只能上下动、
   左右拖不动（详见 GUIDE §3.5）。新建用 `draw.plain()`；历史数据与导入/粘贴在
   `load()` / `importSvg()` / `paste()` 里由 `relaxTextAnchors()` 把 tspan 的 x/y 提升到外层。

## 保存闸门

`save()` 第一步检查 `store.errorCount > 0`：有 error 时打开问题抽屉并拒绝保存。
校验规则见 GUIDE §6；问题由 `utils/validator.ts` 生成，面板黄标只是 warn。

## 快捷键

| 键 | 行为 |
| --- | --- |
| Ctrl+S | 保存（输入框内也生效） |
| Ctrl+Z / Ctrl+Shift+Z / Ctrl+Y | 撤销 / 重做 |
| Ctrl+C / V / D / A | 复制 / 粘贴 / 原位复制 / 全选 |
| Ctrl+0 | 适配视图 |
| Delete / Backspace | 删除选中 |
| 方向键（Shift ×10） | 微调位置 |
| Esc | 取消选择 |

除 Ctrl+S 外均先过 `isTyping`，输入框内不劫持。

## 离开守卫

`onBeforeRouteLeave` 三态：确认=保存并离开 / 取消=放弃修改 / 关闭=留在页面。
另有 `beforeunload` 兜底浏览器刷新与关闭。

## 验证

```bash
npx vue-tsc --noEmit --skipLibCheck
npx eslint src/views/scada/edit
npx vite build
```
