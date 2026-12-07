# ReFlowChart/src — 流程图零件实现

上级：[ReFlowChart](../README.md)

三个独立 SFC + 两份配置/适配逻辑。Control 与 NodePanel 都通过 `lf` prop 操作同一个 LogicFlow 实例，DataDialog 只做数据展示。

## 文件

| 文件 | 说明 |
| --- | --- |
| `Control.vue` | 控制面板：`Props { lf?: LogicFlow; catTurboData?: boolean }`，按钮表驱动（缩小/放大/适应/上一步/下一步/清空/查看数据），`emit("catData")` 通知外层打开数据弹窗 |
| `NodePanel.vue` | 节点面板：`Props { lf?: LogicFlow; nodeList?: nodeListType[] }`，`nodeDragNode` 调 `lf.dnd.startDrag({ type, properties })` |
| `DataDialog.vue` | 数据弹窗：`Props { graphData: Object }`，渲染 `vue-json-pretty`（`deep=3`、显示长度） |
| `config.ts` | `nodeList` 预设：开始/矩形/用户/推送/位置/结束等节点的 `text/type/class` |
| `adpterForTurbo.ts` | 文件名保留原拼写（adpter）：BPMN 节点/边 ↔ Turbo 类型的映射与 `convertNodeToTurboElement` 等转换函数 |

## 子目录

| 目录 | 说明 |
| --- | --- |
| [assets](./assets/README.md) | 静态资源，目前仅 iconfont |

## 约定

- 组件只依赖 `@logicflow/core` 类型，不负责创建实例；实例由业务页 `new LogicFlow({ container, grid, ... })` 后以 prop 传入。
- `config.ts` 的 `class` 用于面板缩略图着色，新增节点需同步 CSS。
- `adpterForTurbo.ts` 中 `TurboType` 与 BPMN 的映射是"单向"的，回写 BPMN 需自行补 `convertTurboToBpmnElement`。
