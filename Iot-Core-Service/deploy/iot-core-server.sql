-- ============================================================================
-- Iot-Core-Service 部署初始化脚本（建表）
-- ----------------------------------------------------------------------------
-- 职责：资源服务 —— 媒体管理（RustFS 对象存储）、组态管理与萤石云代理。
--       登录认证、登录用户、RBAC、操作日志已拆到 Iot-User-Service（独立库）；
--       Core 通过 /api/v1.0/internal/* 内部接口完成请求鉴权与操作日志上报，
--       自身只保留业务表。
--       程序启动时 schema.go 仅【只读比对】表结构，不建表、不加列、不改表；
--       缺表/缺列/类型/默认值任一不符即 panic。因此本脚本是运行的硬前提。
--
-- 用法：
--   mysql -u root -p < deploy/iot-core-server.sql
--   或在客户端里整文件执行。脚本对已存在的库/表幂等（IF NOT EXISTS）。
-- ============================================================================

CREATE DATABASE IF NOT EXISTS `iot-core-server`
  DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
USE `iot-core-server`;

SET NAMES utf8mb4;

-- ----------------------------------------------------------------------------
-- §A 建表（10 张，逐列对齐 internal/repo/mysql/schema.go 的 expectTableRules）
-- ----------------------------------------------------------------------------

-- 组态 v2 · 项目（画面顶层分组）
CREATE TABLE IF NOT EXISTS `project` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `project_code` varchar(64) NOT NULL COMMENT '项目编码，唯一；建立后不可改',
  `project_name` varchar(128) NOT NULL COMMENT '项目名称',
  `description` varchar(500) NOT NULL DEFAULT '' COMMENT '描述',
  `sort` int NOT NULL DEFAULT '0' COMMENT '排序，小在前',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  `deleted` tinyint NOT NULL DEFAULT '0' COMMENT '软删标记：0未删 1已删（当前实现为物理删除，列保留）',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_project_code` (`project_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='组态项目表（设计文档 v2 §6.3.1）';

-- 组态 v2 · 画面：SVG XML + 绑定 JSON 直接存库，运行与编辑的唯一真相都在这里。
-- 3D 是同一张表的新类型（scene_type=2d|3d|hybrid）：3D 主文档存 doc_json、svg_xml 写空串占位；
-- 2D 不双写 doc_json（接口层组装同构 doc），详细口径见 deploy/migrate_scada_3d.sql。
CREATE TABLE IF NOT EXISTS `scene` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `project_id` bigint unsigned NOT NULL COMMENT '所属项目（project.id）',
  `scene_code` varchar(64) NOT NULL COMMENT '画面编码，唯一；运行时按此访问',
  `scene_name` varchar(128) NOT NULL COMMENT '画面名称',
  `scene_type` varchar(16) NOT NULL DEFAULT '2d' COMMENT '画面类型：2d | 3d | hybrid',
  `stage_width` int NOT NULL DEFAULT '1920' COMMENT '画布宽 px',
  `stage_height` int NOT NULL DEFAULT '1080' COMMENT '画布高 px',
  `bg_color` varchar(16) NOT NULL DEFAULT '#ffffff' COMMENT '画布背景色',
  `svg_xml` mediumtext NOT NULL COMMENT '标准 SVG XML 文本（2D 唯一真相；3D 为空串）',
  `binding_json` mediumtext NOT NULL COMMENT '绑定配置 JSON 文本（BindingFile，2D/3D 共用）',
  `doc_json` mediumtext NULL COMMENT '3D 主文档 JSON（stage/models/nodes/cameras/lighting/hotspots）；2D 为空',
  `model_manifest` json DEFAULT NULL COMMENT '3D 模型清单 [{modelId,url,sizeBytes,triangles,nodeCount}]',
  `node_count` int NOT NULL DEFAULT '0' COMMENT '3D 节点数（列表页展示）',
  `binding_count` int NOT NULL DEFAULT '0' COMMENT '绑定条数（列表页展示）',
  `thumbnail_url` varchar(500) NOT NULL DEFAULT '' COMMENT '缩略图地址（可空）',
  `status` varchar(16) NOT NULL DEFAULT 'draft' COMMENT 'draft 草稿 / published 已发布 / offline 已下线',
  `version_no` int NOT NULL DEFAULT '1' COMMENT '当前版本号，从 1 递增；0=从未保存',
  `sort` int NOT NULL DEFAULT '0' COMMENT '列表排序',
  `created_by` varchar(64) NOT NULL DEFAULT '' COMMENT '创建人 access_key',
  `updated_by` varchar(64) NOT NULL DEFAULT '' COMMENT '最近修改人 access_key',
  `published_at` datetime DEFAULT NULL COMMENT '最近发布时间，NULL=从未发布',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  `deleted` tinyint NOT NULL DEFAULT '0' COMMENT '软删标记：0未删 1已删（当前实现为物理删除，列保留）',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_scene_code` (`scene_code`),
  KEY `idx_project` (`project_id`,`deleted`,`sort`),
  KEY `idx_project_type` (`project_id`,`scene_type`),
  KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='组态画面表（设计文档 v2 §6.3.2）';

-- 组态 v2 · 版本快照：每次保存写一条（含正文），回滚就是把旧正文复制回 scene 再记一条。
CREATE TABLE IF NOT EXISTS `scene_version` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `scene_id` bigint unsigned NOT NULL COMMENT '画面 id（scene.id）',
  `version_no` int NOT NULL COMMENT '版本号，画面内递增',
  `svg_xml` mediumtext NOT NULL COMMENT '该版本 SVG XML（3D 版本为空串）',
  `binding_json` mediumtext NOT NULL COMMENT '该版本绑定配置 JSON',
  `doc_json` mediumtext NULL COMMENT '3D 主文档快照；2D 为空',
  `snapshot_meta` json DEFAULT NULL COMMENT '摘要：画布参数/图元数/绑定数/点位数',
  `change_note` varchar(255) NOT NULL DEFAULT '' COMMENT '修改说明',
  `created_by` varchar(64) NOT NULL DEFAULT '' COMMENT '操作人 access_key',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '版本时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_scene_version` (`scene_id`,`version_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='组态画面版本表（设计文档 v2 §6.3.3）';

-- 采集服务实例：从 config.yaml 的 COLLECTORS 段迁入库，Core 动态增删改。
-- collector_key 是业务标识：画面 tag 的 `[采集器]` 前缀、Redis 令牌池 key 都用它；
-- access_key/secret_key 仅后端使用，列表与操作日志一律脱敏，绝不下发前端。
CREATE TABLE IF NOT EXISTS `t_collector` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `collector_key` varchar(64) NOT NULL COMMENT '实例业务标识，唯一（原 COLLECTORS[].id）',
  `name` varchar(128) NOT NULL DEFAULT '' COMMENT '显示名',
  `base_url` varchar(255) NOT NULL DEFAULT '' COMMENT '浏览器可达 HTTP 地址',
  `ws_url` varchar(255) NOT NULL DEFAULT '' COMMENT '浏览器可达 WS 地址，空则由 base_url 推导',
  `access_key` varchar(128) NOT NULL DEFAULT '' COMMENT 'HMAC AK，仅后端',
  `secret_key` varchar(255) NOT NULL DEFAULT '' COMMENT 'HMAC SK，仅后端、脱敏',
  `access_ttl` varchar(32) NOT NULL DEFAULT '15m0s' COMMENT '短令牌时长（time.Duration 字符串），上限 12h',
  `refresh_ttl` varchar(32) NOT NULL DEFAULT '168h0m0s' COMMENT '长令牌时长，须长于 access_ttl',
  `timeout` varchar(32) NOT NULL DEFAULT '10s' COMMENT '单次 HTTP 请求超时',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '启用标记：1启用 0停用',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '备注',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_collector_key` (`collector_key`),
  KEY `idx_collector_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='采集服务实例表：AK/SK 代持令牌接入，动态增删改取代 YAML COLLECTORS 段';

-- 媒体对象元数据（对象存储路径映射）：
-- 桶仍是文件内容的唯一事实源，但列表 / 目录树 / 排序 / 搜索全部走本表，不再逐次扫桶。
-- `Key` 存完整对象 key（含受管根前缀）；`Dir` 是所在目录前缀（根为空串，其余以 / 结尾），
-- 分层浏览（recursive=false）只需 WHERE Dir=?，目录记录与直接文件天然同层。
-- `Status`：1=已就绪 0=待上传（预签名已发、PUT 未确认），列表只返回已就绪；
-- 外部绕过后端直接写入桶的对象，通过 /config/media/add 的 action=sync 全量对齐。
CREATE TABLE IF NOT EXISTS `t_media_object` (
  `Id`           bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `Key`          varchar(768)    NOT NULL COMMENT '对象存储 key（含受管根前缀）',
  `Dir`          varchar(768)    NOT NULL DEFAULT '' COMMENT '所在目录前缀，根为空串，其余以 / 结尾',
  `Name`         varchar(255)    NOT NULL COMMENT '文件名或目录名（key 末段）',
  `Size`         bigint          NOT NULL DEFAULT '0' COMMENT '字节数，目录恒 0',
  `ContentType`  varchar(128)    NOT NULL DEFAULT '' COMMENT 'MIME，目录为 application/x-directory',
  `IsDir`        tinyint         NOT NULL DEFAULT '0' COMMENT '0 文件 1 目录（0 字节占位对象）',
  `Status`       tinyint         NOT NULL DEFAULT '1' COMMENT '1 已就绪 0 待上传（预签名已发、PUT 未确认）',
  `ETag`         varchar(64)     NOT NULL DEFAULT '' COMMENT '存储 ETag，确认或同步时回写',
  `LastModified` datetime        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '对象最后修改时间',
  `Create_Time`  datetime        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '入库时间',
  PRIMARY KEY (`Id`),
  UNIQUE KEY `uk_media_key` (`Key`(255)),
  KEY `idx_media_dir` (`Dir`(191),`IsDir`),
  KEY `idx_media_name` (`Name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='媒体对象元数据（对象存储路径映射），列表与目录树走本表不扫桶';

-- ----------------------------------------------------------------------------
-- §A2 组态 3D 派生索引（2 张，可从 scene.doc_json 全量重建；不存正文）
-- ----------------------------------------------------------------------------

-- 3D 节点索引：节点树、搜索、未绑定统计只需查本表，不解析 doc_json。
CREATE TABLE IF NOT EXISTS `scene_3d_node` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `scene_id` bigint unsigned NOT NULL COMMENT '画面 id（scene.id）',
  `node_id` varchar(64) NOT NULL COMMENT '与 glTF Object3D.name 一致',
  `model_id` varchar(64) NOT NULL DEFAULT '' COMMENT '所属模型标识',
  `title` varchar(128) NOT NULL DEFAULT '' COMMENT '展示名',
  `kind` varchar(16) NOT NULL DEFAULT 'mesh' COMMENT 'group|mesh|light|camera|sprite|points|line',
  `node_group` varchar(64) NOT NULL DEFAULT '' COMMENT '业务分组，如「泵组」',
  `visible` tinyint NOT NULL DEFAULT '1' COMMENT '默认可见性',
  `binding_count` int NOT NULL DEFAULT '0' COMMENT '该节点上的绑定条数',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_scene_node` (`scene_id`,`node_id`),
  KEY `idx_scene_model` (`scene_id`,`model_id`),
  KEY `idx_title` (`title`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='3D 节点索引（派生表，可从 doc_json 重建）';

-- 3D 模型引用：实体文件在对象存储，这里只存 URL 与交付指标。
CREATE TABLE IF NOT EXISTS `scene_3d_model` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `scene_id` bigint unsigned NOT NULL COMMENT '画面 id（scene.id）',
  `model_id` varchar(64) NOT NULL COMMENT '模型标识（画面内唯一）',
  `title` varchar(128) NOT NULL DEFAULT '' COMMENT '展示名',
  `file_url` varchar(1024) NOT NULL COMMENT '对象存储返回的 URL 或媒体库 key',
  `file_size` bigint NOT NULL DEFAULT '0' COMMENT '字节',
  `compressed` varchar(16) NOT NULL DEFAULT 'none' COMMENT 'none|draco|meshopt',
  `triangle_count` int NOT NULL DEFAULT '0' COMMENT '三角面数（交付质量指标）',
  `node_count` int NOT NULL DEFAULT '0' COMMENT '节点数',
  `material_count` int NOT NULL DEFAULT '0' COMMENT '材质数',
  `texture_count` int NOT NULL DEFAULT '0' COMMENT '贴图数',
  `bbox_json` json DEFAULT NULL COMMENT '包围盒 {min:[x,y,z],max:[x,y,z]}',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_scene_model` (`scene_id`,`model_id`),
  KEY `idx_scene` (`scene_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='3D 模型引用（实体文件在对象存储）';

-- ----------------------------------------------------------------------------
-- §A3 天地图组态（2 张）：与 project / scene 解耦，地图是独立资源
-- ----------------------------------------------------------------------------

-- 地图 / 项目表：一条记录就是一张可独立运行的地图。
-- tk 为空时回落 config.yaml 的 TIANDITU.tk；tk 只通过 map/token 下发前端。
CREATE TABLE IF NOT EXISTS `map_scene` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `map_code` varchar(64) NOT NULL COMMENT '地图编码，全局唯一，前端路由用；建立后不可改',
  `map_name` varchar(128) NOT NULL COMMENT '地图名称 / 项目名称',
  `project_name` varchar(128) NOT NULL DEFAULT '' COMMENT '所属项目（自由文本，列表筛选用）',
  `tk` varchar(128) NOT NULL DEFAULT '' COMMENT '单图天地图密钥，空则用 config.yaml 的 TIANDITU.tk',
  `projection` varchar(32) NOT NULL DEFAULT 'EPSG:900913' COMMENT 'EPSG:900913 | EPSG:4326',
  `min_zoom` tinyint NOT NULL DEFAULT '4' COMMENT 'MapOptions.minZoom',
  `max_zoom` tinyint NOT NULL DEFAULT '18' COMMENT 'MapOptions.maxZoom',
  `init_zoom` tinyint NOT NULL DEFAULT '12' COMMENT 'MapOptions.zoom',
  `center_lng` decimal(10,6) NOT NULL DEFAULT '118.796000' COMMENT 'MapOptions.center 经度',
  `center_lat` decimal(10,6) NOT NULL DEFAULT '32.058000' COMMENT 'MapOptions.center 纬度',
  `max_bounds_west` decimal(10,6) DEFAULT NULL COMMENT 'MapOptions.maxBounds 西边界，NULL=不限制',
  `max_bounds_south` decimal(10,6) DEFAULT NULL COMMENT 'MapOptions.maxBounds 南边界',
  `max_bounds_east` decimal(10,6) DEFAULT NULL COMMENT 'MapOptions.maxBounds 东边界',
  `max_bounds_north` decimal(10,6) DEFAULT NULL COMMENT 'MapOptions.maxBounds 北边界',
  `base_map_type` varchar(32) NOT NULL DEFAULT 'TMAP_NORMAL_MAP'
    COMMENT 'TMAP_NORMAL_MAP | TMAP_SATELLITE_MAP | TMAP_HYBRID_MAP | TMAP_TERRAIN_MAP',
  `map_style` varchar(32) NOT NULL DEFAULT '' COMMENT 'Map.setStyle：black | indigo | 空',
  `config_json` json DEFAULT NULL COMMENT '图层叠加、控件清单、地图事件、扩展参数',
  `thumbnail_url` varchar(1024) NOT NULL DEFAULT '' COMMENT '列表缩略图（一期留空）',
  `status` varchar(16) NOT NULL DEFAULT 'draft' COMMENT 'draft | published | offline',
  `overlay_count` int NOT NULL DEFAULT '0' COMMENT '冗余：覆盖物总数，列表展示',
  `published_at` datetime DEFAULT NULL COMMENT '最近发布时间，NULL=从未发布',
  `remark` varchar(500) NOT NULL DEFAULT '' COMMENT '备注',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  `deleted` tinyint NOT NULL DEFAULT '0' COMMENT '软删标记：0未删 1已删',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_map_code` (`map_code`),
  KEY `idx_project` (`project_name`),
  KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='天地图组态地图/项目表';

-- 覆盖物 + 绑定：一个覆盖物一行，绑定规则整段存 JSON。
-- bbox / tag_list / binding_count 是派生字段，由后端按 geom_json / bindings_json 重算。
CREATE TABLE IF NOT EXISTS `map_overlay` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `map_id` bigint unsigned NOT NULL COMMENT '所属地图（map_scene.id）',
  `overlay_key` varchar(64) NOT NULL COMMENT '覆盖物唯一键，前端注册表 key；发布后禁改',
  `overlay_type` varchar(24) NOT NULL COMMENT '天地图类名：Marker|Polyline|Polygon|Circle|Label|ImageOverlay',
  `overlay_name` varchar(128) NOT NULL DEFAULT '' COMMENT '业务名称，如「1#提升泵」',
  `group_name` varchar(64) NOT NULL DEFAULT '' COMMENT '业务分组，如「泵组」',
  `display_zoom` tinyint NOT NULL DEFAULT '0' COMMENT 'zoom>=此值才显示，0=任何级别都显示',
  `min_zoom` tinyint NOT NULL DEFAULT '0' COMMENT '最小可见缩放',
  `max_zoom` tinyint NOT NULL DEFAULT '22' COMMENT '最大可见缩放',
  `min_lng` decimal(10,6) NOT NULL DEFAULT '0.000000' COMMENT '包围盒西（派生）',
  `max_lng` decimal(10,6) NOT NULL DEFAULT '0.000000' COMMENT '包围盒东（派生）',
  `min_lat` decimal(10,6) NOT NULL DEFAULT '0.000000' COMMENT '包围盒南（派生）',
  `max_lat` decimal(10,6) NOT NULL DEFAULT '0.000000' COMMENT '包围盒北（派生）',
  `lng` decimal(10,6) DEFAULT NULL COMMENT '点类覆盖物经度（派生）',
  `lat` decimal(10,6) DEFAULT NULL COMMENT '点类覆盖物纬度（派生）',
  `geom_json` json NOT NULL COMMENT '点:[lng,lat] 线/面:[[lng,lat]...] 圆:{center,radius} 图片:{bounds}',
  `options_json` json DEFAULT NULL COMMENT '天地图原生 Options（严格同名）',
  `icon_json` json DEFAULT NULL COMMENT 'T.Icon 参数：iconUrl/iconSize/iconAnchor',
  `style_json` json DEFAULT NULL COMMENT '样式字典：initial + states，供绑定 quick 引用',
  `events_json` json DEFAULT NULL COMMENT '覆盖物事件：[{event,action,params}]',
  `info_window_json` json DEFAULT NULL COMMENT 'T.InfoWindow 参数：content/offset/options',
  `bindings_json` json DEFAULT NULL COMMENT '绑定规则数组，见设计文档第 6 章',
  `tag_list` varchar(2000) NOT NULL DEFAULT '' COMMENT '冗余：用到的 TAG，逗号分隔，用于反查',
  `binding_count` int NOT NULL DEFAULT '0' COMMENT '冗余：绑定条数',
  `sort_order` int NOT NULL DEFAULT '0' COMMENT '排序（与 zIndexOffset 互补）',
  `visible` tinyint NOT NULL DEFAULT '1' COMMENT '默认显隐：1显示 0隐藏',
  `remark` varchar(500) NOT NULL DEFAULT '' COMMENT '备注',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  `deleted` tinyint NOT NULL DEFAULT '0' COMMENT '软删标记：0未删 1已删',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_map_overlay` (`map_id`,`overlay_key`),
  KEY `idx_map_type` (`map_id`,`overlay_type`),
  KEY `idx_viewport` (`map_id`,`display_zoom`,`min_lat`),
  KEY `idx_group` (`map_id`,`group_name`),
  KEY `idx_tag_list` (`tag_list`(191))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='天地图覆盖物与绑定规则';

-- ----------------------------------------------------------------------------
-- §A4 萤石云视频接入（1 张）：只存账号凭证密文与 token 缓存
-- ----------------------------------------------------------------------------

-- 设备 / 通道不建台账：权威源在萤石侧，后端运行时拉取 + 进程内短 TTL 缓存，
-- 因此设计文档里可选的 ezviz_node_cache 不创建。
-- app_secret_enc 为 AES-256-GCM 密文，主密钥只来自 config.yaml 的 EZVIZ.secretKey。
CREATE TABLE IF NOT EXISTS `ezviz_account` (
  `id`                bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `account_name`      varchar(100)    NOT NULL COMMENT '账号备注名（现场识别用，允许重名）',
  `app_key`           varchar(128)    NOT NULL COMMENT '萤石应用 appKey（不敏感，可展示）',
  `app_secret_enc`    varchar(512)    NOT NULL COMMENT '加密存储的 appSecret（AES-256-GCM），禁止存明文',
  `platform_domain`   varchar(128)    NOT NULL DEFAULT 'https://open.ys7.com' COMMENT '开放平台域名',
  `enabled`           tinyint         NOT NULL DEFAULT '1' COMMENT '是否启用：1启用 0停用',
  `access_token`      varchar(256)    DEFAULT NULL COMMENT '缓存的 accessToken（仅后端使用）',
  `token_expire_time` bigint          DEFAULT NULL COMMENT 'token 过期时间戳（毫秒）',
  `token_obtain_time` bigint          DEFAULT NULL COMMENT 'token 换取时间戳（毫秒）',
  `last_error_code`   varchar(32)     NOT NULL DEFAULT '' COMMENT '最近一次萤石错误码',
  `last_error_msg`    varchar(500)    NOT NULL DEFAULT '' COMMENT '最近一次错误描述',
  `last_sync_time`    datetime        DEFAULT NULL COMMENT '最近一次成功拉取时间',
  `remark`            varchar(500)    NOT NULL DEFAULT '' COMMENT '备注',
  `created_at`        datetime        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at`        datetime        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_app_key` (`app_key`),
  KEY `idx_enabled` (`enabled`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='萤石云账号凭证表（凭证密文 + token 缓存）';

-- ----------------------------------------------------------------------------
-- §B 校验（可选）：执行后可手动确认建表是否到位
-- ----------------------------------------------------------------------------
-- SELECT COUNT(*) AS tables_ready FROM information_schema.TABLES
--   WHERE TABLE_SCHEMA='iot-core-server';   -- 期望 10
