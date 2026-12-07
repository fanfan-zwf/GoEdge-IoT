# 历史配置管理

历史（History）配置页面，管理数据历史记录配置。

## 📁 文件列表

| 文件 | 说明 |
|------|------|
| `index.vue` | 历史配置主页面 |

## 🎯 页面功能

- 历史配置列表展示
- 新增/编辑历史配置
- 删除历史配置
- 搜索筛选
- 分页
- 导入/导出 Excel
- **查看历史数据**（跳转到历史数据页面）

## 📝 数据模型

```typescript
interface HistoryConfig {
  Id: number;           // 配置ID
  Point_Id: number;     // 关联点位ID
  Config: string;       // 历史配置（record/null）
  Creation_Time: string; // 创建时间
}
```

## 🔗 跳转逻辑

点击"查看数据"按钮会在框架标签栏里打开历史数据页面（保留侧边栏与标签栏，不新开浏览器窗口）：

```typescript
const viewHistoryData = (row: any) => {
  const pointIdStr = String(row.Point_Id);
  // 每个点位一个标签：handleTags("push") 按 name + params 去重，已打开则复用；
  // 标签 path 带 id，关闭后台标签时不会误判成当前标签
  useMultiTagsStoreHook().handleTags("push", {
    path: `/history-data/${pointIdStr}`,
    name: "HistoryData",
    params: { pointId: pointIdStr },
    meta: { title: `${t("menus.pureHistoryData")} · ${point?.Tag || pointIdStr}` }
  });
  router.push({ name: "HistoryData", params: { pointId: pointIdStr } });
};
```

约定：

- `params` 必须是字符串（路由参数解析出来也是字符串），否则标签激活无法高亮。
- 历史数据路由（`/history-data/:pointId`）的 `showLink:false` 写在父级，叶子路由不覆盖——
  多个历史数据标签靠 `params` 严格匹配，只有当前点位高亮。
- 标签 `path` 带 id：关闭背景里的标签不会触发跳页。

## 🔗 相关链接

- [返回页面目录](../README.md)
- [历史数据页面](../history-data/README.md)
