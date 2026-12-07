-- 一次性增量迁移：给已存在的 iot-core-server 库补 t_collector 表 + 采集服务管理权限 50-54 + 超管重绑。
-- 刻意【不碰】user_account，避免把 admin 密码重置回 admin123。全程幂等，可安全重复执行。
-- 令牌主体已改为 AK/SK 对应的接口账号（api 主体），不再需要 user_key；
-- 早期版本曾建过 user_key 列，下面的步骤 1b 会幂等地把它删除。
USE `iot-core-server`;
SET NAMES utf8mb4;

-- 1) 建表（与 schema.go 的 t_collector 规则逐列对齐）
CREATE TABLE IF NOT EXISTS `t_collector` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `collector_key` varchar(64) NOT NULL COMMENT '实例业务标识，唯一（原 COLLECTORS[].id）',
  `name` varchar(128) NOT NULL DEFAULT '' COMMENT '显示名',
  `base_url` varchar(255) NOT NULL DEFAULT '' COMMENT '浏览器可达 HTTP 地址',
  `ws_url` varchar(255) NOT NULL DEFAULT '' COMMENT '浏览器可达 WS 地址，空则由 base_url 推导',
  `access_key` varchar(128) NOT NULL DEFAULT '' COMMENT 'HMAC AK，仅后端',
  `secret_key` varchar(255) NOT NULL DEFAULT '' COMMENT 'HMAC SK，仅后端、脱敏',
  `access_ttl` varchar(32) NOT NULL DEFAULT '15m0s' COMMENT '短令牌时长（time.Duration 字符串），上限 12h',
  `refresh_ttl` varchar(32) NOT NULL DEFAULT '168h0m0s' COMMENT '长令牌时长，须长于 access_ttl',
  `timeout` varchar(32) NOT NULL DEFAULT '10s' COMMENT '单次 HTTP 请求超时',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '启用标记：1启用 0停用',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '备注',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_collector_key` (`collector_key`),
  KEY `idx_collector_status` (`status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='采集服务实例表：AK/SK 换票接入（令牌主体=接口账号本身），动态增删改取代 YAML COLLECTORS 段';

-- 1b) 清理历史遗留的 user_key 列（早期版本建过，api 主体方案下不再需要）；幂等，列不存在时跳过
SET @drop_uk := IF(
  EXISTS(
    SELECT 1 FROM information_schema.COLUMNS
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 't_collector' AND COLUMN_NAME = 'user_key'
  ),
  'ALTER TABLE `t_collector` DROP COLUMN `user_key`',
  'SELECT 1');
PREPARE stmt FROM @drop_uk;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- 2) 补 5 条采集服务管理权限（50-54）
INSERT INTO `t_permission` (`id`,`perm_code`,`topic_key`,`match_sort`,`effect`,`remark`,`status`) VALUES
  (50,'scada:collector:query'      ,'/config/scada/collector/query' ,0,1,'查询采集服务实例(含脱敏)',1),
  (51,'scada:collector:add'        ,'/config/scada/collector/add'   ,0,1,'新增采集服务实例'        ,1),
  (52,'scada:collector:update'     ,'/config/scada/collector/update',0,1,'修改采集服务实例'        ,1),
  (53,'scada:collector:del'        ,'/config/scada/collector/del'   ,0,1,'删除采集服务实例'        ,1),
  (54,'scada:collector:test'       ,'/config/scada/collector/test'  ,0,1,'测试采集服务连接/鉴权'   ,1)
ON DUPLICATE KEY UPDATE
  `topic_key`=VALUES(`topic_key`), `effect`=VALUES(`effect`),
  `remark`=VALUES(`remark`), `status`=VALUES(`status`);

-- 3) super_admin 动态重绑全部启用条目（自动带上 50-54，不硬编码条数）
INSERT INTO `t_role_permission` (`role_type`,`role_id`,`perm_id`)
SELECT 1, 1, p.`id` FROM `t_permission` p WHERE p.`status`=1 AND p.`effect`=1
ON DUPLICATE KEY UPDATE `is_enabled`=1;
