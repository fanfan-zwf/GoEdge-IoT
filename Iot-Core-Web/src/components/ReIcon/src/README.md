# ReIcon/src — 图标组件实现

上级：[ReIcon](../README.md)

各图标形态的 `defineComponent` 实现，以及统一渲染函数 `useRenderIcon`。均为渲染函数组件，不是 SFC。

## 文件

| 文件 | 说明 |
| --- | --- |
| `iconifyIconOffline.ts` | `IconifyIconOffline`：`@iconify/vue/dist/offline` 的 `Icon`，`icon` 支持字符串/对象/函数；对象时先 `addIcon` 注册 |
| `iconifyIconOnline.ts` | `IconifyIconOnline`：`@iconify/vue` 在线版，`icon` 只接受 `前缀:名称` 字符串 |
| `iconfont.ts` | `FontIcon`：根据 `uni`/`iconType="uni"`、`svg`/`iconType="svg"` 或默认 `font-class` 渲染 `<i>`/`<svg>`/`<i class="iconfont">` |
| `offlineIcon.ts` | 离线图标清单：用 `~icons/*?raw` 导入 SVG 源串，`getSvgInfo` 解析后 `addIcon` 注册到 iconify |
| `hooks.ts` | `useRenderIcon(icon, attrs)`：判断 SVG 字符串 / 图片 URL / `IF-` iconfont / iconify 名称，返回对应组件；SVG 字符串有 200 条 LRU 缓存 |
| `types.ts` | `iconType`：iconify 属性 + `fill`/`style` 等通用属性 |
| `Select.vue` | `IconSelect`：tabs 切换 `ep:`/`ri:`/`fa-solid:`，每页 35 个，`defineModel` 双向绑定，`~icons/ri/search-eye-line` 做搜索图标 |

## 约定

- `useRenderIcon` 的判定顺序：SVG 字符串 → 图片 URL → `IF-` 前缀（iconfont）→ 其余交给 iconify 名称。
- SVG 字符串会被去掉 `width`/`height` 属性再注入，尺寸由外部 `attrs` 控制。
- 新增离线图标：在 `offlineIcon.ts` 中 `import X from "~icons/xx/name?raw"` 并 `addIcon(info)`，不要直接改 `data.ts`。
- `Select.vue` 的候选来自 `data.ts`，分页大小 35，搜索为本地 `includes` 过滤。
