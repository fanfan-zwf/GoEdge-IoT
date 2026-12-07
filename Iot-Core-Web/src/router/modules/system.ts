import { $t } from "@/plugins/i18n";
import { systemConfig } from "@/router/enums";
const Layout = () => import("@/layout/index.vue");

export default {
  path: "/system",
  name: "System",
  component: Layout,
  redirect: "/system/user",
  meta: {
    icon: "ep/setting",
    title: $t("menus.pureSystemManage"),
    rank: systemConfig
  },
  children: [
    {
      path: "/system/user",
      name: "SystemUser",
      component: () => import("@/views/user/index.vue"),
      meta: {
        title: $t("menus.pureUser"),
        icon: "ep/user"
      }
    },
    {
      path: "/system/log",
      name: "SystemLog",
      component: () => import("@/views/log/index.vue"),
      meta: {
        title: $t("menus.pureOperationLog"),
        icon: "ep/document"
      }
    },
    {
      path: "/system/rbac",
      name: "SystemRbac",
      component: () => import("@/views/rbac/index.vue"),
      meta: {
        title: $t("menus.pureRbac"),
        icon: "ep/lock",
        // 权限管理页可见性：登录 roles 含 "super_admin"（Core 后端为 admin 下发的引导全权限角色）才展示；
        // 普通用户不展示此菜单（后端 API 级鉴权仍是唯一权威，会返回 403）。
        // 注：Core 后端已移除超管通配旁路，登录返回真实角色码，"*" 仅作兼容保留。
        roles: ["*", "super_admin"]
      }
    }
  ]
} satisfies RouteConfigsTable;
