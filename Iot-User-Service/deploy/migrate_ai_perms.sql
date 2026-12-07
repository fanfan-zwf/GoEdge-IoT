-- ----------------------------------------------------------------------------
-- AI 智能问答接入：权限字典补充（id 73–81，9 条）
--
-- 背景：权限字典与 RBAC 在 Iot-User-Service（库 iot-user-server）。
-- AI 问答由独立服务 Iot-AI-Service(8106) 提供，它不做自己的 RBAC，
-- 而是把「令牌 + IP + Method + 完整 Path」转发到本服务 /internal/auth/check，
-- 主题 = 请求路径去掉 /api/v1.0 前缀；因此新增接口必须在这里登记，
-- 否则任何角色都拿不到（一律 403）。
--
-- 主题与 AI 服务的 /api/v1.0/ai/* 一一对应：
--   chat                  发起问答（SSE 流式，首期唯一写操作）
--   conversation/query    查询本人会话列表
--   conversation/messages 读取本人会话消息
--   conversation/del      删除本人会话（连带消息与工具轨迹）
--   feedback/add          提交点赞/踩与纠正答案
--   conversation/fork       在新对话中继续（复制最近 3 轮）
--   conversation/share      生成/取消会话分享（/share 与 /share/cancel）
--   status                  查询 AI 服务状态（是否已配置方舟/采集器）
--
-- super_admin 的角色绑定由 iot-user-server.sql §C.2 动态取（status=1 AND effect=1），
-- 执行本脚本后无需再手工绑定；普通角色需在「角色权限」页手工勾选后才能使用。
--
-- 执行：mysql -u root -p iot-user-server < deploy/migrate_ai_perms.sql
-- ----------------------------------------------------------------------------

INSERT INTO `t_permission` (`id`,`perm_code`,`topic_key`,`match_sort`,`effect`,`remark`,`status`) VALUES
  (73,'ai:chat'                 ,'/ai/chat/#'               ,0,1,'发起 AI 问答（SSE 流式，含后台续传/停止）',1),
  (74,'ai:conversation:query'   ,'/ai/conversation/query'   ,0,1,'查询本人会话列表'        ,1),
  (75,'ai:conversation:messages','/ai/conversation/messages',0,1,'读取本人会话消息'        ,1),
  (76,'ai:conversation:del'     ,'/ai/conversation/del'     ,0,1,'删除本人会话'            ,1),
  (77,'ai:feedback:add'         ,'/ai/feedback/add'         ,0,1,'提交回答反馈'            ,1),
  (78,'ai:status'               ,'/ai/status'               ,0,1,'查询 AI 服务状态'         ,1),
  (79,'ai:chart'                ,'/ai/tool/series'          ,0,1,'AI-取图表数据'            ,1),
  (80,'ai:conversation:fork'    ,'/ai/conversation/fork'    ,0,1,'在新对话中继续（复制最近 3 轮）',1),
  (81,'ai:conversation:share'   ,'/ai/conversation/share/#' ,0,1,'生成/取消会话分享（含过期时间）',1)
ON DUPLICATE KEY UPDATE
  `topic_key`=VALUES(`topic_key`), `effect`=VALUES(`effect`),
  `remark`=VALUES(`remark`), `status`=VALUES(`status`);

-- 超管立即获得新权限（与 iot-user-server.sql §C.2 同一条语句，幂等）
INSERT INTO `t_role_permission` (`role_type`,`role_id`,`perm_id`)
SELECT 1, 1, p.`id` FROM `t_permission` p WHERE p.`status`=1 AND p.`effect`=1
ON DUPLICATE KEY UPDATE `is_enabled`=1;
