# ReMap/src — 高德地图实现

上级：[ReMap](../README.md)

单文件 SFC，无 props/emits，面板即全屏容器。生命周期全部在 `onBeforeMount` / `onUnmounted` 内完成。

## 文件

| 文件 | 说明 |
| --- | --- |
| `Amap.vue` | `defineOptions({ name: "Amap" })`；`AMapLoader.load` → `new AMap.Map` → ToolBar/MapType → `MarkerCluster` → `mapJson()` 灌点 → `complete()` 关闭 loading |

## 实现要点

- **数据源已失效**：`const mapJson = () => Promise.resolve({ code: 0, data: [] })`，原 mock 车辆数据已删除，`MarkerCluster.setData([])` 后地图没有标记。
- 车辆渲染依赖 `driver / plateNumber / orientation / lng / lat` 字段，接入真实接口时按此结构返回即可。
- `mapSet.loading` 在桌面端初始为 `false`（`deviceDetection()`），移动端才显示 loading。
- `map.on("complete")` 里关闭 loading，若瓦片加载失败会一直 loading（catch 里也会置 false）。
- 引入了 `MapConfigureInter` 接口约束地图实例方法，便于替换/扩展。
