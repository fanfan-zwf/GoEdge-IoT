-- ============================================================================
-- Iot-AI-Service 部署初始化脚本（建库 + 建表）
-- ----------------------------------------------------------------------------
-- 职责：AI 智能问答服务 —— 会话、消息、工具调用轨迹、回答反馈。
--       程序启动时 internal/repo/mysql/schema.go 仅【只读比对】表结构，
--       不建表、不加列、不改表；缺表/缺列/类型/默认值任一不符即 panic。
--       因此本脚本是服务运行的硬前提，列定义必须与 schema.go 逐字一致。
--
-- 用法：
--   mysql -u root -p < deploy/iot-ai-server.sql
--   脚本幂等（CREATE DATABASE/TABLE IF NOT EXISTS），可安全重复执行；
--   已存在但结构不一致的表不会被自动修改，需按 ERROR 日志手工迁移。
--
-- 与其它服务的关系：
--   - 身份与权限在 iot-user-server（本库不存用户表，只有 user_id 引用）；
--   - 点位字典与历史时序来自 Iot-Collector-Service 的只读 HTTP 接口，
--     采集器侧授权见 deploy/collector_grant.sql；
--   - Redis 只用于问答限流与并发生成锁，不落任何业务数据。
-- ============================================================================

CREATE DATABASE IF NOT EXISTS `iot-ai-server`
  DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
USE `iot-ai-server`;

SET NAMES utf8mb4;

-- ----------------------------------------------------------------------------
-- §A 建表（4 张，逐列对齐 internal/repo/mysql/schema.go 的 expectTableRules）
-- ----------------------------------------------------------------------------

-- 会话：一个用户的一条对话线索。conversation_key 是前端可见的稳定标识，
-- user_id 归属校验在 repo 层完成（越权一律按"会话不存在"处理）。
-- last_* 记录上一轮工具调用的点位与时间区间，供"那昨天呢"这类省略式追问补全。
CREATE TABLE IF NOT EXISTS `ai_conversation` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '自增主键',
  `conversation_key` varchar(64) NOT NULL COMMENT '会话稳定标识（前端可见，随机生成）',
  `user_id` bigint unsigned NOT NULL COMMENT '归属用户 id（来自用户服务）',
  `title` varchar(120) NOT NULL COMMENT '会话标题（首条用户消息前 20 字）',
  `last_tag` varchar(255) NOT NULL DEFAULT '' COMMENT '上一轮查询的点位 Tag（未查过为空串）',
  `last_range_start` datetime DEFAULT NULL COMMENT '上一轮查询区间开始，NULL=从未查过时序',
  `last_range_end` datetime DEFAULT NULL COMMENT '上一轮查询区间结束',
  `last_intent` varchar(32) NOT NULL DEFAULT '' COMMENT '上一轮意图（ts_query 等，未查过为空串）',
  `model_used` varchar(64) NOT NULL COMMENT '最近一次使用的模型/接入点',
  `msg_count` int NOT NULL DEFAULT '0' COMMENT '消息条数（user+assistant）',
  `share_key` varchar(64) DEFAULT NULL COMMENT '分享 key（NULL=未分享，随机生成）',
  `share_expire_at` datetime DEFAULT NULL COMMENT '分享过期时间（NULL=未分享）',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间（列表按它倒序）',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_conversation_key` (`conversation_key`),
  UNIQUE KEY `uk_share_key` (`share_key`),
  KEY `idx_user_updated` (`user_id`,`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='AI 会话';

-- 消息：seq 在会话内递增（按 seq 排序渲染）；status 0=生成中 1=正常 2=中断 3=错误，
-- 服务启动时会把上次崩溃遗留的 status=0 统一改成 3。
-- citations / actions 为二期 RAG 与动作事件预留，首期恒写 NULL。
CREATE TABLE IF NOT EXISTS `ai_message` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '自增主键（assistant 消息即 SSE meta.messageId）',
  `conversation_id` bigint unsigned NOT NULL COMMENT '所属会话 id',
  `seq` int NOT NULL DEFAULT '0' COMMENT '会话内序号，从 1 开始',
  `role` varchar(16) NOT NULL COMMENT 'user / assistant / system / tool',
  `content` mediumtext NOT NULL COMMENT '消息正文（assistant 流式结束后回写）',
  `reasoning` mediumtext NOT NULL COMMENT '深度思考过程（reasoning_content 全量累积，历史会话回显）',
  `content_type` varchar(16) NOT NULL COMMENT 'text（二期 markdown）',
  `status` tinyint NOT NULL DEFAULT '0' COMMENT '0=生成中 1=正常 2=中断 3=错误',
  `citations` json DEFAULT NULL COMMENT '引用（二期 RAG 预留）',
  `actions` json DEFAULT NULL COMMENT '动作卡片（二期预留）',
  `tokens_in` int NOT NULL DEFAULT '0' COMMENT '输入 token 数',
  `tokens_out` int NOT NULL DEFAULT '0' COMMENT '输出 token 数',
  `latency_ms` int NOT NULL DEFAULT '0' COMMENT '本轮耗时（毫秒）',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  KEY `idx_conversation_seq` (`conversation_id`,`seq`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='AI 消息';

-- 工具调用轨迹：每轮工具调用一行，供审计与二期训练样本回流。
-- arguments_raw 保留模型原始参数串（JSON 解析失败时也能回溯）；
-- result_snapshot 存喂给模型的聚合结果，绝不存两万条原始样本；
-- series_json 只存图表用的降采样曲线点，永不进模型上下文。
CREATE TABLE IF NOT EXISTS `ai_tool_trace` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '自增主键',
  `conversation_id` bigint unsigned NOT NULL COMMENT '所属会话 id',
  `message_id` bigint unsigned NOT NULL DEFAULT '0' COMMENT '关联的 assistant 消息 id',
  `round_no` int NOT NULL DEFAULT '0' COMMENT 'Agent 轮次，从 1 开始',
  `tool_name` varchar(64) NOT NULL COMMENT 'get_tag_dict / query_ts_data / render_chart',
  `arguments_json` json DEFAULT NULL COMMENT '解析后的参数（键有序）',
  `arguments_raw` text COMMENT '模型返回的原始参数串',
  `result_json` json DEFAULT NULL COMMENT '工具返回 JSON',
  `result_snapshot` mediumtext NOT NULL COMMENT '喂给模型的聚合结果（可复现判读依据）',
  `series_json` mediumtext COMMENT '降采样曲线数据 JSON（仅图表用，不进模型上下文）',
  `point_count` int NOT NULL DEFAULT '0' COMMENT 'series_json 中的点数',
  `ok` tinyint NOT NULL DEFAULT '0' COMMENT '1=成功 0=失败',
  `error_code` varchar(32) NOT NULL COMMENT '工具错误码（TAG_NOT_FOUND 等），成功为空串',
  `duration_ms` int NOT NULL DEFAULT '0' COMMENT '工具耗时（毫秒）',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  KEY `idx_conversation` (`conversation_id`),
  KEY `idx_tool_time` (`tool_name`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='AI 工具调用轨迹';

-- 回答反馈：点赞/踩 + 原因码 + 纠正答案，二期训练样本的直接来源。
-- 唯一键 (message_id, user_id) 是接口 upsert 语义的基础：同一用户对同一条回答只留一条。
CREATE TABLE IF NOT EXISTS `ai_feedback` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '自增主键',
  `conversation_id` bigint unsigned NOT NULL COMMENT '所属会话 id',
  `message_id` bigint unsigned NOT NULL COMMENT '被评价的 assistant 消息 id',
  `user_id` bigint unsigned NOT NULL COMMENT '评价人 user_id',
  `rating` tinyint NOT NULL DEFAULT '0' COMMENT '是否有帮助：1=有帮助 -1=没帮助 0=未评',
  `is_correct` tinyint NOT NULL DEFAULT '0' COMMENT '回复是否正确：1=正确 -1=不正确 0=未评',
  `reason_code` varchar(32) NOT NULL COMMENT 'wrong_value / wrong_tag / too_long / off_topic / other，满意为空串',
  `comment` varchar(500) NOT NULL COMMENT '补充说明（可选，空串）',
  `corrected_answer` mediumtext COMMENT '用户或工程师给出的正确回答（可选）',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_message_user` (`message_id`,`user_id`),
  KEY `idx_rating_time` (`rating`,`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='AI 回答反馈';

-- ----------------------------------------------------------------------------
-- §B 校验（可选）：执行后可手动确认表是否到位
-- ----------------------------------------------------------------------------
-- SELECT TABLE_NAME FROM information_schema.TABLES
--   WHERE TABLE_SCHEMA='iot-ai-server';                                        -- 期望 4 张
-- SELECT COUNT(*) AS conv FROM `ai_conversation`;
-- SELECT COUNT(*) AS msg  FROM `ai_message`;
-- SELECT COUNT(*) AS trace FROM `ai_tool_trace`;
-- SELECT COUNT(*) AS feedback FROM `ai_feedback`;
