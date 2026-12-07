# lay-panel — 右侧设置抽屉外壳

上级：[components](../README.md)

设置面板的容器：从右侧滑出的抽屉，负责开关、点击遮罩关闭、标题栏、滚动区、底部"清空缓存"按钮，具体设置项由使用方通过默认插槽塞入（目前唯一使用者是 [`lay-setting`](../lay-setting/README.md)）。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 无 props；内部 `show` 控制显隐，默认插槽渲染设置内容 |

## 交互

| 行为 | 实现 |
| --- | --- |
| 打开 | 监听 `emitter.on("openPanel")`（导航栏设置图标 → `useNav().onPanel()` 触发） |
| 关闭 | 点击抽屉外部（`onClickOutside`，`clientX > target.offsetLeft` 才关）、右上角关闭图标 |
| 卸载 | `onBeforeUnmount` 里 `emitter.off("openPanel")`，防止重复注册后多次触发 |
| 清缓存 | 底部红色文字按钮 → `useDataThemeChange().onReset()`：移除 token、清空 `storageLocal()`、按 `platform-config.json` 重置主题、清空标签页、跳 `/login`、`resetRouter()` |

## 结构

```
.right-panel-background（遮罩）
.right-panel
├── header  标题（panel.pureSystemSet）+ 关闭按钮
├── el-scrollbar height: calc(100vh - 104px)
│   └── <slot />
└── footer  清空缓存按钮
```

## 注意

- 显隐状态**不在** Pinia 里，只由 `openPanel` 事件驱动；其他位置要打开面板必须 `emitter.emit("openPanel")`，不要直接操作 DOM 类名。
- 遮罩点击判断带 `clientX` 条件，抽屉自身区域的点击不会误关。
- 底部按钮是危险操作：会清掉 `responsive-core-*` 下的全部界面配置与登录态。新增设置项时不要在此追加其他"重置"按钮，避免语义混淆。
- 面板宽度/动画定义在组件 scoped 样式中，若页面需要嵌套第二个抽屉，请复用本组件而不是复制样式。
