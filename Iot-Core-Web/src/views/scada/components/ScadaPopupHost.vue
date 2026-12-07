<!--
  日期 2026-12-05
  作者：范范zwf
  作用：【组态运行】全局弹窗宿主：挂在 App.vue，遮罩覆盖整个应用，按栈叠层
-->
<template>
  <Teleport :to="teleportTo">
    <!-- 一层弹窗 = 全屏遮罩 + 居中卡片；层级由 popup-service 统一取号，后开者在上 -->
    <div
      v-for="popup in scadaPopups"
      :key="popup.id"
      class="scada-popup-layer"
      :style="{ zIndex: popup.zIndex }"
    >
      <!-- 遮罩点击不关闭，防误触；关闭走右上角按钮或 ESC -->
      <div class="scada-popup-mask" />
      <section class="scada-popup-card" :style="cardStyle(popup)">
        <header class="scada-popup-head">
          <span class="scada-popup-title" :title="popup.title">{{ popup.title }}</span>
          <el-button
            text
            :icon="Close"
            class="scada-popup-close"
            :title="t('scada.popupClose')"
            @click="closeScadaPopup(popup.id)"
          />
        </header>
        <div class="scada-popup-body">
          <ScadaPopupWindow :popup="popup" />
        </div>
      </section>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, reactive, ref } from "vue";
import { useI18n } from "vue-i18n";
import { Close } from "@element-plus/icons-vue";
import { closeScadaPopup, scadaPopups } from "../runtime/popup-service";
import type { ScadaPopupEntry } from "../runtime/popup-service";
import ScadaPopupWindow from "./ScadaPopupWindow.vue";

defineOptions({ name: "ScadaPopupHost" });

const { t } = useI18n();
/**
 * 弹窗默认 Teleport 到 body；
 * 运行页全屏时浏览器只渲染 fullscreenElement 的子树，必须跟着挪进去，否则弹窗看不见。
 */
const teleportTo = ref<HTMLElement | string>("body");
let prevOverflow = "";

/** 与样式表保持一致的固定 chrome：层内边距 16、正文内边距 8、卡片边框 1（单边） */
const LAYER_PADDING = 16;
const BODY_PADDING = 8;
const CARD_BORDER = 1;

/** 视口尺寸 + 标题栏实测高度；窗口 resize / 全屏切换后重算 */
const viewport = reactive({ width: window.innerWidth, height: window.innerHeight });
const headHeight = ref(44);

/** 标题栏高度必须实测：el-button 的默认高度会把它撑高，不能按字号硬编码 */
function measure(): void {
  viewport.width = window.innerWidth;
  viewport.height = window.innerHeight;
  const head = document.querySelector<HTMLElement>(".scada-popup-head");
  if (head) headHeight.value = head.offsetHeight;
}

/**
 * 卡片尺寸：按目标画面 stage 1:1 定尺寸（600×400 就弹 600×400 的画面）。
 * 只有浏览器可用区域放不下时才等比缩小（缩放系数封顶 1，不自动放大）。
 */
function cardStyle(popup: ScadaPopupEntry): Record<string, string> {
  const chromeX = CARD_BORDER * 2 + BODY_PADDING * 2;
  const chromeY = CARD_BORDER * 2 + BODY_PADDING * 2 + headHeight.value;
  const availW = Math.max(160, viewport.width - LAYER_PADDING * 2 - chromeX);
  const availH = Math.max(120, viewport.height - LAYER_PADDING * 2 - chromeY);
  const scale = Math.min(
    1,
    availW / Math.max(popup.stage.width, 1),
    availH / Math.max(popup.stage.height, 1)
  );
  const contentW = Math.max(1, Math.floor(popup.stage.width * scale));
  const contentH = Math.max(1, Math.floor(popup.stage.height * scale));
  return {
    width: `${contentW + chromeX}px`,
    height: `${contentH + chromeY}px`
  };
}

/** 全屏进出时同步 Teleport 目标，并在下一帧重算视口（全屏后不一定再触发 resize） */
function syncTeleport(): void {
  teleportTo.value = document.fullscreenElement instanceof HTMLElement ? document.fullscreenElement : "body";
  requestAnimationFrame(measure);
}

/** ESC 关最上层；MessageBox 打开时让给它，避免一次 ESC 既取消输入又关弹窗 */
function onKeydown(event: KeyboardEvent): void {
  if (event.key !== "Escape") return;
  if (document.querySelector(".el-overlay-message-box")) return;
  event.preventDefault();
  closeScadaPopup();
}

onMounted(() => {
  syncTeleport();
  // Teleport 落 DOM 后量一次标题栏，避免首帧按默认高度算出的尺寸偏小
  void nextTick().then(measure);
  document.addEventListener("fullscreenchange", syncTeleport);
  window.addEventListener("resize", measure);
  window.addEventListener("keydown", onKeydown);
  // 多层弹窗期间锁住底层页面滚动，关闭最后一个时恢复
  prevOverflow = document.body.style.overflow;
  document.body.style.overflow = "hidden";
});

onBeforeUnmount(() => {
  document.removeEventListener("fullscreenchange", syncTeleport);
  window.removeEventListener("resize", measure);
  window.removeEventListener("keydown", onKeydown);
  document.body.style.overflow = prevOverflow;
});
</script>

<style scoped lang="scss">
/* 一层弹窗：固定铺满视口，负责遮罩与居中（padding 与脚本 LAYER_PADDING 同步） */
.scada-popup-layer {
  position: fixed;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

/* 遮罩：覆盖侧边栏、标签栏与弹窗组件；点击不关闭 */
.scada-popup-mask {
  position: absolute;
  inset: 0;
  background: rgb(0 0 0 / 45%);
}

/* 弹窗卡片：按画布 1:1 定尺寸，浏览器放不下时才等比缩小（cardStyle 负责） */
.scada-popup-card {
  position: relative;
  z-index: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color-light);
  border-radius: 8px;
  box-shadow: var(--el-box-shadow-dark);
}

/* 标题栏：画面名 + 关闭按钮 */
.scada-popup-head {
  display: flex;
  flex-shrink: 0;
  align-items: center;
  justify-content: space-between;
  padding: 6px 8px 6px 14px;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

/* 标题过长时省略，悬浮看全名 */
.scada-popup-title {
  overflow: hidden;
  font-size: 14px;
  font-weight: 600;
  color: var(--el-text-color-primary);
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 正文：尺寸已按画布比例算好，SVG 宿主铺满即可（padding 与脚本 BODY_PADDING 同步） */
.scada-popup-body {
  flex: 1;
  min-height: 0;
  padding: 8px;
}
</style>
