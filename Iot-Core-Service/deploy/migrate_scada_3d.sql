-- ============================================================================
-- 组态 3D：scene 表扩展 + 3D 节点/模型索引表
-- ----------------------------------------------------------------------------
-- 口径（见《组态平台3D可视化设计文档（three.js）》第 1 章与第 10 章）：
--   · 3D 不是新系统，是 scene 表的新类型：scene_type = 2d | 3d | hybrid；
--   · 2D 仍以 svg_xml 为唯一真相，不双写 doc_json（避免两份正文不一致）；
--   · 3D 主文档存 doc_json（stage/models/nodes/cameras/lighting/hotspots），
--     svg_xml 写空串占位，版本表同样加 doc_json；
--   · 模型文件不进库，只存 URL 与统计；scene_3d_node / scene_3d_model 是
--     可从 doc_json 重建的派生索引，供节点树、搜索、未绑定统计使用；
--   · 设计文档里的 scene_binding 汇总表在本项目已废弃（绑定只存 binding_json），
--     这里不建，按 TAG 反查后续用 JSON 查询或独立索引表实现。
--
-- 用法：
--   mysqldump -u root -p iot-core-server scene scene_version > backup_before_3d.sql
--   mysql -u root -p < deploy/migrate_scada_3d.sql
--
-- 幂等：加列走 information_schema 判断、建表 IF NOT EXISTS，可重复执行。
-- ============================================================================

USE `iot-core-server`;
SET NAMES utf8mb4;

-- ----------------------------------------------------------------------------
-- §1 幂等加列
-- ----------------------------------------------------------------------------
DROP PROCEDURE IF EXISTS `sp_scada3d_add_col`;
DELIMITER $$
CREATE PROCEDURE `sp_scada3d_add_col`(IN tbl VARCHAR(64), IN col VARCHAR(64), IN ddl TEXT)
BEGIN
  IF NOT EXISTS (SELECT 1 FROM information_schema.COLUMNS
                 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = tbl AND COLUMN_NAME = col) THEN
    SET @s = CONCAT('ALTER TABLE `', tbl, '` ADD COLUMN ', ddl);
    PREPARE stmt FROM @s;
    EXECUTE stmt;
    DEALLOCATE PREPARE stmt;
  END IF;
END$$
DELIMITER ;

CALL `sp_scada3d_add_col`('scene', 'scene_type',
  "`scene_type` varchar(16) NOT NULL DEFAULT '2d' COMMENT '画面类型：2d | 3d | hybrid' AFTER `scene_name`");
CALL `sp_scada3d_add_col`('scene', 'doc_json',
  "`doc_json` mediumtext NULL COMMENT '3D 主文档 JSON（stage/models/nodes/cameras/lighting/hotspots）；2D 为空' AFTER `svg_xml`");
CALL `sp_scada3d_add_col`('scene', 'model_manifest',
  "`model_manifest` json DEFAULT NULL COMMENT '3D 模型清单 [{modelId,url,sizeBytes,triangles,nodeCount}]' AFTER `doc_json`");
CALL `sp_scada3d_add_col`('scene', 'node_count',
  "`node_count` int NOT NULL DEFAULT 0 COMMENT '3D 节点数（列表页展示）' AFTER `model_manifest`");
CALL `sp_scada3d_add_col`('scene', 'binding_count',
  "`binding_count` int NOT NULL DEFAULT 0 COMMENT '绑定条数（列表页展示）' AFTER `node_count`");

-- 版本快照同样要能装 3D 主文档；2D 版本的 doc_json 为空，回滚仍读 svg_xml
CALL `sp_scada3d_add_col`('scene_version', 'doc_json',
  "`doc_json` mediumtext NULL COMMENT '3D 主文档快照；2D 为空' AFTER `svg_xml`");

DROP PROCEDURE IF EXISTS `sp_scada3d_add_col`;

-- ----------------------------------------------------------------------------
-- §2 索引（information_schema 判断，避免重复建）
-- ----------------------------------------------------------------------------
SET @has_idx := (SELECT COUNT(1) FROM information_schema.STATISTICS
                 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'scene' AND INDEX_NAME = 'idx_project_type');
SET @s := IF(@has_idx = 0,
             'ALTER TABLE `scene` ADD INDEX `idx_project_type` (`project_id`,`scene_type`)',
             'DO 0');
PREPARE stmt FROM @s;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- ----------------------------------------------------------------------------
-- §3 3D 节点索引（派生表，可从 doc_json.nodes 全量重建）
-- ----------------------------------------------------------------------------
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

-- ----------------------------------------------------------------------------
-- §4 3D 模型引用（文件在对象存储，这里只存 URL 与交付指标）
-- ----------------------------------------------------------------------------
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
