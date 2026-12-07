/**
 * 日期 2026-12-20
 * 作者：范范zwf
 * 作用：前端本地计算覆盖物包围盒（绘制预览、属性面板提示、地图设置里的「框选范围」）。
 *
 * 与后端 mysql/scada_map.go 的 mapOverlayDerive 同一套算法：
 * 点类 min=max=坐标；线面取所有点极值；圆按米换算经纬度差；图片覆盖用 bounds。
 * 前端算它只为了「不等保存就能看到提示」，落库值一律以后端派生为准。
 */
import type { MapBounds, MapLngLat, MapOverlayType } from "../types";
import { geomPoints, normalizeBounds, normalizeLngLat } from "../runtime/overlay";

/** 每度纬度对应的米数（与后端一致的常数） */
const METERS_PER_DEGREE = 111320;

/** 包围盒（west/east/south/north），与 MapBounds 同形 */
export type MapBBox = MapBounds;

/**
 * 计算覆盖物包围盒。
 * 几何非法（或圆半径 ≤0）返回 null，调用方据此给 warning。
 */
export function overlayBBox(type: MapOverlayType, geom: any): MapBBox | null {
  if (!geom) return null;

  if (type === "Circle") {
    const center = normalizeLngLat(geom.center);
    const radius = Number(geom.radius);
    if (!center || !Number.isFinite(radius) || radius <= 0) return null;
    const dLat = radius / METERS_PER_DEGREE;
    // 高纬度地区经度方向的实际距离会变短：cos 取下限避免除 0
    const cos = Math.max(Math.cos((center[1] * Math.PI) / 180), 1e-6);
    const dLng = radius / (METERS_PER_DEGREE * cos);
    return {
      west: center[0] - dLng,
      east: center[0] + dLng,
      south: center[1] - dLat,
      north: center[1] + dLat
    };
  }

  if (type === "ImageOverlay") return normalizeBounds(geom.bounds);

  const points = geomPoints(type, geom);
  if (!points.length) return null;
  return boundsOfPoints(points);
}

/** 点集 → 包围盒 */
export function boundsOfPoints(points: MapLngLat[]): MapBBox | null {
  if (!points.length) return null;
  let west = points[0][0];
  let east = points[0][0];
  let south = points[0][1];
  let north = points[0][1];
  for (const [lng, lat] of points) {
    if (lng < west) west = lng;
    if (lng > east) east = lng;
    if (lat < south) south = lat;
    if (lat > north) north = lat;
  }
  return { west, east, south, north };
}

/** 包围盒中心点（地图设置里取「当前视图中心」用） */
export function bboxCenter(box: MapBBox): MapLngLat {
  return [(box.west + box.east) / 2, (box.south + box.north) / 2];
}

/** 包围盒是否面积为 0（点类与重合顶点）：后端也会为此告警 */
export function bboxIsFlat(box: MapBBox | null): boolean {
  if (!box) return true;
  return box.east - box.west <= 0 || box.north - box.south <= 0;
}

/** 把包围盒扩成 [[w,s],[e,n]]，给天地的 Bounds 构造与属性面板文本用 */
export function bboxArray(box: MapBBox): [[number, number], [number, number]] {
  return [
    [box.west, box.south],
    [box.east, box.north]
  ];
}

/** 经纬度文本：统一 6 位小数，和库里的 DECIMAL(10,6) 对齐 */
export function formatLngLat(point: MapLngLat): string {
  return `${point[0].toFixed(6)}, ${point[1].toFixed(6)}`;
}
