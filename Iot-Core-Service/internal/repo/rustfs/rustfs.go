/*
* 日期: 2026.11.22
* 作用: RustFS 对象存储接入（媒体文件）。RustFS 实现 S3 兼容协议，这里用 minio-go 走标准 S3 API。
*       设计要点：
*         1. 媒体元数据不落 MySQL，列表直接扫桶（ListObjectsV2），避免与桶内实际内容不一致；
*         2. 上传/下载返回预签名 URL，由浏览器直连 RustFS，后端不中转文件字节；
*            因此浏览器侧地址可能与后端侧地址不同，PresignClient 单独按 PublicEndpoint 构建；
*         3. 所有对象 key 必须落在配置的 Prefix 之下，越界（../ 绝对路径/反斜杠/控制字符）一律拒绝，
*            否则拿到 url 权限就能读桶里任意对象；
*         4. 存储不可用不影响登录与权限：init 只记错误，调用方拿 ErrInit 翻译成 5xx，绝不 panic。
 */
package rustfs

import (
	"bytes"
	"context"
	"core/internal/config"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// S3 协议硬限制
const (
	MaxKeyLen   = 1024 // 对象 key 最长 1024 字节
	MaxNameLen  = 100  // 文件名保留长度（按 rune），过长会挤爆 key 限额
	MaxExtLen   = 10   // 扩展名长度
	MaxListPage = 1000 // ListObjects 单页上限（协议值），也是本页默认取回上限
	ScanCap     = 10000
)

// 预签名有效期上下限：S3 SigV4 最长 7 天，太短则大文件还没传完就过期
const (
	MinPresignTTL = time.Minute
	MaxPresignTTL = 7 * 24 * time.Hour
)

// 服务端直写的单对象字节上限（组态内容）。
// 与 MaxUploadSize 分开：那个是浏览器直传的上限（视频等可达百 MB），
// 本处走的是 Core 进程内存，一个画面要同时写 4 个对象，上限必须咬死在小量级。
const Put_Max_Bytes = 8 << 20 // 直写上限 8MB

// DirContentType 目录占位对象的 Content-Type。S3 没有目录概念，
// 各控制台统一用 0 字节、key 以 / 结尾的对象表达空目录。
const DirContentType = "application/x-directory"

var (
	// ErrDisabled 未启用对象存储，媒体接口一律以此向调用方说明原因
	ErrDisabled = errors.New("对象存储未启用，请检查 configs/config.yaml 的 RUSTFS.enable")

	// ErrNotFound 对象不存在。minio 把 GetObject 的错误延迟到首次读取才暴露，
	// 调用方需要区分“没这个版本”与“存储挂了”，否则回滚/历史查看会被误报为存储故障。
	ErrNotFound = errors.New("对象不存在")

	// ErrExists 目标目录已存在。PutObject 撞 key 是静默覆盖，
	// 建目录前必须自己探一次前缀，否则用户会以为重新建了一个。
	ErrExists = errors.New("已存在")

	// 路径分隔与危险字符：key 由用户可控的文件名拼出来，必须先洗干净。
	// # % & + 一并去掉：它们会出现在预签名 URL 里，留着容易在编解码往返中出意外。
	badNameChars = regexp.MustCompile(`[\\/:*?"<>|&#%+\x00-\x1f\x7f]`)
	badExtChars  = regexp.MustCompile(`[^a-z0-9]`)
)

// Object 一个对象（或一个"目录"前缀）的对外视图
type Object struct {
	Key          string    `json:"key"`         // 完整对象 key
	Name         string    `json:"name"`        // 末段名称
	Prefix       string    `json:"prefix"`      // 所在目录前缀（含根前缀），根下为空
	Size         int64     `json:"size"`        // 字节
	ContentType  string    `json:"contentType"` // 列表里按扩展名推断，不逐对象 Stat
	ETag         string    `json:"etag,omitempty"`
	LastModified time.Time `json:"lastModified"`
	IsDir        bool      `json:"isDir"` // 非递归列举时的公共前缀
}

// ListPage 一次列桶结果
type ListPage struct {
	Objects   []Object `json:"objects"`
	Total     int      `json:"total"`     // 本次扫描看到的条目数
	Truncated bool     `json:"truncated"` // 超过扫描上限，Total 不代表桶内真实总量
	HasMore   bool     `json:"hasMore"`   // 当前页之后还有条目
}

// Presigned 预签名直传/直读所需信息
type Presigned struct {
	URL         string    `json:"url"`
	Method      string    `json:"method"`
	Key         string    `json:"key"`
	ContentType string    `json:"contentType,omitempty"`
	Expires     time.Time `json:"expires"`
}

var (
	client   *minio.Client // 后端侧：列桶 / 删除
	presign  *minio.Client // 浏览器侧：仅用于生成预签名 URL
	bucket   string
	rootPfx  string
	initErr  error
	endpoint string // 展示用
)

func init() {
	cfg := config.Config.RUSTFS
	if !cfg.Enable {
		log.Print("INFO RUSTFS 未启用，媒体管理接口将返回未启用提示")
		return
	}

	if cfg.Endpoint == "" || cfg.Bucket == "" {
		initErr = errors.New("RUSTFS 配置不完整：endpoint / bucket 必填")
		log.Printf("ERROR %v", initErr)
		return
	}

	// 根前缀归一：非空则必须以 / 结尾，且不以 / 开头（相对桶根）
	rootPfx = strings.Trim(cfg.Prefix, "/")
	if rootPfx != "" {
		rootPfx += "/"
	}
	bucket = cfg.Bucket
	endpoint = cfg.Endpoint

	lookup := minio.BucketLookupDNS
	if cfg.PathStyle {
		lookup = minio.BucketLookupPath
	}

	build := func(ep string) (*minio.Client, error) {
		if ep == "" {
			return nil, nil
		}
		return minio.New(ep, &minio.Options{
			Creds:        credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
			Secure:       cfg.UseSSL,
			Region:       cfg.Region,
			BucketLookup: lookup,
		})
	}

	c, err := build(cfg.Endpoint)
	if err != nil {
		initErr = fmt.Errorf("RUSTFS 客户端初始化失败: %w", err)
		log.Printf("ERROR %v", initErr)
		return
	}
	client = c

	// publicEndpoint 为空则与后端同址，预签名复用同一客户端
	pub := strings.TrimSpace(cfg.PublicEndpoint)
	if pub == "" {
		presign = client
		endpoint = cfg.Endpoint
	} else {
		endpoint = pub
		pc, err := build(pub)
		if err != nil {
			initErr = fmt.Errorf("RUSTFS 公网地址客户端初始化失败(%s): %w", pub, err)
			log.Printf("ERROR %v", initErr)
			return
		}
		presign = pc
	}

	// 桶就绪检查：不存在时按配置建桶，失败只记错误（对象存储故障不该带倒登录服务）
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ok, err := client.BucketExists(ctx, bucket)
	switch {
	case err != nil:
		initErr = fmt.Errorf("RUSTFS 桶 %s 检查失败: %w", bucket, err)
	case !ok && cfg.CreateBucket:
		if err := client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{Region: cfg.Region}); err != nil {
			initErr = fmt.Errorf("RUSTFS 建桶 %s 失败: %w", bucket, err)
		} else {
			log.Printf("INFO RUSTFS 桶 %s 不存在，已自动创建", bucket)
		}
	case !ok:
		initErr = fmt.Errorf("RUSTFS 桶 %s 不存在，且 createBucket=false", bucket)
	}
	if initErr != nil {
		log.Printf("ERROR %v", initErr)
	}
}

// ============================================================
// 可用性
// ============================================================

// Available 返回存储是否可用；不可用时给出可直接展示的原因
func Available() error {
	if !config.Config.RUSTFS.Enable {
		return ErrDisabled
	}
	if initErr != nil {
		return initErr
	}
	if client == nil || presign == nil {
		return ErrDisabled
	}
	return nil
}

// Info 供接口回显当前生效的存储参数
func Info() (ep, bucketName, pfx string, maxUpload int64) {
	cfg := config.Config.RUSTFS
	return endpoint, cfg.Bucket, rootPfx, int64(cfg.MaxUploadSize)
}

// RootPrefix 受管根前缀（含末尾 /，可能为空表示整桶受管）
func RootPrefix() string { return rootPfx }

// MaxUploadSize 单文件字节上限
func MaxUploadSize() int64 { return int64(config.Config.RUSTFS.MaxUploadSize) }

// presignTTL 归一预签名有效期，配置缺省或越界都收敛到合法区间
func presignTTL() time.Duration {
	t := config.Config.RUSTFS.PresignTTL
	switch {
	case t <= 0:
		t = 15 * time.Minute
	case t < MinPresignTTL:
		t = MinPresignTTL
	case t > MaxPresignTTL:
		t = MaxPresignTTL
	}
	return t
}

// ============================================================
// key 安全
// ============================================================

// NormalizeKey 归一前端传来的对象 key：去首尾空白与开头的 /，缺受管根前缀时补上。
// 只做归一不做安全校验 —— 安全边界仍在 CheckKey，PresignGet / Remove / PutBytes
// 内部都会再走一道；这里存在的意义是容忍前端手填的相对路径（如 icon/a.png），
// 避免用户在媒体页填个相对路径就被判成越界。
func NormalizeKey(key string) string {
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if rootPfx != "" && key != "" && !strings.HasPrefix(key, rootPfx) {
		key = rootPfx + key
	}
	return key
}

// CheckKey 校验对象 key 合法且落在受管根前缀之下，返回原 key。
// 媒体接口收到的 key 全部来自前端，必须经此校验，否则等于把整桶读写暴露出去。
func CheckKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", errors.New("对象 key 不能为空")
	}
	if strings.HasPrefix(key, "/") || strings.Contains(key, "\\") {
		return "", errors.New("对象 key 非法：不得以 / 开头或包含反斜杠")
	}
	if strings.Contains(key, "//") {
		return "", errors.New("对象 key 非法：路径分隔符不得重复")
	}
	if len(key) > MaxKeyLen {
		return "", fmt.Errorf("对象 key 过长（最多 %d 字节）", MaxKeyLen)
	}
	for i := 0; i < len(key); i++ {
		if key[i] < 0x20 || key[i] == 0x7f {
			return "", errors.New("对象 key 含控制字符")
		}
	}
	for _, seg := range strings.Split(key, "/") {
		if seg == ".." || seg == "." {
			return "", errors.New("对象 key 非法：不允许 . 或 ..")
		}
	}
	if rootPfx != "" && !strings.HasPrefix(key, rootPfx) {
		return "", fmt.Errorf("对象 key 必须位于受管前缀 %s 之下", rootPfx)
	}
	return key, nil
}

// cleanSeg 清洗一个目录段：只保留字母（含中文等文字）、数字与 . _ -，其余丢弃；禁掉 . 与 ..
func cleanSeg(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "_")
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-' {
			return r
		}
		return -1
	}, s)
	s = strings.Trim(s, ".")
	if s == "" || s == ".." || s == "." {
		return ""
	}
	return s
}

// cleanFileName 清洗上传文件名：去掉路径、危险字符与空白，限制长度，
// 保留扩展名供 Content-Type 推断。中文文件名合法，按 unicode 字母保留。
func cleanFileName(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	name = badNameChars.ReplaceAllString(name, "")
	name = strings.ReplaceAll(name, " ", "_")
	name = strings.Trim(name, ".")

	ext := strings.ToLower(path.Ext(name))
	base := strings.TrimSuffix(name, ext)
	if len([]rune(base)) > MaxNameLen {
		base = string([]rune(base)[:MaxNameLen])
	}
	if len(ext) > MaxExtLen+1 {
		ext = ""
	}
	// 只洗掉句点之后的字符，句点本身是扩展名分隔符，丢了就成了 "名jpg"
	if ext != "" {
		ext = "." + badExtChars.ReplaceAllString(strings.TrimPrefix(ext, "."), "")
		if ext == "." {
			ext = ""
		}
	}
	if base == "" || base == ".." || base == "." {
		return ""
	}
	return base + ext
}

// GuessContentType 按扩展名推断 Content-Type，未知回落 octet-stream。
// 列桶只返回 key/size/时间，没有 Content-Type；逐对象 Stat 会把一页变成 N 次请求，
// 故这里用扩展名推断（预览足够），上传时前端给的类型才真正写进对象元数据。
func GuessContentType(keyOrName string) string {
	ext := strings.ToLower(path.Ext(keyOrName))
	if ext == "" {
		return "application/octet-stream"
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	// mime 内置表之外的常见媒体类型
	if alt, ok := extraMimes[ext]; ok {
		return alt
	}
	return "application/octet-stream"
}

var extraMimes = map[string]string{
	".svg": "image/svg+xml", ".webp": "image/webp", ".ico": "image/x-icon",
	".mp4": "video/mp4", ".mkv": "video/x-matroska", ".flv": "video/x-flv",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg", ".m4a": "audio/mp4",
	".pdf": "application/pdf", ".zip": "application/zip", ".gz": "application/gzip",
	".json": "application/json", ".txt": "text/plain; charset=utf-8",
	".csv": "text/csv; charset=utf-8", ".md": "text/markdown; charset=utf-8",
}

// trimRootPrefix 把前端传来的完整目录归一成“受管根下的相对路径”。
// 前端列桶拿到的 key 自带受管根（如 media/icons/），而 BuildKey / BuildDirKey
// 自己会补根前缀，不剥掉就会拼出 media/media/icons/... 的双层前缀。
func trimRootPrefix(s string) string {
	s = strings.TrimLeft(strings.TrimSpace(s), "/")
	if rootPfx == "" {
		return s
	}
	root := strings.TrimSuffix(rootPfx, "/")
	if s == root {
		return ""
	}
	return strings.TrimPrefix(s, rootPfx)
}

// BuildKey 生成上传对象 key：根前缀 + 目录 + 原文件名。
// 不再追加日期层次与随机串：对象路径与用户在页面上看到的目录结构一一对应；
// 重名不在这里处理——handler 换票前会查索引/存储做唯一化（自动加 (1)(2) 后缀），
// 绝不用同名覆盖已存在的文件。
func BuildKey(dir, fileName string) (string, error) {
	name := cleanFileName(fileName)
	if name == "" {
		return "", errors.New("文件名非法或过长")
	}
	dir = trimRootPrefix(dir)

	segs := make([]string, 0, 4)
	for _, s := range strings.Split(strings.ReplaceAll(dir, "\\", "/"), "/") {
		if c := cleanSeg(s); c != "" {
			segs = append(segs, c)
		}
	}
	if len(segs) > 8 {
		return "", errors.New("目录层级过深（最多 8 层）")
	}

	// rootPfx 为空（prefix 写 "/" 即整桶受管）时不能先塞一个空段，
	// 否则 Join 出来以 "/" 开头，CheckKey 会当成绝对路径拒掉
	parts := make([]string, 0, 4)
	if rootPfx != "" {
		parts = append(parts, strings.TrimSuffix(rootPfx, "/"))
	}
	if len(segs) > 0 {
		parts = append(parts, strings.Join(segs, "/"))
	}
	parts = append(parts, name)
	key := strings.ReplaceAll(strings.Join(parts, "/"), "//", "/")

	if _, err := url.PathUnescape(key); err != nil {
		return "", errors.New("文件名解析失败")
	}
	return CheckKey(key)
}

// ============================================================
// 目录（对象存储没有真目录，用 key 以 / 结尾的 0 字节对象表达）
// ============================================================

// BuildDirKey 生成目录 key：根前缀 + dir + name + /。
// 目录名比文件名严格：文件名可以静默清洗，目录名不行——用户是按自己输入的名字
// 去列表里找目录的，静默改名等于“建了却找不到”，所以白名单外的字符直接报错。
func BuildDirKey(dir, name string) (string, error) {
	seg := strings.ReplaceAll(strings.TrimSpace(name), " ", "_")
	if seg == "" {
		return "", errors.New("文件夹名不能为空")
	}
	if len([]rune(seg)) > MaxNameLen {
		return "", fmt.Errorf("文件夹名过长（最多 %d 个字符）", MaxNameLen)
	}
	for _, r := range seg {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-' {
			continue
		}
		return "", errors.New("文件夹名只能包含文字、数字与 . _ -")
	}
	if strings.HasPrefix(seg, ".") || strings.HasSuffix(seg, ".") {
		return "", errors.New("文件夹名不能以 . 开头或结尾")
	}

	dir = trimRootPrefix(dir)
	segs := make([]string, 0, 4)
	for _, s := range strings.Split(strings.ReplaceAll(dir, "\\", "/"), "/") {
		if c := cleanSeg(s); c != "" {
			segs = append(segs, c)
		}
	}
	if len(segs) > 8 {
		return "", errors.New("目录层级过深（最多 8 层）")
	}

	parts := make([]string, 0, len(segs)+2)
	if rootPfx != "" {
		parts = append(parts, strings.TrimSuffix(rootPfx, "/"))
	}
	parts = append(parts, segs...)
	parts = append(parts, seg)
	return CheckKey(strings.Join(parts, "/") + "/")
}

// MakeDir 创建目录占位对象，key 须由 BuildDirKey 生成。
// 先按前缀探一次：目录“存在”与否由前缀决定，已有文件但没占位对象的目录同样算存在。
func MakeDir(ctx context.Context, key string) error {
	if err := Available(); err != nil {
		return err
	}
	if !strings.HasSuffix(key, "/") {
		return errors.New("目录 key 必须以 / 结尾")
	}

	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for o := range client.ListObjectsIter(cctx, bucket, minio.ListObjectsOptions{Prefix: key, Recursive: true}) {
		if o.Err != nil {
			return fmt.Errorf("检查文件夹是否存在失败: %w", o.Err)
		}
		return fmt.Errorf("文件夹 %s %w", strings.TrimSuffix(strings.TrimPrefix(key, rootPfx), "/"), ErrExists)
	}

	if _, err := client.PutObject(ctx, bucket, key, bytes.NewReader(nil), 0,
		minio.PutObjectOptions{ContentType: DirContentType}); err != nil {
		return fmt.Errorf("创建文件夹失败: %w", err)
	}
	return nil
}

// splitKey 拆出对象所在目录前缀与末段名称
func splitKey(key string) (dir, name string) {
	i := strings.LastIndex(key, "/")
	if i < 0 {
		return "", key
	}
	return key[:i+1], key[i+1:]
}

// toObject minio 对象信息 → 对外视图
func toObject(o minio.ObjectInfo) Object {
	isDir := strings.HasSuffix(o.Key, "/")
	dir, name := splitKey(strings.TrimSuffix(o.Key, "/"))
	ct := o.ContentType
	if ct == "" && !isDir {
		ct = GuessContentType(o.Key)
	}
	return Object{
		Key: o.Key, Name: name, Prefix: dir, Size: o.Size,
		ContentType: ct, ETag: o.ETag, LastModified: o.LastModified, IsDir: isDir,
	}
}

// ============================================================
// 桶操作
// ============================================================

// 列桶排序字段：与前端表头一一对应；空串表示按存储自然顺序（key 升序）
const (
	Sort_Name         = "name"
	Sort_Prefix       = "prefix"
	Sort_Size         = "size"
	Sort_ContentType  = "contentType"
	Sort_LastModified = "lastModified"
)

// ListOptions 列桶入参
type ListOptions struct {
	Prefix    string // 桶内前缀，需落在受管根之下
	Recursive bool   // true 平铺所有对象；false 按 / 分层返回目录
	Offset    int
	Limit     int
	SortBy    string // 见 Sort_* 常量，空则不排
	SortDesc  bool
}

// sortObjects 按指定字段排序。目录（IsDir）恒排在文件前，不受升降序影响——
// 平铺列表里目录混在文件中基本没法用。同值按 key 兜底，保证跨页顺序稳定。
func sortObjects(list []Object, by string, desc bool) {
	if by == "" {
		return
	}
	compare := func(a, b Object) int {
		switch by {
		case Sort_Name:
			if c := strings.Compare(a.Name, b.Name); c != 0 {
				return c
			}
		case Sort_Prefix:
			if c := strings.Compare(a.Prefix, b.Prefix); c != 0 {
				return c
			}
		case Sort_Size:
			if a.Size != b.Size {
				return cmpInt(a.Size, b.Size)
			}
		case Sort_ContentType:
			if c := strings.Compare(a.ContentType, b.ContentType); c != 0 {
				return c
			}
		case Sort_LastModified:
			if !a.LastModified.Equal(b.LastModified) {
				if a.LastModified.Before(b.LastModified) {
					return -1
				}
				return 1
			}
		}
		return strings.Compare(a.Key, b.Key)
	}

	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		if a.IsDir {
			// 目录不跟升降序：目录没有“大小/类型”，按 key 升序固定住，
			// 切换排序时它们不会跳来跳去
			return strings.Compare(a.Key, b.Key) < 0
		}
		c := compare(a, b)
		if desc {
			return c > 0
		}
		return c < 0
	})
}

// cmpInt 三态整数比较，避免手写分支时漏相等情况
func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// List 扫桶取一页。recursive=true 平铺所有对象；false 时按 / 分层，目录以 IsDir 条目返回。
// Total 是本次扫描到的条目数（Truncated 时不代表桶内真实总量），供前端分页控件使用。
// 排序作用在整个扫描结果上，所以先把条目收齐再排序、再按 offset/limit 切片；
// 内存上限由 ScanCap 兜住（最多 1 万条对象元数据）。
func List(ctx context.Context, opt ListOptions) (ListPage, error) {
	if err := Available(); err != nil {
		return ListPage{}, err
	}
	limit := opt.Limit
	if limit <= 0 {
		limit = config.Config.RUSTFS.ListMaxKeys
	}
	if limit > MaxListPage {
		limit = MaxListPage
	}
	offset := opt.Offset
	if offset < 0 {
		offset = 0
	}

	// 前缀同样要在受管根之下：给 ListObjects 的是桶内完整前缀
	full := strings.TrimSpace(opt.Prefix)
	if full != "" {
		if rootPfx != "" && !strings.HasPrefix(full, rootPfx) {
			full = rootPfx + strings.TrimPrefix(full, "/")
		}
		var err error
		if full, err = CheckKey(full); err != nil {
			return ListPage{}, err
		}
		if !strings.HasSuffix(full, "/") {
			full += "/"
		}
	}

	all := make([]Object, 0, limit)
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()

	for o := range client.ListObjectsIter(cctx, bucket, minio.ListObjectsOptions{
		Prefix: full, Recursive: opt.Recursive,
	}) {
		if o.Err != nil {
			return ListPage{}, fmt.Errorf("列桶失败: %w", o.Err)
		}
		all = append(all, toObject(o))
		if len(all) >= ScanCap {
			break
		}
	}

	truncated := len(all) >= ScanCap
	sortObjects(all, opt.SortBy, opt.SortDesc)

	if offset > len(all) {
		offset = len(all)
	}
	end := offset + limit
	if end > len(all) {
		end = len(all)
	}
	return ListPage{
		Objects:   all[offset:end],
		Total:     len(all),
		Truncated: truncated,
		HasMore:   truncated || end < len(all),
	}, nil
}

// PresignPut 生成直传 URL。Content-Type 不参与签名，浏览器照常带上，
// 对象元数据里存到的仍是真实类型；这里同时回显给前端，避免两边写不一致。
func PresignPut(ctx context.Context, key, contentType string) (Presigned, error) {
	if err := Available(); err != nil {
		return Presigned{}, err
	}
	key, err := CheckKey(key)
	if err != nil {
		return Presigned{}, err
	}
	if contentType == "" {
		contentType = GuessContentType(key)
	}

	ttl := presignTTL()
	u, err := presign.PresignedPutObject(ctx, bucket, key, ttl)
	if err != nil {
		return Presigned{}, fmt.Errorf("生成上传地址失败: %w", err)
	}
	return Presigned{URL: u.String(), Method: "PUT", Key: key, ContentType: contentType, Expires: time.Now().Add(ttl)}, nil
}

// PresignGet 生成直读 URL；asDownload=true 时通过 response-content-disposition 强制另存为。
func PresignGet(ctx context.Context, key string, asDownload bool, fileName string) (Presigned, error) {
	return PresignGetTTL(ctx, key, asDownload, fileName, presignTTL())
}

// PresignGetTTL 按指定有效期生成直读 URL；ttl 越界收敛到 [MinPresignTTL, MaxPresignTTL]。
// 媒体下载固定用 handler 侧的 2 小时常量，不受 RUSTFS.presignTTL（默认 15 分钟）影响。
func PresignGetTTL(ctx context.Context, key string, asDownload bool, fileName string, ttl time.Duration) (Presigned, error) {
	if err := Available(); err != nil {
		return Presigned{}, err
	}
	key, err := CheckKey(key)
	if err != nil {
		return Presigned{}, err
	}
	switch {
	case ttl < MinPresignTTL:
		ttl = MinPresignTTL
	case ttl > MaxPresignTTL:
		ttl = MaxPresignTTL
	}

	var params url.Values
	if asDownload {
		if fileName == "" {
			_, fileName = splitKey(key)
		}
		if fileName = cleanFileName(fileName); fileName == "" {
			fileName = "download"
		}
		params = url.Values{}
		// 文件名可能含中文，RFC 5987 的 filename* 才是浏览器通用写法，同时给 ASCII 兜底
		params.Set("response-content-disposition",
			fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`,
				asciiFallback(fileName), url.PathEscape(fileName)))
	}

	u, err := presign.PresignedGetObject(ctx, bucket, key, ttl, params)
	if err != nil {
		return Presigned{}, fmt.Errorf("生成读取地址失败: %w", err)
	}
	return Presigned{URL: u.String(), Method: "GET", Key: key, Expires: time.Now().Add(ttl)}, nil
}

// asciiFallback 把非 ASCII 文件名换成安全占位，供 Content-Disposition 的老式 filename 参数使用
func asciiFallback(name string) string {
	ext := path.Ext(name)
	base := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '_'
	}, strings.TrimSuffix(name, ext))
	if base == "" {
		base = "download"
	}
	return base + strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '.' {
			return r
		}
		return -1
	}, ext)
}

// Remove 删除对象。key 必须已在受管前缀下，目录前缀（以 / 结尾）不允许走这里。
func Remove(ctx context.Context, key string) error {
	if err := Available(); err != nil {
		return err
	}
	key, err := CheckKey(key)
	if err != nil {
		return err
	}
	if strings.HasSuffix(key, "/") {
		return errors.New("不能删除目录前缀，请逐个删除文件")
	}
	if err := client.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("删除对象失败: %w", err)
	}
	return nil
}

// RemoveDir 递归删除目录：先列出前缀下全部对象（含目录自身的 0 字节占位对象），
// 再批量删除。返回扫描到的对象数；S3 语义下删除不存在的对象也算成功，故该值即发出删除的数量。
func RemoveDir(ctx context.Context, prefix string) (int, error) {
	if err := Available(); err != nil {
		return 0, err
	}
	prefix, err := CheckKey(prefix)
	if err != nil {
		return 0, err
	}
	if !strings.HasSuffix(prefix, "/") {
		return 0, errors.New("仅支持删除以 / 结尾的目录")
	}
	keys := make([]string, 0, 32)
	for o := range client.ListObjectsIter(ctx, bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
		if o.Err != nil {
			return 0, fmt.Errorf("列出目录内容失败: %w", o.Err)
		}
		keys = append(keys, o.Key)
	}
	if len(keys) == 0 {
		return 0, nil
	}
	ch := make(chan minio.ObjectInfo, len(keys))
	for _, k := range keys {
		ch <- minio.ObjectInfo{Key: k}
	}
	close(ch)
	for rmErr := range client.RemoveObjects(ctx, bucket, ch, minio.RemoveObjectsOptions{}) {
		if rmErr.Err != nil {
			return 0, fmt.Errorf("删除对象 %s 失败: %w", rmErr.ObjectName, rmErr.Err)
		}
	}
	return len(keys), nil
}

// ============================================================
// 服务端直写/直读（组态内容）
// ============================================================
//
// 为什么组态不走媒体那套预签名：浏览器拿到预签名地址就是"我写什么算什么"，
// 而画面要求 SVG / 规则 JSON / 编辑器工程 / 缩略图 四个对象必须成对落到同一个版本目录，
// 且库里存的 key 与内容哈希要对得上。只有服务端自己写字节，才能先把四个对象写完、
// 再在一个事务里拨版本指针；预签名做不到这个顺序保证。

// PutBytes 服务端直写对象内容。contentType 留空则按扩展名推断。
// 空内容一律拒绝：组态里空 SVG/空 JSON 只会让运行时拿到一个“存在但不可用”的版本。
func PutBytes(ctx context.Context, key string, data []byte, contentType string) error {
	if err := Available(); err != nil {
		return err
	}
	key, err := CheckKey(key)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return fmt.Errorf("对象 %s 内容为空，拒绝写入", key)
	}
	if len(data) > Put_Max_Bytes {
		return fmt.Errorf("对象内容超过直写上限 %d 字节（当前 %d）", Put_Max_Bytes, len(data))
	}
	if contentType == "" {
		contentType = GuessContentType(key)
	}
	if _, err := client.PutObject(ctx, bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType}); err != nil {
		return fmt.Errorf("写入对象失败(%s): %w", key, err)
	}
	return nil
}

// Stat 读取单个对象的真实元数据（上传确认用，只发 HEAD 不读字节）。
// 对象不存在返回 ErrNotFound，存储不可用返回 ErrDisabled/初始化错误。
func Stat(ctx context.Context, key string) (Object, error) {
	if err := Available(); err != nil {
		return Object{}, err
	}
	key, err := CheckKey(key)
	if err != nil {
		return Object{}, err
	}

	info, err := client.StatObject(ctx, bucket, key, minio.StatObjectOptions{})
	if err != nil {
		if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
			return Object{}, fmt.Errorf("%w: %s", ErrNotFound, key)
		}
		return Object{}, fmt.Errorf("读取对象元数据失败(%s): %w", key, err)
	}
	return toObject(info), nil
}

// Open 读取对象字节流，供 Core 代理下载。
// 浏览器与存储不在同一网段时（内网 endpoint 不可直连），302 预签名地址会打不开，
// 此时由本服务读桶再写回浏览器。调用方必须关闭返回的 ReadCloser。
// 对象不存在返回 ErrNotFound，存储不可用返回 ErrDisabled / 初始化错误。
func Open(ctx context.Context, key string) (io.ReadCloser, Object, error) {
	if err := Available(); err != nil {
		return nil, Object{}, err
	}
	key, err := CheckKey(key)
	if err != nil {
		return nil, Object{}, err
	}

	obj, err := client.GetObject(ctx, bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, Object{}, fmt.Errorf("读取对象失败(%s): %w", key, err)
	}
	// minio 把 404 延迟到首次读取：先 Stat 一次，避免把「对象不存在」当成空内容返回
	info, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
			return nil, Object{}, fmt.Errorf("%w: %s", ErrNotFound, key)
		}
		return nil, Object{}, fmt.Errorf("读取对象元数据失败(%s): %w", key, err)
	}
	return obj, toObject(info), nil
}

// ScanAll 全量扫描受管前缀下的所有对象（最多 ScanCap 条），供元数据全量对齐使用。
// 不受单页上限限制：这是后台同步而不是前端分页，返回 truncated=true 表示触到扫描上限。
func ScanAll(ctx context.Context) (list []Object, truncated bool, err error) {
	if err := Available(); err != nil {
		return nil, false, err
	}
	all := make([]Object, 0, 256)
	for o := range client.ListObjectsIter(ctx, bucket, minio.ListObjectsOptions{Prefix: rootPfx, Recursive: true}) {
		if o.Err != nil {
			return nil, false, fmt.Errorf("扫描桶失败: %w", o.Err)
		}
		all = append(all, toObject(o))
		if len(all) >= ScanCap {
			return all, true, nil
		}
	}
	return all, false, nil
}
