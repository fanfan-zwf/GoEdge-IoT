# media — 媒体库（对象存储）

上级：[views](../README.md)

路由 `/media/list`（`name: "MediaManage"`），对应后端 `/config/media/*` + RustFS 对象存储。核心特点：**文件字节不经过业务后端**，浏览器拿预签名地址直传/直读；列表与目录树读后端 MySQL 索引（`t_media_object`），不逐次扫桶。

## 文件

| 文件 | 说明 |
| --- | --- |
| `index.vue` | 单文件页：查库列表（前缀/递归/分页/排序）、上传队列（换票 → PUT → 确认）、同步存储、新建文件夹、预览（图片/视频/音频/PDF/文本）、下载、批量删除、目录钻取 |

## 接口与权限

| 能力 | 接口 | 权限码 |
| --- | --- | --- |
| 列对象 | `mediaApi.query({ prefix, recursive, page, pageSize, sortBy, sortOrder })` | `config:media:query`（决定是否发请求） |
| 上传确认 | `mediaApi.confirm(key)`（`add` + `action=confirm`，PUT 成功后回写索引） | `config:media:add`（决定上传区是否渲染） |
| 同步存储 | `mediaApi.sync()`（`add` + `action=sync`，全量扫描桶对齐索引） | 同上 |
| 申请直传地址 | `mediaApi.uploadTicket({ key, contentType })` | `config:media:add`（决定上传区是否渲染） |
| 新建文件夹 | `mediaApi.mkdir({ dir, name })`（复用 `/config/media/add` + `isDir=true`） | 同上 |
| 直传 | `presignPutUpload({ url, file, onProgress, signal })`（原生 XHR，不经 axios） | 同上 |
| 预览 | `mediaApi.download(key)`（带令牌 GET 拿 Blob → object URL，与下载同一条后端链路） | `config:media:url` |
| 下载 | `mediaApi.download(key)` + Blob 落盘（带令牌 XHR 跟随 302，拿字节后 `createObjectURL`） | `config:media:url`（后端 handler 显式校验） |
| 删除 | `mediaApi.del(keys[])` | `config:media:del` |

后端的 `MediaPage` 返回 `{ objects, total, hasMore, truncated, rootPrefix, maxUploadSize }`。索引在 MySQL，`total` 是精确总数、`truncated` 恒为 `false`（保留字段兼容）。

## 关键实现

- **三步直传**：`customUpload()` 先 `uploadTicket` 换预签名 URL，再 `presignPutUpload` PUT 到存储，最后 `confirm` 让后端 HEAD 对象回写真实大小 / ETag 并置为已就绪；AK/SK 始终只在后端。确认失败只提示不回滚（点“同步存储”可补登记）。上传队列 `uploads` 记录进度、错误与 `abort()`，支持取消。
- **同步存储**：工具栏按钮调 `action=sync` 全量扫描桶对齐索引，覆盖外部直接写桶 / 确认失败残留；成功后弹“扫描 / 新增 / 清理”统计并重建树。首次部署（索引表为空）后端启动时会自动同步一次。
- **单文件上限**：`maxUploadSize` 来自列桶响应，`beforeUpload` 超限直接拦截；为 0 表示后端未配置、不拦截。
- **左侧文件夹树**：`loadNode` 懒加载，展开节点才用 `recursive=false` 列下一层，`isDir` 条目即子目录（key 等于当前前缀的占位对象自身要过滤掉）；树根是虚拟节点，等列表首次返回拿到 `rootPrefix` 后再加载第一层（`rootReady`），否则 `prefix` 配成 `media/` 时会把内部前缀当文件夹显示；点节点、面包屑、列表目录行都走 `jumpTo`，并通过 `setCurrentKey` 同步树选中；建目录成功后 `treeKey++` 重建树。
- **目录模式**：`recursive=false` 时按 `/` 分层，`enterDir(row)` 把目录 key 作为新前缀重新列一页；前缀非空时顶部显示面包屑（`breadcrumbs`，从受管根之后起算）与「上一级」按钮，`jumpTo()` 统一做层级跳转。
- **表头排序**：名称/路径/大小/类型/修改时间列都是 `sortable="custom"`，`onSortChange` 把 `sortBy` / `sortOrder` 交给后端——排序由 MySQL 按白名单字段完成，目录恒在前且目录内部固定按 key 升序；取消排序（order=null）回空字段即恢复 key 升序。
- **新建文件夹**：S3 没有真目录，后端落一个 0 字节、key 以 `/` 结尾的占位对象（`application/x-directory`），分层/平铺列举都会把它当目录行。入口建在当前浏览前缀下，名字白名单与后端 `BuildDirKey` 一致（文字/数字/空格与 `. _ -`，不静默改名）；已存在同名前缀时后端报错。不单独开接口与权限，是因为建目录与上传同属 `config:media:add`。
- **预览类型**：`previewKind()` 按 `contentType` 返回 `image/video/audio/embed/none`，`none` 只提供下载。
- **下载**：不能用 `window.open` / iframe 导航——浏览器导航带不了 `F-User-accountToken`。统一走 `mediaApi.download(key)`：XHR 带令牌头发起，后端校验登录、`config:media:url` 与文件存在性后 302 到存储，XHR 自动跟随后拿到 Blob，再用 `createObjectURL` + `<a download>` 落盘。**不依赖任何 Cookie**（下载专用 Cookie 与后端回退读 Cookie 的逻辑均已移除）。
- **图标**：`fileIcon()` 按 MIME 前缀映射 Element Plus 图标（Picture/VideoCamera/Headset/Document）。

## 注意

- 上传/预览 URL 都是**临时签名**，不要缓存或写进业务数据。
- 上传文件落在**当前浏览的目录**下并保持原文件名（后端不再追加日期目录/随机前缀）；同名文件自动加 `(1)(2)…` 后缀，不会覆盖已有文件。
- 上传报“网络错误或跨域被拒”：浏览器直传存储要求 RustFS 开启 CORS（桶级 `PutBucketCors` 或服务端 `RUSTFS_CORS_ALLOWED_ORIGINS`），否则预检不返回 `Access-Control-Allow-Origin`，请求会被浏览器拦下。下载同样需要桶 CORS 放行页面来源的 `GET` 与 `F-User-accountToken` 请求头（XHR 跟随 302 时会带过去，`AllowedHeader` 填 `*` 最省事）。
- 预览/下载接口要求对象已在索引里（后端先查 `t_media_object`）；报“对象未登记到媒体索引”时点“同步存储”。
- 删除走"逐个校验 key 是否在受管前缀下"，前端不要拼接 `../` 之类的 key；目录可以删除：key 以 `/` 结尾视为目录，后端递归删除该前缀下全部对象并清除索引，确认框会明确提示"其中的所有文件将一并删除"。目录行可勾选，支持批量删（父子目录同时选中也幂等，不会报错）。
- `pageSize` 默认 20，单页上限 1000；分层模式只取当前层，不再全量扫描。
- 预览返回的是 Blob object URL（与下载同一条链路），大文件（视频）会先整份下到内存再播放；预览过的 URL 在弹窗关闭时释放。
- 组件名必须是 `MediaManage`，与路由 `name` 一致，否则标签页/缓存异常。
