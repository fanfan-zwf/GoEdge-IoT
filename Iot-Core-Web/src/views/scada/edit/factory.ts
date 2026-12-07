/**
 * 图元工厂：把「工具箱点一下」变成画布上一个符合 v2 规范的图元。
 *
 * 三个约定（与 utils/svg-serialize、utils/geometry、后端校验一一对应）：
 *   1) id 一律 `elem_<16位hex>`，只有这个前缀能被绑定；
 *   2) 每个图元都写 `data-title`（编辑器与校验面板用它显示人话），
 *      默认是中文类型名，用户可在属性面板改；
 *   3) 只写 SVG 规范属性名，不写自定义属性——属性名同时是绑定键与运行时
 *      setAttribute 的参数。
 *
 * 默认值取《组态平台设计文档 v2.0》§9.2 的建议值，保证"点一下就有个像样的形状"。
 */
import type { Svg, Element as SvgElement } from "@svgdotjs/svg.js";
import type { ElementType } from "../types/view-config";
import { TITLE_ATTR, createElementId } from "../utils/svg-serialize";

/** 工具箱里能造的八种图元（path/group 只能来自导入的 SVG，不在工具箱里） */
export type ShapeType = "line" | "polyline" | "polygon" | "rect" | "circle" | "ellipse" | "text" | "image";

/** 工具箱里的图元清单（按显示顺序） */
export const SHAPE_TYPES: ShapeType[] = ["rect", "circle", "ellipse", "line", "polyline", "polygon", "text", "image"];

/** 新建图元的默认标题（中文）；页面可用 i18n 覆盖 */
export const SHAPE_TITLES: Record<ShapeType, string> = {
  rect: "矩形",
  circle: "圆",
  ellipse: "椭圆",
  line: "直线",
  polyline: "折线",
  polygon: "多边形",
  text: "文本",
  image: "图片"
};

/** 图片图元的占位图：1×1 透明 PNG，避免 href 为空时浏览器报错 */
export const IMAGE_PLACEHOLDER =
  "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==";

/** 新建图元的描边通用样式（深灰 + 2px） */
const STROKE = { color: "#333333", width: 2 };

/**
 * 在 (x, y) 处造一个图元：所有图元的包围盒左上角对齐落点
 * （圆/椭圆按半径偏移圆心，文本按基线偏移）。返回新元素的 id。
 */
export function createShape(draw: Svg, type: ShapeType, x: number, y: number, title?: string): { el: SvgElement; id: string } {
  const id = createElementId();
  const px = Math.round(x);
  const py = Math.round(y);
  let el: SvgElement;

  switch (type) {
    // 矩形：120×60 白底
    case "rect":
      el = draw.rect(120, 60).move(px, py).fill("#ffffff").stroke(STROKE).radius(0);
      break;
    // 圆：半径 30，圆心按半径偏移，保证包围盒左上角落在落点
    case "circle":
      el = draw.circle(60).center(px + 30, py + 30).fill("#ffffff").stroke(STROKE);
      break;
    // 椭圆：80×50，圆心按半径偏移，保证包围盒左上角落在落点
    case "ellipse":
      el = draw.ellipse(80, 50).center(px + 40, py + 25).fill("#ffffff").stroke(STROKE);
      break;
    // 直线：水平 100px
    case "line":
      el = draw.line(px, py, px + 100, py).stroke(STROKE);
      break;
    // 折线：三个点组成的拱形
    case "polyline":
      el = draw
        .polyline([
          [px, py],
          [px + 60, py + 30],
          [px + 120, py]
        ])
        .fill("none")
        .stroke(STROKE);
      break;
    // 多边形：三角形
    case "polygon":
      el = draw
        .polygon([
          [px, py + 60],
          [px + 60, py],
          [px + 120, py + 60]
        ])
        .fill("#ffffff")
        .stroke(STROKE);
      break;
    // 文本：放在落点稍下方，让 x/y 接近文本左上方
    case "text":
      // 用 plain() 而不是 text()：text() 会把内容包成 <tspan x="...">，而 tspan 的
      // x/y 优先级高于外层 <text>，重进编辑器后拖拽改外层 x 完全无效（左右拖不动）。
      // plain() 只生成纯文本节点；位置直接写 x/y 属性（x 向右增、y 向下增，
      // y 是基线，上抬半行让落点≈文本左上角）。
      el = draw
        .plain("文本")
        .attr({ x: px, y: py + 16 })
        .font({ size: 16, family: "sans-serif" })
        .fill("#333333");
      break;
    // 图片：先用透明占位图，避免空 href 报错（后续在属性面板换图）
    case "image":
    default:
      el = draw.image(IMAGE_PLACEHOLDER).size(120, 120).move(px, py);
      break;
  }

  el.attr({ id, [TITLE_ATTR]: title || SHAPE_TITLES[type] });
  return { el, id };
}

/** 字面量形式的默认尺寸表：属性面板"恢复默认"与文档 §9.2 对齐 */
export const SHAPE_DEFAULTS: Record<ShapeType, Record<string, string>> = {
  rect: { x: "0", y: "0", width: "120", height: "60", fill: "#ffffff", stroke: "#333333", "stroke-width": "2", rx: "0" },
  circle: { cx: "0", cy: "0", r: "30", fill: "#ffffff", stroke: "#333333", "stroke-width": "2" },
  ellipse: { cx: "0", cy: "0", rx: "40", ry: "25", fill: "#ffffff", stroke: "#333333", "stroke-width": "2" },
  line: { x1: "0", y1: "0", x2: "100", y2: "0", stroke: "#333333", "stroke-width": "2" },
  polyline: { points: "0,0 60,30 120,0", fill: "none", stroke: "#333333", "stroke-width": "2" },
  polygon: { points: "0,60 60,0 120,60", fill: "#ffffff", stroke: "#333333", "stroke-width": "2" },
  text: { x: "0", y: "16", "font-size": "16", fill: "#333333" },
  image: { x: "0", y: "0", width: "120", height: "120" }
};

/** 类型判定：工具箱用得到的八种 */
export function isShapeType(type: ElementType | null): type is ShapeType {
  return !!type && (SHAPE_TYPES as string[]).includes(type);
}
