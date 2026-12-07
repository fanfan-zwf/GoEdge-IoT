-- ============================================================================
-- 组态 v4：删除「已绑定点位」（scene_binding 表 + 3 条 scada:binding:* 权限）
-- ----------------------------------------------------------------------------
-- 背景：绑定关系的唯一真相是 scene.binding_json；「点位被谁用了」的只读视图与
--       三个反查接口（by-scene / by-project / overview）一并下线，
--       保存/复制/回滚画面不再维护派生汇总表。
--
-- 影响：scene_binding 表整体删除；画面列表不再返回 pointCount / bindingCount。
--
-- 用法：
--   mysqldump -u root -p iot-core-server scene_binding > scene_binding_backup.sql   # 先备份
--   mysql -u root -p < deploy/migrate_scada_v4_drop_scene_binding.sql
--
-- 幂等：DROP TABLE IF EXISTS；权限按 perm_code 删除，重复执行不报错。
-- ============================================================================

USE `iot-core-server`;
SET NAMES utf8mb4;

-- ----------------------------------------------------------------------------
-- §1 备份并删除 scene_binding（表不存在时自动跳过，可重复执行）
-- ----------------------------------------------------------------------------
DELIMITER $$
DROP PROCEDURE IF EXISTS `scada_v4_drop_scene_binding`$$
CREATE PROCEDURE `scada_v4_drop_scene_binding`()
BEGIN
  IF EXISTS (SELECT 1 FROM information_schema.TABLES
             WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'scene_binding') THEN
    DROP TABLE IF EXISTS `scene_binding_backup_v3`;
    CREATE TABLE `scene_binding_backup_v3` AS SELECT * FROM `scene_binding`;
    DROP TABLE `scene_binding`;
  END IF;
END$$
DELIMITER ;

CALL `scada_v4_drop_scene_binding`();
DROP PROCEDURE `scada_v4_drop_scene_binding`;

-- ----------------------------------------------------------------------------
-- §2 删除 scada:binding:* 权限（先删角色绑定与直接授权，再删字典行）
-- ----------------------------------------------------------------------------
DELETE rp FROM `t_role_permission` rp
  JOIN `t_permission` p ON p.`id` = rp.`perm_id`
 WHERE p.`perm_code` IN (
   'scada:binding:by-scene', 'scada:binding:by-project', 'scada:binding:overview'
 );

DELETE dp FROM `t_direct_permission` dp
  JOIN `t_permission` p ON p.`id` = dp.`perm_id`
 WHERE p.`perm_code` IN (
   'scada:binding:by-scene', 'scada:binding:by-project', 'scada:binding:overview'
 );

DELETE FROM `t_permission`
 WHERE `perm_code` IN (
   'scada:binding:by-scene', 'scada:binding:by-project', 'scada:binding:overview'
 );

-- ----------------------------------------------------------------------------
-- §3 校验（手动执行）
-- ----------------------------------------------------------------------------
-- SELECT COUNT(*) AS table_gone FROM information_schema.TABLES
--   WHERE TABLE_SCHEMA = 'iot-core-server' AND TABLE_NAME = 'scene_binding';  -- 期望 0
-- SELECT COUNT(*) AS perms_enabled FROM `t_permission` WHERE `status` = 1;    -- 期望 48
-- SELECT COUNT(*) AS super_grants FROM `t_role_permission` WHERE `role_id` = 1; -- 期望 48
-- SELECT COUNT(*) AS orphan_grants FROM `t_role_permission` rp
--   LEFT JOIN `t_permission` p ON p.`id` = rp.`perm_id` WHERE p.`id` IS NULL; -- 期望 0
-- SELECT COUNT(*) AS backup_rows FROM `scene_binding_backup_v3`;              -- 备份行数
