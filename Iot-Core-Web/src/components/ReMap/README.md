# ReMap — 高德地图组件

上级：[components](../README.md)

基于 `@amap/amap-jsapi-loader` 的高德地图封装（组件名 `Amap`）：初始化地图、ToolBar/MapType 控件、车辆 Marker 聚合，点击标记放大并居中。**注意：当前 `mapJson()` 已改为返回空数组（mock 已移除），地图上不会出现任何车辆点。**

## 子目录

| 目录 | 说明 |
| --- | --- |
| [src](./src/README.md) | 单个 SFC 实现 |

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `withInstall` 包装，命名导出 `Amap` 并 `export default` |

## 使用

```vue
<script setup lang="ts">
import { Amap } from "@/components/ReMap";
</script>

<template>
  <Amap />
</template>
```

## 依赖的全局配置

组件从 `app.config.globalProperties.$config.MapConfigure` 读取：

| 字段 | 说明 |
| --- | --- |
| `amapKey` | 高德 JS API Key，缺失会加载失败 |
| `options` | 传给 `new AMap.Map(container, options)` 的配置（center/zoom 等） |

该配置来自 `public/platform-config.json` → `src/config/index.ts` 注入，部署前必须填有效 Key。

## 注意

- `MapConfigure.amapKey` 为空或域名未在高德控制台加白时，`AMapLoader.load` 会 reject 并 `throw "地图加载失败"`。
- 车辆图标用 `@/assets/car.png`，按 `orientation` 旋转；标记文案为 `车牌(司机)`。
- 聚合点配置：`gridSize=80`、`maxZoom=14`，点击标记 `setZoom(13)` + `setCenter`。
- 组件在 `onUnmounted` 调 `map.destroy()`，但 `MarkerCluster` 未单独清理，频繁切换路由需留意内存。
- 当前业务页面未引用（`views/drive` 为空目录），属脚手架示例组件。
