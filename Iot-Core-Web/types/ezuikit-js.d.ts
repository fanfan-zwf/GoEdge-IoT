// ezuikit-js 9.0.26 没有随包提供 TypeScript 类型（package.json 无 types 字段），
// 这里只声明本项目实际用到的部分：构造参数、播放控制、电子放大与事件订阅。
// 依据：node_modules/ezuikit-js/README.md 与 index.mjs 的导出（EZUIKitPlayer）。
declare module "ezuikit-js" {
  /** 错误回调参数：type=handleRunTimeInfoError 且 data.nErrorCode=5 表示加密验证码错误 */
  export interface EZUIKitError {
    type?: string;
    data?: {
      nErrorCode?: number;
      [key: string]: any;
    };
    [key: string]: any;
  }

  export interface EZUIKitPlayerOptions {
    /** 容器 id（不带 #） */
    id: string;
    /** 萤石 accessToken（由后端 /config/ezviz/play 按次下发） */
    accessToken: string;
    /** ezopen://open.ys7.com/{deviceSerial}/{channelNo}.{hd|sd}.live */
    url: string;
    width?: number | string;
    height?: number | string;
    /** 官方皮肤模板，如 pcLive */
    template?: string;
    /** 静态资源目录（本地 ezuikit_static 的 URL） */
    staticPath?: string;
    /** 加密设备验证码 */
    validCode?: string;
    /** 播放器内部错误回调 */
    handleError?: (err: EZUIKitError) => void;
    /** 其余官方参数原样透传 */
    [key: string]: any;
  }

  export interface EZUIKitEventEmitter {
    on(event: string, handler: (...args: any[]) => void): void;
    off(event: string, handler?: (...args: any[]) => void): void;
    emit?(event: string, ...args: any[]): void;
  }

  export class EZUIKitPlayer {
    /** 官方事件名表：firstFrameDisplay / destroy / zoom.* / ptz.* 等 */
    static EVENTS: Record<string, string>;

    constructor(options: EZUIKitPlayerOptions);

    play(): void;
    stop(): void;
    destroy(): void;
    resize(width?: number, height?: number): void;

    /** 开启 / 关闭电子放大（官方 README 已公开） */
    enableZoom(): void;
    closeZoom(): void;
    /** 电子放大加减（README 未写，bundle 中存在，调用前必须判空） */
    zoomAdd?: () => void;
    zoomSub?: () => void;

    eventEmitter?: EZUIKitEventEmitter;
  }

  const _default: typeof EZUIKitPlayer;
  export default _default;
}
