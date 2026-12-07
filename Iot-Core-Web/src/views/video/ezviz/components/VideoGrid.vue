<template>
  <div class="ezviz-grid" :class="`ezviz-grid--${store.gridMode}`">
    <div
      v-for="slot in store.visibleSlots"
      :key="slot.index"
      class="slot"
      :class="{ 'slot--active': slot.index === store.activeIndex, 'slot--filled': !!slot.target }"
      @click="store.setActive(slot.index)"
    >
      <!-- 槽位头：通道名 / 在线状态 / 清晰度 / 全屏 / 关闭 -->
      <div class="slot-head">
        <span class="slot-no">{{ t("ezviz.slotIndex", { n: slot.index + 1 }) }}</span>
        <template v-if="slot.target">
          <span class="slot-status" :class="slot.target.status === 1 ? 'is-online' : 'is-offline'" />
          <span class="slot-name" :title="slot.target.channelName">{{ slot.target.channelName }}</span>
          <span v-if="slot.target.isEncrypt === 1" class="slot-lock">
            <el-icon><Lock /></el-icon>
          </span>
          <span class="slot-actions" @click.stop>
            <el-dropdown trigger="click" @command="q => store.setQuality(slot.index, q as EzvizQuality)">
              <el-button link type="primary" size="small">
                {{ slot.quality === "hd" ? t("ezviz.qualityHd") : t("ezviz.qualitySd") }}
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item command="hd">{{ t("ezviz.qualityHd") }}</el-dropdown-item>
                  <el-dropdown-item command="sd">{{ t("ezviz.qualitySd") }}</el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
            <el-button link type="primary" size="small" :icon="FullScreen" :title="t('ezviz.slotFullscreen')" @click="toggleFullscreen(slot.index)" />
            <el-button link type="danger" size="small" :icon="Close" :title="t('ezviz.slotClose')" @click="store.releaseSlot(slot.index)" />
          </span>
        </template>
      </div>

      <!-- 槽位主体 -->
      <div :ref="el => setSlotBody(slot.index, el)" class="slot-body">
        <div v-if="!slot.target" class="slot-empty">
          <el-icon class="empty-icon"><VideoCamera /></el-icon>
          <span>{{ t("ezviz.slotEmpty") }}</span>
        </div>

        <div v-else-if="slot.loading" class="slot-empty">
          <el-icon class="is-loading"><Loading /></el-icon>
          <span>{{ t("ezviz.slotLoading") }}</span>
        </div>

        <div v-else-if="slot.error" class="slot-empty slot-empty--error">
          <el-icon class="empty-icon"><WarningFilled /></el-icon>
          <span class="err-text">{{ slot.error }}</span>
          <div class="err-actions">
            <el-button size="small" type="primary" plain @click.stop="store.retrySlot(slot.index)">
              {{ t("ezviz.slotRetry") }}
            </el-button>
            <el-button size="small" plain @click.stop="store.releaseSlot(slot.index)">{{ t("ezviz.slotClose") }}</el-button>
          </div>
        </div>

        <template v-else>
          <EzvizPlayer
            v-if="slot.play"
            :slot-id="slot.index"
            :play-params="slot.play"
            :valid-code="slot.validCode"
            @ready="onPlayerReady(slot.index)"
            @valid-code-error="onValidCodeError(slot.index)"
            @retry="store.retrySlot(slot.index)"
          />

          <!-- 加密通道：未开始播放或验证码错误时要求输入设备验证码 -->
          <div v-if="needValidCode(slot)" class="slot-valid" @click.stop>
            <div class="valid-title">
              <el-icon><Lock /></el-icon>
              {{ t("ezviz.validCodeTitle") }}
            </div>
            <div class="valid-tip">{{ t("ezviz.validCodeTip") }}</div>
            <div class="valid-row">
              <el-input
                v-model="validInputs[slot.index]"
                size="small"
                maxlength="6"
                clearable
                :placeholder="t('ezviz.validCodePlaceholder')"
                @keyup.enter="submitValidCode(slot.index)"
              />
              <el-button size="small" type="primary" @click="submitValidCode(slot.index)">
                {{ t("ezviz.validCodeConfirm") }}
              </el-button>
            </div>
            <div v-if="slot.validCodeError" class="valid-err">{{ t("ezviz.validCodeError") }}</div>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive } from "vue";
import { useI18n } from "vue-i18n";
import { Close, FullScreen, Loading, Lock, VideoCamera, WarningFilled } from "@element-plus/icons-vue";
import { message } from "@/utils/message";
import EzvizPlayer from "./EzvizPlayer.vue";
import { useEzvizStore, type EzvizQuality, type EzvizSlot } from "../store/ezviz";

defineOptions({ name: "EzvizVideoGrid" });

const { t } = useI18n();
const store = useEzvizStore();

/** 槽位 body 的 dom：全屏时直接对这块区域 requestFullscreen */
const bodyEls: Record<number, HTMLElement | null> = {};
/** 验证码输入（按槽位缓存，切换通道不会串值） */
const validInputs = reactive<Record<number, string>>({});

function setSlotBody(index: number, el: any) {
  bodyEls[index] = (el as HTMLElement) || null;
}

/** 加密通道需要验证码：尚未取到播放参数，或播放器回报验证码错误 */
function needValidCode(slot: EzvizSlot): boolean {
  const encrypt = slot.target?.isEncrypt === 1 || slot.play?.isEncrypt === 1;
  return encrypt && (!slot.play || slot.validCodeError);
}

function submitValidCode(index: number) {
  const code = (validInputs[index] || "").trim();
  if (!code) {
    message(t("ezviz.validCodeRequired"), { type: "warning" });
    return;
  }
  store.setValidCode(index, code);
}

function onPlayerReady(index: number) {
  store.markValidCodeError(index, false);
}

function onValidCodeError(index: number) {
  store.markValidCodeError(index, true);
}

function toggleFullscreen(index: number) {
  const el = bodyEls[index];
  if (!el) return;
  if (document.fullscreenElement) {
    void document.exitFullscreen?.();
    return;
  }
  void el.requestFullscreen?.();
}
</script>

<style lang="scss" scoped>
.ezviz-grid {
  display: grid;
  gap: 8px;
  width: 100%;
  height: 100%;

  &--1 {
    grid-template-rows: 1fr;
    grid-template-columns: 1fr;
  }

  &--4 {
    grid-template-rows: repeat(2, 1fr);
    grid-template-columns: repeat(2, 1fr);
  }

  &--9 {
    grid-template-rows: repeat(3, 1fr);
    grid-template-columns: repeat(3, 1fr);
  }
}

.slot {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: #0b0f14;
  border: 1px solid #2a323d;
  border-radius: 6px;
  transition: border-color 0.15s;

  &--active {
    border-color: var(--el-color-primary);
    box-shadow: 0 0 0 1px var(--el-color-primary) inset;
  }
}

.slot-head {
  display: flex;
  flex: 0 0 30px;
  gap: 6px;
  align-items: center;
  padding: 0 8px;
  font-size: 12px;
  color: #c6cdd6;
  background: #151b23;

  .slot-no {
    flex: none;
    color: #7c8794;
  }

  .slot-status {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;

    &.is-online {
      background: #35c46a;
    }

    &.is-offline {
      background: #6b7480;
    }
  }

  .slot-name {
    flex: 1 1 auto;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .slot-lock {
    flex: none;
    color: #e6a23c;
  }

  .slot-actions {
    display: flex;
    flex: none;
    gap: 2px;
    align-items: center;
  }
}

.slot-body {
  position: relative;
  flex: 1 1 auto;
  min-height: 0;
  background: #000;
}

.slot-empty {
  display: flex;
  flex-direction: column;
  gap: 8px;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  padding: 12px;
  font-size: 13px;
  color: #8b95a1;
  text-align: center;

  .empty-icon {
    font-size: 26px;
  }

  &--error {
    color: #ffb4b4;
  }

  .err-text {
    max-width: 92%;
    word-break: break-all;
  }

  .err-actions {
    display: flex;
    gap: 8px;
  }
}

.slot-valid {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  align-items: center;
  justify-content: center;
  padding: 12px;
  font-size: 12px;
  color: #d5dbe3;
  background: rgb(0 0 0 / 78%);

  .valid-title {
    display: flex;
    gap: 6px;
    align-items: center;
    font-size: 13px;
    font-weight: 600;
    color: #e6a23c;
  }

  .valid-tip {
    color: #9aa4b0;
    text-align: center;
  }

  .valid-row {
    display: flex;
    gap: 8px;
    align-items: center;
    width: 240px;
    max-width: 90%;
  }

  .valid-err {
    color: #ffb4b4;
  }
}
</style>
