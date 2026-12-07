# ReImageVerify/src — 验证码实现

上级：[ReImageVerify](../README.md)

绘制逻辑与组件解耦：`hooks.ts` 负责 canvas 画图，`index.vue` 负责绑定与事件。

## 文件

| 文件 | 说明 |
| --- | --- |
| `hooks.ts` | `useImageVerify(width = 120, height = 40)`：返回 `{ domRef, imgCode, setImgCode, getImgCode }`；`draw()` 生成 4 位数字、随机字号 18~41px、随机旋转 -30°~30°、随机浅色背景与干扰线 |
| `index.vue` | `defineOptions({ name: "ReImageVerify" })`；`props.code` 与 `imgCode` 双向 watch，`defineExpose({ getImgCode })`；模板仅一个 `<canvas width=120 height=40 @click="getImgCode">` |

## 实现要点

- `onMounted` 自动生成第一张验证码。
- 字符集常量 `NUMBER_STRING = "0123456789"`，每位独立随机字号/角度。
- 背景色用 `randomColor(180, 230)` 保证浅色调，文字用深色。
- 组件内没有对外暴露 canvas 尺寸，120×40 来自 SFC 模板属性与 hooks 默认值两处，改动需同时改。
