/**
 * 组态画面数据模型（严格对齐《组态平台设计文档 v2.0》第 5 章）。
 *
 * 三条不变量，改这个文件前先确认没破坏：
 *
 * 1) `prop` 一律是 SVG 规范属性名原样（小写连字符），只有文本内容例外叫 `text`。
 *    属性名 === 绑定键 === 运行时 setAttribute 的参数，
 *    两处同一个字符串，没有映射表，也就没有映射错误。
 * 2) `targetType` 约束 result/default/invalid 的 JSON 值类型；类型不符运行时回退 default，
 *    绝不"猜着转"。唯一宽松项是 prop === 'text'，任何类型都转字符串。
 * 3) 一条绑定只改一个属性。同一元素改五个属性就写五条，各自独立求值、互不干扰。
 */

/** 图元类型，对应 SVG 标签 */
export type ElementType =
  | "rect"
  | "circle"
  | "ellipse"
  | "line"
  | "polyline"
  | "polygon"
  | "path"
  | "text"
  | "image"
  | "group";

/** 条件比较算子全集 */
export type ConditionOp =
  | "eq"
  | "ne"
  | "gt"
  | "gte"
  | "lt"
  | "lte"
  | "between"
  | "in"
  | "nin"
  | "isNull"
  | "notNull"
  | "regex"
  | "always";

/** 绑定属性的目标值类型 */
export type PropValueType = "number" | "boolean" | "string" | "color" | "enum-svg";

/** 点位数据类型（编辑器下拉与算子适配用） */
export type PointDataType = "int" | "float" | "bool" | "string";

/** 画面状态 */
export type SceneStatus = "draft" | "published" | "offline";

/** 绑定结果值的联合类型 */
export type BindingValue = number | boolean | string;

/**
 * 点位元信息。
 *
 * 全局字典已移除：这份数据只活在编辑器内存里（选点器回填 + 打开画面时从
 * binding.points 预填），保存时随 binding.points 落库，运行页据此建运行时字典。
 * 归属采集器以 tag 的 `[采集器]` 前缀为准，collectorId 仅作展示与兜底。
 */
export interface PointItem {
  /** 点位裸 TAG（不含 `[采集器]` 前缀，本地唯一键） */
  tag: string;
  /** 点位名称，下拉展示用 */
  pointName: string;
  dataType: PointDataType;
  unit?: string;
  group?: string;
  remark?: string;
  /** 归属采集器实例标识（t_collector.collector_key） */
  collectorId?: string;
  /** 读写模式，决定是否允许下发 */
  accessMode?: "read" | "write" | "readwrite";
}

/** 裸 tag → 点位元信息的字典（选点器、类型推断用） */
export type PointDict = Record<string, PointItem>;

/** 条件规则 */
export interface ConditionRule {
  op: ConditionOp;
  /** between: [min,max]；in/nin: 数组；isNull/notNull/always 可省略；布尔点位存 boolean */
  val?: number | string | boolean | Array<number | string | boolean>;
  /** 命中后返回的值，类型必须匹配 targetType */
  result: BindingValue;
}

/** 数字/字符串输出格式化 */
export interface FormatSpec {
  /** 小数位 0~4 */
  precision?: number;
  /** 单位后缀，如 " Hz" */
  unit?: string;
  /** 前缀 */
  prefix?: string;
  /** 千分位 */
  thousand?: boolean;
}

/** 单条属性绑定配置 */
export interface PropBinding {
  targetType: PropValueType;
  /** 绑定点位 TAG；为空表示不动态绑定，保留 SVG 静态值 */
  tag?: string;
  /** 前置计算表达式，变量固定为 value，如 "value * 100" */
  calc?: string;
  /** 条件列表：顺序匹配，命中第一条即返回 */
  conditions: ConditionRule[];
  /** 兜底默认值：全部未命中时返回 */
  default: BindingValue;
  /** 点位无效（无数据/质量坏/超时）时返回；未配置则用 default */
  invalid?: BindingValue;
  /** 是否启用，默认 true */
  enabled?: boolean;
  /** 同属性多绑定时的优先级，数值大者胜 */
  priority?: number;
  format?: FormatSpec;
  /** 组合场景下指向内部子元素 id */
  selector?: string;
  remark?: string;
}

/** binding.json 里的一条绑定：PropBinding + 目标元素与属性 */
export interface PropBindingEntry extends PropBinding {
  /** 对应 SVG 元素 id（elem_xxx） */
  elementId: string;
  /** 目标属性名，见 utils/prop-meta.ts */
  prop: string;
}

/* ============================ 交互事件（v2 扩展） ============================ */

/** 支持绑定的鼠标事件类型：单击 / 双击 / 右键菜单 */
export type ScadaEventType = "click" | "dblclick" | "contextmenu";

/**
 * 事件动作类型：写固定值 / 确认后写固定值 / 点击后输入再写 / 跳画面 / 弹窗画面 / 关弹窗。
 * promptWrite 是后加的类型，旧运行页遇到未知动作只告警，不会中断画面。
 */
export type ScadaActionType =
  | "writeTag"
  | "confirmWrite"
  | "promptWrite"
  | "openScreen"
  | "popupPanel"
  | "closePanel"
  | "openUrl";

/** promptWrite 的输入框参数：全部可选，不填只校验数字格式 */
export interface PromptWriteOptions {
  /** 输入框标题，缺省「写数据」 */
  title?: string;
  /** 输入框占位文案 */
  placeholder?: string;
  /** 允许的最小值（含） */
  min?: number;
  /** 允许的最大值（含） */
  max?: number;
  /** 小数位（0~4）；int 点位固定按 0 处理 */
  precision?: number;
  /** 输入框默认值 */
  defaultValue?: number;
}

/** 事件动作。所有动作参数在编辑器侧校验，运行时缺参只告警不中断 */
export interface ScadaAction {
  type: ScadaActionType;
  /** writeTag / confirmWrite / promptWrite 的目标点位（带 `[采集器]` 前缀） */
  tag?: string;
  /** writeTag / confirmWrite 的固定写入值：bool 用 true/false，数字用 number */
  value?: BindingValue;
  /** promptWrite 的输入框参数 */
  prompt?: PromptWriteOptions;
  /** openScreen / popupPanel 的目标画面编码 */
  code?: string;
  /** openScreen 且目标是 3D 画面时要聚焦的节点 ID（2D 目标忽略） */
  focus?: string;
  /** openUrl 的目标地址：只允许站内路径（以 / 开头且不以 // 开头） */
  url?: string;
  /** confirmWrite 的确认文案 */
  message?: string;
}

/** 一个元素上一种事件的绑定 */
export interface ScadaEventBinding {
  elementId: string;
  event: ScadaEventType;
  actions: ScadaAction[];
}

/**
 * 事件图元的悬停反馈：只对配置了事件的元素生效。
 * color 缺省时默认「整图变深」，填了颜色则按该色罩染（保留图元明暗与文字）。
 */
export interface ScadaHoverEffect {
  /** 对应 SVG 元素 id（elem_xxx） */
  elementId: string;
  /** 悬停罩染色（#rgb / #rrggbb），缺省表示默认变深 */
  color?: string;
}

/* ============================ 画面与绑定文件 ============================ */

/** 绑定配置文件整体结构 */
export interface BindingFile {
  /** 结构版本，当前 "1.0" */
  version: string;
  /** 画面编码，便于校验绑定与画面是否配套 */
  sceneCode: string;
  /** 该画面用到的点位（冗余清单：运行页据此预订阅并建字典） */
  points: Array<{
    tag: string;
    pointName: string;
    dataType: PointDataType;
    unit?: string;
    group?: string;
    /** 归属采集器（可与 tag 前缀二选一，前缀优先） */
    collectorId?: string;
    /** 读写模式；缺省按只读处理，写值会被拒绝 */
    accessMode?: "read" | "write" | "readwrite";
  }>;
  /** 绑定规则：一条只改一个属性 */
  bindings: PropBindingEntry[];
  /** 交互事件（v2 文档未定义，本平台扩展；只读运行页可忽略） */
  events?: ScadaEventBinding[];
  /** 事件图元的悬停反馈配色（无记录的元素走默认变深） */
  hovers?: ScadaHoverEffect[];
  /** 运行时参数 */
  runtime?: {
    /** 超时判无效，默认 0（关闭）；值帧只在变化时推，无变化不等于过期 */
    staleTimeoutMs?: number;
    /** 批量刷新节流，默认 100ms */
    batchFlushMs?: number;
  };
}

/** 画布参数：设计宽高（px）与底色 */
export interface StageConfig {
  /** 设计宽度（viewBox 宽度，非屏幕像素） */
  width: number;
  /** 设计高度（viewBox 高度） */
  height: number;
  /** 背景色（同时写进背景图元与根节点） */
  bgColor: string;
}

/** 画面工程包（编辑器保存体的前端形态） */
export interface ViewProject {
  stage: StageConfig;
  /** 标准 SVG XML 字符串（画面唯一真相） */
  svgRaw: string;
  binding: BindingFile;
  /** 所有图元 id 清单（冗余，便于遍历与调试） */
  elementIdList: string[];
}

/* ============================ 采集服务数据 ============================ */

/** 采集服务单点位数据包（原样，不裁剪） */
export interface PointPack {
  PointId: number;
  Tag: string;
  Value: number | boolean | string | null;
  /** 采集侧类型编码 */
  Type: number;
  /** "ok" 为正常，其他视为无效 */
  Msg: string;
  /** ISO 时间 */
  Time: string;
  /** 上一次的值（仅用于步长/趋势判断，不参与展示） */
  Last_Value?: number | boolean | string | null;
  /** 上一次的采集时间（ISO） */
  Last_Time?: string;
}

/** 裸 tag → 点位数据包 的映射（运行页的实时值字典） */
export type PointValueMap = Record<string, PointPack>;

/* ============================ 默认值 ============================ */

/** 默认画布：1920×1080、白底（新建画面时用） */
export const DEFAULT_STAGE: StageConfig = { width: 1920, height: 1080, bgColor: "#ffffff" };

/**
 * 值过期阈值，默认 0（关闭）。
 *
 * 采集器的实时通道首帧推全量快照、之后只在值变化时推帧，协议层 ping 保活不携带值：
 * 一个稳定不动的点位本来就不会有新值帧，
 * 拿 10s 超时去判过期会把正常值误判成过期并回退 default（表现为“实时值显示一下又变回 0”）。
 * 断线改由连接状态判定：point-source.downAll() → runner.reset()。
 */
export const DEFAULT_STALE_TIMEOUT_MS = 0;

/** 值帧批量提交的节流间隔（ms）：避免一场强刷新里逐条改 DOM */
export const DEFAULT_BATCH_FLUSH_MS = 100;

/**
 * 新建绑定时的初始值：无点位、无条件，兜底值按目标类型给初值。
 * 初值由调用方传入（见 prop-meta 的 defaultBindingValue）：
 * 枚举取第一个选项、数字 0、逻辑值 false、字符串留空，避免控件一片空白。
 * 留空的数值仍然不写 0——运行期保持画面当前值（见 writeProp）。
 */
export function emptyBinding(targetType: PropValueType, defaultValue: BindingValue = ""): PropBinding {
  return { targetType, conditions: [], default: defaultValue };
}

/** 空绑定文件 */
export function emptyBindingFile(sceneCode = ""): BindingFile {
  return { version: "1.0", sceneCode, points: [], bindings: [] };
}

/** 空工程包 */
export function emptyProject(sceneCode = ""): ViewProject {
  return {
    stage: { ...DEFAULT_STAGE },
    svgRaw: "",
    binding: emptyBindingFile(sceneCode),
    elementIdList: []
  };
}
