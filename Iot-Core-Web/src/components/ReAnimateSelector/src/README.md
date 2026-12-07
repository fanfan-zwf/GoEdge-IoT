# ReAnimateSelector/src — 动画选择器实现

上级：[ReAnimateSelector](../README.md)

组件的实际实现：`index.vue` 负责交互与弹层，`animate.ts` 只存数据。与上层 `index.ts` 分离是为了让动画清单可以被其它模块单独引用（例如组态属性面板直接列出动画名）。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 输入框 + `el-popover` 列表；点击项后 `emit("update:modelValue", name)` 并关闭弹层；悬停时重播动画预览 |
| `animate.ts` | 导出动画分组与类名数组（fade / zoom / bounce 等） |

## 注意

- 动画类名必须与 `animate.css` 版本匹配，升级 animate.css 时要同步清单。
- 预览元素使用 `animationend` 清空类名，避免重复选择同一动画时不再播放。
