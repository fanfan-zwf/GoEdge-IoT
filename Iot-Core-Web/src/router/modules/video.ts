import { $t } from "@/plugins/i18n";
import { video } from "@/router/enums";
const Layout = () => import("@/layout/index.vue");

// 视频接入：后续还会有其它视频平台二级菜单，独立成组。
// 菜单对所有登录用户可见，页面内按 ezviz:* 真实权限码控制账号管理等按钮，
// 无 ezviz:account:list 权限时不自动拉取账号列表。
export default {
  path: "/video",
  name: "Video",
  component: Layout,
  redirect: "/video/ezviz",
  meta: {
    icon: "ep/video-camera",
    title: $t("menus.pureVideoAccess"),
    rank: video
  },
  children: [
    {
      path: "/video/ezviz",
      name: "VideoEzviz",
      component: () => import("@/views/video/ezviz/index.vue"),
      meta: {
        title: $t("menus.pureVideoEzviz"),
        icon: "ep/camera",
        // 只有一个子菜单时框架默认把父级扁平化掉，这里强制保留「视频接入 → 萤石云」两级
        showParent: true
      }
    }
  ]
} satisfies RouteConfigsTable;
