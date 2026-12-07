# lay-notice — 通知中心（示例组件）

上级：[components](../README.md)

导航栏通知铃铛 + 下拉面板的脚手架示例：两个页签（通知 / 消息）、未读计数、空状态。**当前未被任何页面或布局引用**，数据全部来自本地 `data.ts` 的静态示例，接后端时需自行改造。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 铃铛入口 + `el-dropdown` 面板；`activeKey` 切换页签，`onWatchMore` 关闭下拉，`onMarkAsRead` 标记已读（仅内存） |
| `data.ts` | `ListItem`/`TabItem` 类型 + `noticesData` 静态数据（第一条"通知"为空列表，第二条"消息"含 3 条示例） |

## 子目录

| 目录 | 说明 |
| --- | --- |
| [`components/`](./components/README.md) | `NoticeList.vue`（列表/空状态）与 `NoticeItem.vue`（单条，标题/描述溢出时出 tooltip） |

## 数据约定

```ts
interface ListItem {
  avatar: string;       // 头像 URL
  title: string;        // 标题（已本地化文本）
  datetime: string;     // 展示用时间字符串
  type: string;         // 分类标识
  description: string;  // 描述
  status?: "primary" | "success" | "warning" | "info" | "danger";
  extra?: string;
}
```

`TabItem` 额外带 `key`、`name`（i18n key，经 `$t` 转换）、`list`、`emptyText`。

## 接入建议

- 挂到 `lay-navbar` 时，把 `notices` 换成接口数据，并给铃铛加 `hasAnyNoticeData` 红点。
- `onMarkAsRead` 目前只改本地状态，需要持久化时补接口调用。
- 头像使用了外链示例图，生产环境替换为自有 CDN，避免外链失效。
- 无需通知功能时可直接删除整个目录，`layout` 主链路不受影响。
