-- ----------------------------------------------------------------------------
-- 萤石云操作日志兜底：本地待补报表（log_operate_pending）
--
-- 背景：
--   操作日志的事实源在 Iot-User-Service 的 log_operate 表，Core 组装好日志行后异步
--   POST /api/v1.0/internal/log/add 落库。用户服务重启、网络抖动或请求超时时，日志会丢。
--
-- 本表作用：
--   与 iot-user-server.log_operate **同结构**（列名 / 类型 / 长度完全一致），
--   只存"上报用户服务失败"的行；后台补报任务每 30s 按 Id 升序重发，成功后立即删除。
--   正常链路本表始终为空，不会无限增长；单表最多保留 5000 条，超出后新日志直接丢弃并打 ERROR。
--
-- 注意：
--   1. 本表不是日志查询源，前端日志页只查用户服务的 log_operate，不要从这里读。
--   2. 表结构必须与 internal/repo/mysql/schema.go 的 expectTableRules 完全一致，
--      否则 Core 启动时的结构比对会失败并 panic（程序不自动建表）。
--
-- 执行：mysql -u root -p iot-core-server < deploy/migrate_log_pending.sql
-- ----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS `log_operate_pending` (
  `Id`          int unsigned NOT NULL AUTO_INCREMENT,
  `Type`        varchar(20)  NOT NULL COMMENT '操作对象：all/log/account/system/media/scada/ezviz',
  `Operate`     varchar(20)  NOT NULL COMMENT '操作方式：add/del/update/query/login/logout',
  `Operator`    varchar(64)  NOT NULL COMMENT '操作人：user:1',
  `Content`     text COMMENT '详情 JSON（NULL=无详情）',
  `Create_Time` datetime     NOT NULL COMMENT '事件时间（补报时保持原值，不取补报时间）',
  `Ip`          varchar(45)  NOT NULL COMMENT '来源 IP（兼容 IPv6）',
  PRIMARY KEY (`Id`),
  KEY `idx_type` (`Type`),
  KEY `idx_operate` (`Operate`),
  KEY `idx_operator` (`Operator`),
  KEY `idx_create_time` (`Create_Time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='操作日志本地待补报表（上报用户服务失败时的兜底队列）';
