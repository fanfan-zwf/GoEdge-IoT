<!--
  AI 会话分享弹窗（/ai/chat 头部「分享」按钮）：
  - 生成/覆盖分享链接：随机 key + 有效期（1/7/30 天，默认 7 天）
  - 已分享时显示完整链接、过期时间，可复制或取消分享
  - 链接格式：{origin}{base}/ai/share/{shareKey}（免登录只读查看）
-->
<template>
  <el-dialog
    :model-value="modelValue"
    :title="t('ai.shareTitle')"
    width="500px"
    append-to-body
    destroy-on-close
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div v-if="currentKey" class="ai-share__current">
      <el-input :model-value="shareUrl" readonly>
        <template #append>
          <el-button :icon="CopyDocument" @click="copyLink">{{ t("ai.copy") }}</el-button>
        </template>
      </el-input>
      <div class="ai-share__expire" :class="{ 'is-expired': expired }">
        {{ expired ? t("ai.shareExpired") : t("ai.shareExpireAt", { time: currentExpire }) }}
      </div>
    </div>

    <div class="ai-share__form">
      <span class="ai-share__label">{{ t("ai.shareExpireDays") }}</span>
      <el-select v-model="days" class="ai-share__days">
        <el-option :value="1" :label="t('ai.shareDay', { n: 1 })" />
        <el-option :value="7" :label="t('ai.shareDay', { n: 7 })" />
        <el-option :value="30" :label="t('ai.shareDay', { n: 30 })" />
      </el-select>
      <el-button type="primary" :loading="saving" @click="generate">
        {{ currentKey ? t("ai.shareRegenerate") : t("ai.shareGenerate") }}
      </el-button>
    </div>
    <div class="ai-share__hint">{{ t("ai.shareHint") }}</div>

    <template #footer>
      <el-button v-if="currentKey" type="danger" plain :loading="canceling" @click="cancelShare">
        {{ t("ai.shareCancel") }}
      </el-button>
      <el-button @click="emit('update:modelValue', false)">{{ t("ai.close") }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { ElMessage } from "element-plus";
import { CopyDocument } from "@element-plus/icons-vue";
import { aiApi } from "@/api/ai";

const props = defineProps<{
  modelValue: boolean;
  conversationKey: string;
  /** 当前会话已有分享 key（空=未分享），由父级会话列表传入 */
  shareKey?: string;
  /** 分享过期时间（yyyy-MM-dd HH:mm:ss） */
  shareExpireAt?: string;
}>();

const emit = defineEmits<{
  (e: "update:modelValue", v: boolean): void;
  /** 分享状态变更：新链接或取消（null），父级据此就地刷新列表项 */
  (e: "updated", payload: { shareKey: string; shareExpireAt: string } | null): void;
}>();

const { t } = useI18n();

const days = ref(7);
const saving = ref(false);
const canceling = ref(false);

const currentKey = computed(() => props.shareKey || "");
const currentExpire = computed(() => props.shareExpireAt || "");

/** 分享链接：部署在子路径时也能正确拼接（base 默认 "/"） */
const shareUrl = computed(() => {
  if (!currentKey.value) return "";
  const base = (import.meta.env.BASE_URL || "/").replace(/\/$/, "");
  return `${window.location.origin}${base}/ai/share/${currentKey.value}`;
});

/** 过期判断：按 "yyyy-MM-dd HH:mm:ss" 解析（替换 - 为 / 兼容 Safari） */
const expired = computed(() => {
  if (!currentExpire.value) return false;
  const ts = Date.parse(currentExpire.value.replace(/-/g, "/"));
  return Number.isFinite(ts) && ts <= Date.now();
});

async function generate() {
  if (!props.conversationKey) return;
  saving.value = true;
  try {
    const res = await aiApi.conversationShare({ conversationKey: props.conversationKey, expireDays: days.value });
    const data = res?.Data;
    if (!data?.shareKey) return;
    emit("updated", { shareKey: data.shareKey, shareExpireAt: data.expireAt });
    ElMessage.success(t("ai.shareGenerated"));
  } catch {
    /* 拦截器已提示 */
  } finally {
    saving.value = false;
  }
}

async function cancelShare() {
  if (!props.conversationKey) return;
  canceling.value = true;
  try {
    await aiApi.conversationShareCancel({ conversationKey: props.conversationKey });
    emit("updated", null);
    ElMessage.success(t("ai.shareCanceled"));
  } catch {
    /* 拦截器已提示 */
  } finally {
    canceling.value = false;
  }
}

async function copyLink() {
  if (!shareUrl.value) return;
  try {
    await navigator.clipboard.writeText(shareUrl.value);
    ElMessage.success(t("ai.shareCopySuccess"));
  } catch {
    // 非安全上下文（http 内网 IP）没有 clipboard API，退回 execCommand
    const ta = document.createElement("textarea");
    ta.value = shareUrl.value;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    document.execCommand("copy");
    ta.remove();
    ElMessage.success(t("ai.shareCopySuccess"));
  }
}
</script>

<style scoped lang="scss">
.ai-share {
  &__current {
    margin-bottom: 14px;
  }

  &__expire {
    margin-top: 6px;
    font-size: 12px;
    color: var(--el-text-color-secondary);

    &.is-expired {
      color: var(--el-color-danger);
    }
  }

  &__form {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  &__label {
    font-size: 13px;
    color: var(--el-text-color-regular);
  }

  &__days {
    width: 120px;
  }

  &__hint {
    margin-top: 12px;
    font-size: 12px;
    line-height: 1.6;
    color: var(--el-text-color-secondary);
  }
}
</style>
