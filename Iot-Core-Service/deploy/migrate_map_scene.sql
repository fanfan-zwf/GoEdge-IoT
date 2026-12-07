-- ============================================================================
-- 天地图组态平台 · 增量迁移（map_scene / map_overlay）
-- ----------------------------------------------------------------------------
-- 依据《天地图组态平台设计文档》第 2 章。两张表与组态画面（project / scene）
-- 完全解耦：地图是独立资源，覆盖物与它的绑定规则一起存 map_overlay。
--
-- 用法（老库升级）：
--   mysql -u root -p iot-core-server < deploy/migrate_map_scene.sql
-- 新库直接执行 deploy/iot-core-server.sql 即可，本文件内容已同步过去。
--
-- 注意：schema.go 只读比对表结构，列类型/默认值/非空任一不符即启动 panic，
--       因此本文件的列定义必须与 schema.go 的 expectTableRules 逐字对齐。
-- ============================================================================

USE `iot-core-server`;

SET NAMES utf8mb4;

-- ----------------------------------------------------------------------------
-- 地图 / 项目表：一条记录就是一张可独立运行的地图
-- ----------------------------------------------------------------------------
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

-- ----------------------------------------------------------------------------
-- 覆盖物 + 绑定表：一个覆盖物一行，绑定规则整段存 JSON
-- ----------------------------------------------------------------------------
-- bbox（min_lng/max_lng/min_lat/max_lat）与 tag_list / binding_count 是派生字段，
-- 由后端在保存时按 geom_json / bindings_json 重算，前端传了也会被覆盖：
-- 否则改了几何忘改 bbox，视口加载会漏元素。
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
-- 校验（可选）
-- ----------------------------------------------------------------------------
-- SELECT COLUMN_NAME, COLUMN_TYPE, COLUMN_DEFAULT FROM information_schema.COLUMNS
--   WHERE TABLE_SCHEMA='iot-core-server' AND TABLE_NAME IN ('map_scene','map_overlay')
--   ORDER BY TABLE_NAME, ORDINAL_POSITION;   -- DECIMAL 默认值应形如 0.000000
