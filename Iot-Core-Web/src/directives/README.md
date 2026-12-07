# directives — 全局指令

上级：[src](../README.md)

`v-*` 自定义指令集合，统一由 [`index.ts`](./index.ts) 聚合导出，`main.ts` 里批量注册。权限类指令直接操作 DOM（无权限即移除元素），交互类指令基于 `@vueuse/core` 的 `useEventListener`，卸载时自动解绑。

## 子目录

| 目录 | 指令 | 说明 |
| --- | --- | --- |
| [auth](./auth/README.md) | `v-auth` | 按**角色**（`meta.roles` 口径）控制元素显隐 |
| [copy](./copy/README.md) | `v-copy` | 点击复制文本并 toast 提示 |
| [longpress](./longpress/README.md) | `v-longpress` | 长按 / 长按连发回调 |
| [optimize](./optimize/README.md) | `v-optimize` | 防抖 / 节流事件绑定 |
| [perms](./perms/README.md) | `v-perms` | 按**权限点**（后端 `topic_key`）控制元素显隐 |
| [ripple](./ripple/README.md) | `v-ripple` | 点击水波纹效果 |
| [dragScroll](./dragScroll/README.md) | - | **空目录**，指令未实现也未注册 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `export * from` 六个已实现指令，供 `main.ts` 遍历注册 |

## 使用

```vue
<el-button v-auth="'admin'">仅管理员</el-button>
<el-button v-perms="'config:scada:screen:add'">新建组态</el-button>
<el-button v-copy="row.id">复制 ID</el-button>
<el-button v-longpress="onHold">长按</el-button>
<button v-optimize:throttle="{ event: 'click', fn: submit, timeout: 500 }">提交</button>
<div v-ripple>点我</div>
```

## 注意

- `v-auth` 判角色、`v-perms` 判权限点，两者数据源不同：前者读用户 `roles` + 路由 `meta.roles`，后者读 `permissions`；本项目按钮级控制统一用 `v-perms`。
- 指令在 `mounted` 阶段直接 `removeChild`，元素一旦被移除不会因权限变化而恢复；切换用户请刷新页面（登录流程本身会重载路由）。
- `dragScroll` 只有目录没有实现，属于脚手架预留，不要误以为可用。
- 新增指令需要在 `index.ts` 补一行 `export *`，否则 `main.ts` 注册不到。
