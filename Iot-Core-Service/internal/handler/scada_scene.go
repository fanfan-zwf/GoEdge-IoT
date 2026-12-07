/*
* 日期: 2026.11.29
* 作者: 范范zwf
* 作用: 组态画面 HTTP 层（scene/*）。对应《组态平台设计文档 v2.0》§6.3 与 §7.3。
*
*       画面数据是"三段式"：stage（画布参数）+ svg_xml（画面唯一真相）+ binding_json
*       （绑定配置）。保存时解析 binding_json 做字段级校验，错误只回显不阻断；运行时只认
*       status=published 的画面，编辑页用 preview=true 取当前内容。
*
*       校验分级（与 v1 一致，很重要）：
*         · save：结构和类型错误只回显在 check 里，不阻断保存——用户画了半小时的图，
*           不能因为一个点位还没录入就全丢；
*         · publish：check 里有 error 即 409，并提示第一条错误与总数。
 */
package handler

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"core/internal/repo/mysql"

	"github.com/gin-gonic/gin"
)

// 画布尺寸范围：太小放不下图元，太大浏览器渲染与缩略图都会卡
const (
	scadaStageMin = 320
	scadaStageMax = 7680
)

var scadaBgColorRe = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// ============================================================
// SVG 解析与绑定 JSON 校验
// ============================================================

// scadaSvgInfo SVG 结构摘要：合法元素 id 清单与 data-title 映射
type scadaSvgInfo struct {
	Ids    map[string]bool   // 全部 id（含辅助节点）
	Elems  map[string]bool   // 只含 elem_ 前缀的图元 id
	Titles map[string]string // id → data-title
}

// scadaParseSvg 只做结构校验：根元素必须是 <svg>、不能带 <script>、XML 能完整解析。
// 语义校验（属性名/值类型）在前端编辑器与 validator.ts 里做，后端不重复实现一份规则。
func scadaParseSvg(raw string) (*scadaSvgInfo, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, fmt.Errorf("SVG 内容不能为空")
	}
	dec := xml.NewDecoder(strings.NewReader(s))
	info := &scadaSvgInfo{Ids: map[string]bool{}, Elems: map[string]bool{}, Titles: map[string]string{}}
	rootSeen := false
	depth := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("SVG XML 解析失败：%v", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if !rootSeen {
				if name != "svg" {
					return nil, fmt.Errorf("SVG 根元素必须是 <svg>，收到 <%s>", t.Name.Local)
				}
				rootSeen = true
				depth = 1
				continue
			}
			depth++
			if name == "script" || name == "foreignobject" || name == "iframe" {
				return nil, fmt.Errorf("SVG 不允许包含 <%s>（运行页只接受纯矢量内容）", t.Name.Local)
			}
			id := scadaAttr(t, "id")
			if id != "" {
				info.Ids[id] = true
				if strings.HasPrefix(id, "elem_") {
					info.Elems[id] = true
				}
				if title := scadaAttr(t, "data-title"); title != "" {
					info.Titles[id] = title
				}
			}
		case xml.EndElement:
			depth--
		}
	}
	if !rootSeen {
		return nil, fmt.Errorf("缺少 <svg> 根元素")
	}
	return info, nil
}

// scadaAttr 读属性（大小写不敏感；SVG 里 data-title 一律小写，但粘贴内容可能不规范）
func scadaAttr(el xml.StartElement, name string) string {
	for _, a := range el.Attr {
		if strings.EqualFold(a.Name.Local, name) {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}

// scadaBindFile 前端 BindingFile 的服务端视图（只取落库与校验需要的字段）
type scadaBindFile struct {
	Version   string           `json:"version"`
	SceneCode string           `json:"sceneCode"`
	Points    []scadaBindPoint `json:"points"`
	Bindings  []scadaBindEntry `json:"bindings"`
	Events    json.RawMessage  `json:"events"`
	Runtime   json.RawMessage  `json:"runtime"`
}

type scadaBindPoint struct {
	Tag       string `json:"tag"`
	PointName string `json:"pointName"`
	DataType  string `json:"dataType"`
	Unit      string `json:"unit"`
	Group     string `json:"group"`
}

type scadaBindEntry struct {
	ElementId  string          `json:"elementId"`
	Prop       string          `json:"prop"`
	TargetType string          `json:"targetType"`
	Tag        string          `json:"tag"`
	Calc       string          `json:"calc"`
	Conditions []scadaBindCond `json:"conditions"`
	Default    json.RawMessage `json:"default"`
	Invalid    json.RawMessage `json:"invalid"`
	Format     json.RawMessage `json:"format"`
	Enabled    *bool           `json:"enabled"`
	Priority   int             `json:"priority"`
	Selector   string          `json:"selector"`
	Remark     string          `json:"remark"`
}

type scadaBindCond struct {
	Op     string          `json:"op"`
	Val    json.RawMessage `json:"val"`
	Result json.RawMessage `json:"result"`
}

// scadaCheckIssue 单条校验问题；Level=error 会阻断发布，warn 只提示
type scadaCheckIssue struct {
	Level string `json:"level"`
	Field string `json:"field"`
	Index int    `json:"index"`
	Msg   string `json:"msg"`
}

// scadaCheckResult 保存/发布回显的校验结论
type scadaCheckResult struct {
	Errors   []scadaCheckIssue `json:"errors"`
	Warnings []scadaCheckIssue `json:"warnings"`
	Elements int               `json:"elements"`
	Bindings int               `json:"bindings"`
	Points   int               `json:"points"`
}

func (r *scadaCheckResult) add(level, field string, index int, format string, a ...any) {
	issue := scadaCheckIssue{Level: level, Field: field, Index: index, Msg: fmt.Sprintf(format, a...)}
	if level == "error" {
		r.Errors = append(r.Errors, issue)
		return
	}
	r.Warnings = append(r.Warnings, issue)
}

// 条件算子，与前端 types/view-config.ts 的 ConditionOp 一一对应
var scadaConditionOps = map[string]bool{
	"eq": true, "ne": true, "gt": true, "gte": true, "lt": true, "lte": true,
	"between": true, "in": true, "nin": true, "isNull": true, "notNull": true,
	"regex": true, "always": true,
}

// scadaScalar JSON 标量 → 展示文本；对象/数组返回紧凑 JSON
func scadaScalar(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return strings.TrimSpace(string(raw))
	}
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// scadaCheckBinding 校验绑定 JSON（字段级），返回错误/告警与计数。
// 绑定不落派生表：真相只有 scene.binding_json，编辑器与运行期都直接读它。
func scadaCheckBinding(svg *scadaSvgInfo, file *scadaBindFile) *scadaCheckResult {
	res := &scadaCheckResult{
		Errors:   make([]scadaCheckIssue, 0),
		Warnings: make([]scadaCheckIssue, 0),
		Elements: len(svg.Elems),
		Bindings: len(file.Bindings),
	}
	seen := make(map[string]int, len(file.Bindings)) // elementId#prop → 首个下标
	tags := make(map[string]bool, len(file.Bindings))

	for i, e := range file.Bindings {
		field := fmt.Sprintf("bindings[%d]", i)
		elementId := strings.TrimSpace(e.ElementId)
		prop := strings.TrimSpace(e.Prop)
		if elementId == "" {
			res.add("error", field, i, "elementId 不能为空")
			continue
		}
		if !svg.Ids[elementId] {
			res.add("error", field, i, "图元 %s 在 SVG 里不存在（可能已被删除）", elementId)
			continue
		}
		if prop == "" {
			res.add("error", field, i, "prop 不能为空")
			continue
		}
		if e.Enabled != nil && !*e.Enabled {
			continue // 已停用的绑定不落汇总，也不参与发布校验
		}
		if !scadaPropTypes[strings.TrimSpace(e.TargetType)] {
			res.add("error", field, i, "目标类型 %q 不合法（number/boolean/string/color/enum-svg）", e.TargetType)
			continue
		}
		if e.TargetType == "boolean" && prop != "text" {
			res.add("error", field, i, "布尔值只能输出到 text（属性 %s 不接受 true/false）", prop)
		}
		if len(e.Default) == 0 {
			res.add("error", field, i, "缺少兜底默认值 default")
		}

		for ci, c := range e.Conditions {
			op := strings.TrimSpace(c.Op)
			if !scadaConditionOps[op] {
				res.add("error", fmt.Sprintf("%s.conditions[%d]", field, ci), i, "算子 %q 不支持", c.Op)
				continue
			}
			if len(c.Result) == 0 {
				res.add("error", fmt.Sprintf("%s.conditions[%d]", field, ci), i, "缺少命中值 result")
			}
			if op == "regex" {
				if _, err := regexp.Compile(scadaScalar(c.Val)); err != nil {
					res.add("error", fmt.Sprintf("%s.conditions[%d]", field, ci), i, "正则表达式不合法：%v", err)
				}
			}
		}

		key := elementId + "#" + prop
		if prev, ok := seen[key]; ok {
			res.add("warn", field, i, "同一图元属性在 bindings[%d] 已配置，按 priority 取其一", prev)
		} else {
			seen[key] = i
		}

		tag := strings.TrimSpace(e.Tag)
		if tag == "" {
			res.add("warn", field, i, "未绑定点位，只会输出静态默认值")
		} else {
			// 点位元信息随画面自带的 points 清单走，Core 不再维护全局字典；
			// 带 `[采集器]` 前缀的绑定自身已含归属，运行期直接按前缀路由
			tags[scadaTagBare(tag)] = true
		}

	}
	res.Points = len(tags)
	return res
}

// scadaParseBinding 解析绑定 JSON；空内容视为"没有任何绑定"。
func scadaParseBinding(raw json.RawMessage) (*scadaBindFile, error) {
	file := &scadaBindFile{Version: "1.0", Points: make([]scadaBindPoint, 0), Bindings: make([]scadaBindEntry, 0)}
	if len(raw) == 0 || string(raw) == "null" {
		return file, nil
	}
	if err := json.Unmarshal(raw, file); err != nil {
		return nil, fmt.Errorf("绑定 JSON 解析失败：%v", err)
	}
	return file, nil
}

// scadaEmptyBinding 空绑定文件（回显给编辑器的合法结构）
func scadaEmptyBinding(sceneCode string) string {
	b, _ := json.Marshal(map[string]any{
		"version": "1.0", "sceneCode": sceneCode,
		"points": []any{}, "bindings": []any{},
	})
	return string(b)
}

// scadaTagBare 取绑定 tag 的采集器裸 tag。
// 规范形态是 `[采集器标识]采集器裸 tag`（如 `[c0-ubuntu-scada01]/净水站/315/DB1/出水流量`），
// 与前端 src/utils/scadaTag.ts 的 parseScadaTag 同口径；无前缀的历史数据原样返回。
func scadaTagBare(raw string) string {
	tag := strings.TrimSpace(raw)
	if !strings.HasPrefix(tag, "[") {
		return tag
	}
	i := strings.Index(tag, "]")
	if i <= 1 {
		return tag
	}
	bare := strings.TrimSpace(tag[i+1:])
	if bare == "" {
		return tag
	}
	return bare
}

// scadaTagCollector 取绑定 tag 里声明的采集器标识；无前缀或非法形态返回空串。
// 仅作运维排查用：运行期前端直接按 `[采集器]` 前缀路由。
func scadaTagCollector(raw string) string {
	tag := strings.TrimSpace(raw)
	if !strings.HasPrefix(tag, "[") {
		return ""
	}
	i := strings.Index(tag, "]")
	if i <= 1 || strings.TrimSpace(tag[i+1:]) == "" {
		return ""
	}
	return strings.TrimSpace(tag[1:i])
}

// scadaSnapshotMeta 版本快照摘要（JSON 列）
func scadaSnapshotMeta(stage mysql.Scada_Stage_type, svg *scadaSvgInfo, res *scadaCheckResult) string {
	b, _ := json.Marshal(map[string]any{
		"width": stage.Width, "height": stage.Height, "bgColor": stage.BgColor,
		"elements": res.Elements, "bindings": res.Bindings, "points": res.Points,
	})
	return string(b)
}

// scadaFirstError 把校验结果压成一句可读的提示
func scadaFirstError(res *scadaCheckResult) string {
	if res == nil || len(res.Errors) == 0 {
		return ""
	}
	if len(res.Errors) == 1 {
		return res.Errors[0].Msg
	}
	return fmt.Sprintf("%s（共 %d 处问题）", res.Errors[0].Msg, len(res.Errors))
}

// ============================================================
// 3D 主文档与绑定校验（口径见《组态平台 3D 可视化设计文档》第 5、6 章）
// ============================================================

// scadaDoc3D 3D 主文档（scene.doc_json）的服务端视图：只取校验与统计需要的字段。
// transform/material/lighting/hotspots 等展示细节原样透传，后端不维护第二份规则——
// 与 2D 只校验 SVG 结构、不重写属性规则同一个口径。
type scadaDoc3D struct {
	Stage   json.RawMessage   `json:"stage"`
	Models  []scadaDoc3DModel `json:"models"`
	Nodes   []scadaDoc3DNode  `json:"nodes"`
	Cameras []json.RawMessage `json:"cameras"`
}

// scadaDoc3DModel 模型引用（设计文档 §5.3）
type scadaDoc3DModel struct {
	ModelId   string `json:"modelId"`
	Title     string `json:"title"`
	Url       string `json:"url"`
	SizeBytes int64  `json:"sizeBytes"`
	Triangles int    `json:"triangles"`
}

// scadaDoc3DNode 节点配置（设计文档 §5.4）：nodeId 必须与 glTF Object3D.name 一致
type scadaDoc3DNode struct {
	NodeId  string `json:"nodeId"`
	ModelId string `json:"modelId"`
	Title   string `json:"title"`
	Kind    string `json:"kind"`
}

// scadaBind3DFile 3D 绑定文件（设计文档 §6.1）：与 2D 同构，唯一区别是键名 nodeId 而非 elementId。
type scadaBind3DFile struct {
	Version   string             `json:"version"`
	SceneCode string             `json:"sceneCode"`
	Points    []scadaBindPoint   `json:"points"`
	Bindings  []scadaBind3DEntry `json:"bindings"`
	Runtime   json.RawMessage    `json:"runtime"`
}

type scadaBind3DEntry struct {
	NodeId     string          `json:"nodeId"`
	Prop       string          `json:"prop"` // three.js 属性路径，如 material.color / position.y
	TargetType string          `json:"targetType"`
	Tag        string          `json:"tag"`
	Calc       string          `json:"calc"`
	Conditions []scadaBindCond `json:"conditions"`
	Default    json.RawMessage `json:"default"`
	Invalid    json.RawMessage `json:"invalid"`
	Format     json.RawMessage `json:"format"`
	Enabled    *bool           `json:"enabled"`
	Priority   int             `json:"priority"`
	InputUnit  string          `json:"inputUnit"` // rotation.* 专用：rad 默认 / deg
	Remark     string          `json:"remark"`
}

// 3D 输出类型（设计文档 §6.4）：与 2D 的 number/boolean/string/color/enum-svg 不完全相同
var scadaProp3DTypes = map[string]bool{
	"color": true, "number": true, "boolean": true, "enum": true,
	"string": true, "vector3": true, "angle": true,
}

// scadaParseDoc3D 解析 3D 主文档并做结构级校验（models/nodes 的 id 非空且唯一）。
// 返回的 check 只含文档级问题；绑定问题由 scadaCheckBinding3D 另外追加。
func scadaParseDoc3D(raw json.RawMessage) (*scadaDoc3D, *scadaCheckResult, error) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil, nil, fmt.Errorf("3D 主文档不能为空")
	}
	doc := &scadaDoc3D{}
	if err := json.Unmarshal(raw, doc); err != nil {
		return nil, nil, fmt.Errorf("3D 主文档 JSON 解析失败：%v", err)
	}
	res := &scadaCheckResult{Errors: make([]scadaCheckIssue, 0), Warnings: make([]scadaCheckIssue, 0)}

	// 模型清单：modelId 必填且唯一，缺 url 的模型加载不出来
	modelIds := make(map[string]bool, len(doc.Models))
	for i, m := range doc.Models {
		field := fmt.Sprintf("models[%d]", i)
		id := strings.TrimSpace(m.ModelId)
		if id == "" {
			res.add("error", field, i, "modelId 不能为空")
			continue
		}
		if modelIds[id] {
			res.add("error", field, i, "modelId %s 重复", id)
			continue
		}
		modelIds[id] = true
		if strings.TrimSpace(m.Url) == "" {
			res.add("error", field, i, "模型 %s 缺少文件地址 url", id)
		}
	}

	// 节点清单：nodeId 必填且画面内唯一（它就是绑定与跨画面 focus 的键）
	nodeIds := make(map[string]bool, len(doc.Nodes))
	for i, n := range doc.Nodes {
		field := fmt.Sprintf("nodes[%d]", i)
		id := strings.TrimSpace(n.NodeId)
		if id == "" {
			res.add("error", field, i, "nodeId 不能为空（必须与 glTF Object3D.name 一致）")
			continue
		}
		if nodeIds[id] {
			res.add("error", field, i, "nodeId %s 重复（同一画面内必须唯一）", id)
			continue
		}
		nodeIds[id] = true
		if mid := strings.TrimSpace(n.ModelId); mid != "" && !modelIds[mid] {
			res.add("warn", field, i, "节点 %s 归属的模型 %s 不在 models 清单里", id, mid)
		}
	}
	res.Elements = len(nodeIds)
	return doc, res, nil
}

// scadaParseBinding3D 解析 3D 绑定 JSON；空内容视为"没有任何绑定"。
func scadaParseBinding3D(raw json.RawMessage) (*scadaBind3DFile, error) {
	file := &scadaBind3DFile{Version: "1.0", Points: make([]scadaBindPoint, 0), Bindings: make([]scadaBind3DEntry, 0)}
	if len(raw) == 0 || string(raw) == "null" {
		return file, nil
	}
	if err := json.Unmarshal(raw, file); err != nil {
		return nil, fmt.Errorf("绑定 JSON 解析失败：%v", err)
	}
	return file, nil
}

// scadaCheckBinding3D 校验 3D 绑定（字段级）：目标改 nodeId + three.js 属性路径，其余规则与 2D 一致。
func scadaCheckBinding3D(doc *scadaDoc3D, file *scadaBind3DFile) *scadaCheckResult {
	res := &scadaCheckResult{
		Errors:   make([]scadaCheckIssue, 0),
		Warnings: make([]scadaCheckIssue, 0),
		Elements: len(doc.Nodes),
		Bindings: len(file.Bindings),
	}
	nodeIds := make(map[string]bool, len(doc.Nodes))
	for _, n := range doc.Nodes {
		nodeIds[strings.TrimSpace(n.NodeId)] = true
	}
	seen := make(map[string]int, len(file.Bindings)) // nodeId#prop → 首个下标
	tags := make(map[string]bool, len(file.Bindings))

	for i, e := range file.Bindings {
		field := fmt.Sprintf("bindings[%d]", i)
		nodeId := strings.TrimSpace(e.NodeId)
		prop := strings.TrimSpace(e.Prop)
		if nodeId == "" {
			res.add("error", field, i, "nodeId 不能为空")
			continue
		}
		if !nodeIds[nodeId] {
			res.add("error", field, i, "节点 %s 在 doc.nodes 里不存在（可能已被删除）", nodeId)
			continue
		}
		if prop == "" {
			res.add("error", field, i, "prop 不能为空（如 material.color / position.y / visible）")
			continue
		}
		if strings.Contains(prop, "..") {
			res.add("error", field, i, "属性路径 %q 非法", prop)
			continue
		}
		if e.Enabled != nil && !*e.Enabled {
			continue // 已停用的绑定不参与发布校验
		}
		if !scadaProp3DTypes[strings.TrimSpace(e.TargetType)] {
			res.add("error", field, i, "目标类型 %q 不合法（color/number/boolean/enum/string/vector3/angle）", e.TargetType)
			continue
		}
		if len(e.Default) == 0 {
			res.add("error", field, i, "缺少兜底默认值 default")
		}

		for ci, c := range e.Conditions {
			op := strings.TrimSpace(c.Op)
			if !scadaConditionOps[op] {
				res.add("error", fmt.Sprintf("%s.conditions[%d]", field, ci), i, "算子 %q 不支持", c.Op)
				continue
			}
			if len(c.Result) == 0 {
				res.add("error", fmt.Sprintf("%s.conditions[%d]", field, ci), i, "缺少命中值 result")
			}
			if op == "regex" {
				if _, err := regexp.Compile(scadaScalar(c.Val)); err != nil {
					res.add("error", fmt.Sprintf("%s.conditions[%d]", field, ci), i, "正则表达式不合法：%v", err)
				}
			}
		}

		key := nodeId + "#" + prop
		if prev, ok := seen[key]; ok {
			res.add("warn", field, i, "同一节点属性在 bindings[%d] 已配置，按 priority 取其一", prev)
		} else {
			seen[key] = i
		}

		if tag := strings.TrimSpace(e.Tag); tag == "" {
			res.add("warn", field, i, "未绑定点位，只会输出静态默认值")
		} else {
			tags[scadaTagBare(tag)] = true
		}
	}
	res.Points = len(tags)
	return res
}

// scadaModelManifest 3D 模型清单（scene.model_manifest 列）：只存交付指标，不存正文。
// 空清单写空串（落库时 NULLIF 成 NULL）。
func scadaModelManifest(doc *scadaDoc3D) string {
	if doc == nil || len(doc.Models) == 0 {
		return ""
	}
	manifest := make([]map[string]any, 0, len(doc.Models))
	for _, m := range doc.Models {
		manifest = append(manifest, map[string]any{
			"modelId": m.ModelId, "title": m.Title, "url": m.Url,
			"sizeBytes": m.SizeBytes, "triangles": m.Triangles,
		})
	}
	b, _ := json.Marshal(manifest)
	return string(b)
}

// scadaSnapshotMeta3D 3D 版本快照摘要（与 2D 同构，元素数换成模型/节点数）
func scadaSnapshotMeta3D(stage mysql.Scada_Stage_type, doc *scadaDoc3D, res *scadaCheckResult) string {
	b, _ := json.Marshal(map[string]any{
		"width": stage.Width, "height": stage.Height, "bgColor": stage.BgColor,
		"sceneType": mysql.Scada_Type_3D,
		"models":    len(doc.Models), "nodes": len(doc.Nodes),
		"bindings": res.Bindings, "points": res.Points,
	})
	return string(b)
}

// ============================================================
// 画面接口
// ============================================================

type scadaSceneListRequest struct {
	ProjectId uint64 `json:"projectId"`
	Keyword   string `json:"keyword"`
	Status    string `json:"status"`
	SceneType string `json:"sceneType"` // 2d | 3d | hybrid；空=不限
	Page      uint   `json:"page"`
	PageSize  uint   `json:"pageSize"`
}

type scadaSceneContentRequest struct {
	Id        uint64 `json:"id"`
	SceneCode string `json:"sceneCode"`
	Preview   bool   `json:"preview"` // true=编辑页取当前内容；false=运行页只认已发布
}

type scadaSceneSaveRequest struct {
	Id           *uint64         `json:"id"`
	ProjectId    uint64          `json:"projectId"`
	SceneCode    string          `json:"sceneCode"`
	SceneName    string          `json:"sceneName"`
	SceneType    string          `json:"sceneType"` // 2d | 3d | hybrid；空=2d，建立后不可改
	StageWidth   *int            `json:"stageWidth"`
	StageHeight  *int            `json:"stageHeight"`
	BgColor      string          `json:"bgColor"`
	SvgXml       string          `json:"svgXml"` // 2D 正文
	Doc          json.RawMessage `json:"doc"`    // 3D 主文档（stage/models/nodes/cameras/lighting/hotspots）
	Binding      json.RawMessage `json:"binding"`
	ThumbnailUrl string          `json:"thumbnailUrl"`
	ChangeNote   string          `json:"changeNote"`
}

type scadaSceneCopyRequest struct {
	Id        uint64 `json:"id"`
	SceneCode string `json:"sceneCode"`
	SceneName string `json:"sceneName"`
}

type scadaSceneIdRequest struct {
	Id uint64 `json:"id"`
}

type scadaScenePublishRequest struct {
	Id         uint64 `json:"id"`
	ChangeNote string `json:"changeNote"`
}

type scadaSceneRollbackRequest struct {
	Id        uint64 `json:"id"`
	VersionNo int    `json:"versionNo"`
}

// scadaSceneContentResp 编辑器/运行页拿到的完整画面（doc/binding 以对象下发）
type scadaSceneContentResp struct {
	Id          uint64                 `json:"id"`
	ProjectId   uint64                 `json:"projectId"`
	ProjectCode string                 `json:"projectCode"`
	SceneCode   string                 `json:"sceneCode"`
	SceneName   string                 `json:"sceneName"`
	SceneType   string                 `json:"sceneType"`
	Status      string                 `json:"status"`
	VersionNo   int                    `json:"versionNo"`
	IsDraft     bool                   `json:"isDraft"`
	Stage       mysql.Scada_Stage_type `json:"stage"`
	SvgXml      string                 `json:"svgXml"`
	Doc         json.RawMessage        `json:"doc"` // 3D 主文档对象；2D 为空对象
	Binding     json.RawMessage        `json:"binding"`
	PublishedAt string                 `json:"publishedAt"`
}

// api_scada_scene_list 分页查画面
func api_scada_scene_list(ctx *gin.Context) {
	var req scadaSceneListRequest
	if !scadaBind(ctx, &req) {
		return
	}
	list, total, err := mysql.Scada_Scene_Query(ctx.Request.Context(), req.ProjectId,
		req.Keyword, req.Status, req.SceneType, req.Page, req.PageSize)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	ctx.Set("Response", []any{200, "ok", scadaPage{List: list, Total: total}})
}

// api_scada_scene_published 运行页下拉：只返回已发布画面
func api_scada_scene_published(ctx *gin.Context) {
	var req scadaSceneListRequest
	if !scadaBind(ctx, &req) {
		return
	}
	list, err := mysql.Scada_Scene_Published(ctx.Request.Context(), req.ProjectId, req.Keyword, req.SceneType)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	ctx.Set("Response", []any{200, "ok", list})
}

// api_scada_scene_content 取画面内容
func api_scada_scene_content(ctx *gin.Context) {
	var req scadaSceneContentRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.Id == 0 && strings.TrimSpace(req.SceneCode) == "" {
		scadaBadReq(ctx, "画面 id 与 sceneCode 至少给一个")
		return
	}
	c, found, err := mysql.Scada_Scene_Content(ctx.Request.Context(), req.Id, req.SceneCode)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	if !found {
		scadaNotFound(ctx, "画面不存在")
		return
	}
	if !req.Preview && c.Status != mysql.Scada_Status_Published {
		scadaNotFound(ctx, "画面 %s 当前状态为 %s，未发布不可访问", c.SceneCode, c.Status)
		return
	}
	// 图片地址原样返回：库里存的就是相对 `/api/v1.0/config/media/download?Path=<key>`，
	// 运行页 / 编辑器挂载后由前端补 origin，后端不改写 SVG。
	ctx.Set("Response", []any{200, "ok", scadaSceneContentResp{
		Id: c.Id, ProjectId: c.ProjectId, ProjectCode: c.ProjectCode,
		SceneCode: c.SceneCode, SceneName: c.SceneName, SceneType: c.SceneType, Status: c.Status,
		VersionNo: c.VersionNo, IsDraft: c.IsDraft || req.Preview && c.Status != mysql.Scada_Status_Published,
		Stage: c.Stage, SvgXml: c.SvgXml,
		Doc:         scadaRawJSON(c.Doc, "{}"), // 3D 主文档；2D 为空对象
		Binding:     scadaRawJSON(c.Binding, scadaEmptyBinding(c.SceneCode)),
		PublishedAt: c.PublishedAt,
	}})
}

// api_scada_scene_save 保存画面（新增或覆盖）：写 scene + 版本快照 + 绑定汇总
func api_scada_scene_save(ctx *gin.Context) {
	var req scadaSceneSaveRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.ProjectId == 0 {
		scadaBadReq(ctx, "所属项目不能为空")
		return
	}
	name, err := scadaText("画面名称", req.SceneName, Scada_Name_Max, true)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}

	// 修改：先确认画面存在，并校验 scene_code 不可变
	var cur *mysql.Scada_Scene_type
	if req.Id != nil && *req.Id > 0 {
		row, found, err := mysql.Scada_Scene_Get(ctx.Request.Context(), *req.Id)
		if err != nil {
			ctx.Set("Response", []any{StatusMysql, err.Error()})
			return
		}
		if !found {
			scadaNotFound(ctx, "画面 %d 不存在", *req.Id)
			return
		}
		if code := strings.TrimSpace(req.SceneCode); code != "" && code != row.SceneCode {
			scadaBadReq(ctx, "画面编码建立后不可修改（当前 %s）", row.SceneCode)
			return
		}
		cur = &row
	}
	sceneCode := strings.TrimSpace(req.SceneCode)
	if cur != nil {
		sceneCode = cur.SceneCode
	} else {
		if sceneCode, err = scadaCheckKey("画面编码", sceneCode); err != nil {
			scadaBadReq(ctx, "%v", err)
			return
		}
	}

	// 项目必须存在且未删
	if _, found, err := mysql.Scada_Project_Get(ctx.Request.Context(), req.ProjectId); err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	} else if !found {
		scadaNotFound(ctx, "项目 %d 不存在", req.ProjectId)
		return
	}

	stage := mysql.Scada_Stage_type{Width: 1920, Height: 1080, BgColor: "#ffffff"}
	if req.StageWidth != nil {
		stage.Width = *req.StageWidth
	}
	if req.StageHeight != nil {
		stage.Height = *req.StageHeight
	}
	if stage.Width < scadaStageMin || stage.Width > scadaStageMax ||
		stage.Height < scadaStageMin || stage.Height > scadaStageMax {
		scadaBadReq(ctx, "画布尺寸需在 %d-%d 之间，收到 %dx%d", scadaStageMin, scadaStageMax, stage.Width, stage.Height)
		return
	}
	if bg := strings.TrimSpace(req.BgColor); bg != "" {
		if !scadaBgColorRe.MatchString(bg) {
			scadaBadReq(ctx, "背景色必须是 #rgb 或 #rrggbb，收到 %q", req.BgColor)
			return
		}
		stage.BgColor = strings.ToLower(bg)
	}

	// 画面类型：新建时指定（缺省 2d），建立后不可变——2D/3D 正文完全不同，改类型等于换画面。
	// 前端修改时可以不传 sceneType，以库里的值为准。
	sceneType := strings.TrimSpace(req.SceneType)
	if cur != nil {
		if sceneType != "" && sceneType != cur.SceneType {
			scadaBadReq(ctx, "画面类型建立后不可修改（当前 %s）", cur.SceneType)
			return
		}
		sceneType = cur.SceneType
	} else if sceneType == "" {
		sceneType = mysql.Scada_Type_2D
	}
	if !mysql.Scada_Type_Valid(sceneType) {
		scadaBadReq(ctx, "画面类型必须是 2d / 3d / hybrid，收到 %q", req.SceneType)
		return
	}

	// 正文按类型分支校验：2D 走 SVG + elementId 绑定，3D 走 doc_json + nodeId 绑定。
	// 两边都只回显问题、不阻断保存（publish 才阻断），错误分级与 2D 一致。
	var (
		check        *scadaCheckResult
		svgRaw       string
		docRaw       string
		manifest     string
		nodeCount    int
		snapshotMeta string
	)
	if sceneType == mysql.Scada_Type_2D {
		svg, err := scadaParseSvg(req.SvgXml)
		if err != nil {
			scadaBadReq(ctx, "%v", err)
			return
		}
		file, err := scadaParseBinding(req.Binding)
		if err != nil {
			scadaBadReq(ctx, "%v", err)
			return
		}
		check = scadaCheckBinding(svg, file)
		svgRaw = req.SvgXml
		snapshotMeta = scadaSnapshotMeta(stage, svg, check)
	} else {
		doc, docRes, err := scadaParseDoc3D(req.Doc)
		if err != nil {
			scadaBadReq(ctx, "%v", err)
			return
		}
		file, err := scadaParseBinding3D(req.Binding)
		if err != nil {
			scadaBadReq(ctx, "%v", err)
			return
		}
		bindRes := scadaCheckBinding3D(doc, file)
		// 文档级问题与绑定问题合并回显
		docRes.Errors = append(docRes.Errors, bindRes.Errors...)
		docRes.Warnings = append(docRes.Warnings, bindRes.Warnings...)
		docRes.Bindings = bindRes.Bindings
		docRes.Points = bindRes.Points
		check = docRes
		docRaw = string(req.Doc)
		manifest = scadaModelManifest(doc)
		nodeCount = len(doc.Nodes)
		snapshotMeta = scadaSnapshotMeta3D(stage, doc, check)
	}

	changeNote, err := scadaText("修改说明", req.ChangeNote, Scada_Remark_Max, false)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	if changeNote == "" {
		changeNote = "保存"
	}
	thumbnail, err := scadaText("缩略图地址", req.ThumbnailUrl, 500, false)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}

	// binding 原样回存（前端是真相，后端只做校验与派生），空则存空对象
	bindingRaw := strings.TrimSpace(string(req.Binding))
	if bindingRaw == "" || bindingRaw == "null" {
		bindingRaw = scadaEmptyBinding(sceneCode)
	}

	w := mysql.Scada_SceneSave_w{
		ProjectId: req.ProjectId, SceneCode: sceneCode, SceneName: name, SceneType: sceneType,
		StageWidth: stage.Width, StageHeight: stage.Height, BgColor: stage.BgColor,
		SvgXml: svgRaw, DocJson: docRaw, BindingJson: bindingRaw,
		ModelManifest: manifest, NodeCount: nodeCount, BindingCount: check.Bindings,
		ThumbnailUrl: thumbnail,
		ChangeNote:   changeNote, Operator: scadaCreatedBy(ctx),
		SnapshotMeta: snapshotMeta,
	}
	if cur != nil {
		w.SceneId = cur.Id
	}
	out, err := mysql.Scada_Scene_Save(ctx.Request.Context(), w)
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Update, gin.H{
		"action": "scada_scene_save", "id": out.Id, "sceneCode": sceneCode, "sceneType": sceneType,
		"versionNo": out.VersionNo, "created": out.Created,
		"bindings": check.Bindings, "errors": len(check.Errors), "warnings": len(check.Warnings),
	})
	ctx.Set("Response", []any{200, "ok", gin.H{
		"id": out.Id, "versionNo": out.VersionNo, "created": out.Created,
		"sceneCode": sceneCode, "sceneType": sceneType, "check": check,
	}})
}

// api_scada_scene_copy 复制画面：正文/画布/绑定整套拷一份
func api_scada_scene_copy(ctx *gin.Context) {
	var req scadaSceneCopyRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.Id == 0 {
		scadaBadReq(ctx, "源画面不能为空")
		return
	}
	code, err := scadaCheckKey("画面编码", req.SceneCode)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	name, err := scadaText("画面名称", req.SceneName, Scada_Name_Max, true)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	id, err := mysql.Scada_Scene_Copy(ctx.Request.Context(), req.Id, code, name, scadaCreatedBy(ctx))
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Add, gin.H{
		"action": "scada_scene_copy", "from": req.Id, "id": id, "sceneCode": code,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"id": id, "sceneCode": code}})
}

// api_scada_scene_del 批量删画面（版本与绑定一并清理）
func api_scada_scene_del(ctx *gin.Context) {
	var req scadaIdsRequest
	if !scadaBind(ctx, &req) {
		return
	}
	ids, err := scadaIds("待删除画面", req.Ids)
	if err != nil {
		scadaBadReq(ctx, "%v", err)
		return
	}
	deleted, err := mysql.Scada_Scene_Del(ctx.Request.Context(), ids)
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Del, gin.H{
		"action": "scada_scene_del", "ids": ids, "count": deleted,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"deleted": deleted}})
}

// api_scada_scene_publish 发布：先按当前内容重算一遍校验，有 error 即 409（不落状态）
func api_scada_scene_publish(ctx *gin.Context) {
	var req scadaScenePublishRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.Id == 0 {
		scadaBadReq(ctx, "画面不能为空")
		return
	}
	scene, found, err := mysql.Scada_Scene_Get(ctx.Request.Context(), req.Id)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	if !found {
		scadaNotFound(ctx, "画面 %d 不存在", req.Id)
		return
	}
	if scene.VersionNo < 1 {
		ctx.Set("Response", []any{409, "画面还没有保存过内容，请先保存再发布"})
		return
	}

	c, _, err := mysql.Scada_Scene_Content(ctx.Request.Context(), scene.Id, "")
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}

	// 发布前按类型重算校验：2D 走 SVG + elementId，3D 走 doc_json + nodeId
	var check *scadaCheckResult
	if scene.SceneType == mysql.Scada_Type_2D {
		svg, err := scadaParseSvg(c.SvgXml)
		if err != nil {
			ctx.Set("Response", []any{409, "发布前校验未通过：" + err.Error()})
			return
		}
		file, err := scadaParseBinding(json.RawMessage(c.Binding))
		if err != nil {
			ctx.Set("Response", []any{409, "发布前校验未通过：" + err.Error()})
			return
		}
		check = scadaCheckBinding(svg, file)
		if len(check.Errors) == 0 && len(svg.Elems) == 0 {
			ctx.Set("Response", []any{409, "发布前校验未通过：画面里至少需要一个图元"})
			return
		}
	} else {
		doc, docRes, err := scadaParseDoc3D(json.RawMessage(c.Doc))
		if err != nil {
			ctx.Set("Response", []any{409, "发布前校验未通过：" + err.Error()})
			return
		}
		file, err := scadaParseBinding3D(json.RawMessage(c.Binding))
		if err != nil {
			ctx.Set("Response", []any{409, "发布前校验未通过：" + err.Error()})
			return
		}
		bindRes := scadaCheckBinding3D(doc, file)
		docRes.Errors = append(docRes.Errors, bindRes.Errors...)
		docRes.Warnings = append(docRes.Warnings, bindRes.Warnings...)
		check = docRes
		if len(check.Errors) == 0 && len(doc.Nodes) == 0 {
			ctx.Set("Response", []any{409, "发布前校验未通过：3D 画面里至少需要一个节点"})
			return
		}
	}
	if len(check.Errors) > 0 {
		ctx.Set("Response", []any{409, "发布前校验未通过：" + scadaFirstError(check)})
		return
	}

	ok, err := mysql.Scada_Scene_Publish(ctx.Request.Context(), scene.Id, scadaCreatedBy(ctx))
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	if !ok {
		scadaNotFound(ctx, "画面 %d 不存在", scene.Id)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Update, gin.H{
		"action": "scada_scene_publish", "id": scene.Id, "sceneCode": scene.SceneCode,
		"sceneType": scene.SceneType, "versionNo": scene.VersionNo, "changeNote": clip(req.ChangeNote, Scada_Remark_Max),
	})
	ctx.Set("Response", []any{200, "ok", gin.H{
		"id": scene.Id, "status": mysql.Scada_Status_Published, "versionNo": scene.VersionNo,
	}})
}

// api_scada_scene_offline 下线：运行页不再可见，版本历史保留
func api_scada_scene_offline(ctx *gin.Context) {
	var req scadaSceneIdRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.Id == 0 {
		scadaBadReq(ctx, "画面不能为空")
		return
	}
	ok, err := mysql.Scada_Scene_Offline(ctx.Request.Context(), req.Id, scadaCreatedBy(ctx))
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	if !ok {
		scadaNotFound(ctx, "画面 %d 不存在", req.Id)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Update, gin.H{
		"action": "scada_scene_offline", "id": req.Id,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"id": req.Id, "status": mysql.Scada_Status_Offline}})
}

// api_scada_scene_versions 版本历史（新→旧）
func api_scada_scene_versions(ctx *gin.Context) {
	var req scadaSceneIdRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.Id == 0 {
		scadaBadReq(ctx, "画面不能为空")
		return
	}
	list, err := mysql.Scada_Scene_Versions(ctx.Request.Context(), req.Id)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	ctx.Set("Response", []any{200, "ok", gin.H{"sceneId": req.Id, "list": list}})
}

// api_scada_scene_rollback 回滚：把指定版本正文复制回画面并记一条新快照
func api_scada_scene_rollback(ctx *gin.Context) {
	var req scadaSceneRollbackRequest
	if !scadaBind(ctx, &req) {
		return
	}
	if req.Id == 0 || req.VersionNo <= 0 {
		scadaBadReq(ctx, "画面与版本号不能为空")
		return
	}
	scene, found, err := mysql.Scada_Scene_Get(ctx.Request.Context(), req.Id)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	if !found {
		scadaNotFound(ctx, "画面 %d 不存在", req.Id)
		return
	}
	svgRaw, docRaw, bindingRaw, found, err := mysql.Scada_Scene_VersionContent(ctx.Request.Context(), req.Id, req.VersionNo)
	if err != nil {
		ctx.Set("Response", []any{StatusMysql, err.Error()})
		return
	}
	if !found {
		scadaNotFound(ctx, "画面 %s 没有版本 %d", scene.SceneCode, req.VersionNo)
		return
	}

	// 回滚同样按画面类型解析对应正文：2D 读 svg_xml，3D 读 doc_json
	stage := mysql.Scada_Stage_type{Width: scene.StageWidth, Height: scene.StageHeight, BgColor: scene.BgColor}
	var (
		check        *scadaCheckResult
		snapshotMeta string
		svgOut       string
		docOut       string
	)
	if scene.SceneType == mysql.Scada_Type_2D {
		svg, err := scadaParseSvg(svgRaw)
		if err != nil {
			ctx.Set("Response", []any{409, "该版本内容已损坏：" + err.Error()})
			return
		}
		file, err := scadaParseBinding(json.RawMessage(bindingRaw))
		if err != nil {
			ctx.Set("Response", []any{409, "该版本绑定已损坏：" + err.Error()})
			return
		}
		check = scadaCheckBinding(svg, file)
		snapshotMeta = scadaSnapshotMeta(stage, svg, check)
		svgOut = svgRaw
	} else {
		doc, docRes, err := scadaParseDoc3D(json.RawMessage(docRaw))
		if err != nil {
			ctx.Set("Response", []any{409, "该版本 3D 主文档已损坏：" + err.Error()})
			return
		}
		file, err := scadaParseBinding3D(json.RawMessage(bindingRaw))
		if err != nil {
			ctx.Set("Response", []any{409, "该版本绑定已损坏：" + err.Error()})
			return
		}
		bindRes := scadaCheckBinding3D(doc, file)
		docRes.Errors = append(docRes.Errors, bindRes.Errors...)
		docRes.Warnings = append(docRes.Warnings, bindRes.Warnings...)
		check = docRes
		snapshotMeta = scadaSnapshotMeta3D(stage, doc, check)
		docOut = docRaw
	}

	newNo, err := mysql.Scada_Scene_Rollback(ctx.Request.Context(), req.Id, req.VersionNo,
		svgOut, docOut, bindingRaw, snapshotMeta,
		fmt.Sprintf("回滚自版本 %d", req.VersionNo), scadaCreatedBy(ctx))
	if err != nil {
		scadaFail(ctx, err)
		return
	}
	logOperate(ctx, mysql.Log_Type_Scada, mysql.Log_Operate_Update, gin.H{
		"action": "scada_scene_rollback", "id": req.Id, "fromVersion": req.VersionNo, "versionNo": newNo,
	})
	ctx.Set("Response", []any{200, "ok", gin.H{"id": req.Id, "versionNo": newNo, "check": check}})
}

// scada_scene_api_register 注册画面路由（挂在 /config/scada 组下）
func scada_scene_api_register(g *gin.RouterGroup) {
	g.POST("/scene/list", api_scada_scene_list)
	g.POST("/scene/published", api_scada_scene_published)
	g.POST("/scene/content", api_scada_scene_content)
	g.POST("/scene/save", api_scada_scene_save)
	g.POST("/scene/copy", api_scada_scene_copy)
	g.POST("/scene/del", api_scada_scene_del)
	g.POST("/scene/publish", api_scada_scene_publish)
	g.POST("/scene/offline", api_scada_scene_offline)
	g.POST("/scene/versions", api_scada_scene_versions)
	g.POST("/scene/rollback", api_scada_scene_rollback)
}
