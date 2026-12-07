# ReAuth — 路由角色权限组件

上级：[components](../README.md)

按钮/区块级权限组件 `<Auth>`：根据当前用户 `roles` 与传入的 `value` 比对，决定渲染还是移除内容。判定逻辑来自 `router/utils.ts` 的 `hasAuth`，与 `v-auth` 指令同源。已在 `main.ts` 全局注册。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 组件实现（TSX 渲染函数） |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | 导出 `Auth` 组件 |
| `src/auth.tsx` | 组件实现：`defineComponent` + `render`，无权限返回 `null` |

## 使用

```vue
<!-- 单个角色 -->
<Auth value="admin">
  <el-button>仅管理员可见</el-button>
</Auth>

<!-- 多角色，任一命中即可 -->
<Auth :value="['admin', 'editor']">...</Auth>
```

## 说明

- `value` 支持 `string` / `string[]`；与 `useUserStoreHook().roles` 求交集。
- 路由级菜单过滤在 `store/modules/permission.ts` 完成，本组件只处理页面内区块。
- 后端真实接口权限请用 `v-perms` / `<Perms>`（对应 `topic_key`），不要与 `Auth` 混用。
