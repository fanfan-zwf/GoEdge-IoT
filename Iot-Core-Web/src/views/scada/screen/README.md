# scada/screen — 画面列表

上级：[scada](../README.md) ｜ 实现手册：[GUIDE.md](../GUIDE.md) ｜ 路由：`/scada/screen`
（名称 `ScadaScreen`，组态平台默认入口）

## 职责

画面与项目的全部管理动作，是"进入编辑器"和"进入运行页"的门户。**不在这里编辑画面内容**。

| 区块 | 能力 |
| --- | --- |
| 顶部工具栏 | 项目下拉（clearable）、关键字、状态筛选、查询/重置、项目管理、新建画面 |
| 画面表格 | 编码 / 名称（点击进编辑）/ 项目 / 设计尺寸 / 状态 / 版本 / 更新时间 / 操作 |
| 项目管理抽屉 | 项目列表 + 新增/编辑弹窗 + 删除（`projectCode` 建立后不可改） |
| 新建画面弹窗 | 只收集元信息（编码/名称/宽高），**不保存**，直接跳编辑页 |

标签栏入口全部走 [`../utils/open-tab.ts`](../utils/open-tab.ts)（侧边栏没有编辑/预览菜单）。
编辑与预览都是**每个画面一条标签**，可以同时开多个；重复点同一画面只会切到已有
标签（store 按 `name + params` 去重），不会多开。

## 新建画面的路径

```
新建弹窗填 编码/名称/宽高
  → openSceneEditor(router, code, name, “编辑”, { projectId, projectCode, sceneCode, sceneName, width, height })
    标签 path = /scada/edit/<编码>
  → 编辑页首次保存时才真正落库（scene.save 不带 id = 新建）
```

这样避免"建了空画面却从没打开过"的脏数据；编码/名称在编辑页仍可改。

## 行操作

| 操作 | 前置 | 说明 |
| --- | --- | --- |
| 编辑 | `scene:content` | `openSceneEditor` 在框架标签栏打开 `/scada/edit/<id>`，标题「画面名-编辑」，每个画面一条标签 |
| 预览 | — | `openScenePreview` 在框架标签栏打开 `/scada/preview/<sceneCode>`，标题「画面名-预览」，每个画面一个标签（不新开浏览器标签、不弹窗） |
| 复制 | `scene:copy` | 弹窗输入新编码/新名称，内容+画布+绑定整套复制为草稿 |
| 发布 | `scene:publish` | 确认后 `scene.publish(id, changeNote)` |
| 下线 | `scene:offline` | 运行页不再可访问，版本历史保留 |
| 删除 | `scene:del` | 内容与版本历史一并删除（物理删除） |

无权限的按钮显示为 disabled 而非隐藏，便于用户知道"有这个功能但没权限"。

## 分页

`scene.list` 返回 `{ list, total }`；`el-pagination` 使用
`layout="total, sizes, prev, pager, next, jumper"`。项目下拉用
`project.list({ page: 0, pageSize: 0 })` 取全量。

## 验证

```bash
npx vue-tsc --noEmit --skipLibCheck
npx eslint src/views/scada/screen
```
