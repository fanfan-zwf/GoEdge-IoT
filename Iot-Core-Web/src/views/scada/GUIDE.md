# 组态模块详解（scada）— SVG + JSON 实现

上级：[views](../README.md) ｜ 目录索引：[README.md](./README.md) ｜ 设计依据：`doce/组态平台设计文档v2.0.md`

> **本文描述的是 v2 实现（原生 SVG + svg.js 3.2.8）。**
> 旧版基于 `webtopo-svg-edit` 的编辑器、`converter.ts` / `library.ts` / `rules.vue` /
> `canvas-guide.ts` / `canvas-size.ts` 已全部删除，文档不再保留其任何内容。
> 若看到 `screenKey`、`libs/JsonSvg`、`patchedDependencies` 等字样，说明读到的是过期资料。

---

## 0. 阅读路线

| 你是 | 从这里读 |
| --- | --- |
| 第一次接手模块 | 1 → 2 → 3 → 7 |
| 要给画面加一种新属性 | 4（属性元数据表） |
| 要排查"运行页不改颜色" | 5 → 6 → 8.3 → 10 |
| 要加一种新图元（形状） | 7.4（factory.ts）+ 4.3 |
| 要接新的数据源 | 8.2（point-source.ts） |
| 要查接口/权限码 | 9 |

---

## 1. 模块全景

### 1.1 页面与目录

四个页面全部挂在 `/scada` 一个顶层前缀下（路由见 `src/router/modules/scada.ts`）。
侧边栏只留**画面管理**和**采集器实例**两项，编辑器/运行页都不进菜单
（`showLink:false`），一律从画面管理列表打开，标签规则见 §8.6：

| 路由 | 文件 | 菜单 | 职责 |
| --- | --- | --- | --- |
| `/scada/screen` | `screen/index.vue` | ✅ | 画面列表：项目 CRUD、画面新建/复制/发布/下线/删除，编辑与预览的入口 |
| `/scada/edit/:target?` | `edit/index.vue` | ❌ | 编辑器：画布、绑定规则、版本、预览（target = 画面 id 或编码） |
| `/scada/view` | `view/index.vue` | ❌ | 运行页：加载已发布画面、订阅采集器、事件交互（直接访问 URL） |
| `/scada/preview/:code` | `view/index.vue` | ❌ | 预览专用运行页：同一组件读草稿，每个画面一个标签（见 §8.6） |
| `/scada/collector` | `collector/index.vue` | ✅ | 采集器实例管理（Core 代持 AK/SK） |

代码目录：

```
src/views/scada/
├── types/view-config.ts      数据模型唯一事实源（画面/绑定/点位/事件）
├── utils/
│   ├── prop-meta.ts          属性元数据表：可绑定性、类型、枚举、语法
│   ├── validator.ts          保存前绑定校验（error 拦保存 / warn 放行）
│   ├── geometry.ts           八种图元的几何补丁（移动/缩放/对齐/分布）
│   ├── svg-serialize.ts      svg_xml 序列化/解析、id 生成、辅助层剔除
│   ├── media-url.ts          `/download` 图片地址：全局 axios 拉 blob、双向映射、序列化还原
│   ├── scene-key.ts          画面编码校验/拼音生成（与后端 scadaCheckKey 同源）
│   ├── open-tab.ts           框架标签入口：编辑/预览标签的创建与标题更新（见 §8.6）
│   └── safe-expression.ts    calc 安全表达式（递归下降，无 eval）
├── edit/                     编辑器
│   ├── store.ts              Pinia：画布之外的所有状态
│   ├── history.ts            整幅快照撤销栈（非响应式）
│   ├── canvas.ts             画布内核（选择/拖拽/手柄/对齐/层级/导入）
│   ├── factory.ts            工具箱八种图元的默认外观
│   ├── index.vue             编辑页（boot/save/publish/rollback/preview）
│   └── components/           SvgCanvas / ToolBar / ToolBox / BindingPanel
│                             / PropertyPanel / ConditionalRow / ValueEditor
│                             / EventEditor / ImagePicker / ImageValueEditor / MediaPicker
├── components/               跨页面运行时组件
│   ├── ScadaPopupHost.vue    全局弹窗宿主（App.vue 挂一次，遮罩全屏）
│   └── ScadaPopupWindow.vue  单层弹窗画面：独立 runner + source
├── runtime/                  运行时引擎（不依赖 svg.js；除 popup-service 外不碰 Vue）
│   ├── evaluate.ts           纯函数：匹配条件 → 算 calc → 格式化
│   ├── binding-runner.ts     把求值结果写进 DOM、事件代理、过期回退
│   ├── point-source.ts       采集器适配：短令牌 WS → PointPack
│   ├── sanitize.ts           运行页 SVG 净化（白名单减法）
│   ├── scene-runtime.ts      装配入口：字典 → runner → source → 订阅
│   ├── action-runner.ts      事件动作：写值/输入框/确认/跳转/弹窗/关窗
│   └── popup-service.ts      全局弹窗栈（shallowReactive，最多 3 层）
├── screen/ collector/ view/   页面
```

### 1.2 三条链路

```
编辑链路
  scene.content(id|sceneCode, preview=true)
    → canvas.ts 挂载 svg_xml
    → BindingPanel 读写 BindingFile
    → scene.save { stageWidth, stageHeight, bgColor, svgXml, binding }
    → 后端校验后写入 scene 行（绑定不落派生表）

发布链路
  scene.publish(id) → 当前草稿落成 scene_version 快照，status=published
  scene.rollback(id, versionNo) → 旧快照覆盖正文，version_no 再 +1
  scene.offline(id) → status=offline，运行页 404

运行链路
  scene.content(sceneCode)（不带 preview，只认 published）
    → sanitize.ts 净化 → innerHTML 挂载
    → point-source 按 tag 前缀 `[采集器]` 分组，短令牌直连采集器
    → binding-runner 批量求值 → setAttribute
```

### 1.3 依赖边界

- **前端唯一图形依赖**：`@svgdotjs/svg.js@3.2.8`。只用它建图元和持有根节点；
  `svg.select.js` / `svg.resize.js` / `svg.draggable.js` / `svg.panzoom.js` **一律不用**，
  原因见 `edit/canvas.ts` 头注释（插件按自己的 bbox/transform 规则改写元素，与
  「用户坐标 + 属性补丁」模型冲突，且会把手柄序列化进 svg_xml）。
- **运行时零框架**：`runtime/` 全是原生 DOM API，运行页不加载 svg.js / Vue 组件树，
  `view/index.vue` 只是宿主。
- **后端零 SVG 解析**：Core 只存 `svg_xml` 文本与 `binding_json` 文本，
  保存/发布只做字段级校验，不解析 SVG 几何。

---

## 2. 数据模型

### 2.1 三张表（`Iot-Core-Service/deploy/migrate_scada_v2.sql`，v4 已删 `scene_binding`）

| 表 | 关键列 | 说明 |
| --- | --- | --- |
| `project` | `project_code` 唯一、`project_name`、`sort` | 项目，画面按项目分组 |
| `scene` | `scene_code` 唯一、`svg_xml` mediumtext、`binding_json` mediumtext、`stage_width/height`、`bg_color`、`status`、`version_no` | 画面正文，**SVG 与绑定直接存 MySQL** |
| `scene_version` | `scene_id`、`version_no`、`svg_xml`、`binding_json`、`change_note`、`snapshot_meta` | 发布/保存快照 |

绑定不落派生表：`binding_json` 就是全部绑定关系；v4 迁移已 DROP `scene_binding`，
也不再提供跨画面绑定查询页面。

`deleted` 列在 `scene` 上保留但当前实现是物理删除；改删除策略时两处要一起改。

### 2.2 绑定 tag 的规范形态

绑定/事件里的 tag 一律写成 `[采集器标识]采集器裸 tag`，例如：

```
[c0-ubuntu-scada01]/净水站/315/DB1/出水流量
```

- `[...]` 里是 `t_collector.collector_key`，不带路径语义，只做定界（内部不能含 `]`）；
- 前缀之后原样是采集器的点位 TAG（tag_tree 里的完整路径）；
- 解析工具在 `src/utils/scadaTag.ts`：`parseScadaTag` / `bareScadaTag` /
  `scadaTagCollector` / `buildScadaTag`；后端对应 `handler/scada_scene.go` 的
  `scadaTagBare` / `scadaTagCollector`；
- **裸 tag 是订阅与写值的唯一键**：运行期解析后全部用裸 tag；带前缀的原文只存在 `binding_json` 里；
- **为何要带前缀**：一幅画面可能同时读多台采集器，裸 tag 撞名时无法判断连哪一台；
  带上前缀后，编辑器选点、运行期路由、事件写值都只依赖这一个字符串；
- 兼容：无前缀的历史 tag 原样返回，运行期回落 `binding.points` 里的 `collectorId`，
  再回落池子默认实例。

路由优先级：**tag 前缀 → `binding.points[].collectorId` → 池子 `fallbackId`**。

绑定面板的下拉与已选值一律显示规范形态 `[采集器]裸tag`；采集器返回的 `pointName`
（常见就是裸 tag 路径）只作下拉副标题。打开画面时裸 tag 会按 `binding.points[].collectorId`
自动补前缀，手输裸 tag 也按同一规则回填（`store.boundTag`）。

点位元信息（名称/单位/类型/读写性）不再有全局字典：随画面 `binding.points` 清单保存，
编辑器本地累积（选点器回填），保存时由 `syncPointRefs()` 刷新。
`binding.points` 缺 `accessMode` 的点位按只读对待，写值会被拒绝。

### 2.3 画面三件套

前端 `ScadaSceneContent`（`src/api/config.ts`）把画面拆成三段，编辑器与运行页都只认它：

```ts
{
  stage:  { width, height, bgColor },   // 画布设计尺寸
  svgXml: string,                        // 唯一真相：标准 SVG 文本
  binding: BindingFile                   // 绑定规则（纯 JSON）
}
```

`svgXml` 与 `binding` 通过 `elementId` / `prop` 对齐——不是嵌套结构，改一处不影响另一处。
`stage.width/height` 与 SVG 根节点的 `viewBox` **必须一致**，保存时后端会校验。

### 2.4 草稿 / 发布 / 回滚状态机

```
            save(upsert)                 publish
  (无) ──────────────► draft ──────────────────► published
                        ▲  ▲                        │
              save      │  └──────── offline ◄──────┘  offline
           （不改变状态）│              （运行页 404）
                        │
                   rollback(versionNo)
              （正文被旧快照覆盖，version_no+1，状态不变）
```

后端真实语义（`internal/handler/scada_scene.go` 已核实）：

- `scene.save` **不修改 status**。新建时 `version_no=1`；再次保存 `version_no+1`；
  每次保存额外写一条 `scene_version`。
- `scene.publish` 把当前正文落成版本快照并置 `published`，`version_no` 不变。
- `scene.rollback` 用指定版本覆盖正文并计为新版本，返回 `{id, versionNo, check}`。
- `scene.content` 需要 `preview:true` 才返回草稿；否则非 `published` 一律 404。
  这就是编辑器预览能看草稿、运行页只能看已发布的机制。

### 2.5 前端三个入口

| 场景 | 调用 | 备注 |
| --- | --- | --- |
| 编辑器打开 | `scene.content({ id })` 或 `{ sceneCode }` | 失败且带 `projectId` 时按新建处理 |
| 编辑器预览 | `scene.content({ ..., preview: true })` | 运行页 `?preview=1` |
| 运行页 | `scene.content({ sceneCode })` | 只返回已发布快照 |

### 2.6 画面编码规则（scene_code）

后端 `scadaCheckKey`（`internal/handler/scada.go`）只认：

```
^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$
```

- 字母或数字开头，其余只允许字母、数字、下划线、中划线，长度 1-64；
- **建后不可改**：它是库内唯一键，也写进 `binding_json.sceneCode`；
- 前端镜像在 `utils/scene-key.ts`（`isValidSceneKey` / `suggestSceneKey`），两边必须逐字符同源；
- 新建画面时编码可留空，按名称自动生成：中文转无调拼音（`pinyin-pro`），非法字符折叠成单个下划线；
- 若编码不合法先自动改成建议值并提示确认，绝不带着非法编码进编辑器；
- 编辑器侧补救：新画面（`meta.id=0`）点保存时若编码仍不合法，弹框让用户改成合法值，
  同步 `binding.sceneCode` 与地址栏后再保存，已画内容不丢；已入库画面只能回列表重建。

> 踩坑记录：早期新建弹窗只查非空，用户把编码填成「净水站」也能进编辑器，画完点保存才被 417 挡回。

---

## 3. SVG 契约

### 3.1 骨架

保存进库的 `svg_xml` 必须是下面这种形态（`utils/svg-serialize.ts` 负责产出）：

```xml
<svg xmlns="http://www.w3.org/2000/svg" width="1920" height="1080"
     viewBox="0 0 1920 1080">
  <rect id="bg" .../>                     <!-- 用户自己画的背景，普通图元 -->
  <g id="scada-layer">
    <rect id="elem_ab12cd34ef56ab78" data-title="矩形" x="100" y="100" .../>
    <text id="elem_..." data-title="文本" x="200" y="260">温度</text>
  </g>
</svg>
```

三条硬约定：

1. `viewBox` 写死设计尺寸，**根节点不加 translate**。图元坐标 = 画布坐标 = DOM 坐标，
   换算是零成本，绑定、对齐、撤销全部只跟属性打交道。
2. 可绑定图元的 `id` 一律 `elem_<16 位 hex>`（`ELEMENT_ID_PREFIX`）。
   只有这个前缀的元素参与绑定，`bg`、`scada-layer` 之类不会误绑。
3. 每个图元带 `data-title`（`TITLE_ATTR`），编辑器与校验面板靠它显示人话。

### 3.2 辅助层与序列化剔除

编辑器会在画布上挂选框、八个手柄、网格、框选矩形。这些节点**全部**带
`data-helper` 属性（或 `scada-helper` 类），`serializeCanvas()` 时整棵剔除：

```
任何不想被存进 svg_xml 的节点 → 加 data-helper
```

导出流程：`canvas.serialize()` → 移除 `[data-helper]` / `.scada-helper` →
`XMLSerializer.serializeToString` → 补 `xmlns`。因此库里的 SVG 永远是干净的，
运行页 innerHTML 注入即可，无需认识编辑器的任何私有结构。

### 3.3 属性名 = SVG 暴露名

`prop` 字段逐字等于 `setAttribute` 的第一个参数：`stroke-width` 不写 `strokeWidth`，
`font-size` 不写 `fontSize`。文本内容例外，叫 `text`（运行时映射为 `textContent`）。

同一个字符串贯穿三处，没有映射表：

```
PropertyPanel 下拉值 === binding.prop === setAttribute 参数
```

### 3.4 不写 style

静态外观与动态绑定都写属性，不写 `style=""`、不写私有属性。原因：
`style` 里的值优先级高于属性，运行时 `setAttribute('fill', ...)` 会被内联样式覆盖，
排查时极其隐蔽。

### 3.5 属性缺失按 SVG 语义默认值显示

DOM 上不存在的属性不能一律当 0 显示：`opacity` / `fill-opacity` / `stroke-opacity` 缺失时
浏览器按 1（不透明）渲染，所以 `PropertyPanel.defaultOf()` 对这三类返回 `1`，数值框限定 0~1；
`defaultBindingValue()` 对这三类同样给 `1`，避免绑定一建立、数据未到就把图元写没。

### 3.6 文本只用外层 x / y 定位

`<text>` 的 `x` / `y` 是唯一位置真相，**不允许用 `<tspan x="">` 定位**。

原因是 SVG 的层叠规则：tspan 上的 x/y 优先级高于外层 text，一旦 tspan 被写死，
拖拽改外层 x 就完全看不到效果。这个坑很隐蔽——svg.js 的 `Text.rebuild()` 会执行
`tspan.attr("x", text.attr("x"))`，把外层 x 抄成 tspan 的定值，于是出现
“文字只能上下动、不能左右拖”（tspan 通常没有 y，纵向仍继承外层）。

因此：

- 新建文本用 `draw.plain()`，只生成纯文本节点，不产生 tspan；
- 历史画面 / 导入 SVG 在 `load()`、`importSvg()`、`paste()` 时统一走
  `relaxTextAnchors()`：把 tspan 上合法的 x/y 提升到外层（保证视觉位置不变），
  再删掉 tspan 的 x/y；`dx` / `dy` 是相对偏移（行距），保留；
- `serializeSvg()` 在克隆体内再跑一次，保证入库的 XML 永远没有 tspan 定位属性。

坐标语义与 SVG 一致：**x 向右递增、y 向下递增**，原点在画布左上角。

---

## 4. 属性元数据表（`utils/prop-meta.ts`）

### 4.1 三个消费者

`PROP_META` / `PROP_META_LIST` 是属性的**唯一事实源**，同时喂三处：

| 消费者 | 用途 |
| --- | --- |
| `PropertyPanel.vue` | 静态属性分组与控件类型 |
| `BindingPanel.vue` / `ConditionalRow.vue` | 可绑定属性过滤 + 目标类型下拉 |
| `validator.ts` + `binding-runner.ts` | 保存前语法校验 + 运行时数值写入判断 |

`NUMERIC_PROPS` 是其中的数值子集，运行时据此决定是否做 `parseFloat` 兜底。

### 4.2 参数类型与校验

`PropArgType` 共 12 种：`length` / `number` / `color` / `paint` / `enum` /
`points` / `pathData` / `transformList` / `dasharray` / `url` / `text` / `string`。

其中五种是"字符串里带结构"，`validator.ts` 必须按语法卡一道，不能只看
`targetType=string` 就放行：

| 参数类型 | 校验内容 | 失败示例 |
| --- | --- | --- |
| `points` | `x1,y1 x2,y2 …` 数字对序列 | `"abc"` |
| `pathData` | 必须以 `M`/`m` + 数字开头 | `"circle(1)"` |
| `transformList` | `rotate/translate/scale/skewX/skewY/matrix(...)` 组合 | `"move(10)"` |
| `dasharray` | `none` 或数字序列 | `"5px 5px"` |
| `url` | `https?:` / `data:` / `url(#` / 相对路径 | `"javascript:..."` |

枚举属性（`display`、`font-weight`、`preserveAspectRatio` 等 20 类）的合法值在
`ENUM_VALUES`，面板下拉与校验共用同一张表。

### 4.3 新增属性：只改一个文件

1. 在 `PROP_META_LIST` 追加 `meta("my-attr", "中文名", "length", "number", { elements: [...] })`；
2. 若是枚举，先在 `ENUM_VALUES` 补合法值；
3. 若是数值型，把属性名加进 `NUMERIC_PROPS`；
4. `npm run build` 通过即可——面板、校验、运行时会自动生效，无需改其它文件。

**禁止**为了省事把属性名写成驼峰再在别处映射。

---

## 5. 绑定模型（`types/view-config.ts`）

### 5.1 结构总览

```ts
BindingFile {
  version: "1.0",
  sceneCode: string,              // 与画面配套校验
  points: [{ tag, pointName, dataType, unit?, group? }],   // 冗余，便于预订阅
  bindings: PropBindingEntry[],   // 正文：一条只改一个属性
  events?: ScadaEventBinding[],   // v2 文档之外的平台扩展
  runtime?: { staleTimeoutMs?, batchFlushMs? }
}

PropBindingEntry = PropBinding & { elementId, prop }

PropBinding {
  targetType: "number" | "boolean" | "string" | "color" | "enum-svg",
  tag?: string,                   // 空 = 不动态绑定，保留 SVG 静态值
  calc?: string,                  // 前置计算，变量固定为 value
  conditions: ConditionRule[],    // 顺序匹配，命中第一条即返回
  default: BindingValue,          // 兜底
  invalid?: BindingValue,         // 点位无效时（缺省用 default）
  enabled?: boolean,              // 缺省 true
  priority?: number,              // 同属性多绑定，大者胜
  format?: { precision?, unit?, prefix?, thousand? },
  selector?: string,              // 组合图元内部子元素 id
  remark?: string
}
```

### 5.2 一条绑定只改一个属性

同一元素改五个属性就写五条绑定，各自独立求值、互不干扰。这样：

- 撤销/校验的最小单位都是"元素 + 属性"，一条绑定只改一个属性；
- 一条规则写错只影响一个属性，不会整块图元失效。

### 5.3 十三个算子

`eq` `ne` `gt` `gte` `lt` `lte` `between` `in` `nin` `isNull` `notNull` `regex` `always`

匹配规则（`runtime/evaluate.ts`）：

- `between` 的 `val` 是 `[min, max]`，闭区间；
- `in` / `nin` 的 `val` 是数组，逐项按 `eq` 的归一规则比较；
- `isNull` / `notNull` / `always` 不需要 `val`；
- `regex` 只对字符串生效，编译失败按不命中处理并告警；
- `eq` / `ne` / `in` / `nin` 按点位 `dataType` 归一后再比：bool 认 `true`/`false`
  与字符串 `"true"`/`"false"`、数字 `1`/`0`；数字点位把 `"12"` 与 `12` 视为同值；
  文本点位按字符串原样比较（允许任意字符值，`"01"` ≠ `"1"`）。没有点位元信息时
  做最小宽容：一边是布尔就吃布尔字面量，一边是数字且另一边是数字字符串就按数字比。

**求值顺序**：`enabled=false` 跳过 → 点位无效走 `invalid ?? default` →
命中条件返回 `result` → 全部未命中返回 `default` → 对结果做 `calc` →
`format` → 类型收敛写入。`calc` 在条件**之后**，因为它作用于"选出来的值"。

### 5.4 calc 安全表达式

`utils/safe-expression.ts` 是递归下降解析器，只认：

```
数字 | value | + - * / % | ^（右结合）| 一元正负 | 括号
```

**绝不使用 `eval` / `new Function`**——绑定配置能存任意字符串，一旦可执行 JS，
一次保存就变成 XSS 入口。编译一次成闭包，之后每次推送只做算术；
编译失败抛 `CalcError`，运行时回退 `default` 并记一条 warn。

### 5.5 format

只对 number / string 结果生效：`precision`（0~4 位小数）、`prefix`、`unit` 后缀、
`thousand` 千分位。布尔与颜色忽略 `format`。

### 5.6 invalid / priority / selector / enabled

| 字段 | 语义 | 典型用法 |
| --- | --- | --- |
| `invalid` | 点位无数据/质量坏/超时后返回的值 | 灰化：`fill=#cccccc` |
| `priority` | 同 `elementId+prop` 多条绑定共存时，大者胜 | 报警规则叠在常规规则上 |
| `selector` | 组合图元内部子元素 id | 一个 `<g>` 里只改某条刻度线 |
| `enabled` | 临时停用而不删配置 | 调试期关闭某条规则 |

### 5.7 events 扩展

v2 文档没有交互事件，本平台作为**扩展字段**加在 `BindingFile.events`：

```ts
ScadaEventBinding { elementId, event: "click"|"dblclick"|"contextmenu", actions: ScadaAction[] }
ScadaActionType = "writeTag"|"confirmWrite"|"promptWrite"|"openScreen"|"popupPanel"|"closePanel"
ScadaAction { type, tag?, value?, prompt?, code?, message? }
PromptWriteOptions { title?, placeholder?, min?, max?, precision?, defaultValue? }
ScadaHoverEffect { elementId, color? }   // 有事件图元的悬停配色，缺省 = 整图变深
```

| 动作 | 编辑器形态 | 运行期 |
| --- | --- | --- |
| `writeTag` | bool 点位固定写 `true/false`；int/float 的历史配置仍可改固定值 | 直接下发，bool 兼容 `"true"`/`1` |
| `confirmWrite` | 固定值 + 【二次确认】开关 | `ElMessageBox.confirm(message)` 后下发 |
| `promptWrite` | int/float 点位选点后自动切换；只配输入框参数，不存固定值 | 弹数字输入框，校验格式/范围/小数位后下发 |
| `openScreen` | 目标画面下拉（可手输编码） | 关全部弹窗 → 同步 URL → 路由 watch 重载 |
| `popupPanel` | 目标画面下拉 + 【预览】 | 压入全局弹窗栈（同画面置顶，最多 3 层） |
| `closePanel` | 无参数 | 关触发它的那层弹窗；整屏画面提示不支持 |

动作参数与点位元信息在编辑器侧校验（缺 `tag`/`code`、只读点位、`promptWrite` 配到非数值点位、
`min > max`、`precision` 越界都报 error）；运行时缺参只告警不中断。
写值链路固定为 `CollectorPointSource.write()` → `collectorPool`，前端不碰 AK/SK。

只要有事件的图元，运行期统一 `cursor: pointer`（含子图元）；悬停颜色默认 `brightness(0.82)` 变深，
`hovers.color` 配了 `#rgb`/`#rrggbb` 时改用 SVG 滤镜按 40% 不透明度罩染（保留明暗与文字）。

---

## 6. 校验器（`utils/validator.ts`）

### 6.1 error 与 warn

| 级别 | 含义 | 后果 |
| --- | --- | --- |
| `error` | 类型不符、语法错误、必填缺失 | **拦保存**，编辑页弹问题抽屉 |
| `warn` | 可疑但可运行（如规则永不命中） | 放行，面板黄标 |

### 6.2 检查清单

1. `prop` 在 `PROP_META` 中且适用于该图元类型；
2. `result` / `default` / `invalid` 的类型能被 `targetType` 接受
   （`text` 属性例外：任意类型转字符串）；
3. `color` 必须是 `#rgb[a]` / `#rrggbb[aa]` / `rgb[a]()`；
4. `paint` 额外允许 `none` 与 `url(#id)`；
5. 五种结构化参数按 4.2 的语法校验；
6. `calc` 能被 `safe-expression` 编译；
7. `conditions[].val` 形状与算子匹配（between 两项、in/nin 数组）；
8. 事件动作：缺 `tag`（写值类）或 `code`（目标类）报 error；自引用 warn；点位元信息缺失 warn；
   只读点位写值 error；`promptWrite` 配到 `bool`/`string` 报 error；`min > max`、`precision` 不在 0~4 报 error。

### 6.3 保存闸门

`edit/index.vue` 的 `save()` 第一步：

```ts
if (store.errorCount > 0) { 打开问题抽屉; 拒绝保存; }
```

运行时不重复跑校验器——数据入库前已被拦过一次，运行时再做全量校验只会拖慢首帧。

---

## 7. 编辑器（`edit/`）

### 7.1 文件分工与数据流

```
index.vue（页面编排）
  ├─ 持有 EditorHistory（非响应式）+ 画布实例 canvas
  ├─ boot(): content → canvas.load(stage, svgXml) → history.reset()
  ├─ onCommit(label): canvas.getIds() + store.syncPointRefs() + history.push()
  └─ save(): canvas.serialize() + store.binding → scene.save
        │
store.ts（Pinia）                    canvas.ts（DOM 真相）
  画面元信息 / stage / binding /        选择 / 拖拽 / 手柄 / 对齐 / 层级
  points / selection / history 状态位    / 框选 / 网格 / 导入 / 序列化
        │                                     │
BindingPanel.vue（右侧面板）          SvgCanvas.vue（宿主）
  外观折叠块(PropertyPanel)             统一接管 hooks 再 emit
  + 绑定规则卡片(ConditionalRow/ValueEditor/ImagePicker)
```

**真相只有两份**：SVG 在画布 DOM 里，绑定在 store 里。其余都是派生。

### 7.2 store.ts 状态

| 分组 | 字段 |
| --- | --- |
| 元信息 | `meta { id, projectId, sceneCode, sceneName, status, versionNo, changeNote }` |
| 画布 | `stage { width, height, bgColor }`、`zoom`、`gridVisible`、`gridSize` |
| 绑定 | `binding: BindingFile`、`selectionBindings`、`boundPointCount` |
| 点位 | `points: PointDict`、`pointOptions` |
| 选中 | `selection`（元素快照）、`elementIds` |
| 脏态 | `dirty`、`saving` |
| 校验 | `issues`、`errorCount`、`warnCount` |
| 历史 | `canUndo`、`canRedo`、`undoLabel`、`redoLabel`（正文在页面实例上） |

关键方法：`applyScene` / `resetScene` / `setStage` / `setBindingFile` /
`upsertEntry` / `removeEntry` / `removeElementBindings` / `duplicateElementBindings` /
`syncPointRefs`（按绑定内容重算 `points` 冗余表）。

**为什么历史栈不进 store**：撤销正文是整幅序列化字符串（几十 KB），放进响应式代理
会被深度劫持，内存与性能都不可接受。store 只存四个状态位。

### 7.3 history.ts 快照撤销

- 整幅快照（`{ svgXml, binding }`）而非 diff，实现简单、绝无"撤销后状态不一致"；
- 指纹去重：内容相同不压栈，避免"点一下选中也产生历史"；
- 栈深默认 60（`new EditorHistory(60)`），超出丢最旧；
- 操作标签（"移动图元"/"修改绑定"…）显示在 ToolBar 的撤销/重做提示上；
- 一次拖拽只在 `pointerup` 提交一条记录（画布的 `onCommit` 保证）。

### 7.4 canvas.ts 画布内核

只依赖 svg.js 两个能力：建图元（factory）与持有根节点。自绘 overlay：

| 能力 | 实现要点 |
| --- | --- |
| 坐标换算 | `createSVGPoint()` + `getScreenCTM().inverse()`，屏幕 ↔ 用户坐标 |
| 选择 | 点击命中 `[id^=elem_]`；Ctrl/Shift 加选；点空白清除 |
| 拖拽 | `pointerdown/move/up`，移动补丁走 `geometry.movePatch`（rect 改 x/y、line 改端点、polygon 改 points）；x 向右递增、y 向下递增 |
| 八手柄缩放 | 手柄带 `data-helper`；`canResize` 排除 line，line 只给端点手柄 |
| 框选 | 覆盖层矩形，`boxIntersects` 判定 |
| 对齐/等宽高/分布 | `geometry.alignRects / sizeRects / distributeRects`，一次 commit |
| 层级 | 上移/下移/置顶/置底，操作 `scada-layer` 子节点顺序 |
| 网格 | `<pattern>` 放 `defs`，节点带 `data-helper`；移动/缩放只在离格点 `SNAP_PX`（屏幕 3px）以内才吸附，否则自由移动，避免小步拖动被吞掉 |
| 适配视图 | `fit()` 按容器与 stage 比例算缩放，改根节点 width/height 不写 style |
| 导入 SVG | `importSvg(xml)`：只接根下可绘制图元，缺 id 补新 id、撞 id 换新，补 `data-title` |
| 工具箱落点 | 新增图元把包围盒左上角统一放在画布 `(0,0)` |

**已知边界**（头注释同步声明）：导入的图元若被包在带 `transform` 的 `<g>` 里，
移动补丁写在局部坐标系，视觉位移会按父级缩放走样；工具箱新建的图元永远是
`scada-layer` 的直接子元素，不受影响。

### 7.5 十二个组件

| 组件 | 职责 |
| --- | --- |
| `SvgCanvas.vue` | 宿主：容器、缩放条、统一接管 canvas hooks 再 emit（ready/selection/commit/change/zoom/remove/duplicate/background） |
| `ToolBox.vue` | 左侧八种图元，点一下在画布 `(0,0)` 新增 |
| `ToolBar.vue` | 撤销/重做、对齐七种（含中心居中）、等宽高三种（等宽/等高/等高等宽）、分布两种、层级、复制粘贴、删除、全选、网格开关/尺寸 |
| `BindingPanel.vue` | 右侧：可折叠「外观」块 + 绑定规则卡片 + 事件区块，三块共用一个纵向滚动容器；点位行带【选点】按钮弹出 `RePointSelector` |
| `EventEditor.vue` | 事件区块：一个触发方式一张卡片，动作可增删/上移下移；写数据按点位类型切固定值/输入框；目标画面来自 `scene.list`，弹窗动作可【预览】 |
| `PropertyPanel.vue` | 外观块内容：静态属性（PROP_META 分组）+ 文本内容 + 图片选择 |
| `ConditionalRow.vue` | 单条条件：算子下拉（按点位类型过滤）+ 值编辑器 + 结果值 |
| `ValueEditor.vue` | 按 `targetType` 切换控件：数字/开关/文本/颜色/枚举 |
| `ImagePicker.vue` | 图片图元：缩略图 + 选择/更换/清除 + `preserveAspectRatio`(stretch/meet)；不提供上传，图片只能从文件列表选；选中后写 `/download?Path=<key>`，画布与预览由全局 axios 拉成 blob 显图，保存时还原成同一条相对地址，**库里不存 base64、不存域名、不存令牌、不存 blob UUID** |
| `ImageValueEditor.vue` | 图片地址值：缩略图按钮 + 弹窗复用 ImagePicker；绑定条件结果 / 兜底值 / 无效值都用它 |
| `MediaPicker.vue` | 选图弹窗：复用媒体库接口列图片对象（`config/media/query`），缩略图同样走 blob，点一下回传 key；需要 `config:media:query` 权限 |
| `RePointSelector`（`src/components/`） | 选点弹窗：选采集器 → 选驱动 → 直连采集器读 tag_tree / 按驱动拉点位 / 关键字搜索；回传 `[采集器]裸tag` + 类型/读写性元数据 |

**图片地址绑定**：条件行的箭头右侧是「命中后写入该属性的原始值」，图片地址属性
（`href`）的 result / default / invalid 都必须是可直接请求的地址（`/download?Path=<key>`
媒体引用、`data:image/…`、`http(s)://` 或站内路径），不能是裸媒体库 key。三处统一走
`ImageValueEditor`：按钮显示缩略图，点开复用 `ImagePicker` 从文件列表选图；
`xlink:href` 只是历史别名，面板不再单独提供。

**图片存相对接口地址，渲染走全局 axios → blob**：`<image href>` / `<img src>` 带不了
自定义请求头，所以不靠浏览器原生请求。`utils/media-url.ts` 用 `api/config.ts` 的 `http`
实例（`mediaApi.download`，`responseType:"blob"`）拉回字节，`URL.createObjectURL`
转成 `blob:` URL 再塞给元素：请求头 `F-User-accountToken`、401 单飞刷新重放、
存储跳转全由拦截器负责，图片与普通接口同一套鉴权，**不使用下载 Cookie**。
`/download` 有两种字节出口：配了浏览器可达的 `RUSTFS.publicEndpoint` 时 302 预签名地址；
没配（浏览器与存储不在同一网段）时由 Core 代理字节流，前端无需区分——两者都是
一次带令牌的 XHR，拿回的都是 Blob。

双向映射是这一层的核心：

- `key → blob URL`（`blobCache`）：同一张图只拉一次，画面 / 缩略图 / 面板预览共用缓存；
  在飞请求也合并（`blobInflight`），首屏多张图引用同一 key 不会重复拉。
- `blob URL → key`（`keyOfBlob`）：面板回显走 `displayHrefOf()`，入库走
  `storeMediaHrefs()`，两者靠它把 `blob:http://…` 还原成相对 `/download?Path=<key>`。
  少了这一层就会把临时 blob 地址存进库。

加载时机：编辑器 `canvas.load()` / 导入图元、运行页 `binding-runner.mount()`、
选图回填 `writeMediaHref()` 之后都调 `loadMediaImages()`；并发上限 6，单张失败保持
透明占位（`data:image/gif;base64,…`），不拖垮整幅画面。blob URL 随页面存活，
不做主动 revoke——同一张图可能被多个画面共用，提前释放会打裂别人的图。

**DOM 上永远不出现 `/download`**：`<image>` 带不了令牌，浏览器原生请求它只会拿 401；
同一个 key 被多个图元引用时，每个图元还会各白发一次。所以 `loadMediaImages()` 会先
**同步**把整棵子树的媒体图片换成透明占位、并把 key 记到 `data-media-key`，再进并发池
拉 blob。`writeMediaHref()` 同样只写占位 / blob，不再写 `/download`。

`canvas.serialize()` 在 clone 上跑 `storeMediaHrefs()`：按 `data-media-key` 把
blob / 占位还原成相对 `/download?Path=<key>`，同时删掉这个临时属性，库里因此没有
域名、端口、令牌、blob UUID。`canvas.attrMap` / `attrOf` 也跳过 `data-media-key`，
面板与 undo 快照看不到它。

**运行页同样不改写 SVG**：`POST /config/scada/scene/content` 返回的 `svgXml` 原样就是
`/download?Path=<key>`，后端不换票、不拼签名；`binding-runner.mount()` 只调
`loadMediaImages()`，把占位换成 blob 显示。

- **为什么库里不存 blob / 直读链接**：blob UUID 出了页面就失效，直读链接换域名、
  换端口、轮换密钥都会让历史画面裂图；存接口地址，换部署不用改库。
- **CORS 是硬前提**：Core 预检要放行 `F-User-accountToken`；若走 302 直连存储，
  存储目标还要返回 `Access-Control-Allow-Origin` 且预检回显该请求头。
  浏览器与存储跨网段时不要填 `publicEndpoint`：Core 代理字节流只要求 Core 可达，
  不再依赖浏览器能访问存储地址（否则表现是图片全空白、控制台一片 CORS/超时）。
- **导出文件**：`canvas.exportXml()` 先把 blob / 占位还原成媒体库地址，再补完整
  origin，导出的 SVG 在别的机器打开也能拼出链接。
- **手输地址照旧可用**：`http(s)://`、`data:image/…`、站内路径原样使用，不走 blob。
- **老画面自动迁移**：带域名 / 端口的旧 `/download` 地址，序列化时由 `storeMediaHrefs`
  收成相对 `/download?Path=`，下次保存就完成迁移。`app:` 引用与 `/raw`、`/hrefs`
  已整体删除，不再发任何换票请求。

**选点流程**：绑定卡片里点【选点】→ 弹窗默认定位当前 tag 的采集器 →
选驱动或点左树或搜关键字 → 确认后：

1. 绑定 tag 写成 `[采集器标识]裸tag`；
2. 采集器返回的 `Value_Type` / `RW_Cancel` 归一成 `int|float|bool|string` / `read|write|readwrite`
   并入编辑器本地元信息（`store.upsertPointMeta`），保存时随 `binding.points` 落库；
3. 弹窗数据全部来自采集器自身接口，不经 Core；短令牌由
   `collectorPool` 向 Core 换取并在池内缓存。

**设计取舍**：不设独立「图元属性」面板。外观并入绑定面板顶部可折叠区块——
现场改一个图元时，"外观 + 规则"在同一栏内看完，不用来回切标签。

**布局**：`edit/index.vue` 用 Element Plus `el-splitter` 分三栏——左工具箱（默认
76px，可拖 64–240px）、中画布（最小 320px）、右绑定/属性面板（默认 336px，可拖
280–560px）。栏宽只是编辑视图状态，不写入画面内容。

### 7.6 编辑页流程（`edit/index.vue`）

**boot()**

1. 等 `SvgCanvas` ready（5s 超时保护）；
2. `id>0` → `content({id})`；否则 `sceneCode` → `content({sceneCode})`；
   失败且带 `projectId` → `resetScene()` 按新建处理；
3. `canvas.load(stage, pendingSvg)`；
4. `store.setElementIds(canvas.getIds())`，`history.reset(快照)`；
5. 新建时 `markClean()`；`canvas.fit()`。

**save(silent)**

```ts
errorCount > 0 → 抽屉 + 拒绝
scene.save({ id?, projectId, sceneCode, sceneName, stageWidth, stageHeight,
             bgColor, svgXml: canvas.serialize(), binding, changeNote })
→ setMeta({ id, versionNo, status: created ? "draft" : 原状态 })
→ markClean() + history.push("保存")
→ 新建时 router.replace({ query: { id } })   // 回写地址栏，刷新不丢
```

**publish / rollback / preview**：发布前先 save；预览先 save，再在框架标签栏里
打开一个「预览 · 画面名」标签 `/scada/preview/<画面编码>`（不再 `window.open`
浏览器新标签，也不是弹窗；不同画面各开一个标签，互不替换）。

**快捷键**：Ctrl+S 任何位置生效；其余先过 `isTyping`（输入框内不劫持）：
Ctrl+Z / Ctrl+Shift+Z / Ctrl+Y / C / V / D / A / 0（适配）、Delete/Backspace、
Esc（取消选择）、方向键 nudge（Shift ×10）。

**离开守卫**：`onBeforeRouteLeave` 三态——确认=保存并离开 / 取消=放弃 / 关闭=留下；
另有 `beforeunload` 兜底。

### 7.7 一次操作 = 一次 commit

所有改动画布的操作（拖拽、缩放、对齐、层级、粘贴、删除、导入）在结束回调里
统一走 `onCommit(label)`：

```
syncPointRefs() → history.push(label, 快照) → markDirty() → setElementIds() → 同步工具栏
```

新增代码若绕开 `onCommit`，撤销栈与工具栏状态就会不同步。

---

## 8. 运行时（`runtime/` + `view/`）

### 8.1 生命周期

`BindingRunner`（`runtime/binding-runner.ts`）的公开方法就是全部接口：

```
constructor({ binding, onAction?, onIssue? })
                              staleTimeoutMs / batchFlushMs 写在 binding.runtime 里
tags()                        → 绑定里出现的全部 TAG（去重），给 point-source 预订阅
mount(rawSvg, container)      → 净化 + innerHTML 挂载，返回净化日志
setPacks(list: PointPack[])   → 灌入整包数据（含质量码/时间）
setRawValues(batch)           → 采集器裸值入口（WS 推送），内部合成 PointPack
reset() / dispose()           → 清状态 / 解绑定时器与监听
```

`view/index.vue` 的装配顺序（`attachSceneRuntime()`）：

```
1. buildPointDict(content)     由画面自带 binding.points 建运行时字典
                               （key 恒为裸 tag；归属采集器优先取 `[采集器]` 前缀）
2. new BindingRunner(...)       onValues → runner.setRawValues；onLink → 刷新连接状态
3. runner.mount(svgXml, 容器)   净化 + 挂载，事件代理同时生效
4. await pointSource.start(...) collectors() → setRoutes → subscribe，顺序不能乱
5. source.links()              顶部提示条与「重连」按钮
```

弹窗画面走同一个函数，只是 `ownerId`、容器与动作宿主不同。

`start()` 是异步的，内部先 `await collectorPool.collectors()` 在池子里建出
`CollectorLink`，再 `setRoutes` 与 `subscribe`。**没拉实例列表就订阅**时，池子
找不到任何连接，`subscribe` 会静默跳过——页面不报错，实时值也永远不显示。

首屏值不在装配阶段灌：WS 连上后**第一帧就是订阅点位的全量当前值快照**，由
`CollectorLink.onMessage()` 同一套逻辑分发给订阅者，之后再推变化帧；不再额外
`POST /point/read/value` 取初值（重连同样会重发一份最新快照）。

### 8.2 point-source：令牌与订阅

`CollectorPointSource`（`runtime/point-source.ts`）把本项目的数据通道翻译成
v2 文档的 `PointDataSource` 接口：

- **前置：`collectors()` 必须先跑**：池子的实例列表、`fallbackId`、`CollectorLink`
  都在 `collectorPool.collectors()` 里建。`start()` 已内置 `await`，任何新页面
  接数据源时也必须走这一步；
- **按 tag 前缀分组**：`[采集器标识]` 里的值决定连哪一台采集器，没有前缀才回落
  `binding.points[].collectorId`；两者都没有的点位进 `missing` 列表（页面与控制台告警）；
- **令牌链**：`scadaApi.collector.token(collectorId)` 拿短令牌，WS 直连采集器。
  前端**从不**接触 AK/SK，也**不调用**采集器的 `/auth/refresh-token`
  （长换短一律由 Core 走 `/internal/issue-token`）；
- **订阅格式**：一条 WS，首帧全量快照 + 后续变化帧，帧内是采集器
  `model.Value_type` 数组；适配器只取 `Tag`/`Value`（Msg/Time 不参与渲染），
  合成 `PointPack`（质量码 ok、时间取到达时刻）；
- **写值**：`write(tag, value)` 按 `binding.points[].accessMode` 判断是否放行
  （`read` 或缺省直接拒绝），类型按 `WRITE_TYPE` 映射为采集器要求的 `int64/float64/bool/string`；
- **断链退避**：`links()` 暴露每条连接状态，`retry()` 手动重连；页面顶部据此显示
  「数据源不可达」；
- **断线清值**：`downAll()` 判定本画面依赖的实例是否全部 `down`，页面据此
  `runner.reset()` 回退 `invalid ?? default`——值帧只在变化时推（首帧是全量快照），
  协议层 ping 不携带值，所以断线只能靠连接状态判断，不能靠“多久没更新”。

换成 Core SSE / MQTT 时，只需要另写一个同接口的类，runner 不认识数据来源。

### 8.3 binding-runner 求值顺序

每次收到批量值：

```
① 同 tick 合并（batchFlushMs，默认 100ms）
② 逐条绑定：enabled 过滤 → 无效判定 → resolveBinding（条件/calc/format）
③ 与"上次写进 DOM 的字符串"比对，不变则跳过
④ setAttribute（text 属性写 textContent）
⑤ 过期扫描（staleTimeoutMs，默认 0 = 关闭，不启动定时器）
```

第 ⑤ 步默认关闭的原因：值帧只在**变化时**推（首帧是全量快照），协议层 ping 保活
不携带值，稳定不动的点位本来就不会有新推送，按时间判过期会把正常值误判成过期
并回退 `default`（表现为“值闪一下变回 0”）。

断线兜底改由连接状态负责：`point-source.downAll()` → `runner.reset()`，只清空
真正断掉的实例下的点位，没有“无变化即过期”的误伤。

### 8.4 事件代理与六种动作

事件不绑定在单个元素上，而是挂在根节点做代理（`click` / `dblclick` / `contextmenu`
用 `closest('[id^=elem_]')` 找目标）。动作交给宿主 `onAction`，运行页与弹窗共用
`runtime/action-runner.ts`，两者只各自实现 `ScadaActionHost`（跳转/弹窗/关窗）：

| 动作 | 行为 | 缺参/越界时 |
| --- | --- | --- |
| `writeTag` | 直接下发固定值 | 告警跳过 |
| `confirmWrite` | 弹确认框后下发 | 告警跳过 |
| `promptWrite` | 弹数字输入框（min/max/precision/defaultValue），确认后下发 | 格式/范围不合法就地提示，不写 |
| `openScreen` | 关全部弹窗 → 同步 URL（运行页 `?code=`，预览页 `params.code`）→ 路由 watch 重载 | 未发布/同屏：提示并跳过 |
| `popupPanel` | 压入全局弹窗栈，由 `App.vue` 的 `ScadaPopupHost` 渲染 | 超过 3 层：提示 |
| `closePanel` | 弹窗内关自己那层；整屏画面忽略 | — |

写值前统一过 `pointSource.writable(tag)` 与 `dataTypeOf(tag)`：只读点位拒绝下发，
bool 归一成 `true/false`，int/float 转 number 并按 `precision` 四舍五入。
同一 ownerId + 元素 + tag 的写动作 300ms 内只执行一次，避免双击/连点连发。

事件图元还有悬停反馈（`binding-runner.applyHoverFeedback()`）：向 SVG 注入 `<style>` 与唯一
class，统一 `cursor:pointer!important`（含子元素）；未配 `hovers.color` 时 `filter:brightness(0.82)`
整图变深，配了颜色则用 `feFlood + feComposite(SourceAlpha) + feMerge` 做 40% 罩染。
颜色只收 3/6 位 hex，非法值按默认变深；`<style>`/`<defs>` 随 SVG 一起销毁。

### 8.5 降级与错误标记

| 情况 | 行为 |
| --- | --- |
| 元素在 DOM 里找不到 | `onIssue({level:'warn'})`，跳过该条 |
| 结果类型不符 `targetType` | 回退 `default`，记 warn |
| calc 编译失败 | 回退 `default`，记 warn |
| 点位无数据 / Msg≠ok / 超时 | 走 `invalid ?? default` |
| 配色类属性收到非法颜色 | 写入被拒，保留旧值 |

自检面板（页面侧）消费 `onIssue` 汇总；生产环境默认只打控制台，不打扰运行。

### 8.6 草稿预览与框架标签

`view/index.vue` 的预览态由**路由名**判定（`route.name === 'ScadaPreview'`，兼容旧链接的
`?preview=1`）：

- `scene.content` 全部带 `preview: true`（含弹窗预览的递归调用）；
- 跳过 `loadOptions()`，顶部下拉换成「预览」标签 + 画面名；
- 单画面回退逻辑（`options.length === 1`）仅非预览时生效。

侧边栏**只有「画面管理」「采集器实例」**两项：编辑器、预览、运行页都不进菜单，
一律从画面管理列表进入，标签标题统一是「{画面名}-编辑」「{画面名}-预览」。

入口集中在 `utils/open-tab.ts`：

| 函数 | 标签 | 说明 |
| --- | --- | --- |
| `openSceneEditor()` | 每个画面一个 | 标签 path = `/scada/edit/<target>`，同画面复用（store 按 name + params 去重） |
| `openScenePreview()` | 每个画面一个 | 标签 path = `/scada/preview/<sceneCode>`，同画面复用 |
| `retargetSceneEditor()` | 只改当前这一条 | 新建时纠正了非法编码，保存成功后把这条标签 + 地址栏挪到新路径 |
| `setSceneTabTitle()` | 改当前标签标题 | 只按 `path` 改 `multiTags` 里那一条，不动 `route.meta` |

几条硬性约束（都是踩过的坑）：

- **编辑、预览都可以多开**：两者的标签各按 `path`（= 画面标识）唯一，互不覆盖。
  编辑器 store 是全局单例，切标签会重挂并重新 `boot()` 拉取，`lay-content` 的
  `:key="fullPath"` 保证路径变了就换实例；有未保存改动时靠 `onBeforeRouteLeave`
  的脏检查兜底（保存并离开 / 放弃），不会静默丢画布。
- **页面内 `router.push` 不会建标签**：lay-tag 只在点侧边栏菜单时通过
  `changLayoutRoute` 自动加标签，所以必须手动 `handleTags("push", ...)`；
  推进去的 `meta` 不能带 `showLink`，否则 store 直接拒绝添加。
- **两条路由都配 `showLink: false`**：除了隐藏菜单，还让 `useTag.conditionHandle`
  从「只按 `route.name`」切换成「按 `params`/`query` 严格匹配」——同 name 的多个
  标签只有当前那个高亮。若两条同名路由都进菜单（如以前 `/scada/view` 与预览共用
  `ScadaView`），就会出现两个标签同时亮。
- **标识走路径参数**（`/scada/edit/:target?`、`/scada/preview/:code`）：标签 `path`
  因此天然唯一。`deleteDynamicTag` 靠 `item.path === route.path` 判断关的是不是
  当前页，path 撞车时关后台标签会被当成关当前标签而跳页；参数值都是字符串。
- **点标签时 `tagOnClick` 优先用 `query` 导航并丢掉 `params`**：所以新建画面的
  编辑标签在 query 里冗余一份 `sceneCode`，编辑器 `boot()` 也保留 `query.id` /
  `query.sceneCode` 回落，旧链接 `/scada/edit?id=1` 同样靠这个兼容。
- **刷新后标题靠页面补**：`MultiTagsCache:false`，F5 会按路由 meta 重建标签
  （标题只有「编辑组态」「查看组态」），编辑页 `watch(store.meta.sceneName)`、
  预览页 `watch(meta.name)` 拿到真实画面名后调用 `setSceneTabTitle()` 改回来。
- `/scada/view` 与 `/scada/preview/:code` 共用同一页面组件，互切时组件会复用，
  `view/index.vue` 里 `watch(route.fullPath)` 重新 `boot()` 装载。
- 正式投屏不走标签栏：直接访问 `/scada/view?code=xxx`（不带 code 则出已发布画面下拉）。

### 8.7 净化（`sanitize.ts`）

画面 SVG 允许导入，不能假设干净。白名单减法：

- 删标签：`script` / `foreignObject` / `iframe` / `object` / `embed`；
- 删属性：所有 `on*`；
- 删协议：`javascript:`；
- 删值：`style` 里的 `expression()`。

编辑器与运行页共用同一份清洗函数，保证「编辑器里能打开 = 运行页也能打开」。

---

## 9. 接口与权限总表

### 9.1 API（`scadaApi`，全部 POST + JSON，前缀 `/config/scada`）

| 组 | 方法 |
| --- | --- |
| project | `list` / `save` / `del` |
| scene | `list` / `published` / `content` / `save` / `copy` / `del` / `publish` / `offline` / `versions` / `rollback` |
| collector | `list` / `token` / `query` / `add` / `update` / `del` / `test` |

分页约定：`page>0 && pageSize>0` 才分页，`page:0/pageSize:0` 取全量；
列表统一返回 `{ list, total }`（`ScadaPage<T>`）。

### 9.2 权限码（20 条，`deploy/iot-core-server.sql` §B）

```
scada:project:list  scada:project:save  scada:project:del
scada:scene:list    scada:scene:published  scada:scene:content
scada:scene:save    scada:scene:copy       scada:scene:del
scada:scene:publish scada:scene:offline    scada:scene:versions
scada:scene:rollback
scada:collector:list    scada:collector:token    scada:collector:query
scada:collector:add     scada:collector:update   scada:collector:del
scada:collector:test
```

### 9.3 页面 → 权限映射

| 页面 | 按钮级权限 |
| --- | --- |
| screen | `scene:save`（新建）`scene:del` `scene:publish` `scene:offline` `scene:copy` `project:save` `project:del` |
| edit | `scene:save` `scene:publish` `scene:versions` `scene:rollback` |
| view | `scene:content` |
| collector | `collector:query/add/update/del/test` |

菜单对所有登录用户可见，按钮用 `v-perms` / `hasPerms`（`@/utils/auth`）控制。

---

## 10. 故障排查

| 现象 | 先查 | 常见原因 |
| --- | --- | --- |
| 运行页 404 | `scene.status` | 画面没发布 / 已下线；content 未带 preview |
| 画面空白但有值 | 浏览器控制台 | `viewBox` 与 stage 尺寸不一致；净化删掉了根节点 |
| 运行页不改颜色 | `binding.prop` | 绑定 prop 写成了驼峰；`style` 覆盖了属性 |
| 全部点位不刷新 | 控制台是否有「未找到采集器实例」 | `collectors()` 没跑（`links` 为空，`subscribe` 静默跳过）；或 tag 既无 `[采集器]` 前缀且 `binding.points` 也没有 `collectorId` |
| 单个点位不出值 | 运行页顶部提示条与 `missing` 列表 | 前缀写的采集器标识与实例 `collector_key` 不一致；或画面保存时未刷新 `binding.points` |
| 写值 403 | `access_mode` | 只读点位被 `writable()` 拒绝 |
| 编辑器打开报错 | 网络面板 `scene/content` | id/sceneCode 都不存在；权限不足 |
| 保存被拦 | 问题抽屉 | 校验器 error：类型不符 / 语法错误 / 事件缺参 |
| 保存回 417「画面编码只能包含…」 | `scene_code` 是否中文/空格 | 前端 `utils/scene-key.ts` 与后端同源校验；新建时留空可自动转拼音（GUIDE §2.6） |
| 保存/发布按钮一直置灰 | `canSave` 的依赖收集 | `computed` 里把非响应式 `canvas` 放在 `&&` 最前面会短路，`booting/meta/saving` 未被收集 → 永远缓存 false；必须先读 ref 再判断 canvas（按钮 title 会提示具体卡在哪一步） |
| 预览看不到改动 | 是否先保存 | 预览读出的是**已保存**草稿 |
| 全屏下弹窗看不见 | 弹窗宿主的 Teleport 目标 | `ScadaPopupHost` 必须跟 `document.fullscreenElement`，否则 body 子树不渲染 |
| 撤销后状态错乱 | 是否绕开 `onCommit` | 新操作没走统一提交，历史栈缺记录 |
| 导入 SVG 位移走样 | 图元是否在带 transform 的 `<g>` 里 | canvas.ts 已知边界，先打包再导入 |

---

## 11. 扩展清单

| 想做的事 | 改动点 | 注意 |
| --- | --- | --- |
| 新增可绑定属性 | 只改 `utils/prop-meta.ts`（4.3） | 补 `ENUM_VALUES` / `NUMERIC_PROPS` |
| 新增图元形状 | `edit/factory.ts` + `ToolBox.vue` + `geometry.ts` | `bboxOf/movePatch/sizePatch` 三处都要覆盖 |
| 新增条件算子 | `types/view-config.ts` 的 `ConditionOp` + `evaluate.ts` + `ConditionalRow.vue` | 编辑器与运行时共用同一枚举 |
| 新增事件动作 | `ScadaActionType` + `runtime/action-runner.ts` + `EventEditor.vue` + `validator.ts` | 缺参必须只告警不中断；写值只能走 `CollectorPointSource.write()` |
| 换数据源 | 另写 `PointSource` 同接口类 | runner 不认识数据来源 |
| 新页面 | 挂在 `/scada` 前缀下 | 不收裸路径，避免与框架抢 |
| 新增语言 | `public/locales/<locale>.json` 补 `scada.*` | 键集合必须与 zh-CN 一致 |

---

## 12. 已知边界与文档索引

### 12.1 已知边界

1. **导入图元的 transform 边界**：带 `transform` 的 `<g>` 内图元，移动补丁写在
   局部坐标系，视觉位移按父级缩放走样。工具箱新建的图元不受影响。
2. **工具箱只有八种**：`path` / `group` 只能来自导入的 SVG（没有路径编辑 UI）。
3. **撤销为整幅快照**：栈深 60，超大画面（>500 图元）单条快照可达数百 KB，
   内存占用随栈深线性增长。
4. **绑定只存 `binding_json`**：v4 已 DROP `scene_binding` 派生表，没有跨画面绑定反查；
   想查某点位被谁用了，只能逐幅读取画面正文。
5. **删除是物理删除**：`deleted` 列保留未用，改软删要同时改 scene/del 与列表 SQL。

### 12.2 文档索引

| 文档 | 内容 |
| --- | --- |
| [README.md](./README.md) | 模块索引与页面地图 |
| [edit/README.md](./edit/README.md) | 编辑器：文件分工、画布内核、保存流程 |
| [view/README.md](./view/README.md) | 运行页：装配、预览、全局弹窗 |
| [runtime/README.md](./runtime/README.md) | 运行时：求值、订阅、净化 |
| [screen/README.md](./screen/README.md) | 画面列表与项目管理 |
| [collector/README.md](./collector/README.md) | 采集器实例管理 |
| `doce/组态平台设计文档v2.0.md` | 设计依据（第 5/6/7/9/12/18 章） |

