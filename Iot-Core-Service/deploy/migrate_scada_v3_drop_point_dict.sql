-- ============================================================================
-- 组态 v3：删除点位字典（point_dict）与对应的 6 条 scada:point:* 权限
-- ----------------------------------------------------------------------------
-- 背景：点位元信息（名称/单位/类型/读写性/采集器归属）改为随画面 binding_json 的
--       points 清单保存；编辑期通过选点器直连采集器读取，运行期按 tag 的
--       `[采集器]` 前缀路由。Core 不再维护全局字典，point_dict 与 /point/* 接口一并下线。
--
-- 影响：point_dict 表整体删除；scene_binding 保留（派生冗余，point_id 存裸 tag）。
--       删除后“已绑定点位”页面不再显示全局点位名，只有 tag 与图元标题。
--       （v4 已进一步删除 scene_binding 与「已绑定点位」页面，见 migrate_scada_v4_drop_scene_binding.sql）
--
-- 用法：
--   mysqldump -u root -p iot-core-server point_dict > point_dict_backup.sql   # 先备份
--   mysql -u root -p < deploy/migrate_scada_v3_drop_point_dict.sql
--
-- 幂等：DROP TABLE IF EXISTS；权限按 perm_code 删除，重复执行不报错。
-- ============================================================================

USE `iot-core-server`;
SET NAMES utf8mb4;

-- ----------------------------------------------------------------------------
-- §1 备份并删除点位字典（表不存在时自动跳过，可重复执行）
-- ----------------------------------------------------------------------------
DELIMITER $$
DROP PROCEDURE IF EXISTS `scada_v3_drop_point_dict`$$
CREATE PROCEDURE `scada_v3_drop_point_dict`()
BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.TABLES
             WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'point_dict') THEN
    DROP TABLE IF EXISTS `point_dict_backup_v2`;
    CREATE TABLE `point_dict_backup_v2` AS SELECT * FROM `point_dict`;
    DROP TABLE `point_dict`;
  END IF;
END$$
DELIMITER ;

CALL `scada_v3_drop_point_dict`();
DROP PROCEDURE `scada_v3_drop_point_dict`;

-- ----------------------------------------------------------------------------
-- §3 删除 scada:point:* 权限（先删角色绑定，再删字典行）
-- ----------------------------------------------------------------------------
DELETE rp FROM `t_role_permission` rp
  JOIN `t_permission` p ON p.`id` = rp.`perm_id`
 WHERE p.`perm_code` IN (
   'scada:point:list', 'scada:point:dict', 'scada:point:save',
   'scada:point:del',  'scada:point:groups', 'scada:point:import'
 );

DELETE FROM `t_permission`
 WHERE `perm_code` IN (
   'scada:point:list', 'scada:point:dict', 'scada:point:save',
   'scada:point:del',  'scada:point:groups', 'scada:point:import'
 );

-- ----------------------------------------------------------------------------
-- §4 校验（手动执行）
-- ----------------------------------------------------------------------------
-- SELECT COUNT(*) AS dict_gone FROM information_schema.TABLES
--   WHERE TABLE_SCHEMA = 'iot-core-server' AND TABLE_NAME = 'point_dict';   -- 期望 0
-- SELECT COUNT(*) AS perms_enabled FROM `t_permission` WHERE `status` = 1;  -- 期望 51
-- SELECT COUNT(*) AS super_grants FROM `t_role_permission` WHERE `role_id` = 1; -- 期望 51
-- SELECT COUNT(*) AS dict_rows_backup FROM `point_dict_backup_v2`;          -- 备份行数
