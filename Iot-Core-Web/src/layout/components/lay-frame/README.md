# lay-frame — 多 iframe 页面缓存容器

上级：[components](../README.md)

包裹 `router-view` 拿到的组件，专门处理 `meta.frameSrc`（内嵌外部系统）页面的**实例保活**：切换标签时不销毁 iframe，避免外部系统被反复重新加载。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | props：`currRoute: RouteLocationNormalizedLoaded`、`currComp: Component`；默认插槽回传 `{ Comp, fullPath, frameInfo }` |

## 工作方式

| 步骤 | 说明 |
| --- | --- |
| 1. 判定 `keep` | `$config.KeepAlive && currRoute.meta.keepAlive && !!currRoute.meta.frameSrc` |
| 2. 缓存组件 | 监听 `currRoute.fullPath`，`keep` 且 `MAP` 中不存在该 path 时 `setMap(path, currComp)`；随后把 `getMap()` 结果写入 `compList` |
| 3. 渲染 | 对 `compList` 中每一项渲染 `<div v-show="fullPath === currRoute.fullPath">` + 插槽；另有一个 `v-show="!keep"` 的普通插槽渲染非 frame 页面 |
| 4. 清理 | 监听 `multiTags`：当带 `frameSrc` 的标签数 < `MAP.size` 时，删除已关闭 path 对应的缓存并刷新 `compList` |

缓存容器本身由 [`layout/hooks/useMultiFrame.ts`](../../hooks/useMultiFrame.ts) 提供（模块级 `Map`）。

## 注意

- 只有 `meta.frameSrc` + `meta.keepAlive` 同时存在才会进缓存；普通页面始终走 `normalComp` 分支，不受影响。
- `v-show` 而非 `v-if` 是保活的关键——改成 `v-if` 会导致 iframe 被销毁重建。
- `MAP` 的清理依赖标签页 `multiTags` 的变化顺序，**不要**在业务里手动 `delMap` 正在显示的 path。
- 该组件同时被 `layout/frame.vue`（路由级 iframe 页）和 `lay-content` 使用，改动前先确认两处插槽契约一致：`{ Comp, fullPath, frameInfo }`。
- 本仓库目前没有配置 `frameSrc` 的路由，属于预留能力。
