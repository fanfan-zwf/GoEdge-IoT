-- ============================================================================
-- 组态平台 v1 → v2 一次性迁移（画面载体从 RustFS 对象改为 MySQL 内的 SVG XML）
-- ----------------------------------------------------------------------------
-- 背景：v1 的 t_project / t_screen / t_screen_version / t_tag 四张表里，
--       画面内容（SVG / 绑定 JSON / 编辑器工程 / 缩略图）都存在 RustFS，MySQL 只存对象 key；
--       v2 按《组态平台设计文档 v2.0》第 6 章改为四张表：
--         project / scene / scene_version / scene_binding，
--       svg_xml 与 binding_json 直接落库（MEDIUMTEXT），运行时不再依赖对象存储。
--       点位字典（point_dict）已在 v3 废弃：点位元信息随画面 binding_json 的 points 清单走。
--       绑定汇总表 scene_binding 已在 v4 删除：本脚本为历史升级路径保留建表语句，
--       新环境直接执行 iot-core-server.sql；老库升级到最新请继续跑 v3→v4 迁移。
--
-- 迁移口径（已与需求方确认）：
--   · 只搬"名称 / 编码 / 尺寸"，旧画面内容整体丢弃，需要在编辑器里重画；
--     因此 scene.version_no 置 0（=从未保存内容），status 置 draft；
--   · t_project.project_key → project.project_code，t_screen.screen_key → scene.scene_code；
--   · t_tag 不再迁移（点位字典已废弃，绑定时直接从采集器选点）；
--   · scene_binding 是派生表，迁移后为空，保存一次画面即自动重建；
--   · 旧四表在末尾 DROP，执行前请先备份（尤其是 RustFS 里的历史对象）。
--
-- 用法（务必用 mysql 客户端整文件执行，脚本内含 DELIMITER 块）：
--   mysqldump -u root -p iot-core-server > backup_before_scada_v2.sql
--   mysql -u root -p < deploy/migrate_scada_v2.sql
--
-- 幂等：建表 IF NOT EXISTS、数据搬运用 ON DUPLICATE KEY UPDATE、权限按 perm_code 去重，
--       可重复执行；旧表已删除时数据迁移块自动跳过（按 information_schema 判断）。
-- ============================================================================

USE `iot-core-server`;
SET NAMES utf8mb4;

-- ----------------------------------------------------------------------------
-- §1 建表（与 deploy/iot-core-server.sql §A 的组态五表逐列一致）
-- ----------------------------------------------------------------------------

-- 项目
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

-- 画面
CREATE TABLE IF NOT EXISTS `scene` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `project_id` bigint unsigned NOT NULL COMMENT '所属项目（project.id）',
  `scene_code` varchar(64) NOT NULL COMMENT '画面编码，唯一；运行时按此访问',
  `scene_name` varchar(128) NOT NULL COMMENT '画面名称',
  `stage_width` int NOT NULL DEFAULT '1920' COMMENT '画布宽 px',
  `stage_height` int NOT NULL DEFAULT '1080' COMMENT '画布高 px',
  `bg_color` varchar(16) NOT NULL DEFAULT '#ffffff' COMMENT '画布背景色',
  `svg_xml` mediumtext NOT NULL COMMENT '标准 SVG XML 文本（画面唯一真相）',
  `binding_json` mediumtext NOT NULL COMMENT '绑定配置 JSON 文本（BindingFile）',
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
  KEY `idx_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='组态画面表（设计文档 v2 §6.3.2）';

-- 画面版本
CREATE TABLE IF NOT EXISTS `scene_version` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `scene_id` bigint unsigned NOT NULL COMMENT '画面 id（scene.id）',
  `version_no` int NOT NULL COMMENT '版本号，画面内递增',
  `svg_xml` mediumtext NOT NULL COMMENT '该版本 SVG XML',
  `binding_json` mediumtext NOT NULL COMMENT '该版本绑定配置 JSON',
  `snapshot_meta` json DEFAULT NULL COMMENT '摘要：画布参数/图元数/绑定数/点位数',
  `change_note` varchar(255) NOT NULL DEFAULT '' COMMENT '修改说明',
  `created_by` varchar(64) NOT NULL DEFAULT '' COMMENT '操作人 access_key',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '版本时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_scene_version` (`scene_id`,`version_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='组态画面版本表（设计文档 v2 §6.3.3）';

-- 已绑定点位汇总
CREATE TABLE IF NOT EXISTS `scene_binding` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `scene_id` bigint unsigned NOT NULL COMMENT '画面 id（scene.id）',
  `point_id` varchar(512) NOT NULL COMMENT '绑定点位 TAG（冗余，便于反查）',
  `element_id` varchar(64) NOT NULL COMMENT 'SVG 图元 id（elem_xxx）',
  `element_title` varchar(128) NOT NULL DEFAULT '' COMMENT '图元标题/展示名（从 SVG data-title 提取）',
  `prop_name` varchar(64) NOT NULL COMMENT '绑定的属性名（SVG 属性名原样，如 stroke-width、text）',
  `prop_type` varchar(16) NOT NULL DEFAULT '' COMMENT '目标值类型 number/boolean/string/color/enum-svg',
  `rule_summary` varchar(500) NOT NULL DEFAULT '' COMMENT '条件规则摘要',
  `condition_count` int NOT NULL DEFAULT '0' COMMENT '条件条数',
  `default_value` varchar(255) NOT NULL DEFAULT '' COMMENT '兜底默认值',
  `calc_expr` varchar(255) NOT NULL DEFAULT '' COMMENT '前置计算公式',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  KEY `idx_scene` (`scene_id`),
  KEY `idx_point` (`point_id`),
  KEY `idx_scene_point` (`scene_id`,`point_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='组态画面点位绑定汇总表（设计文档 v2 §6.4.2）';

-- ----------------------------------------------------------------------------
-- §2 搬数据（旧表不存在时各块自动跳过，可重复执行）
--    只搬名称/编码/尺寸/点位；旧画面内容丢弃，scene.version_no=0 表示"从未保存内容"。
-- ----------------------------------------------------------------------------
DROP PROCEDURE IF EXISTS `scada_v2_migrate`;
DELIMITER $$
CREATE PROCEDURE `scada_v2_migrate`()
BEGIN
  -- 2.1 项目：project_key → project_code
  IF EXISTS (SELECT 1 FROM information_schema.TABLES
             WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 't_project') THEN
    INSERT INTO `project` (`project_code`, `project_name`, `description`, `sort`, `created_at`, `updated_at`)
    SELECT p.`project_key`, p.`name`, p.`description`, p.`sort_no`, p.`create_time`, p.`update_time`
    FROM `t_project` p
    ON DUPLICATE KEY UPDATE
      `project_name` = VALUES(`project_name`),
      `description`   = VALUES(`description`),
      `sort`          = VALUES(`sort`);
  END IF;

  -- 2.2 画面：screen_key → scene_code；panel 的浮层尺寸折成画布尺寸；
  --     生成一张空白画布（只含背景矩形），绑定为空，等编辑器重画。
  IF EXISTS (SELECT 1 FROM information_schema.TABLES
             WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 't_screen') THEN
    INSERT INTO `scene` (
      `project_id`, `scene_code`, `scene_name`,
      `stage_width`, `stage_height`, `bg_color`,
      `svg_xml`, `binding_json`, `thumbnail_url`,
      `status`, `version_no`, `sort`, `created_by`, `created_at`, `updated_at`
    )
    SELECT
      pr.`id`,
      s.`screen_key`,
      s.`name`,
      IF(s.`panel_width` > 0, s.`panel_width`, 1920),
      IF(s.`panel_height` > 0, s.`panel_height`, 1080),
      '#ffffff',
      CONCAT('<svg xmlns="http://www.w3.org/2000/svg" width="',
             IF(s.`panel_width` > 0, s.`panel_width`, 1920), '" height="',
             IF(s.`panel_height` > 0, s.`panel_height`, 1080), '" viewBox="0 0 ',
             IF(s.`panel_width` > 0, s.`panel_width`, 1920), ' ',
             IF(s.`panel_height` > 0, s.`panel_height`, 1080), '"><rect id="elem_bg" x="0" y="0" width="',
             IF(s.`panel_width` > 0, s.`panel_width`, 1920), '" height="',
             IF(s.`panel_height` > 0, s.`panel_height`, 1080), '" fill="#ffffff"/></svg>'),
      CONCAT('{"version":"1.0","sceneCode":"', s.`screen_key`, '","points":[],"bindings":[]}'),
      '',
      'draft', 0, s.`sort_no`, s.`created_by`, s.`create_time`, s.`update_time`
    FROM `t_screen` s
    JOIN `project` pr ON pr.`project_code` = s.`project_key`
    ON DUPLICATE KEY UPDATE
      `project_id` = VALUES(`project_id`),
      `scene_name` = VALUES(`scene_name`);
  END IF;

  END IF;
END$$
DELIMITER ;

CALL `scada_v2_migrate`();
DROP PROCEDURE `scada_v2_migrate`;

-- ----------------------------------------------------------------------------
-- §3 权限字典换血：删旧组态主题（含已授出的行），按 perm_code 插入 v2 的 29 条
-- ----------------------------------------------------------------------------
DELETE rp FROM `t_role_permission` rp
JOIN `t_permission` p ON p.`id` = rp.`perm_id`
WHERE p.`topic_key` LIKE '/config/scada/%';

DELETE FROM `t_permission` WHERE `topic_key` LIKE '/config/scada/%';

INSERT INTO `t_permission` (`perm_code`,`topic_key`,`match_sort`,`effect`,`remark`,`status`) VALUES
  ('scada:project:list'        ,'/config/scada/project/list'   ,0,1,'查询项目列表'            ,1),
  ('scada:project:save'        ,'/config/scada/project/save'   ,0,1,'新增/修改项目'            ,1),
  ('scada:project:del'         ,'/config/scada/project/del'    ,0,1,'删除项目'                ,1),
  ('scada:scene:list'          ,'/config/scada/scene/list'     ,0,1,'查询画面列表'            ,1),
  ('scada:scene:published'     ,'/config/scada/scene/published',0,1,'查询已发布画面（运行页下拉）',1),
  ('scada:scene:content'       ,'/config/scada/scene/content'  ,0,1,'取画面内容（SVG+绑定）'  ,1),
  ('scada:scene:save'          ,'/config/scada/scene/save'     ,0,1,'保存画面（SVG+绑定）'    ,1),
  ('scada:scene:copy'          ,'/config/scada/scene/copy'     ,0,1,'复制画面'                ,1),
  ('scada:scene:del'           ,'/config/scada/scene/del'      ,0,1,'删除画面'                ,1),
  ('scada:scene:publish'       ,'/config/scada/scene/publish'  ,0,1,'发布画面'                ,1),
  ('scada:scene:offline'       ,'/config/scada/scene/offline'  ,0,1,'下线画面'                ,1),
  ('scada:scene:versions'      ,'/config/scada/scene/versions' ,0,1,'查询画面版本历史'        ,1),
  ('scada:scene:rollback'      ,'/config/scada/scene/rollback' ,0,1,'回滚到历史版本'          ,1),
  ('scada:binding:by-scene'    ,'/config/scada/binding/by-scene'  ,0,1,'查询单画面绑定关系'    ,1),
  ('scada:binding:by-project'  ,'/config/scada/binding/by-project',0,1,'查询项目下点位引用'    ,1),
  ('scada:binding:overview'    ,'/config/scada/binding/overview'  ,0,1,'已绑定点位总览'        ,1),
  ('scada:collector:list'      ,'/config/scada/collector/list' ,0,1,'查询采集服务实例列表'    ,1),
  ('scada:collector:token'     ,'/config/scada/collector/token',0,1,'获取采集服务访问令牌'    ,1),
  ('scada:collector:query'     ,'/config/scada/collector/query',0,1,'查询采集服务实例(含脱敏)',1),
  ('scada:collector:add'       ,'/config/scada/collector/add'  ,0,1,'新增采集服务实例'        ,1),
  ('scada:collector:update'    ,'/config/scada/collector/update',0,1,'修改采集服务实例'        ,1),
  ('scada:collector:del'       ,'/config/scada/collector/del'  ,0,1,'删除采集服务实例'        ,1),
  ('scada:collector:test'      ,'/config/scada/collector/test' ,0,1,'测试采集服务连接/鉴权'   ,1)
ON DUPLICATE KEY UPDATE
  `topic_key`=VALUES(`topic_key`), `effect`=VALUES(`effect`),
  `remark`=VALUES(`remark`), `status`=VALUES(`status`);

-- 超管重新绑定全部启用权限（新主题不会自动落到角色上）
INSERT INTO `t_role_permission` (`role_type`,`role_id`,`perm_id`)
SELECT 1, 1, p.`id` FROM `t_permission` p WHERE p.`status`=1 AND p.`effect`=1
ON DUPLICATE KEY UPDATE `is_enabled`=1;

-- ----------------------------------------------------------------------------
-- §4 删除 v1 四表（数据已搬完；RustFS 里的历史对象不在此脚本管理，按需自行清理）
-- ----------------------------------------------------------------------------
DROP TABLE IF EXISTS `t_screen_version`;
DROP TABLE IF EXISTS `t_screen`;
DROP TABLE IF EXISTS `t_project`;
DROP TABLE IF EXISTS `t_tag`;
