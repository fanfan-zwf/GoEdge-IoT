# error — 错误页

上级：[views](../README.md)

目前只有一个全屏 404 页面，由 [`router/utils.ts`](../../router/utils.ts) 在动态路由注册完成后追加为通配路由（`/:pathMatch(.*)*`），避免刷新动态路由页面时误跳 404。

## 文件

| 文件 | 说明 |
| --- | --- |
| `404.vue` | `defineOptions({ name: "404" })`；`assets/status/404.svg` 插画 + `v-motion` 入场动画 + "返回首页/上一页"按钮 |

## 注意

- **不存在** `403.vue` / `500.vue`：早期 README 提到的这两个文件已不存在。接口 403 由 axios 拦截器提示，不跳页面。
- 404 路由是"兜底"而非菜单项，`meta` 不带 `showLink`，不会出现在侧边栏。
- 页面用 `v-motion`，依赖 `@vueuse/motion` 已在 `main.ts` 注册；移除该依赖会导致指令失效但页面仍可渲染。
- 修改插画只需替换 `assets/status/404.svg`，组件按 `?component` 方式引入。
