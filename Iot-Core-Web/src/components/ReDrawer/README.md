# ReDrawer — 命令式抽屉

上级：[components](../README.md)

与 [ReDialog](../ReDialog/README.md) 同构的**命令式抽屉**：`addDrawer({...})` 打开 `el-drawer`，内容由 `contentRenderer` 提供，支持自定义头/底、按钮钩子、Popconfirm 与 loading。全局挂载一次，支持多个抽屉叠加。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 全局状态 `drawerStore` + `addDrawer/closeDrawer/updateDrawer/closeAllDrawer`，`withInstall` 导出 `ReDrawer` |
| `index.vue` | 渲染层：`v-for` 遍历 `drawerStore`，处理默认底部按钮与事件 |
| `type.ts` | `DrawerOptions`、`DrawerProps`、`ButtonProps`、`EventType`、`ArgsType` |

## 全局挂载（必须）

`src/App.vue` 中已注册，路由切换时会关闭全部抽屉：

```vue
<ReDrawer />
```

## 命令式 API

| API | 说明 |
| --- | --- |
| `addDrawer(options)` | 打开抽屉；`openDelay` 可延迟推入 |
| `closeDrawer(options, index, args?)` | 置 `visible=false` → `closeCallBack` → `closeDelay`（默认 200ms）后移除 |
| `updateDrawer(value, key = "title", index = 0)` | 修改指定抽屉属性 |
| `closeAllDrawer()` | 清空队列 |
| `drawerStore` | `ref<DrawerOptions[]>` |

## 常用 options

| 字段 | 说明 |
| --- | --- |
| `title` / `size` / `direction` / `withHeader` | 常规 `el-drawer` 属性 |
| `contentRenderer({ options, index })` | **必填**，返回内容组件/VNode |
| `props` | 透传给内容组件 |
| `headerRenderer` / `footerRenderer` / `footerButtons` / `hideFooter` | 自定义头/底 |
| `popConfirm` | 确定按钮气泡确认（注意是驼峰，Dialog 里叫 `popconfirm`） |
| `sureBtnLoading` | 确定按钮自动 loading，配合 `beforeSure` 的 `closeLoading()` |
| `beforeSure` / `beforeCancel` | 关闭前置钩子，调 `done()` 才真正关闭 |
| `open` / `close` / `closeCallBack` / `openAutoFocus` / `closeAutoFocus` | 生命周期回调 |

## 使用

```vue
<script setup lang="ts">
import { h } from "vue";
import { addDrawer } from "@/components/ReDrawer";

function open() {
  addDrawer({
    title: "采集器详情",
    size: "480px",
    contentRenderer: () => h(CollectorDetail),
    beforeSure: done => done()
  });
}
</script>
```

## 注意

- `popConfirm` 与 `ReDialog` 的 `popconfirm` 大小写不一致，迁移代码时不要直接拷贝 options。
- 与 Dialog 一样，`closeDrawer` 的 `index` 是快照值，批量关闭请用 `closeAllDrawer`。
- 抽屉内再开弹框时，弹框需 `appendToBody` 才能盖在抽屉之上。
- 当前业务代码未直接使用 `addDrawer`，保留可用。
