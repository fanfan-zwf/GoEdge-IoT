# Web 组态画面设计规范：SVG + JSON 配对方案

> 文档版本：V1.1.0
> 适用范围：Web 端上位机组态（第一版）
> 方案定位：**SVG 作为画面骨架，JSON 作为业务绑定册，两者通过画面 ID + 元素唯一 ID 一一对应；MySQL 存元数据与文件内容，支持整画面跳转与弹窗。**

---

## 目录

1. 设计思路
2. 文件与存储结构
3. MySQL 表结构设计
4. SVG 端规范
5. JSON 模型规范
6. 画面跳转与弹窗动作
7. manifest 配对清单
8. 运行时加载与事件流程
9. 保存、版本与导入导出
10. 关键坑点与红线
11. 后续演进预留
12. 第一版落地清单

---

## 1. 设计思路

### 1.1 核心结论

- **SVG 文件**：只负责画面的矢量骨架（图形、路径、文字、组结构），利用原生 `viewBox` 实现不同分辨率下的等比缩放。
- **JSON 文件**：只负责业务描述——元素对应关系、点位绑定（读 / 写）、值变化时的样式映射、显隐规则、点击事件。
- **两级 ID 关联**：
  - **画面级**：`screenId`，一张画面对应一对 SVG + JSON，在 MySQL 中作为主关联键。
  - **元素级**：`uid`，对应 SVG 元素原生 `id`，把 JSON 规则挂到具体图形节点上。
- **两种交互动作**：
  - **整画面替换（`openScreen`）**：点击后卸载当前画面，整体加载目标画面。
  - **弹窗（`popupPanel`）**：在当前画面之上叠加浮层面板，底层画面保留，关闭后销毁面板。

一句话概括：

> **SVG 是脸蛋（长什么样），JSON 是灵魂（绑什么点、变什么样、点了干什么），MySQL 是台账（哪张画面、哪对文件、哪个版本）。**

### 1.2 为什么这么拆

| 关注点 | 放在 SVG | 放在 JSON | 放在 MySQL |
|---|---|---|---|
| 静态形状、路径、颜色底色 | ✅ | ❌ | ❌ |
| 图层结构、组嵌套 | ✅ | ❌ | ❌ |
| 点位绑定（读 / 写） | ❌ | ✅ | ❌ |
| 值 → 颜色 / 显隐 / 文本的映射规则 | ❌ | ✅ | ❌ |
| 点击 / 双击 / 右键事件与动作 | ❌ | ✅ | ❌ |
| 画面归属、版本、缩略图、状态 | ❌ | ❌ | ✅ |

边界原则：**静态长相留在 SVG，动态规则、绑定、事件全部进 JSON，台账与版本落 MySQL。**

### 1.3 与服务架构的对应

| 服务 | 职责 |
|---|---|
| `biz`（主服务） | 工程、画面、版本、权限管理；保存 / 读取画面元数据与 SVG/JSON 内容；校验配对一致性；提供画面与弹窗查询接口 |
| `collect`（采集服务） | 只管采集与推送实时点位值，不关心画面结构 |
| 前端 | 加载 SVG + JSON，建立映射，订阅点位，渲染刷新，分发事件（跳转 / 弹窗 / 写值） |
| MySQL | 存工程、画面、版本历史等结构化数据 |
| 对象存储（可选） | 当 SVG/JSON 内容过大时迁移到文件存储，MySQL 只存文件 Key；第一版可直接落库 |

---

## 2. 文件与存储结构

### 2.1 一张画面 = 一对文件

每个组态画面保存为一组配套内容（第一版直接入库；导出时落为文件）：

```
project-001/
├── screen-001/
│   ├── screen-001.svg        # 画面骨架（矢量图形）
│   ├── screen-001.json       # 业务绑定册（元素规则数组）
│   ├── manifest.json         # 配对清单（版本、哈希、ID 清单）
│   └── snapshot.png          # 缩略图快照（列表页预览用，可选）
```

### 2.2 存储演进建议

- **第一版（数据量小）**：SVG / JSON 内容直接存 MySQL 大字段，简单直接，无需额外存储组件。
- **后续（画面变大 / 数量变多）**：内容迁到对象存储，MySQL 改存 `svg_file_key` / `json_file_key`；表结构已预留这两个字段（见第 3 节）。
- **版本链**：每次保存生成一条版本记录，可回滚；回滚时必须成对恢复同一版本的 SVG + JSON。

### 2.3 配对一致性要求

> ⚠️ SVG 与 JSON 必须作为一个整体保存、一个整体发布。单独改其中一个会导致绑定断链。

- 保存动作原子化：两段内容都写入成功才算保存完成。
- `manifest.json` 记录两者哈希与 ID 清单，发布前做校验。
- 加载时自检：JSON 中每个标识都能在 SVG 中找到对应节点，找不到则告警并在画面上高亮缺失项。

---

## 3. MySQL 表结构设计

### 3.1 设计约定

- 数据库名建议：`biz_config`（组态配置库），字符集 `utf8mb4`，排序 `utf8mb4_general_ci`。
- 主键：内部自增 `id`；业务关联使用 `xxx_id` 字符串 ID（如 `SCREEN-001`），便于导出、对接与排查。
- 时间字段：`created_at` / `updated_at`，`DATETIME`。
- 第一版不做复杂权限表，`created_by` 记录操作人即可。

### 3.2 工程表 `biz_project`

一个工程下包含多张画面与多个弹窗面板。

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `id` | BIGINT UNSIGNED | ✅ | 自增主键 |
| `project_id` | VARCHAR(64) | ✅ | 工程业务 ID，唯一，如 `PROJ-001` |
| `name` | VARCHAR(128) | ✅ | 工程名称 |
| `description` | VARCHAR(500) | 否 | 备注说明 |
| `status` | TINYINT | ✅ | 状态：1 启用，0 停用 |
| `sort_no` | INT | 否 | 排序号 |
| `created_by` | VARCHAR(64) | 否 | 创建人 |
| `created_at` | DATETIME | ✅ | 创建时间 |
| `updated_at` | DATETIME | ✅ | 更新时间 |

DDL：

```sql
CREATE TABLE `biz_project` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '自增主键',
  `project_id` VARCHAR(64)    NOT NULL COMMENT '工程业务 ID',
  `name`       VARCHAR(128)   NOT NULL COMMENT '工程名称',
  `description` VARCHAR(500) DEFAULT NULL COMMENT '备注说明',
  `status`     TINYINT        NOT NULL DEFAULT 1 COMMENT '状态：1 启用，0 停用',
  `sort_no`    INT            NOT NULL DEFAULT 0 COMMENT '排序号',
  `created_by` VARCHAR(64)    DEFAULT NULL COMMENT '创建人',
  `created_at` DATETIME       NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` DATETIME       NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_project_id` (`project_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='组态工程表';
```

### 3.3 画面表 `biz_screen`（主画面 + 弹窗面板共用）

一张记录对应一对 SVG + JSON；`screen_type` 区分普通画面与弹窗面板。

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `id` | BIGINT UNSIGNED | ✅ | 自增主键 |
| `screen_id` | VARCHAR(64) | ✅ | 画面业务 ID，唯一，如 `SCREEN-001`；跳转 / 弹窗按此 ID 关联 |
| `project_id` | VARCHAR(64) | ✅ | 所属工程 ID，关联 `biz_project.project_id` |
| `screen_type` | VARCHAR(16) | ✅ | 类型：`screen` 主画面，`panel` 弹窗面板 |
| `name` | VARCHAR(128) | ✅ | 画面 / 面板名称 |
| `code` | VARCHAR(64) | 否 | 画面编码（便于程序引用） |
| `svg_content` | LONGTEXT | 否 | SVG 骨架内容（第一版直接入库） |
| `json_content` | LONGTEXT | 否 | JSON 绑定册内容（元素规则数组） |
| `svg_file_key` | VARCHAR(255) | 否 | SVG 对象存储 Key（后续迁移预留） |
| `json_file_key` | VARCHAR(255) | 否 | JSON 对象存储 Key（后续迁移预留） |
| `snapshot_url` | VARCHAR(255) | 否 | 缩略图快照地址 |
| `panel_width` | INT | 否 | 弹窗面板宽度（仅 `screen_type=panel` 有效） |
| `panel_height` | INT | 否 | 弹窗面板高度（仅 `screen_type=panel` 有效） |
| `panel_modal` | TINYINT | 否 | 弹窗是否模态：1 模态，0 非模态（仅面板有效） |
| `version` | VARCHAR(32) | ✅ | 当前版本号，如 `v1.0.0` |
| `status` | TINYINT | ✅ | 状态：1 发布，0 草稿，-1 停用 |
| `sort_no` | INT | 否 | 同工程内排序号 |
| `remark` | VARCHAR(500) | 否 | 备注 |
| `created_by` | VARCHAR(64) | 否 | 创建人 |
| `created_at` | DATETIME | ✅ | 创建时间 |
| `updated_at` | DATETIME | ✅ | 更新时间 |

DDL：

```sql
CREATE TABLE `biz_screen` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '自增主键',
  `screen_id`     VARCHAR(64)    NOT NULL COMMENT '画面业务 ID，跳转/弹窗关联键',
  `project_id`    VARCHAR(64)    NOT NULL COMMENT '所属工程 ID',
  `screen_type`  VARCHAR(16)    NOT NULL DEFAULT 'screen' COMMENT 'screen 主画面 / panel 弹窗面板',
  `name`          VARCHAR(128)   NOT NULL COMMENT '画面/面板名称',
  `code`          VARCHAR(64)    DEFAULT NULL COMMENT '画面编码',
  `svg_content`   LONGTEXT       COMMENT 'SVG 骨架内容',
  `json_content` LONGTEXT       COMMENT 'JSON 绑定册内容',
  `svg_file_key`  VARCHAR(255)   DEFAULT NULL COMMENT 'SVG 对象存储 Key（预留）',
  `json_file_key` VARCHAR(255)   DEFAULT NULL COMMENT 'JSON 对象存储 Key（预留）',
  `snapshot_url`  VARCHAR(255)   DEFAULT NULL COMMENT '缩略图快照地址',
  `panel_width`   INT            DEFAULT NULL COMMENT '弹窗宽度（面板）',
  `panel_height`  INT            DEFAULT NULL COMMENT '弹窗高度（面板）',
  `panel_modal`   TINYINT        DEFAULT 1 COMMENT '是否模态：1 模态，0 非模态',
  `version`       VARCHAR(32)    NOT NULL DEFAULT 'v1.0.0' COMMENT '当前版本号',
  `status`        TINYINT        NOT NULL DEFAULT 0 COMMENT '1 发布 / 0 草稿 / -1 停用',
  `sort_no`       INT            NOT NULL DEFAULT 0 COMMENT '排序号',
  `remark`        VARCHAR(500)   DEFAULT NULL COMMENT '备注',
  `created_by`    VARCHAR(64)    DEFAULT NULL COMMENT '创建人',
  `created_at`    DATETIME       NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at`    DATETIME       NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_screen_id` (`screen_id`),
  KEY `idx_project_type` (`project_id`, `screen_type`),
  KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='组态画面/弹窗表';
```

> 说明：`json_content` 若希望数据库侧做格式校验，可改为 `JSON` 类型；第一版用 `LONGTEXT` 兼容性更好。

### 3.4 画面版本历史表 `biz_screen_version`

每次保存留一版历史，支持回滚；历史中的 SVG / JSON 成套保存。

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | BIGINT UNSIGNED | 自增主键 |
| `screen_id` | VARCHAR(64) | 所属画面 ID |
| `version` | VARCHAR(32) | 版本号 |
| `svg_content` | LONGTEXT | 该版本 SVG 内容 |
| `json_content` | LONGTEXT | 该版本 JSON 内容 |
| `snapshot_url` | VARCHAR(255) | 该版本缩略图 |
| `remark` | VARCHAR(500) | 版本备注 |
| `created_by` | VARCHAR(64) | 保存人 |
| `created_at` | DATETIME | 保存时间 |

DDL：

```sql
CREATE TABLE `biz_screen_version` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '自增主键',
  `screen_id`     VARCHAR(64)    NOT NULL COMMENT '所属画面 ID',
  `version`       VARCHAR(32)    NOT NULL COMMENT '版本号',
  `svg_content`   LONGTEXT       COMMENT '该版本 SVG 内容',
  `json_content`  LONGTEXT       COMMENT '该版本 JSON 内容',
  `snapshot_url`  VARCHAR(255)   DEFAULT NULL COMMENT '版本缩略图',
  `remark`        VARCHAR(500)   DEFAULT NULL COMMENT '版本备注',
  `created_by`    VARCHAR(64)    DEFAULT NULL COMMENT '保存人',
  `created_at`    DATETIME       NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '保存时间',
  PRIMARY KEY (`id`),
  KEY `idx_screen_version` (`screen_id`, `version`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='画面版本历史表';
```

### 3.5 点位字典表 `biz_tag`（可选，已废弃）

> **v3 实现已删除该表与全局字典**：点位名称/单位/类型/读写性随画面 `binding.points`
> 清单保存，编辑器通过选点器直连采集器回填元信息，运行期按 tag 的 `[采集器]` 前缀路由。
> 以下 DDL 仅作历史设计留存。

统一管理测点档案，便于绑定下拉选择与点位校验。

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | BIGINT UNSIGNED | 自增主键 |
| `tag_code` | VARCHAR(64) | 点位编码，唯一，如 `collect.valve.status` |
| `name` | VARCHAR(128) | 点位名称 |
| `unit` | VARCHAR(32) | 单位（MPa、℃、% 等） |
| `data_type` | VARCHAR(16) | 数据类型：`bool` / `int` / `float` / `string` |
| `access_mode` | VARCHAR(8) | 读写属性：`r` 只读，`rw` 可读写 |
| `description` | VARCHAR(500) | 备注 |

DDL：

```sql
CREATE TABLE `biz_tag` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '自增主键',
  `tag_code`    VARCHAR(64)    NOT NULL COMMENT '点位编码',
  `name`        VARCHAR(128)   NOT NULL COMMENT '点位名称',
  `unit`        VARCHAR(32)    DEFAULT NULL COMMENT '单位',
  `data_type`  VARCHAR(16)    DEFAULT 'float' COMMENT 'bool/int/float/string',
  `access_mode` VARCHAR(8)    DEFAULT 'r' COMMENT 'r 只读 / rw 可读写',
  `description` VARCHAR(500)   DEFAULT NULL COMMENT '备注',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_tag_code` (`tag_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='点位字典表';
```

### 3.6 表关系与查询建议

- 关系：`biz_project 1 — N biz_screen 1 — N biz_screen_version`；`biz_screen` 通过 `screen_id` 被 JSON 事件中的 `screenId` / `panelId` 引用。
- 常用查询：
  - 按工程拉画面列表：`WHERE project_id = ? AND screen_type = 'screen' AND status = 1 ORDER BY sort_no`
  - 按 ID 取画面内容：`WHERE screen_id = ?`
  - 拉版本历史：`WHERE screen_id = ? ORDER BY created_at DESC`
- 跳转 / 弹窗时，前端只拿 `screen_id` / `panel_id`，由后端接口返回对应的 SVG + JSON 内容。

---

## 4. SVG 端规范

### 4.1 画布基础

```svg
<svg xmlns="http://www.w3.org/2000/svg"
     viewBox="0 0 1920 1080"
     width="100%" height="100%">
  <!-- 图元组 -->
</svg>
```

- `viewBox` 写死设计基准尺寸（如 1920×1080），所有图形坐标都基于这套逻辑坐标系，不随屏幕分辨率变化。
- 缩放适配由 `viewBox` 自动完成（contain / cover 可由外层容器控制）。

### 4.2 标识约定（关联 JSON 的桥梁）

**推荐方式：每个业务图元包一个 `<g>` 组，在组上打原生 `id`。**

```svg
<g id="valve-001" data-uid="valve-001">
  <path d="M100,100 L140,100 L120,130 Z" fill="#9ca3af"/>
  <text x="120" y="150" text-anchor="middle">1#阀</text>
</g>
```

规则：

1. **`id` 是原生属性**，在单张画面内唯一；命名规范：`类型-序号`（如 `valve-001`、`lamp-002`、`pipe-003`）。
2. 业务绑定挂在**顶层组 `<g>`** 上，不要绑到组内细碎的底层 `path`；内部路径只负责视觉。
3. 可附加 `data-uid` 属性做冗余标识，便于脚本排查与后续迁移。
4. 组内子元素（路径、文字）不需要单独打业务 ID；文本若需要被值刷新，由 JSON 规则定位到组内文字节点。
5. **跨画面不要求 `uid` 全局唯一**；跨画面引用一律走 `screenId` / `panelId`。

### 4.3 兜底：没有原生 ID 时用选择器

如果某个 SVG 节点天然没有 ID（例如外部导入的图形），JSON 中可用 CSS 选择器定位：

```json
{
  "selector": "#panel-main > path:nth-child(2)"
}
```

- 优先使用 `id` 选择器（`#xxx`）；选择器仅作为兜底。
- 选择器一旦随 SVG 结构改动容易失效，因此编辑器导出时应尽量为业务图元补齐原生 `id`。

### 4.4 SVG 安全约束

- 加载 SVG 到页面前，清洗危险节点与属性（`<script>`、`onclick` 等内联事件、`foreignObject` 中的脚本）。
- 事件统一由前端运行时通过 JSON 规则挂载，**不要在 SVG 源码里写死内联事件回调**。

---

## 5. JSON 模型规范

### 5.1 顶层结构

JSON 是一个**数组**，数组中每个对象对应 SVG 中的一个业务图元：

```json
[
  { "元素 1 规则" },
  { "元素 2 规则" },
  { "元素 3 规则" }
]
```

### 5.2 元素对象字段总览

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `uid` | string | ✅ | 元素唯一标识，与 SVG 元素 `id` 对应（首选关联键） |
| `selector` | string | 否 | 兜底 CSS 选择器；`uid` 找不到节点时使用 |
| `name` | string | 否 | 图元业务名称（备注 / 弹窗展示用） |
| `group` | string | 否 | 所属分组（如“管路A”“反应釜”） |
| `binding` | object | 否 | 点位绑定：读（订阅）/ 写（下发） |
| `styleMapping` | object | 否 | 值变化时的样式映射（填充、描边、透明度等） |
| `textMapping` | object | 否 | 值变化时的文本内容映射 |
| `visibility` | object | 否 | 显隐规则 |
| `events` | object | 否 | 交互事件：点击 / 双击 / 右键及对应动作 |
| `zIndex` | number | 否 | 层级顺序（与 SVG 渲染顺序对应） |
| `meta` | object | 否 | 扩展字段，预留自定义参数 |

### 5.3 关联标识字段

```json
{
  "uid": "valve-001",
  "selector": "#valve-001",
  "name": "主进水阀",
  "group": "管路A"
}
```

- `uid`：与 SVG 中 `<g id="valve-001">` 对应。
- `selector`：与 `uid` 保持一致即可；仅在无原生 ID 时写选择器。

### 5.4 点位绑定 `binding`（读 / 写）

```json
"binding": {
  "read": {
    "tag": "collect.valve.status",
    "enabled": true
  },
  "write": {
    "tag": "collect.valve.cmd",
    "enabled": true
  }
}
```

| 子字段 | 说明 |
|---|---|
| `read.tag` | 订阅点位（读）：实时值由采集服务推送，驱动样式 / 文本 / 显隐刷新 |
| `read.enabled` | 是否启用订阅 |
| `write.tag` | 下发点位（写）：点击动作向该点位写值 |
| `write.enabled` | 是否允许写 |

说明：

- 一个图元可以同时绑定多个读点位（状态、压力、温度等），可扩展为数组形式；第一版先用单点位，够用再加。
- 读点位的值进入映射引擎，按 `styleMapping` / `textMapping` / `visibility` 规则计算目标表现。

### 5.5 样式映射 `styleMapping`

值变化时，按条件修改 SVG 节点的样式属性（`fill`、`stroke`、`stroke-width`、`opacity` 等）：

```json
"styleMapping": {
  "fill": [
    { "when": "value == 1",  "set": "#22c55e" },
    { "when": "value == 0",  "set": "#ef4444" },
    { "when": "default",    "set": "#9ca3af" }
  ],
  "opacity": [
    { "when": "value == null", "set": "0.4" },
    { "when": "default",       "set": "1" }
  ]
}
```

规则条目说明：

| 字段 | 说明 |
|---|---|
| `when` | 条件表达式；`default` 表示兜底分支 |
| `set` | 命中后写入的目标属性值（颜色、透明度等） |

条件表达式第一版支持简单比较：`==`、`!=`、`>`、`<`、`>=`、`<=`、`null`；复杂逻辑后续再扩展。

### 5.6 文本映射 `textMapping`

把点位值格式化为文本，刷新到图元内部的文字节点：

```json
"textMapping": {
  "tag": "collect.valve.pressure",
  "format": "{value:.2f} MPa",
  "target": "text"
}
```

| 字段 | 说明 |
|---|---|
| `tag` | 取数点位；不填则沿用 `binding.read.tag` |
| `format` | 格式化模板，`{value}` 占位 |
| `target` | 组内文字节点定位（`text` 表示组内第一个 `<text>`） |

### 5.7 显隐规则 `visibility`

```json
"visibility": {
  "tag": "collect.switch.enable",
  "showWhen": "value == 1",
  "hiddenDisplay": "hidden"
}
```

| 字段 | 说明 |
|---|---|
| `tag` | 判断用的点位；不填沿用读点位 |
| `showWhen` | 命中条件时显示 |
| `hiddenDisplay` | 隐藏方式：`hidden`（`display:none`）或 `collapse`（`opacity:0` 占位） |

不配置 `visibility` 时，图元恒显示。

### 5.8 交互事件 `events`

事件挂在顶层组上，由事件代理统一捕获（见第 8 节）。动作类型与字段详见第 6 节。

### 5.9 完整示例

```json
[
  {
    "uid": "valve-001",
    "selector": "#valve-001",
    "name": "主进水阀",
    "group": "管路A",
    "binding": {
      "read":  { "tag": "collect.valve.status",  "enabled": true },
      "write": { "tag": "collect.valve.cmd",     "enabled": true }
    },
    "styleMapping": {
      "fill": [
        { "when": "value == 1", "set": "#22c55e" },
        { "when": "value == 0", "set": "#ef4444" },
        { "when": "default",    "set": "#9ca3af" }
      ]
    },
    "textMapping": {
      "tag": "collect.valve.pressure",
      "format": "{value:.2f} MPa"
    },
    "visibility": {
      "tag": "collect.switch.enable",
      "showWhen": "value == 1",
      "hiddenDisplay": "hidden"
    },
    "events": {
      "click": {
        "type": "popupPanel",
        "payload": { "panelId": "panel-valve-detail" }
      }
    },
    "zIndex": 10,
    "meta": {}
  },
  {
    "uid": "btn-goto-reactor",
    "name": "进入反应釜画面",
    "group": "导航",
    "events": {
      "click": {
        "type": "openScreen",
        "payload": { "screenId": "screen-reactor" }
      }
    }
  },
  {
    "uid": "lamp-002",
    "name": "运行指示灯",
    "group": "反应釜",
    "binding": {
      "read": { "tag": "collect.reactor.run", "enabled": true }
    },
    "styleMapping": {
      "fill": [
        { "when": "value == 1", "set": "#facc15" },
        { "when": "default",    "set": "#374151" }
      ]
    },
    "events": {}
  }
]
```

对应 SVG 片段：

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1920 1080">
  <g id="valve-001" data-uid="valve-001">
    <path d="M100,100 L140,100 L120,130 Z" fill="#9ca3af"/>
    <text x="120" y="150" text-anchor="middle">1#阀</text>
  </g>
  <g id="btn-goto-reactor" data-uid="btn-goto-reactor">
    <rect x="1600" y="40" width="180" height="48" rx="6" fill="#2563eb"/>
    <text x="1690" y="70" text-anchor="middle" fill="#fff">反应釜</text>
  </g>
  <g id="lamp-002" data-uid="lamp-002">
    <circle cx="300" cy="120" r="18" fill="#374151"/>
  </g>
</svg>
```

---

## 6. 画面跳转与弹窗动作

### 6.1 动作类型总览

| `type` | 动作 | 是否卸载底层画面 | `payload` 关键字段 |
|---|---|---|---|
| `writeTag` | 向点位写值（读写中的“写”） | 否 | `tag`、`value` |
| `openScreen` | **整画面替换**：加载目标画面，替换当前画面 | 是（当前画面卸载） | `screenId`、`params`（可选） |
| `popupPanel` | **弹窗**：在当前画面之上叠加面板浮层 | 否（底层保留） | `panelId`、`mode`、`width`、`height`、`params`（可选） |
| `confirmWrite` | 二次确认后再写值 | 否 | `tag`、`value`、`message` |
| `closePanel` | 关闭当前弹窗面板 | — | 无 |

### 6.2 整画面替换 `openScreen`

**语义**：点击按钮后，当前容器内的画面整体卸载，加载 `screenId` 对应的新画面。底层画面的点位订阅、事件监听、DOM 全部销毁，避免新旧画面同时订阅造成数据串扰。

JSON 配置：

```json
"events": {
  "click": {
    "type": "openScreen",
    "payload": {
      "screenId": "screen-reactor",
      "params": { "from": "screen-main" }
    }
  }
}
```

| 字段 | 说明 |
|---|---|
| `screenId` | 目标画面 ID，对应 `biz_screen.screen_id`（`screen_type=screen`） |
| `params` | 传给目标画面的启动参数（可选，如来源画面、筛选条件） |

执行流程：

1. 事件代理捕获点击，取出 `openScreen` 动作。
2. 校验 `screenId` 是否存在、状态是否为发布。
3. **卸载当前画面**：退订所有读点位 → 解绑事件监听 → 清空画布 DOM → 释放规则映射表。
4. 请求后端按 `screenId` 拉取目标画面的 SVG + JSON。
5. 挂载新画面：嵌入 SVG → 建映射表 → 自检 → 订阅点位 → 挂载事件。
6. 记录当前画面栈（便于后续做“返回上一张”）。

> 注意：`openScreen` 替换的是主画布容器；不要用浏览器整页刷新，全部在前端容器内完成切换。

### 6.3 弹窗 `popupPanel`

**语义**：在当前画面之上弹出一个浮层面板（面板本身也是一对 SVG + JSON，存为 `screen_type=panel`）。底层画面保持运行，面板独立订阅自己的点位；关闭面板时只销毁面板，不影响底层画面。

JSON 配置：

```json
"events": {
  "click": {
    "type": "popupPanel",
    "payload": {
      "panelId": "panel-valve-detail",
      "mode": "modal",
      "width": 480,
      "height": 320
    }
  }
}
```

| 字段 | 说明 |
|---|---|
| `panelId` | 弹窗面板 ID，对应 `biz_screen.screen_id`（`screen_type=panel`） |
| `mode` | `modal` 模态（遮罩拦截底层点击）/ `modeless` 非模态（可同时操作底层） |
| `width` | 面板宽度；不传则取表中 `panel_width` |
| `height` | 面板高度；不传则取表中 `panel_height` |
| `params` | 传给面板的参数（可选，如当前阀门 ID、测点上下文） |

面板内部关闭动作：

```json
"events": {
  "click": { "type": "closePanel" }
}
```

执行流程：

1. 捕获点击，取出 `popupPanel` 动作。
2. 校验 `panelId` 存在且为面板类型。
3. 创建浮层容器（遮罩层 + 面板层），按 `mode` 决定是否拦截底层事件。
4. 拉取面板 SVG + JSON，在面板层内挂载，独立建立映射表与点位订阅。
5. 面板内事件（写值、跳转、关闭）在面板上下文内执行。
6. 关闭面板：退订面板点位 → 解绑面板事件 → 销毁浮层容器；底层画面不受影响。

### 6.4 弹窗与整画面替换的区别

| 对比项 | `openScreen` 整画面替换 | `popupPanel` 弹窗 |
|---|---|---|
| 底层画面 | 卸载销毁 | 保留继续运行 |
| 点位订阅 | 当前画面全部退订 | 仅面板新增订阅，底层订阅保留 |
| 容器 | 替换主画布内容 | 叠加浮层 |
| 典型场景 | 导航到另一个车间 / 工段画面 | 查看阀门详情、参数设置、报警确认 |
| 数据表类型 | `screen_type=screen` | `screen_type=panel` |

### 6.5 动作执行上下文

运行时提供统一上下文 `Runtime`，供事件与规则使用：

- 当前点位最新值表（区分底层画面 / 面板各自的订阅）
- 写值接口（下发指令）
- 画面跳转接口（`openScreen`）
- 面板弹窗 / 关闭接口（`popupPanel` / `closePanel`）
- 画面栈与参数传递
- 日志与错误上报

---

## 7. manifest 配对清单（可选但推荐）

```json
{
  "screenId": "screen-001",
  "version": "v1.0.0",
  "updatedAt": "2026-11-22T16:00:00+08:00",
  "files": {
    "svg":  { "name": "screen-001.svg",  "hash": "sha256:xxxx" },
    "json": { "name": "screen-001.json", "hash": "sha256:yyyy" }
  },
  "uidList": ["valve-001", "btn-goto-reactor", "lamp-002"]
}
```

作用：

- 发布前校验 SVG 与 JSON 是否同版本、未被单独篡改。
- 校验 `uidList` 与 SVG 中实际 `id` 集合是否一致。

---

## 8. 运行时加载与事件流程

### 8.1 主画面加载时序

1. 前端向 `biz` 请求画面元数据，按 `screenId` 拿到 SVG / JSON 内容（或资源地址）。
2. 并行解析 SVG 文本与 JSON 数组。
3. 将 SVG 嵌入主画布容器（清洗后插入 DOM），设置 `viewBox` 适配容器。
4. 遍历 JSON 数组，建立映射表：`uid → 规则对象`。
5. 自检：按 `uid`（或 `selector`）在 SVG DOM 中查找节点；找不到则记录告警。
6. 建立点位订阅：按 `binding.read.tag` 订阅采集服务推送。
7. 挂载事件代理：在 SVG 根节点统一监听点击 / 双击 / 右键。

### 8.2 值推送与刷新

1. 采集服务推送点位值 → 前端找到对应图元规则。
2. 依次计算：显隐规则 → 样式映射 → 文本映射。
3. 通过适配器修改对应 SVG 节点属性（`fill` / `stroke` / `opacity` / `display` / 文本内容）。
4. 计算结果缓存，避免相同值重复刷 DOM。

### 8.3 事件代理（推荐）

不要给每个节点单独绑事件，在 SVG 根节点做统一代理：

```js
rootSvg.addEventListener('click', (e) => {
  const node = e.target.closest('[id]');
  if (!node) return;
  const rule = ruleMap.get(node.id);
  if (!rule?.events?.click) return;
  runtime.runAction(rule.events.click);
});
```

- 利用 SVG DOM 原生事件冒泡拾取。
- 向上冒泡找到带业务 `id` 的顶层组，再查规则表执行动作。
- `runtime.runAction` 内部分发：写值 / 跳转 / 弹窗 / 确认。

### 8.4 多画面与面板的隔离要求

- 每张画面（含面板）维护独立的规则映射表与点位订阅集合。
- 切换画面 / 关闭面板时，必须把对应订阅与事件监听全部回收，防止内存泄漏与串值。
- 面板浮层的事件捕获在面板容器内完成，避免冒泡触发底层画面按钮。

---

## 9. 保存、版本与导入导出

### 9.1 保存策略（第一版）

- **全量保存**：编辑器每次保存提交完整 JSON + 对应 SVG，后端写入 `biz_screen` 并在 `biz_screen_version` 留一版历史。
- **自动保存**：可隔一段时间提交一次草稿快照（后续再加）。
- 保存时前端生成一张缩略图（静态 SVG 或 PNG）随版本一并存储。

### 9.2 版本与回滚

- 每次保存保留历史版本（SVG + JSON + manifest 成套）。
- 回滚 = 恢复指定版本的整套内容，禁止跨版本混搭。
- 回滚后更新 `biz_screen` 当前内容与 `version`，并写入一条回滚记录。

### 9.3 导入导出

- **导出包**：`model.json` + `screen.svg` + `manifest.json` + 缩略图，打包下载用于备份 / 迁移。
- **导入包**：后端解析包内 JSON 与 SVG，校验 `uid` 对齐后落库生成新版本。
- **外部 SVG 导入**：作为素材导入，经转换器补齐 `id` 并生成配套 JSON；不要把未经处理的裸 SVG 直接当成正式画面数据源。

---

## 10. 关键坑点与红线

### 10.1 必须守住的红线

1. **JSON 中不存死屏幕像素**：所有坐标 / 尺寸以 SVG `viewBox` 逻辑坐标系为准。
2. **业务规则不写进 SVG 源码**：事件、绑定、映射全部由 JSON 驱动，SVG 只留静态视觉。
3. **绑定挂在顶层组上**：不要绑到组内底层路径，避免拾取与刷新混乱。
4. **成对保存、成对发布**：禁止只更新 SVG 或只更新 JSON。
5. **标识清晰分层**：画面引用走 `screenId` / `panelId`（对应 MySQL），元素引用走 `uid`（对应 SVG `id`），不要混用。
6. **订阅必须回收**：切画面、关面板时退订点位、解绑事件，避免串值与泄漏。

### 10.2 常见风险与对策

| 风险 | 表现 | 对策 |
|---|---|---|
| ID 断链 | JSON 有规则，SVG 找不到节点 | 加载自检 + manifest 校验，缺失项高亮告警 |
| 跳转目标不存在 | `screenId` / `panelId` 查不到记录 | 后端校验存在性与发布状态，前端兜底提示 |
| 新旧画面串值 | 切换后旧画面点位仍在推送 | 卸载画面时全额退订，按画面隔离订阅集合 |
| 面板误触底层 | 弹窗时点到下面的按钮 | 模态面板加遮罩拦截；面板事件在浮层容器内捕获 |
| 僵尸节点 | SVG 残留已删除图元 | 保存时做双向差集检查，清理无用组 |
| 外部工具改坏 SVG | 导入后 `id` 丢失、结构错乱 | 导入走转换器，归一化补齐 `id` 后再入库 |
| 恶意脚本注入 | SVG 内嵌脚本 / 内联事件 | 插入 DOM 前清洗危险节点与属性 |
| 变换层级混乱 | 组嵌套后位置 / 拾取偏移 | 业务绑定固定在顶层组；复杂变换后续再引入矩阵栈 |
| 重复刷新 | 值未变化也反复改 DOM | 缓存上一次计算结果，相同值跳过刷新 |

---

## 11. 后续演进预留

第一版以 SVG 为主落地，模型结构预留扩展空间：

- **多读点位**：`binding.read` 可扩展为数组，支持一个图元绑定多个测点。
- **表达式增强**：条件表达式从简单比较扩展到函数、四则运算、跨点位引用。
- **自定义脚本**：事件钩子可挂脚本片段（沙箱执行），与渲染方式解耦。
- **画面栈与返回**：`openScreen` 维护历史栈，支持“返回上一张画面”。
- **面板缓存**：高频面板可做缓存复用，关闭时隐藏而非销毁。
- **渲染后端可插拔**：若后续需要绕开 SVG（纯 DOM / Canvas），JSON 中的绑定、事件、映射规则可原样复用，仅替换渲染适配器。
- **图元库沉淀**：阀门、指示灯、管道、仪表盘等做成可复用图元模板，编辑器拖拽生成时自动产出配套 SVG 组与 JSON 规则。

---

## 12. 第一版落地清单

- [ ] 建库建表：`biz_project` / `biz_screen` / `biz_screen_version`（可选 `biz_tag`）
- [ ] 定义 JSON 字段规范（本文第 5 节）并落地 Schema 校验
- [ ] 编辑器导出成对内容：SVG + JSON + `manifest.json`，入库到 `biz_screen`
- [ ] 实现主画面加载流程：嵌入 SVG → 建映射表 → 自检 → 订阅点位
- [ ] 实现样式 / 文本 / 显隐三类映射刷新
- [ ] 实现事件代理与 `writeTag` / `openScreen` / `popupPanel` / `closePanel` 动作
- [ ] 实现整画面替换：卸载回收 → 拉取目标画面 → 重新挂载
- [ ] 实现弹窗浮层：独立订阅与隔离，关闭时销毁面板
- [ ] 实现版本保存与回滚（成套恢复）
- [ ] 实现缩略图快照与列表预览
- [ ] 加上 SVG 清洗与配对一致性校验

> （注：部分内容由豆包 AI 生成）