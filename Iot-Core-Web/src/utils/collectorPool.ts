/**
 * 采集器接入池：前端直连采集器读实时值、下发写值。
 *
 * 令牌链路（与后端约定一致，不可改）：
 *   Core 用配置里的 AK/SK 向采集器 internal/issue-token 换「长+短」令牌，
 *   长令牌留在 Core 的 Redis 令牌池，浏览器只拿到短令牌；到期由 Core 用 renew_token 续。
 *   所以这里只有 accessToken，既没有 refreshToken，也没有任何 AK/SK。
 *
 * 禁止前端改走采集器标准 /auth/refresh-token 续命：那条通路按调用方 IP 重签新令牌，
 * 浏览器与 Core 的 IP 必然不同，一旦命中 ipChanged 会把该账号所有会话整体踢下线。
 *
 * 一个采集器实例一条 WS：采集器的订阅集在握手时由 points 参数定死（服务端只有 writePump、
 * 不读客户端消息），中途加点位只能重连。所以连接按「订阅并集」管理，并集变了才去抖重连。
 */
import axios from "axios";
import { scadaApi } from "@/api/config";
import type { ScadaCollectorOption, ScadaTagRoute } from "@/api/config";

/** 采集器与 Core 的 API 前缀一致 */
const API_PREFIX = "/api/v1.0";
/** 采集器访问令牌请求头：与采集器 handler/auth.go 的 HeaderAccountToken 保持一致（不使用 Authorization） */
const ACCOUNT_TOKEN_HEADER = "F-IotCollector-accountToken";
/** 短令牌剩 20% 就换：留出网络抖动余量，也让页面停留在组态上时永远不会有到期瞬间 */
const RENEW_RATIO = 0.8;
/** 令牌缺 expires_in 时按后端默认值 15m 保守处理 */
const DEFAULT_TOKEN_SPAN = 900_000;
/** 订阅并集变化后多久重连：开面板会连续改订阅，避免抖出一串没用的连接 */
const RESYNC_DELAY = 250;
/** 重连退避上限 */
const RECONNECT_MAX_MS = 30_000;
/** 连上又在这个窗口内掉线，视为握手被拒（令牌失效或点位非法），不做无限重试 */
const OPEN_GRACE_MS = 4_000;
/** 连续被拒多少次就停手，等用户点重连；否则配置写错时会把对端和控制台一起刷爆 */
const MAX_FAST_FAILS = 3;

/** 与采集器 collector/write.go 的 writeValueTypeMap 同列表。
 *  写值必须带类型名（PrepareWrite 查不到就整批 417），不在表里的值传了也是白传 */
export const WRITE_VALUE_TYPES = new Set([
  "bool",
  "int8",
  "uint8",
  "int16",
  "uint16",
  "int32",
  "uint32",
  "int64",
  "uint64",
  "int",
  "uint",
  "float32",
  "float64",
  "float",
  "string"
]);

export type LinkState = "idle" | "connecting" | "open" | "down";

export interface LinkInfo {
  collectorId: string;
  name: string;
  state: LinkState;
  /** 本连接当前订阅的点位数 */
  tags: number;
  /** down 时给页面照抄的降级文案 */
  message?: string;
  /** 采集器判定为不存在/无权限、已从订阅里剔除的点位（页面据此提示「点位配错」） */
  invalidTags: string[];
}

export interface SubscribeHandlers {
  /** 一批点位值（已按该订阅者的点位过滤） */
  onValues: (batch: Record<string, unknown>) => void;
  /** 连接状态变化；down 时页面要显示"数据源不可达"而不是静默空白 */
  onLink?: (info: LinkInfo) => void;
}

/** 采集器侧一帧推送的形状：model.Value_type，字段名沿用 Go 导出的大写形式 */
interface ValueRow {
  Tag?: string;
  Value?: unknown;
}

interface TokenCache {
  value: string;
  /** 绝对到期时间（ms） */
  expiresAt: number;
  /** 绝对续签时间（ms），到点主动换 */
  renewAt: number;
}

/** 字典没填 dataType 时按 JS 值类型兜一个；兜不出来就按 string 传，让后端报错而不是前端猜 */
function guessType(value: unknown): string {
  if (typeof value === "boolean") return "bool";
  if (typeof value === "number") return Number.isInteger(value) ? "int64" : "float64";
  return "string";
}

/** 由 http(s) 地址推 ws(s) 地址。Core 下发前已推导过一次，这里防的是只填了 baseUrl 的老配置 */
function deriveWs(base: string): string {
  if (/^wss?:\/\//i.test(base)) return base;
  if (/^https:\/\//i.test(base)) return `wss://${base.slice(8)}`;
  if (/^http:\/\//i.test(base)) return `ws://${base.slice(7)}`;
  return `ws://${base}`;
}

/** 取业务错误文案：采集器与 Core 都是 {Code,Msg,Data}，且 HTTP 状态码 == Code */
function errText(e: any, fallback: string): string {
  const msg = e?.response?.data?.Msg ?? e?.response?.statusText ?? e?.message;
  return msg ? String(msg) : fallback;
}

function isUnauthorized(e: any): boolean {
  return e?.response?.status === 401 || e?.response?.data?.Code === 401;
}

function pick(tags: string[], src: Record<string, unknown>): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const t of tags) if (t in src) out[t] = src[t];
  return out;
}

/** 单个采集器实例的连接与令牌。不导出，只由 collectorPool 持有 */
class CollectorLink {
  /** 裸 axios 实例：不能复用 Core 的 http，那会把 Core 令牌发给采集器，
   *  而且采集器回 401 会触发 Core 拦截器的登录跳转，把整个后台踢下线 */
  private http = axios.create({ timeout: 15_000, headers: { "Content-Type": "application/json" } });

  /** ownerId → 该订阅者在本实例上的点位与回调 */
  private readonly subs = new Map<string, { tags: string[]; handlers: SubscribeHandlers }>();
  /** tag → 最近一次值；新订阅者落地时先喂这份，不必等下一次变化才有显示 */
  readonly lastValues = new Map<string, unknown>();

  private token: TokenCache | null = null;
  private tokenCall: Promise<string> | null = null;
  /**
   * 下次换票是否强制跳过 Core 的令牌池缓存。
   * 采集器重启 / 账号被登出后，它 Redis 里的令牌已作废，而 Core 仍缓存着这份坏票
   * （缓存寿命跟着长令牌走，可长达数天）；不强制换新就会一直拿同一枚坏票撞 401。
   */
  private forceToken = false;
  /**
   * 采集器明确判定「不存在/无权限」的点位：永久剔出订阅并集。
   * 采集器对这些点位是整条连接回 404/403（不是逐点跳过），浏览器只看得到 1006；
   * 不剔除就会每轮重连都拿同一个 404，把一条正常的实时链路拖成永久 down。
   */
  private readonly invalidTags = new Set<string>();
  private ws: WebSocket | null = null;
  private resyncTimer = 0;
  private reconnectTimer = 0;
  private renewTimer = 0;
  private fastFails = 0;
  private attempt = 0;
  /** 本轮连接订阅的点位（已排序，用于比对并集是否真的变了） */
  private wanted: string[] = [];
  private state: LinkState = "idle";
  private lastError = "";

  constructor(readonly option: ScadaCollectorOption) {}

  get id(): string {
    return this.option.id;
  }

  get displayName(): string {
    return this.option.name || this.option.id;
  }

  info(): LinkInfo {
    return {
      collectorId: this.id,
      name: this.displayName,
      state: this.state,
      tags: this.wanted.length,
      message: this.state === "down" ? this.lastError : undefined,
      invalidTags: [...this.invalidTags]
    };
  }

  has(ownerId: string): boolean {
    return this.subs.has(ownerId);
  }

  setSubscriber(ownerId: string, tags: string[], handlers: SubscribeHandlers): void {
    this.subs.set(ownerId, { tags, handlers });
    this.resync();
    // 同一采集器被第二个画面/面板复用时，先把已有值喂给它
    const cached = pick(tags, Object.fromEntries(this.lastValues));
    if (Object.keys(cached).length) handlers.onValues(cached);
    handlers.onLink?.(this.info());
  }

  dropSubscriber(ownerId: string): void {
    if (this.subs.delete(ownerId)) this.resync();
  }

  /** 重算订阅并集；并集真变了才重连。新点位进来时清掉之前的"停手"判定 */
  private resync(): void {
    const next = [...new Set([...this.subs.values()].flatMap(s => s.tags))]
      .filter(tag => !this.invalidTags.has(tag))
      .sort();
    if (this.state === "down") this.fastFails = 0;
    if (next.join("|") === this.wanted.join("|")) return;
    this.wanted = next;
    this.attempt = 0;
    if (this.resyncTimer) clearTimeout(this.resyncTimer);
    this.resyncTimer = window.setTimeout(() => {
      this.resyncTimer = 0;
      // 首次连接失败也走退避重连：采集器重启后令牌作废是常见情况，
      // 直接 fail 会让画面停在“数据源不可达”上等用户手动点重连
      void this.open().catch((e: any) => {
        this.lastError = String(e?.message ?? e);
        this.reconnect(e?.handshake === true, this.lastError);
      });
    }, RESYNC_DELAY);
  }

  /** 页面卸载/退出登录：断开并停掉所有定时器 */
  close(): void {
    this.clearTimers();
    this.wanted = [];
    this.fastFails = 0;
    this.teardownSocket();
    this.setState("idle", "");
  }

  /** down 之后由页面上的「重连」按钮触发 */
  retry(): void {
    this.fastFails = 0;
    this.attempt = 0;
    // 强制重换令牌：多数 down 是采集器重启把 Redis 里的令牌清了，
    // 只清本地缓存不够，Core 令牌池里的旧票同样要跳过
    this.token = null;
    this.forceToken = true;
    // 清掉「不存在」黑名单重新试：用户可能刚在采集器侧补建了点位，
    // 不从订阅原文重算就永远连不上这几个落下的点位
    this.invalidTags.clear();
    this.wanted = [...new Set([...this.subs.values()].flatMap(s => s.tags))].sort();
    if (!this.wanted.length) return;
    void this.open().catch((e: any) => this.fail(String(e?.message ?? e)));
  }

  async write(tag: string, value: unknown, type?: string): Promise<void> {
    const useType = type && WRITE_VALUE_TYPES.has(type) ? type : guessType(value);
    // Value 交 axios 序列化：采集器那侧是 json.RawMessage，必须给原生 JSON 值而不是字符串
    const body = [{ Tag: tag, Value: value, Type: useType }];
    const url = `${this.option.baseUrl}${API_PREFIX}/point/write/value`;
    const post = async (token: string) =>
      await this.http.post(url, body, { headers: { [ACCOUNT_TOKEN_HEADER]: token } });

    const token = await this.ensureToken(false);
    try {
      await post(token);
    } catch (e: any) {
      if (!isUnauthorized(e)) throw new Error(errText(e, "写值失败"));
      // 令牌被采集器判失效（重启过/被清）只补一次，避免无限重试打爆对端
      const fresh = await this.ensureToken(true);
      try {
        await post(fresh);
      } catch (e2: any) {
        throw new Error(errText(e2, "写值失败"));
      }
    }
  }

  dispose(): void {
    this.close();
    this.subs.clear();
    this.lastValues.clear();
  }

  // ---------- 点位选择（选点器直连本采集器读 tag_tree / 搜索点位） ----------

  /**
   * 带短令牌直连采集器的通用 POST：`path` 为不含 API_PREFIX 的相对路径。
   * 复用与实时链路同一套令牌缓存与 401 强制重取——不另建实例，避免选点和运行态两套令牌打架。
   * 裸 axios 成功时响应体是 {Code,Msg,Data}（业务错误按 HTTP 状态码==Code 抛出，走 errText）。
   */
  private async authedPost(path: string, body: unknown): Promise<any> {
    const url = `${this.option.baseUrl}${API_PREFIX}${path}`;
    const call = async (token: string) =>
      (await this.http.post(url, body, { headers: { [ACCOUNT_TOKEN_HEADER]: token } })).data;
    const token = await this.ensureToken(false);
    try {
      return await call(token);
    } catch (e: any) {
      if (!isUnauthorized(e)) throw new Error(errText(e, "采集器请求失败"));
      // 令牌被采集器判失效（重启过/被清）只补一次
      const fresh = await this.ensureToken(true);
      try {
        return await call(fresh);
      } catch (e2: any) {
        throw new Error(errText(e2, "采集器请求失败"));
      }
    }
  }

  /** 懒加载 tag_tree 子节点：返回同层的文件夹（子路径）与点位（文件） */
  async listTagTree(tagPath: string): Promise<{ folders: any[]; files: any[] }> {
    const res = await this.authedPost("/tagtree/children", { tag_path: tagPath });
    const data = res?.Data || {};
    return { folders: data["子路径"] || [], files: data["文件"] || [] };
  }

  /** 某路径子树下的全部点位（左树右表联动，供选点器右侧列表） */
  async listPointsUnderPath(tagPath: string): Promise<any[]> {
    const res = await this.authedPost("/tagtree/points", { tag_path: tagPath });
    return Array.isArray(res?.Data) ? res.Data : [];
  }

  /** 按点位标识模糊搜索（keyword 由调用方传原文，这里补 % 通配） */
  async searchPoints(keyword: string, quantity = 50): Promise<any[]> {
    const res = await this.authedPost("/config/point/search", { tag: `%${keyword}%`, quantity });
    return Array.isArray(res?.Data) ? res.Data : [];
  }

  /** 采集器的驱动列表（选点器的驱动下拉；pageSize=0 表示不翻页取全量） */
  async listDrives(): Promise<any[]> {
    const res = await this.authedPost("/config/drive/query", { page: 0, pageSize: 0 });
    return Array.isArray(res?.Data) ? res.Data : [];
  }

  /** 按驱动过滤点位；driveIds 为空时取全部（同样不分页） */
  async queryPoints(driveIds: number[] = []): Promise<any[]> {
    const res = await this.authedPost("/config/point/query", { driveId: driveIds, page: 0, pageSize: 0 });
    return Array.isArray(res?.Data) ? res.Data : [];
  }

  // ---------- 令牌 ----------

  /**
   * 取一个可用的短令牌。续签由 Core 的令牌池负责（长换短），这里只做三件事：
   * 到点就换、并发调用合流成一次请求、换不到就明确失败而不是拿旧令牌硬撑。
   */
  async ensureToken(force: boolean): Promise<string> {
    const now = Date.now();
    if (!force && this.token && now < this.token.renewAt) {
      this.armRenew();
      return this.token.value;
    }
    if (this.tokenCall) return this.tokenCall;

    const call = (async () => {
      try {
        const res: any = await scadaApi.collector.token(this.id, force);
        const t = res?.Data;
        if (!t?.accessToken) throw new Error("Core 未返回访问令牌");
        const span = Math.max(60_000, Number(t.expiresIn) * 1000 || DEFAULT_TOKEN_SPAN);
        this.token = { value: String(t.accessToken), expiresAt: now + span, renewAt: now + span * RENEW_RATIO };
        this.armRenew();
        return this.token.value;
      } catch (e: any) {
        this.token = null;
        throw new Error(errText(e, "向 Core 换取采集器令牌失败"));
      } finally {
        if (this.tokenCall === call) this.tokenCall = null;
      }
    })();
    this.tokenCall = call;
    return call;
  }

  /** 静默续签：不阻塞任何调用；失败了等下一次用到时再换 */
  private armRenew(): void {
    if (this.renewTimer) clearTimeout(this.renewTimer);
    if (!this.token) return;
    this.renewTimer = window.setTimeout(
      () => {
        this.renewTimer = 0;
        void this.ensureToken(false).catch(() => undefined);
      },
      Math.max(1_000, this.token.renewAt - Date.now())
    );
  }

  // ---------- 连接 ----------

  private async open(): Promise<void> {
    if (!this.wanted.length) {
      this.teardownSocket();
      this.setState("idle", "");
      return;
    }
    this.setState("connecting", this.lastError);

    const token = await this.ensureToken(this.forceToken);
    this.forceToken = false;
    const base = this.option.wsUrl || deriveWs(this.option.baseUrl);
    const url = `${base}${API_PREFIX}/point/ws?points=${encodeURIComponent(JSON.stringify(this.wanted))}`;
    this.teardownSocket();

    return new Promise<void>((resolve, reject) => {
      let ws: WebSocket;
      try {
        // 令牌走子协议位：浏览器 new WebSocket 加不了自定义请求头，
        // 放 URL 又会被访问日志与浏览器历史明文记下；采集器会按 RFC 6455 回选该子协议。
        ws = new WebSocket(url, [token]);
      } catch (e: any) {
        reject(new Error(errText(e, "WebSocket 创建失败")));
        return;
      }
      this.ws = ws;
      const startedAt = Date.now();
      let opened = false;

      ws.onopen = () => {
        opened = true;
        this.attempt = 0;
        this.fastFails = 0;
        this.setState("open", "");
        // 首屏不用另外发 HTTP：采集器连上后第一帧就是订阅点位的全量快照，
        // 由 onMessage 同一套逻辑发给各订阅者（重连后也会重发一份最新快照）
        resolve();
      };
      ws.onmessage = ev => this.onMessage(ev);
      ws.onerror = () => {
        /* 浏览器不向 JS 暴露握手响应码，原因统一在 onclose 里判定 */
      };
      ws.onclose = ev => {
        if (this.ws === ws) this.ws = null;
        if (!opened) {
          // 握手没建立：浏览器只给 1006，看不到实际是 401 / 403 / 404。
          // 两类原因要分开处理，否则会把其中一类变成永久重连：
          //   ① 令牌被采集器作废（重启 / 登出 / TTL 到期）而 Core 令牌池还缓存着它
          //      → 清本地票并强制下次换票跳过 Core 缓存；
          //   ② 有任何一个点位不存在 / 无读权限，采集器对整条连接回 404/403
          //      → 探一次弄清是哪些点位，剔出订阅后重连，不能让一个配错的点位拖垮全画面。
          void this.dropInvalidPoints()
            .catch(() => [] as string[])
            .then(dropped => {
              // 清票对两类原因都成立：剔了点位不代表票一定是好的，换一次新票不亏，
              // 也能保证点位修好前不会因为两个原因叠加而看不出真正卡在哪一层。
              this.token = null;
              this.forceToken = true;
              const tail = dropped.length ? `；已剔除本采集器上不存在的点位：${dropped.join("、")}` : "";
              const err: any = new Error(
                `实时连接握手失败（${ev.code || "无关闭码"}，耗时 ${Date.now() - startedAt}ms）${tail}`
              );
              err.handshake = true;
              reject(err);
            });
          return;
        }
        // 连上就掉：多半是令牌已被采集器作废，丢掉缓存让下次重连时强制换一枚
        if (Date.now() - startedAt < OPEN_GRACE_MS) {
          this.token = null;
          this.forceToken = true;
        }
        this.reconnect(Date.now() - startedAt < OPEN_GRACE_MS, ev.reason || "");
      };
    });
  }

  /**
   * 握手被拒后问清原因：采集器对 `/point/ws` 是「整条连接」判生死——
   * 只要 points 里有一个 tag 不存在（404）或无读权限（403），整次握手就失败，
   * 浏览器拿不到状态码，只能看到 1006。这里用一次 HTTP 读值探明是哪些点位，
   * 加进 invalidTags 后从订阅并集里永久剔除，剩下的点位下一轮就能正常出数据。
   *
   * 返回本次剔除的 tag（空数组 = 点位都没问题，失败原因在令牌/网络/权限）。
   */
  private async dropInvalidPoints(): Promise<string[]> {
    if (!this.wanted.length) return [];
    const snapshot = [...this.wanted];
    let msg = "";
    try {
      await this.authedPost("/point/read/value", snapshot);
      return []; // 能读到就说明点位都在，交给调用方换票重试
    } catch (e: any) {
      msg = String(e?.message ?? "");
    }
    // 只认「点位不存在」这类答复：401/网络错误不该被当成点位问题误删订阅
    if (!msg.includes("点位")) return [];
    // 采集器回的是「点位不存在: a, b」，先按分隔符精确拆；拆不出来再退回包含匹配。
    // 精确拆是为了避免 /A/B 把 /A/B/C 误判成缺失（前缀互为子串时只拿包含匹配会误删）
    const at = msg.indexOf(":");
    const listed = (at >= 0 ? msg.slice(at + 1) : msg)
      .split(/[,，]\s*/)
      .map(item => item.trim())
      .filter(Boolean);
    const dropped = listed.length
      ? snapshot.filter(tag => listed.includes(tag))
      : snapshot.filter(tag => msg.includes(tag));
    if (!dropped.length) return [];

    for (const tag of dropped) this.invalidTags.add(tag);
    // 立即收窄本地订阅（不等 resync 的防抖定时器）：否则下一轮握手还是同一个 404。
    // 只改 wanted，不动 subs.tags：订阅原文要留着，用户补建点位后点「重连」才能重新算回来
    this.wanted = snapshot.filter(tag => !this.invalidTags.has(tag));
    return dropped;
  }

  private onMessage(ev: MessageEvent): void {
    let rows: unknown;
    try {
      rows = JSON.parse(String(ev.data));
    } catch {
      return; // 心跳与非 JSON 帧（服务端 ping 是控制帧，不会走到这里）
    }
    if (!Array.isArray(rows)) return;

    // 首帧是全量快照，之后是变化帧，形状一致：都是采集器 model.Value_type 数组
    const batch: Record<string, unknown> = {};
    for (const row of rows as ValueRow[]) {
      const tag = (row?.Tag ?? "").trim();
      if (!tag) continue; // 没有 tag 的帧认不出归属，只能丢
      batch[tag] = row.Value;
      this.lastValues.set(tag, row.Value);
    }
    if (!Object.keys(batch).length) return;
    for (const sub of this.subs.values()) {
      const mine = pick(sub.tags, batch);
      if (Object.keys(mine).length) sub.handlers.onValues(mine);
    }
  }

  /**
   * 退避重连。fast=true 表示连上后立刻就掉（多半是令牌或点位问题），
   * 连续几次就判 down 停手 —— 点位写错时无限重连只会把对端和控制台一起刷爆。
   */
  private reconnect(fast: boolean, reason: string): void {
    if (!this.wanted.length) {
      // 点位被采集器全部判为不存在时不能静默回 idle：页面会显示“已就绪”但一条数据都没有
      if (this.invalidTags.size) {
        this.fail(`点位在采集器上不存在，已全部剔除：${[...this.invalidTags].join("、")}`);
        return;
      }
      this.setState("idle", "");
      return;
    }
    if (fast && ++this.fastFails >= MAX_FAST_FAILS) {
      this.fail(`连续 ${this.fastFails} 次连接被即刻断开：请检查点位是否登记、账号有无读权限（${reason || "无原因"}）`);
      return;
    }
    const delay = Math.min(RECONNECT_MAX_MS, 1_000 * 2 ** this.attempt);
    this.attempt += 1;
    this.setState("connecting", reason || this.lastError);
    if (this.reconnectTimer) clearTimeout(this.reconnectTimer);
    this.reconnectTimer = window.setTimeout(() => {
      this.reconnectTimer = 0;
      void this.open().catch((e: any) => {
        this.lastError = String(e?.message ?? e);
        // 握手被拒（令牌作废）按快速失败计数：换过票还连不上就说明不是票的问题，
        // 连续几次后停手，提示排查点位 / 权限，不要无限重连把对端和控制台一起刷爆。
        this.reconnect(e?.handshake === true, this.lastError);
      });
    }, delay);
  }

  private setState(state: LinkState, message: string): void {
    this.state = state;
    this.lastError = message;
    const info = this.info();
    for (const sub of this.subs.values()) sub.handlers.onLink?.(info);
  }

  private fail(message: string): void {
    console.warn(`[collector:${this.id}] ${message}`);
    this.setState("down", message);
  }

  private clearTimers(): void {
    for (const t of [this.resyncTimer, this.reconnectTimer, this.renewTimer]) if (t) clearTimeout(t);
    this.resyncTimer = 0;
    this.reconnectTimer = 0;
    this.renewTimer = 0;
  }

  private teardownSocket(): void {
    const ws = this.ws;
    this.ws = null;
    if (!ws) return;
    // 先摘回调再关：否则旧连接的 onclose 会把新连接判成掉线并重连
    ws.onopen = null;
    ws.onmessage = null;
    ws.onerror = null;
    ws.onclose = null;
    try {
      ws.close();
    } catch {
      /* 已经是关闭态 */
    }
  }
}

class CollectorPool {
  private readonly links = new Map<string, CollectorLink>();
  /** tag → 采集器实例 id，来自 t_tag.collector_id */
  private readonly routes = new Map<string, string>();
  /** tag → 值类型名，写值必须带 */
  private readonly types = new Map<string, string>();
  /** tag → 读写性，下发前的准入判断 */
  private readonly modes = new Map<string, string>();
  private options: ScadaCollectorOption[] = [];
  private optionsCall: Promise<ScadaCollectorOption[]> | null = null;
  /** 未登记点位的归属：实例列表里的第一台 */
  private fallbackId = "";

  /** 拉取采集器实例列表（含 baseUrl/wsUrl，不含任何凭据）。幂等，并发只发一次 */
  async collectors(): Promise<ScadaCollectorOption[]> {
    if (this.options.length) return this.options;
    if (this.optionsCall) return this.optionsCall;

    const call = (async () => {
      try {
        const res: any = await scadaApi.collector.list();
        const list: ScadaCollectorOption[] = Array.isArray(res?.Data) ? res.Data : [];
        this.options = list.filter(c => c?.id && c?.baseUrl);
        this.fallbackId = this.options[0]?.id ?? "";
        for (const opt of this.options) {
          if (!this.links.has(opt.id)) this.links.set(opt.id, new CollectorLink(opt));
        }
        return this.options;
      } finally {
        if (this.optionsCall === call) this.optionsCall = null;
      }
    })();
    this.optionsCall = call;
    return call;
  }

  /** 灌点位路由。画面内容里已带 tags/missingTags，进画面时调一次即可 */
  setRoutes(tags: ScadaTagRoute[], missing: string[] = []): void {
    for (const t of tags ?? []) {
      if (!t?.tag) continue;
      this.routes.set(t.tag, t.collectorId || this.fallbackId);
      if (t.dataType) this.types.set(t.tag, t.dataType);
      if (t.accessMode) this.modes.set(t.tag, t.accessMode);
    }
    for (const tag of missing ?? []) {
      if (tag && !this.routes.has(tag)) this.routes.set(tag, this.fallbackId);
    }
  }

  /** 点位归属哪台采集器；未登记的回落到默认实例，registered=false 供页面提示 */
  collectorOf(tag: string): { collectorId: string; registered: boolean } {
    const hit = this.routes.get(tag);
    return { collectorId: hit || this.fallbackId, registered: !!hit };
  }

  /** 是否允许下发。未登记点位按不可写处理：宁可拒错，也不要往来历不明的点位写值 */
  writable(tag: string): boolean {
    const mode = this.modes.get(tag);
    return mode === "write" || mode === "readwrite";
  }

  dataTypeOf(tag: string): string {
    return this.types.get(tag) ?? "";
  }

  /** 字典里还没点位时，让写值动作能拿到默认类型兜底 */
  hasRoutes(): boolean {
    return this.routes.size > 0;
  }

  /**
   * 订阅一批点位。ownerId 用 ScadaRuntime.id：一个画面/面板一个，重复调用按新集合替换。
   * 返回 false 表示没有任何可用采集器实例（未配置或全停用），页面据此显示降级提示。
   *
   * 注意：先 collectors() 再 subscribe。实例列表没拉过时 links 是空的，
   * 这里会静默地什么都不做——调用方只会看到“既不报错也没数据”。
   */
  subscribe(ownerId: string, tags: string[], handlers: SubscribeHandlers): boolean {
    this.unsubscribe(ownerId);
    const list = [...new Set((tags ?? []).filter(Boolean))];
    if (!list.length) return this.links.size > 0;

    const groups = new Map<string, string[]>();
    for (const tag of list) {
      const cid = this.collectorOf(tag).collectorId;
      if (!cid) continue; // 一台采集器都没配：整屏无数据源，由调用方看返回值降级
      const arr = groups.get(cid);
      if (arr) arr.push(tag);
      else groups.set(cid, [tag]);
    }
    if (!groups.size) return false;

    let attached = 0;
    for (const [cid, groupTags] of groups) {
      const link = this.links.get(cid);
      if (!link) {
        console.warn(
          `[collectorPool] 未找到采集器实例 ${cid}，${groupTags.length} 个点位未订阅（实例未启用或列表未加载）`
        );
        continue;
      }
      link.setSubscriber(ownerId, groupTags, handlers);
      attached += 1;
    }
    return attached > 0;
  }

  /** 按 ownerId 全量退订，运行时 dispose 里调；并集退空的连接会自动关掉，不占服务端句柄 */
  unsubscribe(ownerId: string): void {
    for (const link of this.links.values()) link.dropSubscriber(ownerId);
  }

  async write(tag: string, value: unknown): Promise<void> {
    const link = this.links.get(this.collectorOf(tag).collectorId);
    if (!link) throw new Error(`点位 ${tag} 没有可用的采集服务实例`);
    await link.write(tag, value, this.dataTypeOf(tag));
  }

  /** 取指定实例的连接；不存在（未配/未启用）时抛错，由选点器提示 */
  private requireLink(collectorId: string): CollectorLink {
    const link = this.links.get(collectorId);
    if (!link) throw new Error(`采集服务实例 ${collectorId || "(空)"} 不可用（未配置或未启用）`);
    return link;
  }

  /** 选点器：懒加载指定采集器的 tag_tree 子节点 */
  listTagTree(collectorId: string, tagPath: string): Promise<{ folders: any[]; files: any[] }> {
    return this.requireLink(collectorId).listTagTree(tagPath);
  }

  /** 选点器：指定路径下的全部点位 */
  listPointsUnderPath(collectorId: string, tagPath: string): Promise<any[]> {
    return this.requireLink(collectorId).listPointsUnderPath(tagPath);
  }

  /** 选点器：按关键字搜索指定采集器的点位 */
  searchPoints(collectorId: string, keyword: string, quantity = 50): Promise<any[]> {
    return this.requireLink(collectorId).searchPoints(keyword, quantity);
  }

  /** 选点器：采集器的驱动列表（下拉用；不分页取全量） */
  listDrives(collectorId: string): Promise<any[]> {
    return this.requireLink(collectorId).listDrives();
  }

  /** 选点器：按驱动过滤点位；driveIds 为空表示不限驱动 */
  queryPoints(collectorId: string, driveIds: number[] = []): Promise<any[]> {
    return this.requireLink(collectorId).queryPoints(driveIds);
  }

  /** 全部连接状态，供页面挂"数据源不可达"提示条 */
  states(): LinkInfo[] {
    return [...this.links.values()].map(l => l.info());
  }

  /** 提示条上的「重连」；不传 collectorId 就全部重连 */
  retry(collectorId?: string): void {
    for (const link of this.links.values()) {
      if (!collectorId || link.id === collectorId) link.retry();
    }
  }

  /** 退出登录或整页卸载 */
  closeAll(): void {
    for (const link of this.links.values()) link.close();
  }
}

/** 全仓单例：多张画面共用同一采集器的一条连接，令牌也按实例各持一份 */
export const collectorPool = new CollectorPool();
