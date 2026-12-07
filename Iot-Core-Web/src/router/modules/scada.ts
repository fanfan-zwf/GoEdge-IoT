import { $t } from "@/plugins/i18n";
import { scada } from "@/router/enums";
const Layout = () => import("@/layout/index.vue");

// 组态管理（SVG + JSON 画面）。菜单只对**画面管理**和**采集器实例**开放：
// 编辑器与运行页都不进菜单，一律从画面管理列表进入（标签由
// views/scada/utils/open-tab.ts 手动推入）。
// 页面内按 scada:* 真实权限码控制新增/保存/发布/回滚/删除按钮。
// 四个页面都是 () => import(...) 懒加载；编辑器只被编辑页引用，
// 因此那 3MB 量级的分包不会漏进其它页面的首屏（P0 生产构建已实测）。
//
// 整个组态平台的路由**只占 /scada 一个顶层前缀**：设计文档里的 /scenes、
// /points、/runtime/:code 之类裸路径一律不收，避免与框架或后续模块抢路径；
// 采集器实例管理也因此挂在 /scada/collector，而不是另建顶层 /collector。
export default {
  path: "/scada",
  name: "Scada",
  component: Layout,
  redirect: "/scada/screen",
  meta: {
    icon: "ep/monitor",
    title: $t("menus.pureScadaManage"),
    rank: scada
  },
  children: [
    {
      path: "/scada/screen",
      name: "ScadaScreen",
      component: () => import("@/views/scada/screen/index.vue"),
      meta: {
        title: $t("menus.pureScadaScreen"),
        icon: "ep/grid"
      }
    },
    {
      // 编辑器：不进菜单（showLink:false），只由画面管理的「编辑/新建」打开。
      // 画面标识走路径参数（纯数字按 id，否则按 sceneCode），标签 path 因此天然唯一，
      // lay-tag 才能按 params 严格匹配出当前高亮的那一个。
      // 参数写成可选是为了兼容旧链接 /scada/edit?id=1（编辑器会回落到 query 取标识）。
      path: "/scada/edit/:target?",
      name: "ScadaEdit",
      component: () => import("@/views/scada/edit/index.vue"),
      meta: {
        title: $t("menus.pureScadaEdit"),
        showLink: false
      }
    },
    {
      // 正式运行页：不进菜单，画面管理列表的「预览」已够用；
      // 需要投屏大屏时直接访问 /scada/view?code=xxx（不带 code 则出下拉）。
      path: "/scada/view",
      name: "ScadaView",
      component: () => import("@/views/scada/view/index.vue"),
      meta: {
        title: $t("menus.pureScadaView"),
        showLink: false
      }
    },
    {
      // 预览专用运行页：与 ScadaView 共用组件，读草稿内容。
      // 单独开一条路由是为了让 code 落在路径参数上：showLink:false + params
      // 严格匹配，多个预览标签只有当前那个高亮，关后台标签也不会误判跳页。
      // 标签由 utils/open-tab.ts 手动 handleTags 推入（推的 meta 不带 showLink）。
      path: "/scada/preview/:code",
      name: "ScadaPreview",
      component: () => import("@/views/scada/view/index.vue"),
      meta: {
        title: $t("menus.pureScadaView"),
        showLink: false
      }
    },
    {
      // 3D 编辑器：与 2D 编辑器同构的标签规则（路径参数 + showLink:false），
      // 由画面管理按 sceneType 自动选择；3D 主文档存 doc_json，svg_xml 留空。
      path: "/scada/edit3d/:target?",
      name: "ScadaEdit3D",
      component: () => import("@/views/scada/edit3d/index.vue"),
      meta: {
        title: $t("menus.pureScadaEdit"),
        showLink: false
      }
    },
    {
      // 3D 正式运行页：直接访问 /scada/view3d?code=xxx（不带 code 则出已发布画面下拉）
      path: "/scada/view3d",
      name: "ScadaView3D",
      component: () => import("@/views/scada/view3d/index.vue"),
      meta: {
        title: $t("menus.pureScadaView"),
        showLink: false
      }
    },
    {
      // 3D 预览页：与 ScadaView3D 共用组件，读草稿；每个画面一个标签
      path: "/scada/preview3d/:code",
      name: "ScadaPreview3D",
      component: () => import("@/views/scada/view3d/index.vue"),
      meta: {
        title: $t("menus.pureScadaView"),
        showLink: false
      }
    },
    {
      path: "/scada/collector",
      name: "ScadaCollector",
      component: () => import("@/views/scada/collector/index.vue"),
      meta: {
        title: $t("menus.pureScadaCollector"),
        icon: "ep/connection"
      }
    },
    {
      // 地图管理（天地图）：唯一的菜单入口，编辑器/预览/运行页都在下面且不进菜单
      path: "/scada/map",
      name: "ScadaMap",
      component: () => import("@/views/scada/map/screen/index.vue"),
      meta: {
        title: $t("menus.pureScadaMap"),
        icon: "ep/location"
      }
    },
    {
      // 天地图编辑器：路径参数同上（纯数字按 id，否则按 mapCode），标签天然唯一
      path: "/scada/map/edit/:target?",
      name: "ScadaMapEdit",
      component: () => import("@/views/scada/map/edit/index.vue"),
      meta: {
        title: $t("menus.pureScadaMapEdit"),
        showLink: false
      }
    },
    {
      // 天地图正式运行页：投屏直接访问 /scada/map/view?code=xxx（不带 code 出已发布下拉）
      path: "/scada/map/view",
      name: "ScadaMapView",
      component: () => import("@/views/scada/map/view/index.vue"),
      meta: {
        title: $t("menus.pureScadaMapView"),
        showLink: false
      }
    },
    {
      // 天地图预览页：与 ScadaMapView 共用组件（preview=true），读草稿；code 落路径保证标签唯一
      path: "/scada/map/preview/:code",
      name: "ScadaMapPreview",
      component: () => import("@/views/scada/map/view/index.vue"),
      meta: {
        title: $t("menus.pureScadaMapView"),
        showLink: false
      }
    }
  ]
} satisfies RouteConfigsTable;
