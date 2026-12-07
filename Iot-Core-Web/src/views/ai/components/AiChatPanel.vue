<!--
  AI 聊天面板：消息列表 + 进度提示 + 输入区。
  同时用于独立页面（/ai/chat）和组态运行页的抽屉（embedded=true）：
  两处共用同一套流式状态机，抽屉关闭时组件卸载会自动中止流。
-->
<template>
  <div class="ai-panel" :class="{ 'is-embedded': embedded }">
    <!-- 无权限 / 服务未就绪：直接把原因说清楚，不让用户对着不可用的输入框猜 -->
    <el-alert
      v-if="blockReason"
      :title="blockReason"
      type="warning"
      show-icon
      :closable="false"
      class="ai-panel__alert"
    />

    <div ref="scrollEl" v-loading="loadingHistory" class="ai-panel__list">
      <!-- 空会话：欢迎语 + 能力边界说明，避免用户以为它能下发指令 -->
      <div v-if="!messages.length" class="ai-panel__welcome">
        <el-icon class="ai-panel__welcome-icon"><MagicStick /></el-icon>
        <p class="ai-panel__welcome-title">{{ t("ai.greeting") }}</p>
        <p class="ai-panel__welcome-tip">{{ t("ai.emptyChat") }}</p>
      </div>

      <AiMessageItem
        v-for="(msg, i) in messages"
        :key="msg.id ?? `local-${i}`"
        :message="msg"
        :allow-feedback="canFeedback"
        :allow-retry="canRetry && i === messages.length - 1"
        @feedback="onFeedback(msg, $event)"
        @retry="retry(context)"
      />

      <!-- 进度行：工具阶段会显示「正在查询点位字典」这类具体动作 -->
      <div v-if="sending" class="ai-panel__status">
        <el-icon class="is-loading"><Loading /></el-icon>
        <span>{{ statusText || t("ai.stageThinking") }}</span>
      </div>
    </div>

    <AiInputBar
      ref="inputBarRef"
      :sending="sending"
      :disabled="!canChat || !!blockReason"
      :placeholder="t('ai.inputPlaceholder')"
      :disabled-placeholder="t('ai.noPermission')"
      :max-length="AI_MAX_MESSAGE_LEN"
      :quick-questions="quickQuestions"
      @send="send($event, context)"
      @stop="stop"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { Loading, MagicStick } from "@element-plus/icons-vue";
import { aiApi } from "@/api/ai";
import type { AiChatContext, AiFeedbackReason, AiStatus } from "@/api/ai";
import { hasPerms } from "@/utils/auth";
import { useAiStream, AI_MAX_MESSAGE_LEN } from "../composables/useAiStream";
import { QUICK_QUESTIONS } from "../types";
import type { AiChatMessage } from "../types";
import AiInputBar from "./AiInputBar.vue";
import AiMessageItem from "./AiMessageItem.vue";

const props = defineProps<{
  /** 嵌入抽屉：去掉外边框与最小高度，由抽屉控制尺寸 */
  embedded?: boolean;
  /** 组态运行页上下文（画面名 / 选中点位） */
  context?: AiChatContext;
}>();

const emit = defineEmits<{
  /** 一轮问答结束（成功/失败/中断）→ 页面刷新会话列表 */
  (e: "finished"): void;
  /** 首次发消息后服务端建立了会话 → 页面刷新会话列表 */
  (e: "created", conversationKey: string): void;
}>();

const { t } = useI18n();
const canChat = computed(() => hasPerms("ai:chat"));
const canFeedback = computed(() => hasPerms("ai:feedback:add"));
const quickQuestions = computed(() => QUICK_QUESTIONS.map(k => t(`ai.${k}`)));

const {
  messages,
  conversationKey,
  sending,
  statusText,
  loadingHistory,
  canRetry,
  send,
  stop,
  detach,
  retry,
  submitFeedback,
  openConversation,
  newChat
} = useAiStream();

/** 服务状态：只在有 ai:status 权限时查询，避免无权角色登录后刷一个 403 提示 */
const status = ref<AiStatus | null>(null);
onMounted(async () => {
  if (!hasPerms("ai:status")) return;
  try {
    const res = await aiApi.status();
    status.value = res?.Data ?? null;
  } catch {
    status.value = null;
  }
});

/** 禁用原因：无权限 → 未配置模型 → 熔断中；都为空表示可用 */
const blockReason = computed(() => {
  if (!canChat.value) return t("ai.noPermission");
  const s = status.value;
  if (!s) return "";
  if (!s.arkConfigured) return t("ai.errorConfigMissing");
  if (s.breakerOpen) return t("ai.errorUpstream");
  return "";
});

// ======== 自动滚动到底部 ========
const scrollEl = ref<HTMLElement>();
const inputBarRef = ref<InstanceType<typeof AiInputBar>>();

function scrollToBottom() {
  const el = scrollEl.value;
  if (el) el.scrollTop = el.scrollHeight;
}

// 消息内容、思考过程与进度行都可能变高：长度变化与末尾文本变化都触发一次滚动
watch(
  () => [
    messages.value.length,
    messages.value[messages.value.length - 1]?.content?.length ?? 0,
    messages.value[messages.value.length - 1]?.reasoning?.length ?? 0,
    statusText.value
  ],
  () => nextTick(scrollToBottom)
);

// ======== 事件 ========
function onFeedback(
  msg: AiChatMessage,
  payload: { rating?: 1 | -1; isCorrect?: 1 | -1; reasonCode?: AiFeedbackReason | ""; comment?: string }
) {
  void submitFeedback(msg, payload);
}

// 一轮结束刷新会话列表：msg_count / updated_at 变了，标题也可能刚生成
let wasSending = false;
watch(sending, v => {
  if (wasSending && !v) emit("finished");
  wasSending = v;
});

// 首次收到 meta 才有 conversationKey：通知页面把新会话插到列表顶部。
// 打开历史会话同样会变更 conversationKey，但那时不在生成中（sending=false），
// 不能当成新会话——否则列表顶部会短暂插入一条「新建会话」占位。
let announcedKey = "";
watch(conversationKey, key => {
  if (!key || key === announcedKey) return;
  announcedKey = key;
  if (sending.value) emit("created", key);
});

/** 打开历史会话（页面左侧列表点击时调用） */
async function openFromList(key: string) {
  // 打开历史会话同样会变更 conversationKey，但不是新建：预先标记，
  // 避免页面把该会话当成新会话插到列表顶部（表现为短暂闪现「新建会话」）
  announcedKey = key;
  await openConversation(key);
  await nextTick();
  scrollToBottom();
}

/** 开始新会话（页面「新建会话」按钮调用） */
function startNew() {
  newChat();
}

defineExpose({ openConversation: openFromList, startNew, stop, detach, inputBarRef });
</script>

<style scoped lang="scss">
.ai-panel {
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: 100%;
  padding: 12px 16px 8px;
  background: var(--el-bg-color);

  &.is-embedded {
    padding: 8px 10px 4px;
  }

  &__alert {
    margin-bottom: 8px;
    flex: none;
  }

  &__list {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-right: 4px;
  }

  &__welcome {
    padding: 48px 24px;
    text-align: center;
    color: var(--el-text-color-secondary);
  }

  &__welcome-icon {
    font-size: 34px;
    color: var(--el-color-primary);
  }

  &__welcome-title {
    margin: 12px 0 6px;
    font-size: 15px;
    color: var(--el-text-color-primary);
  }

  &__welcome-tip {
    margin: 0;
    font-size: 13px;
    line-height: 1.7;
  }

  &__status {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 4px 8px 10px;
    font-size: 13px;
    color: var(--el-text-color-secondary);
  }
}
</style>
