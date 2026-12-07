<!--
  输入区：Enter 发送 / Shift+Enter 换行，≤500 字；生成中禁用输入并显示「停止」。
  快捷提问只填充输入框，不自动发送（避免误触把不完整的句子发出去）。
-->
<template>
  <div class="ai-input">
    <div v-if="quickQuestions.length && !sending && !disabled" class="ai-input__chips">
      <el-tag v-for="q in quickQuestions" :key="q" class="ai-input__chip" effect="plain" round @click="fill(q)">
        {{ q }}
      </el-tag>
    </div>

    <div class="ai-input__box" :class="{ 'is-disabled': disabled }">
      <el-input
        ref="inputRef"
        v-model="text"
        type="textarea"
        :rows="2"
        :maxlength="maxLength"
        resize="none"
        :disabled="disabled || sending"
        :placeholder="disabled ? disabledPlaceholder : placeholder"
        @keydown="onKeydown"
      />
      <div class="ai-input__footer">
        <span class="ai-input__count" :class="{ 'is-limit': text.length >= maxLength }">
          {{ text.length }}/{{ maxLength }}
        </span>
        <div class="ai-input__actions">
          <el-button v-if="sending" type="danger" plain :icon="VideoPause" @click="emit('stop')">
            {{ t("ai.stop") }}
          </el-button>
          <el-button v-else type="primary" :icon="Promotion" :disabled="disabled || !text.trim()" @click="submit">
            {{ t("ai.send") }}
          </el-button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { nextTick, ref } from "vue";
import { useI18n } from "vue-i18n";
import { Promotion, VideoPause } from "@element-plus/icons-vue";

const props = defineProps<{
  /** 正在生成回答 */
  sending: boolean;
  /** 无使用权限或服务未就绪：整体禁用 */
  disabled?: boolean;
  placeholder: string;
  disabledPlaceholder?: string;
  maxLength: number;
  /** 快捷提问文案（点击只填充输入框） */
  quickQuestions: string[];
}>();

const emit = defineEmits<{
  (e: "send", text: string): void;
  (e: "stop"): void;
}>();

const { t } = useI18n();
const text = ref("");
const inputRef = ref();

function fill(q: string) {
  text.value = q;
  nextTick(() => inputRef.value?.focus?.());
}

function submit() {
  const value = text.value.trim();
  if (!value || props.sending || props.disabled) return;
  emit("send", value);
  text.value = "";
}

/** Enter 发送；Shift+Enter 与输入法组词（isComposing）不拦截 */
function onKeydown(e: KeyboardEvent) {
  if (e.key !== "Enter" || e.shiftKey || (e as any).isComposing) return;
  e.preventDefault();
  submit();
}

/** 供父组件（如点击快捷提问）直接写入内容 */
function setText(value: string) {
  text.value = value;
}

defineExpose({ setText, focus: () => inputRef.value?.focus?.() });
</script>

<style scoped lang="scss">
.ai-input {
  padding: 8px 4px 4px;

  &__chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-bottom: 8px;
  }

  &__chip {
    cursor: pointer;

    &:hover {
      color: var(--el-color-primary);
      border-color: var(--el-color-primary);
    }
  }

  &__box {
    border: 1px solid var(--el-border-color);
    border-radius: 8px;
    padding: 6px 8px 4px;
    background: var(--el-bg-color);
    transition: border-color 0.2s;

    &:focus-within {
      border-color: var(--el-color-primary);
    }

    &.is-disabled {
      background: var(--el-fill-color-lighter);
    }

    :deep(.el-textarea__inner) {
      box-shadow: none;
      padding: 4px 2px;
      background: transparent;
    }
  }

  &__footer {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-top: 2px;
  }

  &__count {
    font-size: 12px;
    color: var(--el-text-color-secondary);

    &.is-limit {
      color: var(--el-color-warning);
    }
  }

  &__actions {
    display: flex;
    gap: 8px;
  }
}
</style>
