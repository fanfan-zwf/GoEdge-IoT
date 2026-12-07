/**
 * webtopo-svg-edit@0.0.10 的类型声明（包内不含 .d.ts，此处按 dist 实测结构补齐）。
 *
 * 结论来源（dist/webtopo-svg-edit.es.js）：
 *   - 导出两个 SFC：WebtopoSvgEdit（编辑）、WebtopoSvgPreview（预览）
 *   - 编辑器 props: customToolBar / dataModel(JSON 字符串)；emits: onReturn / onPreview / onSave
 *   - 编辑器 expose: setGraphNodeJson(done_json)
 *   - 预览 props: dataModel(对象) / canvasDrag；expose: setNodeAttrByID(id, attr, val)
 *   - onSave 载荷 = { layout_center, config, done_json }，done_json 是组件实例数组
 *   - 实例字段：id = 组件 name + 10 位随机串，含 x/y/scale_x/scale_y/rotate/props/...
 *
 * 坐标语义（编辑器与预览两侧渲染公式一致，转换与运行时必须照抄）：
 *   画布外层 g: translate(config.position_center + layout_center) rotate(0) scale(config.scale)
 *   实例外层 g: translate(item.x, item.y)
 *   实例内层 g: translate(ab.x+ab.w/2, ab.y+ab.h/2) rotate(item.rotate) scale(1)
 *               translate(-(ab.x+ab.w/2), -(ab.y+ab.h/2))
 *   use 元素:   xlink:href="#svg-<name>" + translate(...) scale(sx,sy) translate(...)
 *
 * P0 技术验证结论（headless Firefox + WebDriver 实测，非读码推断）：
 *   1. onSave 载荷实测为 {layout_center, config, done_json}，实例的 id/name/x/y/
 *      scale_x/scale_y/rotate/props 全部可取，业务 uid 原样保留 —— 转换器可行。
 *   2. 用上面公式由 done_json 拼出的 <g id=uid> 骨架，与官方 WebtopoSvgPreview 渲染
 *      同一份载荷逐像素一致（dx/dy/dw/dh 均为 0，含 30° 旋转 + 1.5 缩放）。
 *   3. 组件库 svgfile_config_center 是模块私有且 Object.seal，无法注册进左侧面板；
 *      自研组件只能靠把 <symbol id="svg-<name>"> 追加进 #__webtopo__svgedit__icons__dom__
 *      （该容器只在模块初始化时写一次 innerHTML，之后追加安全）供 <use> 引用。
 *   4. 实例必须携带 config（can_zoom / have_anchor / actual_rect）：编辑器画布的 v-for
 *      在类型分支之后无条件读 item.config.actual_rect（dist 55594），缺 config 会抛
 *      TypeError 并中断整块画布渲染，DOM 停在旧内容上，现象酷似"回填没生效"。
 *      补齐 config 后 setGraphNodeJson 在 headless Firefox 下重绘正常（实测 g 0→3、
 *      use[id] 命中业务 id），编辑期回填可以放心用它，dataModel 只用于首次挂载。
 *      预览侧渲染公式不读 config，故该字段缺失只影响编辑器、不影响转换与运行时。
 *   5. 预览组件的 setNodeAttrByID 内部是 eval(`find_item.${key} = val`)，严格 CSP 下
 *      不可用；运行时自己操作 DOM，不挂官方预览。
 *   6. 生产构建实测：编辑器所在的编辑页打成一个分包约 3.17MB(gzip 820KB) JS
 *      + 349KB(gzip 49KB) CSS（element-plus / echarts / ace 全内联），
 *      所以编辑页必须懒加载成独立 chunk。
 */
declare module "webtopo-svg-edit" {
  import type { DefineComponent } from "vue";

  /** 实例载体类型：File=SVG 组件(use 引用)、CustomSvg=动态标签、Vue=foreignObject 内嵌 Vue 组件 */
  export type WebtopoDoneJsonType =
    | "File"
    | "StraightLine"
    | "ConnectionLine"
    | "CustomSvg"
    | "Vue";

  export interface WebtopoPoint {
    x: number;
    y: number;
  }

  /** 组件实际包围盒：拖入时为 0，由 getBBox() 回填 */
  export interface WebtopoBound {
    x: number;
    y: number;
    width: number;
    height: number;
  }

  /** 八个缩放手柄的坐标，编辑器交互态数据，转成规范 SVG 时不需要 */
  export interface WebtopoPointCoordinate {
    tl: WebtopoPoint;
    tc: WebtopoPoint;
    tr: WebtopoPoint;
    l: WebtopoPoint;
    r: WebtopoPoint;
    bl: WebtopoPoint;
    bc: WebtopoPoint;
    br: WebtopoPoint;
  }

  /** 右侧属性面板里的一个可编辑属性，val 会写成 SVG 属性（如 fill / stroke） */
  export interface WebtopoPropItem {
    title: string;
    type: string;
    val: string | number | boolean;
  }

  export interface WebtopoCommonAnimation {
    val: string;
    delay: string;
    speed: string;
    repeat: string;
  }

  /** 画布上的一个组件实例。连线类实例另有 bind_anchors 等字段，故保留索引签名 */
  export interface WebtopoDoneJsonItem {
    id: string;
    type: WebtopoDoneJsonType;
    /** 组件名，同时是注入 DOM 的 <symbol id="svg-${name}"> 的 name 段 */
    name?: string;
    /** 中文显示名，规则面板用它做人类可读标识 */
    title?: string;
    x: number;
    y: number;
    client?: WebtopoPoint;
    scale_x: number;
    scale_y: number;
    /** 角度制 */
    rotate: number;
    actual_bound: WebtopoBound;
    point_coordinate: WebtopoPointCoordinate;
    /** 渲染必需的交互开关：缺 config 会让编辑器画布整块不重绘，见文件头结论 4 */
    config: {
      can_zoom?: boolean;
      have_anchor?: boolean;
      actual_rect?: boolean;
    };
    display?: boolean;
    props?: Record<string, WebtopoPropItem>;
    common_animations?: WebtopoCommonAnimation;
    /** type=CustomSvg 时的动态组件标签名 */
    tag?: string;
    [key: string]: unknown;
  }

  /** 画布外层配置，configStore.svg 原样 */
  export interface WebtopoCanvasConfig {
    background_color: string;
    scale: number;
    position_center: WebtopoPoint;
    svg_position_center: WebtopoPoint;
    grid?: boolean;
    ruler?: boolean;
    /**
     * 本项目追加的设计基准尺寸（规范 §4.1 要求 viewBox 写死它，编辑器自己没有画布尺寸的概念）。
     * 塞在 config 里是因为它能搭编辑器的往返便车：dist 的 useImportDataModel 做的是
     * `configStore.svg = json.config` 整对象赋值，而字段级读写只碰上面那几个已知项，
     * 编辑器自己的保存又是 `config: configStore.svg` —— 不认识这个键，但会原样带回来。
     */
    canvas_size?: { width: number; height: number };
  }

  /** onSave 载荷，也是原样存进 edit.json 的内容 */
  export interface WebtopoDataModel {
    layout_center: WebtopoPoint;
    config: WebtopoCanvasConfig;
    done_json: WebtopoDoneJsonItem[];
  }

  export const WebtopoSvgEdit: DefineComponent<
    {
      /** 覆盖默认工具栏配置 */
      customToolBar?: Record<string, unknown>;
      /**
       * 回填编辑器的画面 JSON 字符串。注意编辑器的 onMounted 判的是 `!= ""`，
       * 空串会显式清空画布，新建画面必须显式传 `data-model=""`。
       */
      dataModel?: string;
    },
    {
      /**
       * 整体替换画布数据（传数组是替换而非追加）。实例子项必须带 config，
       * 否则渲染抛异常、画布停在旧内容上，见文件头结论 4。
       */
      setGraphNodeJson: (doneJson: WebtopoDoneJsonItem[]) => void;
    }
  >;

  export const WebtopoSvgPreview: DefineComponent<
    {
      dataModel?: WebtopoDataModel | null;
      canvasDrag?: boolean;
    },
    {
      setNodeAttrByID: (id: string, attr: string, val: unknown) => void;
    }
  >;
}

declare module "webtopo-svg-edit/dist/style.css";
