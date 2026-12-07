# scada — 组态（SVG 画面）业务

上级：[views](../README.md) ｜ **实现手册：[GUIDE.md](./GUIDE.md)**（数据模型、SVG 契约、
属性表、绑定模型、编辑器内核、运行时引擎、接口权限、故障排查）

> v2 实现：原生 SVG + `@svgdotjs/svg.js@3.2.8`。不依赖 `webtopo-svg-edit`；
> 画面正文（`svg_xml` + `binding_json`）直接存 MySQL。设计依据：
> `doce/组态平台设计文档v2.0.md`。

## 四个页面

侧边栏只留「画面管理」与「采集器实例」：编辑器与运行页不进菜单，
一律从画面管理列表打开，标签标题是「{画面名}-编辑」/「{画面名}-预览」（见 GUIDE §8.6）。

| 路由 | 页面 | 菜单 | 一句话 |
| --- | --- | --- | --- |
| `/scada/screen` | 画面列表 | ✅ | 项目 CRUD、画面新建/复制/发布/下线/删除，也是编辑/预览的入口 |
| `/scada/edit/:target?` | 编辑器 | ❌ | 画布编辑 + 绑定规则 + 版本 + 预览（target = 画面 id 或编码） |
| `/scada/view` | 运行页 | ❌ | 加载已发布画面，实时订阅采集器，事件交互（直接访问 URL） |
| `/scada/preview/:code` | 预览页 | ❌ | 与运行页同一组件，读草稿；每个画面一个标签 |
| `/scada/collector` | 采集器 | ✅ | 实例管理（AK/SK 由 Core 代持） |

## 子目录

| 目录 | 内容 | 文档 |
| --- | --- | --- |
| `types/` | `view-config.ts`：画面/绑定/点位/事件的唯一类型源 | 见 GUIDE §2 §5 |
| `utils/` | prop-meta（属性表）/ validator / geometry / svg-serialize / safe-expression | 见 GUIDE §4 §6 |
| `edit/` | 编辑器：store / history / canvas / factory / 9 组件 / 编辑页 | [edit/README.md](./edit/README.md) |
| `runtime/` | evaluate / binding-runner / point-source / sanitize / scene-runtime / action-runner / popup-service | [runtime/README.md](./runtime/README.md) |
| `components/` | 全局弹窗宿主 ScadaPopupHost + 单层画面 ScadaPopupWindow（App.vue 挂载） | 见 GUIDE §8.4 |
| `view/` | 运行页宿主（预览也走此页，框架标签打开） | [view/README.md](./view/README.md) |
| `screen/` | 画面列表与项目管理 | [screen/README.md](./screen/README.md) |
| `collector/` | 采集器实例管理 | [collector/README.md](./collector/README.md) |

## 三条不变量（改代码前先看）

1. **`prop` = SVG 属性名原样**（小写连字符），文本内容叫 `text`。
   同一个字符串贯穿面板、`binding.prop`、`setAttribute`。
2. **`targetType` 约束结果值类型**，类型不符运行时回退 `default`，绝不猜着转；
   `prop === "text"` 是唯一宽松项（任意类型转字符串）。
3. **一条绑定只改一个属性**。同元素改五个属性就写五条，各自独立求值。

## 接口与权限

API 全部 POST + JSON，前缀 `/config/scada`，共 20 个方法
（project 3 / scene 10 / collector 7）。
权限码 20 条 `scada:*`，菜单全员可见，按钮用 `v-perms` 控制。详见 GUIDE §9。

点位元信息（名称/单位/类型/读写性）没有全局字典：随画面 `binding.points` 清单保存，
编辑器本地累积（选点器回填），运行页据此建运行时字典。

## 验证

```bash
npx vue-tsc --noEmit --skipLibCheck   # 类型闸门
npx eslint src/views/scada            # 风格闸门
npx vite build                        # 构建闸门
```
