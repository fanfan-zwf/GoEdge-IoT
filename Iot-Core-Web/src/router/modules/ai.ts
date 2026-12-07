import { $t } from "@/plugins/i18n";
import { ai } from "@/router/enums";
const Layout = () => import("@/layout/index.vue");

// AI 智能问答（Iot-AI-Service）。菜单对所有登录用户可见：
// 不设 roles 限制，能否真正使用由页面内 ai:* 权限码决定
// （无 ai:chat 时输入框禁用并提示联系管理员授权）。
export default {
  path: "/ai",
  name: "Ai",
  component: Layout,
  redirect: "/ai/chat",
  meta: {
    icon: "ep/chat-dot-round",
    title: $t("menus.pureAi"),
    rank: ai
  },
  children: [
    {
      path: "/ai/chat",
      name: "AiChat",
      component: () => import("@/views/ai/index.vue"),
      meta: {
        title: $t("menus.pureAiChat"),
        icon: "ep/chat-line-round"
      }
    }
  ]
} satisfies RouteConfigsTable;
