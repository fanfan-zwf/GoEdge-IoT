-- ----------------------------------------------------------------------------
-- AI 问答 · 图表输出：ai_tool_trace 增量列（存量库升级脚本）
--
-- 改造前排查（幂等判断）：
--   SHOW COLUMNS FROM ai_tool_trace LIKE 'series_json';
--
-- 说明：
--   result_snapshot  喂给模型的聚合摘要（约 300 token，绝不存原始样本）
--   series_json      画图用的降采样曲线点（≤ CHART.max_points，5~40 KB），永不进模型上下文
--   point_count      series_json 的点数，便于排查「为什么图是空的」
--
-- 配套动作（严格按序）：
--   1. ./stop.sh
--   2. mysql -u root -p iot-ai-server < deploy/migrate_chart.sql
--   3. 确认 internal/repo/mysql/schema.go 已含两列（本仓库已同步）
--   4. make build && ./run.sh（改结构必须重编译）
-- ----------------------------------------------------------------------------

ALTER TABLE `ai_tool_trace`
  ADD COLUMN `series_json` MEDIUMTEXT NULL COMMENT '降采样曲线数据 JSON（仅图表用，不进模型上下文）' AFTER `result_snapshot`,
  ADD COLUMN `point_count` INT NOT NULL DEFAULT 0 COMMENT 'series_json 中的点数' AFTER `series_json`;
