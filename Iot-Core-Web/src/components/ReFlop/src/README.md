# ReFlop/src — 翻牌时钟实现

上级：[ReFlop](../README.md)

拆成"外壳 + 单张牌"两层：`index.vue` 负责计时与布局，`filpper.tsx` 负责单张牌的翻转动效。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 翻牌钟外壳：6 个 `ref` 指向 6 张牌，`init()` 写入当前时间，`setInterval(1000)` 里逐位比较并调 `flipDown(旧, 新)` |
| `filpper.tsx` | 单张牌组件（name 也是 `ReFlop`）：props `frontText`/`backText`/`duration`，暴露 `setFront(text)` 与 `flipDown(front, back)` |
| `filpper.css` | 牌面上下半区、`.m-flipper` 3D 翻转关键帧；`duration` 需与 `animation-duration` 保持一致 |

## 实现要点

- `formatDate(date, "hhiiss")` 用正则格式化，得到 6 位字符串，逐位对应 6 张牌。
- 翻牌时 `isFlipping` 上锁，动画期间重复调用会被忽略，避免牌面错乱。
- `index.vue` 里的 `flipObjs` 通过 `onMounted` 收集组件实例后统一 `setFront` 初始化。
- 牌面文字类型是 `number`（`propTypes.number`），传入字符串会告警。
