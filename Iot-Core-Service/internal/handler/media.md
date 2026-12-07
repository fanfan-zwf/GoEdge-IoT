# 媒体管理接口文档（media.go）

> 对应实现：`internal/handler/media.go`（路由 / 校验 / 上传换票）、`internal/repo/rustfs/rustfs.go`（S3 预签名）、`internal/repo/mysql/media.go`（索引表 `t_media_object`）。
> 统一前缀：`/api/v1.0/config/media`。除特别标注外，所有 POST 接口使用 `Content-Type: application/json`，并携带登录令牌请求头 `F-User-accountToken: <access_token>`。
> 本文对应 2026-12-05 之后的版本：**查看路径用 `query`，获取文件用 `download`，上传用 `add`**；预览地址接口 `/url`、组态直读 `/raw` 与批量换票 `/hrefs` 均已删除，图片统一走 `download`。
> 第一次接入先看 **0.1（怎么拿文件路径）** → **0.2（怎么下载）** → **0.3（怎么上传）**，接口细节看第 2 章。

---

## 0. 快速索引

| # | 方法与路径 | 鉴权 | 一句话说明 |
| --- | --- | --- | --- |
| 1 | `POST /config/media/query` | Token + RBAC(`config:media:query`) | **查看路径**：查索引，分页列目录 / 平铺 |
| 2 | `POST /config/media/add` | Token + RBAC(`config:media:add`) | **上传**：换票 / 确认 / 索引同步 / 新建文件夹 |
| 3 | `GET /config/media/download?Path=` | 令牌头 + handler 显式校验(`config:media:url`) | **获取文件**：有权限 `302` 到存储，无权限 `403`，没有文件 `404` |
| 4 | `POST /config/media/del` | Token + RBAC(`config:media:del`) | 批量删除对象（存储 + 索引），目录按前缀递归 |

权限码与 RBAC 主题（`Iot-User-Service/deploy/iot-user-server.sql`）：

| 权限码 | RBAC 主题（topic_key） | 覆盖接口 |
| --- | --- | --- |
| `config:media:query` | `/config/media/query` | 查看路径 / 浏览 |
| `config:media:add` | `/config/media/add` | 换票、确认、同步、建目录（四个动作共用一条权限） |
| `config:media:url` | `/config/media/url` | **获取文件**（`/download` 沿用该读权限，见 2.3） |
| `config:media:del` | `/config/media/del` | 删除 |

> `config:media:url` 是历史权限码（名字里带 url），只用于授权判定；接口 `/config/media/url` 已下线，
> 代码里不再注册、前端也不再调用。获取文件走 `GET /config/media/download`，下载 handler 显式校验这个权限码。

### 0.1 怎么拿到文件路径（Path）

“文件路径”就是媒体库里对象的 **key**：`受管根/目录/文件名`。受管根由 `RUSTFS.prefix` 决定（配 `/` 时为空，key 就是 `净水站/xxx.zip`；配 `media` 时 key 是 `media/净水站/xxx.zip`）。

```text
RUSTFS.prefix = ""   →  key = 净水站/109780503_...zip      ← /del 用这个
                          relPath = 净水站/109780503_...zip   ← 展示 / 下载用这个也行

RUSTFS.prefix = "media/" →  key = media/净水站/109780503_...zip
                            relPath = 净水站/109780503_...zip
```

> 下面假设 `BASE=http://127.0.0.1:8104`、`TOKEN` 是登录拿到的访问令牌。

**方式 1：逐层浏览（媒体页就是这么做的）**

1）先列根目录（`prefix` 空、`recursive=false`），`isDir=true` 的行就是下一层目录，它的 `key` 就是下一步的 `prefix`：

```bash
curl -s -X POST "$BASE/api/v1.0/config/media/query" \
  -H "F-User-accountToken: $TOKEN" -H "Content-Type: application/json" \
  -d '{"prefix":"","recursive":false,"page":1,"pageSize":50}'
```

```json
{"Code":200,"Msg":"ok","Data":{
  "objects":[
    {"key":"净水站/","name":"净水站","prefix":"","isDir":true,"size":0},
    {"key":"README.md","name":"README.md","prefix":"","isDir":false,"size":1024}
  ],
  "total":2,"hasMore":false,"rootPrefix":"","maxUploadSize":104857600
}}
```

2）把目录行的 `key` 填进 `prefix`，继续往下：

```bash
curl -s -X POST "$BASE/api/v1.0/config/media/query" \
  -H "F-User-accountToken: $TOKEN" -H "Content-Type: application/json" \
  -d '{"prefix":"净水站/","recursive":false,"page":1,"pageSize":50}'
```

3）文件行的 `key` 就是下载要传的 `Path`：

```json
{"key":"净水站/109780503_Comm_Controller_LIB.zip","name":"109780503_Comm_Controller_LIB.zip","isDir":false,"size":38123456}
```

**方式 2：一次平铺（知道大概名字、脚本批处理）**

`recursive=true` 不分层级，把前缀下全部文件列出来：

```bash
curl -s -X POST "$BASE/api/v1.0/config/media/query" \
  -H "F-User-accountToken: $TOKEN" -H "Content-Type: application/json" \
  -d '{"prefix":"","recursive":true,"page":1,"pageSize":200}'
```

**方式 3：直接得到**

- 刚上传的文件：`POST /config/media/add` 换票响应里的 `key` 就是最终路径；
- 也可以手拼：`rootPrefix`（列表响应里）+ 目录 + 文件名。

拼出来的 Path 直接传给 `/download`，**不要**再拼 `/api/v1.0`、域名、存储地址或签名。

`key` 与 `relPath` 的区别：

| 字段 | 示例（`prefix=/`） | 示例（`prefix=media`） | 用在哪 |
| --- | --- | --- | --- |
| `key` | `净水站/a.zip` | `media/净水站/a.zip` | `/del` 必须用；`/download` 也可用 |
| `relPath` | `净水站/a.zip` | `净水站/a.zip` | `query` 的 `prefix`、`add` 的 `dir`、`download` 的 `Path` 都接受（后端自动补受管根） |

### 0.2 怎么下载（GET /config/media/download?Path=...）

一句话：把 0.1 拿到的 `Path` 放进 query，带着登录凭证请求；后端校验「登录 → 权限 → 文件存在」全过就 `302` 到存储，由浏览器/客户端去存储取字节。

**唯一参数**：

| 参数 | 必填 | 说明 |
| --- | --- | --- |
| `Path` | 是 | 0.1 拿到的文件 key（或 relPath），如 `净水站/109780503_...zip`；目录不行 |

**凭证只能走请求头**：`F-User-accountToken`。

> 本接口**不读 Cookie**。浏览器导航（`<a>` / iframe / `window.open`）带不了自定义头，
> 因此前端不使用导航下载，统一用 XHR（`responseType:"blob"`）带令牌头请求，
> 后端 `302` 由 XHR 自动跟随，字节拿到手再 `createObjectURL` 落盘或渲染。

**用 curl 验证 / 下载**：

```bash
# 只看结果：-I 只看响应头，-L 跟随 302
curl -sIL -H "F-User-accountToken: $TOKEN" \
  --get --data-urlencode "Path=净水站/109780503_...zip" \
  "$BASE/api/v1.0/config/media/download"
# HTTP/1.1 302 Found
# Location: http://<存储>/<bucket>/净水站/...zip?response-content-disposition=attachment...

# 真下载：跟随 302 并落盘（中文/空格路径用 --data-urlencode 自动编码）
curl -L -H "F-User-accountToken: $TOKEN" \
  --get --data-urlencode "Path=净水站/109780503_...zip" \
  -o "109780503_...zip" \
  "$BASE/api/v1.0/config/media/download"
```

**前端（统一个人用法：带令牌 XHR 拿 Blob）**：

```ts
// mediaApi.download：XHR 带 F-User-accountToken 发起，后端校验权限与存在性后 302，
// XHR 自动跟随后拿到 Blob。下载与预览（交给 <img>/<video>/<iframe>）都是这一条。
const blob = await mediaApi.download(key);
const url = URL.createObjectURL(blob);
// 另存为：URL.createObjectURL + <a download>；预览：关闭时 URL.revokeObjectURL(url)
```

**结果约定**：

- 成功只有 `302`，`Location` 是存储预签名地址（有效期 **2 小时**，`response-content-disposition=attachment`），本服务不中转文件流。
- 另存文件名由存储侧按 `Path` 末段生成（中文走 `filename*`），不需要也不能再传 `fileName`。
- 分享 `Location` 没有意义：2 小时后失效，且不代表调用者有权限。
- 不要在浏览器地址栏直接打开本接口（没有请求头 → `401`）；先按上面的 curl 验证，再排查前端。

**失败速查**：

| Code | 含义 | 先查什么 |
| --- | --- | --- |
| `401` | 缺少/无效令牌 | 请求头是否带上；前端是否用 XHR（导航带不了头，本接口也不读 Cookie） |
| `403` | 没有 `config:media:url` 权限 | 角色的“获取文件”权限是否勾选 |
| `417` | `Path` 为空 / 指向目录 | 传的是不是文件行的 key，末尾有没有多余的 `/` |
| `404` | 索引没有 / 桶里没有 | 媒体页点“同步存储”；确认对象没被外部删除 |
| `501` | 对象存储未启用 | `RUSTFS.enable` 与启动日志 |
| `520` | RBAC 引擎异常 | RBAC 服务/缓存是否可用（fail-closed） |

### 0.3 怎么上传（换票 → PUT → 确认）

```bash
# 1) 换票：拿预签名 PUT 地址 + 最终 key
curl -s -X POST "$BASE/api/v1.0/config/media/add" \
  -H "F-User-accountToken: $TOKEN" -H "Content-Type: application/json" \
  -d '{"fileName":"logo.png","dir":"icons","contentType":"image/png","size":20480}'

# 2) 浏览器/脚本直接 PUT 到返回的 url（不要带 F-User-accountToken）

# 3) 确认：把索引从 Pending 置为 Ready，列表才可见
curl -s -X POST "$BASE/api/v1.0/config/media/add" \
  -H "F-User-accountToken: $TOKEN" -H "Content-Type: application/json" \
  -d '{"action":"confirm","key":"media/icons/logo.png"}'
```

---

## 1. 通用约定

### 1.1 响应格式

业务接口统一返回信封，`HTTP 状态码 = Code`：

```json
{
  "Code": 200,
  "Msg": "ok",
  "Data": {},
  "Timestamp": "2026-11-30T17:30:00.123456789+08:00"
}
```

`/download` 失败走标准信封，成功时返回 `302`（`Location` 为存储预签名地址）。

### 1.2 鉴权与豁免

> 用户服务拆分后，令牌签发与 RBAC 判定都在 Iot-User-Service；Core 只转发校验。

- 登录令牌：请求头 `F-User-accountToken`（值可带 `Bearer ` 前缀）。令牌在用户服务 Redis 中绑定签发 IP，IP 变化会导致该账号全部令牌失效。
- RBAC：主题 = 请求路径去掉 `/api/v1.0`，动作维度已废弃（不影响判定）。无权限返回 `403 无权限访问该资源`。
- Core 侧无免登录路径：媒体接口全部要求令牌头。
  - 仅免自动 RBAC（仍需登录）：`/config/media/download`（用户服务 `rbacExemptPath` 豁免；下载在 handler 内调 `/internal/rbac/check` 显式校验 `config:media:url`）。
  - 登录 / 登出 / 刷新等路径已不在 Core，由 Iot-User-Service 提供。

### 1.3 对象 key、受管根与目录

- 受管根由 `RUSTFS.prefix` 决定：`""` / `"/"` 表示整桶受管；配置为 `media` 时，实际 key 形如 `media/icons/a.png`。
- key 安全规则（`rustfs.CheckKey`）：
  - 不以 `/` 开头，不含反斜杠，不允许 `//`；
  - 不允许 `.`、`..` 路径段，不允许控制字符；
  - 长度 ≤ 1024 字节；
  - 配了受管根时，key 必须位于该前缀之下，越界一律拒绝。
- 相对路径容错：`/query` 的 `prefix`、`/add` 的 `dir`、`/download` 的 `Path` 与 `/add confirm` 的 `key` 支持传相对路径（如 `icons/a.png`），后端会自动补受管根；**`/del` 不做归一**，必须传列表返回的完整 key。
- 目录是「占位对象」：key 以 `/` 结尾、0 字节、`Content-Type: application/x-directory`。S3 没有真目录，空文件夹靠它表达。
- 上传文件名会被清洗（去掉路径与危险字符、空格转 `_`、中文保留）；目录名走白名单（只允许文字、数字与 `. _ -`，不静默改名），目录层级最多 8 层。

### 1.4 索引与状态

桶是文件内容的事实源，MySQL 的 `t_media_object` 是列表索引：

| Status | 含义 |
| --- | --- |
| `0` Pending | 已签发上传地址，浏览器尚未确认（列表不可见） |
| `1` Ready | 对象确已在桶里（列表只返回这一种） |

- 换票成功 → 落一条 Pending；`confirm` 或 `sync` 后转 Ready。
- `sync` 的对齐规则：存储有、库里没有 → 新增；两边都有 → 刷新元数据；库里有、存储没有 → 删除（含失败的上传占位）；并为外部直写的对象自动补齐祖先目录链。
- 首次启动（索引表为空）后台自动全量同步一次；失败只记日志，可在媒体页点「同步存储」重试。

### 1.5 相关配置（`configs/config.yaml` → `RUSTFS`）

| 配置项 | 作用 | 默认 |
| --- | --- | --- |
| `enable` | 是否启用对象存储；关闭后媒体接口返回 `501` | `false` |
| `endpoint` | 后端访问的 S3 地址（host:port，不带协议） | 必填 |
| `publicEndpoint` | 浏览器可达的对外地址；调用 `presign` 客户端签 URL 用，留空沿用 `endpoint` | `""` |
| `accessKey` / `secretKey` | S3 凭证 | 必填 |
| `bucket` | 桶名 | 必填 |
| `prefix` | 受管根前缀，`/` 表示整桶 | `/` |
| `presignTTL` | 上传换票（预签名 PUT）有效期 | `15m` |
| `maxUploadSize` | 单文件上限（支持 `100MB` 这类写法） | 按配置 |
| `listMaxKeys` | 存储侧单页列桶上限 | `200` |

### 1.6 硬性限制

| 限制 | 值 | 位置 |
| --- | --- | --- |
| 单次删除 key 数 | 200 | `Media_Del_Max_Keys` |
| 查询单页上限 | 1000 | `rustfs.MaxListPage` |
| 全量同步扫描上限 | 10000 | `rustfs.ScanCap`，超出返回 `truncated: true` |
| 存储下载地址有效期 | **2 小时** | `Media_Download_Expire` |

---

## 2. 接口详情

### 2.1 POST /config/media/query — 查索引列一页

权限：`config:media:query`。

请求体：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `prefix` | string | 否 | 目录前缀，可传相对路径（自动补受管根） |
| `recursive` | bool | 否 | `true` 平铺前缀下全部对象；`false` 只取当前层（子目录 + 直接文件） |
| `page` | int | 否 | 页码，`<1` 按 1 处理 |
| `pageSize` | int | 否 | 每页条数，`<=0` 或 `>1000` 按 1000 处理 |
| `sortBy` | string | 否 | `name` / `prefix` / `size` / `contentType` / `lastModified`；空或未知值按 key 升序 |
| `sortOrder` | string | 否 | `asc` / `desc`（大小写不敏感），其他值按 `asc` |

行为说明：

- 只返回 `Status=1` 的记录；`recursive=false` 时按 `Dir=prefix` 同层匹配，`prefix` 非空会自动补结尾 `/`。
- 排序统一为「目录恒在最前」：目录之间固定按 key 升序（不跟 `sortOrder` 变），文件按 `sortBy` + `sortOrder`，最后以 `key ASC` 兜底。
- `total` 是同一条件的全量条数；`hasMore = (page-1)*pageSize + len(objects) < total`。
- `truncated` 恒为 `false`（为兼容旧前端保留）。

请求示例：

```bash
curl -s -X POST "$BASE/config/media/query" \
  -H "F-User-accountToken: $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"prefix":"icons/","recursive":false,"page":1,"pageSize":50,"sortBy":"name","sortOrder":"asc"}'
```

响应示例：

```json
{
  "Code": 200,
  "Msg": "ok",
  "Data": {
    "objects": [
      {
        "key": "media/icons/",
        "name": "icons",
        "prefix": "media/",
        "size": 0,
        "contentType": "application/x-directory",
        "lastModified": "2026-11-30T10:00:00+08:00",
        "isDir": true,
        "relPath": "icons/"
      },
      {
        "key": "media/icons/logo.png",
        "name": "logo.png",
        "prefix": "media/icons/",
        "size": 20480,
        "contentType": "image/png",
        "etag": "9b2cf5...",
        "lastModified": "2026-11-30T10:05:00+08:00",
        "isDir": false,
        "relPath": "icons/logo.png"
      }
    ],
    "total": 2,
    "hasMore": false,
    "truncated": false,
    "rootPrefix": "media/",
    "maxUploadSize": 104857600
  },
  "Timestamp": "2026-11-30T17:30:00.123+08:00"
}
```

对象字段：`key` 完整 key；`prefix` 所在目录（含受管根）；`etag` 可能缺省；`relPath` 去掉受管根后的相对路径；`rootPrefix` / `maxUploadSize` 供前端展示与前置校验。

**怎么从这里得到下载用的 Path**：

1. 目录行（`isDir=true`）的 `key` → 下一次 `query` 的 `prefix`，继续点进去；
2. 文件行（`isDir=false`）的 `key`（或 `relPath`）→ `/download` 的 `Path`；
3. 目录本身不能下载（`417`），必须取到里面文件行的 key。

---

### 2.2 POST /config/media/add — 媒体写入口

权限：`config:media:add`（四个动作共用）。请求体：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `action` | string | 空 / `ticket`（默认）、`confirm`、`sync`；大小写不敏感 |
| `fileName` | string | 原始文件名；`isDir=true` 时是文件夹名 |
| `dir` | string | 受管根下的子目录，可空 |
| `contentType` | string | 留空按扩展名推断 |
| `size` | int64 | 仅作前置校验，避免传完才被存储拒 |
| `isDir` | bool | `true` 新建文件夹（仅对默认 / `ticket` 动作生效） |
| `key` | string | `confirm` 时的对象 key，支持相对路径 |

#### 2.2.1 上传换票（`action` 为空或 `ticket`）

流程：校验文件名与大小 → `BuildKey` 拼 key → 同名唯一化 → 签发预签名 PUT 地址 → 落 Pending 索引。

- 同名文件（索引里的 Pending/Ready，或存储里未登记的外部对象）自动加 `(1)(2)…` 后缀，最多尝试 50 个，**绝不覆盖已有文件**。
- 换票成功不代表上传完成；PUT 完成后必须调 `confirm`。

请求示例：

```bash
curl -s -X POST "$BASE/config/media/add" \
  -H "F-User-accountToken: $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"fileName":"logo.png","dir":"icons","contentType":"image/png","size":20480}'
```

响应示例：

```json
{
  "Code": 200,
  "Msg": "ok",
  "Data": {
    "url": "http://192.168.31.41:9000/core/media/icons/logo.png?X-Amz-Algorithm=...",
    "method": "PUT",
    "key": "media/icons/logo.png",
    "contentType": "image/png",
    "expires": "2026-11-30T17:45:00+08:00"
  }
}
```

前端 PUT 注意：

- **不要**给预签名地址附加 `F-User-accountToken` 或任何自定义头，否则跨域预检失败 / 触发签名不匹配；预签名 URL 本身就是凭证。
- `Content-Type` 用响应里的 `contentType`（不参与签名，但会写进对象元数据，影响后续预览）。
- 建议用原生 XHR（可拿上传进度），不要复用业务 axios 实例。

#### 2.2.2 上传确认（`action=confirm`）

对存储发 HEAD 拿真实大小 / ETag / Content-Type，把索引从 Pending 置为 Ready；没有换票记录时直接补一条 Ready（兼容旧客户端直传）。

请求：

```bash
curl -s -X POST "$BASE/config/media/add" \
  -H "F-User-accountToken: $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"action":"confirm","key":"media/icons/logo.png"}'
```

响应：

```json
{"Code":200,"Msg":"ok","Data":{"key":"media/icons/logo.png","size":20480,"contentType":"image/png"}}
```

存储里没有对象 → `404 上传未完成或对象不存在：...`；存储不可用 → `501`。

#### 2.2.3 索引同步（`action=sync`）

全量扫描受管前缀，对齐索引（新增 / 更新 / 清理孤儿），用于「外部脚本直写桶」「confirm 失败残留」等不一致场景。

```bash
curl -s -X POST "$BASE/config/media/add" \
  -H "F-User-accountToken: $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"action":"sync"}'
```

响应：

```json
{"Code":200,"Msg":"ok","Data":{"scanned":120,"added":3,"updated":117,"removed":1,"truncated":false}}
```

`scanned` 是索引侧行数（含自动补齐的目录行）；触到 1 万条上限时 `truncated=true`。

#### 2.2.4 新建文件夹（`isDir=true`）

后端直接写 0 字节占位对象并落索引，不需要浏览器 PUT。文件夹名白名单：文字、数字与 `. _ -`，不能以 `.` 开头或结尾，不能为空，最长 100 字符；已存在返回 `400`。

```bash
curl -s -X POST "$BASE/config/media/add" \
  -H "F-User-accountToken: $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"fileName":"icons","dir":"","isDir":true}'
```

响应：

```json
{"Code":200,"Msg":"ok","Data":{"key":"media/icons/","isDir":true}}
```

> 注意：`action=confirm` / `action=sync` 会先按动作分派，此时 `isDir` 被忽略。

---

### 2.3 GET /config/media/download — 获取文件（302 到存储）

一句话：`Path` 填 2.1 拿到的文件 key，带登录凭证请求；通过「登录 → 权限 → 文件存在」后返回 `302`，由浏览器/客户端去存储取字节，本服务不中转文件流。需要 `config:media:url` 权限（获取文件属读权限，沿用旧权限主题，不新增权限条目）。

#### 2.3.1 前置：先拿到 Path

三种来源（详步见 0.1）：

1. `POST /config/media/query` 文件行（`isDir=false`）的 `key`（完整路径）；
2. 同一行的 `relPath`（去掉受管根，后端会自动补）；
3. `POST /config/media/add` 换票响应里的 `key`（刚上传的文件）。

Path 长这样：`净水站/109780503_Comm_Controller_LIB.zip`。**不要**拼 `/api/v1.0`、域名、存储地址、签名；**不要**传目录（以 `/` 结尾的行是目录，`417`）。

#### 2.3.2 参数（只有 Path）

| 参数 | 必填 | 说明 |
| --- | --- | --- |
| `Path` | 是 | 文件 key（或 relPath），支持相对路径（自动补受管根）；没有 `key` / `fileName` 等其它参数 |

#### 2.3.3 凭证：只认请求头

`F-User-accountToken`，没有第二种载体。

> 早期为了兼容浏览器导航下载，本接口曾在缺失请求头时回退读专用 Cookie
> `core_download_token`。该逻辑已删除：前端不用导航下载，统一走 XHR
> （`responseType:"blob"`）带令牌头请求，所以 Cookie 那条隐式通道没有存在必要。
> 现在带 Cookie 而不带头 → 直接 `401 缺少访问凭证`。

#### 2.3.4 服务端处理顺序（先权限，后文件）

1. 无令牌 / 令牌无效 → `401`。
2. 有令牌但无 `config:media:url` → `403 无权限访问该资源`；RBAC 引擎异常 → `520`（fail-closed）。
3. `Path` 为空 → `417 Path 不能为空`。
4. 索引 `t_media_object` 无此 key → `404`（外部直写的对象先在媒体页「同步存储」）。
5. key 是目录 → `417 目录不能下载`。
6. `rustfs.Stat` 桶里不存在 → `404`；存储未启用 → `501`。
7. 全部通过 → 用 `Media_Download_Expire`（2 小时）签预签名 GET（`attachment`）→ `302`，`Location` 指向存储；不返回 JSON、不中转字节。

#### 2.3.5 curl 验证 / 下载

```bash
# 只看结果：-I 只看响应头（不白耗流量），-L 跟随 302
curl -sIL -H "F-User-accountToken: $TOKEN" \
  --get --data-urlencode "Path=icons/logo.png" \
  "$BASE/api/v1.0/config/media/download"
# HTTP/1.1 302 Found
# Location: http://192.168.31.41:9000/core/media/icons/logo.png?response-content-disposition=attachment...

# 真下载：-L 跟随 302，-o 落盘（中文 / 空格路径必须用 --data-urlencode）
curl -L -H "F-User-accountToken: $TOKEN" \
  --get --data-urlencode "Path=净水站/109780503_Comm_Controller_LIB.zip" \
  -o "109780503_Comm_Controller_LIB.zip" \
  "$BASE/api/v1.0/config/media/download"
```

#### 2.3.6 前端：带令牌 XHR + Blob

下载与预览共用这一条：XHR 带 `F-User-accountToken` 发起，后端 `302` 由浏览器自动跟随，拿到字节后交给页面。

```ts
// axios / fetch 带 F-User-accountToken，浏览器自动跟随 302 拿字节
const res = await http.get("/config/media/download", {
  params: { Path: key },
  responseType: "blob"
});
const blob: Blob = res.data;

// 预览：object URL 交给 <img> / <video> / <iframe>，关闭时 revoke
previewUrl.value = URL.createObjectURL(blob);

// 下载：a.download 落盘（文件名前端指定；blob: 只是内存句柄）
const href = URL.createObjectURL(blob);
const a = document.createElement("a");
a.href = href;
a.download = name || key.split("/").pop() || "download";
a.rel = "noopener";
a.click();
setTimeout(() => URL.revokeObjectURL(href), 1000);
```

> CORS：XHR 跟随跨域 302 时会把 `F-User-accountToken` 一并带到存储侧，桶的 CORS 需放行页面来源的 `GET` 与 `F-User-accountToken` 请求头（`AllowedHeader: *` 最省事，与直传 PUT 同一份配置）。

#### 2.3.7 错误速查

| Code | 含义 | 先查什么 |
| --- | --- | --- |
| `401` | 缺少/无效令牌 | 请求头是否带上；前端是否用 XHR（导航带不了头，本接口也不读 Cookie） |
| `403` | 没有 `config:media:url` 权限 | 角色里“获取文件”是否勾选 |
| `417` | `Path` 为空 / 指向目录 | 传的是不是文件行 key，末尾有没有多余 `/` |
| `404` | 索引没有 / 桶里没有 | 媒体页「同步存储」；确认对象未被外部删除 |
| `501` | 对象存储未启用 | `RUSTFS.enable` 与启动日志 |
| `520` | RBAC 引擎异常 | RBAC 服务 / 缓存是否可用（fail-closed） |

---

### 2.4 POST /config/media/del — 批量删除

权限：`config:media:del`。请求体：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `keys` | string[] | 1 ~ 200 个完整 key（不自动补受管根） |

行为：

- `key` 以 `/` 结尾 → 视为目录：递归删除该前缀下全部对象（含占位对象本身），并清理索引中该前缀的全部记录；
- 普通 key → 删除单个对象 + 精确 key 的索引记录；
- 顺序固定为「先删存储、后删索引」；索引删除失败只记日志（下次 sync 会清理孤儿），不影响本次响应；
- 部分失败：成功项照常返回，失败项进 `failed`，整体仍为 `200`；
- 全部失败：返回 `520` + 第一条失败原因，`Data` 里仍有完整 `failed` 列表；
- 存储整体不可用（`ErrDisabled`）→ 立即中止，返回 `501`；
- 删除不可恢复，前端应做二次确认（目录删除要提示其中文件会一并删除）。

响应示例：

```json
{
  "Code": 200,
  "Msg": "ok",
  "Data": {
    "deleted": ["media/icons/logo.png", "media/icons/"],
    "removed": 13,
    "failed": [{"key":"media/other/a.png","error":"对象 key 必须位于受管前缀 media/ 之下"}]
  }
}
```

`removed` 是实际删除的存储对象数（目录递归时包含其中全部文件）。

---

## 3. 端到端流程

### 3.1 上传（浏览器直传）

```text
前端                               Core                                RustFS
 |  POST /config/media/add           |                                    |
 |  {fileName,dir,size,contentType}  |-- 校验 + 唯一化 + 落 Pending ------>|
 |<-- {url(PUT),key,contentType} ----|                                    |
 |  PUT url（不带任何鉴权头）------------------------------------------->|
 |<------------------------------- 200 --------------------------------|
 |  POST /config/media/add           |                                    |
 |  {action:"confirm",key}           |-- HEAD 对象 ---------------------->|
 |                                   |<-- size/etag/contentType ----------|
 |<-- 200（索引置 Ready）-------------|                                    |
 |  POST /config/media/query 刷新列表 |                                    |
```

关键点：

1. 换票只发地址、不写数据；PUT 失败不会出现在列表（Pending 不可见），下次 sync 自动清理。
2. `confirm` 必须在 PUT 成功之后调用；漏调时对象在桶里但列表看不到，点「同步存储」可补登记。
3. `size` 只是前置校验；真实大小以 confirm 时 HEAD 到的为准。

### 3.2 获取文件（令牌头 + 302 到存储）

```text
浏览器(已登录)                       Core                                RustFS
 |  GET /config/media/download       |                                    |
 |  ?Path + F-User-accountToken      |-- 鉴权中间件（只认请求头）-------->|
 |                                   |-- 显式 RBAC(config:media:url) ---->|
 |                                   |-- 查 t_media_object + Stat ------->|
 |<-- 302 Location: 存储预签名地址 ---|                                    |
 |  GET 预签名地址（attachment，XHR 自动跟随）------------------------>|
 |<------------------------ 200 + 文件字节 -----------------------------|
 |  Blob → object URL（预览）/ <a download>（另存为）                     |
```

没有权限在第二步直接 `403`，索引 / 存储不存在在第三步 `404`，不会走到存储。

### 3.3 组态图片引用

1. **存储层只存接口地址**：`svg_xml` 里的 `href` 就是
   `/api/v1.0/config/media/download?Path=<key>`（相对路径，不带域名、端口、令牌、blob UUID）。
   只有一个 query 参数，天然没有 `&`，不需要 `&amp;` 转义。
2. **渲染走全局 axios，不用 Cookie**：`<image href>` / `<img src>` 带不了自定义请求头，
   所以前端不靠浏览器原生请求，而是用 `api/config.ts` 里的 `http` 实例
   （`mediaApi.download`，`responseType: "blob"`）把字节拉回来，`URL.createObjectURL`
   转成 `blob:` URL 再塞给 `<image>`。请求头 `F-User-accountToken`、401 单飞刷新重放、
   302 跟到存储全部由拦截器负责，图片与普通接口共用同一套鉴权。
3. **CORS 是这条链路的硬前提**（`<image>` 原生请求不在意，XHR 必须在乎）：
   Core 的预检要放行 `F-User-accountToken`（`auth.go` 的 CORS 中间件已含），
   存储的 302 目标要返回 `Access-Control-Allow-Origin` 且预检回显该请求头
   （RustFS 默认回显 `Access-Control-Request-Headers`，已实测放行）。
   换存储实现时先验证这两处，否则图片会在控制台报 CORS 而不是 401/403。
4. **blob 与 key 的双向映射**：`media-url.ts` 维护 `key → blob URL`（同一张图只拉一次，
   画面 / 缩略图 / 预览共用缓存）与 `blob URL → key`（面板回显 `displayHrefOf`、
   入库 `storeMediaHrefs` 靠它把 `blob:http://…` 还原成相对 `/download?Path=`）。
   少了反向映射就会把 `blob:` 临时地址存进库。
5. **加载时机**：编辑器 `canvas.load()` / 导入图元、运行页 `binding-runner.mount()`、
   选图回填 `writeMediaHref()` 之后都调 `loadMediaImages()`；并发上限 6，单张失败
   保留原 `/download` 地址不拖垮整幅画面。blob URL 随页面存活，不做主动 revoke
   （同一张图可能被多个画面共用，提前释放会打裂别人的图）。
6. **跨主机部署才补 origin**：`media-url.ts` 的 `mediaOrigin()` 直接用 axios 的 `resolveBaseURL()`：
   同源（baseURL 是 `/api/v1.0`）保持相对路径，跟随页面协议与端口；
   前后端分端口 / 分主机时补 Core 的 origin，https 页面换 https，不产生混合内容，
   不会出现「页面 8114、图片也拼 8114」的错位。
7. 入库：`canvas.serialize()` 里由 `storeMediaHrefs` 把地址统一收成相对 `/download?Path=`，
   画布上的 blob URL 一并还原；手输外链、`data:` 原样保留，库里没有域名、端口、令牌。
   导出 SVG 文件另走 `absolutizeMediaHrefs`（先还原再补 origin）。
8. 历史兼容：`app:` 引用方式已整体删除（与 `/raw`、`/hrefs` 一并下线，不再处理、不再请求）；
   `/config/media/url`、`/config/media/raw`、`/config/media/hrefs` 都不参与组态链，前后端也没有任何调用。

> 组态与媒体页都不再使用下载 Cookie。前后端的 Cookie 通道（前端写入、
> 后端 `accountToken` 回退读取）已整体删除，令牌只走 `F-User-accountToken` 请求头。


### 3.4 外部直写桶后的索引对齐

脚本或其他服务绕过本服务直接写桶后：

1. 调 `POST /config/media/add {action:"sync"}` 全量对齐（会自动为文件补齐祖先目录链）；
2. 之后才能用 `/download` 获取文件（未登记索引的对象一律 `404`）。

---

## 4. 错误码与排障

| Code | 含义 | 典型场景 |
| --- | --- | --- |
| `200` | 成功 | — |
| `400` | 入参语义错误 | 新建目录已存在、参数缺失 |
| `401` | 未登录 / 令牌无效 | 缺少或过期的 `F-User-accountToken`（IP 变化会全量登出） |
| `403` | RBAC 拒绝 | 无 `config:media:*` 权限（含下载无 `config:media:url`） |
| `404` | 资源不存在 | `/download` 对象未登记索引或桶里已无对象；`confirm` 时存储无对象 |
| `417` | 请求格式 / 参数不合法 | JSON 解析失败、文件名空、超过大小上限、未知 action、`/download` 传目录 |
| `500` | 服务端错误 | MySQL 异常、存储初始化异常（`initErr`） |
| `501` | 对象存储未启用 | `RUSTFS.enable=false`，或未完成初始化 |
| `520` | 业务失败 | 删除时所有 key 都失败（Msg 为第一条原因） |
| `521` | Redis 不可用 | 鉴权中间件写入 / 读取会话失败（仅鉴权阶段） |

常见问题：

| 现象 | 原因与处理 |
| --- | --- |
| 获取文件返回「对象未登记到媒体索引」 | 对象在桶里但 `t_media_object` 没有记录（外部直写），先调用 `action=sync` |
| 上传成功但列表看不到 | 漏调 `confirm`；补调或点「同步存储」 |
| 浏览器 PUT 报网络错误 / 跨域被拒 | RustFS 未放开 CORS：设置 `RUSTFS_CORS_ALLOWED_ORIGINS`，或用 S3 API 给桶配 CORS（允许 GET/PUT/HEAD 与 `Content-Type`）；同时检查 `publicEndpoint` 是否为浏览器可达地址 |
| 下载返回 `403` | 当前账号没有 `config:media:url`；下载沿用读权限，去角色里补上即可 |
| 下载返回 `404` | 索引没有该 key（先 sync），或对象已被外部删除；`Stat` 也查不到时会直接 404 |
| 媒体页预览弹窗一闪就关 | 预览与下载同一条链路：`403`（无 `config:media:url`）或 `404`（未登记 / 桶里已删）都会直接关弹窗，按下载的排障处理即可 |
| 下载页报跨域 / 网络错误 | 302 前的 `/download` 请求带自定义头，Core 已全局放行；302 后浏览器直连 RustFS，桶 CORS 必须放行页面来源的 `GET`（`AllowedHeader` 填 `*` 最省事），同时确认 `publicEndpoint` 是浏览器可达地址 |
| 组态画面图片全挂 | 图片请求由全局 axios 发出（`mediaApi.download`，`responseType:"blob"`），先看 Network 里的 `/download` 是 `401` 还是 CORS：`401` 查令牌；CORS 报错查存储的 `Access-Control-Allow-Origin` 与预检是否回显 `f-user-accounttoken`。库里存的是相对地址，刷新画面即可 |
| `501 对象存储未启用` | 检查 `RUSTFS.enable`、`endpoint`、`bucket` 与启动日志中的 `initErr` |
| 删除返回 520 | 看 `Data.failed[].error`：多为 key 未带受管根、越界、或存储侧对象已不存在 |

---

## 5. 前端调用参考

### 5.1 业务接口（带令牌）

```ts
// ① 查看路径：列目录
const page = await http.post("/config/media/query", {
  prefix: "icons/", recursive: false, page: 1, pageSize: 50,
  sortBy: "name", sortOrder: "asc"
});

// ② 上传三步：换票 → PUT → 确认
const ticket = (await http.post("/config/media/add", { fileName: file.name, dir, size: file.size })).Data;
await putToPresignedUrl(ticket.url, file, ticket.contentType); // 原生 XHR，不带令牌头
await http.post("/config/media/add", { action: "confirm", key: ticket.key });

// ③ ④ 获取文件：下载与预览同一条，带令牌 XHR 拿 Blob
// （不用导航 / iframe：导航带不了 F-User-accountToken，后端也不读 Cookie）
const res = await http.get("/config/media/download", {
  params: { Path: key },
  responseType: "blob"
});
const blob: Blob = res.data;
previewUrl.value = URL.createObjectURL(blob);   // 预览：关闭时 revoke
// 另存为：createObjectURL + <a download>，文件名前端指定
```

### 5.2 直传注意事项

```ts
// 预签名 PUT 不能用业务 axios（会带 F-User-accountToken，导致预检失败）
const xhr = new XMLHttpRequest();
xhr.open("PUT", ticket.url);
xhr.setRequestHeader("Content-Type", ticket.contentType); // 仅此一个头
xhr.send(file);
```

### 5.3 组态图片（选图 / 运行时）

```ts
// 选图：media 弹窗只回传 key，写一张「获取文件」地址即可（见 3.3）
import { mediaHrefOf, loadMediaImages } from "@/views/scada/utils/media-url";
image.setAttribute("href", mediaHrefOf("净水站/模型/05s.gif"));
// → /api/v1.0/config/media/download?Path=%E5%87%80%E6%B0%B4%E7%AB%99%2F...

// 渲染：全局 axios 带令牌头拉回字节，转 blob URL 再给 <image>（不用 Cookie）
await loadMediaImages(svgRoot);
```

---

## 6. 安全说明

1. **最小暴露**：`/download` 要求对象已在索引中且存储里真实存在，桶里的未登记垃圾不会经由接口流出。
2. **权限边界**：key 必须落在 `RUSTFS.prefix` 下，`../`、绝对路径、反斜杠、控制字符一律拒绝；删除同样受此约束，不会误删桶内其他业务文件。
3. **获取文件链路**：请求必须带令牌请求头并具备 `config:media:url`（由用户服务判定），通过后才签发 2 小时有效的存储地址（`Media_Download_Expire`）；地址只出现在一次 302 的 `Location` 里，不回到前端 JS，泄露窗口固定且短暂。
4. **令牌安全**：业务接口只认 `F-User-accountToken` 头，不读任何 Cookie。不要把令牌拼进任何 URL。预签名地址本身就是凭证，不要放进日志 / 工单。
5. **删除不可恢复**：目录删除是前缀递归，前端必须二次确认并清楚展示影响范围。

---

## 7. 源码对照

| 内容 | 位置 |
| --- | --- |
| 请求 / 响应结构体、全部 handler | `internal/handler/media.go` |
| 路由注册与启动初始化 | `media_api_register` / `media_bootstrap` |
| 免鉴权 / 豁免 | `internal/handler/auth.go` → `Auth_Middleware`（无免登录路径；全部媒体接口都要令牌头） |
| 主题映射 / 豁免与显式判权 | 用户服务 `internal/handler/rbac.go`、`internal/handler/internal.go`；Core `internal/handler/userauth.go` → `userServiceRbacCheck` |
| 权限字典种子 | `Iot-User-Service/deploy/iot-user-server.sql`（`config:media:*`） |
| 预签名 / Stat / key 校验 | `internal/repo/rustfs/rustfs.go` |
| 索引表 CRUD 与全量同步 | `internal/repo/mysql/media.go` |
| 索引表 DDL | `deploy/iot-core-server.sql`（`t_media_object`） |
| 前端媒体页 / 组态图片解析 | `Iot-Core-Web/src/views/media/index.vue`、`src/views/scada/utils/media-url.ts` |
| 组态图片相对地址补 origin | 前端 `Iot-Core-Web/src/views/scada/utils/media-url.ts` → `resolveMediaHrefs`（跨主机时补 Core origin） |
