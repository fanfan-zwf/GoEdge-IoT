import { $t } from "@/plugins/i18n";
import { media } from "@/router/enums";
const Layout = () => import("@/layout/index.vue");

// 媒体管理（RustFS 对象存储）。菜单对所有登录用户可见，
// 页面内按 config:media:* 真实权限码控制上传/预览/删除按钮，无浏览权限时不自动取数。
export default {
  path: "/media",
  name: "Media",
  component: Layout,
  redirect: "/media/list",
  meta: {
    icon: "ep/folder",
    title: $t("menus.pureMediaManage"),
    rank: media
  },
  children: [
    {
      path: "/media/list",
      name: "MediaManage",
      component: () => import("@/views/media/index.vue"),
      meta: {
        title: $t("menus.pureMedia"),
        icon: "ep/files"
      }
    }
  ]
} satisfies RouteConfigsTable;
