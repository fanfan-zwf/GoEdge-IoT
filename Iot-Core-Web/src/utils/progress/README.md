# utils/progress — 顶部进度条

上级：[utils](../README.md)

对 `nprogress` 的单例配置：路由守卫在 `beforeEach` 调 `NProgress.start()`、`afterEach`/`onError` 调 `NProgress.done()`，导出即配置好的实例。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `NProgress.configure({ easing: "ease", speed: 500, showSpinner: false, trickleSpeed: 200, minimum: 0.3 })`，`export default NProgress` |

## 使用

```ts
import NProgress from "@/utils/progress";

NProgress.start();
NProgress.done();
```

## 注意

- 全局只有一个实例，重复 `import` 不会创建新进度条。
- 路由守卫已统一调用，业务代码里只应在**长耗时手动操作**（如大文件上传）时自行 start/done。
- 样式来自 `nprogress/nprogress.css`，已在本文件顶部引入，无需再引。
- `showSpinner: false`，只显示顶部细条；颜色跟随 `#nprogress .bar` 的默认主题色，如需改色在 `element-plus.scss` 覆盖。
