import { $t } from "@/plugins/i18n";
const Layout = () => import("@/layout/index.vue");

export default [
  {
    path: "/login",
    name: "Login",
    component: () => import("@/views/login/index.vue"),
    meta: {
      title: $t("menus.pureLogin"),
      showLink: false
    }
  },
  {
    path: "/redirect",
    component: Layout,
    meta: {
      title: $t("status.pureLoad"),
      showLink: false
    },
    children: [
      {
        path: "/redirect/:path(.*)",
        name: "Redirect",
        component: () => import("@/layout/redirect.vue")
      }
    ]
  },
  // 历史数据页面（隐藏菜单，通过历史配置页跳转）
  {
    path: "/history-data/:pointId",
    component: Layout,
    meta: {
      title: $t("menus.pureHistoryData"),
      showLink: false
    },
    children: [
      {
        path: "",
        name: "HistoryData",
        component: () => import("@/views/history-data/index.vue"),
        meta: {
          title: $t("menus.pureHistoryData")
          // 不写 showLink：继承父路由的 false，标签激活按 params 严格匹配，
          // 同时打开多个点位的历史数据标签时只有当前 pointId 高亮
        }
      }
    ]
  },
  // 报警数据页面（隐藏菜单，通过报警配置页跳转）
  {
    path: "/alarm-data/:alarmId",
    component: Layout,
    meta: {
      title: $t("menus.pureAlarmData"),
      showLink: false
    },
    children: [
      {
        path: "",
        name: "AlarmData",
        component: () => import("@/views/alarm-data/index.vue"),
        meta: {
          title: $t("menus.pureAlarmData")
          // 同上：不覆盖 showLink，保留父路由的 false
        }
      }
    ]
  }
] satisfies Array<RouteConfigsTable>;
