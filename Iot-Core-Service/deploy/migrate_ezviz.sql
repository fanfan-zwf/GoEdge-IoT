-- ----------------------------------------------------------------------------
-- 萤石云视频接入：账号凭证表（ezviz_account）
-- 依据《组态平台萤石云视频接入设计文档》第 4 章
--
-- 说明：
--   1. 只存账号配置与 token 缓存：设备 / 通道的权威源在萤石侧，后端运行时拉取 +
--      进程内短 TTL 缓存（EZVIZ.deviceCacheTTL），因此文档里可选的
--      ezviz_node_cache 表**不创建**（后续多实例部署再换 Redis）。
--   2. app_secret_enc 存 AES-256-GCM 密文（base64(nonce||ciphertext)），明文永不落库；
--      AES 主密钥只来自 configs/config.yaml 的 EZVIZ.secretKey（不落库、不下发、不进日志），
--      更换密钥会导致已存密文不可解，需要重新录入 appSecret。
--   3. access_token / token_expire_time / token_obtain_time 是 token 缓存字段，仅后端读写；
--      账号列表接口不返回任何凭证字段。
--   4. 本表结构必须与 internal/repo/mysql/schema.go 的 expectTableRules 完全一致，
--      否则 Core 启动时的结构比对会失败并 panic（程序不自动建表 / 加列 / 改列）。
--
-- 执行：mysql -u root -p iot-core-server < deploy/migrate_ezviz.sql
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS `ezviz_account` (
  `id`                bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `account_name`      varchar(100)    NOT NULL COMMENT '账号备注名（现场识别用，允许重名）',
  `app_key`           varchar(128)    NOT NULL COMMENT '萤石应用 appKey（不敏感，可展示）',
  `app_secret_enc`    varchar(512)    NOT NULL COMMENT '加密存储的 appSecret（AES-256-GCM），禁止存明文',
  `platform_domain`   varchar(128)    NOT NULL DEFAULT 'https://open.ys7.com' COMMENT '开放平台域名，仅允许 https + ys7.com / ezvizlife.com',
  `enabled`           tinyint         NOT NULL DEFAULT '1' COMMENT '是否启用：1启用 0停用（停用不参与取树 / 取流）',
  `access_token`      varchar(256)    DEFAULT NULL COMMENT '缓存的 accessToken（仅后端使用）',
  `token_expire_time` bigint          DEFAULT NULL COMMENT 'token 过期时间戳（毫秒，来自萤石 expireTime）',
  `token_obtain_time` bigint          DEFAULT NULL COMMENT '本次 token 换取时间戳（毫秒）',
  `last_error_code`   varchar(32)     NOT NULL DEFAULT '' COMMENT '最近一次萤石错误码（如 10002 / 10030）',
  `last_error_msg`    varchar(500)    NOT NULL DEFAULT '' COMMENT '最近一次错误描述（后端记录，前端只读展示）',
  `last_sync_time`    datetime        DEFAULT NULL COMMENT '最近一次成功拉取设备 / 通道的时间',
  `remark`            varchar(500)    NOT NULL DEFAULT '' COMMENT '备注',
  `created_at`        datetime        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `updated_at`        datetime        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_app_key` (`app_key`),
  KEY `idx_enabled` (`enabled`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='萤石云账号凭证表（凭证密文 + token 缓存）';
