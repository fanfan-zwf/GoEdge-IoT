/**
 * 日期 2026-12-05
 * 作者：范范zwf
 * 作用：3D 主文档（doc_json）的类型定义，与后端 scadaDoc3D 校验结构同构。
 *
 * 3D 不是新系统：同一张 scene 表、同一套版本/发布流程，scene_type='3d' 时
 * 正文存 doc_json（fields 见设计文档 §5），2D 的 svg_xml 留空。
 * 这里只声明运行/编辑真正用到的字段，其余原样透传（保存时不能丢）。
 */

/** 三维向量：[x, y, z] */
export type Vec3 = [number, number, number];

/**
 * 自转配置：绕指定中心、指定轴持续旋转（模型根与节点通用）。
 * 编辑器里的「寻找中心」把包围盒中心填进 center，可再手调；
 * center 为空时运行时按对象包围盒中心自动取（取一次后稳定不变）。
 */
export interface Spin3DConfig {
  /** 是否启用 */
  enabled?: boolean;
  /** 旋转轴向量（不必归一化），默认 [0,1,0] 即绕 Y 轴 */
  axis?: Vec3;
  /** 角速度，度/秒；正负决定转向 */
  speed?: number;
  /** 旋转中心（世界坐标）；为空时用对象包围盒中心 */
  center?: Vec3;
}

/** 画布与渲染参数（设计文档 §5.2） */
export interface Stage3D {
  /** 画布像素尺寸，设计基准 1920×1080，运行时等比缩放 */
  width?: number;
  height?: number;
  background?: {
    type?: "color" | "hdr" | "transparent";
    color?: string;
    hdrUrl?: string;
    intensity?: number;
  };
  /** 主栅格：固定在世界原点高度 0 的水平面，编辑器工具栏可开关/改格距 */
  grid?: {
    visible?: boolean;
    /** 格距（米）：不设时按模型尺寸自动（1/2/5 × 10ⁿ，约 12 格铺满模型） */
    size?: number;
  };
  renderer?: {
    antialias?: boolean;
    pixelRatioMax?: number;
    toneMapping?: string;
    toneMappingExposure?: number;
    shadowEnabled?: boolean;
    shadowType?: string;
  };
  units?: { scale?: "meter"; up?: "Y" | "Z" };
  budget?: { maxDrawCalls?: number; maxTriangles?: number; targetFps?: number; minFps?: number };
}

/** 模型清单项（设计文档 §5.3）：url 指向文件服务的 .glb */
export interface Scada3DModel {
  modelId: string;
  url: string;
  title?: string;
  transform?: { position?: Vec3; rotation?: Vec3; scale?: Vec3 };
  compressed?: "none" | "draco" | "meshopt";
  priority?: number;
  pickable?: boolean;
  bbox?: { min: Vec3; max: Vec3 };
  sizeBytes?: number;
  triangles?: number;
  /** 整体自转（绕模型包围盒中心或自定义中心） */
  spin?: Spin3DConfig;
}

/** 节点配置（设计文档 §5.4）：nodeId 与 glTF 里 Object3D.name 完全一致 */
export interface Scada3DNode {
  nodeId: string;
  modelId: string;
  title?: string;
  kind?: "group" | "mesh" | "light" | "camera" | "sprite" | "points" | "line";
  transform?: { position?: Vec3; rotation?: Vec3; scale?: Vec3 };
  visible?: boolean;
  material?: {
    clonePerNode?: boolean;
    color?: string;
    emissive?: string;
    emissiveIntensity?: number;
    opacity?: number;
    transparent?: boolean;
    metalness?: number;
    roughness?: number;
    wireframe?: boolean;
    presetId?: string;
  };
  pickable?: boolean;
  highlight?: { color: string; width: number };
  /** 自转：绕节点自身中心/自定义中心持续旋转（如风机叶轮） */
  spin?: Spin3DConfig;
  /**
   * 点击行为：动作语义与 2D 事件一致（popup 弹窗 / scene3d 切换画面），
   * 另有 3D 专属的 panel2d（侧滑 2D 面板）与 camera（切相机预设）。
   * popup 支持 2D/3D 目标（弹窗宿主按类型分别走 SVG / three.js 运行时）；
   * panel2d 只支持 2D 目标画面（侧滑面板走 SVG 运行时）。
   */
  onClick?: {
    type: "none" | "popup" | "panel2d" | "scene3d" | "url" | "camera";
    sceneCode?: string;
    /** scene3d 且目标是 3D 画面时要聚焦的节点 ID */
    focus?: string;
    cameraId?: string;
    /** url 类型的目标地址：只允许站内路径（以 / 开头且不以 // 开头） */
    url?: string;
  };
  group?: string;
}

/** 相机预设（设计文档 §5.5） */
export interface CameraPreset {
  cameraId: string;
  title?: string;
  type?: "perspective" | "orthographic";
  fov?: number;
  orthoSize?: number;
  position: Vec3;
  target: Vec3;
  up?: Vec3;
  near?: number;
  far?: number;
  controls?: {
    enableRotate?: boolean;
    enablePan?: boolean;
    enableZoom?: boolean;
    enableDamping?: boolean;
    minDistance?: number;
    maxDistance?: number;
    /** 已废弃：运行时固定允许整球观察，历史数据里的值会被忽略 */
    maxPolarAngle?: number;
    autoRotate?: boolean;
    autoRotateSpeed?: number;
  };
  transitionMs?: number;
}

/** 灯光与环境（设计文档 §5.6），所有字段可缺省，运行器有默认灯 */
export interface LightingConfig {
  ambient?: { color: string; intensity: number };
  hemisphere?: { skyColor: string; groundColor: string; intensity: number };
  directional?: Array<{
    color: string;
    intensity: number;
    position: Vec3;
    castShadow?: boolean;
    shadowMapSize?: number;
    shadowCameraSize?: number;
  }>;
  point?: Array<{ color: string; intensity: number; position: Vec3; distance?: number }>;
  spot?: Array<{
    color: string;
    intensity: number;
    position: Vec3;
    target: Vec3;
    angle: number;
    penumbra: number;
  }>;
  environment?: { hdrUrl: string; intensity: number; background: boolean };
}

/** 热点标注（设计文档 §5.7） */
export interface Hotspot {
  hotspotId: string;
  nodeId: string;
  offset?: Vec3;
  style?: "sprite" | "css2d" | "dom";
  iconUrl?: string;
  templateId?: string;
  text?: string;
  sizeAttenuation?: boolean;
  onClick?: Scada3DNode["onClick"];
}

/** 3D 主文档：与后端保存的 doc 字段一一对应，多余字段保存时原样带回 */
export interface ScadaDoc3DFull {
  stage?: Stage3D;
  models?: Scada3DModel[];
  nodes?: Scada3DNode[];
  cameras?: CameraPreset[];
  lighting?: LightingConfig;
  hotspots?: Hotspot[];
  [key: string]: unknown;
}

/** 缺省相机：没配 cameras 时用这个，保证打开就能看到模型 */
export const DEFAULT_CAMERA: CameraPreset = {
  cameraId: "default",
  title: "默认视角",
  type: "perspective",
  fov: 45,
  position: [8, 6, 12],
  target: [0, 0, 0],
  near: 0.1,
  far: 2000,
  controls: { maxPolarAngle: Math.PI, enableDamping: true }
};
