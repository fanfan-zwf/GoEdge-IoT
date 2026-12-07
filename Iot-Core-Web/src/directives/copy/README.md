# directives/copy — 点击复制指令

上级：[directives](../README.md)

`v-copy`：点击元素把绑定值写入剪贴板，成功/失败用 `@/utils/message` 弹一条提示。内部用 `copyTextToClipboard` + `useEventListener`，卸载时自动解绑。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `export const copy: Directive`，`mounted` 绑定 click，`updated` 同步 `el.copyValue` |

## 用法

```vue
<el-button v-copy="row.id">复制 ID</el-button>
<el-button v-copy="JSON.stringify(row)">复制整行</el-button>
```

## 注意

- 绑定值必须是字符串（或可被 `copyTextToClipboard` 处理的值）；`null/undefined` 复制结果为 `"undefined"`。
- 空值会 `throw new Error('[Directive: copy]: need value! Like v-copy="modelValue"')`。
- 提示文案固定"复制成功/复制失败"，不支持自定义。
- 浏览器要求 HTTPS 或 localhost 才能使用 Clipboard API，内网 HTTP 部署时可能走降级方案（`copyTextToClipboard` 内部处理）。
