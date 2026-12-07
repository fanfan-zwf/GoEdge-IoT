/**
 * AI 智能问答服务（Iot-AI-Service，默认 8106）前端接口层。
 *
 * 两类请求：
 * 1. 普通接口（会话列表 / 消息 / 删除 / 反馈 / 状态）走全局 axios 实例 http，
 *    baseURL 由 api/config.ts 的拦截器按 `/ai/` 前缀分发到 AI 服务；
 * 2. /ai/chat 是 SSE 流，axios 拿不到增量，必须用裸 fetch + ReadableStream，
 *    因此令牌注入、401 续签重试、事件解析都在本文件内自己完成（不复制 axios 拦截器逻辑）。
 */
import { ACCOUNT_TOKEN_HEADER, http, refreshAccessToken, resolveAiBaseURL } from "@/api/config";
import { getToken } from "@/utils/auth";

// ======== 数据结构（与 internal/handler/ai.md 的契约一一对应） ========

/** 服务就绪状态：前端据此禁用输入框，不包含任何密钥 */
export interface AiStatus {
  arkConfigured: boolean;
  model: string;
  collectorConfigured: boolean;
  breakerOpen: boolean;
  limitPerMinute: number;
}

/** 会话列表行 */
export interface AiConversationItem {
  conversationKey: string;
  title: string;
  msgCount: number;
  lastTag: string;
  updatedAt: string;
  /** 分享 key，空串=未分享 */
  shareKey?: string;
  /** 分享过期时间（yyyy-MM-dd HH:mm:ss），空串=未分享 */
  shareExpireAt?: string;
}

/** 「在新对话中继续」的结果 */
export interface AiConversationForkResult {
  conversationKey: string;
  title: string;
  msgCount: number;
}

/** 生成/覆盖分享链接的结果 */
export interface AiConversationShareResult {
  shareKey: string;
  expireAt: string;
  expireDays: number;
}

/** 匿名分享页的单条消息（无 reasoning / 反馈） */
export interface AiShareViewItem {
  role: "user" | "assistant";
  content: string;
  createdAt: string;
}

export interface AiShareViewResult {
  title: string;
  updatedAt: string;
  list: AiShareViewItem[];
}

export interface AiConversationPage {
  list: AiConversationItem[];
  total: number;
}

/** 不满意原因码（后端白名单，满意时为空串） */
export type AiFeedbackReason = "wrong_value" | "wrong_tag" | "too_long" | "off_topic" | "other";

/** 消息上回显的「我的反馈」 */
export interface AiFeedbackEcho {
  /** 是否有帮助：1=有帮助 -1=没帮助 0=未评 */
  rating: number;
  /** 回复是否正确：1=正确 -1=不正确 0=未评 */
  isCorrect: number;
  reasonCode?: string;
  comment?: string;
}

/** 会话消息行；status：0=生成中 1=正常 2=中断 3=错误 */
export interface AiMessageItem {
  id: number;
  seq: number;
  role: "user" | "assistant" | "system" | "tool";
  content: string;
  /** 深度思考过程：生成结束一次性落库，历史会话直接回显 */
  reasoning?: string;
  /** 动作卡片（图表等），无则为空数组 */
  actions?: AiAction[];
  status: number;
  createdAt: string;
  feedback?: AiFeedbackEcho | null;
}

export interface AiMessagesResult {
  conversation: { conversationKey: string; title: string };
  list: AiMessageItem[];
}

/** 拉起问答时的上下文（组态运行页会带画面名/选中点位） */
export interface AiChatContext {
  selectedTag?: string;
  sceneName?: string;
}

export interface AiFeedbackPayload {
  messageId: number;
  /** 是否有帮助：1=有帮助 -1=没帮助；与 isCorrect 至少传一项 */
  rating?: 1 | -1;
  /** 回复是否正确：1=正确 -1=不正确；不传表示该维度不变 */
  isCorrect?: 1 | -1;
  reasonCode?: AiFeedbackReason | "";
  comment?: string;
  correctedAnswer?: string;
}

// ======== SSE 事件负载 ========

export interface AiMeta {
  conversationKey: string;
  messageId: number;
  model: string;
}

export interface AiStatusEvent {
  stage: "thinking" | "tool" | "writing";
  text: string;
  tool: string;
}

export interface AiDone {
  messageId: number;
  tokensIn: number;
  tokensOut: number;
  latencyMs: number;
}

export interface AiErrorEvent {
  code: string;
  message: string;
}

/** attach 时任务已结束：服务端按数据库快照补发的完整气泡内容 */
export interface AiSnapshot {
  content: string;
  reasoning: string;
  tokensIn: number;
  tokensOut: number;
  latencyMs: number;
  /** 已落库的动作卡片（图表），用于恢复气泡中的图表 */
  actions?: AiAction[];
}

// ======== 图表动作（ECharts 增补包） ========

/** 图表类型：时序数据只支持折线 / 柱状，饼图语义不成立 */
export type AiChartType = "line" | "bar";

/**
 * 图表动作：action 事件的负载，也是 ai_message.actions 的元素。
 * 只有"怎么画"，没有 x/y 点；曲线数据按 traceId 调 /ai/tool/series 二次取。
 */
export interface AiChartAction {
  actionType: "render_chart";
  /** 前端幂等键：同一 chartId 只渲染一次（attach 回放与实时推送可能重复） */
  chartId: string;
  traceId: number;
  chartType: AiChartType;
  title: string;
  seriesName?: string;
  yAxisName?: string;
  /** 阈值参考线（用户提到的限值） */
  threshold?: number;
  /** line 类型是否填充曲线下方区域 */
  showArea?: boolean;
}

/** 动作联合类型：二期扩展 jump_scene / open_video 时在此追加 */
export type AiAction = AiChartAction;

/** /ai/tool/series 的绘图数据（series_json 同构，另加 traceId/tag/overLimit） */
export interface AiChartSeries {
  traceId: number;
  tag: string;
  /** ISO8601 带时区，升序；与 y 等长 */
  x: string[];
  /** 缺数为 null（断点不补 0） */
  y: Array<number | null>;
  unit?: string;
  agg?: string;
  interval?: string;
  range?: { start: string; end: string };
  pointCount?: number;
  downsampled?: boolean;
  threshold?: number;
  /** 连续超限区间（后端按阈值算好，前端直接画 markArea） */
  overLimit?: Array<{ start: string; end: string }>;
}

/** 流式回调集合 */
export interface AiStreamHandlers {
  onMeta?: (meta: AiMeta) => void;
  onStatus?: (status: AiStatusEvent) => void;
  /** 思考过程增量（reasoning_content，仅在服务端开启 thinking 时才有） */
  onReasoning?: (text: string) => void;
  /** 丢弃本轮已展示的中间旁白（工具轮结束，正文将从下一轮重新流式输出） */
  onReset?: () => void;
  onDelta?: (text: string) => void;
  /** 图表等结构化动作（可多次，按 chartId 去重） */
  onAction?: (action: AiAction) => void;
  /** attach 时任务已结束：用数据库快照覆盖气泡（随后仍会收到 done/error/aborted 收尾） */
  onSnapshot?: (snap: AiSnapshot) => void;
  onDone?: (done: AiDone) => void;
  onError?: (err: AiErrorEvent) => void;
  /** 生成被停止（服务端已按 status=2 落库） */
  onAborted?: () => void;
  /** 无论成功、失败还是被中止都会回调一次，供调用方复位「发送中」状态；
   *  仅断开订阅（后台任务继续）时也会回调 */
  onFinish?: () => void;
}

/** 流句柄：abort 只断开本次订阅，后台任务继续执行；真正停止要调 aiApi.chatStop */
export interface AiStreamHandle {
  abort: () => void;
}

// ======== 普通接口 ========

export const aiApi = {
  status: () => http.get("/ai/status") as Promise<{ Data: AiStatus }>,
  conversationQuery: (params: { page?: number; pageSize?: number; keyword?: string }) =>
    http.post("/ai/conversation/query", params) as Promise<{ Data: AiConversationPage }>,
  conversationMessages: (params: { conversationKey: string; limit?: number }) =>
    http.post("/ai/conversation/messages", params) as Promise<{ Data: AiMessagesResult }>,
  conversationDel: (keys: string[]) =>
    http.post("/ai/conversation/del", { keys }) as Promise<{ Data: { deleted: number } }>,
  /** 在新对话中继续：复制本人会话最近 3 轮问答到新会话 */
  conversationFork: (params: { conversationKey: string }) =>
    http.post("/ai/conversation/fork", params) as Promise<{ Data: AiConversationForkResult }>,
  /** 生成/覆盖分享链接（随机 key + 过期时间） */
  conversationShare: (params: { conversationKey: string; expireDays?: number }) =>
    http.post("/ai/conversation/share", params) as Promise<{ Data: AiConversationShareResult }>,
  /** 取消分享（旧链接立即失效） */
  conversationShareCancel: (params: { conversationKey: string }) =>
    http.post("/ai/conversation/share/cancel", params) as Promise<{ Data: unknown }>,
  /** 匿名查看分享（无需登录） */
  shareView: (params: { shareKey: string }) =>
    http.post("/ai/share/view", params) as Promise<{ Data: AiShareViewResult }>,
  feedbackAdd: (data: AiFeedbackPayload) => http.post("/ai/feedback/add", data) as Promise<{ Data: unknown }>,
  /** 真正停止后台生成（服务端取消 Agent 并按 status=2 落库） */
  chatStop: (params: { messageId: number }) => http.post("/ai/chat/stop", params) as Promise<{ Data: unknown }>,
  /** 按 traceId 取某次时序查询的绘图数据（action 事件之后调用） */
  toolSeries: (params: { traceId: number }) =>
    http.post("/ai/tool/series", params) as Promise<{ Data: AiChartSeries }>
};

// ======== SSE 流式问答 ========

/** 把响应体切成 SSE 事件并回调。跨块半截 JSON / \r\n / 结尾残留都在这里处理。 */
async function readSse(body: ReadableStream<Uint8Array>, handlers: AiStreamHandlers): Promise<void> {
  const reader = body.getReader();
  const decoder = new TextDecoder("utf-8");
  let buffer = "";

  const dispatch = (block: string) => {
    let event = "message";
    const dataLines: string[] = [];
    for (const rawLine of block.split("\n")) {
      const line = rawLine.endsWith("\r") ? rawLine.slice(0, -1) : rawLine;
      // 空行是事件分隔符；以 ":" 开头的是注释（心跳），一律忽略
      if (!line || line.startsWith(":")) continue;
      const idx = line.indexOf(":");
      const field = idx === -1 ? line : line.slice(0, idx);
      let value = idx === -1 ? "" : line.slice(idx + 1);
      if (value.startsWith(" ")) value = value.slice(1);
      if (field === "event") event = value;
      else if (field === "data") dataLines.push(value);
    }
    if (!dataLines.length) return;

    let data: any;
    try {
      data = JSON.parse(dataLines.join("\n"));
    } catch {
      // 半截 JSON 已经由 buffer 保证不会切到这里；真解析失败只能是服务端协议异常，跳过该事件
      return;
    }
    switch (event) {
      case "meta":
        handlers.onMeta?.(data as AiMeta);
        break;
      case "status":
        handlers.onStatus?.(data as AiStatusEvent);
        break;
      case "reasoning":
        if (typeof data?.text === "string") handlers.onReasoning?.(data.text);
        break;
      case "reset":
        handlers.onReset?.();
        break;
      case "delta":
        if (typeof data?.text === "string") handlers.onDelta?.(data.text);
        break;
      case "snapshot":
        handlers.onSnapshot?.(data as AiSnapshot);
        break;
      case "action":
        if (data?.actionType) handlers.onAction?.(data as AiAction);
        break;
      case "aborted":
        handlers.onAborted?.();
        break;
      case "done":
        handlers.onDone?.(data as AiDone);
        break;
      case "error":
        handlers.onError?.(data as AiErrorEvent);
        break;
      default:
        // citation 等二期事件，未知事件一律忽略
        break;
    }
  };

  for (;;) {
    const { value, done } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    // \r\n 归一；末尾单独的 \r 会留到下一块再归一
    buffer = buffer.replace(/\r\n/g, "\n");
    let sep = buffer.indexOf("\n\n");
    while (sep !== -1) {
      dispatch(buffer.slice(0, sep));
      buffer = buffer.slice(sep + 2);
      sep = buffer.indexOf("\n\n");
    }
  }
  buffer += decoder.decode();
  if (buffer.trim()) dispatch(buffer);
}

/** 非 2xx 响应体统一是 {Code,Msg,Data}；解析失败时退回 HTTP 状态码文案 */
async function readError(resp: Response): Promise<AiErrorEvent> {
  let msg = `请求失败（HTTP ${resp.status}）`;
  let code = `HTTP_${resp.status}`;
  try {
    const data = await resp.json();
    if (data?.Msg) msg = data.Msg;
    if (data?.Data?.code) code = data.Data.code;
    else if (data?.Code) code = String(data.Code);
  } catch {
    /* 保持默认文案 */
  }
  return { code, message: msg };
}

/**
 * 启动一条 SSE 请求（/ai/chat 与 /ai/chat/attach 共用）。
 *
 * 401 处理：先用当前令牌请求，被判定过期时调 refreshAccessToken() 换新票后**重试一次**；
 * 刷新失败直接按 401 报错（由页面提示重新登录）。
 * 中止：调用返回句柄的 abort() 只断开本次订阅，后台生成任务不受影响；
 * 要真正停止需另行调 aiApi.chatStop。
 */
function startSse(path: string, payload: unknown, handlers: AiStreamHandlers): AiStreamHandle {
  const controller = new AbortController();
  let aborted = false;

  const request = (token?: string) =>
    fetch(`${resolveAiBaseURL()}${path}`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        ...(token ? { [ACCOUNT_TOKEN_HEADER]: token } : {})
      },
      body: JSON.stringify(payload),
      signal: controller.signal
    });

  void (async () => {
    try {
      let resp = await request(getToken()?.accessToken);
      if (resp.status === 401) {
        const fresh = await refreshAccessToken().catch(() => "");
        if (fresh) resp = await request(fresh);
      }
      if (!resp.ok) {
        handlers.onError?.(await readError(resp));
        return;
      }
      if (!resp.body) {
        handlers.onError?.({ code: "CLIENT_ERROR", message: "当前浏览器不支持流式响应" });
        return;
      }
      await readSse(resp.body, handlers);
    } catch (e: any) {
      // abort 会抛 AbortError：主动断开订阅，不算错误（后台任务可能仍在执行）
      if (aborted || e?.name === "AbortError") return;
      handlers.onError?.({ code: "CLIENT_ERROR", message: e?.message || "网络异常，请稍后重试" });
    } finally {
      handlers.onFinish?.();
    }
  })();

  return {
    abort: () => {
      aborted = true;
      controller.abort();
    }
  };
}

/**
 * 发起流式问答。生成在服务端后台执行：即使中途断开订阅，回答也会继续完成并落库。
 */
export function streamAiChat(
  payload: { conversationKey?: string; message: string; context?: AiChatContext },
  handlers: AiStreamHandlers
): AiStreamHandle {
  return startSse("/ai/chat", payload, handlers);
}

/**
 * 续接一条正在后台生成的消息：先回放已产生的思考/正文事件，再继续实时接收；
 * 任务已结束则按数据库快照补发一次完整内容（snapshot）后收尾。
 */
export function streamAiChatAttach(
  payload: { messageId: number },
  handlers: AiStreamHandlers
): AiStreamHandle {
  return startSse("/ai/chat/attach", payload, handlers);
}
