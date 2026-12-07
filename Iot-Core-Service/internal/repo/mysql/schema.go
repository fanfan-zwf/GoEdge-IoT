/*
* 日期: 2026.3.21 PM10:11
* 作者: 范范zwf
* 作用: mysql 检查表结构
 */

package mysql

import (
	"database/sql"
	"fmt"
	"log"
	"strings"

	_ "github.com/go-sql-driver/mysql"
)

// ---------------------- 1. 字段级别配置 ----------------------
type ColumnRule struct {
	ColumnName   string // 字段名
	ColumnType   string // 字段类型（如 int(11)、varchar(255)、int unsigned）
	IsAutoInc    bool   // 是否自增（程序预期）
	IsRequired   bool   // 是否非空
	IsPrimaryKey bool   // 是否主键（自增字段必须设为 true）
	IsIndex      bool   // 预期有普通索引（仅作结构声明，程序不建表也不校验索引，索引由部署 SQL 保证）
	IsUnique     bool   // 预期有唯一索引（同上，仅作声明；复合唯一键无法在此表达，见各表注释）
	DefaultValue string // 默认值规则：
	// - ""        ：无默认值（可空字段→数据库默认 NULL；非空字段→必须传值）
	// - "任意字符串"：字符串默认值（代码自动加单引号）
	// - "0"/"123" ：数值默认值
	// - "CURRENT_TIMESTAMP"：时间默认值
}

// ---------------------- 2. 表级别配置 ----------------------
type TableRule struct {
	TableName string // 数据库表名（推荐小写，避免和关键字冲突）
	// TableComment string       // 表注释（写入数据库）
	Columns []ColumnRule // 字段列表
}

// ---------------------- 3. 程序预期的表规则（比对基准）----------------------
// 这里只声明“程序运行所需的表与列”，启动时与目标库逐项比对；
// 表结构本身由部署时导入的 SQL 创建，程序不建表、不加列、不改表。
// 新增接口用到新表/新列时，必须同步补到本处，否则部署库缺失会直接报结构差异。
// 2026.12 拆分用户服务后，本服务只保留 10 张业务表：组态 3 表（project / scene / scene_version）
// + 3D 派生索引 2 表（scene_3d_node / scene_3d_model）+ 采集服务实例（t_collector）
// + 媒体对象元数据（t_media_object）+ 天地图 2 表（map_scene / map_overlay）
// + 萤石云账号凭证（ezviz_account，2026.12.07 新增）
// + 操作日志本地待补报（log_operate_pending，2026.12.07 新增）。
// 登录用户 / RBAC / 操作日志共 7 张表（user_account、log_operate、t_permission、t_biz_role、
// t_role_permission、t_direct_permission、t_biz_user_role）已迁到 Iot-User-Service
// （iot-user-server 库）并已从本库删除，本服务不再比对。
// 采集器的 APP_Config / Drive_Config / Point_Config / tag_tree / Alarm_* / History_Config /
// api_key / t_api_role / t_api_client_role 等业务与 AK/SK 表在此均不适用，已移除。
var expectTableRules = []TableRule{
	{
		// ==================== 组态平台 v2（3 张表，列名全小写）====================
		// 依据《组态平台设计文档 v2.0》第 6 章：画面载体是标准 SVG XML（svg_xml），
		// 绑定关系是独立 JSON（binding_json），两者与画布参数一起直接存 MySQL，不再走对象存储。
		// 时间列统一用 created_at / updated_at（文档口径），接口回参时格式化为
		// "YYYY-MM-DD HH:mm:ss" 并改名为 createTime / updateTime，与前端契约一致。
		// deleted 列按文档保留（0 未删 1 已删）；当前实现是物理删除，保留该列为了后续切软删。
		// varchar NOT NULL DEFAULT '' 的列一律不写 DefaultValue：information_schema 对空串
		// 默认值的表示随版本浮动，非空列缺省即视为匹配（沿用 t_permission.remark 的既有写法）。
		TableName: "project", // 项目：画面的顶层分组
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "project_code", ColumnType: "varchar(64)", IsRequired: true, IsUnique: true}, // 项目编码，唯一，建立后不可改
			{ColumnName: "project_name", ColumnType: "varchar(128)", IsRequired: true},
			{ColumnName: "description", ColumnType: "varchar(500)", IsRequired: true},
			{ColumnName: "sort", ColumnType: "int", IsRequired: true, DefaultValue: "0"}, // 排序，小在前
			{ColumnName: "created_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "updated_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"}, // 库上带 ON UPDATE CURRENT_TIMESTAMP，不比对该属性
			{ColumnName: "deleted", ColumnType: "tinyint", IsRequired: true, DefaultValue: "0"},
		},
	}, {
		// 画面表：svg_xml 是 2D 画面唯一真相，binding_json 是绑定配置；两列都是大文本，
		// 用 MEDIUMTEXT（16MB 上限）。stage_width/height/bg_color 与 binding 里的坐标一一对应。
		// 3D 是同一张表的新类型（scene_type=2d|3d|hybrid）：3D 主文档存 doc_json，svg_xml 写空串占位；
		// 2D 不双写 doc_json，接口层组装成同构 doc 对象（见 deploy/migrate_scada_3d.sql 口径）。
		TableName: "scene",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "project_id", ColumnType: "bigint unsigned", IsRequired: true, IsIndex: true}, // 关联 project.id
			{ColumnName: "scene_code", ColumnType: "varchar(64)", IsRequired: true, IsUnique: true},    // 画面编码，运行时按此访问；建立后不可改
			{ColumnName: "scene_name", ColumnType: "varchar(128)", IsRequired: true},
			{ColumnName: "scene_type", ColumnType: "varchar(16)", IsRequired: true, DefaultValue: "2d"}, // 2d | 3d | hybrid
			{ColumnName: "stage_width", ColumnType: "int", IsRequired: true, DefaultValue: "1920"},
			{ColumnName: "stage_height", ColumnType: "int", IsRequired: true, DefaultValue: "1080"},
			{ColumnName: "bg_color", ColumnType: "varchar(16)", IsRequired: true, DefaultValue: "#ffffff"},
			{ColumnName: "svg_xml", ColumnType: "mediumtext", IsRequired: true},                   // 标准 SVG XML 文本（3D 画面为空串）
			{ColumnName: "binding_json", ColumnType: "mediumtext", IsRequired: true},              // 绑定配置 JSON 文本
			{ColumnName: "doc_json", ColumnType: "mediumtext"},                                    // 3D 主文档 JSON；2D 为空
			{ColumnName: "model_manifest", ColumnType: "json"},                                    // 3D 模型清单；可空
			{ColumnName: "node_count", ColumnType: "int", IsRequired: true, DefaultValue: "0"},    // 3D 节点数（列表页展示）
			{ColumnName: "binding_count", ColumnType: "int", IsRequired: true, DefaultValue: "0"}, // 绑定条数（列表页展示）
			{ColumnName: "thumbnail_url", ColumnType: "varchar(500)", IsRequired: true},
			{ColumnName: "status", ColumnType: "varchar(16)", IsRequired: true, DefaultValue: "draft"}, // draft/published/offline
			{ColumnName: "version_no", ColumnType: "int", IsRequired: true, DefaultValue: "1"},         // 当前版本号，从 1 递增；0=从未保存
			{ColumnName: "sort", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "created_by", ColumnType: "varchar(64)", IsRequired: true}, // 操作人 access_key（本项目账号体系以它为用户标识）
			{ColumnName: "updated_by", ColumnType: "varchar(64)", IsRequired: true},
			{ColumnName: "published_at", ColumnType: "datetime"}, // NULL=从未发布
			{ColumnName: "created_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "updated_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "deleted", ColumnType: "tinyint", IsRequired: true, DefaultValue: "0"},
		},
	}, {
		// 版本流水：每次保存写一条快照（含正文），回滚就是把旧版本正文复制回 scene 并再记一条。
		// 唯一键 (scene_id, version_no) 是复合唯一键，本处只能声明单列属性，由部署 SQL 保证。
		TableName: "scene_version",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "scene_id", ColumnType: "bigint unsigned", IsRequired: true, IsIndex: true}, // 关联 scene.id
			{ColumnName: "version_no", ColumnType: "int", IsRequired: true},
			{ColumnName: "svg_xml", ColumnType: "mediumtext", IsRequired: true},
			{ColumnName: "binding_json", ColumnType: "mediumtext", IsRequired: true},
			{ColumnName: "doc_json", ColumnType: "mediumtext"}, // 3D 主文档快照；2D 为空
			{ColumnName: "snapshot_meta", ColumnType: "json"},  // 画布参数/图元数/绑定数等摘要；可空
			{ColumnName: "change_note", ColumnType: "varchar(255)", IsRequired: true},
			{ColumnName: "created_by", ColumnType: "varchar(64)", IsRequired: true},
			{ColumnName: "created_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	}, {
		// ==================== 采集服务实例（从 config.yaml 的 COLLECTORS 段迁入库）====================
		// collector_key 是业务标识：被画面 tag 的 `[采集器]` 前缀引用、被 Redis 令牌池 key 用（取代原 COLLECTORS[].id）。
		// access_key/secret_key 仅后端使用，列表与操作日志一律脱敏，绝不下发前端。
		// base_url/ws_url 是浏览器可达地址；TTL 用 time.Duration 字符串存（仿 user_account 的 *_Token_TTL）。
		// varchar NOT NULL DEFAULT '' 的列一律不写 DefaultValue（information_schema 空串默认值表示随版本浮动）。
		TableName: "t_collector",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "collector_key", ColumnType: "varchar(64)", IsRequired: true, IsUnique: true}, // 实例标识，唯一
			{ColumnName: "name", ColumnType: "varchar(128)", IsRequired: true},
			{ColumnName: "base_url", ColumnType: "varchar(255)", IsRequired: true},   // 浏览器可达 HTTP
			{ColumnName: "ws_url", ColumnType: "varchar(255)", IsRequired: true},     // 浏览器可达 WS，空则由 base 推导
			{ColumnName: "access_key", ColumnType: "varchar(128)", IsRequired: true}, // HMAC AK，仅后端
			{ColumnName: "secret_key", ColumnType: "varchar(255)", IsRequired: true}, // HMAC SK，仅后端、脱敏
			{ColumnName: "access_ttl", ColumnType: "varchar(32)", IsRequired: true, DefaultValue: "15m0s"},
			{ColumnName: "refresh_ttl", ColumnType: "varchar(32)", IsRequired: true, DefaultValue: "168h0m0s"},
			{ColumnName: "timeout", ColumnType: "varchar(32)", IsRequired: true, DefaultValue: "10s"},
			{ColumnName: "status", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"}, // 1启用 0停用
			{ColumnName: "remark", ColumnType: "varchar(255)", IsRequired: true},
			{ColumnName: "create_time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "update_time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	}, {
		// ==================== 媒体对象元数据（对象存储路径映射）====================
		// 桶是文件内容的唯一事实源，本表是用于列表 / 目录树 / 排序的索引：查询只读本表，不扫桶。
		// Key 存完整对象 key（含受管根前缀）；Dir 是所在目录前缀（根为空串、其余以 / 结尾），
		// 分层浏览只需 WHERE Dir=?；Status 1=已就绪 0=待上传（列表只返回已就绪）。
		// 复合唯一键与索引（uk_media_key / idx_media_dir / idx_media_name）由部署 SQL 保证。
		TableName: "t_media_object",
		Columns: []ColumnRule{
			{ColumnName: "Id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "Key", ColumnType: "varchar(768)", IsRequired: true, IsUnique: true}, // 完整对象 key
			{ColumnName: "Dir", ColumnType: "varchar(768)", IsRequired: true},                 // 所在目录前缀
			{ColumnName: "Name", ColumnType: "varchar(255)", IsRequired: true, IsIndex: true}, // 末段名称
			{ColumnName: "Size", ColumnType: "bigint", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "ContentType", ColumnType: "varchar(128)", IsRequired: true},
			{ColumnName: "IsDir", ColumnType: "tinyint", IsRequired: true, DefaultValue: "0"},  // 0文件 1目录
			{ColumnName: "Status", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"}, // 1已就绪 0待上传
			{ColumnName: "ETag", ColumnType: "varchar(64)", IsRequired: true},
			{ColumnName: "LastModified", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "Create_Time", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	}, {
		// ==================== 组态 3D 派生索引（2 张表，可从 scene.doc_json 全量重建）====================
		// 不存正文、不做唯一事实源：只为节点树、按模型检索、未绑定统计提供 SQL 查询能力。
		TableName: "scene_3d_node",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "scene_id", ColumnType: "bigint unsigned", IsRequired: true, IsIndex: true},
			{ColumnName: "node_id", ColumnType: "varchar(64)", IsRequired: true},                    // 与 glTF Object3D.name 一致
			{ColumnName: "model_id", ColumnType: "varchar(64)", IsRequired: true},                   // 所属模型标识
			{ColumnName: "title", ColumnType: "varchar(128)", IsRequired: true, IsIndex: true},      // 展示名
			{ColumnName: "kind", ColumnType: "varchar(16)", IsRequired: true, DefaultValue: "mesh"}, // group|mesh|light|camera|sprite|points|line
			{ColumnName: "node_group", ColumnType: "varchar(64)", IsRequired: true},                 // 业务分组
			{ColumnName: "visible", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},
			{ColumnName: "binding_count", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "created_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	}, {
		TableName: "scene_3d_model",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "scene_id", ColumnType: "bigint unsigned", IsRequired: true, IsIndex: true},
			{ColumnName: "model_id", ColumnType: "varchar(64)", IsRequired: true},
			{ColumnName: "title", ColumnType: "varchar(128)", IsRequired: true},
			{ColumnName: "file_url", ColumnType: "varchar(1024)", IsRequired: true}, // 对象存储 URL 或媒体库 key
			{ColumnName: "file_size", ColumnType: "bigint", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "compressed", ColumnType: "varchar(16)", IsRequired: true, DefaultValue: "none"}, // none|draco|meshopt
			{ColumnName: "triangle_count", ColumnType: "int", IsRequired: true, DefaultValue: "0"},        // 三角面数（交付质量指标）
			{ColumnName: "node_count", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "material_count", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "texture_count", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "bbox_json", ColumnType: "json"}, // 包围盒；可空
			{ColumnName: "created_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	}, {
		// ==================== 天地图组态（2 张表）====================
		// 依据《天地图组态平台设计文档》第 2 章：地图是独立资源，与 project / scene 解耦。
		// map_scene 存 MapOptions 与生命周期；map_overlay 一个覆盖物一行，绑定规则整段 JSON。
		// bbox / tag_list / binding_count / overlay_count 是派生字段，由后端保存时重算。
		// DECIMAL 默认值在 information_schema 中按列 scale 补零（如 "0.000000"），此处必须写全。
		TableName: "map_scene",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "map_code", ColumnType: "varchar(64)", IsRequired: true, IsUnique: true},
			{ColumnName: "map_name", ColumnType: "varchar(128)", IsRequired: true},
			{ColumnName: "project_name", ColumnType: "varchar(128)", IsRequired: true},
			{ColumnName: "tk", ColumnType: "varchar(128)", IsRequired: true},
			{ColumnName: "projection", ColumnType: "varchar(32)", IsRequired: true, DefaultValue: "EPSG:900913"},
			{ColumnName: "min_zoom", ColumnType: "tinyint", IsRequired: true, DefaultValue: "4"},
			{ColumnName: "max_zoom", ColumnType: "tinyint", IsRequired: true, DefaultValue: "18"},
			{ColumnName: "init_zoom", ColumnType: "tinyint", IsRequired: true, DefaultValue: "12"},
			{ColumnName: "center_lng", ColumnType: "decimal(10,6)", IsRequired: true, DefaultValue: "118.796000"},
			{ColumnName: "center_lat", ColumnType: "decimal(10,6)", IsRequired: true, DefaultValue: "32.058000"},
			{ColumnName: "max_bounds_west", ColumnType: "decimal(10,6)"},
			{ColumnName: "max_bounds_south", ColumnType: "decimal(10,6)"},
			{ColumnName: "max_bounds_east", ColumnType: "decimal(10,6)"},
			{ColumnName: "max_bounds_north", ColumnType: "decimal(10,6)"},
			{ColumnName: "base_map_type", ColumnType: "varchar(32)", IsRequired: true, DefaultValue: "TMAP_NORMAL_MAP"},
			{ColumnName: "map_style", ColumnType: "varchar(32)", IsRequired: true},
			{ColumnName: "config_json", ColumnType: "json"},
			{ColumnName: "thumbnail_url", ColumnType: "varchar(1024)", IsRequired: true},
			{ColumnName: "status", ColumnType: "varchar(16)", IsRequired: true, DefaultValue: "draft"},
			{ColumnName: "overlay_count", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "published_at", ColumnType: "datetime"},
			{ColumnName: "remark", ColumnType: "varchar(500)", IsRequired: true},
			{ColumnName: "created_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "updated_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "deleted", ColumnType: "tinyint", IsRequired: true, DefaultValue: "0"},
		},
	}, {
		TableName: "map_overlay",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "map_id", ColumnType: "bigint unsigned", IsRequired: true, IsIndex: true},
			{ColumnName: "overlay_key", ColumnType: "varchar(64)", IsRequired: true},
			{ColumnName: "overlay_type", ColumnType: "varchar(24)", IsRequired: true},
			{ColumnName: "overlay_name", ColumnType: "varchar(128)", IsRequired: true},
			{ColumnName: "group_name", ColumnType: "varchar(64)", IsRequired: true},
			{ColumnName: "display_zoom", ColumnType: "tinyint", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "min_zoom", ColumnType: "tinyint", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "max_zoom", ColumnType: "tinyint", IsRequired: true, DefaultValue: "22"},
			{ColumnName: "min_lng", ColumnType: "decimal(10,6)", IsRequired: true, DefaultValue: "0.000000"},
			{ColumnName: "max_lng", ColumnType: "decimal(10,6)", IsRequired: true, DefaultValue: "0.000000"},
			{ColumnName: "min_lat", ColumnType: "decimal(10,6)", IsRequired: true, DefaultValue: "0.000000"},
			{ColumnName: "max_lat", ColumnType: "decimal(10,6)", IsRequired: true, DefaultValue: "0.000000"},
			{ColumnName: "lng", ColumnType: "decimal(10,6)"},
			{ColumnName: "lat", ColumnType: "decimal(10,6)"},
			{ColumnName: "geom_json", ColumnType: "json", IsRequired: true},
			{ColumnName: "options_json", ColumnType: "json"},
			{ColumnName: "icon_json", ColumnType: "json"},
			{ColumnName: "style_json", ColumnType: "json"},
			{ColumnName: "events_json", ColumnType: "json"},
			{ColumnName: "info_window_json", ColumnType: "json"},
			{ColumnName: "bindings_json", ColumnType: "json"},
			{ColumnName: "tag_list", ColumnType: "varchar(2000)", IsRequired: true},
			{ColumnName: "binding_count", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "sort_order", ColumnType: "int", IsRequired: true, DefaultValue: "0"},
			{ColumnName: "visible", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"},
			{ColumnName: "remark", ColumnType: "varchar(500)", IsRequired: true},
			{ColumnName: "created_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "updated_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "deleted", ColumnType: "tinyint", IsRequired: true, DefaultValue: "0"},
		},
	}, {
		// ==================== 萤石云账号凭证（1 张表）====================
		// 依据《组态平台萤石云视频接入设计文档》第 4.2 节：只存账号配置与 token 缓存，
		// 设备 / 通道不建台账（运行时拉取 + 进程内短 TTL 缓存，故不建 ezviz_node_cache）。
		// app_secret_enc 是 AES-256-GCM 密文（base64(nonce||ciphertext)），明文只在本进程换取 token 时短暂存在；
		// access_token 仅后端使用，任何接口都不下发。
		// 唯一键 uk_app_key 与普通索引 idx_enabled 由 deploy/migrate_ezviz.sql 保证。
		TableName: "ezviz_account",
		Columns: []ColumnRule{
			{ColumnName: "id", ColumnType: "bigint unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "account_name", ColumnType: "varchar(100)", IsRequired: true},
			{ColumnName: "app_key", ColumnType: "varchar(128)", IsRequired: true, IsUnique: true},
			{ColumnName: "app_secret_enc", ColumnType: "varchar(512)", IsRequired: true}, // 密文，禁止明文
			{ColumnName: "platform_domain", ColumnType: "varchar(128)", IsRequired: true, DefaultValue: "https://open.ys7.com"},
			{ColumnName: "enabled", ColumnType: "tinyint", IsRequired: true, DefaultValue: "1"}, // 1 启用 0 停用
			{ColumnName: "access_token", ColumnType: "varchar(256)"},                            // 仅后端，可空
			{ColumnName: "token_expire_time", ColumnType: "bigint"},                             // 毫秒时间戳，可空
			{ColumnName: "token_obtain_time", ColumnType: "bigint"},                             // 毫秒时间戳，可空
			{ColumnName: "last_error_code", ColumnType: "varchar(32)", IsRequired: true},        // 空串无错误
			{ColumnName: "last_error_msg", ColumnType: "varchar(500)", IsRequired: true},
			{ColumnName: "last_sync_time", ColumnType: "datetime"}, // 可空：从未同步
			{ColumnName: "remark", ColumnType: "varchar(500)", IsRequired: true},
			{ColumnName: "created_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
			{ColumnName: "updated_at", ColumnType: "datetime", IsRequired: true, DefaultValue: "CURRENT_TIMESTAMP"},
		},
	},
	{
		// ==================== 操作日志本地待补报（1 张表）====================
		// 与 iot-user-server.log_operate 同结构：正常链路只写用户服务库，本表仅在
		// 上报失败（超时 / 用户服务宕机）时暂存，后台补报成功后立即删除，长期为空。
		// 因此本表不是日志查询源，前端日志页不读这里。
		// Type / Operate 与用户服务同为可读文本，故按 varchar(20) 校验。
		// 索引（idx_type / idx_operate / idx_operator / idx_create_time）由部署 SQL 保证。
		TableName: "log_operate_pending",
		Columns: []ColumnRule{
			{ColumnName: "Id", ColumnType: "int unsigned", IsAutoInc: true, IsRequired: true, IsPrimaryKey: true},
			{ColumnName: "Type", ColumnType: "varchar(20)", IsRequired: true},
			{ColumnName: "Operate", ColumnType: "varchar(20)", IsRequired: true},
			{ColumnName: "Operator", ColumnType: "varchar(64)", IsRequired: true},
			{ColumnName: "Content", ColumnType: "text"}, // 可空：NULL = 无详情
			{ColumnName: "Create_Time", ColumnType: "datetime", IsRequired: true},
			{ColumnName: "Ip", ColumnType: "varchar(45)", IsRequired: true},
		},
	},
}

// ---------------------- 4. 核心工具函数 ----------------------

// 1. 校验自增字段配置（提前拦截MySQL约束错误）
func validateAutoIncConfig(tableRule TableRule) error {
	autoIncCols := make([]string, 0)
	primaryKeyCols := make([]string, 0)

	// 统计自增字段和主键字段
	for _, col := range tableRule.Columns {
		if col.IsAutoInc {
			autoIncCols = append(autoIncCols, col.ColumnName)
		}
		if col.IsPrimaryKey {
			primaryKeyCols = append(primaryKeyCols, col.ColumnName)
		}
	}

	// 规则1：自增字段只能有一个
	if len(autoIncCols) > 1 {
		return fmt.Errorf("表[%s]配置了多个自增字段：%v（MySQL仅允许一个自增字段）", tableRule.TableName, autoIncCols)
	}

	// 规则2：自增字段必须设为主键
	if len(autoIncCols) == 1 && len(primaryKeyCols) == 0 {
		return fmt.Errorf("表[%s]自增字段[%s]未配置为主键（IsPrimaryKey=true）", tableRule.TableName, autoIncCols[0])
	}

	// 规则3：自增字段必须是主键字段
	if len(autoIncCols) == 1 && len(primaryKeyCols) > 0 {
		isAutoIncPrimary := false
		for _, pkCol := range primaryKeyCols {
			if pkCol == autoIncCols[0] {
				isAutoIncPrimary = true
				break
			}
		}
		if !isAutoIncPrimary {
			return fmt.Errorf("表[%s]自增字段[%s]未设为主键，主键字段为：%v", tableRule.TableName, autoIncCols[0], primaryKeyCols)
		}
	}

	return nil
}

// 2. 校验字段类型是否为MySQL合法类型（支持任意varchar(n)）
func validateColumnType(tableName string, columns []ColumnRule) error {
	// 基础合法类型（无需指定长度的类型）
	baseValidTypes := map[string]bool{
		// 数值类型
		"int": true, "int unsigned": true,
		"tinyint": true,
		"bigint":  true,
		// 字符串类型
		"text": true, "mediumtext": true, "longtext": true,
		// JSON 类型
		"json": true,
		// 时间类型
		"datetime": true, "timestamp": true,
	}

	// 支持带长度的类型前缀（如 int(11)、varchar(200)）
	validPrefixes := map[string]bool{
		"int(":     true,
		"tinyint(": true,
		"bigint(":  true,
		"varchar(": true,
	}

	for _, col := range columns {
		colType := strings.TrimSpace(col.ColumnType)
		isLegal := false

		// 1. 先检查是否是基础合法类型（无长度）
		if baseValidTypes[colType] {
			isLegal = true
		}

		// 2. decimal(p,s)：经纬度等定点小数的标准写法，两段都必须是数字
		if !isLegal && strings.HasPrefix(colType, "decimal(") {
			inner := strings.TrimSuffix(strings.TrimPrefix(colType, "decimal("), ")")
			parts := strings.Split(inner, ",")
			if len(parts) == 2 && isNumeric(parts[0]) && isNumeric(parts[1]) {
				isLegal = true
			}
		}

		// 3. 检查是否是带长度的合法类型（如 varchar(200)、int(11)）
		if !isLegal {
			for prefix := range validPrefixes {
				if strings.HasPrefix(colType, prefix) {
					// 验证长度部分是否是合法数字（如 (200) → 200 是数字）
					lenPart := strings.TrimPrefix(colType, prefix)
					lenPart = strings.TrimSuffix(lenPart, ")")
					if isNumeric(lenPart) {
						isLegal = true
						break
					}
				}
			}
		}

		// 4. 特殊处理：int(11) unsigned 这类带修饰符的类型
		if !isLegal && strings.Contains(colType, " ") {
			parts := strings.Split(colType, " ")
			if len(parts) == 2 && parts[1] == "unsigned" {
				baseType := parts[0]
				// 检查基础类型是否合法（如 int(11) 是合法的）
				if baseValidTypes[baseType] {
					isLegal = true
				} else {
					for prefix := range validPrefixes {
						if strings.HasPrefix(baseType, prefix) {
							lenPart := strings.TrimPrefix(baseType, prefix)
							lenPart = strings.TrimSuffix(lenPart, ")")
							if isNumeric(lenPart) {
								isLegal = true
								break
							}
						}
					}
				}
			}
		}

		// 类型非法 → 返回错误
		if !isLegal {
			return fmt.Errorf("表[%s]字段[%s]配置了非法MySQL类型：%s",
				tableName, col.ColumnName, colType)
		}
	}
	return nil
}

// 辅助函数：判断字符串是否为数字
func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// 3. 读取表的实际字段信息
func getTableColumns(tableName string) (map[string]ColumnRule, error) {
	query := `
		SELECT COLUMN_NAME, COLUMN_TYPE, EXTRA, IS_NULLABLE, COLUMN_DEFAULT, COLUMN_COMMENT, COLUMN_KEY
		FROM information_schema.COLUMNS 
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?
	`
	rows, err := DB.Query(query, tableName)
	if err != nil {
		return nil, fmt.Errorf("读取表[%s]字段失败：%w", tableName, err)
	}
	defer rows.Close()

	actualColumns := make(map[string]ColumnRule)
	for rows.Next() {
		var (
			colName    string
			colType    string
			extra      string
			isNullable string
			colDefault sql.NullString // 数据库默认值（NULL时Valid=false）
			colComment sql.NullString
			columnKey  string // 判断是否为主键（PRI）
		)
		if err := rows.Scan(&colName, &colType, &extra, &isNullable, &colDefault, &colComment, &columnKey); err != nil {
			return nil, fmt.Errorf("扫描字段失败：%w", err)
		}

		// 解析默认值（核心修复：兼容NULL/空字符串/无默认值）
		var defaultValue string
		if !colDefault.Valid {
			// 数据库COLUMN_DEFAULT为NULL → 标记为"NULL"
			defaultValue = "NULL"
		} else {
			// 数据库有默认值 → 直接映射（空字符串保持为空字符串）
			defaultValue = colDefault.String
		}

		actualColumns[colName] = ColumnRule{
			ColumnName:   colName,
			ColumnType:   colType,
			IsAutoInc:    extra == "auto_increment",
			IsRequired:   isNullable == "NO",
			IsPrimaryKey: columnKey == "PRI", // 数据库中是否为主键
			DefaultValue: defaultValue,
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历表[%s]字段时出错：%w", tableName, err)
	}
	return actualColumns, nil
}

// ---------------------- 5. 结构比对逻辑（只读，不执行任何 DDL）----------------------
// checkTableStructure 比对单张表与预期规则的差异，只收集问题、不建表不加列不改表
func checkTableStructure(tableRule TableRule) []string {
	tableName := tableRule.TableName

	// 前置校验：规则自身配置是否合法（自增与主键、字段类型）
	if err := validateAutoIncConfig(tableRule); err != nil {
		return []string{fmt.Sprintf("规则自增配置非法：%v", err)}
	}
	if err := validateColumnType(tableName, tableRule.Columns); err != nil {
		return []string{fmt.Sprintf("规则字段类型配置非法：%v", err)}
	}

	// 1. 表是否存在（缺失只报错，不建表：表结构由部署时导入的 SQL 创建）
	exists, err := checkTableExists(tableName)
	if err != nil {
		return []string{fmt.Sprintf("检查存在性异常：%v", err)}
	}
	if !exists {
		return []string{"表不存在（程序不自动建表，请先导入正确的库结构）"}
	}

	// 2. 读取实际字段信息
	actualCols, err := getTableColumns(tableName)
	if err != nil {
		return []string{fmt.Sprintf("读取字段异常：%v", err)}
	}

	// 3. 遍历预期字段逐项比对
	var problems []string
	for _, expectCol := range tableRule.Columns {
		actualCol, ok := actualCols[expectCol.ColumnName]

		// 字段不存在 → 只记录，不再 ADD COLUMN
		if !ok {
			problems = append(problems, fmt.Sprintf("字段[%s]缺失（程序不自动加列）", expectCol.ColumnName))
			continue
		}

		var diff []string

		// 类型比对
		if actualCol.ColumnType != expectCol.ColumnType {
			diff = append(diff, fmt.Sprintf("类型不匹配（预期：%s，实际：%s）", expectCol.ColumnType, actualCol.ColumnType))
		}
		// 自增比对（不再自动 MODIFY，只报差异）
		if actualCol.IsAutoInc != expectCol.IsAutoInc {
			diff = append(diff, fmt.Sprintf("自增属性不匹配（预期：%t，实际：%t）", expectCol.IsAutoInc, actualCol.IsAutoInc))
		}
		// 非空比对
		if actualCol.IsRequired != expectCol.IsRequired {
			diff = append(diff, fmt.Sprintf("非空属性不匹配（预期：%t，实际：%t）", expectCol.IsRequired, actualCol.IsRequired))
		}
		// 主键比对
		if actualCol.IsPrimaryKey != expectCol.IsPrimaryKey {
			diff = append(diff, fmt.Sprintf("主键属性不匹配（预期：%t，实际：%t）", expectCol.IsPrimaryKey, actualCol.IsPrimaryKey))
		}

		// 默认值比对（沿用原有豁免规则）
		var isDefaultMatch bool
		if expectCol.IsAutoInc {
			// 自增字段不比默认值
			isDefaultMatch = true
		} else {
			switch {
			// 场景 1：预期无默认值
			case expectCol.DefaultValue == "":
				// 可空字段 → 实际默认值为 NULL 则匹配
				if !expectCol.IsRequired && actualCol.DefaultValue == "NULL" {
					isDefaultMatch = true
				}
				// 非空字段 → 实际无默认值（"" 或 "NULL"）均视为匹配
				if expectCol.IsRequired && (actualCol.DefaultValue == "" || actualCol.DefaultValue == "NULL") {
					isDefaultMatch = true
				}
			// 场景 2：预期有默认值 → 严格比对
			default:
				isDefaultMatch = actualCol.DefaultValue == expectCol.DefaultValue
			}
		}
		if !isDefaultMatch {
			diff = append(diff, fmt.Sprintf("默认值不匹配（预期：%q，实际：%q）", expectCol.DefaultValue, actualCol.DefaultValue))
		}

		if len(diff) > 0 {
			problems = append(problems, fmt.Sprintf("字段[%s]：%s", expectCol.ColumnName, strings.Join(diff, "；")))
		}
	}

	return problems
}

// 辅助函数：检查表是否存在
func checkTableExists(tableName string) (bool, error) {
	query := `
		SELECT COUNT(*) FROM information_schema.TABLES 
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?
	`
	var count int
	err := DB.QueryRow(query, tableName).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("检查表[%s]存在性失败：%w", tableName, err)
	}
	return count > 0, nil
}

// ---------------------- 6. 主函数 ----------------------

// CheckSqlStructure 启动时把所有预期表与实际库比对一遍：
// 汇总全部差异后统一打日志再 panic，便于部署时一次看完整问题清单。
// 程序不做建表/加列/改表，差异必须由部署 SQL 解决。
func CheckSqlStructure() {
	var total int
	for _, tableRule := range expectTableRules {
		for _, p := range checkTableStructure(tableRule) {
			total++
			log.Printf("ERROR 表结构不符合预期 | 表=%s | %s", tableRule.TableName, p)
		}
	}

	if total > 0 {
		panic(fmt.Sprintf("数据库结构校验未通过：共 %d 处差异（详见上方 ERROR 日志；请确认部署库结构与 expectTableRules 一致）", total))
	}
}
