/*
* 日期: 2026.11.22
* 作用: 媒体管理 API（RustFS 对象存储，桶内文件即媒体）。
*       元数据落在 MySQL 的 t_media_object 做路径索引：列表 / 目录树 / 排序 / 计数全部读库，
*       不再逐次扫桶；桶仍是文件内容的唯一事实源。
*       接口提供四件事，全部走标准 Response 范式：
*         /config/media/query  查库列一页（前缀 / 是否递归 / 分页 / 排序），即“查看路径”
*         /config/media/add    换票（默认）/ confirm 上传确认 / isDir 新建文件夹 / sync 全量对齐
*         /config/media/download GET 获取文件：只有一个 query 参数 Path=对象路径；
*                              登录 + 显式校验 config:media:url + 文件存在性，
*                              通过后 302 到存储预签名下载地址（2 小时），不把存储地址直接交给前端
*         /config/media/del    删除对象（批量，存储与索引一起删；目录按前缀递归删，越界 key 在
*                              rustfs.CheckKey 拦截）
*       权限主题与路径一一对应（见 deploy/iot-core-server.sql）：
*         config:media:query / config:media:add / config:media:url / config:media:del
*       add 的四个动作共用一条主题：建目录、上传确认、索引同步都属写入，复用 add 免新增权限条目。
*       下载沿用 config:media:url（属读权限），不新增权限条目：RBAC 中间件豁免该路由，
*       由 api_media_download 在 handler 内显式校验。
*       绕过本服务直接写进桶的对象（外部脚本 / 其他服务），用 action=sync 对齐索引；
*       首次部署（索引表为空）启动时会自动同步一次。
 */
package handler

import (
	"context"
	"core/internal/repo/mysql"
	"core/internal/repo/rustfs"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// 单次删除的对象数上限，避免一个请求把整桶带走
	Media_Del_Max_Keys = 200

	// 媒体下载地址有效期：GET /config/media/download 校验通过后，302 到存储预签名下载地址的时长。
	// 默认 2 小时，足够用户完成一次另存为，也把链接泄露窗口限制在两小时内。
	Media_Download_Expire = 2 * time.Hour
)

// mediaQueryRequest 列目录入参；page/pageSize 任一为 0 → 不分页，按上限取回
type mediaQueryRequest struct {
	Prefix    string `json:"prefix"`    // 目录前缀，可传相对路径（自动补受管根）
	Recursive bool   `json:"recursive"` // true 平铺所有对象；false 只取当前层（目录+直接文件）
	Page      uint   `json:"page"`
	PageSize  uint   `json:"pageSize"`
	SortBy    string `json:"sortBy"`    // name/prefix/size/contentType/lastModified，空按 key 升序
	SortOrder string `json:"sortOrder"` // asc/desc
}

// mediaAddRequest 申请直传地址入参；Action 决定具体动作，四个动作共用接口与权限
//   - 空 / ticket：签发预签名上传地址，并登记一条待上传索引
//   - confirm：上传完成后回写真实大小 / ETag，置为已就绪
//   - sync：全量扫描存储，对齐索引（新增 / 更新 / 清理孤儿）
//   - isDir=true：在 Dir 下新建文件夹（目录占位对象 + 索引）
type mediaAddRequest struct {
	Action      string `json:"action"`
	FileName    string `json:"fileName"`    // 原始文件名（isDir 时即文件夹名），后端清洗后拼进对象 key
	Dir         string `json:"dir"`         // 受管根下的子目录，可空
	ContentType string `json:"contentType"` // 留空按扩展名推断
	Size        int64  `json:"size"`        // 仅用于前置校验，避免传完才被存储拒
	IsDir       bool   `json:"isDir"`       // true 时不是上传，而是在 Dir 下新建文件夹
	Key         string `json:"key"`         // confirm 时的对象 key（相对路径自动补受管根）
}

// mediaDelRequest 删除入参
type mediaDelRequest struct {
	Keys []string `json:"keys"`
}

// mediaView 对象对外视图，额外给出受管根，前端据此显示相对路径
type mediaView struct {
	rustfs.Object
	RelPath string `json:"relPath"` // 去掉受管根前缀后的相对路径
}

// mediaPageView 列桶响应；分页信息随数据一起回，前端不必再猜桶里有多少
type mediaPageView struct {
	Objects       []mediaView `json:"objects"`
	Total         int         `json:"total"`
	HasMore       bool        `json:"hasMore"`
	Truncated     bool        `json:"truncated"` // Total 触到扫描上限，不是桶内真实总量
	RootPrefix    string      `json:"rootPrefix"`
	MaxUploadSize int64       `json:"maxUploadSize"`
}

// mediaDelResult 删除结果；失败项逐条给出原因，便于前端只标记失败行
type mediaDelResult struct {
	Deleted []string           `json:"deleted"`
	Removed int                `json:"removed"` // 实际删除的存储对象数（目录递归时含其中全部文件）
	Failed  []mediaDelFailItem `json:"failed"`
}

type mediaDelFailItem struct {
	Key   string `json:"key"`
	Error string `json:"error"`
}

// toView 补上相对路径，避免前端各自硬编码 "media/"
func toView(o rustfs.Object) mediaView {
	return mediaView{
		Object:  o,
		RelPath: strings.TrimPrefix(o.Key, rustfs.RootPrefix()),
	}
}

// media_row_to_object DB 行 → 对外对象视图（与 rustfs.Object 字段语义一致）
func media_row_to_object(o mysql.Media_Object_type) rustfs.Object {
	return rustfs.Object{
		Key: o.Key, Name: o.Name, Prefix: o.Dir, Size: o.Size,
		ContentType: o.ContentType, ETag: o.ETag, LastModified: o.LastModified, IsDir: o.IsDir,
	}
}

// media_parent_dirs 列出 key 的祖先目录（均以 / 结尾）；文件不会列出自身
func media_parent_dirs(key string) []string {
	trimmed := strings.TrimSuffix(key, "/")
	dirs := make([]string, 0, 4)
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] == '/' {
			dirs = append(dirs, trimmed[:i+1])
		}
	}
	return dirs
}

// media_rows_from_objects 存储扫描结果 → 待同步的索引行。
// 外部直接写入桶的对象不一定有目录占位对象，这里按 key 补出整条祖先目录链，
// 否则树上会缺目录（文件还在，但没法点进去）。
func media_rows_from_objects(objects []rustfs.Object) []mysql.Media_Object_type {
	rows := make(map[string]mysql.Media_Object_type, len(objects)+8)
	for _, o := range objects {
		rows[o.Key] = mysql.Media_Object_type{
			Key: o.Key, Dir: o.Prefix, Name: o.Name, Size: o.Size,
			ContentType: o.ContentType, IsDir: o.IsDir, Status: mysql.Media_Status_Ready,
			ETag: o.ETag, LastModified: o.LastModified,
		}
	}
	now := time.Now()
	for _, o := range objects {
		for _, d := range media_parent_dirs(o.Key) {
			if _, ok := rows[d]; ok {
				continue
			}
			dir, name := mysql.Media_Split_Key(strings.TrimSuffix(d, "/"))
			rows[d] = mysql.Media_Object_type{
				Key: d, Dir: dir, Name: name, ContentType: "application/x-directory",
				IsDir: true, Status: mysql.Media_Status_Ready, LastModified: now,
			}
		}
	}
	list := make([]mysql.Media_Object_type, 0, len(rows))
	for _, r := range rows {
		list = append(list, r)
	}
	return list
}

// api_media_query 查索引列一页；分页 / 排序 / 计数全部在库里完成，不再扫桶
func api_media_query(ctx *gin.Context) {
	var req mediaQueryRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}

	// 前缀归一：既可传完整 key，也可传相对路径；分层模式必须收敛到“目录前缀”形态
	prefix := rustfs.NormalizeKey(req.Prefix)
	if !req.Recursive && prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	page, pageSize := int(req.Page), int(req.PageSize)
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > rustfs.MaxListPage {
		pageSize = rustfs.MaxListPage
	}

	list, total, err := mysql.Media_Query(ctx.Request.Context(), mysql.Media_Query_type{
		Prefix: prefix, Recursive: req.Recursive, Page: page, PageSize: pageSize,
		SortBy: strings.TrimSpace(req.SortBy), SortOrder: strings.TrimSpace(req.SortOrder),
	})
	if err != nil {
		ctx.Set("Response", []any{http.StatusInternalServerError, err.Error()})
		return
	}

	views := make([]mediaView, 0, len(list))
	for _, o := range list {
		views = append(views, toView(media_row_to_object(o)))
	}
	_, _, root, maxUp := rustfs.Info()
	ctx.Set("Response", []any{200, "ok", mediaPageView{
		Objects: views, Total: total, HasMore: (page-1)*pageSize+len(list) < total, Truncated: false,
		RootPrefix: root, MaxUploadSize: maxUp,
	}})
}

// api_media_add 媒体写入口，按 Action 分发：换票 / 上传确认 / 索引同步 / 建目录。
// 换票只签发地址、不写数据，真正的对象由浏览器 PUT 到存储；
// 因此换票成功不代表上传完成，前端 PUT 完成后需再调 confirm 把索引置为已就绪。
func api_media_add(ctx *gin.Context) {
	var req mediaAddRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}

	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "":
	case "ticket":
	case "confirm":
		media_add_confirm(ctx, req)
		return
	case "sync":
		media_add_sync(ctx)
		return
	default:
		ctx.Set("Response", []any{417, "未知的 action：" + req.Action})
		return
	}

	// 建目录由后端自己写占位对象：签个预签名地址再让浏览器 PUT 空 body，
	// 多一次跨域往返且失败面更大，没有必要
	if req.IsDir {
		media_add_dir(ctx, req)
		return
	}

	if strings.TrimSpace(req.FileName) == "" {
		ctx.Set("Response", []any{417, "文件名不能为空"})
		return
	}
	if maxUp := rustfs.MaxUploadSize(); maxUp > 0 && req.Size > maxUp {
		ctx.Set("Response", []any{417, "文件超过单文件大小上限"})
		return
	}

	key, err := rustfs.BuildKey(req.Dir, req.FileName)
	if err != nil {
		ctx.Set("Response", []any{417, err.Error()})
		return
	}
	// 同名文件已存在就自动加 (1)(2)…，绝不用同名覆盖已有文件
	if key, err = media_unique_key(ctx.Request.Context(), key); err != nil {
		ctx.Set("Response", []any{http.StatusInternalServerError, err.Error()})
		return
	}
	ct := strings.TrimSpace(req.ContentType)
	if ct == "" {
		ct = rustfs.GuessContentType(key)
	}

	pre, err := rustfs.PresignPut(ctx.Request.Context(), key, ct)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, rustfs.ErrDisabled) {
			status = http.StatusNotImplemented
		}
		ctx.Set("Response", []any{status, err.Error()})
		return
	}
	// 换票成功后再落待上传索引；同名重复换票走 upsert，不报冲突。
	// PUT 失败也不会出现在列表（Status=0），下次同步会自动清掉
	if err := mysql.Media_Add_Pending(ctx.Request.Context(), pre.Key, pre.ContentType); err != nil {
		ctx.Set("Response", []any{http.StatusInternalServerError, err.Error()})
		return
	}

	logOperate(ctx, mysql.Log_Type_Media, mysql.Log_Operate_Add, gin.H{
		"action": "media_upload_ticket", "key": pre.Key, "size": req.Size, "contentType": pre.ContentType,
	})
	ctx.Set("Response", []any{200, "ok", pre})
}

// media_unique_key 换票前给 key 做唯一化：同名文件已存在（索引里的待上传/已就绪，
// 或存储里未登记的外部对象）时，按 Windows 习惯加 (1)(2)… 后缀，绝不用同名覆盖。
func media_unique_key(ctx context.Context, key string) (string, error) {
	ext := path.Ext(key)
	stem := strings.TrimSuffix(key, ext)
	for i := 0; i < 50; i++ {
		cand := key
		if i > 0 {
			cand = fmt.Sprintf("%s(%d)%s", stem, i, ext)
		}
		exist, err := media_key_exists(ctx, cand)
		if err != nil {
			return "", err
		}
		if !exist {
			return cand, nil
		}
	}
	return "", errors.New("同名文件过多（已存在 50 个），请改名后再传")
}

// media_key_exists 判断 key 是否已被占用：先查索引（快，含待上传记录），
// 索引没有再 HEAD 存储，防止覆盖外部直写、尚未登记索引的对象。
func media_key_exists(ctx context.Context, key string) (bool, error) {
	if _, found, err := mysql.Media_Get(ctx, key); err != nil {
		return false, err
	} else if found {
		return true, nil
	}
	if _, err := rustfs.Stat(ctx, key); err != nil {
		if errors.Is(err, rustfs.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// media_add_dir 新建文件夹。S3 没有目录概念，落一个 0 字节、key 以 / 结尾的占位对象；
// 非递归列举时存储会把它归进公共前缀，前端就能看到这个空目录。
// 名字合法性在 BuildDirKey 里校验（比文件名严格，不静默改名）。
func media_add_dir(ctx *gin.Context, req mediaAddRequest) {
	key, err := rustfs.BuildDirKey(req.Dir, req.FileName)
	if err != nil {
		ctx.Set("Response", []any{417, err.Error()})
		return
	}
	if err := rustfs.MakeDir(ctx.Request.Context(), key); err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, rustfs.ErrDisabled):
			status = http.StatusNotImplemented
		case errors.Is(err, rustfs.ErrExists):
			status = http.StatusBadRequest
		}
		ctx.Set("Response", []any{status, err.Error()})
		return
	}

	// 存储占位对象已落地，同步落索引；key 冲突时 upsert 幂等刷新
	dir, name := mysql.Media_Split_Key(strings.TrimSuffix(key, "/"))
	if err := mysql.Media_Upsert_Ready(ctx.Request.Context(), mysql.Media_Object_type{
		Key: key, Dir: dir, Name: name, Size: 0, ContentType: "application/x-directory",
		IsDir: true, Status: mysql.Media_Status_Ready, LastModified: time.Now(),
	}); err != nil {
		ctx.Set("Response", []any{http.StatusInternalServerError, err.Error()})
		return
	}

	logOperate(ctx, mysql.Log_Type_Media, mysql.Log_Operate_Add, gin.H{"action": "media_mkdir", "key": key})
	ctx.Set("Response", []any{200, "ok", gin.H{"key": key, "isDir": true}})
}

// media_add_confirm 上传确认：对存储发 HEAD 拿到真实元数据（大小 / ETag / 类型），
// 再把索引从待上传置为已就绪。浏览器 PUT 成功后才调，存储里没对象直接报“上传未完成”。
func media_add_confirm(ctx *gin.Context, req mediaAddRequest) {
	key := rustfs.NormalizeKey(req.Key)
	if key == "" {
		ctx.Set("Response", []any{417, "key 不能为空"})
		return
	}

	obj, err := rustfs.Stat(ctx.Request.Context(), key)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, rustfs.ErrDisabled):
			status = http.StatusNotImplemented
		case errors.Is(err, rustfs.ErrNotFound):
			status = http.StatusNotFound
		}
		ctx.Set("Response", []any{status, "上传未完成或对象不存在：" + err.Error()})
		return
	}

	ok, err := mysql.Media_Mark_Ready(ctx.Request.Context(), obj.Key, obj.Size, obj.ContentType, obj.ETag, obj.LastModified)
	if err != nil {
		ctx.Set("Response", []any{http.StatusInternalServerError, err.Error()})
		return
	}
	if !ok {
		// 没有换票记录（旧客户端直传 / 记录被同步清掉）：直接补一条已就绪索引
		dir, name := mysql.Media_Split_Key(obj.Key)
		if err := mysql.Media_Upsert_Ready(ctx.Request.Context(), mysql.Media_Object_type{
			Key: obj.Key, Dir: dir, Name: name, Size: obj.Size, ContentType: obj.ContentType,
			IsDir: obj.IsDir, Status: mysql.Media_Status_Ready, ETag: obj.ETag, LastModified: obj.LastModified,
		}); err != nil {
			ctx.Set("Response", []any{http.StatusInternalServerError, err.Error()})
			return
		}
	}

	logOperate(ctx, mysql.Log_Type_Media, mysql.Log_Operate_Add, gin.H{
		"action": "media_upload_confirm", "key": obj.Key, "size": obj.Size,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{
		"key": obj.Key, "size": obj.Size, "contentType": obj.ContentType,
	}})
}

// media_add_sync 全量扫描存储并把索引对齐（新增 / 更新 / 清理孤儿），
// 覆盖“绕过本服务直接写桶”与“上传确认失败残留”的两类不一致。
func media_add_sync(ctx *gin.Context) {
	objects, truncated, err := rustfs.ScanAll(ctx.Request.Context())
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, rustfs.ErrDisabled) {
			status = http.StatusNotImplemented
		}
		ctx.Set("Response", []any{status, err.Error()})
		return
	}

	rows := media_rows_from_objects(objects)
	added, updated, removed, err := mysql.Media_Sync(ctx.Request.Context(), rows)
	if err != nil {
		ctx.Set("Response", []any{http.StatusInternalServerError, err.Error()})
		return
	}

	logOperate(ctx, mysql.Log_Type_Media, mysql.Log_Operate_Update, gin.H{
		"action": "media_sync", "scanned": len(rows), "added": added, "updated": updated, "removed": removed,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{
		"scanned": len(rows), "added": added, "updated": updated, "removed": removed, "truncated": truncated,
	}})
}

// api_media_download 获取文件：本接口自身完成鉴权与文件存在性校验。
// 只有一个 query 参数：Path=对象路径，支持相对路径（自动补受管根）。
// 令牌来源：只认 F-User-accountToken 请求头（前端统一用 XHR 拉字节，包括组态图片）。
// 不读 Cookie：浏览器导航带不了自定义头，但前端已不用导航下载，一律走 blob。
// 权限沿用历史读权限码 config:media:url（“获取媒体读取地址”属读权限，已授权的角色不用改）：
// 该权限码的主题 /config/media/url 已没有对应接口，只作为 RBAC 主题存在，因此本路由在
// rbacExemptPath 里豁免了中间件自动判定，由这里显式调用——不新增权限条目。
// 校验顺序：未登录由 Auth_Middleware 返回 401；本函数再校验权限 403、索引与存储 404，
// 全部通过后 302 到存储预签名下载地址（Media_Download_Expire）。
// 302 目标取自 publicEndpoint；留空时 rustfs 内部回落 endpoint，浏览器必须能访问该地址。
func api_media_download(ctx *gin.Context) {
	key := rustfs.NormalizeKey(strings.TrimSpace(ctx.Query("Path")))

	// 1) 权限：沿用历史读权限码 config:media:url（主题无对应接口，只作授权判定）
	idVal, hasId := ctx.Get(CtxKeyLogAccount)
	if !hasId {
		ctx.Set("Response", []any{http.StatusUnauthorized, "缺少鉴权主体"})
		return
	}
	subjectId, ok := idVal.(uint)
	if !ok {
		ctx.Set("Response", []any{http.StatusUnauthorized, "缺少鉴权主体"})
		return
	}
	allowed, reason, err := userServiceRbacCheck(subjectId, "/config/media/url", "")
	if err != nil {
		log.Printf("ERROR RBAC 校验异常 | id=%d | download %s | err=%v", subjectId, key, err)
		ctx.Set("Response", []any{520, "权限校验暂时不可用"})
		return
	}
	if !allowed {
		log.Printf("WARN RBAC 拒绝 | id=%d | download %s | reason=%s", subjectId, key, reason)
		ctx.Set("Response", []any{http.StatusForbidden, "无权限访问该资源"})
		return
	}

	// 2) Path 与存在性：索引 + 存储各查一次，任一缺失都按 404 返回
	if key == "" {
		ctx.Set("Response", []any{417, "Path 不能为空"})
		return
	}
	rec, found, err := mysql.Media_Get(ctx.Request.Context(), key)
	if err != nil {
		ctx.Set("Response", []any{http.StatusInternalServerError, err.Error()})
		return
	}
	if !found {
		ctx.Set("Response", []any{http.StatusNotFound, "对象未登记到媒体索引，请先在媒体管理页同步存储"})
		return
	}
	if rec.IsDir {
		ctx.Set("Response", []any{417, "目录不能下载"})
		return
	}
	if _, err := rustfs.Stat(ctx.Request.Context(), key); err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, rustfs.ErrDisabled):
			status = http.StatusNotImplemented
		case errors.Is(err, rustfs.ErrNotFound):
			status = http.StatusNotFound
		}
		ctx.Set("Response", []any{status, err.Error()})
		return
	}

	// 3) 下载：一律 302 到存储预签名地址，字节流量交给存储侧，有效期 Media_Download_Expire。
	// publicEndpoint 是浏览器可达地址；留空时 rustfs 内部回落 endpoint，
	// 此时必须保证浏览器也能访问 endpoint，否则 302 后会连接失败。
	pre, err := rustfs.PresignGetTTL(ctx.Request.Context(), key, true, "", Media_Download_Expire)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, rustfs.ErrDisabled) {
			status = http.StatusNotImplemented
		}
		ctx.Set("Response", []any{status, err.Error()})
		return
	}
	ctx.Redirect(http.StatusFound, pre.URL)
}

// api_media_del 批量删除对象；越界的 key 在 rustfs.CheckKey 就被挡掉，不会误删桶内其他业务文件。
// key 以 / 结尾视为目录：递归删除该前缀下全部对象并清除对应索引记录。
func api_media_del(ctx *gin.Context) {
	var req mediaDelRequest
	if err := ctx.BindJSON(&req); err != nil {
		ctx.Set("Response", []any{417, "请求格式不对"})
		return
	}
	if len(req.Keys) == 0 {
		ctx.Set("Response", []any{417, "keys 不能为空"})
		return
	}
	if len(req.Keys) > Media_Del_Max_Keys {
		ctx.Set("Response", []any{417, fmt.Sprintf("单次最多删除 %d 个对象", Media_Del_Max_Keys)})
		return
	}

	res := mediaDelResult{Deleted: make([]string, 0, len(req.Keys)), Failed: make([]mediaDelFailItem, 0)}
	for _, k := range req.Keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		// 目录（以 / 结尾）：递归删除前缀下全部对象（含占位对象本身）
		if strings.HasSuffix(k, "/") {
			n, err := rustfs.RemoveDir(ctx.Request.Context(), k)
			if err != nil {
				if errors.Is(err, rustfs.ErrDisabled) {
					ctx.Set("Response", []any{http.StatusNotImplemented, err.Error()})
					return
				}
				res.Failed = append(res.Failed, mediaDelFailItem{Key: k, Error: err.Error()})
				continue
			}
			res.Deleted = append(res.Deleted, k)
			res.Removed += n
			continue
		}
		if err := rustfs.Remove(ctx.Request.Context(), k); err != nil {
			// 存储整体不可用时直接中止，剩下的只会重复同一个错误
			if errors.Is(err, rustfs.ErrDisabled) {
				ctx.Set("Response", []any{http.StatusNotImplemented, err.Error()})
				return
			}
			res.Failed = append(res.Failed, mediaDelFailItem{Key: k, Error: err.Error()})
			continue
		}
		res.Deleted = append(res.Deleted, k)
		res.Removed++
	}

	if len(res.Deleted) > 0 {
		// 存储已删成功；索引删失败只影响列表可见性（下次同步会清理孤儿），不让整体请求失败。
		// 目录要按前缀清（含其中全部记录），普通文件按精确 key 清
		dirs := make([]string, 0, 2)
		files := make([]string, 0, len(res.Deleted))
		for _, k := range res.Deleted {
			if strings.HasSuffix(k, "/") {
				dirs = append(dirs, k)
			} else {
				files = append(files, k)
			}
		}
		if len(files) > 0 {
			if _, err := mysql.Media_Del(ctx.Request.Context(), files); err != nil {
				log.Print("ERROR 删除媒体索引失败: ", err)
			}
		}
		for _, d := range dirs {
			if _, err := mysql.Media_Del_Prefix(ctx.Request.Context(), d); err != nil {
				log.Print("ERROR 删除媒体目录索引失败: ", err)
			}
		}
		logOperate(ctx, mysql.Log_Type_Media, mysql.Log_Operate_Del, gin.H{
			"action": "media_delete", "count": len(res.Deleted), "removed": res.Removed, "keys": res.Deleted, "failed": len(res.Failed),
		})
	}
	if len(res.Deleted) == 0 {
		msg := "删除失败"
		if len(res.Failed) > 0 {
			msg = res.Failed[0].Error
		}
		ctx.Set("Response", []any{520, msg, res})
		return
	}
	ctx.Set("Response", []any{200, "ok", res})
}

// media_api_register 注册媒体管理路由。
// 全部路由都受统一鉴权 + RBAC 中间件保护；/download 在 handler 内显式校验读权限。
func media_api_register(r *gin.Engine) {
	g := r.Group("/api/v1.0/config/media")
	{
		g.POST("/query", api_media_query)
		g.POST("/add", api_media_add)
		g.POST("/del", api_media_del)
		// GET：获取文件，只有一个 Path 参数；通过鉴权 + 权限 + 存在性后 302 到存储预签名地址
		g.GET("/download", api_media_download)
	}

	// 首次部署（索引表为空）后台把存量对象灌进索引，避免媒体页一片空白
	go media_bootstrap()
}

// media_bootstrap 启动时的一次性索引初始化：表里已有记录（含空桶的合法空表）则直接跳过；
// 失败只记日志，不阻塞服务启动，用户可在媒体页点“同步存储”重试。
func media_bootstrap() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	n, err := mysql.Media_Count(ctx)
	if err != nil {
		log.Print("WARN 媒体索引检查失败: ", err)
		return
	}
	if n > 0 {
		return
	}

	objects, _, err := rustfs.ScanAll(ctx)
	if err != nil {
		log.Print("WARN 媒体索引初始化扫描失败: ", err)
		return
	}
	added, updated, removed, err := mysql.Media_Sync(ctx, media_rows_from_objects(objects))
	if err != nil {
		log.Print("WARN 媒体索引初始化失败: ", err)
		return
	}
	log.Printf("媒体索引初始化完成：扫描 %d，新增 %d，更新 %d，清理 %d", len(objects), added, updated, removed)
}
