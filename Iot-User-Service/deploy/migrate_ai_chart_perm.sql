-- ----------------------------------------------------------------------------
-- AI 问答 · 图表输出：权限字典补充（id 79，1 条）
--
-- 新增接口 POST /ai/tool/series（取某次时序查询的绘图数据）。
-- AI 服务不做自己的 RBAC，主题 = 请求路径去掉 /api/v1.0 前缀，
-- 因此这里必须登记 /ai/tool/series，否则任何角色都拿不到（一律 403）。
--
-- 执行：mysql -u root -p iot-user-server < deploy/migrate_ai_chart_perm.sql
--
-- 注意：权限判定结果有 Redis 缓存（TTL 30m），执行后需清缓存或等待过期：
--   redis-cli -n 6 --scan --pattern 'rbac:user:*' | xargs -r redis-cli -n 6 del
-- 超管自动获得全部启用权限；普通角色需在「角色权限」页勾选 ai:chart。
-- ----------------------------------------------------------------------------

INSERT INTO `t_permission` (`id`,`perm_code`,`topic_key`,`match_sort`,`effect`,`remark`,`status`) VALUES
  (79,'ai:chart','/ai/tool/series',0,1,'AI-取图表数据',1)
ON DUPLICATE KEY UPDATE
  `topic_key`=VALUES(`topic_key`), `effect`=VALUES(`effect`),
  `remark`=VALUES(`remark`), `status`=VALUES(`status`);

-- 超管立即获得新权限（与 iot-user-server.sql §C.2 同一条语句，幂等）
INSERT INTO `t_role_permission` (`role_type`,`role_id`,`perm_id`)
SELECT 1, 1, p.`id` FROM `t_permission` p WHERE p.`status`=1 AND p.`effect`=1
ON DUPLICATE KEY UPDATE `is_enabled`=1;
