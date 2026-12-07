# RePointSelector/src — 点位选择对话框

上级：[RePointSelector](../README.md)

单 SFC：`el-dialog` + 采集器下拉 + 驱动下拉 + 懒加载路径树 + 点位列表 + 搜索/确认。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 全部交互逻辑与样式（`.ps-*` 命名空间） |

## 内部结构

| 区块 | 说明 |
| --- | --- |
| 顶部 `ps-collector` | 采集器 `el-select`（`collectorPool.collectors()`）+ 驱动 `el-select`（`collectorPool.listDrives()`，含“全部驱动”=0） |
| 左侧 `ps-tree` | `el-tree` 懒加载 `tag_tree`，文件夹/文档图标按 `nodeType` 区分（`2` 为点位） |
| 右侧 `ps-search` + 列表 | 关键字搜索或按路径/驱动列点位，`v-loading` 控制加载态 |
| 底部 | 取消/确定；确定时组装 `ScadaPickedPoint[]` 并 `emit("confirm")` |

**三个列表入口互斥**：驱动下拉 → `queryPoints(collectorId, [driveId])`；
点树节点 → `listPointsUnderPath`；搜索 → `searchPoints`。后两者会自动把驱动归 0，
保持 UI 与实际列表同源。

## 关键实现

- 组件内定义 `TreeNode` / `DriveRow` / `PointRow` 三个类型，其中 `PointRow`/`DriveRow` 字段名沿用采集器 Go 导出名（`Id/Tag/Description/Value_Type/RW_Cancel`；`Id/Type/Name/Points_Length`），因为采集器返回无 json tag。
- 回传类型 `ScadaPickedPoint`（`@/utils/scadaTag`）：`tag` 是 `[采集器]裸tag`（绑定/事件用），`remoteTag` 是裸 tag（写本地元信息、随 `binding.points` 落库用）。
- `Value_Type` → `dataType` 归一为 `int/float/bool/string`（`binding.points` 只认四类）；`RW_Cancel` → `accessMode` 映射见文件头注释。列表上的类型标签保留采集器原始粒度。
- 打开时 `watch(visible)` 拉采集器列表；`defaultCollectorId` 命中则自动选中并加载根节点。
- 所有采集器请求失败统一 `ElMessage.error(e?.message || t("pointSelector.xxx"))`，文案走 i18n。
- 切换采集器时清空 `activeTreePath`、关键字、驱动、已选并 `treeKey++` 强制重建树，
  同时重拉该实例的驱动列表（失败只清空下拉，不影响左树）。
- `close()` 会重置选中项与搜索状态，避免下次打开残留。
