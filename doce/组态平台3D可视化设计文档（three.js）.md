# 轻量云组态平台 3D 可视化设计文档（Vue3 + three.js + WebGL）

> 文档版本：v1.0（2026-12-05）
> 配套文档：《组态平台设计文档.md》（2D SVG 版，v1.2）
> 适用范围：在现有云组态平台中新增「三维画面」能力，与 2D SVG 组态并列，共用同一套点位（TAG）、同一套条件规则语法、同一套后端与存储。
> 核心技术路线：**前端 Vue 3 + `three.js`（r187）渲染 WebGL 场景；三维场景由 glTF/GLB 模型 + `scene3d.json`（节点与相机配置）+ `binding3d.json`（TAG 绑定规则）三部分组成；运行时按点位值驱动 three.js 对象属性；模型文件复用现有文件服务；点位实时值由采集服务提供。**
> 不含内容：登录、用户、角色、权限（沿用现有系统）；文件/资源表（沿用现有文件表）；采集服务实现（另有独立文档）。
> 命名铁律：**`prop` 一律使用 three.js 暴露的属性路径原名，禁止自创驼峰别名**；`result` / `default` / `invalid` 的输出必须能被该属性的 three.js setter 直接接受，不符合就回退并告警。

---

## 目录

- [第 1 章 定位：2D 与 3D 的关系](#第-1-章-定位2d-与-3d-的关系)
- [第 2 章 总体架构](#第-2-章-总体架构)
- [第 3 章 技术选型与依赖](#第-3-章-技术选型与依赖)
- [第 4 章 three.js 能力全清单](#第-4-章-threejs-能力全清单)
- [第 5 章 三维场景数据模型（scene3d.json）](#第-5-章-三维场景数据模型scene3djson)
- [第 6 章 绑定配置文件（binding3d.json）](#第-6-章-绑定配置文件binding3djson)
- [第 7 章 属性名契约表（严格对齐 three.js）](#第-7-章-属性名契约表严格对齐-threejs)
- [第 8 章 三维编辑器详细设计](#第-8-章-三维编辑器详细设计)
- [第 9 章 三维运行页详细设计](#第-9-章-三维运行页详细设计)
- [第 10 章 MySQL 表设计](#第-10-章-mysql-表设计)
- [第 11 章 后端接口设计](#第-11-章-后端接口设计)
- [第 12 章 前端工程结构](#第-12-章-前端工程结构)
- [第 13 章 画面管理与 2D/3D 统一](#第-13-章-画面管理与-2d3d-统一)
- [第 14 章 校验、安全、性能与踩坑](#第-14-章-校验安全性能与踩坑)
- [第 15 章 扩展预留](#第-15-章-扩展预留)
- [附录 A 完整 scene3d.json 样例](#附录-a-完整-scene3djson-样例)
- [附录 B 完整 binding3d.json 样例](#附录-b-完整-binding3djson-样例)
- [附录 C 关键实现代码](#附录-c-关键实现代码)
- [附录 D three.js 属性 → 参数类型 → 校验规则总表](#附录-d-threejs-属性--参数类型--校验规则总表)
- [附录 E 2D 与 3D 术语/字段对照](#附录-e-2d-与-3d-术语字段对照)

---

## 第 1 章 定位：2D 与 3D 的关系

### 1.1 一句话定位

2D 组态回答"**这面墙上贴什么、每个方块什么颜色**"；3D 组态回答"**这台设备在这个厂房里的哪个位置、它的泵体该不该发红**"。

两者不是替代关系，是同一平台下的两种画面类型：**2D 用 SVG 表达"平面示意"，3D 用 WebGL 表达"空间实体"**。点位来源、绑定规则语法、兜底策略完全一致，只有渲染层和属性名不同。

### 1.2 三类画面共存

| 画面类型 | `scene_type` | 载体 | 渲染方式 | 典型场景 |
|---|---|---|---|---|
| 二维组态 | `2d` | SVG XML + `binding.json` | 原生 DOM + 属性刷新 | 工艺流程图、电气一次图、仪表盘 |
| 三维场景 | `3d` | glTF/GLB + `scene3d.json` + `binding3d.json` | three.js + WebGL | 车间设备状态、管线走向、机房漫游 |
| 二维叠加三维 | `hybrid` | 3D 场景 + 2D HTML 覆盖层 | three.js + CSS2DRenderer | 3D 设备上挂 2D 数据牌 |

> `hybrid` 不是新增一套数据结构，而是"3D 场景里允许挂 `CSS2DObject` 标注"，标注内容仍由 2D 的模板渲染。第一版可以先只做 `2d` 与 `3d`，`hybrid` 作为扩展位保留。

### 1.3 什么时候该用 3D，什么时候不该

**适合 3D**

- 设备有明确空间位置与朝向（泵组、罐区、管廊、机柜列）
- 需要"看起来像现场"给参观/汇报用（数字孪生展示）
- 需要空间关系判断（阀门开闭影响哪条管线）
- 需要漫游/巡航（自动绕场一周）

**不适合 3D**

- 纯逻辑关系、没有物理形态（配电系统图、组织架构、报表看板）→ 用 2D，快 10 倍
- 点位极多（几千个）且都要实时变色 → 3D 的 draw call 与材质切换成本高，用 2D + 分页更稳
- 客户机器是低端一体机/无独显工控机 → 3D 帧率扛不住，用 2D 或降级为静态图

**判断标准（写进产品说明）**：如果一张 2D 图能表达清楚，就不要做 3D。3D 的成本主要不在渲染，在**模型制作**——每个设备都要有人建模、减面、烘焙贴图。

### 1.4 与 2D 文档的衔接点

| 事项 | 2D 文档 | 本文档 | 是否一致 |
|---|---|---|---|
| 点位唯一键 | `tag`（采集服务 `Tag`） | `tag` | 完全一致 |
| 规则语法 | `conditions[]` / `calc` / `default` / `invalid` | 同 | 完全一致 |
| 算子集合 | eq/ne/gt/gte/lt/lte/between/in/nin/isNull/notNull/regex/always | 同 | 完全一致 |
| 属性命名 | SVG 暴露名（`stroke-width`） | three.js 暴露名（`material.color`） | 规则一致，名字不同 |
| 输出校验 | 按 SVG 参数类型 | 按 three.js 属性类型 | 规则一致，类型表不同 |
| 备份/版本 | `scene_version` | `scene_version`（共用表） | 一致 |
| 画面管理 | `scene` 表 | `scene` 表（加 `scene_type`） | 共用 |

> 结论：**后端只加 3 个字段、1 张表**（`scene_type`、`model_manifest`、`camera_preset`，以及 `scene_3d_node` 索引表），其余全部复用。这是把 3D 当成"另一种画面"而不是"另一个系统"的最大收益。

---

## 第 2 章 总体架构

### 2.1 分层图

```
┌──────────────────────────────────────────────────────────┐
│  Vue 3 应用层（SFC + Pinia + Router）                     │
│  画面管理 / 3D 编辑器 / 点位字典 / 3D 运行页              │
└───────────────┬──────────────────────────┬───────────────┘
                │ 命令（add/move/bind）      │ 事件（选中/拾取/就绪）
┌───────────────▼──────────────────────────▼───────────────┐
│  三维运行时（three.js）                                    │
│  Renderer / Scene / Camera / Controls / Loader            │
│  ┌─────────────────┐  ┌──────────────────┐               │
│  │ scene3d.json    │  │ binding3d.json   │               │
│  │ 节点树/相机/灯   │  │ TAG → 属性规则   │               │
│  └─────────────────┘  └──────────────────┘               │
└───────────────┬──────────────────────────────────────────┘
                │ 订阅 TAG / 接收推送
┌───────────────▼──────────────────────────────────────────┐
│  采集服务（外部）：{Tag, Value, Type, Msg, Time}          │
└──────────────────────────────────────────────────────────┘
                ▲
                │ REST
┌───────────────┴──────────────────────────────────────────┐
│  后端：画面 CRUD / 版本 / 绑定汇总 / 模型清单              │
│  MySQL：scene、scene_version、scene_binding、scene_3d_node│
└──────────────────────────────────────────────────────────┘
```

### 2.2 资源构成

一幅 3D 画面由四类资源组成：

1. **模型文件**（`.glb` 为主）：整个厂房或单台设备，存于现有文件服务，返回 URL；
2. **场景配置** `scene3d.json`：节点树的展示态（可见性、位置偏移、材质覆盖）、相机预设、灯光、环境、热点；
3. **绑定配置** `binding3d.json`：节点 id → 属性路径 → TAG 规则；
4. **环境资源**：HDR 环境贴图（`.hdr`）、贴图（`.ktx2`/`.png`）、字体（`.json`，用于 3D 文字）。

> 为什么把"模型"和"配置"分开？模型是美术资产（可能几十 MB），配置是业务资产（几 KB，会频繁改）。分开后：改一个颜色不用重传模型；模型换版本不影响绑定关系（前提是节点 id 稳定）。

### 2.3 一条完整数据流（运行态）

1. 用户打开 3D 画面（按 `scene_code`）；
2. 后端返回 `scene3d.json` + `binding3d.json` + 模型清单（URL 列表）；
3. 前端创建 Renderer/Scene/Camera，加载 GLB，按 `scene3d.json` 应用节点覆盖；
4. 前端解析 `binding3d.json`，收集全部 `tag`；
5. 前端向采集服务 `fetchLatest(tags)` 拿初始值并渲染第一帧；
6. 前端 `subscribe(tags)`，采集服务推送变化；
7. 推送到达 → 按 100ms 批量合并 → 逐条求值 → 写 three.js 属性；
8. 只在"有属性变化"时请求下一帧（按需渲染），静止时 GPU 空转接近 0。

### 2.4 一条完整编辑流（编辑态）

1. 新建 3D 画面，选择基础模型（上传 GLB 或从模型库选）；
2. 编辑器加载模型，左侧出现节点树；
3. 点选节点 → 右侧属性面板 → 改位置/旋转/缩放/材质；
4. 切到"绑定"页签 → 选属性 → 选 TAG → 配条件 → 试算预览；
5. 设相机预设（默认视角、各设备特写）；
6. 保存：`scene3d.json` + `binding3d.json` + 模型引用一次性提交；
7. 后端落库并生成版本快照。

---

## 第 3 章 技术选型与依赖

### 3.1 前端

| 类别 | 选型 | 版本/说明 |
|---|---|---|
| 框架 | Vue 3（Composition API，`<script setup>`） | 与 2D 文档一致 |
| 语言 | TypeScript | 强烈建议（three.js 类型定义完善，能挡住大半属性名写错） |
| 3D 引擎 | `three` | **r187（`three@0.187.0`）**，2026-10-30 发布 |
| 扩展模块 | `three/addons/*` | 官方 addons 路径，不要写 `three/examples/jsm/*`（bundler 下用 addons 别名更稳） |
| 状态管理 | Pinia | 编辑器状态、选中节点、绑定配置 |
| UI 库 | Element Plus / Ant Design Vue | 面板、树、表格、取色器 |
| 构建 | Vite | three 是 ESM 包，Vite 开箱可用 |
| 打包优化 | `vite-plugin-glsl`（可选） | 自定义 shader 时用 |

```bash
npm install three@0.187.0
# 类型（three 自带 d.ts，一般不需要额外装）
```

```ts
import * as THREE from 'three'
import { OrbitControls } from 'three/addons/controls/OrbitControls.js'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import { DRACOLoader } from 'three/addons/loaders/DRACOLoader.js'
import { TransformControls } from 'three/addons/controls/TransformControls.js'
```

### 3.2 渲染器选择：WebGL 还是 WebGPU

| 维度 | `WebGLRenderer` | `WebGPURenderer` |
|---|---|---|
| 导入 | `import * as THREE from 'three'` | `import * as THREE from 'three/webgpu'` |
| 兼容性 | 几乎所有浏览器 | Chrome/Edge 113+、Safari 18+，工控机旧版不可用 |
| 成熟度 | 十几年积累，生态完整 | 新，TSL 节点材质体系 |
| 初始化 | 同步 | `await renderer.init()` |
| 建议 | **本项目默认选它** | 只在需要计算着色器/大量实例时评估 |

> 结论：**默认 WebGLRenderer**。理由很实际——工业现场的浏览器版本不可控，WebGPU 一旦不支持就是白屏。r187 的 WebGL 路径功能完整，性能足够跑几十万三角面。

### 3.3 关键依赖边界

- **three.js 只负责渲染**，不负责"设备模型/业务状态"——节点 id、TAG、规则全部由我们自己的 `scene3d.json` / `binding3d.json` 定义；
- 运行页**必须加载 three.js**（与 2D 不同，2D 运行页可以不加载 svg.js，3D 没有原生替代品）；
- 编辑器与运行页共用同一份 `scene3d.json`，保证"编辑所见 = 运行所得"；
- 模型里**不写业务数据**（不要把 TAG 写进 glTF 的 `extras` 当唯一来源），业务数据只存在 `binding3d.json`。

### 3.4 为什么不用 Babylon.js / PlayCanvas

| 引擎 | 优势 | 为什么不选 |
|---|---|---|
| three.js | 生态最大、addons 全、文档全、周下载量 1200 万级 | 选中 |
| Babylon.js | 引擎完整度高、自带编辑器、物理完善 | 包体大、API 体系自成一派、Vue 集成资料少 |
| PlayCanvas | 自带可视化编辑器、Web 优先 | 强绑定其云编辑器，私有化部署麻烦 |
| Cesium | 地理坐标系强 | 针对 GIS 大场景，工业厂房用不上，且学习曲线陡 |

> 选型理由和 2D 选 svg.js 一样：**生态最大、遇到问题能搜到答案**。

---

## 第 4 章 three.js 能力全清单

> 本章的目的和 2D 文档第 16 章一样：**先搞清楚引擎给了什么，再决定自己写什么**。列出的都是 r187 真实存在的类与方法。清单按"对象"组织，配置里能当 `prop` 用的，只有第 7 章列出的那些属性路径。

### 4.1 渲染器（Renderer）

#### 4.1.1 构造参数

```ts
const renderer = new THREE.WebGLRenderer({
  canvas,               // 可复用已有 canvas
  antialias: true,      // MSAA 抗锯齿，工业线条必需
  alpha: false,         // 背景透明（叠加 HTML 时开）
  premultipliedAlpha: true,
  preserveDrawingBuffer: false,  // 截图需要时开 true（有性能损耗）
  powerPreference: 'high-performance',  // 独显优先
  failIfMajorPerformanceCaveat: false,
  stencil: true,
  depth: true,
  logarithmicDepthBuffer: false  // 超大场景 z-fighting 时开
})
```

#### 4.1.2 核心属性

| 属性 | 类型 | 说明 |
|---|---|---|
| `outputColorSpace` | `SRGBColorSpace` | r152 后默认 sRGB，**不要再手动 gamma** |
| `toneMapping` | `NoToneMapping` / `ACESFilmicToneMapping` / `AgXToneMapping` / `NeutralToneMapping` / `ReinhardToneMapping` / `CineonToneMapping` / `LinearToneMapping` | 色调映射 |
| `toneMappingExposure` | number | 曝光，工业场景常用 0.8~1.2 |
| `shadowMap.enabled` | boolean | 阴影总开关 |
| `shadowMap.type` | `BasicShadowMap` / `PCFShadowMap` / `PCFSoftShadowMap` / `VSMShadowMap` | 阴影算法 |
| `shadowMap.autoUpdate` | boolean | 静态场景可关掉省性能 |
| `pixelRatio` | number | 通过 `setPixelRatio()` 设置，**上限建议 2** |
| `size` | `{width, height}` | 通过 `setSize()` |
| `info.render.calls` | number | 只读：本帧 draw call 数 |
| `info.render.triangles` | number | 只读：本帧三角面数 |
| `info.memory.geometries` | number | 只读：geometry 数量（查泄漏） |
| `info.memory.textures` | number | 只读：纹理数量（查泄漏） |
| `capabilities.maxTextureSize` | number | 只读：显卡最大纹理 |
| `xr.enabled` | boolean | WebXR（VR/AR） |
| `localClippingEnabled` | boolean | 局部裁剪平面 |

#### 4.1.3 核心方法

| 方法 | 说明 |
|---|---|
| `render(scene, camera)` | 渲染一帧 |
| `setSize(w, h, updateStyle?)` | 设置画布尺寸 |
| `setPixelRatio(r)` | 像素比 |
| `setClearColor(color, alpha?)` | 清屏色 |
| `setScissor` / `setScissorTest` | 裁剪区域（分屏渲染用） |
| `setViewport` | 视口 |
| `setAnimationLoop(fn)` | **推荐**的循环方式，`fn` 为 `null` 时停止；兼容 XR |
| `compile(scene, camera)` | 预编译 shader，消除首帧卡顿（**工业大屏必用**） |
| `dispose()` | 释放渲染器 |
| `readRenderTargetPixels()` | 读像素（拾取/截图） |
| `getRenderTarget()` / `setRenderTarget()` | 渲染到贴图（小地图、监控画面） |
| `clear()` / `clearDepth()` / `clearColor()` | 清理 |
| `getContext()` | 拿 WebGL 上下文 |

> **按需渲染**：不用 `setAnimationLoop` 常驻，而是"属性变化 → `requestRender()` → 渲一帧然后停"。静止时 GPU 占用接近 0，这对 7×24 挂机的大屏是硬需求。

### 4.2 场景图（Object3D）

所有可见对象都继承 `Object3D`，这是"统一 API"的来源。

#### 4.2.1 属性

| 属性 | 类型 | 说明 |
|---|---|---|
| `name` | string | 节点名（**我们用它做 `nodeId` 的载体**） |
| `uuid` | string | three 自动生成的唯一 id（重载模型会变，**不能当业务主键**） |
| `id` | number | 运行时自增，会话级，不能持久化 |
| `position` | `Vector3` | 局部坐标 `(x, y, z)` |
| `rotation` | `Euler` | 欧拉角，单位**弧度**，`order` 默认 `XYZ` |
| `quaternion` | `Quaternion` | 四元数，与 `rotation` 联动 |
| `scale` | `Vector3` | 缩放 |
| `up` | `Vector3` | 上方向，`lookAt` 用 |
| `visible` | boolean | 显隐 |
| `castShadow` | boolean | 投射阴影 |
| `receiveShadow` | boolean | 接收阴影 |
| `frustumCulled` | boolean | 视锥剔除（就地动画的对象可关） |
| `renderOrder` | number | 渲染顺序（透明物体排序用） |
| `matrixAutoUpdate` | boolean | 自动更新矩阵（静态物体可关，省 CPU） |
| `matrixWorldAutoUpdate` | boolean | 世界矩阵自动更新 |
| `layers` | `Layers` | 图层掩码（相机与射线可分层） |
| `userData` | object | **任意业务数据挂载点**（我们存节点元信息） |
| `children` | `Object3D[]` | 子节点 |
| `parent` | `Object3D \| null` | 父节点 |
| `animations` | `AnimationClip[]` | 该节点的动画剪辑（GLTF 加载后存在根上） |
| `material` / `geometry` | 依赖子类 | `Mesh` 才有 |
| `isMesh` / `isGroup` / `isLight` / `isCamera` | boolean | 类型判断 |

#### 4.2.2 方法

| 分类 | 方法 |
|---|---|
| 层级 | `add(obj)`、`remove(obj)`、`attach(obj)`（保持世界变换）、`detach(obj)`、`clear()` |
| 查找 | `getObjectByName(name)`、`getObjectById(id)`、`getObjectByProperty(k, v)` |
| 遍历 | `traverse(fn)`、`traverseVisible(fn)`、`traverseAncestors(fn)` |
| 变换 | `lookAt(v)`、`translateX/Y/Z(d)`、`rotateX/Y/Z(rad)`、`rotateOnAxis(axis, ang)`、`rotateOnWorldAxis`、`applyMatrix4(m)`、`applyQuaternion(q)` |
| 坐标 | `localToWorld(v)`、`worldToLocal(v)`、`getWorldPosition(v)`、`getWorldQuaternion(v)`、`getWorldScale(v)`、`getWorldDirection(v)` |
| 矩阵 | `updateMatrix()`、`updateMatrixWorld(force)`、`updateWorldMatrix(u, c)` |
| 复制 | `clone(deep)`、`copy(obj, deep)` |
| 事件 | `addEventListener`、`removeEventListener`、`dispatchEvent` |
| 射线 | `raycast(raycaster, intersects)`（子类实现） |
| 资源 | `dispose()`（部分子类有） |

> 场景图的两个坑：① `attach` 会保留世界位置，`add` 不会（父节点有变换时位置会跳）；② `matrixAutoUpdate = false` 后必须手动 `updateMatrix()`，否则改了 position 不生效。

### 4.3 内置几何体（Geometry）

| 几何体 | 构造参数（摘要） | 典型用途 |
|---|---|---|
| `BoxGeometry` | `(w, h, d, wSeg, hSeg, dSeg)` | 机柜、箱子、墙体 |
| `SphereGeometry` | `(r, wSeg, hSeg, phiStart, phiLen, thetaStart, thetaLen)` | 球罐、指示灯 |
| `CylinderGeometry` | `(rTop, rBottom, h, radialSeg, hSeg, openEnded)` | 管道、立柱、罐体 |
| `ConeGeometry` | `(r, h, radialSeg)` | 锥形罐、箭头 |
| `TorusGeometry` | `(r, tube, radialSeg, tubularSeg, arc)` | 环、法兰 |
| `TorusKnotGeometry` | `(r, tube, tubularSeg, radialSeg, p, q)` | 装饰 |
| `PlaneGeometry` | `(w, h, wSeg, hSeg)` | 地面、屏幕、看板 |
| `CircleGeometry` | `(r, seg, thetaStart, thetaLen)` | 圆盘、底座 |
| `RingGeometry` | `(innerR, outerR, thetaSeg, phiSeg)` | 环状指示、液位圈 |
| `CapsuleGeometry` | `(r, len, capSeg, radialSeg)` | 罐体圆角、胶囊灯 |
| `LatheGeometry` | `(points[], seg, phiStart, phiLen)` | **旋转体：罐、阀体、碗** |
| `TubeGeometry` | `(path, tubularSeg, r, radialSeg, closed)` | **管道/线缆（沿曲线）** |
| `ExtrudeGeometry` | `(shapes, {depth, bevelEnabled…})` | 拉伸文字、异形板 |
| `ShapeGeometry` | `(shapes, curveSegments)` | 平面异形 |
| `TextGeometry`（addon） | `(text, {font, size, height, …})` | 3D 文字（需 `FontLoader` 加载 typeface.json） |
| `PolyhedronGeometry` | `(vertices, indices, r, detail)` | 多面体基类 |
| `IcosahedronGeometry` | `(r, detail)` | 球罐替代、低面球 |
| `OctahedronGeometry` | `(r, detail)` | 装饰 |
| `TetrahedronGeometry` | `(r, detail)` | 装饰 |
| `DodecahedronGeometry` | `(r, detail)` | 装饰 |
| `EdgesGeometry` | `(geometry, thresholdAngle)` | **提取棱线（工业线条风）** |
| `WireframeGeometry` | `(geometry)` | 线框 |
| `BufferGeometry` | 手写 `BufferAttribute` | 自定义网格、点云基线 |
| `InstancedMesh` | `(geometry, material, count)` | **大量同类设备（阀门×200）必用** |
| `BatchedMesh` | 多几何合并批次 | 多材质合批（较新，r16x+） |

每条几何体都可读：`attributes.position`、`attributes.normal`、`attributes.uv`、`index`、`boundingBox`、`boundingSphere`，并支持 `computeBoundingBox()`、`computeVertexNormals()`、`center()`、`translate()`、`rotateX()`、`scale()`、`dispose()`。

### 4.4 材质（Material）

| 材质 | 关键参数 | 用途 |
|---|---|---|
| `MeshBasicMaterial` | `color`、`map`、`transparent`、`opacity`、`wireframe`、`side` | 不受光，做 HUD、示意色块（**绑定变色最省性能**） |
| `MeshLambertMaterial` | `color`、`emissive`、`map` | 廉价漫反射，旧设备兼容好 |
| `MeshPhongMaterial` | `color`、`specular`、`shininess`、`emissive` | 有高光的塑料/漆面 |
| `MeshStandardMaterial` | `color`、`roughness`、`metalness`、`emissive`、`emissiveIntensity`、`map`、`normalMap`、`aoMap`、`roughnessMap`、`metalnessMap`、`envMap`、`envMapIntensity`、`alphaMap`、`transparent`、`opacity` | **主力材质**，PBR，金属设备首选 |
| `MeshPhysicalMaterial` | 继承 Standard + `clearcoat`、`transmission`、`thickness`、`ior`、`sheen`、`iridescence`、`anisotropy` | 玻璃、水面、透明罩 |
| `MeshToonMaterial` | `color`、`gradientMap` | 卡通/简笔风 |
| `MeshNormalMaterial` | — | 调试法线 |
| `MeshMatcapMaterial` | `matcap` | 快速好看，无需灯光 |
| `MeshDepthMaterial` | — | 深度（阴影、后期） |
| `MeshDistanceMaterial` | — | 点光阴影 |
| `ShadowMaterial` | `opacity` | 只显示阴影的"影子地面" |
| `LineBasicMaterial` | `color`、`linewidth`（多数平台无效）、`dashed` | 管线线条 |
| `LineDashedMaterial` | `dashSize`、`gapSize`、`scale` | 虚线（需 `computeLineDistances()`） |
| `PointsMaterial` | `size`、`sizeAttenuation`、`map`、`vertexColors` | 点云、粒子 |
| `SpriteMaterial` | `map`、`color`、`sizeAttenuation`、`depthTest` | 图标、标注气泡 |
| `ShaderMaterial` | `uniforms`、`vertexShader`、`fragmentShader` | 自定义效果（流动、扫描） |
| `RawShaderMaterial` | 同上，不加内置前缀 | 完全自定义 |

所有材质共有属性：`visible`、`opacity`、`transparent`、`alphaTest`、`side`（`FrontSide`/`BackSide`/`DoubleSide`）、`depthTest`、`depthWrite`、`blending`、`blendSrc`、`blendDst`、`polygonOffset`、`clippingPlanes`、`toneMapped`、`needsUpdate`。

**绑定最常用的 4 个**：`material.color`、`material.emissive`、`material.opacity`、`material.emissiveIntensity`。

### 4.5 灯光（Light）

| 灯光 | 关键参数 | 说明 |
|---|---|---|
| `AmbientLight` | `color`、`intensity` | 全局均匀光，无方向无阴影 |
| `HemisphereLight` | `skyColor`、`groundColor`、`intensity` | 天光/地光，厂房常用 |
| `DirectionalLight` | `color`、`intensity`、`position`、`target`、`castShadow`、`shadow.camera.*`、`shadow.mapSize` | 平行光（太阳），单方向阴影 |
| `PointLight` | `color`、`intensity`、`distance`、`decay`、`power` | 点光（灯泡） |
| `SpotLight` | `color`、`intensity`、`distance`、`angle`、`penumbra`、`decay`、`target` | 聚光（射灯、警示） |
| `RectAreaLight` | `color`、`intensity`、`width`、`height` | 面光（需 `RectAreaLightUniformsLib.init()`） |
| `LightProbe` | `sh` | 光照探针（IBL 轻量替代） |
| `AmbientLightProbe` | `sh` | 环境探针 |
| `HemisphereLightProbe` | `sh` | — |

> r155+ 之后灯光默认使用**物理正确单位**（`useLegacyLights = false`），`intensity` 的含义变了：点光/聚光需要更大数值。老工程升级时会"突然变暗"，这是最常见的一个坑。

### 4.6 相机（Camera）

| 相机 | 关键参数 | 用途 |
|---|---|---|
| `PerspectiveCamera` | `fov`、`aspect`、`near`、`far`、`position`、`lookAt` | 透视，默认选择 |
| `OrthographicCamera` | `left/right/top/bottom`、`near/far`、`zoom` | 正交，等距视图（设备布置图） |
| `ArrayCamera` | `cameras[]` | 分屏（多视角监控） |
| `CubeCamera` | `near`、`far`、`renderTarget` | 环境反射（实时镜面） |
| `StereoCamera` | — | VR 双目 |

`near` / `far` 的比例决定深度精度：**`near` 不要小于 0.1，`far` 不要大于场景尺寸的 3 倍**，否则远景闪烁（z-fighting）。

### 4.7 控制器（addons/controls）

| 控制器 | 交互 | 适用 |
|---|---|---|
| `OrbitControls` | 左键旋转、滚轮缩放、右键平移 | **默认**，绕场景转 |
| `MapControls` | 左键平移、右键旋转 | 俯视厂区，像地图 |
| `TrackballControls` | 自由翻转（无上下限制） | 单设备展示 |
| `FlyControls` | 飞行（WASD + 鼠标） | 漫游 |
| `FirstPersonControls` | 第一人称 | 走查 |
| `PointerLockControls` | 指针锁定 | 沉浸漫游 |
| `ArcballControls` | 轨迹球 | 展示 |
| `DragControls` | 拖拽物体 | 编辑器（简单拖） |
| `TransformControls` | Gizmo（平移/旋转/缩放） | **编辑器主力** |

`OrbitControls` 关键属性：`enableDamping`、`dampingFactor`、`minDistance`、`maxDistance`、`maxPolarAngle`（限制不能钻到地下）、`target`、`enablePan`、`autoRotate`、`autoRotateSpeed`。方法：`update()`（阻尼时必须每帧调用）、`saveState()`、`reset()`、`dispose()`。

`TransformControls` 的 r187 用法（**注意 setMode/attach 在老版本是构造时传，新版是方法**）：

```ts
const tc = new TransformControls(camera, renderer.domElement)
tc.setMode('translate')          // 'translate' | 'rotate' | 'scale'
tc.setSpace('world')             // 'world' | 'local'
tc.setTranslationSnap(0.1)       // 吸附步长，null 关闭
tc.setRotationSnap(THREE.MathUtils.degToRad(15))
tc.attach(mesh)
scene.add(tc.getHelper())        // r169+ 必须加 helper，不是 add(tc)
tc.addEventListener('dragging-changed', e => { orbit.enabled = !e.value })
```

> 这是 r187 最容易踩的 API 变化：`scene.add(transformControls)` 已经不行，要 `scene.add(transformControls.getHelper())`。

### 4.8 加载器（addons/loaders）

| 加载器 | 用途 |
|---|---|
| `GLTFLoader` | **主用**，glTF/GLB，支持 Draco/Meshopt/KTX2 扩展 |
| `DRACOLoader` | Draco 压缩解码（大幅减小模型体积） |
| `KTX2Loader` | KTX2/Basis 压缩纹理（显存减 4~6 倍） |
| `MeshoptDecoder` | Meshopt 压缩 |
| `OBJLoader` / `MTLLoader` | 老模型兼容 |
| `FBXLoader` | 3ds Max/Maya 导出 |
| `STLLoader` | 3D 打印/扫描件 |
| `PLYLoader` | 点云/扫描 |
| `ColladaLoader` | .dae |
| `USDZLoader` | Apple AR |
| `SVGLoader` | SVG 转 Shape（挤出成 3D） |
| `TextureLoader` | 普通贴图 |
| `CubeTextureLoader` | 立方体环境贴图 |
| `RGBELoader` | `.hdr` 环境光 |
| `EXRLoader` | `.exr` |
| `FontLoader` | typeface.json 字体（3D 文字） |
| `AudioLoader` | 音频（告警声） |
| `LoadingManager` | 统一加载进度/错误 |
| `ImageBitmapLoader` | 更快解码图片 |

GLTFLoader 支持的主要扩展：`KHR_draco_mesh_compression`、`KHR_materials_clearcoat/transmission/volume/ior/specular/iridescence/anisotropy`、`KHR_materials_unlit`、`KHR_materials_emissive_strength`、`KHR_texture_transform`、`KHR_texture_basisu`、`KHR_mesh_quantization`、`EXT_meshopt_compression`、`EXT_mesh_gpu_instancing`、`EXT_texture_webp/avif`。

**工业模型流水线建议**：Blender 建模 → 减面（每个设备 ≤ 5000 面）→ 烘焙 AO 到贴图 → 导出 GLB（Draco 压缩）→ KTX2 压缩贴图。一个车间（30 台设备）控制在 **8~15 MB** 比较合适。

### 4.9 动画（Animation）

| 类 | 用途 |
|---|---|
| `AnimationMixer(root)` | 动画播放器，按 root 管理 |
| `AnimationClip(name, duration, tracks)` | 一段动画 |
| `AnimationAction` | 某个 clip 的播放实例：`play()`、`stop()`、`reset()`、`fadeIn()`、`fadeOut()`、`crossFadeTo()`、`setLoop()`、`setEffectiveWeight()`、`timeScale` |
| `KeyframeTrack` 子类 | `NumberKeyframeTrack`、`VectorKeyframeTrack`、`QuaternionKeyframeTrack`、`ColorKeyframeTrack`、`BooleanKeyframeTrack`、`StringKeyframeTrack` |
| `Clock` / `Timer` | 时间源（`getDelta()`、`getElapsedTime()`） |
| `AnimationUtils` | 剪辑工具 |

```ts
const mixer = new THREE.AnimationMixer(gltf.scene)
const action = mixer.clipAction(gltf.animations[0])
action.setLoop(THREE.LoopRepeat, Infinity).play()
// 每帧：mixer.update(delta)
```

> 设备"转动/开合"这类动画，**优先在 Blender 里做成 glTF 动画剪辑**，运行时只 `play()/stop()`，比在 JS 里补间稳定得多。绑定里用 `animation.action` 属性控制播放（见第 7 章）。

### 4.10 射线拾取（Raycaster）

```ts
const raycaster = new THREE.Raycaster()
const pointer = new THREE.Vector2()   // 归一化 -1 ~ 1

function pick(event: PointerEvent, camera: THREE.Camera, dom: HTMLElement) {
  const rect = dom.getBoundingClientRect()
  pointer.x = ((event.clientX - rect.left) / rect.width) * 2 - 1
  pointer.y = -((event.clientY - rect.top) / rect.height) * 2 + 1
  raycaster.setFromCamera(pointer, camera)
  return raycaster.intersectObjects(scene.children, true)  // true = 递归
}
```

返回项：`{ distance, point, face, faceIndex, object, uv, instanceId? }`。

- 点选设备、悬停高亮、点击弹数据卡，全靠它；
- 大量对象时给不需要拾取的对象设 `raycaster.layers` 分层，或临时 `visible = false` 排除；
- `InstancedMesh` 拾取有 `instanceId`，可反查是第几个实例。

### 4.11 后处理（addons/postprocessing）

| 类 | 效果 |
|---|---|
| `EffectComposer` | 效果链容器 |
| `RenderPass` | 场景渲染（链首） |
| `OutputPass` | 色彩空间/色调映射收尾（**链尾必加**） |
| `UnrealBloomPass` | 泛光（**告警红光发光**） |
| `OutlinePass` | 描边（选中高亮、故障设备描边） |
| `SSAOPass` | 环境光遮蔽（增强立体感） |
| `SAOPass` | 另一种 AO |
| `BokehPass` | 景深 |
| `AfterimagePass` | 拖影 |
| `FilmPass` | 胶片颗粒 |
| `TexturePass` | 贴图直出 |
| `ShaderPass` + `FXAAShader`/`SMAAPass` | 抗锯齿（不用 MSAA 时） |
| `TAARenderPass` | 时域抗锯齿 |
| `MaskPass` / `ClearPass` | 遮罩/清理 |

```ts
const composer = new EffectComposer(renderer)
composer.addPass(new RenderPass(scene, camera))
const bloom = new UnrealBloomPass(new THREE.Vector2(w, h), 0.8, 0.4, 0.85)
composer.addPass(bloom)
composer.addPass(new OutputPass())
// 渲染：composer.render() 而不是 renderer.render()
```

> 后处理很吃性能。**只在必要时开**：告警泛光可以改用 `emissive` + 一个 Sprite 光晕，成本低一个数量级。

### 4.12 辅助对象与标注

| 类 | 用途 |
|---|---|
| `AxesHelper` | 坐标轴（编辑器用）。**物体中心轴的实现见 8.14**，注意它与世界坐标轴的区别 |
| `GridHelper` / `PolarGridHelper` | 地面网格 |
| `BoxHelper` / `Box3Helper` | 包围盒。配合 8.14 可直观看到"中心算在哪" |
| `ArrowHelper` | 方向箭头（管路流向） |
| `PlaneHelper` | 平面 |
| `CameraHelper` | 相机视锥 |
| `DirectionalLightHelper` / `PointLightHelper` / `SpotLightHelper` / `HemisphereLightHelper` | 灯光可视化 |
| `SkeletonHelper` | 骨骼 |
| `Sprite` + `SpriteMaterial` | **始终朝向相机的图标/标签**（最适合做设备状态点） |
| `CSS2DRenderer` + `CSS2DObject` | HTML 标签叠加（**最清晰的文字标注**） |
| `CSS3DRenderer` + `CSS3DObject` | HTML 元素真正嵌入 3D 空间 |

> 3D 里写中文文字有三个方案，按推荐度排序：① `CSS2DObject`（清晰、可选中、样式自由，但数量多会卡 DOM）；② `Sprite` + canvas 贴图（性能好，缩放会糊）；③ `TextGeometry`（真 3D，但中文字库巨大，一般不用）。**设备铭牌用 CSS2D，告警图标用 Sprite。**

### 4.13 数学对象

| 类 | 用途 |
|---|---|
| `Vector2` / `Vector3` / `Vector4` | 坐标、方向、颜色分量 |
| `Euler` | 欧拉角（弧度） |
| `Quaternion` | 四元数 |
| `Matrix3` / `Matrix4` | 变换矩阵 |
| `Color` | 颜色（`.setHex()`、`.setStyle()`、`.setRGB()`、`.lerp()`） |
| `Box3` | 轴对齐包围盒（`setFromObject()`、`.getSize()`、`.containsPoint()`） |
| `Sphere` | 包围球 |
| `Plane` | 平面（裁剪、反射） |
| `Ray` | 射线 |
| `Frustum` | 视锥（手动剔除） |
| `Spherical` | 球坐标（相机环绕） |
| `Triangle` / `Line3` | 几何计算 |
| `MathUtils` | `degToRad()`、`radToDeg()`、`clamp()`、`lerp()`、`smoothstep()` |

`Vector3` 常用方法：`set`、`copy`、`add`、`sub`、`multiplyScalar`、`normalize`、`length`、`distanceTo`、`lerp`、`applyMatrix4`、`applyQuaternion`、`project`（转 NDC）、`unproject`、`setFromMatrixPosition`、`toArray`。

### 4.14 纹理（Texture）

| 类 | 用途 |
|---|---|
| `Texture` | 基础贴图 |
| `CanvasTexture` | canvas 画出来的动态贴图（**仪表盘指针、数字牌**） |
| `VideoTexture` | 视频贴图（**摄像头画面贴到 3D 屏上**） |
| `DataTexture` | 原始像素数组（热力图、噪声） |
| `CompressedTexture` | KTX2 等压缩格式 |
| `CubeTexture` | 立方体环境 |
| `VideoTexture` + `MediaStream` | WebRTC 视频接入 |

关键属性：`colorSpace`（颜色贴图必须设 `SRGBColorSpace`）、`wrapS`/`wrapT`、`repeat`、`offset`、`rotation`、`center`、`minFilter`/`magFilter`、`anisotropy`（各向异性，地面必设 4~8）、`flipY`、`generateMipmaps`。

`PMREMGenerator` 可把 HDR 环境贴图预过滤成 PBR 可用的环境光照：

```ts
const pmrem = new THREE.PMREMGenerator(renderer)
scene.environment = pmrem.fromEquirectangular(hdrTexture).texture
```

### 4.15 实例化与合批（性能关键）

| 方案 | 用法 | 收益 |
|---|---|---|
| `InstancedMesh` | 同几何同材质，`setMatrixAt(i, matrix)`、`setColorAt(i, color)` | 200 个阀门 = 1 个 draw call |
| `BatchedMesh` | 多几何合并，动态增删 | 多材质合批 |
| 静态合批 | 建模阶段合并同材质网格 | 减少 draw call |
| 材质共享 | 相同外观的物体共用一个 material 实例 | 允许引擎复用状态 |

```ts
const mesh = new THREE.InstancedMesh(geo, mat, 200)
const m = new THREE.Matrix4()
for (let i = 0; i < 200; i++) {
  m.makeTranslation(xs[i], ys[i], zs[i])
  mesh.setMatrixAt(i, m)
}
mesh.instanceMatrix.needsUpdate = true
// 单独改颜色（需 instanceColor）
mesh.setColorAt(3, new THREE.Color('#ff0000'))
mesh.instanceColor!.needsUpdate = true
```

> **绑定到 `InstancedMesh` 的颜色要特殊处理**：`prop` 写成 `instanceColor[i]`，运行时 `setColorAt(i, color)`。见第 7 章。

### 4.16 three.js 不提供什么（必须自建）

| 缺口 | 影响 | 我们的方案 |
|---|---|---|
| 没有场景编辑器 | 没有节点树 UI、没有属性面板 | 自建 Vue 面板 + `scene3d.json` |
| 没有撤销/重做 | 无历史栈 | 命令模式（第 8.7） |
| 没有对齐/分布 | 3D 对齐要自己算 | 基于 `Box3` 写纯函数 |
| 没有数据绑定 | 无 TAG 概念 | `binding3d.json` + 求值层 |
| 没有模型库/资源管理 | 无版本、无缩略图 | 复用现有文件服务 |
| 没有 LOD 自动切换 | 需手动 `LOD` 类 | 用 `THREE.LOD` 手动配 |
| 没有性能预算/降级 | 需自己做 | 帧率采样 + 自动降级（第 9.6） |
| 没有 3D 文字中文支持 | `TextGeometry` 要字体文件 | 用 `CSS2DObject` |
| 没有单位/坐标约定 | 米？毫米？ | 强制 **1 单位 = 1 米**（第 5.2） |

---

## 第 5 章 三维场景数据模型（scene3d.json）

### 5.1 三层数据结构

一幅 3D 画面的持久化数据分三块，各自独立演进：

```ts
interface Scene3DProject {
  /** 1. 画布与渲染参数 */
  stage: Stage3D
  /** 2. 模型清单（引用现有文件服务） */
  models: ModelRef[]
  /** 3. 节点配置（展示态覆盖，不含业务绑定） */
  nodes: NodeConfig[]
  /** 4. 相机预设 */
  cameras: CameraPreset[]
  /** 5. 灯光与环境 */
  lighting: LightingConfig
  /** 6. 热点标注 */
  hotspots: Hotspot[]
}
```

### 5.2 画布参数 `Stage3D`

```ts
interface Stage3D {
  /**
   * 画布像素尺寸，设计基准 1920×1080。
   * 运行时按该宽高比在宿主内等比适配（contain）并居中，多出的区域留白（与 2D 画布一致）；
   * 编辑器改宽高即时生效（runtime.setViewSize），渲染分辨率仍随宿主缩放。
   */
  width: number
  height: number
  /** 背景：纯色 / 渐变 / 环境贴图 / 透明 */
  background: {
    type: 'color' | 'hdr' | 'transparent'
    color?: string        // '#0b1220'
    hdrUrl?: string       // 环境 HDR 地址
    intensity?: number    // 环境强度，默认 1
  }
  /** 渲染参数 */
  renderer: {
    antialias: boolean          // 默认 true
    pixelRatioMax: number       // 默认 2
    toneMapping: 'NoToneMapping' | 'ACESFilmicToneMapping' | 'AgXToneMapping' | 'NeutralToneMapping'
    toneMappingExposure: number // 默认 1
    shadowEnabled: boolean      // 默认 true
    shadowType: 'PCFSoftShadowMap' | 'PCFShadowMap' | 'VSMShadowMap'
  }
  /** 坐标与单位约定 */
  units: {
    /** 强制 1 场景单位 = 1 米，禁止混用毫米/厘米 */
    scale: 'meter'
    /** 上方向：three.js 默认 Y-up；从 CAD/BIM 导入的 Z-up 模型在加载时统一旋转 -90° */
    up: 'Y' | 'Z'
  }
  /** 性能预算 */
  budget: {
    maxDrawCalls: number      // 默认 300
    maxTriangles: number      // 默认 800000
    targetFps: number         // 默认 30
    minFps: number            // 低于此值触发降级，默认 20
  }
}
```

> **单位是 3D 项目最大的隐性坑**。CAD 导出常是毫米（一个罐子 3000 单位高），three.js 里相机 `near/far` 按米设就会全黑或全糊。约定死了"1 单位 = 1 米"，所有模型导入时统一缩放，`scale` 字段不允许写别的值。

### 5.3 模型清单 `ModelRef`

```ts
interface ModelRef {
  /** 模型业务 id，节点通过它归属到具体模型 */
  modelId: string
  /** 文件服务返回的 URL（.glb） */
  url: string
  /** 展示名 */
  title: string
  /** 模型整体变换（在场景中的摆放） */
  transform?: {
    position: [number, number, number]
    rotation: [number, number, number]  // 弧度
    scale: [number, number, number]
  }
  /** 压缩方式 */
  compressed?: 'none' | 'draco' | 'meshopt'
  /** 加载优先级：先加载主厂房，再加载细节设备 */
  priority?: number
  /** 是否参与射线拾取 */
  pickable?: boolean
  /** 包围盒（米），用于加载前的占位与相机自动适配 */
  bbox?: { min: [number, number, number]; max: [number, number, number] }
  /** 整体自转（绕包围盒中心或自定义中心） */
  spin?: Spin3DConfig
}
```

### 5.4 节点配置 `NodeConfig`

节点配置是"**对模型内节点的展示态覆盖**"，不是重新定义节点树——节点树由 glTF 决定，配置只描述"这个节点在我这个画面里要长什么样"。

```ts
interface NodeConfig {
  /**
   * 节点唯一 id（业务主键）
   * 规则：与 glTF 中 Object3D.name 完全一致，大写+下划线，如 "EQ_PUMP_001"
   * 唯一性：同一画面内必须唯一，保存时校验
   */
  nodeId: string
  /** 归属模型 */
  modelId: string
  /** 展示名（中文），仅用于面板与树，不参与绑定 */
  title: string
  /** 节点类型，用于面板按类型显示不同字段 */
  kind: 'group' | 'mesh' | 'light' | 'camera' | 'sprite' | 'points' | 'line'
  /** 静态变换覆盖（不写则用模型自带） */
  transform?: {
    position?: [number, number, number]
    rotation?: [number, number, number]   // 弧度
    scale?: [number, number, number]
  }
  /** 可见性 */
  visible?: boolean
  /** 材质覆盖：只覆盖指定字段，其余用模型自带 */
  material?: {
    /** 是否为本节点克隆独立材质（默认 true，防止共享材质串色） */
    clonePerNode?: boolean
    color?: string
    emissive?: string
    emissiveIntensity?: number
    opacity?: number
    transparent?: boolean
    metalness?: number
    roughness?: number
    wireframe?: boolean
    /** 引用材质库中的材质 id（可选） */
    presetId?: string
  }
  /** 交互 */
  pickable?: boolean
  /** 悬停/选中时的高亮色（编辑器实现用） */
  highlight?: { color: string; width: number }
  /** 自转：绕节点中心/自定义中心持续旋转（如风机叶轮） */
  spin?: Spin3DConfig
  /**
   * 点击行为：动作语义与 2D 事件完全一致（popup 弹窗画面 / scene3d 切换画面），
   * 另有 3D 专属的 panel2d（侧滑 2D 面板）与 camera（切相机预设）。
   * popup 与 panel2d 只能指向 2D 画面：弹窗宿主与侧滑面板走的都是 SVG 运行时。
   */
  onClick?: {
    type: 'none' | 'popup' | 'panel2d' | 'scene3d' | 'url' | 'camera'
    /** popup / panel2d / scene3d：目标画面编码 */
    sceneCode?: string
    /** scene3d 且目标是 3D 画面时要聚焦的节点 id（与 2D 事件的 focus 字段同义） */
    focus?: string
    /** camera：切到哪个相机预设 */
    cameraId?: string
  }
  /** 分组（用于批量操作面板） */
  group?: string
}
```

#### 自转 `Spin3DConfig`

模型根与节点共用同一份自转配置（风机叶轮、泵轴、旋转门等）。运行时每帧绕 `center`、沿 `axis` 推进 `speed`，位置与姿态一起补偿——**不是简单 `rotateY`**：模型导出时原点常常不在几何中心，绕原点转会甩，所以必须显式给中心。

```ts
interface Spin3DConfig {
  enabled?: boolean
  /** 旋转轴向量（不必归一化），默认 [0,1,0] */
  axis?: [number, number, number]
  /** 角速度，度/秒；正负决定转向 */
  speed?: number
  /** 旋转中心（世界坐标）；为空时运行时取包围盒中心并缓存 */
  center?: [number, number, number]
}
```

编辑器「自转」面板的交互顺序固定为 **找中心 → 确认轴 → 启停**，中心与轴常显、不随开关隐藏：

1. **旋转中心**：三分量输入 +「寻找中心」按钮（`Box3.setFromObject().getCenter()` 取世界包围盒中心直接填入），之后仍可逐分量微调；中心为空时运行时按包围盒中心处理。
2. **旋转轴**：轴下拉（X/Y/Z），轴穿过旋转中心；选中模型/节点后场景里会用黄色箭头 + 反向淡线**画出这根轴**（`showSpinAxis`，置顶不被模型遮挡），先看清轴与中心再开转。
3. **是否旋转**：开关（滑块）启停；速度（度/秒）只在开启后出现。首次开启且中心为空时，编辑器自动取一次包围盒中心，避免绕模型原点甩飞。

自转也可以被数据绑定驱动：`spin.enabled`（boolean）控制开关、`spin.speed`（number，度/秒，负值反向）控制速度。二者走运行时 `patchSpin` 按字段增量更新——只绑速度不会自动开转，需同时（或另外）驱动 `spin.enabled`；文档里已配置的轴与中心保持不变。

轴辅助线只在编辑器里用，不进画面配置；切换选中对象、修改中心/轴后立即重画，`dispose` 时释放。

> 旋转口径：`transform.rotation` 在文档里存**弧度**（three.js 原生），编辑器面板按**角度**录入与显示，读写时换算；数据绑定的 `rotation` / `rotation.x` 等（`targetType: angle`）同样按度录入、写入前转弧度。两处口径一致，面板不再出现 rad。

### 5.5 相机预设 `CameraPreset`

```ts
interface CameraPreset {
  cameraId: string          // 'default' | 'CAM_PUMP_A' ...
  title: string
  type: 'perspective' | 'orthographic'
  /** 透视参数 */
  fov?: number              // 默认 45
  /** 正交参数（与 fov 二选一） */
  orthoSize?: number
  /** 视点位置（米） */
  position: [number, number, number]
  /** 看向的点（米） */
  target: [number, number, number]
  /** 上方向 */
  up?: [number, number, number]
  near?: number             // 默认 0.1
  far?: number              // 默认 1000
  /** 是否允许用户操作相机 */
  controls?: {
    enableRotate?: boolean
    enablePan?: boolean
    enableZoom?: boolean
    minDistance?: number
    maxDistance?: number
    maxPolarAngle?: number  // 弧度，默认 π/2 防止钻地下
    autoRotate?: boolean
    autoRotateSpeed?: number
  }
  /** 过渡动画时长（ms），切预设时用 */
  transitionMs?: number
}
```

### 5.6 灯光与环境 `LightingConfig`

```ts
interface LightingConfig {
  ambient?: { color: string; intensity: number }
  hemisphere?: { skyColor: string; groundColor: string; intensity: number }
  directional?: Array<{
    color: string
    intensity: number
    position: [number, number, number]
    castShadow: boolean
    shadowMapSize?: number        // 默认 2048
    shadowCameraSize?: number     // 正交阴影相机范围，默认 30
  }>
  point?: Array<{ color: string; intensity: number; position: [number, number, number]; distance?: number }>
  spot?: Array<{ color: string; intensity: number; position: [number, number, number]; target: [number, number, number]; angle: number; penumbra: number }>
  /** 环境贴图（PBR 反射） */
  environment?: { hdrUrl: string; intensity: number; background: boolean }
}
```

### 5.7 热点标注 `Hotspot`

```ts
interface Hotspot {
  hotspotId: string
  nodeId: string           // 挂在哪个节点（世界坐标跟随节点）
  /** 相对节点的偏移（米） */
  offset: [number, number, number]
  /** 形态 */
  style: 'sprite' | 'css2d' | 'dom'
  /** sprite 形态的图标 URL */
  iconUrl?: string
  /** css2d 形态的 HTML 模板 id（用 2D 的模板渲染） */
  templateId?: string
  /** 静态文字（不绑定时显示） */
  text?: string
  /** 是否随距离缩放（始终同屏大小设 false） */
  sizeAttenuation?: boolean
  /** 点击行为，同 NodeConfig.onClick */
  onClick?: NodeConfig['onClick']
  /** 显示条件：复用绑定语法，条件不满足时隐藏 */
  visibleWhen?: {
    tag?: string
    calc?: string
    conditions?: ConditionRule[]
    default?: boolean
  }
}
```

---

## 第 6 章 绑定配置文件（binding3d.json）

### 6.1 与 2D 的绑定文件是"同构"的

```ts
interface Binding3DFile {
  version: '1.0'
  sceneCode: string
  /** 该画面用到的点位（TAG），冗余存一份，便于离线渲染与自检 */
  points: Array<{
    tag: string
    pointName: string
    dataType: 'int' | 'float' | 'bool' | 'string'
    unit?: string
    group?: string
  }>
  /** 绑定规则：一条只改一个属性 */
  bindings: Binding3DItem[]
  /** 运行时参数 */
  runtime?: {
    staleTimeoutMs?: number   // 默认 10000
    batchFlushMs?: number     // 默认 100
    /** 3D 特有：无变化时是否仍然渲染（默认 false，按需渲染） */
    renderOnChangeOnly?: boolean
  }
}

interface Binding3DItem {
  /** 目标节点 id（对应 NodeConfig.nodeId） */
  nodeId: string
  /**
   * 属性路径，严格使用 three.js 暴露名
   * 例：'material.color'、'position.y'、'visible'、'animation.action'
   * 全量见第 7 章
   */
  prop: string
  /** 输出类型，用于强校验，见 6.4 */
  targetType: 'color' | 'number' | 'boolean' | 'enum' | 'string' | 'vector3' | 'angle'
  /** 点位 TAG（唯一键） */
  tag?: string
  /** 前置计算，变量固定为 value */
  calc?: string
  /** 条件列表，顺序命中第一条 */
  conditions: ConditionRule[]
  /** 全部未命中 */
  default: any
  /** 点位无效（无数据/质量坏/超时）时输出 */
  invalid?: any
  /** 是否启用 */
  enabled?: boolean
  /** 同属性多条绑定的优先级，大者胜 */
  priority?: number
  /** 数值格式化（仅 targetType = number/string 时生效） */
  format?: {
    precision?: number
    unit?: string
    prefix?: string
    thousand?: boolean
  }
  /**
   * 角度输入单位：仅 rotation.* 有效
   * 'rad'（默认，three.js 原生）| 'deg'（配置写度数，运行时转弧度）
   * 这是唯一允许的隐式换算，必须显式声明
   */
  inputUnit?: 'rad' | 'deg'
  /** 备注 */
  remark?: string
}

/** 条件规则，与 2D 完全一致 */
interface ConditionRule {
  op: 'eq' | 'ne' | 'gt' | 'gte' | 'lt' | 'lte' | 'between'
    | 'in' | 'nin' | 'isNull' | 'notNull' | 'regex' | 'always'
  val: number | string | boolean | [number, number] | Array<number | string>
  result: any
}
```

### 6.2 一条绑定只改一个属性

和 2D 一样：一个设备要"运行时变绿、故障变红、故障时闪、数值显示"就是四条绑定：

```json
[
  {
    "nodeId": "EQ_PUMP_001",
    "prop": "material.color",
    "targetType": "color",
    "tag": "/净水站/315/DB1/1#1#泵运行状态",
    "conditions": [
      { "op": "eq", "val": 1, "result": "#1f9d55" },
      { "op": "eq", "val": 0, "result": "#8a8a8a" }
    ],
    "default": "#8a8a8a"
  },
  {
    "nodeId": "EQ_PUMP_001",
    "prop": "material.emissive",
    "targetType": "color",
    "tag": "/净水站/315/DB1/1#1#泵故障",
    "conditions": [
      { "op": "eq", "val": 1, "result": "#ff2200" }
    ],
    "default": "#000000"
  },
  {
    "nodeId": "EQ_PUMP_001",
    "prop": "visible",
    "targetType": "boolean",
    "tag": "/净水站/315/DB1/1#1#泵运行状态",
    "conditions": [],
    "default": true
  },
  {
    "nodeId": "LABEL_PUMP_001",
    "prop": "userData.text",
    "targetType": "string",
    "tag": "/净水站/315/DB1/1#1#泵电流",
    "conditions": [],
    "default": "-- A"
  }
]
```

好处：改颜色不会误伤发光；某条规则出错只影响一个属性。

### 6.3 为什么 3D 的 `prop` 是"点路径"而不是单一名字

SVG 的属性是扁平的（`fill`、`stroke-width`），一个名字就够。three.js 的属性是**对象树**：颜色在 `material.color`，位置在 `position.x`。所以 `prop` 用点路径表达"从节点往下走到哪个属性"，运行时按路径逐级解析：

```ts
function setByPath(node: THREE.Object3D, path: string, value: any) {
  const segs = path.split('.')
  let obj: any = node
  for (let i = 0; i < segs.length - 1; i++) obj = obj[segs[i]]
  const last = segs[segs.length - 1]
  const cur = obj[last]
  // 按当前值类型决定写法
  if (cur && cur.isColor) cur.set(value)
  else if (cur && cur.isVector3) throw new Error('向量分量请用 .x/.y/.z')
  else obj[last] = value
}
```

规则：
- **颜色**必须走 `.set()`（`material.color.set('#ff0000')`），直接赋值字符串无效；
- **向量**必须写到分量（`position.x`），不能整体赋数组（除非用 `position.set()`，见 6.5）；
- **枚举常量**（`side`）用字符串名，运行时映射到 `THREE.*` 常量。

### 6.4 输出类型与 three.js 参数

| `targetType` | three.js 参数类型 | 合法 JSON 输出 | 校验规则 | 非法示例 |
|---|---|---|---|---|
| `color` | `Color` / `ColorRepresentation` | `"#ff0000"`、`"#f00"`、`"rgb(255,0,0)"`、`0xff0000` | 十六进制或 `rgb()/rgba()/hsl()`；**推荐只用 `#rrggbb`** | `"FF0000"`（缺 #）、`"红色"` |
| `number` | number | `12.5` | 有限数字；具体到属性还有范围（`opacity` 0~1） | `"12.5"`（字符串） |
| `boolean` | boolean | `true` / `false` | 严格布尔（three.js 这些字段是真布尔） | `"true"`、`1` |
| `enum` | 常量或字符串枚举 | `"FrontSide"`、`"PCFSoftShadowMap"` | 见 6.6 枚举表 | `"front"` |
| `string` | string | 任意字符串 | 用于 `userData.*`、`material.map`（URL） | — |
| `vector3` | `Vector3` | `[x, y, z]` | 三元数组，元素为有限数字 | `"1,2,3"`、`{x,y,z}` |
| `angle` | number（弧度） | `1.5708` 或配合 `inputUnit: 'deg'` 写 `90` | 数字；`inputUnit` 为 `deg` 时运行时 `degToRad` | `"90°"` |

> **3D 和 2D 的一个本质区别**：SVG 里"布尔"要转成枚举（`display: none`），而 three.js 里 `visible` 是真布尔，直接 `true/false` 就行。所以 3D 的 `targetType` 里保留了 `boolean`。

### 6.5 向量整体赋值：用 `vector3` 类型

如果是"设备整体挪位置"而不是"只改高度"，写 `vector3`：

```json
{ "nodeId": "EQ_TANK_001", "prop": "position", "targetType": "vector3", "tag": "...", "conditions": [], "default": [12.5, 0, -8] }
```

运行时识别到 `prop` 是 `position` / `scale` / `rotation` 且 `targetType` 为 `vector3`，走 `node.position.set(x, y, z)`。这是 three.js 原生方法，不算自创。

### 6.6 枚举值与 three.js 常量的映射

配置里写**字符串名**（可读、可校验），运行时查表转成 `THREE` 常量：

| `prop` | 合法字符串 | 映射到 |
|---|---|---|
| `material.side` | `"FrontSide"` / `"BackSide"` / `"DoubleSide"` | `THREE.FrontSide(0)` / `BackSide(1)` / `DoubleSide(2)` |
| `material.blending` | `"NormalBlending"` / `"AdditiveBlending"` / `"SubtractiveBlending"` / `"MultiplyBlending"` | `THREE.*Blending` |
| `material.depthFunc` | `"LessEqualDepth"` / `"LessDepth"` / `"AlwaysDepth"` 等 | `THREE.*Depth` |
| `shadowMap.type` | `"BasicShadowMap"` / `"PCFShadowMap"` / `"PCFSoftShadowMap"` / `"VSMShadowMap"` | `THREE.*` |
| `toneMapping` | `"NoToneMapping"` / `"ACESFilmicToneMapping"` / `"AgXToneMapping"` / `"NeutralToneMapping"` | `THREE.*` |
| `animation.action` | `"play"` / `"stop"` / `"pause"` / `"reset"` | `AnimationAction` 方法 |

> 为什么不用 `0/1/2`？因为数字枚举读配置时完全看不出含义，而且 three.js 未来可能调整常量值。字符串名 + 运行时查表是最稳的。

### 6.7 三层兜底（与 2D 完全一致）

1. 规则命中 → `rules[i].result`
2. 全部未命中 → `default`
3. 数据无效（TAG 不存在 / `Msg !== "ok"` / `Value === null` / `Time` 超时）→ `invalid`（未配置则 `default`）
4. 极端情况（无 `default`）→ 保留节点当前值，不改

### 6.8 3D 特有的一个坑：共享材质

glTF 里 20 个阀门常常共用**同一个** `MeshStandardMaterial` 实例。直接改 `material.color` 会让 20 个阀门一起变红。

**解决方案（强制）**：在建立绑定关系时做"**写时复制**"——

```ts
function ensureOwnMaterial(mesh: THREE.Mesh, nodeId: string) {
  if (mesh.userData.__ownMaterial) return
  mesh.material = (mesh.material as THREE.Material).clone()
  mesh.userData.__ownMaterial = true
}
```

`NodeConfig.material.clonePerNode` 默认 `true`，加载时即克隆。如果明确要"一改全改"（比如整条管线一起变色），把它设为 `false`。

### 6.9 3D 特有的第二个坑：哪些属性改完要 `needsUpdate`

three.js 的材质有一部分属性变化不会自动重编 shader，必须显式标记：

| `prop` | 需要 `material.needsUpdate = true` | 原因 |
|---|---|---|
| `material.color` | 否 | uniform 更新 |
| `material.emissive` | 否 | uniform |
| `material.emissiveIntensity` | 否 | uniform |
| `material.opacity` | 否 | uniform |
| `material.transparent` | **是** | 影响渲染队列与 shader 分支 |
| `material.map` | **是** | 贴图槽位变化 |
| `material.alphaMap` / `normalMap` / `aoMap` 等 | **是** | 同上 |
| `material.side` | **是** | shader 编译宏 |
| `material.flatShading` | **是** | 宏 |
| `material.vertexColors` | **是** | 宏 |
| `material.wireframe` | 否 | 走另一条绘制路径，不用重编 |
| `visible` / `position` / `rotation` / `scale` | 否 | 变换与可见性 |

运行时写入器必须内置这张表（见附录 C 的 `writeProp`），否则会出现"改了 `transparent` 但没透明"的诡异现象。

---

## 第 7 章 属性名契约表（严格对齐 three.js）

### 7.1 命名规则（硬约束）

1. **`prop` 用点路径，段名必须是 three.js 的真实属性名**，不允许自创；
2. 颜色写到 `material.color`，**不写** `color`；
3. 位置写到 `position.x`（单轴）或 `position` + `targetType: vector3`（整体）；
4. 旋转单位**弧度**，需要写度数时显式声明 `inputUnit: 'deg'`；
5. 枚举写 three.js 常量的**字符串名**（`FrontSide`），不写数字；
6. 表外 `prop` 一律视为非法，保存时校验报错。

> 与 2D 的"SVG 属性名"思路完全一致：**名字就是 API，不做任何中间映射**。

### 7.2 变换类（Transform）

| `prop` | three.js 落点 | 类型 | 单位 | 说明 |
|---|---|---|---|---|
| `position.x` / `.y` / `.z` | `object.position.x` | number | 米 | 单轴位移 |
| `position` | `object.position.set(x,y,z)` | vector3 | 米 | 整体位移（需 `targetType: vector3`） |
| `rotation.x` / `.y` / `.z` | `object.rotation.x` | angle | 弧度 | 欧拉角 |
| `rotation` | `object.rotation.set(x,y,z)` | vector3 | 弧度 | 整体旋转 |
| `scale.x` / `.y` / `.z` | `object.scale.x` | number | 倍 | 单轴缩放 |
| `scale` | `object.scale.set(x,y,z)` | vector3 | 倍 | 整体缩放 |
| `quaternion.x` / `.y` / `.z` / `.w` | `object.quaternion` | number | — | 四元数（一般不用） |

> 面板与 JSON 的单位差异要写死在文档里：**面板显示"°"，JSON 存弧度**。90° = 1.5708，180° = 3.1416，45° = 0.7854。

### 7.3 可见性与渲染属性

| `prop` | three.js 落点 | 类型 | 说明 |
|---|---|---|---|
| `visible` | `object.visible` | boolean | 显隐（**真布尔**，不用转枚举） |
| `renderOrder` | `object.renderOrder` | number | 渲染顺序 |
| `frustumCulled` | `object.frustumCulled` | boolean | 视锥剔除 |
| `castShadow` | `object.castShadow` | boolean | 投影 |
| `receiveShadow` | `object.receiveShadow` | boolean | 受影 |
| `matrixAutoUpdate` | `object.matrixAutoUpdate` | boolean | 一般不绑 |
| `layers.mask` | `object.layers.mask` | number | 图层（少用） |

### 7.4 材质类（Material）——绑定最常用

| `prop` | three.js 落点 | 类型 | 范围 | 需 needsUpdate | 说明 |
|---|---|---|---|---|---|
| `material.color` | `material.color.set(v)` | color | — | 否 | **主色，最常用** |
| `material.emissive` | `material.emissive.set(v)` | color | — | 否 | 自发光色（告警红光） |
| `material.emissiveIntensity` | `material.emissiveIntensity` | number | 0~10 | 否 | 自发光强度（闪烁靠它） |
| `material.opacity` | `material.opacity` | number | 0~1 | 否 | 透明度，需配合 `transparent` |
| `material.transparent` | `material.transparent` | boolean | — | **是** | 是否走透明通道 |
| `material.roughness` | `material.roughness` | number | 0~1 | 否 | 粗糙度（Standard/Physical） |
| `material.metalness` | `material.metalness` | number | 0~1 | 否 | 金属度 |
| `material.wireframe` | `material.wireframe` | boolean | — | 否 | 线框 |
| `material.side` | `material.side` | enum | FrontSide/BackSide/DoubleSide | **是** | 渲染面 |
| `material.map` | `material.map` | string(URL) | — | **是** | 颜色贴图（切换贴图） |
| `material.emissiveMap` | `material.emissiveMap` | string(URL) | — | **是** | 自发光贴图 |
| `material.alphaMap` | `material.alphaMap` | string(URL) | — | **是** | 透明度贴图 |
| `material.normalMap` | `material.normalMap` | string(URL) | — | **是** | 法线贴图 |
| `material.aoMap` | `material.aoMap` | string(URL) | — | **是** | 环境光遮蔽 |
| `material.metalnessMap` | `material.metalnessMap` | string(URL) | — | **是** | 金属度贴图 |
| `material.roughnessMap` | `material.roughnessMap` | string(URL) | — | **是** | 粗糙度贴图 |
| `material.visible` | `material.visible` | boolean | — | 否 | 材质级显隐 |
| `material.depthTest` | `material.depthTest` | boolean | — | 否 | 深度测试 |
| `material.depthWrite` | `material.depthWrite` | boolean | — | 否 | 深度写入 |
| `material.blending` | `material.blending` | enum | Normal/Additive/... | **是** | 混合模式 |

**典型红色告警配方**（三条绑定配合）：

```json
[
  { "prop": "material.color",            "targetType": "color",   "conditions": [{ "op": "eq", "val": 1, "result": "#d92b2b" }], "default": "#9aa0a6" },
  { "prop": "material.emissive",         "targetType": "color",   "conditions": [{ "op": "eq", "val": 1, "result": "#ff0000" }], "default": "#000000" },
  { "prop": "material.emissiveIntensity","targetType": "number",  "conditions": [{ "op": "eq", "val": 1, "result": 1.2 }],      "default": 0 }
]
```

### 7.5 几何类（谨慎使用）

| `prop` | three.js 落点 | 类型 | 是否推荐 | 说明 |
|---|---|---|---|---|
| `geometry.attributes.position` | `BufferAttribute` | — | **不推荐** | 动态改顶点开销大、易错 |
| `geometry.parameters.height` | — | number | 不推荐 | 参数化几何改了不重建无效 |
| `geometry` | `mesh.geometry = new ...` | string | 可选 | 用预设几何替换（需重建 + dispose 旧的） |

> 结论：**几何形状不做动态绑定**。要"液位升降"，用"整体缩放 `scale.y` + 裁剪平面"，不要改顶点。

### 7.6 动画类（Animation）

| `prop` | 实现 | 类型 | 说明 |
|---|---|---|---|
| `animation.action` | 同名 clip `play()/stop()/pause()/reset()` | enum | `"play"` / `"stop"` / `"pause"` / `"reset"` |
| `animation.timeScale` | `action.timeScale = v` | number | 播放速度倍数 |
| `animation.weight` | `action.setEffectiveWeight(v)` | number | 混合权重 |
| `animation.time` | `action.time = v` | number | 播放进度（秒） |
| `animation.clip` | 指定 clip 名 | string | 切换播放哪段动画 |

```json
{ "nodeId": "EQ_FAN_001", "prop": "animation.action", "targetType": "enum",
  "tag": "/净水站/315/DB1/1#风机运行状态",
  "conditions": [{ "op": "eq", "val": 1, "result": "play" }],
  "default": "stop" }
```

### 7.7 交互与自定义数据

| `prop` | 落点 | 类型 | 说明 |
|---|---|---|---|
| `userData.text` | `object.userData.text` | string | **铭牌文字（配合 CSS2D 渲染）** |
| `userData.value` | `object.userData.value` | number | 数值缓存 |
| `userData.state` | `object.userData.state` | string | 状态标识 |
| `userData.unit` | `object.userData.unit` | string | 单位 |
| `userData.*`（自定义） | 任意 | 任意 | 业务扩展，**推荐用它承载"不属于 three.js 的属性"** |

> `userData` 是 three.js 官方留的自由字段，绑它不算自创。铭牌文字就绑 `userData.text`，由 CSS2D 渲染层读出来更新 DOM——**不要在 3D 里做文字贴图**（中文会糊）。

### 7.8 灯光类（少绑定，但列全）

| `prop` | 落点 | 类型 |
|---|---|---|
| `intensity` | `light.intensity` | number |
| `color` | `light.color.set(v)` | color |
| `distance` | `light.distance` | number |
| `angle` | `light.angle` | angle |
| `penumbra` | `light.penumbra` | number |
| `decay` | `light.decay` | number |

> 灯光绑定极耗性能（改强度会触发阴影重算）。**告警不要用灯光闪，用 `emissiveIntensity`。**

### 7.9 相机类（仅运行时切换用）

| `prop` | 落点 | 类型 |
|---|---|---|
| `camera.position` | `camera.position.set()` | vector3 |
| `camera.fov` | `camera.fov`（改后需 `updateProjectionMatrix()`） | number |
| `camera.near` / `camera.far` | 同上 | number |

> 相机一般不做点位绑定，只做"预设切换"。

### 7.10 实例化网格（`InstancedMesh`）

| `prop` | 实现 | 类型 |
|---|---|---|
| `instanceColor[i]` | `mesh.setColorAt(i, color)` + `instanceColor.needsUpdate = true` | color |
| `instanceMatrix[i]` | `mesh.setMatrixAt(i, matrix)` | 矩阵（不推荐绑定） |

> `i` 是实例序号（0 起），配置里写死。适合"200 个阀门里第 37 个变红"这种场景。

### 7.11 属性表与校验器同源

和 2D 一样，第 7 章这些表格**直接导出成代码里的 `PROP3D_META`**：

```ts
/**
 * 属性表：一处登记类型、默认值、枚举，编辑器的属性下拉、新绑定的兜底值、
 * 运行时的枚举归一（toSide / toBlending 之类）全部从这张表派生。
 */
export const PROP3D_META: Record<string, {
  type: 'color' | 'number' | 'boolean' | 'enum' | 'string' | 'vector3' | 'angle'
  default?: unknown
  enumMap?: Record<string, number>
  needsUpdate?: boolean
}> = {
  // ── Object3D：显隐、整体变换、渲染开关 ──
  'visible':                  { type: 'boolean' },
  'position':                 { type: 'vector3', default: '0,0,0' },
  'position.x':               { type: 'number' },
  'position.y':               { type: 'number' },
  'position.z':               { type: 'number' },
  'rotation':                 { type: 'vector3', default: '0,0,0' },   // 按角度录入，写入前转弧度
  'rotation.x':               { type: 'angle' },
  'rotation.y':               { type: 'angle' },
  'rotation.z':               { type: 'angle' },
  'scale':                    { type: 'vector3', default: '1,1,1' },
  'scale.uniform':            { type: 'number', default: 1 },          // setScalar，等比缩放
  'scale.x':                  { type: 'number' },
  'scale.y':                  { type: 'number' },
  'scale.z':                  { type: 'number' },
  'spin.enabled':             { type: 'boolean', default: false },     // 自转开关（运行时 Spin3DConfig）
  'spin.speed':               { type: 'number', default: 30 },          // 自转速度，度/秒，负值反向
  'renderOrder':              { type: 'number' },
  'frustumCulled':            { type: 'boolean' },
  'castShadow':               { type: 'boolean' },                    // 写到节点下每个 mesh
  'receiveShadow':            { type: 'boolean' },

  // ── Material：颜色、质感、渲染面 ──
  'material.color':           { type: 'color' },
  'material.emissive':        { type: 'color' },
  'material.emissiveIntensity': { type: 'number' },
  'material.opacity':         { type: 'number' },
  'material.transparent':     { type: 'boolean', needsUpdate: true },
  'material.visible':         { type: 'boolean' },
  'material.metalness':       { type: 'number' },
  'material.roughness':       { type: 'number' },
  'material.wireframe':       { type: 'boolean' },
  'material.side':            { type: 'enum', default: 'front', enumMap: { front: 0, back: 1, double: 2 }, needsUpdate: true },
  'material.depthTest':       { type: 'boolean' },
  'material.depthWrite':      { type: 'boolean' },
  'material.blending':        { type: 'enum', default: 'normal', enumMap: { normal: 1, additive: 2, subtractive: 3, multiply: 4 }, needsUpdate: true }
}
```

> 表就是校验器、就是编辑器下拉、就是文档。三处同源，永不错位。
>
> **落地边界**：当前运行时实现的就是上表 33 项，节点与模型根（模型根 id 即 `modelId`）通用。代码落点：编辑器属性表在 `edit3d/index.vue` 的 `PROP_TYPES / PROP_DEFAULTS / PROP_ENUMS`，写入端在 `runtime3d/binding3d.ts` 的 `applyBinding3D`（`toSide / toBlending` 负责枚举归一；`spin.enabled / spin.speed` 走 `runtime.patchSpin` 增量更新自转，不改对象属性）。7.5 几何、7.6 动画（`animation.*`）、7.7 `userData.*`、7.8 灯光、7.9 相机、7.10 实例化，以及 7.4 的贴图类（`material.map / emissiveMap / alphaMap / normalMap / aoMap / metalnessMap / roughnessMap`）尚未接入——贴图要配纹理加载器与 URL 缓存，动画要配 clip 播放器，灯光/相机属场景级目标，均按第 7 章表格增量补齐，`Binding3DEntry` 的形状不变。

---

## 第 8 章 三维编辑器详细设计

### 8.1 页面布局

```
┌─────────────────────────────────────────────────────────────────┐
│ 顶栏：画面名 | 保存 | 预览 | 撤销/重做 | 视图(透视/正交/前/顶/侧) │
├──────────┬──────────────────────────────────────┬───────────────┤
│ 左栏      │                                      │ 右栏           │
│ 模型库    │           3D 视口                     │ 属性面板       │
│ 节点树    │   （WebGL canvas + gizmo + 网格）      │ ├ 变换         │
│ ├ 厂房    │                                      │ ├ 材质         │
│ │ ├ 泵组  │                                      │ ├ 可见/阴影    │
│ │ │ ├ 泵1 │                                      │ └ 绑定         │
│ │ │ └ 泵2 │                                      │                │
│ └ 罐区    │                                      │ 相机预设        │
├──────────┴──────────────────────────────────────┴───────────────┤
│ 底栏：坐标 | 三角面数 | draw calls | FPS | 选中对象信息           │
└─────────────────────────────────────────────────────────────────┘
```

四条原则：

1. **视口必须占最大面积**，3D 编辑靠眼睛；
2. **左树右属性**是 3D 编辑器的通用范式，用户零学习成本；
3. **底栏常显性能指标**，让"模型太重"这件事在编辑期就暴露，而不是上线后才发现卡；
4. 所有面板都是 Vue 组件，**视口内的东西一律 three.js 命令式操作**（同 2D 的 svg.js 原则）。

落地实现：顶栏点**画面名**弹出画面设置（名称 / 画布宽高 / 背景色 + 应用），与 2D 编辑器同一位置同一交互；画布按宽高比在视口内居中，**画布外留白跟随背景色**，不再用固定的深色底。

### 8.2 模型导入与节点树

#### 8.2.1 导入流程

```
选择/上传 .glb（或从模型库选）
  → 后端存文件，返回 URL
  → 前端 GLTFLoader 加载
  → 解析节点树，为每个 Object3D 生成 NodeConfig
  → 校验：节点名是否唯一、是否有中文/空格、是否有重名自动加的后缀
  → 自动算包围盒，把模型摆到原点、缩放到 1 单位=1 米
  → 加进场景，生成节点树 UI
```

#### 8.2.2 节点命名规范（强制）

`nodeId` 直接落在 glTF 的 `Object3D.name` 上，必须满足：

```
^[A-Z][A-Z0-9_]{2,63}$
```

- 大写字母开头，只允许大写字母、数字、下划线；
- 中文名放 `NodeConfig.title`，**不进 `name`**；
- 同一画面内唯一。

**为什么这么严**：glTF 导出时重名节点会被自动加后缀（`Pump`、`Pump_1`），中文名在不同 DCC 工具里编码不一，一旦 `name` 变了，所有绑定就断了。用大写 ASCII + 下划线是最抗造的方案。

导入时的自动修正：

| 原始名 | 修正后 |
|---|---|
| `Pump-01` | `PUMP_01` |
| `泵1` | `NODE_0001`（保留中文到 title） |
| `Pump` `Pump_1` `Pump_2` | `PUMP_01` `PUMP_02` `PUMP_03`（按顺序编号） |
| 空名 | `NODE_000N` |

修正后**必须在 UI 上提示"已重命名 N 个节点，原名称已存入 title"**，不能静默改。

#### 8.2.3 节点树 UI

- 树节点显示：`title` + `kind` 图标 + 绑定数量徽标（如 `③`）；
- 右键菜单：重命名、聚焦（相机飞到该节点）、隐藏/显示、复制 id、删除绑定；
- 搜索框按 `title`/`nodeId` 过滤；
- 拖动节点改变父子关系（`attach` 保持世界变换）。

### 8.3 视图操作

| 操作 | 实现 |
|---|---|
| 旋转视角 | `OrbitControls` 左键 |
| 平移视角 | 右键 / 中键 |
| 缩放 | 滚轮（`minDistance`/`maxDistance` 限制） |
| 聚焦选中 | 计算 `Box3`，把 `controls.target` 设为中心，相机沿当前方向后退到合适距离 |
| 视角预设 | 顶视 / 前视 / 侧视 / 等轴测（改相机 position + lookAt） |
| 透视/正交切换 | 换相机实例，保持 target |
| 视图尺寸 | 按 `stage.width/height` 宽高比在宿主内等比适配并居中，画布外留白跟随背景色；编辑器顶栏点画面名修改，即时生效 |
| 网格显示 | `GridHelper`，可切 1m/0.5m；**只有编辑器画**（`showGrid: true`），运行/预览页默认不画 |
| 坐标轴 | `AxesHelper(5)` |
| 线框模式 | 遍历所有 mesh 设 `material.wireframe` |

**聚焦实现**（最常用的小功能，写细）：

```ts
function focusObject(obj: THREE.Object3D) {
  const box = new THREE.Box3().setFromObject(obj)
  const size = box.getSize(new THREE.Vector3())
  const center = box.getCenter(new THREE.Vector3())
  const maxDim = Math.max(size.x, size.y, size.z)
  const dist = maxDim / (2 * Math.tan(THREE.MathUtils.degToRad(camera.fov / 2))) * 1.6

  const dir = new THREE.Vector3().subVectors(camera.position, controls.target).normalize()
  camera.position.copy(center).addScaledVector(dir, dist)
  controls.target.copy(center)
  camera.updateProjectionMatrix()
  controls.update()
  requestRender()
}
```

### 8.4 选择与拾取

```ts
function onClick(ev: PointerEvent) {
  const hits = pick(ev, camera, renderer.domElement)
  if (!hits.length) { selection.clear(); return }
  // 从命中的 mesh 往上找到有 nodeId 的祖先
  let obj: THREE.Object3D | null = hits[0].object
  while (obj && !obj.name) obj = obj.parent
  if (!obj) return
  ev.shiftKey ? selection.toggle(obj.name) : selection.set([obj.name])
}
```

要点：

- 命中的可能是深层子网格（一个泵由 12 个 mesh 组成），要**往上找有业务 `name` 的祖先**；
- 选择结果存 `nodeId[]`，不要存对象引用（对象会被重建）；
- 多选时显示"最后一个选中"作为对齐基准（同 2D）；
- 悬停高亮：改 `emissive`，`pointerout` 时还原（**先存原值**，不要假设是黑色）。

### 8.5 变换操作（Gizmo）

```ts
const tc = new TransformControls(camera, renderer.domElement)
tc.setMode('translate')
tc.setTranslationSnap(0.1)   // 10cm 吸附
tc.setRotationSnap(THREE.MathUtils.degToRad(15))
scene.add(tc.getHelper())    // r187 必须加 helper

tc.addEventListener('dragging-changed', (e) => {
  orbit.enabled = !e.value
  if (!e.value) commitTransform()   // 拖完一次性入历史
})
```

**拖动结束时才入历史栈**，拖的过程不入（否则一次拖动产生几百条记录）。`commitTransform` 记录"开始时的 position/rotation/scale"和"结束时的值"，生成一条命令。

吸附策略：

- 平移：0.1 m（或按住 `Shift` 临时关掉）；
- 旋转：15°；
- 缩放：0.1 倍；
- 吸附值可在顶栏切换（0.01 / 0.1 / 1）。

键盘微调（选中后用方向键）：

```ts
// 方向键每次 0.1m，Shift+方向键 1m
const step = ev.shiftKey ? 1 : 0.1
if (ev.key === 'ArrowLeft')  obj.position.x -= step
if (ev.key === 'ArrowRight') obj.position.x += step
if (ev.key === 'ArrowUp')    obj.position.z -= step
if (ev.key === 'ArrowDown')  obj.position.z += step
// PageUp/PageDown 调 y
```

### 8.6 对齐与分布（3D 版）

three.js 不提供对齐 API，全部自建，但比 2D 简单——只用 `Box3.setFromObject`。

```ts
function boxesOf(ids: string[]) {
  return ids.map(id => {
    const obj = scene.getObjectByName(id)!
    const b = new THREE.Box3().setFromObject(obj)
    return { id, obj, box: b, size: b.getSize(new THREE.Vector3()), center: b.getCenter(new THREE.Vector3()) }
  })
}

/** X 轴左对齐 */
function alignX(ids: string[], mode: 'min' | 'center' | 'max') {
  const items = boxesOf(ids)
  const target = mode === 'min'
    ? Math.min(...items.map(i => i.box.min.x))
    : mode === 'max'
      ? Math.max(...items.map(i => i.box.max.x))
      : (Math.min(...items.map(i => i.box.min.x)) + Math.max(...items.map(i => i.box.max.x))) / 2

  items.forEach(i => {
    const delta = mode === 'min' ? target - i.box.min.x
      : mode === 'max' ? target - i.box.max.x
      : target - i.center.x
    i.obj.position.x += delta
  })
}
```

支持的操作（X/Y/Z 三个轴各一套）：

| 操作 | 说明 |
|---|---|
| 左/中/右对齐 | 按 X 轴 min/center/max 对齐 |
| 上/中/下对齐 | 按 Y 轴 max/center/min 对齐 |
| 前/中/后对齐 | 按 Z 轴 min/center/max 对齐 |
| 等距分布 | 按某轴排序后，让"间隙相等" |
| 贴地 | 把包围盒 `min.y` 移到 0（地平面） |
| 等大小 | 把缩放调到与基准对象同尺寸 |
| 阵列复制 | 沿某轴复制 N 个，间距可设 |

**注意**：直接改 `position` 会让"已经旋转的物体"位移方向不对（局部坐标 vs 世界坐标）。如果对象有旋转，要用世界坐标计算再用 `worldToLocal` 换算，或者干脆把被测对象放进一个无旋转的父组。第一版建议：**对齐只对无旋转的对象生效，有旋转的给提示**。

### 8.7 撤销 / 重做

命令模式，与 2D 同构，但 3D 多了"资源释放"的坑。

```ts
interface Command3D {
  name: string
  execute(): void
  undo(): void
  /** 可选：命令被丢弃时释放资源 */
  dispose?(): void
}
```

需要入栈的操作：

| 操作 | 命令内容 |
|---|---|
| 改变换 | `{nodeId, before:{p,r,s}, after:{p,r,s}}` |
| 改材质 | `{nodeId, prop, before, after}` |
| 改可见性 | 同上 |
| 删除节点绑定 | 保存被删的 binding 对象 |
| 新增绑定 | 保存新增项 |
| 对齐/分布 | 保存所有受影响节点的 before/after |
| 导入模型 | `{modelId, url, 生成的节点列表}` |
| 删除节点 | 保存节点快照（含材质参数） |

**3D 特有的资源陷阱**：

- 删除节点时**不要**立刻 `geometry.dispose()` / `material.dispose()`——因为 undo 要用。正确做法是"先从场景 `remove()`，资源延迟释放"：把对象放进一个 `trash` 数组，历史栈里该命令被丢弃（超过 50 条）时才 `dispose()`；
- 反之，如果确实要销毁（比如换模型），必须遍历 `geometry`、`material`、`material.map` 全部 `dispose()`，否则显存会一直涨——这是 three.js 最常见的"内存泄漏"。

```ts
function deepDispose(obj: THREE.Object3D) {
  obj.traverse((o: any) => {
    if (o.geometry) o.geometry.dispose()
    const mats = Array.isArray(o.material) ? o.material : o.material ? [o.material] : []
    mats.forEach((m: any) => {
      for (const k of Object.keys(m)) {
        const v = m[k]
        if (v && v.isTexture) v.dispose()
      }
      m.dispose()
    })
  })
}
```

### 8.8 材质面板

选中一个 mesh 后，右侧"材质"页签：

| 字段 | `prop` | 控件 |
|---|---|---|
| 主色 | `material.color` | 取色器 |
| 自发光色 | `material.emissive` | 取色器 |
| 自发光强度 | `material.emissiveIntensity` | 滑块 0~5 |
| 透明度 | `material.opacity` | 滑块 0~1 |
| 启用透明 | `material.transparent` | 开关（改后自动 `needsUpdate`） |
| 粗糙度 | `material.roughness` | 滑块 0~1（仅 Standard/Physical） |
| 金属度 | `material.metalness` | 滑块 0~1（仅 Standard/Physical） |
| 线框 | `material.wireframe` | 开关 |
| 渲染面 | `material.side` | 下拉（FrontSide/BackSide/DoubleSide） |
| 贴图 | `material.map` | 图片选择（从文件服务选） |

**面板必须做的三件事**：

1. 改材质前先 `ensureOwnMaterial()`（写时复制），否则改一个全变；
2. 表格里标 `needsUpdate` 的字段，改完立即设 `material.needsUpdate = true`；
3. 只读提示：如果该 material 是 `MeshBasicMaterial`，就不显示"粗糙度/金属度"（它没有），避免用户改了没反应。

### 8.9 绑定配置面板（核心）

#### 8.9.1 交互流程

```
选中节点 → 右栏"绑定"页签 → [+ 新增绑定]
  → 选属性（下拉，数据源 = PROP3D_META，按 kind 过滤可选项）
  → 选点位（下拉，按 title/tag 搜索，显示类型与单位）
  → 填 calc（可选，实时校验表达式）
  → 条件表格（op / val / result 三列，可增删排序）
  → 兜底 default / invalid（按 targetType 给不同控件）
  → [试算] 按钮：输入一个模拟值，看输出结果与颜色预览
  → 保存
```

#### 8.9.2 属性下拉按类型过滤

```
选中 mesh   → 可选：material.*、position.*、rotation.*、scale.*、visible、userData.*、renderOrder...
选中 light  → 可选：intensity、color、visible、position.*
选中 group  → 可选：position.*、rotation.*、scale.*、visible
选中 sprite → 可选：visible、position.*、material.opacity、material.color
```

`kind` 不匹配的属性**不显示**，避免"配了不生效"的困惑。

#### 8.9.3 条件表格的输入校验

| 属性类型 | `result` 输入控件 | 校验 |
|---|---|---|
| color | 取色器 + hex 输入 | 必须 `#rrggbb` |
| number | 数字输入 | `PROP3D_META.range` 限制 |
| boolean | 开关 | 严格布尔 |
| enum | 下拉（枚举表） | 必须表内值 |
| string | 文本框 | 长度限制 500 |
| vector3 | 三个数字输入 | 三个都必填 |
| angle | 数字输入（面板显示度，存弧度） | −360~360 |

保存时对**每一条** `result` 跑一遍校验器，任一不通过就阻止保存并定位到具体行。

#### 8.9.4 试算预览

```ts
function preview(item: Binding3DItem, mockValue: number | string | boolean) {
  const calcValue = item.calc ? safeEval(item.calc, { value: mockValue }) : mockValue
  for (const r of item.conditions) {
    if (matchCondition(calcValue, r.op, r.val)) return { hit: true, value: r.result }
  }
  return { hit: false, value: item.default }
}
```

预览要直观：颜色类直接显示一个色块；数值类显示"原值 → 结果"；枚举类显示映射后的常量名。

### 8.10 相机预设编辑

- 在视口里摆好角度 → 点"保存为预设" → 记录 `position` / `target` / `fov`；
- 预设列表可改名、可设"是否允许用户操作相机"（大屏通常禁止旋转，只允许点设备）；
- 可设"进入画面时用哪个预设"；
- 支持"巡航路径"（第一版可不做）：一串预设 + 停留时间，运行时自动切换。

### 8.11 热点编辑

- 在节点上点"加热点" → 生成一个 `CSS2DObject` / `Sprite`；
- 拖拽调整偏移（限制在节点包围盒附近）；
- 配 `visibleWhen`（复用绑定语法，条件不满足时隐藏）；
- 配点击行为（弹窗画面 / 打开 2D 面板 / 切换画面 / 切相机 / 打开 URL）。

### 8.12 保存流程

```
1. 收集 scene3d.json（stage/models/nodes/cameras/lighting/hotspots）
2. 收集 binding3d.json（bindings）
3. 一致性校验：
   - 每个 binding.nodeId 是否存在于 nodes
   - 每个 binding.prop 是否在 PROP3D_META 且 kind 匹配
   - 每个 binding.tag 是否在 points 里
   - 每个 result/default/invalid 是否通过类型校验
   - 节点 id 是否唯一、是否符合命名规范
4. 统计：绑定总数、节点总数、三角面数、模型总大小
5. PUT 提交 → 后端存 + 生成版本快照 + 重建 scene_binding 汇总
6. 返回新版本号，前端刷新
```

校验不通过时**逐条列出问题**（哪条绑定、哪个字段、期望什么、实际什么），不要只说"校验失败"。

### 8.13 快捷键

| 键 | 功能 |
|---|---|
| `W` / `E` / `R` | 平移 / 旋转 / 缩放 Gizmo |
| `Q` | 关闭 Gizmo |
| `F` | 聚焦选中 |
| `Delete` | 删除选中节点的绑定（不删模型节点） |
| `Ctrl+Z` / `Ctrl+Shift+Z` | 撤销 / 重做 |
| `Ctrl+S` | 保存 |
| `Ctrl+D` | 复制选中节点的配置 |
| `1`~`4` | 透视/顶视/前视/侧视 |
| `G` | 网格开关 |
| `方向键` | 微调位置（Shift 加速） |
| `X` | 切换"物体中心笛卡尔坐标轴"（8.14） |
| `B` | 切换选中物体的包围盒线框（8.14） |

### 8.14 工具栏：物体中心笛卡尔坐标轴

#### 8.14.1 这个功能解决什么问题

三维里最常犯错的两件事：

1. **找不到方向**——模型转了一个角度之后，不知道现在是朝 X 还是朝 Z，拖 Gizmo 全凭感觉；
2. **找不到中心**——想把一台泵放到罐子正中间、想让两个设备同心、想绕自身中心旋转，但 `mesh.position` 只是建模时的 pivot，**它经常不在几何中心**。

所以工具栏要放一个【**物体中心笛卡尔坐标轴**】开关：选中任何几何体，在它的**包围盒中心**画一组 X 红 / Y 绿 / Z 蓝的轴，随物体平移、旋转一起动，一眼就能看出"中心在哪、朝向哪"。

#### 8.14.2 两套轴必须分开（这是关键区分）

| | 世界坐标轴 | **物体中心坐标轴（本功能）** |
|---|---|---|
| 原点 | 场景原点 `(0,0,0)` | 选中物体的**包围盒中心** |
| 是否移动 | 永不动 | 跟随物体 |
| 是否跟随旋转 | 否 | **是**（挂在物体下） |
| 轴长 | 固定（如 5 m） | 可配（2/5/8/15），并做缩放补偿 |
| 用途 | 全局方位参考 | **旋转对位、找中心、同心对齐** |
| API | `new THREE.AxesHelper(5)` 加到 `scene` | `new THREE.AxesHelper(n)` 挂到物体 |
| 是否持久化 | 否 | 否 |

> 一句话：`AxesHelper` 只有一个 `size` 参数，颜色固定 X 红 / Y 绿 / Z 蓝，**它本身不知道什么叫"物体中心"**——中心是我们在外面算出来、再把它摆过去的。

#### 8.14.3 用到的 three.js 原生 API（全部是原名，不自创）

| API | 作用 |
|---|---|
| `new THREE.Box3().setFromObject(obj)` | 计算对象（含所有子节点）的**世界空间**包围盒 |
| `box.getCenter(target)` | 取包围盒中心 → `Vector3` |
| `box.getSize(target)` | 取包围盒尺寸 → 用于自动定轴长 |
| `obj.worldToLocal(v)` | 把世界坐标点转成对象局部坐标（挂子节点必须用这个） |
| `obj.getWorldScale(v)` | 取世界缩放，用于轴长补偿 |
| `obj.getWorldPosition(v)` | 取对象世界位置 |
| `new THREE.AxesHelper(size)` | 生成三色轴（`LineSegments`） |
| `new THREE.Box3Helper(box, color)` | 包围盒线框 |
| `new THREE.Mesh(SphereGeometry, MeshBasicMaterial)` | 中心点标记小球 |
| `Object3D.add()` / `remove()` | 挂载 / 摘除 |
| `material.depthTest = false` + `renderOrder` | 让辅助线不被模型遮挡 |
| `geometry.dispose()` / `material.dispose()` | 释放（辅助对象也要释放，不然显存涨） |

#### 8.14.4 为什么"包围盒中心 ≠ position"

```
mesh.position              → 建模时的 pivot（可能在一角、可能在地面）
box.getCenter()            → 几何体真正占位的中心
```

举例：一根 10 m 长的管道，建模时 pivot 在起点 `(0,0,0)`，那 `position` 是 `(0,0,0)`，但它的几何中心是 `(5,0,0)`。这时候：

- 绕 `position` 旋转 → 管道像"钟摆"一样甩出去；
- 绕包围盒中心旋转 → 管道原地自转。

**所以"绕自身中心旋转""找中心对齐"都必须用包围盒中心。** 这也是这个功能的第二个价值。

#### 8.14.5 完整实现代码（可直接放进 `src/three/edit/centerAxes.ts`）

```ts
import * as THREE from 'three'

export interface CenterAxesOptions {
  /** 轴长（世界单位/米）。不传则按包围盒尺寸自动计算 */
  size?: number
  /**
   * local：挂在物体下，随物体旋转（默认，推荐）
   * world：挂在场景里，位置跟随但不跟随旋转
   */
  mode?: 'local' | 'world'
  /** 是否同时显示包围盒线框 */
  withBox?: boolean
  /** 是否显示中心点小球 */
  withDot?: boolean
}

export interface CenterAxesHandle {
  /** 整组辅助对象（轴 + 可选包围盒 + 可选小球） */
  root: THREE.Group
  /** 当前包围盒中心（世界坐标） */
  centerWorld: THREE.Vector3
  /** 当前包围盒中心（局部坐标，local 模式有效） */
  centerLocal: THREE.Vector3
  /** 当前包围盒尺寸 */
  sizeVec: THREE.Vector3
  /** 重算中心与尺寸（几何体变化后调用） */
  refresh(): void
  /** 销毁并从场景/物体上摘除 */
  dispose(): void
}

const AXIS_COLORS: [number, number, number] = [0xff3b30, 0x34c759, 0x0a84ff] // 备用

/** 取对象的世界包围盒 */
export function getWorldBox(obj: THREE.Object3D): THREE.Box3 {
  obj.updateMatrixWorld(true)
  return new THREE.Box3().setFromObject(obj)
}

/** 对外暴露：世界包围盒中心（对齐/居中逻辑用） */
export function getBoundingCenterWorld(obj: THREE.Object3D, target = new THREE.Vector3()): THREE.Vector3 {
  return getWorldBox(obj).getCenter(target)
}

/** 多个对象的整体包围盒中心（多选时用） */
export function getGroupBoundingCenter(objs: THREE.Object3D[], target = new THREE.Vector3()): THREE.Vector3 {
  const box = new THREE.Box3()
  let first = true
  for (const o of objs) {
    const b = getWorldBox(o)
    if (b.isEmpty()) continue
    first ? box.copy(b) : box.union(b)
    first = false
  }
  return box.getCenter(target)
}

/**
 * 创建以包围盒中心为原点的笛卡尔坐标轴
 */
export function createCenterAxes(
  obj: THREE.Object3D,
  opts: CenterAxesOptions = {}
): CenterAxesHandle {
  const mode = opts.mode ?? 'local'
  const root = new THREE.Group()
  root.name = '__CENTER_AXES__'
  root.userData.isCenterAxisHelper = true
  root.renderOrder = 999

  // ---- 1. 算包围盒 ----
  const box = getWorldBox(obj)
  if (box.isEmpty()) {
    throw new Error(`[centerAxes] 对象 ${obj.name || '(未命名)'} 的包围盒为空，无法定位中心`)
  }
  const centerWorld = box.getCenter(new THREE.Vector3())
  const sizeVec = box.getSize(new THREE.Vector3())

  // ---- 2. 轴长：优先用配置，否则按尺寸自适应 ----
  const maxDim = Math.max(sizeVec.x, sizeVec.y, sizeVec.z)
  const axisLen = opts.size ?? Math.max(1, maxDim * 0.6)

  // ---- 3. 原生三色轴 ----
  const axes = new THREE.AxesHelper(axisLen)
  axes.renderOrder = 999
  const axMat = axes.material as THREE.LineBasicMaterial
  axMat.depthTest = false      // 不被模型遮挡，编辑器里始终可见
  axMat.transparent = true
  axMat.opacity = 0.95
  root.add(axes)

  // ---- 4. 可选：包围盒线框 ----
  if (opts.withBox) {
    const boxHelper = new THREE.Box3Helper(box.clone(), new THREE.Color(0x00e5ff))
    ;(boxHelper.material as THREE.LineBasicMaterial).depthTest = false
    boxHelper.renderOrder = 998
    root.add(boxHelper)
  }

  // ---- 5. 可选：中心点小球（尺寸随轴长走，不随物体缩放） ----
  if (opts.withDot) {
    const r = Math.max(0.02, axisLen * 0.02)
    const dot = new THREE.Mesh(
      new THREE.SphereGeometry(r, 16, 12),
      new THREE.MeshBasicMaterial({ color: 0xffffff, depthTest: false })
    )
    dot.renderOrder = 1000
    root.add(dot)
  }

  // ---- 6. 摆放 ----
  let centerLocal = new THREE.Vector3()
  if (mode === 'local') {
    // 世界中心 → 物体局部坐标，作为 root 的位置
    centerLocal = obj.worldToLocal(centerWorld.clone())
    root.position.copy(centerLocal)
    obj.add(root)

    // 缩放补偿：物体被放大 10 倍时，轴不应变成 10 倍长
    const ws = obj.getWorldScale(new THREE.Vector3())
    root.scale.set(
      ws.x !== 0 ? 1 / ws.x : 1,
      ws.y !== 0 ? 1 / ws.y : 1,
      ws.z !== 0 ? 1 / ws.z : 1
    )
  } else {
    root.position.copy(centerWorld)
    // 世界模式挂在物体所在的场景根上
    ;(obj.parent ?? obj).add(root)
  }

  const handle: CenterAxesHandle = {
    root,
    centerWorld,
    centerLocal,
    sizeVec,
    refresh() {
      const b = getWorldBox(obj)
      if (b.isEmpty()) return
      b.getCenter(centerWorld)
      b.getSize(sizeVec)
      if (mode === 'local') {
        centerLocal = obj.worldToLocal(centerWorld.clone())
        root.position.copy(centerLocal)
      } else {
        root.position.copy(centerWorld)
      }
    },
    dispose() {
      root.removeFromParent()
      root.traverse((o: any) => {
        o.geometry?.dispose?.()
        const m = o.material
        if (Array.isArray(m)) m.forEach((x: any) => x.dispose?.())
        else m?.dispose?.()
      })
    }
  }

  return handle
}

/** 销毁场景里所有中心轴（切换选中、进预览时调用） */
export function clearAllCenterAxes(scene: THREE.Scene | THREE.Object3D) {
  const list: THREE.Object3D[] = []
  scene.traverse((o) => {
    if (o.userData.isCenterAxisHelper) list.push(o)
  })
  list.forEach((o) => {
    o.removeFromParent()
    o.traverse((c: any) => {
      c.geometry?.dispose?.()
      const m = c.material
      if (Array.isArray(m)) m.forEach((x: any) => x.dispose?.())
      else m?.dispose?.()
    })
  })
}
```

#### 8.14.6 三个"找中间位置"的实用动作

有了中心点，这三个按钮几乎是顺手就该给的（用户真正想要的"找中心"其实是它们）：

```ts
/** 1. 把物体几何中心平移到世界原点（XZ 平面） */
export function centerToWorldXZ(obj: THREE.Object3D) {
  const c = getBoundingCenterWorld(obj)
  obj.position.x -= c.x
  obj.position.z -= c.z
  obj.updateMatrixWorld(true)
}

/** 2. 把物体放到另一个物体的正中心（同心对齐） */
export function centerToObject(obj: THREE.Object3D, target: THREE.Object3D, axes: 'xyz' | 'xz' | 'y' = 'xyz') {
  const c1 = getBoundingCenterWorld(obj)
  const c2 = getBoundingCenterWorld(target)
  if (axes === 'xyz' || axes === 'xz') {
    obj.position.x += c2.x - c1.x
    obj.position.z += c2.z - c1.z
  }
  if (axes === 'xyz' || axes === 'y') {
    obj.position.y += c2.y - c1.y
  }
  obj.updateMatrixWorld(true)
}

/** 3. 贴地：包围盒底面落到 y = 0 */
export function dropToFloor(obj: THREE.Object3D, floorY = 0) {
  const box = getWorldBox(obj)
  obj.position.y += floorY - box.min.y
  obj.updateMatrixWorld(true)
}
```

> 注意：以上三个函数都是**改 `position` 局部值**，前提是物体的父级没有旋转/斜切。父级有旋转时，位移方向会不对——这时要用 `worldToLocal` 换算方向向量。第一版可以只在"父级无旋转"时启用这几个按钮，其余情况置灰并提示。

#### 8.14.7 工具栏交互与状态机

```
状态：showCenterAxis: boolean、showBox: boolean、axisSize: number | 'auto'
      选中：selectedIds: string[]

onSelectChange(ids)
  ├─ clearAllCenterAxes(scene)          // 先清旧的，避免叠加
  ├─ if (!showCenterAxis || ids.length === 0) return
  ├─ 单选 → createCenterAxes(obj, { size, withBox, withDot: true })
  └─ 多选 → 每个物体各建一组 + 另建一组"整体包围盒中心"轴（mode: 'world'）

onTransformEnd()        // Gizmo 拖动结束
  └─ 每组 handle.refresh()   // local 模式其实不变，world 模式与多选才需要

onToggleAxis()          // 点工具栏按钮 / 按 X
  └─ 打开 → onSelectChange(selectedIds)；关闭 → clearAllCenterAxes(scene)

onEnterPreview()        // 切到运行预览
  ├─ 记住 showCenterAxis
  └─ clearAllCenterAxes(scene)         // 预览里一根都不许有

onExitPreview()
  └─ if (记住为 true) onSelectChange(selectedIds)
```

**关键顺序**：`clearAllCenterAxes` 必须在 `createCenterAxes` 之前。否则每次切换选中就多一组轴，切 20 次后场景里 20 组彩色线，还查不出是哪来的。

#### 8.14.8 缩放补偿与旋转跟随（两个容易做错的地方）

**问题 1：轴被物体缩放拉长。**
把轴挂到 `mesh` 下，`mesh.scale = (10,10,10)` 时轴长也变 10 倍。解决：按世界缩放取倒数补偿（代码里那句 `root.scale.set(1/ws.x, ...)`）。

**问题 2：非等比缩放会让轴变形。**
`mesh.scale = (2, 1, 1)` 时，父级矩阵含非等比缩放，轴的 X 分量会被拉长、Y/Z 不变，看起来"轴不是直角"。这是矩阵本身的性质，无法完全消除。两种处理：

- 编辑期允许（只是辅助线，能看出方向就够）；
- 要绝对正，就用 `mode: 'world'`（挂在场景，不受父级缩放影响），代价是不跟随旋转。

**问题 3：旋转后要不要重算？**
`mode: 'local'` 挂在物体下，物体绕自身中心旋转时，局部中心**不变**，所以不用重算，轴自然跟着转——这正是"旋转时找方向"想要的效果。

#### 8.14.9 多选时显示什么

| 选中数 | 显示 |
|---|---|
| 0 | 不显示 |
| 1 | 该物体的中心轴（local 模式，跟随旋转） |
| ≥2 | 每个物体各一组（细一点，`axisSize × 0.6`）+ 一组**整体包围盒中心轴**（world 模式，粗一点） |

整体包围盒用 `getGroupBoundingCenter(objs)`，这样"把这一组东西整体旋转/对齐"时有个共同参考点。

#### 8.14.10 轴长与显示配置

| 配置 | 值 | 说明 |
|---|---|---|
| 轴长 | `auto` / 2 / 5 / 8 / 15 | `auto` = `max(包围盒最大边 × 0.6, 1)` |
| 是否显示包围盒 | 开 / 关 | `Box3Helper`，青色 |
| 是否显示中心点 | 开 / 关 | 白色小球，半径 = 轴长 × 0.02 |
| 是否穿透显示 | 开（默认）/ 关 | `material.depthTest = false` + `renderOrder = 999` |
| 轴不透明度 | 0.95 | `material.opacity`，需 `transparent: true` |

> **穿透显示默认开**：编辑器里轴被设备挡住等于没有。`depthTest = false` 会让它在所有物体前面绘制——这正是辅助线要的效果。但如果轴出现在不该出现的位置（比如在墙后），那是坐标算错了，不是 `depthTest` 的问题。

#### 8.14.11 不持久化规则（必须写死）

| 事项 | 规则 |
|---|---|
| 存进 `doc_json` / `binding_json` | ❌ 绝不 |
| 存进 `scene_version` 快照 | ❌ |
| 导出 GLB / 工程包 | ❌ 导出前 `clearAllCenterAxes` |
| 进入运行/预览 | ❌ 强制清除 |
| 可被点位绑定 | ❌ 不在 `PROP3D_META` 内，绑定面板不显示 |
| 参与射线拾取 | ❌ `root.userData.isCenterAxisHelper = true`，`pick()` 里过滤掉 |
| 计入性能统计 | 忽略（draw call 统计时跳过） |

**为什么这么严**：它是"看得见的调试工具"，不是"画面内容"。一旦混进配置，就会出现"用户在编辑器里看到一组彩色的轴，发布后大屏上多了一组彩色的轴，但谁都找不到它在哪配的"这种事故。

对应的拾取过滤：

```ts
export function pickFiltered(ev: PointerEvent, camera: THREE.Camera, dom: HTMLElement, scene: THREE.Scene) {
  const hits = pick(ev, camera, dom, scene)
  return hits.filter(h => {
    let o: THREE.Object3D | null = h.object
    while (o) {
      if (o.userData.isCenterAxisHelper) return false
      o = o.parent
    }
    return true
  })
}
```

导出前清理：

```ts
function exportGLB() {
  clearAllCenterAxes(scene)          // 先清辅助对象
  const exporter = new GLTFExporter()
  exporter.parse(scene, (buf) => saveFile(buf), (err) => console.error(err), { binary: true })
}
```

#### 8.14.12 边界情况

| 情况 | 表现 | 处理 |
|---|---|---|
| 空 `Group`、无几何体 | `Box3` 为 `empty` | 抛错 + 工具栏提示"该对象没有可见几何体，无法计算中心" |
| 模型还没加载完 | 包围盒为 0 | 等 `loadAsync` 完成后才允许开轴 |
| 物体在 `visible = false` | `Box3.setFromObject` 仍能算 | 允许（便于"先定位再显示"） |
| GLTF 多 mesh 组合 | `setFromObject` 自动含所有子节点 | 拿到的是整体中心，符合预期 |
| 物体被删除 | 轴悬空 | 删除节点时同步 `handle.dispose()` |
| 复制画面 | `__CENTER_AXES__` 会被复制进克隆体 | 克隆后遍历删除 `isCenterAxisHelper` 节点 |
| 切换选中频繁 | 轴数量累积 | `clearAllCenterAxes` 前置 |
| 轴长 auto 但模型很小（0.05 m） | 轴比模型大 20 倍 | 下限 1 m 会显得过大，可加 `max(0.1, ...)` 下限，或按 `镜头距离 × 0.1` 定 |

#### 8.14.13 验收清单

- [ ] 选中任意 mesh，点击工具栏按钮，中心出现红绿蓝三轴，位置在**几何中心**（不是 pivot）
- [ ] 旋转物体，轴跟着旋转，始终贴合物体朝向
- [ ] 物体缩放 10 倍，轴长保持不变（缩放补偿生效）
- [ ] 切换选中另一个物体，旧轴消失，新轴出现（不叠加）
- [ ] 关闭开关，场景里一根轴都没有
- [ ] 进入预览/运行，一根轴都没有；回到编辑，开关状态恢复
- [ ] 保存并重新打开画面，配置里搜不到任何"axes"字样
- [ ] 导出 GLB，用外部查看器打开看不到彩色轴
- [ ] 点击轴本身，不会选中设备（拾取过滤生效）
- [ ] 反复切换 50 次选中，`renderer.info.memory.geometries` 不持续增长（无泄漏）

---

## 第 9 章 三维运行页详细设计

### 9.1 初始化顺序（顺序错了会白屏）

```
1. 创建 Renderer（canvas 挂到容器）
2. 设置 outputColorSpace / toneMapping / shadowMap / pixelRatio
3. 创建 Scene
4. 按 cameras[] 创建当前 Camera 与 Controls
5. 按 lighting 创建灯光
6. 加载 HDR 环境（可选）
7. 加载模型（LoadingManager 统一进度）
8. 按 nodes[] 应用覆盖（变换、材质、可见性）
9. 重建绑定索引（nodeId → THREE.Object3D）
10. fetchLatest(tags) → 首帧求值 → 渲染
11. subscribe(tags) → 进入增量刷新
12. 启动按需渲染循环
```

**关键**：第 8 步必须在第 10 步之前。否则首帧渲染时材质还没覆盖，会闪一下原始颜色。

### 9.2 资源加载与进度

```ts
const manager = new THREE.LoadingManager()
manager.onProgress = (url, loaded, total) => progress.value = loaded / total
manager.onError = (url) => errors.push(url)

const gltfLoader = new GLTFLoader(manager)
const draco = new DRACOLoader().setDecoderPath('/draco/')
gltfLoader.setDRACOLoader(draco)

const gltf = await gltfLoader.loadAsync(model.url)
```

- 模型超过 5 MB 时显示进度条，不要"白屏等到出现"；
- 加载失败要有明确提示（哪个 URL、什么错误），并允许"跳过该模型继续"；
- 多模型并行加载，但**按 priority 排序**，主厂房先出；
- 加载完成后 `renderer.compile(scene, camera)` 预编译 shader，消除"第一帧卡 1 秒"。

### 9.3 渲染循环：按需渲染

```ts
let needsRender = true
let rafId = 0

function requestRender() {
  needsRender = true
  if (!rafId) rafId = requestAnimationFrame(loop)
}

function loop() {
  rafId = 0
  if (!needsRender) return
  needsRender = false
  controls.update()       // 有阻尼时必须
  mixer?.update(clock.getDelta())
  renderer.render(scene, camera)
  // 如果动画在播 / 阻尼未停，继续下一帧
  if (mixerActive || controls.enableDamping && controls.__moving) requestRender()
}
```

**为什么不用 `setAnimationLoop` 常驻**：

- 大屏 7×24 挂机，常驻渲染让 GPU 满载、风扇狂转、机器寿命下降；
- 静止画面本来就不需要重绘；
- 只在"数据变化 / 相机变化 / 动画播放"时渲染，GPU 占用可降到 1% 以下。

代价：`mixer` 动画、`autoRotate`、阻尼惯性期间必须持续请求下一帧，否则会卡住。所以 `requestRender` 要能被这些"持续型"状态反复触发。

### 9.4 求值器（useBinding3DRunner）

```ts
function resolveBinding3D(item: Binding3DItem, valueMap: PointValueMap): any {
  if (!item.tag || item.enabled === false) return undefined
  const pack = valueMap[item.tag]
  if (!pack || pack.Msg !== 'ok' || pack.Value === null || pack.Value === undefined) {
    return item.invalid !== undefined ? item.invalid : item.default
  }

  let calcValue: any = pack.Value
  if (item.calc) {
    try { calcValue = safeEval(item.calc, { value: pack.Value }) }
    catch { return item.default }
  }

  for (const rule of item.conditions) {
    if (matchCondition(calcValue, rule.op, rule.val)) {
      return postProcess(item, rule.result)
    }
  }
  return postProcess(item, item.default)
}

function postProcess(item: Binding3DItem, v: any) {
  if (item.prop.startsWith('rotation') && item.inputUnit === 'deg' && typeof v === 'number') {
    return THREE.MathUtils.degToRad(v)
  }
  if (item.format && typeof v === 'number') {
    let s = v.toFixed(item.format.precision ?? 2)
    if (item.format.thousand) s = Number(s).toLocaleString('zh-CN')
    return (item.format.prefix ?? '') + s + (item.format.unit ?? '')
  }
  return v
}
```

`matchCondition` 与 2D **完全共用同一份实现**（12 个算子），不重复写。

### 9.5 写入器（writeProp）——3D 的核心 30 行

```ts
const NEEDS_UPDATE = new Set([
  'material.transparent', 'material.map', 'material.alphaMap', 'material.normalMap',
  'material.aoMap', 'material.metalnessMap', 'material.roughnessMap', 'material.emissiveMap',
  'material.side', 'material.flatShading', 'material.vertexColors', 'material.blending'
])

function writeProp3D(node: THREE.Object3D, prop: string, value: any) {
  // 1. 实例化颜色：instanceColor[i]
  const inst = prop.match(/^instanceColor\[(\d+)\]$/)
  if (inst) {
    const mesh = node as THREE.InstancedMesh
    mesh.setColorAt(Number(inst[1]), new THREE.Color(value))
    if (mesh.instanceColor) mesh.instanceColor.needsUpdate = true
    return
  }

  // 2. 整体向量：position / rotation / scale
  if ((prop === 'position' || prop === 'rotation' || prop === 'scale') && Array.isArray(value)) {
    (node[prop] as THREE.Vector3).set(value[0], value[1], value[2])
    node.updateMatrix()
    return
  }

  // 3. 逐级解析路径
  const segs = prop.split('.')
  let obj: any = node
  for (let i = 0; i < segs.length - 1; i++) {
    obj = obj?.[segs[i]]
    if (!obj) { console.warn('[binding3d] path not found', prop); return }
  }
  const last = segs[segs.length - 1]
  const cur = obj[last]

  // 4. 颜色对象必须走 set
  if (cur && cur.isColor) { cur.set(value); return }

  // 5. 枚举常量映射
  const meta = PROP3D_META[prop]
  if (meta?.enumMap && typeof value === 'string') {
    obj[last] = (THREE as any)[value] ?? meta.enumMap[value]
  } else {
    obj[last] = value
  }

  // 6. 需要重编 shader 的，打完标记
  if (NEEDS_UPDATE.has(prop) && obj?.isMaterial) obj.needsUpdate = true

  // 7. userData 变化时通知标注层
  if (prop.startsWith('userData.')) node.dispatchEvent({ type: 'userdata-changed' } as any)
}
```

**这 40 行就是 3D 版的"属性 → API"全部逻辑**，没有任何映射表，因为 `prop` 就是路径。

### 9.6 性能预算与自动降级

底栏常显：`FPS`、`draw calls`、`triangles`、`geometries`、`textures`。

降级策略（按顺序执行，达到目标 FPS 就停）：

| 级别 | 动作 | 预期收益 |
|---|---|---|
| L0 | 正常 | — |
| L1 | `pixelRatio` 从 2 降到 1.5 | GPU 填充率 −44% |
| L2 | 关闭阴影 `shadowMap.enabled = false` | 省一次全场景深度渲染 |
| L3 | 关闭后处理（bloom/outline） | 省若干全屏 pass |
| L4 | `pixelRatio` 降到 1.0 | 再 −55% |
| L5 | 远处设备隐藏（按相机距离 × LOD） | 减 draw call |
| L6 | 降到 20fps 渲染（隔帧） | CPU/GPU 均降 |
| L7 | 提示"设备性能不足，建议使用 2D 画面" | 兜底 |

```ts
// 每 2 秒采样一次
const sampler = { frames: 0, last: performance.now() }
function sampleFps() {
  sampler.frames++
  const now = performance.now()
  if (now - sampler.last >= 2000) {
    const fps = sampler.frames / ((now - sampler.last) / 1000)
    sampler.frames = 0
    sampler.last = now
    if (fps < stage.budget.minFps) degrade()
    else if (fps > stage.budget.targetFps * 1.6) upgrade()  // 缓慢回升
  }
}
```

### 9.7 交互：点设备 → 看到数据

```ts
renderer.domElement.addEventListener('pointerdown', (ev) => {
  downPos = { x: ev.clientX, y: ev.clientY }
})
renderer.domElement.addEventListener('pointerup', (ev) => {
  // 拖动过的不算点击（避免转视角时误触发）
  if (Math.hypot(ev.clientX - downPos.x, ev.clientY - downPos.y) > 5) return
  const hits = pick(ev, camera, renderer.domElement)
  if (!hits.length) return
  const node = findNamedAncestor(hits[0].object)
  if (!node) return
  const cfg = nodeMap.get(node.name)
  handleClick(cfg)   // 按 onClick.type 分发
})
```

`handleClick` 的五种去向（前两种与 2D 事件动作同名同义）：

| type | 行为 | 对应 2D 事件动作 |
|---|---|---|
| `popup` | 弹窗打开目标 2D 画面（全局弹窗栈，最多叠 3 层） | `popupPanel` |
| `scene3d` | 切换画面：目标 2D 走正式运行页，目标 3D 原地换场景；`focus` 指定进入后要定位的节点 | `openScreen` + `focus` |
| `panel2d` | 侧滑打开该设备的 2D 详情画面（3D 专属） | — |
| `camera` | 相机平滑飞到该预设（3D 专属，`transitionMs` 内插值） | — |
| `url` | 新窗口打开链接（**必须做 URL 白名单校验**） | — |

相机平滑过渡：

```ts
function flyTo(preset: CameraPreset, ms = 800) {
  const fromPos = camera.position.clone()
  const fromTarget = controls.target.clone()
  const toPos = new THREE.Vector3(...preset.position)
  const toTarget = new THREE.Vector3(...preset.target)
  const t0 = performance.now()
  const tick = () => {
    const k = Math.min(1, (performance.now() - t0) / ms)
    const e = k < 0.5 ? 2 * k * k : 1 - Math.pow(-2 * k + 2, 2) / 2   // easeInOutQuad
    camera.position.lerpVectors(fromPos, toPos, e)
    controls.target.lerpVectors(fromTarget, toTarget, e)
    controls.update(); requestRender()
    if (k < 1) requestAnimationFrame(tick)
  }
  tick()
}
```

### 9.8 生命周期与资源释放

```ts
onBeforeUnmount(() => {
  renderer.setAnimationLoop(null)
  cancelAnimationFrame(rafId)
  unsubscribe()
  controls.dispose()
  tc?.dispose()
  composer?.dispose()
  deepDispose(scene)          // geometry / material / texture 全释放
  renderer.dispose()
  renderer.forceContextLoss() // 强制丢弃 WebGL 上下文
})
```

**必须调 `forceContextLoss()`**。SPA 里反复进出 3D 页面，如果不丢上下文，浏览器最多允许 8~16 个 WebGL 上下文，超了就"新页面全黑"——这是线上最常被投诉的 3D bug，且极难复现。

### 9.9 大屏适配

- 容器尺寸用 `ResizeObserver` 监听，`renderer.setSize(w, h, false)` + `camera.aspect = w / h` + `updateProjectionMatrix()`；
- **不要**在 `resize` 里重建场景；
- 全屏用 `requestFullscreen()`；
- 1920×1080 设计稿在 4K 屏上：`pixelRatio` 提到 2 就够，不要按实际像素设（会糊并掉帧）；
- 多屏拼接（如 3×2）时提供"视口偏移"参数，分别渲染不同相机 —— 用 `renderer.setViewport()` + `setScissor()` 单上下文多视口，比开 6 个 canvas 省一半显存。

### 9.10 常见异常与表现

| 现象 | 原因 | 处理 |
|---|---|---|
| 全黑 | 相机在模型内部 / `near` 太大 / 灯光全无 | 自动适配相机、加环境光兜底 |
| 模型巨大或极小 | 单位不是米（CAD 毫米） | 加载后按包围盒归一化到米 |
| 远近闪烁（z-fighting） | `near/far` 比例过大 | `near ≥ 0.1`，`far ≤ 3×场景尺寸` |
| 改一个设备全变红 | 共享材质 | `ensureOwnMaterial()` |
| 透明不生效 | 忘设 `transparent` 或未 `needsUpdate` | 写 `transparent: true` 并标脏 |
| 内存持续上涨 | 未 dispose geometry/texture | `deepDispose` |
| 进出页面几次后全黑 | WebGL 上下文超限 | `forceContextLoss()` |
| 文字糊成一团 | 用 Sprite 贴图写中文 | 改用 `CSS2DObject` |
| 模型亮得发白 | 材质是 `MeshBasicMaterial` 又叠了 HDR | 换 Standard 或降 `envMapIntensity` |
| 首帧卡 1 秒 | shader 未预编译 | `renderer.compile()` |

---

## 第 10 章 MySQL 表设计

### 10.1 设计原则

1. **3D 不是新系统，是 `scene` 表的新类型**——画面主表、版本表、绑定汇总表全部共用；
2. 画面主文档统一存 `doc_json`（2D 存 `{stage, svgRaw}`，3D 存 `{stage, models, nodes, cameras, lighting, hotspots}`）；
3. 绑定统一存 `binding_json`（结构同构，都是 `bindings[]` 数组）；
4. 模型文件本身**不进库**，只存 `url` + 统计信息（大小、面数），实体文件在现有文件服务；
5. 节点索引表 `scene_3d_node` 是冗余表，用于"按节点名反查绑定""节点清单搜索"，可从 `doc_json` 重建；
6. 不建用户/角色/权限表，不建文件/资源表。

### 10.2 ER 关系

```
project 1 ── n scene (scene_type: 2d | 3d | hybrid)
scene   1 ── n scene_version
scene   1 ── n scene_binding   （绑定汇总，2D/3D 共用）
scene   1 ── n scene_3d_node   （3D 节点索引，仅 scene_type=3d）
scene   1 ── n scene_3d_model  （3D 模型引用，仅 scene_type=3d）
point_dict 1 ── n scene_binding
```

### 10.3 `scene` 表（画面主表，改造）

```sql
CREATE TABLE scene (
  id            BIGINT       NOT NULL AUTO_INCREMENT,
  project_id    BIGINT       DEFAULT NULL,
  scene_code    VARCHAR(64)  NOT NULL COMMENT '画面编码，全局唯一',
  scene_name    VARCHAR(128) NOT NULL COMMENT '画面名称',
  scene_type    VARCHAR(16)  NOT NULL DEFAULT '2d' COMMENT '2d | 3d | hybrid',
  -- 画布参数（2D/3D 共用）
  stage_width   INT          NOT NULL DEFAULT 1920,
  stage_height  INT          NOT NULL DEFAULT 1080,
  bg_color      VARCHAR(32)  DEFAULT '#0b1220',
  -- 2D 专用
  svg_xml       MEDIUMTEXT   COMMENT '2D：SVG 原文（冗余，便于直接输出）',
  -- 统一主文档
  doc_json      MEDIUMTEXT   NOT NULL COMMENT '画面主文档：2D={stage,svgRaw} 3D={stage,models,nodes,cameras,lighting,hotspots}',
  binding_json  MEDIUMTEXT   NOT NULL COMMENT '绑定配置：{version,sceneCode,points,bindings,runtime}',
  -- 3D 专用统计（冗余，列表页展示用）
  model_manifest JSON        COMMENT '[{modelId,url,sizeBytes,triangles,nodeCount}]',
  node_count    INT          NOT NULL DEFAULT 0,
  binding_count INT          NOT NULL DEFAULT 0,
  -- 生命周期
  status        VARCHAR(16)  NOT NULL DEFAULT 'draft' COMMENT 'draft | published | offline',
  current_version INT        NOT NULL DEFAULT 0,
  published_at  DATETIME     DEFAULT NULL,
  remark        VARCHAR(500) DEFAULT '',
  created_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  deleted       TINYINT      NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  UNIQUE KEY uk_scene_code (scene_code),
  KEY idx_project_type (project_id, scene_type),
  KEY idx_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

> **迁移说明**：2D 现有数据把 `{stage, svgRaw}` 写入 `doc_json`，`svg_xml` 保留为冗余字段（老接口仍可读）。这样 2D/3D/后端接口完全同构，只有一个 `scene_type` 分支。

### 10.4 `scene_version` 表（版本快照，共用）

```sql
CREATE TABLE scene_version (
  id             BIGINT      NOT NULL AUTO_INCREMENT,
  scene_id       BIGINT      NOT NULL,
  version_no     INT         NOT NULL,
  doc_json       MEDIUMTEXT  NOT NULL COMMENT '该版本画面主文档',
  binding_json   MEDIUMTEXT  NOT NULL COMMENT '该版本绑定配置',
  snapshot_meta  JSON        COMMENT '画布参数、模型统计、节点数、绑定数、修改摘要',
  change_note    VARCHAR(255) DEFAULT '',
  created_by     BIGINT      DEFAULT NULL,
  created_at     DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_scene_version (scene_id, version_no),
  KEY idx_scene (scene_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

### 10.5 `scene_binding` 表（绑定汇总，2D/3D 共用，改造）

```sql
CREATE TABLE scene_binding (
  id             BIGINT       NOT NULL AUTO_INCREMENT,
  scene_id       BIGINT       NOT NULL,
  scene_type     VARCHAR(16)  NOT NULL COMMENT '2d | 3d，便于按类型统计',
  -- 目标对象
  element_id     VARCHAR(64)  NOT NULL COMMENT '2D=SVG元素id；3D=nodeId',
  element_kind   VARCHAR(16)  DEFAULT '' COMMENT '2D=rect/text…；3D=mesh/group/light/sprite',
  element_title  VARCHAR(128) DEFAULT '' COMMENT '展示名',
  model_id       VARCHAR(64)  DEFAULT '' COMMENT '3D：所属模型',
  -- 属性
  prop_name      VARCHAR(64)  NOT NULL COMMENT '2D=SVG属性名；3D=点路径如 material.color',
  prop_type      VARCHAR(16)  NOT NULL COMMENT 'color|number|boolean|enum|string|vector3|angle',
  -- 点位
  point_tag      VARCHAR(512) NOT NULL COMMENT '采集服务 TAG（唯一键）',
  point_name     VARCHAR(128) DEFAULT '',
  -- 规则摘要
  rule_summary   VARCHAR(500) DEFAULT '' COMMENT '如 gt45:#ff0000; gt40:#ffaa00; 默认:#999999',
  condition_count INT         NOT NULL DEFAULT 0,
  default_value  VARCHAR(255) DEFAULT '',
  invalid_value  VARCHAR(255) DEFAULT '',
  calc_expr      VARCHAR(255) DEFAULT '',
  priority       INT          NOT NULL DEFAULT 0,
  enabled        TINYINT      NOT NULL DEFAULT 1,
  created_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_scene (scene_id),
  KEY idx_point (point_tag(191)),
  KEY idx_scene_point (scene_id, point_tag(191)),
  KEY idx_element (scene_id, element_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

> `point_tag` 用 `VARCHAR(512)` + 前缀索引 `(191)`：TAG 是路径式中文长串，全字段索引进 InnoDB 会超长（utf8mb4 下 512×4 = 2048 字节，超过 767/3072 限制的边界），前缀索引足够区分。

### 10.6 `scene_3d_node` 表（3D 节点索引）

```sql
CREATE TABLE scene_3d_node (
  id           BIGINT       NOT NULL AUTO_INCREMENT,
  scene_id     BIGINT       NOT NULL,
  node_id      VARCHAR(64)  NOT NULL COMMENT '与 glTF Object3D.name 一致',
  model_id     VARCHAR(64)  NOT NULL,
  title        VARCHAR(128) DEFAULT '',
  kind         VARCHAR(16)  NOT NULL COMMENT 'group|mesh|light|camera|sprite|points|line',
  node_group   VARCHAR(64)  DEFAULT '' COMMENT '业务分组，如"泵组"',
  visible      TINYINT      NOT NULL DEFAULT 1,
  binding_count INT         NOT NULL DEFAULT 0,
  created_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_scene_node (scene_id, node_id),
  KEY idx_scene_model (scene_id, model_id),
  KEY idx_title (title)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

用途：

- 编辑器打开时快速拿节点清单（不必解析整个 `doc_json`）；
- 搜索"名称含泵的节点"；
- 统计"哪些节点有绑定、哪些没绑"（未绑定的设备是个交付漏项，这是实际项目里最常被问的问题）；
- 删除节点时校验是否还有绑定引用。

### 10.7 `scene_3d_model` 表（模型引用）

```sql
CREATE TABLE scene_3d_model (
  id           BIGINT       NOT NULL AUTO_INCREMENT,
  scene_id     BIGINT       NOT NULL,
  model_id     VARCHAR(64)  NOT NULL,
  title        VARCHAR(128) DEFAULT '',
  file_url     VARCHAR(1024) NOT NULL COMMENT '现有文件服务返回的 URL',
  file_size    BIGINT       DEFAULT 0 COMMENT '字节',
  compressed   VARCHAR(16)  DEFAULT 'none' COMMENT 'none|draco|meshopt',
  triangle_count INT        DEFAULT 0,
  node_count   INT          DEFAULT 0,
  material_count INT        DEFAULT 0,
  texture_count INT         DEFAULT 0,
  bbox_json    JSON         COMMENT '包围盒 {min:[x,y,z],max:[x,y,z]}',
  created_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_scene_model (scene_id, model_id),
  KEY idx_scene (scene_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

> 这张表的 `triangle_count` / `node_count` 是**交付质量指标**：一个车间如果三角面超过 80 万，就该回去减面了。后端在保存时按这些字段做总量校验（第 14 章）。

### 10.8 `point_dict` 表（复用，2D/3D 共用）

沿用 2D 文档定义，唯一键就是采集服务的 `Tag`：

```sql
CREATE TABLE point_dict (
  id          BIGINT       NOT NULL AUTO_INCREMENT,
  project_id  BIGINT       DEFAULT NULL,
  point_tag   VARCHAR(512) NOT NULL COMMENT '采集服务 Tag，唯一键',
  point_name  VARCHAR(128) NOT NULL,
  data_type   VARCHAR(16)  NOT NULL DEFAULT 'float',
  unit        VARCHAR(32)  DEFAULT '',
  point_group VARCHAR(128) DEFAULT '',
  source      VARCHAR(64)  DEFAULT '',
  remark      VARCHAR(500) DEFAULT '',
  status      VARCHAR(16)  NOT NULL DEFAULT 'enabled',
  created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  deleted     TINYINT      NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  UNIQUE KEY uk_point_tag (point_tag(191)),
  KEY idx_project_group (project_id, point_group),
  KEY idx_name (point_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

### 10.9 保存时的事务流程

```
BEGIN
  1. UPDATE scene SET doc_json=?, binding_json=?, model_manifest=?, 
       node_count=?, binding_count=?, stage_*=?, updated_at=NOW()
  2. DELETE FROM scene_binding WHERE scene_id=?
     INSERT 重新解析 binding_json 的每一条
  3. DELETE FROM scene_3d_node WHERE scene_id=?     -- 仅 3d
     INSERT 重新解析 nodes[]
  4. DELETE FROM scene_3d_model WHERE scene_id=?    -- 仅 3d
     INSERT 重新解析 models[]
  5. INSERT INTO scene_version (...)
  6. UPDATE scene SET current_version = 新版本号
COMMIT
```

**注意**：第 2~4 步是"先删后插"，不要用增量 diff——3D 配置变化频繁，diff 逻辑又难又容易出错，全量重建在几百条量级下毫秒完成。

---

## 第 11 章 后端接口设计

### 11.1 接口一览

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/scenes` | 画面列表（支持 `sceneType` 过滤） |
| POST | `/api/scenes` | 新建画面（含 `sceneType`） |
| GET | `/api/scenes/:id` | 画面详情（含 `doc_json` + `binding_json`） |
| PUT | `/api/scenes/:id` | 保存画面 |
| DELETE | `/api/scenes/:id` | 删除（软删） |
| POST | `/api/scenes/:id/copy` | 复制画面（**重新生成全部 nodeId**） |
| POST | `/api/scenes/:id/publish` | 发布 |
| POST | `/api/scenes/:id/offline` | 下线 |
| GET | `/api/scenes/:id/versions` | 版本列表 |
| GET | `/api/scenes/:id/versions/:no` | 某版本详情 |
| POST | `/api/scenes/:id/rollback/:no` | 回滚到某版本 |
| POST | `/api/scenes/:id/validate` | 校验配置（保存前预检） |
| GET | `/api/runtime/:sceneCode` | 运行页取数（只返回已发布） |
| GET | `/api/runtime/:sceneCode/bindings` | 运行页取绑定 + 点位清单 |
| GET | `/api/scenes/:id/nodes` | 节点清单（3D，供树/搜索） |
| GET | `/api/scenes/:id/models` | 模型清单 |
| GET | `/api/models` | 模型库（可选，复用文件服务列表） |
| GET | `/api/bindings/search` | 按 TAG / 节点 / 画面反查绑定 |

### 11.2 关键接口定义

#### 11.2.1 新建画面

```
POST /api/scenes
{
  "sceneCode": "SCN_ROOM_001",
  "sceneName": "1号泵房三维",
  "sceneType": "3d",
  "stage": { "width": 1920, "height": 1080, "bgColor": "#0b1220" },
  "remark": ""
}
→ 200 { "id": 21, "sceneCode": "...", "currentVersion": 0 }
```

#### 11.2.2 保存画面

```
PUT /api/scenes/:id
{
  "doc": { "stage": {...}, "models": [...], "nodes": [...], "cameras": [...], "lighting": {...}, "hotspots": [...] },
  "binding": { "version":"1.0", "sceneCode":"...", "points":[...], "bindings":[...], "runtime":{...} },
  "changeNote": "调整泵组颜色规则"
}
→ 200 { "currentVersion": 7, "warnings": [] }
→ 422 { "errors": [
     { "code": "PROP_NOT_FOUND", "bindingIndex": 3, "message": "prop 'material.colorr' 不在属性表内" },
     { "code": "TYPE_MISMATCH", "bindingIndex": 7, "message": "opacity 输出 2 超出 0~1" }
   ] }
```

**校验失败必须带 `bindingIndex`**，前端才能定位到具体那一行。

#### 11.2.3 运行页取数

```
GET /api/runtime/SCN_ROOM_001
{
  "sceneCode": "SCN_ROOM_001",
  "sceneType": "3d",
  "stage": {...},
  "doc": {...},              // 3D: models/nodes/cameras/lighting/hotspots
  "binding": {...},
  "tags": ["/净水站/315/DB1/1#泵运行状态", ...],
  "version": 7,
  "publishedAt": "2026-12-05T10:00:00+08:00"
}
```

> 运行接口一次返回 `doc` + `binding` + `tags`，前端一次请求即可开始加载。不要拆成三个接口——3D 初始化对串行请求非常敏感。

#### 11.2.4 校验接口

```
POST /api/scenes/:id/validate
{ "doc": {...}, "binding": {...} }
→ 200 {
  "ok": false,
  "errors": [
    { "level": "error", "code": "NODE_ID_DUPLICATE", "path": "nodes[12]", "message": "nodeId EQ_PUMP_001 重复" },
    { "level": "error", "code": "PROP_KIND_MISMATCH", "path": "bindings[5]", "message": "light 节点不能绑定 material.color" },
    { "level": "warn",  "code": "NODE_UNBOUND", "path": "nodes[18]", "message": "节点 EQ_VALVE_003 无任何绑定" }
  ],
  "stats": { "nodeCount": 42, "bindingCount": 31, "triangles": 386000, "modelBytes": 12482944 }
}
```

`warn` 不阻止保存，`error` 阻止。

#### 11.2.5 绑定反查

```
GET /api/bindings/search?tag=/净水站/315/DB1/1%23泵运行状态
→ [
  { "sceneId": 21, "sceneCode": "SCN_ROOM_001", "sceneType": "3d",
    "elementId": "EQ_PUMP_001", "elementTitle": "1号泵",
    "propName": "material.color", "ruleSummary": "eq1:#d92b2b; 默认:#9aa0a6" },
  { "sceneId": 8, "sceneCode": "SCN_FLOW_001", "sceneType": "2d",
    "elementId": "elem_9f3c2a1b", "elementTitle": "1号泵方块",
    "propName": "fill", "ruleSummary": "..." }
]
```

这一个接口把 2D 和 3D 打通了——**用户问"这个点位被哪些画面用了"，一次就能看全**，不用分两套系统查。

### 11.3 接口层的三条约定

1. **`doc_json` 与 `binding_json` 后端不做结构解析**（除汇总表重建），原样存取。理由：结构会持续演进，后端解析会导致"每加一个字段就要发后端版本"；汇总表需要的字段用容错方式取。
2. **保存必带版本**：提交时可带 `baseVersion`，若与当前版本不一致返回 `409 版本冲突`，避免两人同时编辑互相覆盖。
3. **发布不复制数据**：`publish` 只是把 `status` 改为 `published` 并记录 `published_at`，运行页读的就是当前版本。若要"发布后编辑不影响线上"，则改为"发布时把当前 `doc_json` 快照写入 `scene_published`"（第一版可不做，用版本号区分）。

---

## 第 12 章 前端工程结构

```
src/
├── views/
│   ├── scene/                     # 画面管理（2D/3D 共用）
│   │   ├── SceneListPage.vue
│   │   └── SceneFormDialog.vue
│   ├── editor2d/                  # 2D 编辑器（已有）
│   ├── editor3d/                  # 3D 编辑器（新增）
│   │   ├── Editor3DPage.vue       # 主页面 + 布局
│   │   ├── Viewport3D.vue         # WebGL 视口容器
│   │   ├── NodeTree.vue           # 左栏节点树
│   │   ├── MaterialPanel.vue      # 材质面板
│   │   ├── TransformPanel.vue     # 变换面板
│   │   ├── Binding3DPanel.vue     # 绑定面板
│   │   ├── CameraPresetPanel.vue  # 相机预设
│   │   ├── HotspotPanel.vue       # 热点
│   │   └── PerfBar.vue            # 底栏性能
│   ├── runtime3d/
│   │   └── Runtime3DPage.vue
│   └── point/                     # 点位字典（共用）
├── three/                         # three.js 封装层（纯 TS，无 Vue）
│   ├── core/
│   │   ├── createRenderer.ts      # 渲染器创建与参数
│   │   ├── createCamera.ts        # 相机与预设切换
│   │   ├── createControls.ts      # OrbitControls + TransformControls
│   │   ├── renderLoop.ts          # 按需渲染
│   │   └── resize.ts              # ResizeObserver
│   ├── loader/
│   │   ├── loadModel.ts           # GLTF + Draco + KTX2
│   │   └── loadEnvironment.ts     # HDR + PMREM
│   ├── scene/
│   │   ├── applyNodeConfig.ts     # 把 nodes[] 覆盖到场景
│   │   ├── applyLighting.ts
│   │   ├── buildNodeIndex.ts      # nodeId → Object3D 映射
│   │   └── ensureOwnMaterial.ts   # 写时复制
│   ├── binding/
│   │   ├── resolveBinding3D.ts    # 求值
│   │   ├── writeProp3D.ts         # 写入（含 needsUpdate）
│   │   └── propMeta3d.ts          # PROP3D_META 表
│   ├── interaction/
│   │   ├── pick.ts                # 射线拾取
│   │   ├── hover.ts               # 悬停高亮
│   │   └── clickHandler.ts        # 点击分发
│   ├── edit/
│   │   ├── gizmo.ts               # TransformControls 封装
│   │   ├── align3d.ts             # 对齐/分布纯函数
│   │   ├── history3d.ts           # 命令栈
│   │   └── nodeNaming.ts          # 节点名规范化与校验
│   ├── annotate/
│   │   ├── css2d.ts               # CSS2DRenderer 标注
│   │   └── sprite.ts              # Sprite 图标
│   ├── perf/
│   │   ├── stats.ts               # FPS/面数采样
│   │   └── degrade.ts             # 自动降级
│   └── utils/
│       ├── dispose.ts             # 深度释放
│       └── box.ts                 # Box3 工具
├── composables/
│   ├── useScene3D.ts              # 场景生命周期封装
│   ├── useBinding3DRunner.ts      # 绑定求值 + 批量刷新
│   ├── useNodeSelection.ts        # 选中态
│   ├── useHistory3D.ts
│   └── usePointSubscribe.ts       # 与 2D 共用
├── api/
│   ├── scene.ts
│   ├── binding.ts
│   └── model.ts
└── types/
    ├── scene3d.ts                 # 第 5 章全部类型
    └── binding3d.ts               # 第 6 章全部类型
```

**分层铁律**：`src/three/` 里**不允许出现 Vue 的 import**。这一层是纯 TS 模块，输入是数据、输出是对象，可以被单测覆盖。Vue 只在 `views/` 和 `composables/` 里调用它。

### 12.1 路由

| 路径 | 页面 |
|---|---|
| `/scenes` | 画面管理（列表含 2D/3D 筛选） |
| `/editor/2d/:sceneId` | 2D 编辑器 |
| `/editor/3d/:sceneId` | 3D 编辑器 |
| `/runtime/:sceneCode` | 运行页（按 `sceneType` 动态加载 2D/3D 运行组件） |
| `/points` | 点位字典 |

运行页用**动态 import 分流**，2D 画面不会下载 three.js（约 600 KB gzip 后 ⌀150 KB+），3D 画面不会下载 svg.js。

### 12.2 状态划分

| store | 内容 |
|---|---|
| `sceneStore` | `sceneType`、`doc`、`binding`、`currentVersion`、脏标记 |
| `nodeStore` | 节点清单、选中 `nodeId[]`、展开状态、搜索词 |
| `bindingStore` | 绑定列表（**与 `doc` 分开存**，改绑定不触发 3D 重建） |
| `historyStore` | 命令栈（3D 命令与 2D 命令分开，避免混栈） |
| `perfStore` | FPS、draw calls、triangles |
| `pointStore` | 点位字典缓存（共用） |

**关键**：`bindingStore` 独立于场景对象。改一条绑定规则只更新 JSON 与运行时求值器，**不重建 three.js 场景**。

---

## 第 13 章 画面管理与 2D/3D 统一

### 13.1 列表页

统一列表，按 `sceneType` 用不同图标与缩略图：

| 列 | 2D | 3D |
|---|---|---|
| 缩略图 | SVG 首屏截图 | 模型首帧渲染截图 |
| 类型标签 | `二维`（蓝） | `三维`（紫） |
| 节点/元素数 | 元素数 | 节点数 + 模型数 |
| 绑定数 | 同 | 同 |
| 操作 | 编辑/复制/发布/版本/删除 | 同 |

### 13.2 缩略图生成

3D 画面需要一张缩略图，两种做法：

1. **保存时前端截图**：`renderer.render()` 后 `canvas.toDataURL()`，随保存一起提交（需 `preserveDrawingBuffer: true`，或在渲染后立刻取）；
2. **后端离线渲染**（重）：需要 headless Chrome + WebGL，成本高。

**选方案 1**，并约定：截图尺寸 480×270，质量 0.7，存进现有文件服务，`scene` 表加 `thumb_url` 字段。

```ts
function captureThumb(renderer: THREE.WebGLRenderer, scene: THREE.Scene, camera: THREE.Camera) {
  const w = 480, h = 270
  const old = renderer.getSize(new THREE.Vector2())
  renderer.setSize(w, h, false)
  ;(camera as THREE.PerspectiveCamera).aspect = w / h
  camera.updateProjectionMatrix()
  renderer.render(scene, camera)
  const url = renderer.domElement.toDataURL('image/jpeg', 0.7)
  renderer.setSize(old.x, old.y, false)
  camera.updateProjectionMatrix()
  return url
}
```

> `toDataURL` 前必须**同一帧内**读取，否则缓冲区被清空得到全黑图。这是"缩略图全黑"的唯一原因。

### 13.3 复制画面

复制 3D 画面时：

- `scene_code` 重新生成；
- **所有 `nodeId` 保持不变**（因为节点 id 跟着模型走，模型是同一份）；
- 所有 `binding` 原样复制（`nodeId` 不变 → 绑定仍然有效）；
- `modelId` 也保持不变（引用同一个模型文件）；
- 只有 `hotspotId` 重新生成。

> 这点和 2D 不同：2D 复制要**重新生成元素 id**（因为 id 写在 SVG 里，两份 SVG 不能有重复 id）；3D 的 `nodeId` 是模型自带的，复制画面不复制模型，所以 id 天然不冲突。

### 13.4 2D 与 3D 联动

3D 节点的点击动作与 2D 事件共用一套语义：`popup`/`scene3d` 与 2D 的 `popupPanel`/`openScreen` 完全对应，`panel2d`（侧滑 2D 面板）与 `camera`（切相机）是 3D 专属动作。四条联动路径：

1. **3D → 2D（侧滑）**：点厂房里的泵，侧滑打开该泵的 2D 详情画面（`onClick.type = 'panel2d'`）；
2. **3D → 2D（弹窗）**：点设备弹出 2D 数据卡（`onClick.type = 'popup'`，与 2D 事件的"弹窗画面"同一实现，也支持在 3D 编辑器里直接预览）；
3. **2D ↔ 3D 整页切换**：2D 事件"切换画面"可指向 3D，3D 的 `scene3d` 也可指向 2D；目标为 3D 时带 `?focus=EQ_PUMP_001` 参数，运行时读到后执行 `focusObject`；
4. **数据同源**：同一个 TAG 在两张画面里都有绑定，值来自同一次订阅，天然一致。

```ts
// 运行时支持 ?focus= 参数
onMounted(async () => {
  const focusId = route.query.focus as string
  if (focusId) {
    const obj = scene.getObjectByName(focusId)
    if (obj) { focusObject(obj); highlight(obj) }
  }
})
```

---

## 第 14 章 校验、安全、性能与踩坑

### 14.1 保存前校验清单

| 级别 | 检查项 | 说明 |
|---|---|---|
| error | `nodeId` 唯一且符合 `^[A-Z][A-Z0-9_]{2,63}$` | 否则绑定会串联错误 |
| error | `binding.nodeId` 存在于 `nodes` | 悬空绑定 |
| error | `binding.prop` 在 `PROP3D_META` 内 | 防自创属性名 |
| error | `binding.prop` 的 `applies` 含该节点 `kind` | 防"灯光绑了 material.color" |
| error | `result/default/invalid` 通过类型校验 | 见 6.4 |
| error | `number` 类型输出在 `range` 内 | 如 `opacity` 必须 0~1 |
| error | `enum` 类型输出在枚举表内 | 如 `side` 必须是三个之一 |
| error | `color` 类型输出是合法颜色 | `#rrggbb` / `rgb()` |
| error | `model.url` 非空且可访问 | HEAD 请求校验 |
| error | 三角面总数 ≤ `budget.maxTriangles` | 默认 80 万 |
| warn | 节点无任何绑定 | 可能漏配 |
| warn | 绑定数 > 200 | 性能预警 |
| warn | 模型总大小 > 30 MB | 加载时间预警 |
| warn | `nodeId` 以 `NODE_` 开头（自动生成的） | 建议人工命名 |
| warn | 相机 `far` > 10 × 场景对角线 | 深度精度差 |

### 14.2 安全

| 风险 | 场景 | 措施 |
|---|---|---|
| `userData.text` XSS | 铭牌文字里塞 `<img onerror=...>` | **用 `textContent` 赋值，禁止 `innerHTML`** |
| URL 注入 | `onClick.type='url'` 里写 `javascript:` | 白名单：只允许 `http(s):`，解析后用 `new URL()` 校验 protocol |
| 模型炸弹 | 上传超大 GLB 拖死浏览器 | 后端限制 100 MB；前端加载前看 `Content-Length` |
| 贴图跨域 | 引用第三方贴图被 CORS 拦 | 只允许现有文件服务的域名 |
| 表达式注入 | `calc` 里写 `fetch(...)` | `safeEval` 白名单变量只有 `value`，禁止任何函数调用 |
| shader 注入 | 配置里写自定义 shader | 第一版不支持配置 shader，只在代码里写 |
| 相机越界 | 用户把视角转到模型下面 | `maxPolarAngle = Math.PI / 2`（防止看到"地下穿模"） |

`safeEval` 的实现与 2D 完全共用，不重复写。

### 14.3 性能优化清单（按收益排序）

| # | 手段 | 收益 | 成本 |
|---|---|---|---|
| 1 | 按需渲染 | GPU 空闲时接近 0 | 低 |
| 2 | Draco/Meshopt 压缩 | 体积 −60~80% | 低（导出时设） |
| 3 | KTX2 压缩贴图 | 显存 −75% | 中（需工具链） |
| 4 | `InstancedMesh` 合批同类设备 | draw call 从 N 到 1 | 中 |
| 5 | 静态合批（建模阶段合并） | draw call 显著下降 | 建模时做 |
| 6 | 材质共享（非绑定对象共用材质） | 状态切换减少 | 低 |
| 7 | 阴影 `mapSize` 到 1024~2048 | 阴影 pass 成本减半 | 低 |
| 8 | 关闭不需要投影的物体的 `castShadow` | 阴影 pass 减负 | 低 |
| 9 | `pixelRatio` 上限 2 | 填充率 −55%（4K 屏） | 低 |
| 10 | `renderer.compile()` 预编译 | 首帧不卡 | 低 |
| 11 | 视锥剔除（默认开） | 只渲染视野内 | 零 |
| 12 | `LOD` 远近切换 | 远处用低模 | 中（要多套模型） |
| 13 | 后处理只在必要时开 | 省 2~5 个全屏 pass | 低 |
| 14 | 纹理 `anisotropy` 只给地面设 4 | 视觉提升大、成本可控 | 低 |

### 14.4 踩坑清单（每条都是真踩过的）

1. **共享材质串色** —— 20 个阀门一起变红。解决：`ensureOwnMaterial()`。
2. **`TransformControls` 不加 helper 看不见** —— r169+ 必须 `scene.add(tc.getHelper())`。
3. **`needsUpdate` 忘记标** —— 改了 `transparent` 没效果。解决：`NEEDS_UPDATE` 集合 + 写入器统一处理。
4. **WebGL 上下文超限** —— 进出页面 10 次后全黑。解决：`forceContextLoss()`。
5. **缩略图全黑** —— `toDataURL` 在渲染帧之后调用。解决：同一帧内取。
6. **模型单位是毫米** —— 相机 `near/far` 完全不适配，要么全黑要么全白。解决：导入时按包围盒归一化。
7. **`rotation` 用了度数** —— 物体歪得离谱（90° 变成 5157°）。解决：JSON 存弧度，`inputUnit: 'deg'` 显式声明。
8. **灯光强度突然不对** —— r155 后物理光照单位改变。解决：新项目按新单位调，老项目迁移时统一乘系数。
9. **中文字用 `TextGeometry`** —— 字体文件几十 MB，还只支持部分字。解决：`CSS2DObject`。
10. **`z-fighting`** —— 贴地的平面和地面重叠闪烁。解决：平面抬高 0.001，或调 `polygonOffset`。
11. **阴影锯齿严重** —— `shadowMap` 分辨率低或 `shadow.camera` 范围太大。解决：把范围收紧到实际场景。
12. **透明物体排序错乱** —— 多个透明面互相遮挡不对。解决：设 `renderOrder`，或材质 `depthWrite = false`。
13. **重名节点** —— glTF 导出自动加 `_1` 后缀，绑定全断。解决：导入时规范化 + 唯一性校验。
14. **`OrbitControls` 阻尼不更新** —— 松手后不回弹不减速。解决：每帧 `controls.update()`。
15. **`resize` 里重建场景** —— 拖窗口卡死。解决：只改相机与渲染器尺寸。
16. **`Suspense`/`KeepAlive` 导致重复初始化** —— 两个 canvas 叠加。解决：在 `onBeforeUnmount` 里彻底销毁，或用 `v-if` 而非 `v-show`。
17. **移动端 `devicePixelRatio` 虚高** —— 手机 DPR 3，`setPixelRatio(3)` 直接卡成 PPT。解决：上限 2，或按性能降级。
18. **`instanceColor` 未初始化就 `setColorAt`** —— 报错。解决：先 `setColorAt` 一次（会自动创建 buffer），再 `needsUpdate`。
19. **把 `mesh.position` 当成"几何中心"** —— 绕它旋转会甩出去（管道、法兰、机柜尤其明显）。解决：用 `Box3.setFromObject().getCenter()`，见 8.14.4。
20. **中心轴挂错父节点** —— `axes.position.copy(centerWorld)` 却 `mesh.add(axes)`，轴会飘到两倍偏移处。解决：挂物体用**局部坐标**（`worldToLocal`），挂场景用**世界坐标**，二选一，见 8.14.5。
21. **中心轴越切越多** —— 切换选中时忘记先 `clearAllCenterAxes`。解决：清理永远在建新轴之前，见 8.14.7。
22. **辅助对象被导出进 GLB** —— 外部查看器里看到一堆彩色轴。解决：`exportGLB` 前先 `clearAllCenterAxes`，见 8.14.11。

### 14.5 与 2D 的性能口径对比

| 指标 | 2D（SVG） | 3D（WebGL） |
|---|---|---|
| 合理元素/节点数 | 500~2000 | 50~300 个可绑定节点 |
| 合理绑定数 | 300~1000 | 100~300 |
| 首屏时间 | < 500ms | 1~3s（含模型下载） |
| 空闲占用 | 接近 0 | 按需渲染后接近 0 |
| 主要瓶颈 | DOM 节点数、重排 | draw call、三角面、显存 |
| 降级手段 | 分页、合并静态层 | 像素比、阴影、后处理、LOD |

---

## 第 15 章 扩展预留

| 方向 | 说明 | 预留点 |
|---|---|---|
| WebGPU | r187 已支持 `WebGPURenderer`，未来换渲染器 | `stage.renderer` 加 `backend` 字段 |
| BIM / IFC 导入 | 建筑信息模型直接转 glTF | `models[].source = 'ifc'` |
| 点云 | 激光扫描件展示 | `kind: 'points'` 已预留 |
| 视频融合 | 摄像头画面贴到 3D 屏/墙 | `material.map` 支持 `videotext://` 协议 |
| GIS 坐标 | 厂区与真实经纬度对齐 | `stage.units` 加 `geoOrigin` |
| 反向控制 | 点击 3D 设备下发指令（写 TAG） | `onClick.type = 'writeTag'`（需采集服务支持写） |
| 巡检路径 | 相机沿路径自动巡航 | `cameras[].cruise: {presetIds[], dwellMs}` |
| 告警动画 | 设备闪烁、冒烟粒子 | `material.emissiveIntensity` + 粒子系统 |
| 热力图 | 温度/浓度在地面铺色 | `DataTexture` + 自定义 shader |
| 多人协同编辑 | 多人同时改一个画面 | `baseVersion` 已预留冲突检测 |

---

## 附录 A 完整 scene3d.json 样例

```json
{
  "stage": {
    "width": 1920,
    "height": 1080,
    "background": { "type": "color", "color": "#0b1220" },
    "renderer": {
      "antialias": true,
      "pixelRatioMax": 2,
      "toneMapping": "ACESFilmicToneMapping",
      "toneMappingExposure": 1.0,
      "shadowEnabled": true,
      "shadowType": "PCFSoftShadowMap"
    },
    "units": { "scale": "meter", "up": "Y" },
    "budget": { "maxDrawCalls": 300, "maxTriangles": 800000, "targetFps": 30, "minFps": 20 }
  },
  "models": [
    {
      "modelId": "MDL_PUMP_ROOM",
      "url": "https://files.example.com/models/pump-room-v3.glb",
      "title": "1号泵房",
      "transform": { "position": [0, 0, 0], "rotation": [0, 0, 0], "scale": [1, 1, 1] },
      "compressed": "draco",
      "priority": 1,
      "pickable": true,
      "bbox": { "min": [-15, 0, -10], "max": [15, 6, 10] }
    },
    {
      "modelId": "MDL_TANK_A",
      "url": "https://files.example.com/models/tank-a.glb",
      "title": "A 罐",
      "transform": { "position": [22, 0, 0], "rotation": [0, 0, 0], "scale": [1, 1, 1] },
      "compressed": "draco",
      "priority": 2,
      "pickable": true
    }
  ],
  "nodes": [
    {
      "nodeId": "EQ_PUMP_001",
      "modelId": "MDL_PUMP_ROOM",
      "title": "1号提升泵",
      "kind": "mesh",
      "visible": true,
      "pickable": true,
      "material": { "clonePerNode": true, "color": "#9aa0a6", "metalness": 0.6, "roughness": 0.4 },
      "highlight": { "color": "#4a9eff", "width": 2 },
      "onClick": { "type": "panel2d", "sceneCode": "SCN_PUMP_DETAIL_001" },
      "group": "泵组"
    },
    {
      "nodeId": "EQ_PUMP_002",
      "modelId": "MDL_PUMP_ROOM",
      "title": "2号提升泵",
      "kind": "mesh",
      "visible": true,
      "pickable": true,
      "material": { "clonePerNode": true, "color": "#9aa0a6", "metalness": 0.6, "roughness": 0.4 },
      "onClick": { "type": "camera", "cameraId": "CAM_PUMP_A" },
      "group": "泵组"
    },
    {
      "nodeId": "EQ_TANK_A_01",
      "modelId": "MDL_TANK_A",
      "title": "A 罐液位",
      "kind": "mesh",
      "visible": true,
      "material": { "clonePerNode": true, "color": "#2f6b8f", "metalness": 0.2, "roughness": 0.8 },
      "group": "罐区"
    },
    {
      "nodeId": "LABEL_PUMP_001",
      "modelId": "MDL_PUMP_ROOM",
      "title": "1号泵铭牌",
      "kind": "sprite",
      "visible": true,
      "group": "标注"
    }
  ],
  "cameras": [
    {
      "cameraId": "default",
      "title": "默认全景",
      "type": "perspective",
      "fov": 45,
      "position": [26, 18, 26],
      "target": [0, 2, 0],
      "near": 0.1,
      "far": 600,
      "controls": {
        "enableRotate": true,
        "enablePan": true,
        "enableZoom": true,
        "minDistance": 5,
        "maxDistance": 120,
        "maxPolarAngle": 1.5
      }
    },
    {
      "cameraId": "CAM_PUMP_A",
      "title": "泵组特写",
      "type": "perspective",
      "fov": 35,
      "position": [6, 3.5, 8],
      "target": [0, 1.2, 0],
      "transitionMs": 800,
      "controls": { "enableRotate": true, "enablePan": false, "minDistance": 3, "maxDistance": 30 }
    },
    {
      "cameraId": "CAM_TOP",
      "title": "俯视布置",
      "type": "orthographic",
      "orthoSize": 40,
      "position": [0, 60, 0.001],
      "target": [0, 0, 0],
      "controls": { "enableRotate": false, "enablePan": true }
    }
  ],
  "lighting": {
    "ambient": { "color": "#ffffff", "intensity": 0.6 },
    "hemisphere": { "skyColor": "#bcd7ff", "groundColor": "#2a2a2a", "intensity": 0.5 },
    "directional": [
      {
        "color": "#ffffff",
        "intensity": 2.2,
        "position": [30, 40, 20],
        "castShadow": true,
        "shadowMapSize": 2048,
        "shadowCameraSize": 40
      }
    ],
    "environment": {
      "hdrUrl": "https://files.example.com/env/studio.hdr",
      "intensity": 0.7,
      "background": false
    }
  },
  "hotspots": [
    {
      "hotspotId": "HS_001",
      "nodeId": "EQ_PUMP_001",
      "offset": [0, 1.8, 0],
      "style": "css2d",
      "templateId": "TPL_DEVICE_TAG",
      "sizeAttenuation": false,
      "onClick": { "type": "panel2d", "sceneCode": "SCN_PUMP_DETAIL_001" },
      "visibleWhen": {
        "tag": "/净水站/315/DB1/1#1#泵运行状态",
        "conditions": [],
        "default": true
      }
    }
  ]
}
```

---

## 附录 B 完整 binding3d.json 样例

```json
{
  "version": "1.0",
  "sceneCode": "SCN_ROOM_001",
  "points": [
    { "tag": "/净水站/315/DB1/1#1#泵运行状态", "pointName": "1#提升泵运行状态", "dataType": "bool", "unit": "", "group": "泵组" },
    { "tag": "/净水站/315/DB1/1#1#泵故障", "pointName": "1#提升泵故障", "dataType": "bool", "unit": "", "group": "泵组" },
    { "tag": "/净水站/315/DB1/1#1#泵电流", "pointName": "1#提升泵电流", "dataType": "float", "unit": "A", "group": "泵组" },
    { "tag": "/净水站/315/DB1/1#A罐液位", "pointName": "A 罐液位", "dataType": "float", "unit": "m", "group": "罐区" }
  ],
  "bindings": [
    {
      "nodeId": "EQ_PUMP_001",
      "prop": "material.color",
      "targetType": "color",
      "tag": "/净水站/315/DB1/1#1#泵故障",
      "conditions": [
        { "op": "eq", "val": 1, "result": "#d92b2b" }
      ],
      "default": "#9aa0a6",
      "invalid": "#5a5a5a",
      "enabled": true,
      "priority": 10,
      "remark": "故障变红"
    },
    {
      "nodeId": "EQ_PUMP_001",
      "prop": "material.emissive",
      "targetType": "color",
      "tag": "/净水站/315/DB1/1#1#泵故障",
      "conditions": [
        { "op": "eq", "val": 1, "result": "#ff2200" },
        { "op": "eq", "val": 0, "result": "#000000" }
      ],
      "default": "#000000"
    },
    {
      "nodeId": "EQ_PUMP_001",
      "prop": "material.emissiveIntensity",
      "targetType": "number",
      "tag": "/净水站/315/DB1/1#1#泵故障",
      "conditions": [
        { "op": "eq", "val": 1, "result": 1.5 },
        { "op": "eq", "val": 0, "result": 0 }
      ],
      "default": 0
    },
    {
      "nodeId": "EQ_PUMP_001",
      "prop": "animation.action",
      "targetType": "enum",
      "tag": "/净水站/315/DB1/1#1#泵运行状态",
      "conditions": [
        { "op": "eq", "val": 1, "result": "play" },
        { "op": "eq", "val": 0, "result": "stop" }
      ],
      "default": "stop",
      "remark": "运行时播放 glTF 自带的转子旋转动画"
    },
    {
      "nodeId": "EQ_PUMP_001",
      "prop": "userData.text",
      "targetType": "string",
      "tag": "/净水站/315/DB1/1#1#泵电流",
      "conditions": [],
      "default": "-- A",
      "format": { "precision": 1, "unit": " A" },
      "invalid": "通信中断"
    },
    {
      "nodeId": "EQ_PUMP_002",
      "prop": "visible",
      "targetType": "boolean",
      "tag": "/净水站/315/DB1/1#1#泵运行状态",
      "conditions": [],
      "default": true,
      "remark": "示例：无数据时保持可见"
    },
    {
      "nodeId": "EQ_TANK_A_01",
      "prop": "scale.y",
      "targetType": "number",
      "tag": "/净水站/315/DB1/1#A罐液位",
      "calc": "value / 5",
      "conditions": [
        { "op": "lt", "val": 0.05, "result": 0.05 },
        { "op": "gt", "val": 1.0, "result": 1.0 }
      ],
      "default": 0.05,
      "format": { "precision": 3 },
      "remark": "液位 0~5m 映射到 0.05~1.0 倍高度"
    },
    {
      "nodeId": "EQ_TANK_A_01",
      "prop": "material.color",
      "targetType": "color",
      "tag": "/净水站/315/DB1/1#A罐液位",
      "conditions": [
        { "op": "gte", "val": 4.5, "result": "#d92b2b" },
        { "op": "gte", "val": 3.5, "result": "#e8a33d" },
        { "op": "between", "val": [0.5, 3.5], "result": "#2f6b8f" }
      ],
      "default": "#2f6b8f"
    },
    {
      "nodeId": "EQ_PUMP_002",
      "prop": "position",
      "targetType": "vector3",
      "tag": "/净水站/315/DB1/1#1#泵运行状态",
      "conditions": [],
      "default": [3.5, 0, 0],
      "remark": "整体位移示例（vector3）"
    }
  ],
  "runtime": {
    "staleTimeoutMs": 10000,
    "batchFlushMs": 100,
    "renderOnChangeOnly": true
  }
}
```

---

## 附录 C 关键实现代码

### C.1 渲染器初始化

```ts
import * as THREE from 'three'

export function createRenderer(canvas: HTMLCanvasElement, stage: Stage3D) {
  const renderer = new THREE.WebGLRenderer({
    canvas,
    antialias: stage.renderer.antialias,
    alpha: stage.background.type === 'transparent',
    powerPreference: 'high-performance'
  })

  renderer.outputColorSpace = THREE.SRGBColorSpace
  renderer.toneMapping = (THREE as any)[stage.renderer.toneMapping] ?? THREE.NoToneMapping
  renderer.toneMappingExposure = stage.renderer.toneMappingExposure
  renderer.setPixelRatio(Math.min(window.devicePixelRatio, stage.renderer.pixelRatioMax))
  renderer.setSize(stage.width, stage.height, false)

  if (stage.renderer.shadowEnabled) {
    renderer.shadowMap.enabled = true
    renderer.shadowMap.type = (THREE as any)[stage.renderer.shadowType] ?? THREE.PCFSoftShadowMap
  }

  if (stage.background.type === 'color') {
    renderer.setClearColor(new THREE.Color(stage.background.color))
  }

  return renderer
}
```

### C.2 模型加载（含压缩解码）

```ts
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import { DRACOLoader } from 'three/addons/loaders/DRACOLoader.js'
import { KTX2Loader } from 'three/addons/loaders/KTX2Loader.js'
import { MeshoptDecoder } from 'three/addons/libs/meshopt_decoder.module.js'

export async function loadModel(
  ref: ModelRef,
  renderer: THREE.WebGLRenderer,
  manager?: THREE.LoadingManager
): Promise<THREE.Group> {
  const loader = new GLTFLoader(manager)

  const draco = new DRACOLoader().setDecoderPath('/decoders/draco/')
  loader.setDRACOLoader(draco)

  const ktx2 = new KTX2Loader().setTranscoderPath('/decoders/basis/').detectSupport(renderer)
  loader.setKTX2Loader(ktx2)

  if (ref.compressed === 'meshopt') loader.setMeshoptDecoder(MeshoptDecoder)

  const gltf = await loader.loadAsync(ref.url)
  const root = gltf.scene

  // 单位归一化：若模型不是米制，按包围盒缩放到合理尺寸
  const box = new THREE.Box3().setFromObject(root)
  const size = box.getSize(new THREE.Vector3())
  const maxDim = Math.max(size.x, size.y, size.z)
  if (maxDim > 200 || (maxDim > 0 && maxDim < 0.2)) {
    const k = 10 / maxDim
    root.scale.multiplyScalar(k)
    console.warn(`[model] ${ref.modelId} 尺寸异常(max=${maxDim.toFixed(2)})，已缩放 ×${k.toFixed(3)}`)
  }

  // 应用整体摆放
  if (ref.transform) {
    const t = ref.transform
    root.position.set(...t.position)
    root.rotation.set(...t.rotation)
    root.scale.multiply(new THREE.Vector3(...t.scale))
  }

  // 统计
  let tris = 0, nodes = 0
  root.traverse((o: any) => {
    nodes++
    if (o.isMesh && o.geometry?.index) tris += o.geometry.index.count / 3
    else if (o.isMesh && o.geometry?.attributes?.position) tris += o.geometry.attributes.position.count / 3
  })
  console.info(`[model] ${ref.modelId}: ${nodes} 节点, ${Math.round(tris)} 三角面`)

  return root
}
```

### C.3 应用节点配置（含写时复制）

```ts
export function applyNodeConfig(root: THREE.Object3D, nodes: NodeConfig[]) {
  const index = new Map<string, NodeConfig>()
  nodes.forEach(n => index.set(n.nodeId, n))

  root.traverse((obj: any) => {
    const cfg = index.get(obj.name)
    if (!cfg) return

    obj.userData.nodeId = cfg.nodeId
    obj.userData.title = cfg.title
    obj.userData.kind = cfg.kind

    if (cfg.transform) {
      const { position, rotation, scale } = cfg.transform
      if (position) obj.position.set(...position)
      if (rotation) obj.rotation.set(...rotation)
      if (scale) obj.scale.set(...scale)
    }

    if (cfg.visible !== undefined) obj.visible = cfg.visible

    if (cfg.material && obj.isMesh) {
      if (cfg.material.clonePerNode !== false) ensureOwnMaterial(obj)
      const m: any = obj.material
      const c = cfg.material
      if (c.color && m.color) m.color.set(c.color)
      if (c.emissive && m.emissive) m.emissive.set(c.emissive)
      if (c.emissiveIntensity !== undefined && 'emissiveIntensity' in m) m.emissiveIntensity = c.emissiveIntensity
      if (c.opacity !== undefined) m.opacity = c.opacity
      if (c.transparent !== undefined) { m.transparent = c.transparent; m.needsUpdate = true }
      if (c.metalness !== undefined && 'metalness' in m) m.metalness = c.metalness
      if (c.roughness !== undefined && 'roughness' in m) m.roughness = c.roughness
      if (c.wireframe !== undefined && 'wireframe' in m) m.wireframe = c.wireframe
      if (c.color) m.needsUpdate = false
    }

    if (obj.isMesh) {
      obj.castShadow = obj.castShadow !== false
      obj.receiveShadow = true
    }
  })
}

export function ensureOwnMaterial(mesh: THREE.Mesh) {
  if (mesh.userData.__ownMaterial) return
  const m = mesh.material
  mesh.material = Array.isArray(m) ? m.map(x => x.clone()) : m.clone()
  mesh.userData.__ownMaterial = true
}
```

### C.4 运行时刷新流程（含批量合并）

```ts
export function createBindingRuntime(
  scene: THREE.Scene,
  bindingFile: Binding3DFile,
  requestRender: () => void
) {
  const nodeMap = new Map<string, THREE.Object3D>()
  scene.traverse(o => { if (o.name) nodeMap.set(o.name, o) })

  const valueMap: Record<string, any> = {}
  const dirty = new Set<Binding3DItem>()
  let timer: number | null = null

  function flush() {
    timer = null
    let changed = false
    dirty.forEach(item => {
      const node = nodeMap.get(item.nodeId)
      if (!node) return
      const v = resolveBinding3D(item, valueMap)
      if (v === undefined) return
      writeProp3D(node, item.prop, v)
      changed = true
    })
    dirty.clear()
    if (changed) requestRender()
  }

  function onPointUpdate(packs: Record<string, any>) {
    Object.assign(valueMap, packs)
    // 标记受影响的绑定
    for (const item of bindingFile.bindings) {
      if (item.tag && packs[item.tag] !== undefined) dirty.add(item)
    }
    if (timer === null) {
      timer = window.setTimeout(flush, bindingFile.runtime?.batchFlushMs ?? 100)
    }
  }

  function applyAll() {
    bindingFile.bindings.forEach(item => dirty.add(item))
    flush()
  }

  return { onPointUpdate, applyAll, nodeMap }
}
```

### C.5 拾取与高亮

```ts
const raycaster = new THREE.Raycaster()
raycaster.layers.enableAll()
const pointer = new THREE.Vector2()

export function pick(ev: PointerEvent, camera: THREE.Camera, dom: HTMLElement, scene: THREE.Scene) {
  const r = dom.getBoundingClientRect()
  pointer.x = ((ev.clientX - r.left) / r.width) * 2 - 1
  pointer.y = -((ev.clientY - r.top) / r.height) * 2 + 1
  raycaster.setFromCamera(pointer, camera)
  return raycaster.intersectObjects(scene.children, true)
}

export function highlight(obj: THREE.Object3D, color: string) {
  obj.traverse((o: any) => {
    if (!o.isMesh) return
    ensureOwnMaterial(o)
    const m = o.material as any
    if (!m.userData.__origEmissive) {
      m.userData.__origEmissive = m.emissive ? m.emissive.clone() : null
      m.userData.__origIntensity = m.emissiveIntensity ?? 0
    }
    if (m.emissive) {
      m.emissive.set(color)
      m.emissiveIntensity = 0.8
    }
  })
}

export function unhighlight(obj: THREE.Object3D) {
  obj.traverse((o: any) => {
    if (!o.isMesh) return
    const m = o.material as any
    if (m.userData.__origEmissive) {
      m.emissive.copy(m.userData.__origEmissive)
      m.emissiveIntensity = m.userData.__origIntensity
    }
  })
}
```

### C.6 CSS2D 标注

```ts
import { CSS2DRenderer, CSS2DObject } from 'three/addons/renderers/CSS2DRenderer.js'

export function createLabelRenderer(container: HTMLElement) {
  const labelRenderer = new CSS2DRenderer()
  labelRenderer.setSize(container.clientWidth, container.clientHeight)
  labelRenderer.domElement.style.position = 'absolute'
  labelRenderer.domElement.style.top = '0'
  labelRenderer.domElement.style.pointerEvents = 'none'
  container.appendChild(labelRenderer.domElement)
  return labelRenderer
}

export function createLabel(node: THREE.Object3D, text: string, offset: [number, number, number]) {
  const div = document.createElement('div')
  div.className = 'scene-label'
  div.textContent = text          // 必须 textContent，防 XSS
  const label = new CSS2DObject(div)
  label.position.set(...offset)
  node.add(label)

  // userData.text 变化时同步
  node.addEventListener('userdata-changed' as any, () => {
    div.textContent = String(node.userData.text ?? '')
  })

  return { label, div }
}
```

### C.7 深度释放

```ts
export function deepDispose(root: THREE.Object3D) {
  root.traverse((o: any) => {
    if (o.geometry) o.geometry.dispose()
    const mats: any[] = Array.isArray(o.material) ? o.material : o.material ? [o.material] : []
    mats.forEach(m => {
      for (const key of Object.keys(m)) {
        const v = (m as any)[key]
        if (v && v.isTexture) v.dispose()
      }
      m.dispose()
    })
  })
}

export function destroyView(ctx: {
  renderer: THREE.WebGLRenderer
  scene: THREE.Scene
  controls?: any
  labelRenderer?: CSS2DRenderer
}) {
  ctx.controls?.dispose?.()
  deepDispose(ctx.scene)
  ctx.labelRenderer?.domElement?.remove()
  ctx.renderer.dispose()
  ctx.renderer.forceContextLoss()
}
```

---

## 附录 D three.js 属性 → 参数类型 → 校验规则总表

| `prop` | 参数类型 | `targetType` | 校验 | 需 needsUpdate |
|---|---|---|---|---|
| `position.x/y/z` | number | number | 有限数字 | 否 |
| `position` | Vector3 | vector3 | 三元数字数组 | 否 |
| `rotation.x/y/z` | number(rad) | angle | 数字，配合 `inputUnit` | 否 |
| `rotation` | Euler | vector3 | 三元弧度数组 | 否 |
| `scale.x/y/z` | number | number | > 0 | 否 |
| `scale` | Vector3 | vector3 | 三元正数数组 | 否 |
| `visible` | boolean | boolean | 严格布尔 | 否 |
| `renderOrder` | number | number | 整数 | 否 |
| `castShadow` / `receiveShadow` | boolean | boolean | 严格布尔 | 否 |
| `material.color` | Color | color | `#rgb`/`#rrggbb`/`rgb()` | 否 |
| `material.emissive` | Color | color | 同上 | 否 |
| `material.emissiveIntensity` | number | number | 0~10 | 否 |
| `material.opacity` | number | number | 0~1 | 否 |
| `material.transparent` | boolean | boolean | 严格布尔 | **是** |
| `material.roughness` | number | number | 0~1 | 否 |
| `material.metalness` | number | number | 0~1 | 否 |
| `material.wireframe` | boolean | boolean | 严格布尔 | 否 |
| `material.side` | constant | enum | FrontSide/BackSide/DoubleSide | **是** |
| `material.blending` | constant | enum | Normal/Additive/Subtractive/Multiply | **是** |
| `material.map` / `alphaMap` / `normalMap` / `aoMap` / `emissiveMap` / `roughnessMap` / `metalnessMap` | Texture | string(URL) | 非空 URL | **是** |
| `material.depthTest` / `depthWrite` | boolean | boolean | 严格布尔 | 否 |
| `material.visible` | boolean | boolean | 严格布尔 | 否 |
| `userData.*` | any | string/number/boolean | 按 `targetType` | 否 |
| `animation.action` | method | enum | play/stop/pause/reset | 否 |
| `animation.timeScale` | number | number | 0~10 | 否 |
| `animation.weight` | number | number | 0~1 | 否 |
| `animation.time` | number | number | 0~clip.duration | 否 |
| `instanceColor[i]` | Color | color | 合法颜色 | 需 `instanceColor.needsUpdate` |
| `intensity`（light） | number | number | 0~100 | 否（但阴影会重算） |
| `distance`（light） | number | number | ≥0 | 否 |
| `angle`（spot） | number(rad) | angle | 0~π/2 | 否 |
| `penumbra` | number | number | 0~1 | 否 |
| `camera.fov` | number | number | 1~179 | 需 `updateProjectionMatrix()` |
| `camera.near` / `far` | number | number | >0，near<far | 需 `updateProjectionMatrix()` |

---

## 附录 E 2D 与 3D 术语/字段对照

| 概念 | 2D（SVG） | 3D（three.js） | 是否共用 |
|---|---|---|---|
| 画面类型 | `scene_type = '2d'` | `'3d'` | 同字段 |
| 主文档 | `{ stage, svgRaw }` | `{ stage, models, nodes, cameras, lighting, hotspots }` | `doc_json` |
| 画布尺寸 | `stage.width/height` | 同 | 共用 |
| 单个可视对象 | SVG 元素 | `Object3D` / `Mesh` | — |
| 对象唯一标识 | `elementId`（`elem_xxx`） | `nodeId`（`EQ_PUMP_001`） | `element_id` 字段 |
| 标识来源 | 我们生成 | 模型自带，导入时规范化 | — |
| 属性名写法 | SVG 属性名（`stroke-width`） | 点路径（`material.color`） | 规则一致 |
| 位置表示 | `x` / `y` | `position.x/y/z`（米） | — |
| 旋转表示 | `transform: rotate(30)`（度） | `rotation.x`（弧度） | 都需注意单位 |
| 颜色属性 | `fill` / `stroke` | `material.color` / `material.emissive` | 都是 `#rrggbb` |
| 显隐 | `display: inline/none` | `visible: true/false` | 2D 用枚举，3D 用布尔 |
| 层级 | `front()/back()` | 场景图父子顺序 + `renderOrder` | 机制不同 |
| 文本 | `<text>` + `textContent` | `userData.text` + CSS2D | — |
| 图片 | `<image href>` | `material.map` | — |
| 绑定文件 | `binding.json` | `binding3d.json` | 结构同构 |
| 绑定键 | `elementId` + `prop` | `nodeId` + `prop` | — |
| 点位键 | `tag` | `tag` | 完全一致 |
| 条件语法 | `conditions[]` | 同 | 完全一致 |
| 兜底 | `default` / `invalid` | 同 | 完全一致 |
| 引擎 | `@svgdotjs/svg.js` | `three`（r187） | — |
| 运行页是否加载引擎 | 否（原生 DOM） | 是（必须） | — |
| 典型对象数 | 500~2000 | 50~300 | — |
| 首屏 | < 500 ms | 1~3 s | — |

---

> 文档结束。配套阅读：《组态平台设计文档.md》（2D SVG 版）第 5、6、7、18 章——**绑定规则、类型校验、算子集合在两边完全一致，只是属性名换成了 three.js 的名字。**

> （注：部分内容由豆包 AI 生成）