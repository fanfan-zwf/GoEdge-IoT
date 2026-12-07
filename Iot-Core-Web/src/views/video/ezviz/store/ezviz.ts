import { computed, ref } from "vue";
import { defineStore } from "pinia";
import { i18n } from "@/plugins/i18n";
import { message } from "@/utils/message";
import {
  ezvizApi,
  ezvizCodeOf,
  type EzvizChannel,
  type EzvizDevice,
  type EzvizPlayParams,
  type EzvizTreeAccount
} from "@/api/config";

/** 清晰度：高清 / 流畅 */
export type EzvizQuality = "hd" | "sd";
/** 网格模式：本期工具栏只开放 1 / 4，9 为结构预留 */
export type EzvizGridMode = 1 | 4 | 9;

/** 槽位里要播放的目标（账号 + 设备 + 通道三元组） */
export interface EzvizSlotTarget {
  accountId: number;
  deviceSerial: string;
  channelNo: number;
  channelName: string;
  /** 1 已加密：播放器需要设备验证码 */
  isEncrypt: number;
  /** 1 在线 / 0 离线 / -1 未上报 */
  status: number;
}

/** 播放参数：gen 自增，参数重取后强制重建播放器 */
export interface EzvizSlotPlay extends EzvizPlayParams {
  gen: number;
}

export interface EzvizSlot {
  index: number;
  target: EzvizSlotTarget | null;
  quality: EzvizQuality;
  /** null 表示没有可播放的参数（空槽 / 出错） */
  play: EzvizSlotPlay | null;
  /** 加密通道的设备验证码（明文只留在内存，随请求下发给播放器） */
  validCode: string;
  /** 播放器回报验证码错误 */
  validCodeError: boolean;
  loading: boolean;
  error: string;
  /** 后端 ezvizCode（5001–5009），0 表示非萤石业务错误 */
  errorCode: number;
}

/** 槽位总容量：结构预留 9 格，gridMode 决定实际可见数量 */
const SLOT_TOTAL = 9;

function createSlot(index: number): EzvizSlot {
  return {
    index,
    target: null,
    quality: "hd",
    play: null,
    validCode: "",
    validCodeError: false,
    loading: false,
    error: "",
    errorCode: 0
  };
}

/** store 里没有组件实例，用 i18n 全局实例翻译（$t 只是 i18n Ally 的占位函数） */
function tt(key: string, named?: Record<string, any>): string {
  return (i18n.global as any).t(key, named ?? {});
}

/** 把后端错误翻译成可读文案：优先用 ezvizCode 映射，否则回落后端 Msg */
export function ezvizErrText(err: any): string {
  const code = ezvizCodeOf(err);
  if (code >= 5001 && code <= 5009) return tt(`ezviz.err${code}`);
  const msg = err?.response?.data?.Msg || err?.message || "";
  return tt("ezviz.errOther", { msg: msg || "-" });
}

export const useEzvizStore = defineStore("ezviz-monitor", () => {
  // ======== 树 ========
  const accounts = ref<EzvizTreeAccount[]>([]);
  const loadingTree = ref(false);
  const treeError = ref("");
  const keyword = ref("");
  /** 通道数超过该阈值时提示按设备懒加载（后端 EZVIZ.lazyLoadThreshold） */
  const lazyLoadThreshold = ref(20);
  /** 当前账号（树中高亮） */
  const activeAccountId = ref<number | null>(null);

  // ======== 播放槽位 ========
  const slots = ref<EzvizSlot[]>(Array.from({ length: SLOT_TOTAL }, (_, i) => createSlot(i)));
  const gridMode = ref<EzvizGridMode>(1);
  const activeIndex = ref(0);
  /** 当前通道不支持云台（收到 5008 后置 false，切槽位重置） */
  const ptzSupported = ref(true);

  let genSeed = 0;

  const visibleSlots = computed(() => slots.value.slice(0, gridMode.value));
  const activeSlot = computed(() => slots.value[activeIndex.value] ?? slots.value[0]);
  const playingCount = computed(() => slots.value.filter(s => !!s.target).length);

  /** 树里所有通道的总数，用于懒加载提示 */
  const channelTotal = computed(() =>
    accounts.value.reduce((sum, acc) => sum + acc.devices.reduce((n, d) => n + (d.channels?.length || 0), 0), 0)
  );

  // ======== 树相关 action ========

  /** 拉树；accountId 缺省 = 全部启用账号，refresh 跳过后端进程内缓存 */
  async function loadTree(opts: { accountId?: number; refresh?: boolean } = {}) {
    loadingTree.value = true;
    treeError.value = "";
    try {
      const res = await ezvizApi.tree({ accountId: opts.accountId ?? 0, refresh: !!opts.refresh });
      accounts.value = res.Data?.accounts || [];
      lazyLoadThreshold.value = res.Data?.lazyLoadThreshold || 20;
      backfillSlots();
    } catch (e: any) {
      treeError.value = ezvizErrText(e);
      accounts.value = [];
    } finally {
      loadingTree.value = false;
    }
  }

  /** 刷新单个设备通道：只重取该设备，避免整棵树重拉 */
  async function refreshDeviceChannels(accountId: number, deviceSerial: string) {
    const res = await ezvizApi.deviceChannels({ accountId, deviceSerial, refresh: true });
    const channels = res.Data?.channels || [];
    const acc = accounts.value.find(a => a.accountId === accountId);
    const dev = acc?.devices?.find(d => d.deviceSerial === deviceSerial);
    if (dev) dev.channels = channels;
    backfillSlots();
    return channels;
  }

  /** 树刷新后把播放中的槽位按「序列号 + 通道号」回填最新名称 / 状态，通道消失则保留原值 */
  function backfillSlots() {
    const index = new Map<string, { channel: EzvizChannel; accountId: number }>();
    accounts.value.forEach(acc =>
      (acc.devices || []).forEach(dev =>
        (dev.channels || []).forEach(ch => index.set(`${acc.accountId}:${dev.deviceSerial}:${ch.channelNo}`, { channel: ch, accountId: acc.accountId }))
      )
    );
    slots.value.forEach(slot => {
      if (!slot.target) return;
      const hit = index.get(`${slot.target.accountId}:${slot.target.deviceSerial}:${slot.target.channelNo}`);
      if (!hit) return;
      slot.target.channelName = hit.channel.channelName || tt("ezviz.channelDefaultName", { no: hit.channel.channelNo });
      slot.target.status = hit.channel.status;
      slot.target.isEncrypt = hit.channel.isEncrypt;
    });
  }

  /** 本地搜索命中：账号名 / 设备名 / 序列号 / 通道名（不区分大小写） */
  function matchNode(acc: EzvizTreeAccount, dev: EzvizDevice, ch: EzvizChannel, kw: string): boolean {
    if (!kw) return true;
    const low = kw.toLowerCase();
    return [acc.accountName, acc.appKey, dev.deviceName, dev.deviceSerial, ch.channelName]
      .filter(Boolean)
      .some(v => String(v).toLowerCase().includes(low));
  }

  // ======== 播放相关 action ========

  function setActive(index: number) {
    if (index < 0 || index >= gridMode.value) return;
    if (activeIndex.value !== index) ptzSupported.value = true;
    activeIndex.value = index;
  }

  function setGridMode(mode: EzvizGridMode) {
    if (gridMode.value === mode) return;
    gridMode.value = mode;
    // 收窄网格时释放被隐藏的槽位，避免不可见的播放器继续耗流
    slots.value.forEach((slot, i) => {
      if (i >= mode) releaseSlot(i);
    });
    if (activeIndex.value >= mode) activeIndex.value = 0;
    ptzSupported.value = true;
  }

  /**
   * 选中通道：已在播放的同一通道直接定位；否则优先空槽，全满替换最后一格。
   * preferIndex 用于「点某个槽位后再从树里选」的场景。
   */
  function selectChannel(accountId: number, channel: EzvizChannel, preferIndex?: number) {
    const exist = slots.value.findIndex(
      s =>
        s.target &&
        s.target.accountId === accountId &&
        s.target.deviceSerial === channel.deviceSerial &&
        s.target.channelNo === channel.channelNo
    );
    if (exist >= 0 && exist < gridMode.value) {
      setActive(exist);
      return exist;
    }

    let idx = preferIndex ?? activeIndex.value;
    if (idx < 0 || idx >= gridMode.value) idx = 0;
    if (slots.value[idx].target) {
      const empty = slots.value.slice(0, gridMode.value).findIndex(s => !s.target);
      idx = empty >= 0 ? empty : gridMode.value - 1;
    }

    setActive(idx);
    const slot = slots.value[idx];
    slot.target = {
      accountId,
      deviceSerial: channel.deviceSerial,
      channelNo: channel.channelNo,
      channelName: channel.channelName || tt("ezviz.channelDefaultName", { no: channel.channelNo }),
      isEncrypt: channel.isEncrypt,
      status: channel.status
    };
    slot.play = null;
    slot.error = "";
    slot.errorCode = 0;
    slot.validCode = "";
    slot.validCodeError = false;
    ptzSupported.value = true;
    void loadPlay(idx, { reason: "open" });
    return idx;
  }

  /** 取播放参数：quality / validCode 变化都会重取并让 gen 自增（播放器重建） */
  async function loadPlay(
    index: number,
    opts: { quality?: EzvizQuality; validCode?: string; reason?: "open" | "quality" | "validcode" | "retry" } = {}
  ) {
    const slot = slots.value[index];
    if (!slot?.target) return;
    if (opts.quality) slot.quality = opts.quality;
    if (opts.validCode !== undefined) slot.validCode = opts.validCode;
    slot.loading = true;
    slot.error = "";
    slot.errorCode = 0;
    slot.validCodeError = false;
    try {
      const res = await ezvizApi.play({
        accountId: slot.target.accountId,
        deviceSerial: slot.target.deviceSerial,
        channelNo: slot.target.channelNo,
        quality: slot.quality,
        // 只有 open 会记“查看摄像头”日志，切清晰度/重试不重复记
        reason: opts.reason
      });
      slot.play = { ...res.Data, gen: ++genSeed };
    } catch (e: any) {
      slot.play = null;
      slot.errorCode = ezvizCodeOf(e);
      slot.error = ezvizErrText(e);
    } finally {
      slot.loading = false;
    }
  }

  /** 切换清晰度：重取播放参数并由播放器重建实例 */
  function setQuality(index: number, quality: EzvizQuality) {
    const slot = slots.value[index];
    if (!slot?.target || slot.quality === quality) return;
    void loadPlay(index, { quality, reason: "quality" });
  }

  /** 加密通道验证码：提交后按新验证码重建播放器 */
  function setValidCode(index: number, code: string) {
    const slot = slots.value[index];
    if (!slot?.target) return;
    void loadPlay(index, { validCode: code.trim().toUpperCase(), reason: "validcode" });
  }

  /** 播放器回报验证码错误：只标状态，不销毁参数（用户可在槽位内重新输入） */
  function markValidCodeError(index: number, isError: boolean) {
    const slot = slots.value[index];
    if (!slot) return;
    slot.validCodeError = isError;
  }

  /** 重试：沿用当前清晰度与验证码重取参数 */
  function retrySlot(index: number) {
    const slot = slots.value[index];
    if (!slot?.target) return;
    void loadPlay(index, { quality: slot.quality, validCode: slot.validCode, reason: "retry" });
  }

  function releaseSlot(index: number) {
    const slot = slots.value[index];
    if (!slot) return;
    slot.target = null;
    slot.play = null;
    slot.loading = false;
    slot.error = "";
    slot.errorCode = 0;
    slot.validCode = "";
    slot.validCodeError = false;
  }

  function releaseAll() {
    slots.value.forEach((_, i) => releaseSlot(i));
    ptzSupported.value = true;
  }

  // ======== 云台 ========

  async function ptzSend(
    action: "start" | "stop",
    direction: number,
    speed: number,
    target?: EzvizSlotTarget | null
  ): Promise<boolean> {
    const t = target ?? activeSlot.value?.target;
    if (!t) return false;
    try {
      await ezvizApi.ptz({
        accountId: t.accountId,
        deviceSerial: t.deviceSerial,
        channelNo: t.channelNo,
        action,
        direction,
        speed
      });
      return true;
    } catch (e: any) {
      if (ezvizCodeOf(e) === 5008) {
        ptzSupported.value = false;
        if (action === "start") message(tt("ezviz.ptzUnsupported"), { type: "warning" });
      } else if (action === "start") {
        message(ezvizErrText(e), { type: "error" });
      }
      return false;
    }
  }

  function ptzStart(direction: number, speed: number, target?: EzvizSlotTarget | null) {
    return ptzSend("start", direction, speed, target);
  }

  function ptzStop(direction: number, speed: number, target?: EzvizSlotTarget | null) {
    return ptzSend("stop", direction, speed, target);
  }

  return {
    // state
    accounts,
    loadingTree,
    treeError,
    keyword,
    lazyLoadThreshold,
    activeAccountId,
    slots,
    gridMode,
    activeIndex,
    ptzSupported,
    // getters
    visibleSlots,
    activeSlot,
    playingCount,
    channelTotal,
    // actions
    loadTree,
    refreshDeviceChannels,
    matchNode,
    setActive,
    setGridMode,
    selectChannel,
    loadPlay,
    setQuality,
    setValidCode,
    markValidCodeError,
    retrySlot,
    releaseSlot,
    releaseAll,
    ptzStart,
    ptzStop
  };
});
