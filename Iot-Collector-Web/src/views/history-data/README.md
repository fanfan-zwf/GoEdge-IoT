# 历史数据查询

历史数据查询页面，展示点位的历史记录数据。

## 📁 文件列表

| 文件 | 说明 |
|------|------|
| `index.vue` | 历史数据查询主页面 |

## 🎯 页面功能

- 历史数据列表展示
- 时间范围筛选
- 分页查询
- 数据导出

## 📝 数据模型

```typescript
interface HistoryData {
  time: string;   // 时间戳
  value: any;     // 数据值
  msg: string;    // 状态信息
}
```

## 🎯 标签页

- 路由：`/history-data/:pointId`，由历史配置页「查看数据」打开，每个点位一个标签（`name + params` 去重）。
- 激活：`showLink:false` 写在父路由，叶子路由不覆盖 → lay-tag 按 `params` 严格匹配，
  同时开多个历史数据标签时只有当前 `pointId` 高亮。
- 关闭：标签 `path` 带 id，关背景标签不会跳页；关当前标签才回退到上一个标签。
- 标题：页面加载后自动改为 `历史数据 · {Tag}`（只改当前标签，不动共享的 `route.meta`）。

## 🔗 相关链接

- [返回页面目录](../README.md)
- [历史配置页面](../history/README.md)
