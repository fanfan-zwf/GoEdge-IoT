# ReCol — 响应式列封装

上级：[components](../README.md)

对 `el-col` 的极简封装：一个 `value` 同时写入 `xs/sm/md/lg/xl`，保证各断点列宽一致（`el-col` 默认需要分别写五个属性）。业务页面里大量使用 24 栅格布局，这个组件能少写很多重复属性。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `defineComponent` + `render`：`h(ElCol, { xs, sm, md, lg, xl, ...attrs })` |

## 使用

```vue
<ReCol :value="6">…</ReCol>   <!-- 等价于五个断点都占 6/24 -->
```

## 注意

- 需要不同断点不同宽度时直接用 `el-col`，不要改造本组件。
- `attrs` 会透传（`offset`、`push`、`pull` 等仍可用）。
- 无 `src/` 子目录，实现就在 `index.ts`。
