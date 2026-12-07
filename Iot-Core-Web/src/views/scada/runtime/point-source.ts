/**
 * 运行时点位数据源适配器（v2 第 7 章的 PointDataSource 在本项目的落地）。
 *
 * 本项目的实时数据不走 Core 后端，而是浏览器用短令牌直连采集器（collectorPool）：
 * 一条 WS 连上后第一帧是订阅点位的全量当前值快照，之后只推发生变化的点位；
 * 适配器只取 Tag/Value，翻译成 v2 运行时期望的 PointPack（质量码 ok、时间取到达时刻），
 * 这样 binding-runner 只认一种数据结构，不必知道数据从哪来。
 *
 * 切换数据源（换成 Core SSE / MQTT / 第三方平台）只需要另写一个同接口的类。
 */
import { collectorPool } from "@/utils/collectorPool";
import type { LinkInfo } from "@/utils/collectorPool";
import { bareScadaTag, parseScadaTag } from "@/utils/scadaTag";
import type { ScadaTagRoute } from "@/api/config";
import type { PointDataType, PointDict, PointItem } from "../types/view-config";

/** 字典里的粗类型 → 采集器写值要求的类型名（与 collector/write.go 同表） */
const WRITE_TYPE: Record<PointDataType, string> = {
  int: "int64",
  float: "float64",
  bool: "bool",
  string: "string"
};

/** 数据源回调：值帧与连接状态 */
export interface PointSourceHandlers {
  /** 一帧裸值（tag → value） */
  onValues: (batch: Record<string, unknown>) => void;
  /** 连接状态变化；页面据此显示"数据源不可达" */
  onLink?: (links: LinkInfo[]) => void;
}

/**
 * 采集器数据源：把 collectorPool 的 WS 值帧翻译成绑定层认识的数据结构。
 * 一个实例对应一次「运行页会话」，ownerId 用于池子里的订阅去重。
 */
export class CollectorPointSource {
  /** 本画面订阅的点位原文（含 `[采集器]` 前缀） */
  private tags: string[] = [];
  /** 点位元信息字典（排序、类型、读写性都靠它） */
  private dict: PointDict = {};
  /** 是否在订阅中（stop 后为 false，回调里据此丢弃旧帧） */
  private started = false;
  /** 本订阅实际用到的采集器实例：断线判定只看这几台，不被别的画面带偏 */
  private usedIds: string[] = [];
  /** 采集器裸 tag → 绑定 tag 原文（一裸多绑时逐个回写） */
  private bareOf = new Map<string, string[]>();
  /** 本画面既没有 `[采集器]` 前缀、也没有元信息可提供归属采集器的点位（页面提示用） */
  missing: string[] = [];

  /** @param ownerId 订阅归属（页面每次进入传唯一值）；@param handlers 值帧与连接状态回调 */
  constructor(
    readonly ownerId: string,
    private readonly handlers: PointSourceHandlers
  ) {}

  /**
   * 开始订阅。dict 是画面自带的 binding.points 清单，用于查类型/读写性与单位。
   * 返回 false 表示没有任何可用的采集器连接（未配置或全部停用）。
   *
   * 点位归属优先级：绑定 tag 自带的 `[采集器]` 前缀 → binding.points 的 collectorId
   * → 池子的默认实例。全局字典已移除，点位元信息完全随画面走。
   *
   * 顺序不能乱：collectors() 必须先跑——池子的实例列表与 fallbackId 都在里面建，
   * 没拉过列表时 subscribe 找不到任何 CollectorLink，会静默地什么都不做：
   * 画面既不报错也没数据（实时值不显示就是这么来的）。
   */
  async start(tags: string[], dict: PointDict): Promise<boolean> {
    this.tags = [...new Set(tags.map(tag => String(tag ?? "").trim()).filter(Boolean))];
    this.dict = dict ?? {};
    this.started = true;

    // 实例列表是所有连接的前提；Core 只下发 baseUrl/wsUrl，不带任何凭据
    try {
      await collectorPool.collectors();
    } catch (e: any) {
      this.started = false;
      console.warn(`[scada] 采集器实例列表拉取失败：${e?.message ?? e}`);
      return false;
    }

    const routes: ScadaTagRoute[] = [];
    const missing: string[] = [];
    const bareOf = new Map<string, string[]>();
    /** 裸 tag → 已登记的采集器：同名裸 tag 不允许跨采集器复用（池子按裸 tag 分组建连） */
    const owner = new Map<string, string>();

    for (const raw of this.tags) {
      const parsed = parseScadaTag(raw);
      // 运行时字典 key 恒为裸 tag；旧画面里带前缀的 key 再兼容查一次
      const meta: PointItem | undefined = this.dict[parsed.tag] ?? this.dict[raw];
      const collectorId = parsed.collectorId || meta?.collectorId || "";
      if (!collectorId) {
        missing.push(raw);
        continue;
      }
      const prevOwner = owner.get(parsed.tag);
      if (prevOwner && prevOwner !== collectorId) {
        console.warn(`[scada] 点位 ${parsed.tag} 同时出现在采集器 ${prevOwner} 与 ${collectorId}，按前者路由`);
        continue;
      }
      if (!prevOwner) {
        owner.set(parsed.tag, collectorId);
        routes.push({
          tag: parsed.tag,
          collectorId,
          accessMode: meta?.accessMode ?? "read",
          dataType: meta?.dataType ? (WRITE_TYPE[meta.dataType] ?? "float64") : "float64",
          unit: meta?.unit ?? ""
        });
      }
      const arr = bareOf.get(parsed.tag);
      if (arr) arr.push(raw);
      else bareOf.set(parsed.tag, [raw]);
    }

    // 先灌路由：池子按 collectorId 分组建连，未登记的回落到默认实例
    collectorPool.setRoutes(routes, []);
    this.missing = missing;
    this.bareOf = bareOf;
    this.usedIds = [...new Set(routes.map(item => item.collectorId))];

    if (!routes.length) return collectorPool.states().length > 0;
    return collectorPool.subscribe(
      this.ownerId,
      routes.map(item => item.tag),
      {
        onValues: batch => {
          if (!this.started) return;
          // 采集器回的是裸 tag，绑定层要的是带前缀原文，这里逐条映射回去
          const out: Record<string, unknown> = {};
          for (const [bare, value] of Object.entries(batch)) {
            for (const raw of this.bareOf.get(bare) ?? [bare]) out[raw] = value;
          }
          if (Object.keys(out).length) this.handlers.onValues(out);
        },
        onLink: () => {
          this.absorbInvalid();
          this.handlers.onLink?.(collectorPool.states());
        }
      }
    );
  }

  /**
   * 把采集器判过「不存在/无权限」的点位并进 missing。
   * start() 只能算出本地就没有采集器归属的点位；「归属对但采集器上没有」要到握手
   * 被拒后探测才知道，不并进来页面就只会报连接异常、看不到到底是哪个点位配错了。
   */
  private absorbInvalid(): void {
    if (!this.usedIds.length) return;
    const bad = collectorPool
      .states()
      .filter(link => this.usedIds.includes(link.collectorId))
      .flatMap(link => link.invalidTags);
    if (!bad.length) return;
    this.missing = [...new Set([...this.missing, ...bad])];
  }

  /** 退订；池子里的连接并集退空后会自动关闭 */
  stop(): void {
    if (!this.started) return;
    this.started = false;
    collectorPool.unsubscribe(this.ownerId);
  }

  /** 点位是否允许下发：元信息缺读写模式或为只读时一律拒绝（宁可拒错，也不往不明点位写值） */
  writable(tag: string): boolean {
    const item: PointItem | undefined = this.dict[bareScadaTag(tag)];
    return item?.accessMode === "write" || item?.accessMode === "readwrite";
  }

  /** 点位粗类型（bool/int/float/string）；未登记返回 undefined，写值动作据此决定输入框形态 */
  dataTypeOf(tag: string): PointDataType | undefined {
    return this.dict[bareScadaTag(tag)]?.dataType;
  }

  /** 下发写值；写类型按字典的 dataType 给，采集器查不到类型会整批 417 */
  async write(tag: string, value: unknown): Promise<void> {
    await collectorPool.write(bareScadaTag(tag), value);
  }

  /** 数据源状态，页面挂提示条与「重连」按钮用 */
  links(): LinkInfo[] {
    return collectorPool.states();
  }

  /**
   * 本订阅依赖的实例是否全部断线。
   * 采集器的 WS 值帧只在变化时推（首帧是快照，之后不重复推），协议层 ping
   * 保活 JS 侧看不到、也不携带值，所以“无变化”不能当过期；
   * 断线只能靠连接状态判定，页面据此清空值回退 invalid/default，
   * 避免现场把最后一帧当成还在跑的实时值。
   */
  downAll(): boolean {
    if (!this.usedIds.length) return false;
    const mine = collectorPool.states().filter(link => this.usedIds.includes(link.collectorId));
    return mine.length > 0 && mine.every(link => link.state === "down");
  }

  /** 手动重连：不传 collectorId 则重连全部实例（页面「重连」按钮） */
  retry(collectorId?: string): void {
    collectorPool.retry(collectorId);
  }
}
