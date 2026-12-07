-- ============================================================================
-- Iot-User-Service · 增量迁移：天地图组态权限（scada:map:*，id 49-63）
-- ----------------------------------------------------------------------------
-- 背景：RBAC 的主题即路径（resourceTopic = 去掉 /api/v1.0 的请求路径），
--       Core 新增的 /config/scada/map/* 接口不会自动出现在权限字典里，
--       必须先把权限行补进 t_permission，再授予角色，否则一律 403。
--
-- 用法（老库升级，幂等）：
--   mysql -u root -p iot-user-server < deploy/migrate_scada_map_perm.sql
--
-- 说明：
--   · 不重跑整份 iot-user-server.sql，避免顺带重置 admin 密码等种子操作；
--   · super_admin（role_id=1）的授权是物化在 t_role_permission 的快照，
--     新增权限行后必须补一条 SELECT 批量绑定，否则超管也看不到新接口。
-- ============================================================================

USE `iot-user-server`;

SET NAMES utf8mb4;

-- ----------------------------------------------------------------------------
-- §A 权限字典（与 deploy/iot-user-server.sql 的 id 49-63 完全一致）
-- ----------------------------------------------------------------------------
INSERT INTO `t_permission` (`id`,`perm_code`,`topic_key`,`match_sort`,`effect`,`remark`,`status`) VALUES
  (49,'scada:map:list'            ,'/config/scada/map/list'           ,0,1,'查询地图列表'              ,1),
  (50,'scada:map:get'             ,'/config/scada/map/get'            ,0,1,'取地图配置'                ,1),
  (51,'scada:map:save'            ,'/config/scada/map/save'           ,0,1,'新建/保存地图'             ,1),
  (52,'scada:map:del'             ,'/config/scada/map/del'            ,0,1,'删除地图'                  ,1),
  (53,'scada:map:publish'         ,'/config/scada/map/publish'        ,0,1,'发布地图'                  ,1),
  (54,'scada:map:offline'         ,'/config/scada/map/offline'        ,0,1,'下线地图'                  ,1),
  (55,'scada:map:published'       ,'/config/scada/map/published'      ,0,1,'查询已发布地图（运行页下拉）',1),
  (56,'scada:map:token'           ,'/config/scada/map/token'          ,0,1,'获取天地图浏览器 tk'       ,1),
  (57,'scada:map:overlays'        ,'/config/scada/map/overlays'       ,0,1,'视口查询覆盖物（运行页）'  ,1),
  (58,'scada:map:overlays:all'    ,'/config/scada/map/overlays/all'   ,0,1,'全量查询覆盖物（编辑器）'  ,1),
  (59,'scada:map:overlay:get'     ,'/config/scada/map/overlay/get'    ,0,1,'取单个覆盖物'              ,1),
  (60,'scada:map:overlay:save'    ,'/config/scada/map/overlay/save'   ,0,1,'保存覆盖物（含绑定）'      ,1),
  (61,'scada:map:overlay:del'     ,'/config/scada/map/overlay/del'    ,0,1,'删除覆盖物'                ,1),
  (62,'scada:map:overlay:validate','/config/scada/map/overlay/validate',0,1,'保存前校验覆盖物'          ,1),
  (63,'scada:map:overlay:search'  ,'/config/scada/map/overlay/search' ,0,1,'按 TAG 反查覆盖物'         ,1)
ON DUPLICATE KEY UPDATE
  `topic_key`=VALUES(`topic_key`), `effect`=VALUES(`effect`),
  `remark`=VALUES(`remark`), `status`=VALUES(`status`);

-- ----------------------------------------------------------------------------
-- §B 超管授权（幂等）：只补 scada:map:*，不动其它角色
-- ----------------------------------------------------------------------------
INSERT INTO `t_role_permission` (`role_type`,`role_id`,`perm_id`)
SELECT 1, 1, p.`id` FROM `t_permission` p
WHERE p.`status`=1 AND p.`effect`=1 AND p.`perm_code` LIKE 'scada:map:%'
ON DUPLICATE KEY UPDATE `is_enabled`=1;

-- ----------------------------------------------------------------------------
-- §C 校验（可选）
-- ----------------------------------------------------------------------------
-- SELECT COUNT(*) AS map_perms FROM `t_permission` WHERE `perm_code` LIKE 'scada:map:%';  -- 期望 15
-- SELECT COUNT(*) AS super_map_grants FROM `t_role_permission` rp
--   JOIN `t_permission` p ON p.`id`=rp.`perm_id`
--   WHERE rp.`role_id`=1 AND p.`perm_code` LIKE 'scada:map:%';                           -- 期望 15
