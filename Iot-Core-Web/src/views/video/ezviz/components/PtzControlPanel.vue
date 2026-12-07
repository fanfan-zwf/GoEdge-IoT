<template>
  <div class="ptz-panel">
    <div class="ptz-head">
      <span class="ptz-title">{{ t("ezviz.ptzTitle") }}</span>
      <el-tag v-if="!target" size="small" type="info">{{ t("ezviz.ptzNoSlot") }}</el-tag>
      <el-tag v-else-if="!supported" size="small" type="warning">{{ t("ezviz.ptzUnsupported") }}</el-tag>
      <el-tag v-else-if="disabled" size="small" type="info">{{ t("ezviz.treeOffline") }}</el-tag>
    </div>

    <div class="ptz-speed">
      <span class="speed-label">{{ t("ezviz.ptzSpeed") }}</span>
      <el-radio-group v-model="speed" size="small">
        <el-radio-button :value="0">{{ t("ezviz.ptzSpeedSlow") }}</el-radio-button>
        <el-radio-button :value="1">{{ t("ezviz.ptzSpeedMid") }}</el-radio-button>
        <el-radio-button :value="2">{{ t("ezviz.ptzSpeedFast") }}</el-radio-button>
      </el-radio-group>
    </div>

    <!-- 方向键：按住 start，松开 / 移出 stop；不支持云台时隐藏 -->
    <div v-if="supported" class="ptz-pad" :class="{ 'is-disabled': disabled }">
      <button
        v-for="k in padKeys"
        :key="k.dir"
        type="button"
        class="pad-btn"
        :style="{ gridArea: k.area }"
        :disabled="disabled"
        :class="{ 'is-pushing': pushing === k.dir }"
        @pointerdown.prevent="press(k.dir)"
        @pointerup="release"
        @pointerleave="release"
        @pointercancel="release"
        @contextmenu.prevent
      >
        <el-icon><component :is="k.icon" /></el-icon>
      </button>
      <span class="pad-center">
        <el-icon><Aim /></el-icon>
      </span>
    </div>

    <!-- 镜头变焦：direction 8/9/10/11，走后端代理 -->
    <div v-if="supported" class="ptz-lens">
      <button
        v-for="k in lensKeys"
        :key="k.dir"
        type="button"
        class="lens-btn"
        :disabled="disabled"
        :class="{ 'is-pushing': pushing === k.dir }"
        @pointerdown.prevent="press(k.dir)"
        @pointerup="release"
        @pointerleave="release"
        @pointercancel="release"
        @contextmenu.prevent
      >
        {{ t(k.label) }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import {
  Aim,
  Back,
  Bottom,
  BottomLeft,
  BottomRight,
  Right,
  Top,
  TopLeft,
  TopRight
} from "@element-plus/icons-vue";
import { useEzvizStore, type EzvizSlotTarget } from "../store/ezviz";

defineOptions({ name: "EzvizPtzPanel" });

const { t } = useI18n();
const store = useEzvizStore();

const speed = ref(1);
/** 当前按下的方向；null 表示没有按压 */
const pushing = ref<number | null>(null);
/** 按下时的目标快照：切槽位后 stop 必须回到原通道 */
let pressingTarget: EzvizSlotTarget | null = null;
/** 串行队列：上一个 stop 成功后才会发下一个 start，避免连发 start */
let queue: Promise<unknown> = Promise.resolve();

const target = computed(() => store.activeSlot?.target ?? null);
const disabled = computed(() => !target.value || target.value.status !== 1);
const supported = computed(() => store.ptzSupported);

const padKeys = [
  { dir: 4, icon: TopLeft, area: "1 / 1" },
  { dir: 0, icon: Top, area: "1 / 2" },
  { dir: 6, icon: TopRight, area: "1 / 3" },
  { dir: 2, icon: Back, area: "2 / 1" },
  { dir: 3, icon: Right, area: "2 / 3" },
  { dir: 5, icon: BottomLeft, area: "3 / 1" },
  { dir: 1, icon: Bottom, area: "3 / 2" },
  { dir: 7, icon: BottomRight, area: "3 / 3" }
];

const lensKeys = [
  { dir: 8, label: "ezviz.ptzZoomIn" },
  { dir: 9, label: "ezviz.ptzZoomOut" },
  { dir: 10, label: "ezviz.ptzFocusNear" },
  { dir: 11, label: "ezviz.ptzFocusFar" }
];

function press(dir: number) {
  if (disabled.value || !supported.value || pushing.value !== null) return;
  const t0 = target.value;
  if (!t0) return;
  pushing.value = dir;
  const snapshot = { ...t0 };
  pressingTarget = snapshot;
  queue = queue.then(async () => {
    await store.ptzStart(dir, speed.value, snapshot);
  });
}

function release() {
  if (pushing.value === null) return;
  const dir = pushing.value;
  const snapshot = pressingTarget;
  pushing.value = null;
  pressingTarget = null;
  if (!snapshot) return;
  queue = queue.then(async () => {
    await store.ptzStop(dir, speed.value, snapshot);
  });
}

/** 静默补发 stop：切槽位 / 卸载时设备端不能继续转动 */
function flushStop() {
  if (pushing.value === null) return;
  const dir = pushing.value;
  const snapshot = pressingTarget;
  pushing.value = null;
  pressingTarget = null;
  if (!snapshot) return;
  void store.ptzStop(dir, speed.value, snapshot);
}

// 切槽位（含通道变化）先收尾上一次按压
watch(
  () => (target.value ? `${target.value.accountId}:${target.value.deviceSerial}:${target.value.channelNo}` : ""),
  () => flushStop()
);

onBeforeUnmount(() => flushStop());
</script>

<style lang="scss" scoped>
.ptz-panel {
  display: flex;
  flex: 0 0 220px;
  flex-direction: column;
  gap: 10px;
  width: 220px;
  padding: 10px;
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color-light);
  border-radius: 6px;
}

.ptz-head {
  display: flex;
  gap: 8px;
  align-items: center;

  .ptz-title {
    font-size: 14px;
    font-weight: 600;
  }
}

.ptz-speed {
  display: flex;
  flex-direction: column;
  gap: 6px;

  .speed-label {
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
}

.ptz-pad {
  display: grid;
  grid-template-rows: repeat(3, 40px);
  grid-template-columns: repeat(3, 1fr);
  gap: 4px;

  &.is-disabled {
    opacity: 0.5;
  }

  .pad-center {
    display: flex;
    grid-row: 2;
    grid-column: 2;
    align-items: center;
    justify-content: center;
    font-size: 18px;
    color: var(--el-text-color-placeholder);
  }
}

.pad-btn {
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 16px;
  color: var(--el-text-color-regular);
  cursor: pointer;
  background: var(--el-fill-color-light);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 4px;
  user-select: none;
  touch-action: none;

  &:hover:not(:disabled) {
    color: var(--el-color-primary);
    border-color: var(--el-color-primary);
  }

  &.is-pushing:not(:disabled) {
    color: #fff;
    background: var(--el-color-primary);
    border-color: var(--el-color-primary);
  }

  &:disabled {
    cursor: not-allowed;
    opacity: 0.55;
  }
}

.ptz-lens {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 4px;

  .lens-btn {
    padding: 6px 4px;
    font-size: 12px;
    color: var(--el-text-color-regular);
    cursor: pointer;
    background: var(--el-fill-color-light);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 4px;
    user-select: none;
    touch-action: none;

    &:hover:not(:disabled) {
      color: var(--el-color-primary);
      border-color: var(--el-color-primary);
    }

    &.is-pushing:not(:disabled) {
      color: #fff;
      background: var(--el-color-primary);
      border-color: var(--el-color-primary);
    }

    &:disabled {
      cursor: not-allowed;
      opacity: 0.55;
    }
  }
}
</style>
