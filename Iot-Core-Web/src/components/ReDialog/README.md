# ReDialog — 命令式弹框

上级：[components](../README.md)

把 Element Plus 的 `el-dialog` 封装成**命令式 API**：在任意位置 `addDialog({...})` 即可弹框，内容通过 `contentRenderer` 返回组件/VNode，底部按钮、全屏、校验回调、Popconfirm 都由 options 驱动。全局只挂载一次，多弹框可叠加（`dialogStore` 数组）。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 全局状态 `dialogStore` + `addDialog/closeDialog/updateDialog/closeAllDialog`，并 `withInstall` 导出 `ReDialog` |
| `index.vue` | 渲染层：`v-for` 遍历 `dialogStore` 生成 `el-dialog`，处理默认底部按钮、全屏切换与各类事件回调 |
| `type.ts` | `DialogOptions`、`DialogProps`、`ButtonProps`、`EventType`、`ArgsType` 完整类型定义（237 行） |

## 全局挂载（必须）

`src/App.vue` 中已注册，且路由切换时会关闭全部弹框：

```vue
<ReDialog />
<ReDrawer />
```

```ts
router.beforeEach(() => {
  closeAllDialog();
  closeAllDrawer();
});
```

## 命令式 API

| API | 说明 |
| --- | --- |
| `addDialog(options)` | 打开弹框；`openDelay` 可延迟推入队列 |
| `closeDialog(options, index, args?)` | 先置 `visible=false`，执行 `closeCallBack`，`closeDelay`（默认 200ms）后从队列移除 |
| `updateDialog(value, key = "title", index = 0)` | 修改指定弹框的某个属性（嵌套弹框要传对应 `index`） |
| `closeAllDialog()` | 清空队列 |
| `dialogStore` | `ref<DialogOptions[]>`，只读用途为主 |

## 常用 options

| 字段 | 说明 |
| --- | --- |
| `title` / `width` / `top` / `fullscreen` / `fullscreenIcon` | 常规弹框属性 |
| `contentRenderer({ options, index })` | **必填**，返回内容组件/VNode，组件可用 `props` 接收参数 |
| `props` | 透传给内容组件的 props（`v-bind`） |
| `headerRenderer` / `footerRenderer` | 自定义头部/底部渲染器 |
| `footerButtons` | 自定义按钮数组（覆盖默认"取消/确定"） |
| `hideFooter` | 隐藏底部操作区 |
| `popconfirm` | 确定按钮的气泡确认配置 |
| `sureBtnLoading` | 点击确定后自动 loading，配合 `beforeSure` 的 `closeLoading()` |
| `beforeSure(done, { options, index, closeLoading })` | 确定前置钩子，调 `done()` 才真正关闭 |
| `beforeCancel(done, { options, index })` | 取消前置钩子 |
| `open` / `close` / `closeCallBack` / `openAutoFocus` / `closeAutoFocus` / `fullscreenCallBack` | 生命周期/事件回调，`closeCallBack` 的 `args.command` 为 `cancel \| sure \| close` |

## 使用

```vue
<script setup lang="ts">
import { h } from "vue";
import { addDialog } from "@/components/ReDialog";

function open() {
  addDialog({
    title: "新增点位",
    width: "600px",
    props: { tagId: "t1" },
    contentRenderer: () => h(PointForm, { /* 也可在此传 props */ }),
    beforeSure: (done, { options }) => {
      // 校验通过后
      done();
    },
    closeCallBack: ({ args }) => {
      if (args.command === "sure") { /* 刷新列表 */ }
    }
  });
}
</script>
```

## 注意

- `index.ts` 用 `useTimeoutFn` 实现延时，`closeDialog` 里的 splice 依赖当时的 `index`；连续关闭多个时应从后往前或改用 `closeAllDialog`。
- `contentRenderer` 内不要留副作用，弹框关闭后组件即销毁。
- 嵌套弹框必须给内层 `appendToBody: true`，否则会挂在外层 dialog 内部。
- 当前业务代码未直接使用 `addDialog`（页面仍用模板式 `el-dialog`），组件保留可用。
