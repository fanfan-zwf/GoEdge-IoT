# utils/localforage — 带过期时间的本地存储

上级：[utils](../README.md)

对 `localforage` 的二次封装：优先 IndexedDB、自动降级 localStorage，支持按分钟设置过期时间，并提供完整 TS 类型。用于缓存组态草稿、离线数据等较大对象。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.ts` | `class StorageProxy` + `export const localForage = () => new StorageProxy(forage)`；实现 `setItem/getItem/removeItem/clear/keys` |
| `types.d.ts` | `LocalForage`、`ProxyStorage`、`ExpiresData` 类型声明 |

## 接口

| 方法 | 说明 |
| --- | --- |
| `setItem(k, v, m = 0)` | 写入；`m` 为缓存分钟数，`0` 表示永久 |
| `getItem(k)` | 读取，已过期返回 `null` 并删除 |
| `removeItem(k)` | 删除单个 key |
| `clear()` | 清空 |
| `keys()` | 列出全部 key |

## 使用

```ts
import { localForage } from "@/utils/localforage";

const storage = localForage();
await storage.setItem("scada:draft", content, 60); // 缓存 60 分钟
const draft = await storage.getItem("scada:draft");
```

## 注意

- 实例名固定 `iot-core`（采集器前端用 `iot-collector`），与 `responsive-storage`、`storageLocal` 是**三套独立存储**，key 不要混用；实例名隔离保证同域部署时两个前端各用各的 IndexedDB。
- 过期判断在读取时做（惰性删除），不会主动清理。
- IndexedDB 在隐私模式/部分内嵌浏览器不可用，会自动降级到 localStorage，容量从数百 MB 降到约 5MB。
- 存储的是 `{ data, expires }` 包装对象，直接看 DevTools 时注意解包。
