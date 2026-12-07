-- ----------------------------------------------------------------------------
-- 萤石云视频接入：权限字典补充（id 64–72，9 条）
--
-- 背景：权限字典与 RBAC 在 Iot-User-Service（库 iot-user-server）。
-- 资源服务只按「路径主题」转发判定，主题 = 请求路径去掉 /api/v1.0 前缀，
-- 因此新增接口必须在这里登记，否则任何人都拿不到（一律 403）。
--
-- 主题与 Core 的 /api/v1.0/config/ezviz/* 一一对应：
--   account/list   账号列表（管理用，不含 secret / token）
--   account/save   新增 / 修改账号（含 appSecret 写入）
--   account/del    批量删除账号
--   account/status 启用 / 停用账号
--   account/test   换取 token 测试连通性
--   tree           账号 → 设备 → 通道树
--   device/channels 单设备通道列表
--   play           取播放参数（含 accessToken，按次下发）
--   ptz/control    云台 / 变焦控制
--
-- super_admin 的角色绑定由 iot-user-server.sql §C.2 动态取（status=1 AND effect=1），
-- 执行本脚本后无需再手工绑定。
--
-- 执行：mysql -u root -p iot-user-server < deploy/migrate_ezviz_perm.sql
-- ----------------------------------------------------------------------------

INSERT INTO `t_permission` (`id`,`perm_code`,`topic_key`,`match_sort`,`effect`,`remark`,`status`) VALUES
  (64,'ezviz:account:list'  ,'/config/ezviz/account/list'   ,0,1,'查询萤石账号列表'          ,1),
  (65,'ezviz:account:save'  ,'/config/ezviz/account/save'   ,0,1,'新增/修改萤石账号'         ,1),
  (66,'ezviz:account:del'   ,'/config/ezviz/account/del'    ,0,1,'删除萤石账号'              ,1),
  (67,'ezviz:account:status','/config/ezviz/account/status' ,0,1,'启用/停用萤石账号'         ,1),
  (68,'ezviz:account:test'  ,'/config/ezviz/account/test'   ,0,1,'测试萤石账号连接'          ,1),
  (69,'ezviz:tree'          ,'/config/ezviz/tree'           ,0,1,'查询萤石设备通道树'        ,1),
  (70,'ezviz:device:channels','/config/ezviz/device/channels',0,1,'查询设备通道列表（懒加载）' ,1),
  (71,'ezviz:play'          ,'/config/ezviz/play'           ,0,1,'获取萤石播放参数'          ,1),
  (72,'ezviz:ptz:control'   ,'/config/ezviz/ptz/control'    ,0,1,'萤石云台 / 变焦控制'       ,1)
ON DUPLICATE KEY UPDATE
  `topic_key`=VALUES(`topic_key`), `effect`=VALUES(`effect`),
  `remark`=VALUES(`remark`), `status`=VALUES(`status`);

-- 超管立即获得新权限（与 iot-user-server.sql §C.2 同一条语句，幂等）
INSERT INTO `t_role_permission` (`role_type`,`role_id`,`perm_id`)
SELECT 1, 1, p.`id` FROM `t_permission` p WHERE p.`status`=1 AND p.`effect`=1
ON DUPLICATE KEY UPDATE `is_enabled`=1;
