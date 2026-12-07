# directives/dragScroll — 空目录（预留）

上级：[directives](../README.md)

**当前目录为空**：没有任何 `index.ts`、没有被 `directives/index.ts` 导出、也没有在 `main.ts` 注册。属于脚手架保留的占位目录（原本用于"按住拖动滚动容器"类指令），本项目未实现。

## 现状

| 项 | 状态 |
| --- | --- |
| 源码文件 | 无 |
| `v-dragScroll` 指令 | 未实现 |
| 全局注册 | 未注册 |
| 业务引用 | 无 |

## 注意

- 不要在模板里使用 `v-dragScroll`，会报"Failed to resolve directive"。
- 若确实需要拖动滚动，优先用 `@vueuse/core` 的 `useScroll`/`useDraggable` 在组件内实现，或在此目录补 `index.ts` 后在 [`directives/index.ts`](../index.ts) 中导出。
- 该目录可以安全删除，不影响构建；此处保留 README 仅为说明其状态。
