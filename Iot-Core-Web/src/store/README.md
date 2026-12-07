# store — Pinia 全局状态

上级：[src](../README.md)

Pinia 实例与全部状态模块。所有跨页面共享的数据（用户、权限菜单、标签页、布局、主题、表格设置）都在这里；模块统一 `defineStore("pure-xxx")` + `useXxxStoreHook()` 的写法。

## 子目录

| 目录 | 说明 |
| --- | --- |
| [modules](./modules/README.md) | 6 个业务 store |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `createPinia()` + `setupStore(app)`，导出 `store` |
| `types.ts` | `appType/userType/multiType/cacheType/positionType/setType` 等状态类型 |
| `utils.ts` | 统一再导出：`store`、`routerArrays`、`router/resetRouter/constantMenus`、`getConfig`、`responsiveStorageNameSpace`、`ascending/filterTree/...`、常用 `@pureadmin/utils` 方法与 store 类型 |

## 使用

```ts
import { useUserStoreHook } from "@/store/modules/user";
import { usePermissionStoreHook } from "@/store/modules/permission";

const { permissions } = useUserStoreHook();
const { wholeMenus } = usePermissionStoreHook();
```

## 注意

- `store/utils.ts` 是"循环依赖拆解层"：模块里引用它会拿到 `store/router/config`，避免直接 import 造成环。
- 状态持久化走 `responsive-storage`（布局/主题/语言）与 `storageLocal`（token/标签页），命名空间来自 `config/index.ts`。
- 新增 store 请放 `modules/` 并按 `useXxxStore` + `useXxxStoreHook` 双导出，保持与现有 6 个模块一致。
