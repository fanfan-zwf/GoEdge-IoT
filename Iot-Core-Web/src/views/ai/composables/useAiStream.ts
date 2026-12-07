/**
 * AI 问答流式状态机（页面与组态抽屉共用）。
 *
 * 职责：维护消息列表与「发送中」状态、把 SSE 事件翻译成气泡内容、
 * 处理停止/重试/反馈、加载历史会话。组件只负责渲染与交互。
 */
import { computed, onBeforeUnmount, ref } from "vue";
import { useI18n } from "vue-i18n";
import { ElMessage } from "element-plus";
import { aiApi, streamAiChat, streamAiChatAttach } from "@/api/ai";
import type {
  AiAction,
  AiChatContext,
  AiFeedbackReason,
  AiStreamHandle,
  AiStreamHandlers,
  AiMessageItem
} from "@/api/ai";
import type { AiChatMessage } from "../types";

/** 与后端 AGENT.max_message_len 一致：前端先挡一次，减少一次 417 往返 */
export const AI_MAX_MESSAGE_LEN = 500;

/** 气泡 status 常量（与 ai_message.status 同值） */
const STATUS_GENERATING = 0;
const STATUS_NORMAL = 1;
const STATUS_INTERRUPTED = 2;
const STATUS_ERROR = 3;

export function useAiStream() {
  const { t } = useI18n();

  /** 当前会话的全部气泡（含本地未落库的占位） */
  const messages = ref<AiChatMessage[]>([]);
  /** 当前会话 key；空串=尚未建立会话（首条消息由服务端创建） */
  const conversationKey = ref("");
  /** 会话标题（历史会话回显用） */
  const conversationTitle = ref("");
  /** 是否正在生成回答（输入框禁用、按钮切换为「停止」） */
  const sending = ref(false);
  /** 进度提示行文案（thinking / tool / writing） */
  const statusText = ref("");
  /** 历史消息加载中 */
  const loadingHistory = ref(false);

  /** 当前流句柄（断开订阅时调用 abort，不影响服务端后台任务） */
  let handle: AiStreamHandle | null = null;
  /** 本轮 assistant 气泡在 messages 中的下标，-1 表示没有进行中的回答 */
  let activeIndex = -1;
  /** 流序号：切换会话/断开订阅后，旧流的迟到回调不得写新状态 */
  let streamSeq = 0;

  /** 最后一条 assistant 气泡是否可重试（中断或错误） */
  const canRetry = computed(() => {
    const last = messages.value[messages.value.length - 1];
    return (
      !sending.value &&
      !!last &&
      last.role === "assistant" &&
      (last.status === STATUS_ERROR || last.status === STATUS_INTERRUPTED)
    );
  });

  /**
   * 只断开本次订阅（切换会话 / 关闭页面）：服务端后台任务继续生成并落库，
   * 切回该会话时由 openConversation 自动 attach 续看。不改消息状态。
   */
  function detach() {
    streamSeq += 1;
    handle?.abort();
    handle = null;
    activeIndex = -1;
    sending.value = false;
    statusText.value = "";
  }

  /** 停止本轮生成：先请求服务端真正取消后台任务（status=2 落库），再断开订阅 */
  function stop() {
    const msg = activeIndex >= 0 ? messages.value[activeIndex] : null;
    if (msg?.id) void aiApi.chatStop({ messageId: msg.id }).catch(() => undefined);
    detach();
    if (msg && msg.status === STATUS_GENERATING) msg.status = STATUS_INTERRUPTED;
  }

  /** 清空会话，开始新对话（旧会话若仍在生成，后台继续，可在历史列表中切回续看） */
  function newChat() {
    detach();
    messages.value = [];
    conversationKey.value = "";
    conversationTitle.value = "";
    statusText.value = "";
  }

  /** 把服务端消息转成气泡；system/tool 不展示 */
  function toBubble(item: AiMessageItem): AiChatMessage | null {
    if (item.role !== "user" && item.role !== "assistant") return null;
    return {
      id: item.id,
      role: item.role,
      content: item.content || "",
      reasoning: item.reasoning || "",
      actions: item.actions || [],
      status: (item.status as AiChatMessage["status"]) ?? STATUS_NORMAL,
      createdAt: item.createdAt,
      feedback: item.feedback ?? null
    };
  }

  /** 加载指定会话的历史消息（最近 50 条，按 seq 正序）；末尾仍在生成的回答自动续接 */
  async function openConversation(key: string) {
    if (!key) return;
    detach(); // 先断开旧会话的订阅；旧会话若仍在生成，后台继续
    loadingHistory.value = true;
    try {
      const res = await aiApi.conversationMessages({ conversationKey: key, limit: 50 });
      const data = res?.Data;
      conversationKey.value = data?.conversation?.conversationKey || key;
      conversationTitle.value = data?.conversation?.title || "";
      messages.value = (data?.list || []).map(toBubble).filter((m): m is AiChatMessage => !!m);
      statusText.value = "";
      // 切走期间后台仍在生成：attach 回放已产生的思考/正文并继续实时接收
      const last = messages.value[messages.value.length - 1];
      if (last && last.role === "assistant" && last.status === STATUS_GENERATING && last.id) {
        attach(last.id);
      }
    } catch {
      // 拦截器已提示（404 会话不存在等）
      messages.value = [];
    } finally {
      loadingHistory.value = false;
    }
  }

  /** 错误码 → 用户可读文案 */
  function errorText(code?: string, message?: string): string {
    switch (code) {
      case "AI_CONFIG_MISSING":
        return t("ai.errorConfigMissing");
      case "AI_MODEL_NOT_OPEN":
        return t("ai.errorModelNotOpen");
      case "AI_RATE_LIMIT":
        return t("ai.errorRateLimit");
      case "COLLECTOR_NOT_CONFIGURED":
      case "COLLECTOR_DENIED":
        return t("ai.errorCollector");
      default:
        return message || t("ai.errorGeneric");
    }
  }

  /**
   * 为一轮生成绑定 SSE 回调（/ai/chat 新建与 /ai/chat/attach 续接共用）。
   * seq 保证切走后旧流的迟到回调全部失效，不会误写新会话的状态。
   */
  function bindGenHandlers(idx: number): AiStreamHandlers {
    const seq = ++streamSeq;
    const alive = () => seq === streamSeq;
    return {
      onMeta(meta) {
        if (!alive()) return;
        conversationKey.value = meta.conversationKey;
        const msg = messages.value[idx];
        if (msg && meta.messageId) msg.id = meta.messageId;
      },
      onStatus(status) {
        if (!alive()) return;
        const msg = messages.value[idx];
        // 首个 delta 之后不再覆盖进度行（否则会和正文同时出现，视觉上重复）
        if (msg && msg.content) return;
        statusText.value =
          status.text ||
          (status.stage === "tool"
            ? t("ai.stageTool")
            : status.stage === "writing"
              ? t("ai.stageWriting")
              : t("ai.stageThinking"));
      },
      onSnapshot(snap) {
        // attach 时任务已结束：用数据库快照补全气泡（历史思考与图表也在其中）
        if (!alive()) return;
        const msg = messages.value[idx];
        if (!msg) return;
        msg.content = snap.content || "";
        msg.reasoning = snap.reasoning || "";
        msg.tokensIn = snap.tokensIn;
        msg.tokensOut = snap.tokensOut;
        msg.latencyMs = snap.latencyMs || undefined;
        if (snap.actions?.length) msg.actions = snap.actions;
      },
      onAction(action: AiAction) {
        // 图表指令：按 chartId 幂等去重（回放与实时推送可能重复）
        if (!alive()) return;
        const msg = messages.value[idx];
        if (!msg) return;
        const list = msg.actions ?? (msg.actions = []);
        if (list.some(a => a.chartId === action.chartId)) return;
        list.push(action);
      },
      onDelta(text) {
        if (!alive()) return;
        const msg = messages.value[idx];
        if (!msg) return;
        msg.content += text;
        statusText.value = "";
      },
      onReasoning(text) {
        if (!alive()) return;
        const msg = messages.value[idx];
        if (!msg) return;
        msg.reasoning = (msg.reasoning || "") + text;
      },
      onReset() {
        // 工具轮的旁白不是最终回答：清空已展示正文，等下一轮重新输出
        if (!alive()) return;
        const msg = messages.value[idx];
        if (!msg) return;
        msg.content = "";
      },
      onDone(done) {
        if (!alive()) return;
        const msg = messages.value[idx];
        if (msg) {
          msg.status = STATUS_NORMAL;
          msg.latencyMs = done.latencyMs;
          msg.tokensIn = done.tokensIn;
          msg.tokensOut = done.tokensOut;
        }
        statusText.value = "";
      },
      onAborted() {
        if (!alive()) return;
        const msg = messages.value[idx];
        if (msg) msg.status = STATUS_INTERRUPTED;
        statusText.value = "";
      },
      onError(err) {
        if (!alive()) return;
        const msg = messages.value[idx];
        if (msg) {
          msg.status = STATUS_ERROR;
          msg.errorCode = err.code;
          msg.errorMessage = errorText(err.code, err.message);
          if (!msg.content) msg.content = "";
        }
        statusText.value = "";
      },
      onFinish() {
        if (!alive()) return;
        activeIndex = -1;
        handle = null;
        sending.value = false;
      }
    };
  }

  /** 执行一轮问答：push 占位气泡并消费 SSE 事件 */
  function run(content: string, ctx?: AiChatContext) {
    // 注意：后续必须通过 messages.value[idx] 写入，直接改裸对象不会触发 Vue 响应式
    const idx = messages.value.length;
    messages.value.push({ role: "assistant", content: "", status: STATUS_GENERATING });
    activeIndex = idx;
    sending.value = true;
    statusText.value = t("ai.stageThinking");

    handle = streamAiChat(
      { conversationKey: conversationKey.value || undefined, message: content, context: ctx },
      bindGenHandlers(idx)
    );
  }

  /** 续接一条后台仍在生成的消息（历史会话切回时调用） */
  function attach(messageId: number) {
    const idx = messages.value.findIndex(m => m.id === messageId);
    const msg = idx >= 0 ? messages.value[idx] : null;
    if (!msg || msg.status !== STATUS_GENERATING) return;

    detach(); // 同一时刻只保留一个订阅（detach 不改消息列表，下标仍有效）
    activeIndex = idx;
    sending.value = true;
    statusText.value = t("ai.stageThinking");

    handle = streamAiChatAttach({ messageId }, bindGenHandlers(idx));
  }

  /**
   * 发送一条用户消息。
   * @returns 是否真的发起（空内容/超长/正在生成时返回 false）
   */
  function send(text: string, ctx?: AiChatContext): boolean {
    const content = text.trim();
    if (!content || sending.value) return false;
    if (content.length > AI_MAX_MESSAGE_LEN) {
      ElMessage.warning(t("ai.tooLong", { max: AI_MAX_MESSAGE_LEN }));
      return false;
    }
    messages.value.push({
      role: "user",
      content,
      status: STATUS_NORMAL,
      createdAt: new Date().toLocaleString("zh-CN", { hour12: false })
    });
    run(content, ctx);
    return true;
  }

  /** 重试上一条失败/中断的回答：不带新用户消息，直接重发上一个提问 */
  function retry(ctx?: AiChatContext): boolean {
    if (sending.value) return false;
    const last = messages.value[messages.value.length - 1];
    if (!last || last.role !== "assistant" || (last.status !== STATUS_ERROR && last.status !== STATUS_INTERRUPTED))
      return false;
    let question = "";
    for (let i = messages.value.length - 2; i >= 0; i--) {
      if (messages.value[i].role === "user") {
        question = messages.value[i].content;
        break;
      }
    }
    if (!question) return false;
    messages.value.pop();
    run(question, ctx);
    return true;
  }

  /** 提交「有帮助/没帮助」或「正确/不正确」：两个维度独立覆盖，未提交的维度保持原值 */
  async function submitFeedback(
    msg: AiChatMessage,
    payload: { rating?: 1 | -1; isCorrect?: 1 | -1; reasonCode?: AiFeedbackReason | ""; comment?: string }
  ): Promise<boolean> {
    if (!msg.id) {
      ElMessage.warning(t("ai.errorGeneric"));
      return false;
    }
    try {
      await aiApi.feedbackAdd({
        messageId: msg.id,
        rating: payload.rating,
        isCorrect: payload.isCorrect,
        reasonCode: payload.reasonCode || "",
        comment: payload.comment || ""
      });
      msg.feedback = {
        rating: payload.rating ?? msg.feedback?.rating ?? 0,
        isCorrect: payload.isCorrect ?? msg.feedback?.isCorrect ?? 0,
        reasonCode: payload.reasonCode || msg.feedback?.reasonCode || "",
        comment: payload.comment ?? msg.feedback?.comment ?? ""
      };
      ElMessage.success(t("ai.feedbackThanks"));
      return true;
    } catch {
      return false;
    }
  }

  // 离开页面/关闭抽屉只断开订阅：后台任务继续生成，重新进入历史会话可续看
  onBeforeUnmount(detach);

  return {
    messages,
    conversationKey,
    conversationTitle,
    sending,
    statusText,
    loadingHistory,
    canRetry,
    newChat,
    openConversation,
    send,
    stop,
    detach,
    retry,
    submitFeedback
  };
}
