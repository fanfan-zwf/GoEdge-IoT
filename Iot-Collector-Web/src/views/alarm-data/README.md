# 报警数据查询

报警数据查询页面，展示报警历史记录。

## 📁 文件列表

| 文件 | 说明 |
|------|------|
| `index.vue` | 报警数据查询主页面 |

## 🎯 页面功能

- 报警数据列表展示
- 时间范围筛选
- 分页查询
- 状态显示（报警/恢复）
- 动态标签页标题更新

## 📝 数据模型

```typescript
interface AlarmData {
  Id: number;           // 记录ID
  Alarm_Id: number;     // 报警配置ID
  Status: string;       // 状态（报警/恢复）
  Time: string;         // 报警时间
}
```

## 🎯 标签页

- 路由：`/alarm-data/:alarmId`，由报警配置页「查看数据」打开，每个报警一个标签（`name + params` 去重）。
- 激活：`showLink:false` 写在父路由，叶子路由不覆盖 → lay-tag 按 `params` 严格匹配，
  同时开多个报警数据标签时只有当前 `alarmId` 高亮。
- 关闭：标签 `path` 带 id，关背景标签不会跳页；关当前标签才回退到上一个标签。
- 标题：页面加载后自动改为 `报警数据 · {Tag}`（只改当前标签，不动共享的 `route.meta`）。

```typescript
const updateTabTitle = async () => {
  const alarms = await configApi.alarm.query({ page: 1, pageSize: 1000 });
  const alarm = alarms.find(a => a.Id === routeAlarmId.value);
  if (!alarm?.Tag) return;
  const title = `${t("menus.pureAlarmData")} · ${alarm.Tag}`;
  // 只改当前标签：route.meta 全局共享，改了会污染其它同类标签
  document.title = `${title} | Iot-Collector`;
  const tag = useMultiTagsStoreHook().multiTags.find(
    x => x.name === "AlarmData" && String(x.params?.alarmId) === String(routeAlarmId.value)
  );
  if (tag) tag.meta.title = title;
};
```

## 🔗 相关链接

- [返回页面目录](../README.md)
- [报警配置页面](../alarm/README.md)
