/**
 * 日期 2026-12-05
 * 作者：范范zwf
 * 作用：3D 场景装配器（运行页与编辑器共用）。
 *
 * 职责边界：
 *   - 只认 doc_json（设计文档 §5），不关心画面来自草稿还是已发布快照；
 *   - 负责 three.js 渲染器/相机/灯光/模型加载/节点覆盖/拾取，返回一个可销毁的句柄；
 *   - 数据绑定（binding3d）不在这里做，由上层把求值结果通过 setNodeMaterial 等接口写进来。
 *
 * 资源地址：模型 URL 同样走 Core 的文件接口（/config/media/download?Path=），
 * 浏览器原生请求带不了登录头，所以先带 token 拉成 blob 再交给 GLTFLoader；
 * 外链与站内路径原样加载。
 */
import * as THREE from "three";
import { GLTFLoader } from "three/examples/jsm/loaders/GLTFLoader.js";
import type { GLTF } from "three/examples/jsm/loaders/GLTFLoader.js";
import { TrackballControls } from "three/examples/jsm/controls/TrackballControls.js";
import { RoomEnvironment } from "three/examples/jsm/environments/RoomEnvironment.js";
import { loadMediaUrl, mediaKeyOf, parseMediaHref } from "../utils/media-url";
import type { CameraPreset, LightingConfig, Scada3DModel, Scada3DNode, ScadaDoc3DFull, Spin3DConfig } from "./types";
import { DEFAULT_CAMERA } from "./types";

/** 模型文件名：媒体库地址取 Path 参数，其余原样 */
function modelFileName(url: string): string {
  const key = mediaKeyOf(url);
  return key || (url ?? "");
}

/** 只认 .glb：几何、贴图、动画都必须在同一个文件里，外链 gltf 的贴图带不了登录头 */
function isGlbModel(url: string): boolean {
  return /\.glb$/i.test(modelFileName(url).split(/[?#]/)[0].trim());
}

/**
 * 加载 GLB。
 * 媒体库文件先整块拉到内存再 parse：GLB 自包含，blob: 地址下的相对贴图路径
 * 必然拼不出来，直接喂 ArrayBuffer 就不再依赖基路径。
 */
async function loadGltf(loader: GLTFLoader, url: string): Promise<GLTF> {
  const key = mediaKeyOf(url);
  if (!key) return loader.loadAsync(parseMediaHref(url));
  const blobUrl = await loadMediaUrl(key);
  const buffer = await (await fetch(blobUrl)).arrayBuffer();
  return new Promise<GLTF>((resolve, reject) => {
    loader.parse(buffer, "", resolve, reject);
  });
}

/** 数字三元组 → THREE.Vector3，缺字段按 0 处理 */
function toVec3(value: [number, number, number] | undefined, fallback: [number, number, number] = [0, 0, 0]) {
  const v = value ?? fallback;
  return new THREE.Vector3(Number(v[0] ?? 0), Number(v[1] ?? 0), Number(v[2] ?? 0));
}

/** 摆一个 Object3D 的变换（模型级与节点级共用） */
export function applyTransform(
  target: THREE.Object3D,
  transform?: { position?: [number, number, number]; rotation?: [number, number, number]; scale?: [number, number, number] }
): void {
  if (!transform) return;
  if (transform.position) target.position.copy(toVec3(transform.position));
  if (transform.rotation) target.rotation.set(transform.rotation[0] ?? 0, transform.rotation[1] ?? 0, transform.rotation[2] ?? 0);
  if (transform.scale) target.scale.copy(toVec3(transform.scale, [1, 1, 1]));
}

/**
 * 节点材质覆盖：只改配置里写了的字段，其余保留模型自带。
 * clonePerNode 默认 true：glTF 里多个节点常共享同一份材质，直接改会串色。
 * 编辑器会反复调用（每次拖参数），靠 userData 标记保证每个 mesh 只克隆一次。
 */
export function applyNodeMaterial(node: THREE.Object3D, cfg: NonNullable<Scada3DNode["material"]>): void {
  const clone = cfg.clonePerNode !== false;
  node.traverse(child => {
    const mesh = child as THREE.Mesh;
    if (!(mesh as any).isMesh) return;
    const alreadyCloned = child.userData?.scadaMaterialCloned === true;
    const source = mesh.material as THREE.Material | THREE.Material[];
    const list = Array.isArray(source) ? source : [source];
    const next = list.map(mat => {
      const target = clone && !alreadyCloned ? (mat.clone() as THREE.MeshStandardMaterial) : (mat as THREE.MeshStandardMaterial);
      if (cfg.color && target.color) target.color.set(cfg.color);
      if (cfg.emissive && target.emissive) target.emissive.set(cfg.emissive);
      if (cfg.emissiveIntensity != null && "emissiveIntensity" in target) target.emissiveIntensity = cfg.emissiveIntensity;
      if (cfg.opacity != null) target.opacity = cfg.opacity;
      if (cfg.transparent != null) target.transparent = cfg.transparent;
      else if (cfg.opacity != null && cfg.opacity < 1) target.transparent = true;
      if (cfg.metalness != null && "metalness" in target) target.metalness = cfg.metalness;
      if (cfg.roughness != null && "roughness" in target) target.roughness = cfg.roughness;
      if (cfg.wireframe != null && "wireframe" in target) target.wireframe = cfg.wireframe;
      target.needsUpdate = true;
      return target;
    });
    mesh.material = Array.isArray(source) ? next : next[0];
    if (clone && !alreadyCloned) child.userData.scadaMaterialCloned = true;
  });
}

/**
 * 旧版材质兜底：KHR_materials_pbrSpecularGlossiness 在新版 three 已移除支持，
 * 这类 GLB（Sketchfab 老资源常见）会整模变白。用扩展里的 diffuse 因子/贴图把颜色找回来。
 */
function restoreSpecGloss(root: THREE.Object3D, gltf: GLTF): void {
  const parser: any = (gltf as any).parser;
  const jsonMats = parser?.json?.materials;
  const assoc = parser?.associations;
  if (!Array.isArray(jsonMats) || !assoc?.get) return;
  root.traverse(child => {
    const mesh = child as THREE.Mesh;
    if (!(mesh as any).isMesh) return;
    const list = Array.isArray(mesh.material) ? mesh.material : [mesh.material];
    for (const mat of list) {
      const index = assoc.get(mat)?.materials;
      const ext = typeof index === "number" ? jsonMats[index]?.extensions?.KHR_materials_pbrSpecularGlossiness : undefined;
      if (!ext) continue;
      const std = mat as THREE.MeshStandardMaterial;
      const color = ext.diffuseFactor;
      if (Array.isArray(color)) {
        std.color?.setRGB(Number(color[0] ?? 1), Number(color[1] ?? 1), Number(color[2] ?? 1));
        const alpha = Number(color[3] ?? 1);
        if (alpha < 1) {
          std.opacity = alpha;
          std.transparent = true;
        }
      }
      const texIndex = ext.diffuseTexture?.index;
      if (typeof texIndex === "number") {
        void parser
          .getDependency("texture", texIndex)
          .then((tex: THREE.Texture) => {
            tex.colorSpace = THREE.SRGBColorSpace;
            std.map = tex;
            std.needsUpdate = true;
          })
          .catch(() => undefined);
      }
      std.needsUpdate = true;
    }
  });
}

/**
 * 灯光装配：字段级兜底。
 * lighting 存了 `{}`（新建画面就是）也必须给基础照明，否则 PBR 模型全黑，
 * 作者会被误认为「模型颜色没加载」。
 */
function buildLights(scene: THREE.Scene, cfg?: LightingConfig): THREE.Object3D[] {
  const created: THREE.Object3D[] = [];
  const add = (light: THREE.Light) => {
    scene.add(light);
    created.push(light);
  };

  if (cfg?.ambient) {
    add(new THREE.AmbientLight(cfg.ambient.color || "#ffffff", cfg.ambient.intensity ?? 0.6));
  } else {
    add(new THREE.AmbientLight("#ffffff", 0.6));
  }

  if (cfg?.hemisphere) {
    add(new THREE.HemisphereLight(cfg.hemisphere.skyColor || "#ffffff", cfg.hemisphere.groundColor || "#444444", cfg.hemisphere.intensity ?? 0.6));
  }

  if (cfg?.directional?.length) {
    for (const item of cfg.directional) {
      const light = new THREE.DirectionalLight(item.color || "#ffffff", item.intensity ?? 1);
      light.position.copy(toVec3(item.position, [10, 15, 10]));
      if (item.castShadow) {
        light.castShadow = true;
        const size = item.shadowMapSize ?? 2048;
        light.shadow.mapSize.set(size, size);
        const half = item.shadowCameraSize ?? 30;
        light.shadow.camera.left = -half;
        light.shadow.camera.right = half;
        light.shadow.camera.top = half;
        light.shadow.camera.bottom = -half;
      }
      add(light);
    }
  } else {
    const light = new THREE.DirectionalLight("#ffffff", 1.1);
    light.position.set(10, 15, 10);
    add(light);
  }

  for (const item of cfg?.point ?? []) {
    const light = new THREE.PointLight(item.color || "#ffffff", item.intensity ?? 1, item.distance ?? 0);
    light.position.copy(toVec3(item.position, [0, 5, 0]));
    add(light);
  }

  for (const item of cfg?.spot ?? []) {
    const light = new THREE.SpotLight(item.color || "#ffffff", item.intensity ?? 1, 0, item.angle ?? Math.PI / 6, item.penumbra ?? 0.3);
    light.position.copy(toVec3(item.position, [0, 8, 0]));
    light.target.position.copy(toVec3(item.target, [0, 0, 0]));
    scene.add(light.target);
    created.push(light.target);
    add(light);
  }

  return created;
}

/** 拾取结果：命中的节点配置（可能是模型自身没配节点，返回 undefined） */
export interface Scene3DPickResult {
  nodeId: string;
  node?: Scada3DNode;
  modelId?: string;
}

/** 已加载模型里的命名节点（编辑器节点树用） */
export interface Scene3DNodeInfo {
  nodeId: string;
  modelId: string;
  /** THREE.Object3D.type，如 Mesh / Group / Bone */
  type: string;
  childCount: number;
}

export interface Scene3DRuntimeOptions {
  /** 点击节点（未配 onClick 也会回调，交由上层决定动作） */
  onNodeClick?: (hit: Scene3DPickResult) => void;
  /** 悬停节点变化（编辑器用来高亮/改光标；运行页可忽略） */
  onNodeHover?: (nodeId: string) => void;
  /** 加载与配置问题：模型失败、节点在 glTF 里找不到等，不阻断其它模型 */
  onIssue?: (message: string) => void;
  /** 模型加载进度：loaded 为已完成数，total 为清单总数 */
  onProgress?: (loaded: number, total: number) => void;
  /** 当前生效的栅格间距（米）：作者未显式设置时由模型尺寸推算，编辑器据此回显 */
  onGridStep?: (step: number) => void;
  /** 是否显示地面栅格（默认不显示；只有 3D 编辑器传 true，栅格是编辑参考，运行/预览页不画） */
  showGrid?: boolean;
}

/** 3D 场景句柄：页面只拿它做相机切换 / 节点定位 / 销毁 */
export interface Scene3DRuntime {
  /** 切换到指定相机预设（瞬时） */
  applyCamera(cameraId: string): void;
  /** 适配视图：把全部模型框进视野（无模型时回到默认相机） */
  fitView(): void;
  /** 地面栅格：显示开关与格距（米），编辑器工具栏调节 */
  setGrid(visible: boolean, size: number): void;
  /** 画布尺寸（与 2D 画布同义）：按宽高比在宿主内等比适配，多出的区域留白 */
  setViewSize(width: number, height: number): void;
  /** 把镜头对准某个节点（编辑器双击节点树用） */
  focusNode(nodeId: string): void;
  /** 改场景底色（编辑器画面设置用），传 null 为透明 */
  setBackground(color: string | null): void;
  /** 取节点当前世界包围盒（编辑器显示尺寸用） */
  nodeBox(nodeId: string): THREE.Box3 | null;
  /** 取节点世界包围盒中心（编辑器「寻找中心」用）；节点未加载返回 null */
  nodeCenter(nodeId: string): [number, number, number] | null;
  /** 设置/更新自转（null 取消）；模型未加载完也安全，加载后自动生效 */
  setSpin(nodeId: string, spin: Spin3DConfig | null): void;
  /** 绑定用：按字段增量更新自转（未传字段沿用当前状态，默认 30°/s 绕 Y 轴）；节点未加载也先登记 */
  patchSpin(nodeId: string, patch: Spin3DConfig): void;
  /** 显示/隐藏自转轴辅助线（编辑器确认轴与中心用）；null 隐藏 */
  showSpinAxis(nodeId: string | null): void;
  /** 底层对象：编辑器做临时高亮与拖拽时直接用 */
  readonly scene: THREE.Scene;
  readonly camera: THREE.PerspectiveCamera;
  readonly renderer: THREE.WebGLRenderer;
  readonly controls: TrackballControls;
  /** 找到 glTF 节点对应的 Object3D */
  objectOf(nodeId: string): THREE.Object3D | null;
  /** 列出已加载模型里的命名节点（节点树数据源） */
  listNodes(): Scene3DNodeInfo[];
  /** 已加载完成的模型数 */
  readonly loadedModels: number;
  /** 销毁渲染循环、监听与 GPU 资源 */
  dispose(): void;
}

/**
 * 创建 3D 场景并开始渲染。
 * 模型异步加载，函数返回后调用方即可拿到句柄；模型到位时会自动加入场景。
 */
export async function createScene3DRuntime(
  container: HTMLElement,
  doc: ScadaDoc3DFull,
  options: Scene3DRuntimeOptions = {}
): Promise<Scene3DRuntime> {
  const stage = doc.stage ?? {};
  const rendererCfg = stage.renderer ?? {};
  /**
   * 视图宽高比：按画布尺寸（与 2D 画布同义）等比适配宿主，避免任意拉伸变形。
   * 缺省 16:9；宿主比例不同时留白，渲染分辨率仍随宿主缩放。
   */
  let viewAspect =
    Math.max(Number(stage.width) || 1920, 1) / Math.max(Number(stage.height) || 1080, 1);

  // ---- 渲染器 ----
  const renderer = new THREE.WebGLRenderer({
    antialias: rendererCfg.antialias !== false,
    alpha: stage.background?.type === "transparent"
  });
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, rendererCfg.pixelRatioMax ?? 2));
  renderer.setSize(container.clientWidth || 960, container.clientHeight || 540, false);
  renderer.shadowMap.enabled = rendererCfg.shadowEnabled !== false;
  const toneMapping = rendererCfg.toneMapping ?? "ACESFilmicToneMapping";
  const toneMap: Record<string, THREE.ToneMapping> = {
    NoToneMapping: THREE.NoToneMapping,
    ACESFilmicToneMapping: THREE.ACESFilmicToneMapping,
    AgXToneMapping: THREE.AgXToneMapping,
    NeutralToneMapping: THREE.NeutralToneMapping
  };
  renderer.toneMapping = toneMap[toneMapping] ?? THREE.ACESFilmicToneMapping;
  renderer.toneMappingExposure = rendererCfg.toneMappingExposure ?? 1;
  // 显式声明输出色彩空间，保证 GLB 自带的 sRGB 贴图不被洗白或压暗
  renderer.outputColorSpace = THREE.SRGBColorSpace;
  renderer.domElement.style.display = "block";
  // canvas 绝对定位居中：视图按画布比例显示，多余区域透出宿主底色（与 2D 画布留白同义）
  renderer.domElement.style.position = "absolute";
  renderer.domElement.style.left = "50%";
  renderer.domElement.style.top = "50%";
  renderer.domElement.style.transform = "translate(-50%, -50%)";
  if (getComputedStyle(container).position === "static") container.style.position = "relative";
  container.appendChild(renderer.domElement);

  // ---- 场景 / 背景 ----
  const scene = new THREE.Scene();
  const bg = stage.background;
  if (bg?.type === "transparent") {
    scene.background = null;
  } else if (bg?.type === "hdr" && bg.hdrUrl) {
    // HDR 环境贴图依赖额外解码器，先用深色兜底，加载成功再替换
    scene.background = new THREE.Color(bg.color || "#0b1220");
  } else {
    scene.background = new THREE.Color(bg?.color || "#0b1220");
  }

  /**
   * 环境光兜底：PBR 材质（尤其金属度高的设备）没有环境贴图时会发黑，
   * 用 three 自带的 RoomEnvironment 生成一张 PMREM 环境图，GLB 的颜色/贴图才能正常显。
   * 作者配了 lighting.environment 时以 HDR 为准，这里不插手。
   */
  let envTexture: THREE.Texture | null = null;
  if (!doc.lighting?.environment) {
    const pmrem = new THREE.PMREMGenerator(renderer);
    envTexture = pmrem.fromScene(new RoomEnvironment(), 0.04).texture;
    pmrem.dispose();
    scene.environment = envTexture;
    scene.environmentIntensity = 0.8;
  }

  // ---- 相机 / 控制器 ----
  // 自由旋转（arcball）：任意方向可拖、越过正上方/正下方不卡也不跳，适合任意角度看模型。
  // OrbitControls 的极角锁在 [0, PI]，到顶/底就硬停，无法满足“视角任意拖”。
  const camera = new THREE.PerspectiveCamera(45, 1, 0.1, 2000);
  camera.position.set(8, 6, 12);
  const controls = new TrackballControls(camera, renderer.domElement);
  controls.rotateSpeed = 1.5;
  controls.zoomSpeed = 1.2;
  controls.panSpeed = 0.8;
  controls.staticMoving = false;
  controls.dynamicDampingFactor = 0.12;
  // 禁用键盘平移（默认 A/S/D）：它是 window 级监听，会在输入框打字时误移相机
  controls.keys = ["", "", ""];
  controls.target.set(0, 0, 0);

  /** 相机预设表：default 兜底，方便切换不到时回到开局视角 */
  const cameras = new Map<string, CameraPreset>();
  for (const preset of doc.cameras ?? []) {
    if (preset?.cameraId) cameras.set(preset.cameraId, preset);
  }
  if (!cameras.size) cameras.set(DEFAULT_CAMERA.cameraId, DEFAULT_CAMERA);

  /** 把预设应用到当前相机与控制器 */
  function applyCamera(cameraId: string): void {
    const preset = cameras.get(cameraId) ?? cameras.get("default") ?? DEFAULT_CAMERA;
    // 作者主动切了非默认机位（或存过多套预设）：以作者视角为准，不再自动适配
    if (cameraId !== "default") autoFitPending = false;
    camera.position.copy(toVec3(preset.position, DEFAULT_CAMERA.position));
    camera.up.set(0, 1, 0);
    if (preset.up) camera.up.copy(toVec3(preset.up, [0, 1, 0])).normalize();
    controls.target.copy(toVec3(preset.target, [0, 0, 0]));
    // 预设里的 far 可能来自旧版本自动适配：比机位距离还小会把模型整块裁掉（画布上一片空白）
    const viewDistance = camera.position.distanceTo(controls.target);
    camera.fov = preset.fov ?? 45;
    camera.near = preset.near ?? 0.1;
    camera.far = Math.max(preset.far ?? 2000, viewDistance * 2 + 100);
    camera.updateProjectionMatrix();
    const c = preset.controls ?? {};
    // Trackball 用反向的 noXxx 开关；极角/自动旋转无对应概念，历史字段忽略
    controls.noRotate = c.enableRotate === false;
    controls.noPan = c.enablePan === false;
    controls.noZoom = c.enableZoom === false;
    controls.minDistance = c.minDistance ?? 0;
    controls.maxDistance = c.maxDistance ?? Infinity;
    controls.update();
  }

  // ---- 灯光 ----
  const lightObjects = buildLights(scene, doc.lighting);
  void lightObjects;

  // ---- 模型加载 ----
  // 共享管理器：GLB 里若引用了外部文件（非自包含），把失败暴露到问题列表，避免无提示白模
  const manager = new THREE.LoadingManager();
  manager.onError = url => options.onIssue?.(`模型资源加载失败：${url}（GLB 的贴图/几何必须内嵌在文件里）`);
  const loader = new GLTFLoader(manager);
  /** 动画播放器：GLB 自带的动画全部循环播放 */
  const mixers: THREE.AnimationMixer[] = [];
  const clock = new THREE.Clock();
  /** modelId → 模型根（节点查找、包围盒计算都从这里出发） */
  const modelRoots = new Map<string, THREE.Object3D>();
  /** nodeId → 节点配置（点击拾取与编辑器都用） */
  const nodeConfigs = new Map<string, Scada3DNode>();
  for (const cfg of doc.nodes ?? []) {
    if (cfg?.nodeId) nodeConfigs.set(cfg.nodeId, cfg);
  }

  // ---- 自转 ----
  /** 自转状态：速度统一换成弧度/秒；center 为 null 时首次旋转取包围盒中心并缓存 */
  interface SpinState {
    axis: THREE.Vector3;
    speed: number;
    center: THREE.Vector3 | null;
  }
  /** nodeId / modelId → 自转状态（模型未加载完也先登记，加载后自动生效） */
  const spins = new Map<string, SpinState>();

  /** 登记/更新一个自转目标；enabled=false 或空配置直接移除 */
  function registerSpin(id: string, cfg?: Spin3DConfig): void {
    if (!id || !cfg?.enabled) {
      spins.delete(id);
      return;
    }
    const axis = toVec3(cfg.axis, [0, 1, 0]);
    if (!axis.lengthSq()) axis.set(0, 1, 0);
    axis.normalize();
    spins.set(id, {
      axis,
      speed: THREE.MathUtils.degToRad(Number(cfg.speed ?? 0)),
      center: cfg.center ? toVec3(cfg.center) : null
    });
  }

  // 文档里已配置的自转：运行页与编辑器都从 doc 直接生效，无需页面再调用
  for (const model of doc.models ?? []) registerSpin(model.modelId, model.spin);
  for (const node of doc.nodes ?? []) registerSpin(node.nodeId, node.spin);

  /**
   * 绑定驱动的增量更新：只改传入字段，其余沿用当前状态与默认值。
   * 与 setSpin 的区别：setSpin 是编辑器写整份配置，patchSpin 是绑定分别驱动开关/速度，
   * 两者互不覆盖；文档里已配置的自转也能被绑定继续调速度。
   */
  function patchSpin(id: string, patch: Spin3DConfig): void {
    if (!id) return;
    const current = spins.get(id);
    // 未传 enabled 时沿用当前登记状态（只绑速度不应自动开转）
    const enabled = patch.enabled !== undefined ? patch.enabled : !!current;
    if (!enabled) {
      spins.delete(id);
      return;
    }
    const axis = patch.axis
      ? toVec3(patch.axis, [0, 1, 0])
      : current?.axis.clone() ?? new THREE.Vector3(0, 1, 0);
    if (!axis.lengthSq()) axis.set(0, 1, 0);
    axis.normalize();
    const speed =
      patch.speed !== undefined
        ? THREE.MathUtils.degToRad(Number(patch.speed))
        : current?.speed ?? THREE.MathUtils.degToRad(30);
    const center = patch.center ? toVec3(patch.center) : current?.center ?? null;
    spins.set(id, { axis, speed, center });
  }

  /** 每帧推进自转：绕世界中心旋转，位置与姿态一起补偿（支持嵌套节点） */
  const spinQ = new THREE.Quaternion();
  const spinWorldQ = new THREE.Quaternion();
  const spinParentQ = new THREE.Quaternion();
  const spinVec = new THREE.Vector3();
  const spinInv = new THREE.Matrix4();

  function applySpins(dt: number): void {
    for (const [id, spin] of spins) {
      if (!spin.speed) continue;
      const obj = objectOf(id);
      if (!obj) continue;
      if (!spin.center) {
        const box = new THREE.Box3().setFromObject(obj);
        if (box.isEmpty()) continue;
        spin.center = box.getCenter(new THREE.Vector3());
      }
      const step = spin.speed * dt;
      if (!step) continue;
      spinQ.setFromAxisAngle(spin.axis, step);
      // 位置：世界坐标下绕中心旋转，再转回父空间写入局部位置
      obj.getWorldPosition(spinVec);
      spinVec.sub(spin.center).applyQuaternion(spinQ).add(spin.center);
      const parent = obj.parent;
      if (parent) {
        parent.updateWorldMatrix(true, false);
        spinVec.applyMatrix4(spinInv.copy(parent.matrixWorld).invert());
      }
      obj.position.copy(spinVec);
      // 姿态：世界空间左乘增量，再换算回父空间
      obj.getWorldQuaternion(spinWorldQ).premultiply(spinQ);
      if (parent) {
        parent.getWorldQuaternion(spinParentQ).invert();
        obj.quaternion.copy(spinParentQ.multiply(spinWorldQ));
      } else {
        obj.quaternion.copy(spinWorldQ);
      }
    }
  }

  /** 取某个 id 的自转配置（模型根或节点都能查到；未配置返回 undefined） */
  function spinConfigOf(id: string): Spin3DConfig | undefined {
    const model = (doc.models ?? []).find(item => item.modelId === id);
    if (model) return model.spin;
    return nodeConfigs.get(id)?.spin;
  }

  /** 自转轴辅助线：只用于编辑器确认轴与中心，不进画面配置 */
  let spinGuide: THREE.Group | null = null;
  function clearSpinGuide(): void {
    if (!spinGuide) return;
    scene.remove(spinGuide);
    spinGuide.traverse(child => {
      const obj = child as unknown as { geometry?: { dispose?: () => void }; material?: { dispose?: () => void } };
      obj.geometry?.dispose?.();
      obj.material?.dispose?.();
    });
    spinGuide = null;
  }

  /**
   * 显示/隐藏自转轴辅助线：从旋转中心沿轴正方向画箭头、反向画淡线；
   * 轴与中心取当前配置（未配置则默认 Y 轴 + 包围盒中心），置顶显示不被模型遮挡。
   */
  function showSpinAxis(id: string | null): void {
    clearSpinGuide();
    if (!id) return;
    const target = objectOf(id);
    if (!target) return;
    const cfg = spinConfigOf(id);
    const axis = toVec3(cfg?.axis, [0, 1, 0]);
    if (!axis.lengthSq()) axis.set(0, 1, 0);
    axis.normalize();
    const box = new THREE.Box3().setFromObject(target);
    if (box.isEmpty()) return;
    const center = cfg?.center ? toVec3(cfg.center) : box.getCenter(new THREE.Vector3());
    const length = Math.max(box.getSize(new THREE.Vector3()).length() * 0.6, 1);
    const group = new THREE.Group();
    group.name = "scadaSpinAxisGuide";
    group.add(new THREE.ArrowHelper(axis, center, length, 0xffc400, length * 0.16, length * 0.08));
    const backGeo = new THREE.BufferGeometry().setFromPoints([center, center.clone().addScaledVector(axis, -length)]);
    group.add(new THREE.Line(backGeo, new THREE.LineBasicMaterial({ color: 0xffc400, transparent: true, opacity: 0.45 })));
    group.traverse(child => {
      const obj = child as unknown as { renderOrder: number; material?: { depthTest: boolean; transparent: boolean } };
      obj.renderOrder = 999;
      if (obj.material) {
        obj.material.depthTest = false;
        obj.material.transparent = true;
      }
    });
    scene.add(group);
    spinGuide = group;
  }

  // ---- 主栅格 ----
  /** 栅格开关与主格格距（米）：格距就是世界尺寸，不随相机缩放变化 */
  let gridOn = false;
  let gridStep = 1;
  /** 作者未显式设置格距：按模型尺寸自动推算 */
  let gridAuto = true;
  /** 主格（亮，作者设定的格距） */
  let gridHelper: THREE.GridHelper | null = null;
  /** 兜底细格：主格格距大于半个视距时才按 10 的幂补一层，保证任何相机距离都能看到地面线 */
  let fineHelper: THREE.GridHelper | null = null;
  let fineStep = 0;

  /** 建一层网格线：水平固定在原点高度 0，半透明且不写/不测深度，保证不被模型盖住 */
  function makeGridLines(size: number, divisions: number, center: number, line: number, opacity: number, order: number): THREE.GridHelper {
    const helper = new THREE.GridHelper(size, divisions, center, line);
    for (const mat of Array.isArray(helper.material) ? helper.material : [helper.material]) {
      mat.transparent = true;
      mat.opacity = opacity;
      mat.depthWrite = false;
      mat.depthTest = false;
    }
    helper.position.set(0, 0, 0);
    helper.renderOrder = order;
    scene.add(helper);
    return helper;
  }

  /** 单独释放细格（切换量级或关闭栅格时） */
  function clearFine(): void {
    if (!fineHelper) return;
    scene.remove(fineHelper);
    fineHelper.geometry.dispose();
    for (const mat of Array.isArray(fineHelper.material) ? fineHelper.material : [fineHelper.material]) mat.dispose();
    fineHelper = null;
    fineStep = 0;
  }

  /** 释放旧栅格（主格与细格都要释放几何与材质） */
  function clearGrid(): void {
    if (gridHelper) {
      scene.remove(gridHelper);
      gridHelper.geometry.dispose();
      for (const mat of Array.isArray(gridHelper.material) ? gridHelper.material : [gridHelper.material]) mat.dispose();
      gridHelper = null;
    }
    clearFine();
  }

  /**
   * 主栅格：固定在世界原点高度 0 的水平面，主格格距严格等于作者设置值。
   * 不跟随相机/模型：放大就是格子变大变近，缩小就是格子变小变远，尺度直觉稳定。
   */
  function buildGrid(span: number): void {
    clearGrid();
    if (!gridOn) return;
    const divisions = Math.min(Math.max(Math.round(span / gridStep), 8), 600);
    gridHelper = makeGridLines(divisions * gridStep, divisions, 0x94a3b8, 0x64748b, 0.5, -1);
  }

  /**
   * 兜底细格：主格格距超过半个视距时（视野内最多一两条主格线），按 10 的幂自动补一层。
   * 相机贴近模型（autoFit 后）主格线全部跑出视野时由细格接手，不再出现“打开正常、一下就没”。
   * 主格可分辨时细格完全不出现，所以缩放手感不变、作者设置的大小始终生效。
   */
  function updateGridLod(): void {
    if (!gridOn) return;
    const dist = Math.max(camera.position.distanceTo(controls.target), 0.001);
    if (gridStep <= dist * 0.5) {
      if (fineHelper) fineHelper.visible = false;
      return;
    }
    const target = Math.pow(10, Math.floor(Math.log10(dist * 0.5)));
    if (target !== fineStep) {
      clearFine();
      fineStep = target;
      fineHelper = makeGridLines(target * 200, 200, 0x64748b, 0x3b4a5e, 0.25, -2);
    }
    fineHelper.visible = true;
  }

  /** 全部模型的包围盒（空场景返回 null） */
  function sceneBox(): THREE.Box3 | null {
    const box = new THREE.Box3();
    for (const root of modelRoots.values()) {
      const one = new THREE.Box3().setFromObject(root);
      if (!one.isEmpty()) box.union(one);
    }
    return box.isEmpty() ? null : box;
  }

  /** 1/2/5 × 10ⁿ 的「好读」格距 */
  function niceGridStep(target: number): number {
    if (!(target > 0) || !Number.isFinite(target)) return 1;
    const base = Math.pow(10, Math.floor(Math.log10(target)));
    const n = target / base;
    return (n < 1.5 ? 1 : n < 3.5 ? 2 : n < 7.5 ? 5 : 10) * base;
  }

  /** 自动格距：模型水平尺寸的 1/12 取整到好读数（约 12 格铺满模型）；没有模型时 1 米 */
  function autoGridStep(): number {
    const box = sceneBox();
    if (!box) return 1;
    const size = box.getSize(new THREE.Vector3());
    return niceGridStep(Math.max(size.x, size.z, 0.001) / 12);
  }

  /** 栅格范围：至少 20 格；模型很大时扩到能盖住模型（格数上限 600，控制线条数量） */
  function gridSpanForScene(): number {
    const base = gridStep * 20;
    const box = sceneBox();
    if (!box) return base;
    const size = box.getSize(new THREE.Vector3());
    return Math.max(base, Math.max(size.x, size.z) * 1.4);
  }

  /** 设置栅格：size <= 0 表示自动（按模型尺寸推算）；关掉立即移除，打开/改格距按场景重建 */
  function setGrid(visible: boolean, size: number): void {
    const explicit = Number(size);
    gridOn = visible;
    gridAuto = !(explicit > 0);
    gridStep = gridAuto ? autoGridStep() : Math.min(Math.max(explicit, 0.1), 1000);
    if (!visible) {
      clearGrid();
      return;
    }
    buildGrid(gridSpanForScene());
    options.onGridStep?.(gridStep);
  }

  // 栅格默认不画（编辑参考物）；只有编辑器显式传 showGrid=true 才按画面配置显示
  setGrid(
    options.showGrid === true && doc.stage?.grid?.visible !== false,
    Number(doc.stage?.grid?.size ?? 0)
  );

  const models = doc.models ?? [];
  const total = models.length;
  let loaded = 0;
  let disposed = false;
  /** 作者没保存过自定义相机时，模型就绪后自动适配视图（模型单位千差万别，默认机位经常框不到） */
  let autoFitPending = !(doc.cameras ?? []).some(item => item.cameraId && item.cameraId !== "default");

  /** 材质贴图细化：各向异性拉满，斜看贴图不模糊 */
  function tuneTextures(mesh: THREE.Mesh, maxAniso: number): void {
    const list = Array.isArray(mesh.material) ? mesh.material : [mesh.material];
    for (const mat of list) {
      if (!mat) continue;
      for (const name of ["map", "emissiveMap", "normalMap", "roughnessMap", "metalnessMap", "aoMap"]) {
        const tex = (mat as any)[name] as THREE.Texture | undefined;
        if (tex && tex.anisotropy < maxAniso) {
          tex.anisotropy = maxAniso;
          tex.needsUpdate = true;
        }
      }
    }
  }

  /** 把模型节点配置套到模型上：找不到节点只告警，不影响整幅画面 */
  function applyNodes(root: THREE.Object3D, model: Scada3DModel): void {
    for (const cfg of nodeConfigs.values()) {
      if (cfg.modelId && cfg.modelId !== model.modelId) continue;
      const target = root.getObjectByName(cfg.nodeId);
      if (!target) {
        options.onIssue?.(`模型 ${model.modelId} 中找不到节点 ${cfg.nodeId}`);
        continue;
      }
      if (cfg.visible === false) target.visible = false;
      applyTransform(target, cfg.transform);
      if (cfg.material) applyNodeMaterial(target, cfg.material);
      // 射线拾取只挑 pickable !== false 的节点，这里先记到 userData 上供命中判断
      target.userData.scadaNodeId = cfg.nodeId;
    }
  }

  async function loadModel(model: Scada3DModel): Promise<void> {
    try {
      if (!model?.url) throw new Error("没有配置文件地址");
      if (!isGlbModel(model.url)) throw new Error("仅支持 .glb（贴图与动画需内嵌在文件里），请重新导出为 GLB");
      const gltf = await loadGltf(loader, model.url);
      if (disposed) {
        // 页面已销毁：加载结果直接丢弃，避免把资源挂进已释放的场景
        return;
      }
      const root = gltf.scene;
      root.name = model.modelId || root.name;
      applyTransform(root, model.transform);
      // 老格式材质先找回颜色/贴图，再套节点覆盖（覆盖才有意义）
      restoreSpecGloss(root, gltf);
      const maxAniso = renderer.capabilities.getMaxAnisotropy();
      root.traverse(child => {
        const mesh = child as THREE.Mesh;
        if ((mesh as any).isMesh) {
          mesh.castShadow = rendererCfg.shadowEnabled !== false;
          mesh.receiveShadow = rendererCfg.shadowEnabled !== false;
          // 骨骼动画的包围盒是静止姿态算的，不关裁剪会被整块裁掉
          if ((mesh as any).isSkinnedMesh) mesh.frustumCulled = false;
          tuneTextures(mesh, maxAniso);
        }
      });
      // GLB 自带动画：每个 clip 都建 action 并播放，循环模式对齐工业设备待机动作
      if (gltf.animations?.length) {
        const mixer = new THREE.AnimationMixer(root);
        for (const clip of gltf.animations) mixer.clipAction(clip).play();
        mixers.push(mixer);
      }
      applyNodes(root, model);
      scene.add(root);
      modelRoots.set(model.modelId, root);
    } catch (e: any) {
      options.onIssue?.(`模型 ${model?.title || model?.modelId || "?"} 加载失败：${e?.message ?? e}`);
    } finally {
      loaded += 1;
      // 模型全部到位且作者未存过视角：先自动适配，再通知外层（外层 focus 可覆盖）
      if (loaded === total) {
        if (autoFitPending) {
          autoFitPending = false;
          fitView();
        }
        // 栅格：范围依赖模型尺寸；自动格距也按实际模型尺寸重算
        if (gridOn) {
          if (gridAuto) gridStep = autoGridStep();
          buildGrid(gridSpanForScene());
          options.onGridStep?.(gridStep);
        }
      }
      options.onProgress?.(loaded, total);
    }
  }

  // 按 priority 升序加载：主厂房先到位，细节设备后补
  const ordered = [...models].sort((a, b) => (a.priority ?? 0) - (b.priority ?? 0));
  const loading = Promise.all(ordered.map(model => loadModel(model)));

  // ---- 拾取 ----
  const raycaster = new THREE.Raycaster();
  const pointer = new THREE.Vector2();
  let hovered = "";

  /** 屏幕坐标 → 拾取结果（向上找到第一个带 scadaNodeId 的祖先） */
  function pickAt(clientX: number, clientY: number): Scene3DPickResult | null {
    const rect = renderer.domElement.getBoundingClientRect();
    if (!rect.width || !rect.height) return null;
    pointer.x = ((clientX - rect.left) / rect.width) * 2 - 1;
    pointer.y = -((clientY - rect.top) / rect.height) * 2 + 1;
    raycaster.setFromCamera(pointer, camera);
    const roots = [...modelRoots.values()];
    if (!roots.length) return null;
    const hits = raycaster.intersectObjects(roots, true);
    for (const hit of hits) {
      let current: THREE.Object3D | null = hit.object;
      while (current) {
        const nodeId = current.userData?.scadaNodeId as string | undefined;
        if (nodeId) {
          const node = nodeConfigs.get(nodeId);
          let modelId = node?.modelId;
          if (!modelId) modelId = [...modelRoots.entries()].find(([, root]) => root === current) ? current.name : undefined;
          return { nodeId, node, modelId };
        }
        current = current.parent;
      }
    }
    return null;
  }

  function onPointerMove(event: PointerEvent): void {
    const hit = pickAt(event.clientX, event.clientY);
    const nodeId = hit?.nodeId ?? "";
    renderer.domElement.style.cursor = nodeId ? "pointer" : "default";
    if (nodeId !== hovered) {
      hovered = nodeId;
      options.onNodeHover?.(nodeId);
    }
  }

  function onPointerDown(event: PointerEvent): void {
    if (event.button !== 0) return;
    const hit = pickAt(event.clientX, event.clientY);
    if (hit) options.onNodeClick?.(hit);
  }

  renderer.domElement.addEventListener("pointermove", onPointerMove);
  renderer.domElement.addEventListener("pointerdown", onPointerDown);

  // ---- 尺寸自适应：按画布宽高比 contain 到宿主，多出的部分留白 ----
  function resize(): void {
    const cw = container.clientWidth;
    const ch = container.clientHeight;
    if (!cw || !ch) return;
    let width = cw;
    let height = cw / viewAspect;
    if (height > ch) {
      height = ch;
      width = ch * viewAspect;
    }
    camera.aspect = viewAspect;
    camera.updateProjectionMatrix();
    renderer.setSize(Math.max(1, Math.round(width)), Math.max(1, Math.round(height)), true);
    // Trackball 内部缓存了屏幕尺寸与轨迹球半径，尺寸变化必须同步
    controls.handleResize();
  }

  /** 改画布宽高（编辑器画面设置）：只改视图比例，立即重排；渲染分辨率仍随宿主 */
  function setViewSize(width: number, height: number): void {
    const w = Number(width);
    const h = Number(height);
    if (!(w > 0) || !(h > 0)) return;
    viewAspect = w / h;
    resize();
  }
  resize();
  const observer = new ResizeObserver(() => resize());
  observer.observe(container);

  // ---- 渲染循环 ----
  let raf = 0;
  function loop(): void {
    raf = requestAnimationFrame(loop);
    const delta = clock.getDelta();
    for (const mixer of mixers) mixer.update(delta);
    applySpins(delta);
    updateGridLod();
    controls.update();
    renderer.render(scene, camera);
  }
  loop();

  // 开局视角：优先 default 预设，否则清单第一台
  applyCamera("default");

  /**
   * 适配视图：把所有模型的包围盒并集框进视野。
   * 保留当前观察方向，只调整距离与目标点，符合「拉近/拉远看清楚」的直觉。
   */
  function fitView(): void {
    const box = new THREE.Box3();
    for (const root of modelRoots.values()) {
      const one = new THREE.Box3().setFromObject(root);
      if (!one.isEmpty()) box.union(one);
    }
    if (box.isEmpty()) {
      // 空场景：回到默认机位，至少不把相机丢在天上
      applyCamera("default");
      return;
    }
    const center = box.getCenter(new THREE.Vector3());
    const radius = Math.max(box.getSize(new THREE.Vector3()).length() / 2, 0.01);
    const vFov = THREE.MathUtils.degToRad(camera.fov);
    const hFov = 2 * Math.atan(Math.tan(vFov / 2) * Math.max(camera.aspect, 0.1));
    // 宽高两个方向取更小的视场，保证整体都在画面内，再留 15% 边距
    const distance = (radius / Math.sin(Math.min(vFov, hFov) / 2)) * 1.15;
    const dir = camera.position.clone().sub(controls.target);
    if (dir.lengthSq() < 1e-6) dir.set(1, 0.8, 1);
    dir.normalize();
    camera.position.copy(center.clone().addScaledVector(dir, distance));
    controls.target.copy(center);
    // 远近裁剪面跟着场景尺度走，小模型/大厂房都不会被裁掉
    camera.near = Math.max(0.01, distance / 500);
    camera.far = Math.max(2000, distance * 20);
    camera.updateProjectionMatrix();
    controls.update();
  }

  /** 节点查找（含模型根） */
  function objectOf(nodeId: string): THREE.Object3D | null {
    for (const root of modelRoots.values()) {
      if (root.name === nodeId) return root;
      const hit = root.getObjectByName(nodeId);
      if (hit) return hit;
    }
    return null;
  }

  /** 遍历所有模型，收集带名字的 Object3D（模型根自身不算节点） */
  function listNodes(): Scene3DNodeInfo[] {
    const out: Scene3DNodeInfo[] = [];
    for (const [modelId, root] of modelRoots) {
      root.traverse(obj => {
        if (!obj.name) return;
        if (obj === root && obj.name === modelId) return;
        out.push({ nodeId: obj.name, modelId, type: obj.type, childCount: obj.children.length });
      });
    }
    return out;
  }

  return {
    applyCamera,
    fitView,
    setGrid,
    setViewSize,
    focusNode(nodeId: string): void {
      const target = objectOf(nodeId);
      if (!target) return;
      const box = new THREE.Box3().setFromObject(target);
      if (box.isEmpty()) return;
      const center = box.getCenter(new THREE.Vector3());
      const size = box.getSize(new THREE.Vector3()).length();
      const distance = Math.max(size * 1.6, 2);
      const dir = new THREE.Vector3(1, 0.7, 1).normalize();
      camera.position.copy(center.clone().addScaledVector(dir, distance));
      controls.target.copy(center);
      controls.update();
    },
    setBackground(color: string | null): void {
      scene.background = color ? new THREE.Color(color) : null;
    },
    nodeBox(nodeId: string): THREE.Box3 | null {
      const target = objectOf(nodeId);
      if (!target) return null;
      const box = new THREE.Box3().setFromObject(target);
      return box.isEmpty() ? null : box;
    },
    nodeCenter(nodeId: string): [number, number, number] | null {
      const target = objectOf(nodeId);
      if (!target) return null;
      const box = new THREE.Box3().setFromObject(target);
      if (box.isEmpty()) return null;
      const center = box.getCenter(new THREE.Vector3());
      return [center.x, center.y, center.z];
    },
    setSpin(nodeId: string, spin: Spin3DConfig | null): void {
      registerSpin(nodeId, spin ?? undefined);
    },
    patchSpin,
    showSpinAxis,
    scene,
    camera,
    renderer,
    controls,
    objectOf,
    listNodes,
    get loadedModels() {
      return modelRoots.size;
    },
    dispose(): void {
      disposed = true;
      cancelAnimationFrame(raf);
      observer.disconnect();
      renderer.domElement.removeEventListener("pointermove", onPointerMove);
      renderer.domElement.removeEventListener("pointerdown", onPointerDown);
      controls.dispose();
      for (const mixer of mixers) mixer.stopAllAction();
      mixers.length = 0;
      envTexture?.dispose();
      gridOn = false;
      clearGrid();
      clearSpinGuide();
      scene.traverse(obj => {
        const mesh = obj as THREE.Mesh;
        if ((mesh as any).isMesh) {
          mesh.geometry?.dispose();
          const materials = Array.isArray(mesh.material) ? mesh.material : [mesh.material];
          for (const mat of materials) mat?.dispose?.();
        }
      });
      renderer.dispose();
      renderer.domElement.remove();
      void loading.catch(() => undefined);
    }
  };
}
