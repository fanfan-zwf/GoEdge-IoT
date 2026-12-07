<!--
  AI 回答气泡：用户消息右对齐，助手消息左对齐。
  助手正文按纯文本渲染（white-space: pre-wrap），不引入 markdown 依赖，避免 XSS。
-->
<template>
  <div class="ai-msg" :class="message.role === 'user' ? 'ai-msg--user' : 'ai-msg--assistant'">
    <div class="ai-msg__avatar">
      <el-icon>
        <UserFilled v-if="message.role === 'user'" />
        <MagicStick v-else />
      </el-icon>
    </div>

    <div class="ai-msg__body">
      <div class="ai-msg__bubble" :class="{ 'is-error': message.status === 3 }">
        <!-- 深度思考：流式阶段自动展开，正文开始后自动折叠，可点标题手动展开 -->
        <div v-if="message.role === 'assistant' && message.reasoning" class="ai-msg__think">
          <div class="ai-msg__think-head" @click="thinkOpen = !thinkOpen">
            <el-icon class="ai-msg__think-arrow" :class="{ 'is-open': thinkOpen }"><CaretRight /></el-icon>
            <span>{{ t("ai.thinkingTitle") }}</span>
            <el-icon v-if="thinking" class="is-loading ai-msg__think-loading"><Loading /></el-icon>
          </div>
          <div v-show="thinkOpen" class="ai-msg__think-body">{{ message.reasoning }}</div>
        </div>

        <!-- 生成中且尚无任何输出：显示呼吸点，避免空气泡 -->
        <span v-if="message.status === 0 && !message.content && !message.reasoning" class="ai-msg__typing">
          <i />
          <i />
          <i />
        </span>
        <div v-if="message.content" class="ai-msg__text">{{ message.content }}</div>

        <!-- 图表动作：曲线按 traceId 二次拉取，与正文同源同版权 -->
        <div v-if="chartActions.length" class="ai-msg__charts">
          <AiChartBlock v-for="a in chartActions" :key="a.chartId" :action="a" compact />
        </div>

        <div v-if="message.status === 3 && message.errorMessage" class="ai-msg__error">
          {{ message.errorMessage }}
        </div>
      </div>

      <!-- 元信息行：状态 / 耗时 / 操作 -->
      <div class="ai-msg__meta">
        <span v-if="message.status === 2" class="ai-msg__tag">{{ t("ai.stopped") }}</span>
        <span v-if="message.latencyMs" class="ai-msg__time">
          {{ t("ai.elapsed", { sec: (message.latencyMs / 1000).toFixed(1) }) }}
        </span>
        <span v-else-if="message.createdAt" class="ai-msg__time">{{ message.createdAt }}</span>

        <template v-if="message.role === 'assistant' && message.content">
          <el-button link size="small" :icon="CopyDocument" @click="copyText">{{ t("ai.copy") }}</el-button>

          <template v-if="allowFeedback && message.status === 1 && message.id">
            <!-- 维度一：回复是否正确（1=正确 -1=不正确，独立落库） -->
            <span class="ai-msg__divider" />
            <el-button
              link
              size="small"
              :type="message.feedback?.isCorrect === 1 ? 'success' : undefined"
              :icon="Check"
              :title="t('ai.correct')"
              @click="submitCorrect(1)"
            >
              {{ t("ai.correct") }}
            </el-button>
            <el-button
              link
              size="small"
              :type="message.feedback?.isCorrect === -1 ? 'danger' : undefined"
              :icon="Close"
              :title="t('ai.incorrect')"
              @click="submitCorrect(-1)"
            >
              {{ t("ai.incorrect") }}
            </el-button>

            <!-- 维度二：是否有帮助（1=有帮助 -1=没帮助，独立落库） -->
            <span class="ai-msg__divider" />
            <el-button
              link
              size="small"
              :type="message.feedback?.rating === 1 ? 'success' : undefined"
              :title="t('ai.like')"
              @click="submitHelpful(1)"
            >
              <svg class="ai-msg__thumb" viewBox="0 0 24 24" aria-hidden="true">
                <path
                  d="M1 21h4V9H1v12zm22-11c0-1.1-.9-2-2-2h-6.31l.95-4.57.03-.32c0-.41-.17-.79-.44-1.06L14.17 1 7.59 7.59C7.22 7.95 7 8.45 7 9v10c0 1.1.9 2 2 2h9c.83 0 1.54-.5 1.84-1.22l3.02-7.05c.09-.23.14-.47.14-.73v-2z"
                />
              </svg>
              {{ t("ai.like") }}
            </el-button>
            <el-popover v-model:visible="reasonVisible" :width="280" trigger="click" placement="top-end">
              <template #reference>
                <el-button
                  link
                  size="small"
                  :type="message.feedback?.rating === -1 ? 'danger' : undefined"
                  :title="t('ai.dislike')"
                >
                  <svg class="ai-msg__thumb" viewBox="0 0 24 24" aria-hidden="true">
                    <path
                      d="M15 3H6c-.83 0-1.54.5-1.84 1.22l-3.02 7.05c-.09.23-.14.47-.14.73v2c0 1.1.9 2 2 2h6.31l-.95 4.57-.03.32c0 .41.17.79.44 1.06L9.83 23l6.59-6.59c.36-.36.58-.86.58-1.41V5c0-1.1-.9-2-2-2zm4 0v12h4V3h-4z"
                    />
                  </svg>
                  {{ t("ai.dislike") }}
                </el-button>
              </template>
              <div class="ai-reason">
                <div class="ai-reason__title">{{ t("ai.feedbackTitle") }}</div>
                <el-radio-group v-model="reason" class="ai-reason__group">
                  <el-radio v-for="r in reasons" :key="r.value" :value="r.value">{{ r.label }}</el-radio>
                </el-radio-group>
                <el-input
                  v-model="comment"
                  type="textarea"
                  :rows="2"
                  maxlength="500"
                  show-word-limit
                  :placeholder="t('ai.feedbackComment')"
                />
                <div class="ai-reason__footer">
                  <el-button size="small" @click="reasonVisible = false">{{ t("ai.cancel") }}</el-button>
                  <el-button size="small" type="primary" @click="submitReason">{{ t("ai.submit") }}</el-button>
                </div>
              </div>
            </el-popover>
          </template>

          <el-button v-if="allowRetry" link size="small" :icon="RefreshRight" @click="emit('retry')">
            {{ t("ai.retry") }}
          </el-button>
        </template>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { ElMessage } from "element-plus";
import {
  CaretRight,
  Check,
  Close,
  CopyDocument,
  Loading,
  MagicStick,
  RefreshRight,
  UserFilled
} from "@element-plus/icons-vue";
import type { AiChartAction, AiFeedbackReason } from "@/api/ai";
import type { AiChatMessage } from "../types";
import AiChartBlock from "./AiChartBlock.vue";

const props = defineProps<{
  message: AiChatMessage;
  /** 是否有 ai:feedback:add 权限 */
  allowFeedback?: boolean;
  /** 是否展示「重试」（仅最后一条失败/中断的回答） */
  allowRetry?: boolean;
}>();

const emit = defineEmits<{
  (
    e: "feedback",
    payload: { rating?: 1 | -1; isCorrect?: 1 | -1; reasonCode?: AiFeedbackReason | ""; comment?: string }
  ): void;
  (e: "retry"): void;
}>();

const { t } = useI18n();

/** 气泡内的图表动作（二期可能有 jump_scene 等非图表动作，此处只筛图表） */
const chartActions = computed(() =>
  (props.message.actions || []).filter((a): a is AiChartAction => a.actionType === "render_chart")
);

/** 不满意原因（与后端 reasonCode 白名单一致） */
const reasons = computed<Array<{ value: AiFeedbackReason; label: string }>>(() => [
  { value: "wrong_value", label: t("ai.reasonWrongValue") },
  { value: "wrong_tag", label: t("ai.reasonWrongTag") },
  { value: "too_long", label: t("ai.reasonTooLong") },
  { value: "off_topic", label: t("ai.reasonOffTopic") },
  { value: "other", label: t("ai.reasonOther") }
]);

const reasonVisible = ref(false);
const reason = ref<AiFeedbackReason>("wrong_value");
const comment = ref("");

/** 思考过程面板：仅在流式生成中默认展开；历史回显默认折叠，尊重用户手动展开状态 */
const thinkOpen = ref(props.message.status === 0 && !props.message.content);
const thinking = computed(() => props.message.status === 0 && !props.message.content);
watch(
  () => props.message.content,
  (v, old) => {
    if (v && !old) thinkOpen.value = false;
  }
);

/** 维度一：回复是否正确（直接提交，两个维度互不覆盖） */
function submitCorrect(isCorrect: 1 | -1) {
  emit("feedback", { isCorrect });
}

/** 维度二：有帮助直接提交；没帮助先选原因再提交 */
function submitHelpful(rating: 1 | -1) {
  emit("feedback", { rating });
}

function submitReason() {
  reasonVisible.value = false;
  emit("feedback", { rating: -1, reasonCode: reason.value, comment: comment.value });
  comment.value = "";
}

async function copyText() {
  try {
    await navigator.clipboard.writeText(props.message.content);
    ElMessage.success(t("ai.copied"));
  } catch {
    // 非安全上下文（http 内网 IP）没有 clipboard API，退回 execCommand
    const ta = document.createElement("textarea");
    ta.value = props.message.content;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    document.execCommand("copy");
    ta.remove();
    ElMessage.success(t("ai.copied"));
  }
}
</script>

<style scoped lang="scss">
.ai-msg {
  display: flex;
  gap: 10px;
  padding: 10px 4px;

  &--user {
    flex-direction: row-reverse;

    .ai-msg__bubble {
      background: var(--el-color-primary);
      color: #fff;
      border-radius: 10px 2px 10px 10px;
    }

    .ai-msg__meta {
      justify-content: flex-end;
    }
  }

  &--assistant .ai-msg__bubble {
    background: var(--el-fill-color-lighter);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 2px 10px 10px 10px;
  }

  &__avatar {
    flex: none;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    display: flex;
    align-items: center;
    justify-content: center;
    color: var(--el-color-primary);
    background: var(--el-color-primary-light-9);
  }

  &__body {
    max-width: min(760px, 82%);
    min-width: 0;
  }

  &__bubble {
    padding: 9px 12px;
    font-size: 14px;
    line-height: 1.7;
    word-break: break-word;

    &.is-error {
      border-color: var(--el-color-danger-light-5);
      background: var(--el-color-danger-light-9);
    }
  }

  &__text {
    white-space: pre-wrap;
  }

  &__think {
    margin-bottom: 8px;
    padding: 2px 0 2px 8px;
    border-left: 2px solid var(--el-color-primary-light-7);
    font-size: 13px;

    &-head {
      display: flex;
      align-items: center;
      gap: 4px;
      color: var(--el-text-color-secondary);
      cursor: pointer;
      user-select: none;
    }

    &-arrow {
      transition: transform 0.15s ease;

      &.is-open {
        transform: rotate(90deg);
      }
    }

    &-loading {
      color: var(--el-color-primary);
    }

    &-body {
      margin-top: 4px;
      max-height: 220px;
      overflow-y: auto;
      white-space: pre-wrap;
      line-height: 1.65;
      color: var(--el-text-color-regular);
    }
  }

  &__error {
    margin-top: 6px;
    font-size: 12px;
    color: var(--el-color-danger);
  }

  &__typing {
    display: inline-flex;
    gap: 4px;
    align-items: center;

    i {
      width: 6px;
      height: 6px;
      border-radius: 50%;
      background: var(--el-color-primary);
      opacity: 0.35;
      animation: ai-blink 1.2s infinite ease-in-out;

      &:nth-child(2) {
        animation-delay: 0.2s;
      }

      &:nth-child(3) {
        animation-delay: 0.4s;
      }
    }
  }

  &__meta {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: 4px;
    min-height: 22px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }

  &__divider {
    width: 1px;
    height: 12px;
    background: var(--el-border-color);
  }

  /* 大拇指图标：跟随按钮文字颜色（success/danger 高亮） */
  &__thumb {
    width: 14px;
    height: 14px;
    margin-right: 3px;
    fill: currentColor;
  }

  &__tag {
    padding: 0 6px;
    border-radius: 4px;
    background: var(--el-fill-color);
  }
}

.ai-reason {
  &__title {
    font-weight: 600;
    margin-bottom: 6px;
  }

  &__group {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
    margin-bottom: 8px;
  }

  &__footer {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 8px;
  }
}

@keyframes ai-blink {
  0%,
  80%,
  100% {
    opacity: 0.25;
  }

  40% {
    opacity: 1;
  }
}
</style>
