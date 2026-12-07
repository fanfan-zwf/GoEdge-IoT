-- ============================================================================
-- Iot-AI-Service 采集器只读授权脚本
-- ----------------------------------------------------------------------------
-- 在【采集服务库 iot-collector-server】执行（不是 AI 库，也不是用户库）：
--   mysql -u root -p iot-collector-server < deploy/collector_grant.sql
--
-- 目的：给 AI 服务单独签发一把 AK/SK，并只授予「点位字典 + 历史数据」两个只读主题。
--       任何写接口（下发、改配置、删点位）都不会被这个 AK 命中，AI 侧即使被
--       提示词攻击也无法越权下发。
--
-- 执行前必须做两件事（否则 AI 接口会返回 401/403）：
--   1) 生成 SK：openssl rand -hex 32
--   2) 把同一个 SK 填到下面两处：
--        · 本脚本第 1 段 api_key.Secret_Key（替换 <SK>）
--        · AI 服务 configs/config.yaml 的 COLLECTOR.secret_key
--      AK 固定为 ai-service，与 AI 配置 COLLECTOR.access_key 一致。
--
-- 脚本幂等（ON DUPLICATE KEY UPDATE），可安全重复执行。
-- 采集器 RBAC 结果有 TTL 缓存（默认 30m），授权变更后最多等一个 TTL 生效；
-- 需要立即生效时重启采集服务。
-- ============================================================================

-- ----------------------------------------------------------------------------
-- §A API 客户端（AK/SK）
-- ----------------------------------------------------------------------------
INSERT INTO `api_key`
  (`Access_Key`,`Name`,`Secret_Key`,`Enable`,`Access_Token_TTL`,`Refresh_Token_TTL`,`Create_Time`,`Update_Time`)
VALUES
  ('ai-service','AI 智能问答服务','<SK>',1,'15m0s','168h0m0s',NOW(),NOW())
ON DUPLICATE KEY UPDATE
  `Name`=VALUES(`Name`),
  `Secret_Key`=VALUES(`Secret_Key`),
  `Enable`=1,
  `Update_Time`=NOW();

-- ----------------------------------------------------------------------------
-- §B 权限字典：两个只读主题
--   topic_key 与采集器路由一一对应；/config/point/search 会被 /config/point/query
--   的通配主题覆盖（采集器 RBAC 按匹配优先级判定），故无需单独条目。
-- ----------------------------------------------------------------------------
INSERT INTO `t_permission` (`perm_code`,`topic_key`,`match_sort`,`effect`,`remark`,`status`) VALUES
  ('ai:point:query',  '/config/point/query', 0,1,'AI 读取点位字典（含 search）',1),
  ('ai:history:query','/history/data/query', 0,1,'AI 读取历史时序数据',1)
ON DUPLICATE KEY UPDATE
  `topic_key`=VALUES(`topic_key`),
  `remark`=VALUES(`remark`),
  `status`=1;

-- ----------------------------------------------------------------------------
-- §C API 角色：采集器只读（与业务角色分表，role_type=2 关联权限主表）
-- ----------------------------------------------------------------------------
INSERT INTO `t_api_role` (`role_code`,`role_name`,`sort`,`status`,`remark`)
VALUES ('ai_service','AI 智能问答服务',0,1,'采集器只读：点位字典 + 历史数据')
ON DUPLICATE KEY UPDATE
  `role_name`=VALUES(`role_name`),
  `status`=1,
  `remark`=VALUES(`remark`);

-- ----------------------------------------------------------------------------
-- §D 角色 → 权限（动态取权限 id，不硬编码）
-- ----------------------------------------------------------------------------
INSERT INTO `t_role_permission` (`role_type`,`role_id`,`perm_id`,`is_enabled`)
SELECT 2, r.`id`, p.`id`, 1
  FROM `t_api_role` r
  JOIN `t_permission` p
    ON p.`perm_code` IN ('ai:point:query','ai:history:query')
 WHERE r.`role_code`='ai_service'
ON DUPLICATE KEY UPDATE `is_enabled`=1;

-- ----------------------------------------------------------------------------
-- §E 客户端 → 角色（api_key.Id → t_api_role.id）
-- ----------------------------------------------------------------------------
INSERT INTO `t_api_client_role` (`client_id`,`role_id`,`is_enabled`)
SELECT k.`Id`, r.`id`, 1
  FROM `api_key` k
  JOIN `t_api_role` r ON r.`role_code`='ai_service'
 WHERE k.`Access_Key`='ai-service'
ON DUPLICATE KEY UPDATE `is_enabled`=1;

-- ----------------------------------------------------------------------------
-- §F 校验（可选）
-- ----------------------------------------------------------------------------
-- SELECT `Id`,`Access_Key`,`Enable` FROM `api_key` WHERE `Access_Key`='ai-service';  -- 期望 1 行、Enable=1
-- SELECT r.`role_code`, p.`perm_code` FROM `t_role_permission` rp
--   JOIN `t_api_role` r ON r.`id`=rp.`role_id`
--   JOIN `t_permission` p ON p.`id`=rp.`perm_id`
--  WHERE rp.`role_type`=2 AND r.`role_code`='ai_service';                          -- 期望 2 行只读权限
-- SELECT k.`Access_Key`, r.`role_code`, cr.`is_enabled` FROM `t_api_client_role` cr
--   JOIN `api_key` k ON k.`Id`=cr.`client_id`
--   JOIN `t_api_role` r ON r.`id`=cr.`role_id`
--  WHERE k.`Access_Key`='ai-service';                                              -- 期望绑定 ai_service
