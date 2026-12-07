# directives/ripple — 水波纹指令

上级：[directives](../README.md)

`v-ripple`：点击时从鼠标位置扩散一圈水波纹（Material 风格），支持中心扩散、圆形裁剪与自定义颜色。样式在 `index.scss` 中通过 `.ripple` 相关类实现。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `export interface RippleOptions`、`RippleDirectiveBinding` + `export const ripple: Directive`：`pointerdown` 时创建波纹节点并动画结束后移除 |
| `index.scss` | 波纹容器、动画关键帧、`center`/`circle` 修饰类 |

## 参数

| 写法 | 说明 |
| --- | --- |
| `v-ripple` | 从点击位置扩散 |
| `v-ripple.center` | 从元素中心扩散 |
| `v-ripple.circle` | 圆形边界裁剪（适合圆形按钮） |
| `v-ripple="{ class: 'bg-blue-500' }"` | 自定义波纹颜色（支持 tailwind 类） |
| `v-ripple="false"` | 关闭 |

## 用法

```vue
<el-button v-ripple>默认</el-button>
<el-button v-ripple.center.circle>中心圆形</el-button>
<el-button v-ripple="{ class: 'bg-red-400' }">自定义颜色</el-button>
```

## 注意

- 元素需要 `position: relative; overflow: hidden` 才能正确裁剪，指令会给 `position: static` 的元素补 `relative`。
- 波纹节点是动态插入的 `span`，动画结束后自动移除，不会持续堆积。
- `class` 走 tailwind 工具类时，确保该类已被扫描进产物（`tailwind.css` 的 safelist 或源码中出现过）。
