import type { AiAction, AiFeedbackEcho } from "@/api/ai";

/** 气泡角色：页面只渲染 user / assistant（system/tool 消息不回显） */
export type AiChatRole = "user" | "assistant";

/**
 * 页面内的聊天气泡。
 * status 与服务端 ai_message.status 同口径：0=生成中 1=正常 2=中断 3=错误。
 */
export interface AiChatMessage {
  /** 服务端消息 id；本地新气泡在收到 meta 事件前为空 */
  id?: number;
  role: AiChatRole;
  content: string;
  /** 深度思考过程：流式累积，生成结束后随回答一起落库，历史会话直接回显 */
  reasoning?: string;
  /** 动作卡片（图表）：实时 action 事件累加，历史回显来自 ai_message.actions */
  actions?: AiAction[];
  status: 0 | 1 | 2 | 3;
  createdAt?: string;
  /** 当前用户对该条回答的反馈（历史消息回显） */
  feedback?: AiFeedbackEcho | null;
  latencyMs?: number;
  tokensIn?: number;
  tokensOut?: number;
  /** 流式失败时的错误码与提示文案 */
  errorCode?: string;
  errorMessage?: string;
}

/** 快捷提问 chips：只填充输入框，不自动发送 */
export const QUICK_QUESTIONS = ["chip1", "chip2", "chip3", "chip4"] as const;
