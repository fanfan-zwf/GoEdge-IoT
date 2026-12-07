-- ============================================================================
-- AI 服务存量库升级：ai_feedback 增加「回复是否正确」维度
--
-- 背景：
--   rating 语义固定为「是否有帮助」（1=有帮助 / -1=没帮助），
--   新增 is_correct 独立记录「回复是否正确」（1=正确 / -1=不正确 / 0=未评）。
--   两个维度互不影响，接口按维度独立 upsert。
--
-- 执行：mysql -uroot -p iot-ai-server < deploy/migrate_feedback_correct.sql
-- 幂等：重复执行会因列已存在报 1060，可忽略。
-- ============================================================================

ALTER TABLE `ai_feedback`
  ADD COLUMN `is_correct` tinyint NOT NULL DEFAULT '0'
  COMMENT '回复是否正确：1=正确 -1=不正确 0=未评' AFTER `rating`;

-- 校验
-- SHOW COLUMNS FROM ai_feedback LIKE 'is_correct';
