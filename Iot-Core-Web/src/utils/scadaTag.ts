/**
 * 组态点位标识（bound tag）的解析与构建。
 *
 * 规范形态：`[采集器标识]采集器裸 tag`，例如
 *   [c0-ubuntu-scada01]/净水站/315/DB1/出水流量
 *
 * 为什么要带采集器前缀：
 *   · 一幅画面可能同时读多台采集器，裸 tag 撞名时无法判断该连哪一台；
 *   · 编辑器选点、运行期路由、事件写值都只看这一个字符串，不再依赖外部元数据反查归属。
 *
 * 兼容：老格式（无前缀）原样返回 `bound=false`，由调用方回落到
 * binding.points 的 collectorId 或池子的默认实例。`buildScadaTag` 对已带前缀的输入
 * 不重复加前缀，便于幂等调用。
 */

/** 采集器标识不参与任何路径语义，只做定界：`[...]` 内不含 `]` 即合法 */
const BOUND_RE = /^\[([^\]]{1,128})\](.+)$/;

export interface ScadaTagParts {
  /** 输入原文（已 trim） */
  raw: string;
  /** 采集器标识；无前缀时为空串 */
  collectorId: string;
  /** 采集器裸 tag（去前缀后的点位标识） */
  tag: string;
  /** 是否带 `[采集器]` 前缀 */
  bound: boolean;
}

/** 解析绑定 tag；不合法/无前缀一律按裸 tag 处理 */
export function parseScadaTag(raw?: string | null): ScadaTagParts {
  const text = String(raw ?? "").trim();
  const hit = BOUND_RE.exec(text);
  if (!hit) return { raw: text, collectorId: "", tag: text, bound: false };
  const collectorId = hit[1].trim();
  const tag = hit[2].trim();
  if (!collectorId || !tag) return { raw: text, collectorId: "", tag: text, bound: false };
  return { raw: text, collectorId, tag, bound: true };
}

/** 取采集器裸 tag（订阅、写值、建运行时字典都用它） */
export function bareScadaTag(raw?: string | null): string {
  return parseScadaTag(raw).tag;
}

/** 取绑定 tag 里声明的采集器标识；无前缀返回空串 */
export function scadaTagCollector(raw?: string | null): string {
  return parseScadaTag(raw).collectorId;
}

/** 拼规范形态；采集器为空时原样返回裸 tag（保持老数据的兼容性） */
export function buildScadaTag(collectorId: string, tag: string): string {
  const cid = String(collectorId ?? "").trim();
  const bare = String(tag ?? "").trim();
  if (!cid || !bare) return bare;
  if (parseScadaTag(bare).bound) return bare;
  return `[${cid}]${bare}`;
}

/**
 * 选点器回传的单个点位。
 * `tag` 是绑定/事件用的规范形态（带采集器前缀），`remoteTag` 是采集器裸 tag
 * （落 binding.points 时用）；其余字段是从采集器 Value_Type / RW_Cancel 映射来的元数据。
 */
export interface ScadaPickedPoint {
  tag: string;
  remoteTag: string;
  name: string;
  unit: string;
  dataType: string;
  accessMode: string;
  collectorId: string;
}
