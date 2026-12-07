# src/assets/iconfont — 本地字体图标

上级：[assets](../README.md)

从 iconfont.cn 导出的整套图标字体资源，在 `main.ts` 中全局引入：

```ts
import "./assets/iconfont/iconfont.js";
import "./assets/iconfont/iconfont.css";
```

## 文件

| 文件 | 说明 |
| --- | --- |
| `iconfont.css` | `@font-face` 声明与 `.iconfont` 类（含 Unicode 码点） |
| `iconfont.js` | Symbol 形式的 SVG 雪碧图，`<svg><use xlink:href="#icon-xxx">` 使用 |
| `iconfont.json` | 图标清单（名称、字体类、Unicode），便于检索 |
| `iconfont.ttf` / `.woff` / `.woff2` | 字体文件，按浏览器能力降级加载 |

## 使用

```vue
<!-- 字体类 -->
<i class="iconfont icon-xxx" />

<!-- symbol -->
<svg class="icon" aria-hidden="true">
  <use xlink:href="#icon-xxx" />
</svg>

<!-- 或走包装组件 -->
<FontIcon icon="icon-xxx" />
```

## 注意

- 图标名以 `iconfont.json` 为准；重命名需重新导出整套文件。
- 这套图标只在个别老页面用到，新页面优先 `~icons/...`（Iconify）或 `assets/svg/`。
- 字体文件有缓存，替换后需强制刷新浏览器才能看到新图标。
