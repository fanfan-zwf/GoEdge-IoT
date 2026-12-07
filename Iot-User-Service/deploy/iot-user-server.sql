-- ============================================================================
-- Iot-User-Service 部署初始化脚本（建表 + 最小种子数据）
-- ----------------------------------------------------------------------------
-- 职责：用户与权限中心 —— 登录认证、登录用户、RBAC 权限、操作日志。
--       程序启动时 schema.go 仅【只读比对】表结构，不建表、不加列、不改表；
--       缺表/缺列/类型/默认值任一不符即 panic。因此本脚本是运行的硬前提。
--
-- 用法：
--   mysql -u root -p < deploy/iot-user-server.sql
--   或在客户端里整文件执行。脚本对已存在的库/表幂等（IF NOT EXISTS + 唯一键
--   ON DUPLICATE KEY UPDATE），可安全重复执行。
--
-- 默认账号：用户名 admin / 密码 admin123（Login_Pwd_Hash 为 bcrypt(cost=10)）。
--   ⚠️ 上生产务必立即用 config/user/update 接口改密，或重新生成哈希替换本行。
--   admin(id=1) 绑定 super_admin(role id=1)，super_admin 拥有全部权限条目，
--   走真实 RBAC 判定链路（无超管旁路）。
--
-- 与 Core 的关系：Core 通过 /api/v1.0/internal/* 内部接口做令牌校验、权限判定
-- 与操作日志落库；Core 自身不再持有 user_account / RBAC / log_operate 表。
-- ============================================================================

CREATE DATABASE IF NOT EXISTS `iot-user-server`
  DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
USE `iot-user-server`;

SET NAMES utf8mb4;

-- ----------------------------------------------------------------------------
-- §A 建表（7 张，逐列对齐 internal/repo/mysql/schema.go 的 expectTableRules）
-- ----------------------------------------------------------------------------

-- 网页登录用户（账号密码），供 F-User-accountToken 通路使用
CREATE TABLE IF NOT EXISTS `user_account` (
  `Id` int unsigned NOT NULL AUTO_INCREMENT,
  `Access_Key` varchar(64) NOT NULL COMMENT '登录用户名（唯一）',
  `Login_Pwd_Hash` varchar(100) NOT NULL COMMENT 'bcrypt 登录密码哈希',
  `Enable` tinyint NOT NULL DEFAULT '1' COMMENT '1=启用 0=禁用',
  `Expire_At` datetime DEFAULT NULL COMMENT '到期时间，NULL=永不过期',
  `Access_Token_TTL` varchar(32) NOT NULL DEFAULT '15m0s' COMMENT 'access 令牌时效（time.Duration 字符串）',
  `Refresh_Token_TTL` varchar(32) NOT NULL DEFAULT '168h0m0s' COMMENT 'refresh 令牌时效（time.Duration 字符串）',
  `Create_Time` datetime NOT NULL COMMENT '创建时间（Go 写入）',
  `Update_Time` datetime NOT NULL COMMENT '更新时间（Go 写入）',
  PRIMARY KEY (`Id`),
  UNIQUE KEY `uk_access_key` (`Access_Key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='网页登录用户账号表（F-User-accountToken 通路）';

-- 操作日志（登录 + 增删改审计），Type(对象)+Operate(方式) 两维度区分事件
CREATE TABLE IF NOT EXISTS `log_operate` (
  `Id` int unsigned NOT NULL AUTO_INCREMENT,
  `Type` varchar(20) NOT NULL COMMENT '操作对象：all/log/account/system/media/scada',
  `Operate` varchar(20) NOT NULL COMMENT '操作方式：add/del/update/query/login/logout',
  `Operator` varchar(64) NOT NULL COMMENT '操作人：user:1',
  `Content` text COMMENT '详情 JSON（NULL=无详情）',
  `Create_Time` datetime NOT NULL COMMENT '时间戳（Go 写入）',
  `Ip` varchar(45) NOT NULL COMMENT '来源 IP（兼容 IPv6）',
  PRIMARY KEY (`Id`),
  KEY `idx_type` (`Type`),
  KEY `idx_operate` (`Operate`),
  KEY `idx_operator` (`Operator`),
  KEY `idx_create_time` (`Create_Time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='操作日志表（登录+增删改审计）';

-- 权限主表（全局权限字典）：以类 MQTT 主题 topic_key 标识资源权限
CREATE TABLE IF NOT EXISTS `t_permission` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `perm_code` varchar(64) NOT NULL COMMENT '权限编码，唯一',
  `topic_key` varchar(255) NOT NULL COMMENT '类 MQTT 主题路径，斜杠分段，支持单层 + 与尾部 #',
  `match_sort` int NOT NULL DEFAULT '0' COMMENT '匹配优先级，数字越小优先级越高',
  `effect` tinyint NOT NULL DEFAULT '1' COMMENT '效果：1允许allow 0拒绝deny',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '说明描述',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '启用标记：1启用 0禁用',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_permission_code` (`perm_code`),
  KEY `idx_permission_topic` (`topic_key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='权限主表（全局权限字典）：topic_key 为接口路径主题，effect 允许/拒绝，match_sort 控制优先级';

-- 业务角色表
CREATE TABLE IF NOT EXISTS `t_biz_role` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `role_code` varchar(64) NOT NULL COMMENT '角色编码，唯一',
  `role_name` varchar(128) NOT NULL DEFAULT '' COMMENT '角色名称',
  `sort` int NOT NULL DEFAULT '0' COMMENT '排序，数字越小优先级越高',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '状态：1启用 0禁用',
  `remark` varchar(255) NOT NULL DEFAULT '' COMMENT '备注',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '更新时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_biz_role_code` (`role_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='业务角色表：经 t_role_permission.role_type=1 关联到全局权限主表';

-- 角色-权限关联表：role_type(恒 1 业务)+role_id 定位角色，perm_id→t_permission.id
CREATE TABLE IF NOT EXISTS `t_role_permission` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `role_type` tinyint NOT NULL COMMENT '角色类型：1=业务角色（核心服务仅此一类）',
  `role_id` bigint unsigned NOT NULL COMMENT '对应业务角色 id（t_biz_role.id）',
  `perm_id` bigint unsigned NOT NULL COMMENT '关联权限主表 id（t_permission.id）',
  `is_enabled` tinyint NOT NULL DEFAULT '1' COMMENT '启用标记：1启用 0禁用',
  `expire_at` datetime DEFAULT NULL COMMENT '有效期，NULL=长期有效',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_role_permission` (`role_type`,`role_id`,`perm_id`),
  KEY `idx_role_permission_perm` (`perm_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='角色-权限关联表：唯一(role_type,role_id,perm_id)';

-- 直接授权表（预留）：绕过角色直接把权限授予主体
CREATE TABLE IF NOT EXISTS `t_direct_permission` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `subject_type` tinyint NOT NULL COMMENT '主体类型：1=业务用户（核心服务仅此一类）',
  `subject_id` bigint unsigned NOT NULL COMMENT '主体 id（user_account.Id）',
  `perm_id` bigint unsigned NOT NULL COMMENT '关联权限主表 id（t_permission.id）',
  `is_enabled` tinyint NOT NULL DEFAULT '1' COMMENT '启用标记：1启用 0禁用',
  `expire_at` datetime DEFAULT NULL COMMENT '有效期，NULL=长期有效',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_direct_permission` (`subject_type`,`subject_id`,`perm_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='直接授权表（预留）：唯一(subject_type,subject_id,perm_id)';

-- 业务用户-角色关联表
CREATE TABLE IF NOT EXISTS `t_biz_user_role` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT '主键，自增',
  `user_id` bigint unsigned NOT NULL COMMENT '关联业务用户 id（user_account.Id）',
  `role_id` bigint unsigned NOT NULL COMMENT '关联业务角色 id（t_biz_role.id）',
  `is_enabled` tinyint NOT NULL DEFAULT '1' COMMENT '是否启用：1启用 0禁用',
  `expire_at` datetime DEFAULT NULL COMMENT '有效期，NULL=长期有效',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_biz_user_role` (`user_id`,`role_id`),
  KEY `idx_biz_user_role_role` (`role_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='业务用户-角色关联表：唯一(user_id,role_id)';

-- ----------------------------------------------------------------------------
-- §B 权限字典种子（78 条，覆盖平台全部业务接口；id 从 1 连续）
--     topic_key = 请求路径去掉 ApiPrefix(/api/v1.0) 后的资源主题，
--     与 handler/rbac.go 的 resourceTopic() 口径一致。
--     登录/登出/刷新为免鉴权路径，不建权限。
-- ----------------------------------------------------------------------------
INSERT INTO `t_permission` (`id`,`perm_code`,`topic_key`,`match_sort`,`effect`,`remark`,`status`) VALUES
  (1 ,'config:user:query'          ,'/config/user/query'          ,0,1,'查询用户账号列表'        ,1),
  (2 ,'config:user:count'          ,'/config/user/count'          ,0,1,'统计用户账号数量'        ,1),
  (3 ,'config:user:add'            ,'/config/user/add'            ,0,1,'新增用户账号'            ,1),
  (4 ,'config:user:update'         ,'/config/user/update'         ,0,1,'修改用户账号'            ,1),
  (5 ,'config:user:del'            ,'/config/user/del'            ,0,1,'删除用户账号'            ,1),
  (6 ,'config:rbac:role:query'     ,'/config/rbac/role/query'     ,0,1,'查询角色列表'            ,1),
  (7 ,'config:rbac:role:count'     ,'/config/rbac/role/count'     ,0,1,'统计角色数量'            ,1),
  (8 ,'config:rbac:role:add'       ,'/config/rbac/role/add'       ,0,1,'新增角色'                ,1),
  (9 ,'config:rbac:role:update'    ,'/config/rbac/role/update'    ,0,1,'修改角色'                ,1),
  (10,'config:rbac:role:del'       ,'/config/rbac/role/del'       ,0,1,'删除角色'                ,1),
  (11,'config:rbac:perm:query'     ,'/config/rbac/perm/query'     ,0,1,'查询权限字典列表'        ,1),
  (12,'config:rbac:perm:count'     ,'/config/rbac/perm/count'     ,0,1,'统计权限字典数量'        ,1),
  (13,'config:rbac:perm:add'       ,'/config/rbac/perm/add'       ,0,1,'新增权限字典项'          ,1),
  (14,'config:rbac:perm:update'    ,'/config/rbac/perm/update'    ,0,1,'修改权限字典项'          ,1),
  (15,'config:rbac:perm:del'       ,'/config/rbac/perm/del'       ,0,1,'删除权限字典项'          ,1),
  (16,'config:rbac:role:perms'     ,'/config/rbac/role/perms'     ,0,1,'读取角色已授予的权限'    ,1),
  (17,'config:rbac:role:perms:set' ,'/config/rbac/role/perms/set' ,0,1,'设置角色权限'            ,1),
  (18,'config:rbac:subject:roles'  ,'/config/rbac/subject/roles'  ,0,1,'读取主体已绑定的角色'    ,1),
  (19,'config:rbac:subject:roles:set','/config/rbac/subject/roles/set',0,1,'设置主体角色绑定'    ,1),
  (20,'config:rbac:subject:perms'  ,'/config/rbac/subject/perms'  ,0,1,'读取主体的直接权限'      ,1),
  (21,'config:rbac:subject:perms:set','/config/rbac/subject/perms/set',0,1,'设置主体直接权限'    ,1),
  (22,'config:log:query'           ,'/config/log/query'           ,0,1,'查询操作/登录日志'       ,1),
  (23,'config:log:count'           ,'/config/log/count'           ,0,1,'统计日志数量'            ,1),
  (24,'config:log:del'             ,'/config/log/del'             ,0,1,'清理日志'                ,1),
  -- 媒体管理（RustFS 对象存储）：add 只签发直传地址，url 签发直读地址，
  -- 拿到 url 即能读受管前缀下的任意对象，因此与 query 分开授权。
  (25,'config:media:query'         ,'/config/media/query'         ,0,1,'浏览媒体文件'            ,1),
  (26,'config:media:add'           ,'/config/media/add'           ,0,1,'上传媒体文件'            ,1),
  (27,'config:media:url'           ,'/config/media/url'           ,0,1,'获取媒体读取地址'        ,1),
  (28,'config:media:del'           ,'/config/media/del'           ,0,1,'删除媒体文件'            ,1),
  -- 组态 v2（设计文档 §7）：项目 / 画面 / 采集器代理。
  -- 内容读写（save）与生效（publish/offline/rollback）分开授权；
  -- collector:list/token 是运行时直连采集器的入口，token 能签发短时令牌，单独授权。
  (29,'scada:project:list'        ,'/config/scada/project/list'   ,0,1,'查询项目列表'            ,1),
  (30,'scada:project:save'        ,'/config/scada/project/save'   ,0,1,'新增/修改项目'            ,1),
  (31,'scada:project:del'         ,'/config/scada/project/del'    ,0,1,'删除项目'                ,1),
  (32,'scada:scene:list'          ,'/config/scada/scene/list'     ,0,1,'查询画面列表'            ,1),
  (33,'scada:scene:published'     ,'/config/scada/scene/published',0,1,'查询已发布画面（运行页下拉）',1),
  (34,'scada:scene:content'       ,'/config/scada/scene/content'  ,0,1,'取画面内容（SVG+绑定）'  ,1),
  (35,'scada:scene:save'          ,'/config/scada/scene/save'     ,0,1,'保存画面（SVG+绑定）'    ,1),
  (36,'scada:scene:copy'          ,'/config/scada/scene/copy'     ,0,1,'复制画面'                ,1),
  (37,'scada:scene:del'           ,'/config/scada/scene/del'      ,0,1,'删除画面'                ,1),
  (38,'scada:scene:publish'       ,'/config/scada/scene/publish'  ,0,1,'发布画面'                ,1),
  (39,'scada:scene:offline'       ,'/config/scada/scene/offline'  ,0,1,'下线画面'                ,1),
  (40,'scada:scene:versions'      ,'/config/scada/scene/versions' ,0,1,'查询画面版本历史'        ,1),
  (41,'scada:scene:rollback'      ,'/config/scada/scene/rollback' ,0,1,'回滚到历史版本'          ,1),
  (42,'scada:collector:list'      ,'/config/scada/collector/list' ,0,1,'查询采集服务实例列表'    ,1),
  (43,'scada:collector:token'     ,'/config/scada/collector/token',0,1,'获取采集服务访问令牌'    ,1),
  (44,'scada:collector:query'     ,'/config/scada/collector/query',0,1,'查询采集服务实例(含脱敏)',1),
  (45,'scada:collector:add'       ,'/config/scada/collector/add'  ,0,1,'新增采集服务实例'        ,1),
  (46,'scada:collector:update'    ,'/config/scada/collector/update',0,1,'修改采集服务实例'        ,1),
  (47,'scada:collector:del'       ,'/config/scada/collector/del'  ,0,1,'删除采集服务实例'        ,1),
  (48,'scada:collector:test'      ,'/config/scada/collector/test' ,0,1,'测试采集服务连接/鉴权'   ,1),
  -- 天地图组态（map_scene / map_overlay）：地图是独立资源，与画面管理解耦。
  -- overlays / overlays:all 分开授权；token 能下发浏览器 tk，单独登记。
  (49,'scada:map:list'            ,'/config/scada/map/list'           ,0,1,'查询地图列表'              ,1),
  (50,'scada:map:get'             ,'/config/scada/map/get'            ,0,1,'取地图配置'                ,1),
  (51,'scada:map:save'            ,'/config/scada/map/save'           ,0,1,'新建/保存地图'             ,1),
  (52,'scada:map:del'             ,'/config/scada/map/del'            ,0,1,'删除地图'                  ,1),
  (53,'scada:map:publish'         ,'/config/scada/map/publish'        ,0,1,'发布地图'                  ,1),
  (54,'scada:map:offline'         ,'/config/scada/map/offline'        ,0,1,'下线地图'                  ,1),
  (55,'scada:map:published'       ,'/config/scada/map/published'      ,0,1,'查询已发布地图（运行页下拉）',1),
  (56,'scada:map:token'           ,'/config/scada/map/token'          ,0,1,'获取天地图浏览器 tk'       ,1),
  (57,'scada:map:overlays'        ,'/config/scada/map/overlays'       ,0,1,'视口查询覆盖物（运行页）'  ,1),
  (58,'scada:map:overlays:all'    ,'/config/scada/map/overlays/all'   ,0,1,'全量查询覆盖物（编辑器）'  ,1),
  (59,'scada:map:overlay:get'     ,'/config/scada/map/overlay/get'    ,0,1,'取单个覆盖物'              ,1),
  (60,'scada:map:overlay:save'    ,'/config/scada/map/overlay/save'   ,0,1,'保存覆盖物（含绑定）'      ,1),
  (61,'scada:map:overlay:del'     ,'/config/scada/map/overlay/del'    ,0,1,'删除覆盖物'                ,1),
  (62,'scada:map:overlay:validate','/config/scada/map/overlay/validate',0,1,'保存前校验覆盖物'          ,1),
  (63,'scada:map:overlay:search'  ,'/config/scada/map/overlay/search' ,0,1,'按 TAG 反查覆盖物'         ,1),
  -- 萤石云视频接入（设计文档 §10）：账号管理与取树 / 取流 / 云台分开授权；
  -- account/save 能写入 appSecret，account/list 不回 secret / token，故拆成独立主题。
  (64,'ezviz:account:list'      ,'/config/ezviz/account/list'   ,0,1,'查询萤石账号列表'          ,1),
  (65,'ezviz:account:save'      ,'/config/ezviz/account/save'   ,0,1,'新增/修改萤石账号'         ,1),
  (66,'ezviz:account:del'       ,'/config/ezviz/account/del'    ,0,1,'删除萤石账号'              ,1),
  (67,'ezviz:account:status'    ,'/config/ezviz/account/status' ,0,1,'启用/停用萤石账号'         ,1),
  (68,'ezviz:account:test'      ,'/config/ezviz/account/test'   ,0,1,'测试萤石账号连接'          ,1),
  (69,'ezviz:tree'              ,'/config/ezviz/tree'           ,0,1,'查询萤石设备通道树'        ,1),
  (70,'ezviz:device:channels'   ,'/config/ezviz/device/channels',0,1,'查询设备通道列表（懒加载）' ,1),
  (71,'ezviz:play'              ,'/config/ezviz/play'           ,0,1,'获取萤石播放参数'          ,1),
  (72,'ezviz:ptz:control'       ,'/config/ezviz/ptz/control'    ,0,1,'萤石云台 / 变焦控制'       ,1),
  -- AI 智能问答（设计文档《组态平台AI智能问答与微调闭环设计文档》§9）：
  -- 由独立的 Iot-AI-Service(8106) 提供，主题与 AI 服务的路由一一对应；
  -- 服务间令牌校验仍由本服务 /internal/auth/check 判定，AI 服务自身不做 RBAC。
  (73,'ai:chat'                  ,'/ai/chat/#'                  ,0,1,'发起 AI 问答（SSE 流式，含后台续传/停止）',1),
  (74,'ai:conversation:query'    ,'/ai/conversation/query'      ,0,1,'查询本人会话列表'         ,1),
  (75,'ai:conversation:messages' ,'/ai/conversation/messages'   ,0,1,'读取本人会话消息'         ,1),
  (76,'ai:conversation:del'      ,'/ai/conversation/del'        ,0,1,'删除本人会话'             ,1),
  (77,'ai:feedback:add'          ,'/ai/feedback/add'            ,0,1,'提交回答反馈'             ,1),
  (78,'ai:status'                ,'/ai/status'                  ,0,1,'查询 AI 服务状态'          ,1),
  (79,'ai:chart'                 ,'/ai/tool/series'             ,0,1,'AI-取图表数据'             ,1),
  (80,'ai:conversation:fork'     ,'/ai/conversation/fork'       ,0,1,'在新对话中继续（复制最近 3 轮）',1),
  (81,'ai:conversation:share'    ,'/ai/conversation/share/#'    ,0,1,'生成/取消会话分享（含过期时间）',1)
ON DUPLICATE KEY UPDATE
  `topic_key`=VALUES(`topic_key`), `effect`=VALUES(`effect`),
  `remark`=VALUES(`remark`), `status`=VALUES(`status`);

-- ----------------------------------------------------------------------------
-- §C 超管引导（全部幂等）
-- ----------------------------------------------------------------------------

-- 1) super_admin 角色（显式 id=1）
INSERT INTO `t_biz_role` (`id`,`role_code`,`role_name`,`sort`,`status`,`remark`) VALUES
  (1,'super_admin','超级管理员',0,1,'内置：拥有权限字典全部主题')
ON DUPLICATE KEY UPDATE
  `role_name`=VALUES(`role_name`), `status`=VALUES(`status`), `remark`=VALUES(`remark`);

-- 2) super_admin 绑定全部启用的权限条目（动态取，不硬编码条数）
INSERT INTO `t_role_permission` (`role_type`,`role_id`,`perm_id`)
SELECT 1, 1, p.`id` FROM `t_permission` p WHERE p.`status`=1 AND p.`effect`=1
ON DUPLICATE KEY UPDATE `is_enabled`=1;

-- 3) admin 用户（id=1，密码 admin123 的 bcrypt 哈希）
INSERT INTO `user_account`
  (`Id`,`Access_Key`,`Login_Pwd_Hash`,`Enable`,`Expire_At`,`Access_Token_TTL`,`Refresh_Token_TTL`,`Create_Time`,`Update_Time`) VALUES
  (1,'admin','$2a$10$nUNBsRkpDxww092h/ZwUEO5PgvrVWBeTN0biAEdBl001dVNWhVlnq',1,NULL,'15m0s','168h0m0s',NOW(),NOW())
ON DUPLICATE KEY UPDATE `Login_Pwd_Hash`=VALUES(`Login_Pwd_Hash`), `Enable`=VALUES(`Enable`);

-- 4) admin(id=1) 绑定 super_admin 角色
INSERT INTO `t_biz_user_role` (`user_id`,`role_id`) VALUES (1,1)
ON DUPLICATE KEY UPDATE `is_enabled`=1;

-- ----------------------------------------------------------------------------
-- §D 校验（可选）：执行后可手动确认种子是否到位
-- ----------------------------------------------------------------------------
-- SELECT COUNT(*) AS perms_enabled FROM `t_permission` WHERE `status`=1;          -- 期望 78
-- SELECT COUNT(*) AS super_grants FROM `t_role_permission` WHERE `role_id`=1;     -- 期望 78
-- SELECT COUNT(*) AS tables_ready FROM information_schema.TABLES
--   WHERE TABLE_SCHEMA='iot-user-server';                                      -- 期望 7
-- SELECT `Id`,`Access_Key`,`Enable` FROM `user_account` WHERE `Id`=1;            -- 期望 admin
-- SELECT * FROM `t_biz_user_role` WHERE `user_id`=1;                              -- 期望绑定 role_id=1
