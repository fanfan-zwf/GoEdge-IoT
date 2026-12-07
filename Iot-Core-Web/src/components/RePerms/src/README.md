# RePerms/src — 权限包装实现

上级：[RePerms](../README.md)

十几行的渲染函数组件，全部逻辑交给 `hasPerms`。

## 文件

| 文件 | 说明 |
| --- | --- |
| `perms.tsx` | `defineComponent({ name: "Perms", props: { value: { type: undefined, default: [] } } })`；`render` 返回 `hasPerms(props.value) ? <Fragment>{slots.default?.()}</Fragment> : null` |

## 实现要点

- `props.value` 的 `type` 故意设为 `undefined`，同时接受 `string` 与 `string[]`。
- 用 `Fragment` 包裹 slot，避免多根节点时的告警与额外 DOM。
- 无 slot 时直接返回 `null`。
- `hasPerms` 定义在 [`src/utils/auth.ts`](../../../utils/auth.ts)：读取 Pinia `user` 的 `permissions`，支持 `*:*:*` 通配与数组全包含判断。
