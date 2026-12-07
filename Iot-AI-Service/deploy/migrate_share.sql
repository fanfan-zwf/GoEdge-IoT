-- ----------------------------------------------------------------------------
-- AI 问答 · 会话分享：ai_conversation 增量列（存量库升级脚本）
--
-- 改造前排查（幂等判断）：
--   SHOW COLUMNS FROM ai_conversation LIKE 'share_key';
--
-- 说明：
--   share_key       分享 key（随机 base64url，22 字符）；NULL=未分享，唯一索引
--   share_expire_at 分享过期时间；NULL=未分享；过期后 /ai/share/view 直接 404
--
-- 配套动作（严格按序）：
--   1. ./stop.sh
--   2. mysql -u root -p iot-ai-server < deploy/migrate_share.sql
--   3. 确认 internal/repo/mysql/schema.go 已含两列（本仓库已同步）
--   4. make build && ./run.sh（改结构必须重编译）
-- ----------------------------------------------------------------------------

ALTER TABLE `ai_conversation`
  ADD COLUMN `share_key` varchar(64) DEFAULT NULL COMMENT '分享 key（NULL=未分享，随机生成）' AFTER `msg_count`,
  ADD COLUMN `share_expire_at` datetime DEFAULT NULL COMMENT '分享过期时间（NULL=未分享）' AFTER `share_key`,
  ADD UNIQUE KEY `uk_share_key` (`share_key`);
