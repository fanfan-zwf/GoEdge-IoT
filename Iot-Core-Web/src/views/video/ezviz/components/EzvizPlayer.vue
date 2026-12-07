<template>
  <div class="ezviz-player">
    <div :id="containerId" ref="hostRef" class="player-host" />
    <div v-if="booting" class="player-mask">
      <el-icon class="is-loading"><Loading /></el-icon>
      <span>{{ t("ezviz.slotLoading") }}</span>
    </div>
    <div v-else-if="errorText" class="player-mask player-mask--error">
      <el-icon class="err-icon"><WarningFilled /></el-icon>
      <span class="err-text">{{ errorText }}</span>
      <el-button size="small" type="primary" plain @click="retry">{{ t("ezviz.slotRetry") }}</el-button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { Loading, WarningFilled } from "@element-plus/icons-vue";
import type { EZUIKitPlayer as EZUIKitPlayerType, EZUIKitError } from "ezuikit-js";
import type { EzvizSlotPlay } from "../store/ezviz";

defineOptions({ name: "EzvizPlayer" });

const props = defineProps<{
  /** 槽位号：容器 dom id 固定 ezviz-player-{slotId}，保证复用时 id 稳定 */
  slotId: number;
  /** null = 空槽（不创建实例） */
  playParams: EzvizSlotPlay | null;
  /** 加密通道的设备验证码 */
  validCode?: string;
  /** 播放参数错误文案（取参数失败时由外层透传，播放器内只负责展示重试） */
  loadError?: string;
}>();

const emit = defineEmits<{
  (e: "ready"): void;
  (e: "error", msg: string): void;
  (e: "valid-code-error"): void;
  (e: "retry"): void;
}>();

const { t } = useI18n();

const containerId = computed(() => `ezviz-player-${props.slotId}`);
const hostRef = ref<HTMLDivElement | null>(null);
const booting = ref(false);
const errorText = ref("");

/** 播放器实例不进 store：只由本组件持有，避免被响应式代理 */
let player: EZUIKitPlayerType | null = null;
let disposed = false;
let resizeObserver: ResizeObserver | null = null;
/** 当前事件订阅（销毁时解绑，避免实例泄漏后仍回调旧组件） */
let emitter: any = null;
/** 首帧超时兜底：部分环境不派发 firstFrameDisplay，避免遮罩卡死 */
let bootTimer: ReturnType<typeof setTimeout> | null = null;

function clearBootTimer() {
  if (bootTimer) {
    clearTimeout(bootTimer);
    bootTimer = null;
  }
}

// 官方事件名；EZUIKitPlayer.EVENTS 在部分版本可能缺字段，这里留常量兜底
const EVENT_FIRST_FRAME = "firstFrameDisplay";

/** 播放器静态资源：npm 包自带 ezuikit_static，由 postinstall 复制到 public/ */
const staticPath = `${import.meta.env.BASE_URL}ezuikit_static`;

function onFirstFrame() {
  clearBootTimer();
  booting.value = false;
  errorText.value = "";
  emit("ready");
}

function onPlayerError(err: EZUIKitError | any) {
  // 加密验证码错误：官方把 type/nErrorCode=5 作为验证码失败信号，单独通知父组件
  if (err?.type === "handleRunTimeInfoError" && Number(err?.data?.nErrorCode) === 5) {
    booting.value = false;
    emit("valid-code-error");
    errorText.value = t("ezviz.validCodeError");
    return;
  }
  const msg = typeof err === "string" ? err : err?.data?.nErrorCode ? `播放异常（${err.data.nErrorCode}）` : t("ezviz.playFailed");
  booting.value = false;
  errorText.value = msg;
  emit("error", msg);
}

function destroyPlayer() {
  clearBootTimer();
  const old = player;
  player = null;
  if (!old) return;
  try {
    emitter?.off?.(EVENT_FIRST_FRAME, onFirstFrame);
  } catch {
    /* 忽略解绑异常 */
  }
  emitter = null;
  try {
    old.stop();
  } catch {
    /* 实例可能已销毁 */
  }
  try {
    old.destroy();
  } catch {
    /* 实例可能已销毁 */
  }
}

async function createPlayer() {
  await nextTick();
  const host = hostRef.value;
  const params = props.playParams;
  if (!host || !params || disposed) return;

  // 尺寸取容器实际像素：不能依赖 flex 完成后的 clientHeight（布局未完成会读到 0）
  const width = Math.max(host.clientWidth, 320);
  const height = Math.max(host.clientHeight, 180);

  booting.value = true;
  errorText.value = "";
  clearBootTimer();
  bootTimer = setTimeout(() => {
    booting.value = false;
  }, 10000);
  try {
    const mod: any = await import("ezuikit-js");
    const PlayerCtor = mod.EZUIKitPlayer || mod.default;
    if (disposed || !PlayerCtor) return;
    // 槽位复用：初始化前清空旧容器
    host.innerHTML = "";
    const instance: EZUIKitPlayerType = new PlayerCtor({
      id: containerId.value,
      accessToken: params.accessToken,
      url: params.url,
      width,
      height,
      template: params.template || "pcLive",
      staticPath,
      validCode: props.validCode || undefined,
      handleError: onPlayerError
    });
    player = instance;
    emitter = (instance as any).eventEmitter;
    emitter?.on?.(EVENT_FIRST_FRAME, onFirstFrame);
    instance.play?.();
    observeResize();
  } catch (e: any) {
    booting.value = false;
    errorText.value = e?.message || t("ezviz.playFailed");
    emit("error", errorText.value);
  }
}

/** 容器尺寸变化时同步播放器画布，避免窗口缩放后画面被裁 */
function observeResize() {
  resizeObserver?.disconnect();
  const host = hostRef.value;
  if (!host || typeof ResizeObserver === "undefined") return;
  resizeObserver = new ResizeObserver(entries => {
    const rect = entries[0]?.contentRect;
    if (!rect || !player) return;
    const width = Math.max(Math.round(rect.width), 320);
    const height = Math.max(Math.round(rect.height), 180);
    try {
      player.resize(width, height);
    } catch {
      /* 某些模板不支持运行期 resize，忽略 */
    }
  });
  resizeObserver.observe(host);
}

function retry() {
  errorText.value = "";
  emit("retry");
}

onMounted(() => {
  if (props.playParams) void createPlayer();
});

// 播放参数变化（切通道 / 换清晰度 / 换验证码 / gen 自增）：先销毁旧实例再重建，
// 禁止在旧实例上直接改 url，不同通道复用容器会残留解码资源
watch(
  () => props.playParams,
  async val => {
    destroyPlayer();
    booting.value = false;
    errorText.value = "";
    if (val) await createPlayer();
  }
);

// 外层取播放参数失败时展示错误与重试，不创建实例
watch(
  () => props.loadError,
  val => {
    if (val) {
      destroyPlayer();
      booting.value = false;
      errorText.value = val;
    }
  }
);

onBeforeUnmount(() => {
  disposed = true;
  resizeObserver?.disconnect();
  resizeObserver = null;
  destroyPlayer();
});
</script>

<style lang="scss" scoped>
.ezviz-player {
  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;
  background: #000;

  .player-host {
    width: 100%;
    height: 100%;

    :deep(iframe),
    :deep(video) {
      width: 100% !important;
      height: 100% !important;
    }
  }

  .player-mask {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
    align-items: center;
    justify-content: center;
    font-size: 13px;
    color: #d5dbe3;
    background: rgb(0 0 0 / 62%);

    &.player-mask--error {
      color: #ffb4b4;
    }

    .err-icon {
      font-size: 22px;
    }

    .err-text {
      max-width: 88%;
      padding: 0 8px;
      text-align: center;
      word-break: break-all;
    }
  }
}
</style>
