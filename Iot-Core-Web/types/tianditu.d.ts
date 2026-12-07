/**
 * 日期 2026-12-20
 * 作者：范范zwf
 * 作用：天地图浏览器 JS API（v4.0）的最小类型声明。
 *
 * 只声明本项目真正用到的部分：建图 / 覆盖物 / 控件 / 事件。
 * 官方 API 面很大，且 4.x 与 3.x 的参数形状不同，这里按 4.0 的实际行为写：
 *   - `new T.Map(container)` 后必须先 `centerAndZoom` 才会渲染；
 *   - 覆盖物统一 `addOverLay` / `removeOverLay`（注意是大写 L），没有 `setVisible`；
 *   - `Label` 是单参构造（对象字面量），Panel 类属性全部走 setter；
 *   - `ImageOverlay` 在 4.0 里不存在（`&type=imageoverlay` 返回的仍是核心脚本），
 *     类型声明仅为兼容旧数据/未来版本，运行时用 `typeof T.ImageOverlay` 探测后才会启用。
 *
 * 该文件是全局脚本（无 import/export），`Tianditu` 命名空间与 `Window.T` 全局可见；
 * tsconfig 的 include 已包含 `types/*.d.ts`，业务代码无需 import。
 */
declare namespace Tianditu {
  /** 经纬度。天地图的构造函数顺序固定是 (lng, lat) */
  class LngLat {
    constructor(lng: number, lat: number);
    getLng(): number;
    getLat(): number;
    equals(other: LngLat): boolean;
  }

  /** 屏幕/像素坐标（图标尺寸、锚点、Label 偏移） */
  class Point {
    constructor(x: number, y: number);
    getX(): number;
    getY(): number;
  }

  /**
   * 矩形范围。参数顺序是西南角、东北角。
   * 4.0 的运行时类名是 `T.LngLatBounds`（压缩后的内部别名 `T.Kq`），**没有 `T.Bounds`**。
   */
  class Bounds {
    constructor(southWest: LngLat, northEast: LngLat);
    getSouthWest(): LngLat;
    getNorthEast(): LngLat;
  }

  /** 图标：iconUrl 必填，iconSize/iconAnchor 缺省时由 API 取图片原始尺寸与中心 */
  class Icon {
    constructor(options: { iconUrl: string; iconSize?: Point; iconAnchor?: Point });
    setIconUrl?(url: string): void;
  }

  /** 覆盖物基类：只声明公共的事件与显隐相关方法 */
  interface OverlayBase {
    /** 天地图内部用来判重的标记，运行器靠它避免重复 addOverLay */
    __onMap?: boolean;
    addEventListener?(event: string, handler: (...args: any[]) => void): void;
    removeEventListener?(event: string, handler: (...args: any[]) => void): void;
    getBounds?(): Bounds;
  }

  class Marker implements OverlayBase {
    constructor(lngLat: LngLat, options?: Record<string, any>);
    __onMap?: boolean;
    setLngLat(lngLat: LngLat): void;
    getLngLat(): LngLat;
    setIcon(icon: Icon): void;
    setZIndexOffset(offset: number): void;
    setOpacity(opacity: number): void;
    openInfoWindow(info: any): void;
    closeInfoWindow(): void;
    addEventListener(event: string, handler: (...args: any[]) => void): void;
    removeEventListener(event: string, handler: (...args: any[]) => void): void;
  }

  class Polyline implements OverlayBase {
    constructor(points: LngLat[], options?: Record<string, any>);
    __onMap?: boolean;
    setLngLats(points: LngLat[]): void;
    getLngLats(): LngLat[];
    setColor(color: string): void;
    setWeight(weight: number): void;
    setOpacity(opacity: number): void;
    setLineStyle(style: "solid" | "dashed"): void;
    getBounds(): Bounds;
    addEventListener(event: string, handler: (...args: any[]) => void): void;
    removeEventListener(event: string, handler: (...args: any[]) => void): void;
  }

  class Polygon implements OverlayBase {
    constructor(points: LngLat[], options?: Record<string, any>);
    __onMap?: boolean;
    setLngLats(points: LngLat[]): void;
    getLngLats(): LngLat[];
    setColor(color: string): void;
    setWeight(weight: number): void;
    setOpacity(opacity: number): void;
    setLineStyle(style: "solid" | "dashed"): void;
    setFillColor(color: string): void;
    setFillOpacity(opacity: number): void;
    getBounds(): Bounds;
    addEventListener(event: string, handler: (...args: any[]) => void): void;
    removeEventListener(event: string, handler: (...args: any[]) => void): void;
  }

  class Circle implements OverlayBase {
    constructor(center: LngLat, radius: number, options?: Record<string, any>);
    __onMap?: boolean;
    setCenter(center: LngLat): void;
    getCenter(): LngLat;
    setRadius(radius: number): void;
    getRadius(): number;
    setColor(color: string): void;
    setWeight(weight: number): void;
    setOpacity(opacity: number): void;
    setLineStyle(style: "solid" | "dashed"): void;
    setFillColor(color: string): void;
    setFillOpacity(opacity: number): void;
    getBounds(): Bounds;
    addEventListener(event: string, handler: (...args: any[]) => void): void;
    removeEventListener(event: string, handler: (...args: any[]) => void): void;
  }

  /**
   * 文本标注：4.0 是单参构造（对象字面量），
   * 字号/颜色等没有构造参数，只能走 setter。
   */
  class Label implements OverlayBase {
    constructor(options: { text: string; position: LngLat; offset?: Point });
    __onMap?: boolean;
    setText(text: string): void;
    getText?(): string;
    setPosition(position: LngLat): void;
    setOffset(offset: Point): void;
    setFontSize(size: number): void;
    setFontColor(color: string): void;
    setBackgroundColor(color: string): void;
    setBorderLine(width: number): void;
    setBorderColor(color: string): void;
    setOpacity(opacity: number): void;
    addEventListener(event: string, handler: (...args: any[]) => void): void;
    removeEventListener(event: string, handler: (...args: any[]) => void): void;
  }

  /** 图片覆盖：依赖额外的 imageoverlay 扩展脚本，核心脚本里没有 */
  class ImageOverlay implements OverlayBase {
    constructor(url: string, bounds: Bounds, options?: Record<string, any>);
    __onMap?: boolean;
    setUrl(url: string): void;
    setBounds(bounds: Bounds): void;
    setOpacity(opacity: number): void;
    addEventListener(event: string, handler: (...args: any[]) => void): void;
    removeEventListener(event: string, handler: (...args: any[]) => void): void;
  }

  /** 控件基类：缩放条、比例尺、地图类型切换、缩略图都以 `new T.Control.Xxx()` 的形式挂在它下面 */
  class Control {
    constructor(options?: Record<string, any>);
  }

  namespace Control {
    /** 缩放控件 */
    class Zoom extends Control {}
    /** 比例尺控件 */
    class Scale extends Control {}
    /** 底图类型切换控件 */
    class MapType extends Control {}
    /** 鹰眼 / 缩略图控件 */
    class OverviewMap extends Control {}
  }

  /** 覆盖物事件回调参数（click 等） */
  interface OverlayEvent {
    lnglat?: LngLat;
    target?: any;
  }

  /** 地图点击事件回调参数 */
  interface MapEvent {
    lnglat?: LngLat;
    point?: Point;
    target?: any;
  }

  /** 地图实例 */
  class Map {
    constructor(container: HTMLElement | string, options?: Record<string, any>);
    /** 必须在任何覆盖物操作前调用，否则地图不渲染 */
    centerAndZoom(center: LngLat, zoom: number): void;
    /** 底图类型：必须传 `window.TMAP_xxx`（T.MapType 对象）；传字符串会清掉底图并抛 type 错误 */
    setMapType(mapType: any): void;
    setMinZoom(zoom: number): void;
    setMaxZoom(zoom: number): void;
    /** 4.0 用 T.LngLatBounds / T.Kq；也接受 [[south,west],[north,east]]（数组项纬度在前） */
    setMaxBounds(bounds: any): void;
    panTo(center: LngLat): void;
    setZoom(zoom: number): void;
    getZoom(): number;
    getCenter(): LngLat;
    getBounds(): Bounds;
    getContainer?(): HTMLElement;
    addControl(control: Control): void;
    removeControl(control: Control): void;
    addOverLay(overlay: any): void;
    removeOverLay(overlay: any): void;
    clearOverLays(): void;
    addEventListener(event: string, handler: (...args: any[]) => void): void;
    removeEventListener(event: string, handler: (...args: any[]) => void): void;
    /** 4.0 的销毁入口，解绑 DOM 与内部定时器 */
    destroy?(): void;
  }

  /** 脚本注入后的全局命名空间（window.T） */
  interface Namespace {
    Map: typeof Map;
    LngLat: typeof LngLat;
    Point: typeof Point;
    /** 4.0 的运行时名字是 LngLatBounds / Kq，T.Bounds 不存在 */
    LngLatBounds?: (southWest: LngLat, northEast: LngLat) => Bounds;
    Bounds?: typeof Bounds;
    Icon: typeof Icon;
    Marker: typeof Marker;
    Polyline: typeof Polyline;
    Polygon: typeof Polygon;
    Circle: typeof Circle;
    Label: typeof Label;
    ImageOverlay?: typeof ImageOverlay;
    Control: typeof Control;
    [key: string]: any;
  }
}

/** 天地图脚本加载完成后挂在 window 上；未加载时为 undefined */
interface Window {
  T?: Tianditu.Namespace;
}
