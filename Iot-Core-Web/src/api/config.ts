import axios from "axios";
import { message } from "@/utils/message";
import { getToken, setToken } from "@/utils/auth";
import { getConfig } from "@/config";
import type { BindingFile, StageConfig } from "@/views/scada/types/view-config";
import type {
  MapCheckResult,
  MapOverlaySavePayload,
  MapPublished,
  MapScene,
  MapSceneSavePayload,
  MapStatus,
  MapToken,
  MapViewportResponse
} from "@/views/scada/map/types";

declare module "axios" {
  interface AxiosRequestConfig {
    /** 渲染类请求（组态图片等）：失败不弹全局提示，由调用方自己降级 */
    silent?: boolean;
  }
}

// 后端服务地址（IP:端口）只在 public/platform-config.json 配置（部署期可改，刷新即生效）：
// BaseServer=资源服务（Core，默认 8104），UserServer=用户服务（默认 8105），
// AiServer=AI 智能问答服务（默认 8106）。
// 因本模块在应用启动前即被引入，platform-config.json 尚未加载，故用函数延迟取值。

/** 归一化地址：去掉协议前缀、首尾空白与末尾斜杠 */
function normalizeServerAddr(value: string): string {
  return (value || "")
    .trim()
    .replace(/^https?:\/\//i, "")
    .replace(/\/+$/, "");
}

// getBaseServer 优先级：platform-config.json > 构建注入 VITE_BASE_SERVER > 同源回退。
// 未显式配置时回退到当前页面 host:port（边缘设备前端与后端通常同源部署），
// 跨域部署时只需在 platform-config.json 写 BaseServer。
export const getBaseServer = (): string =>
  (getConfig()?.BaseServer as string) ||
  (import.meta.env.VITE_BASE_SERVER as string) ||
  (typeof window !== "undefined" ? window.location.host : "");

// 解析最终 HTTP baseURL：与当前页面同源时使用相对路径 /api/v1.0（天然继承页面协议与端口，
// 避免混合内容并彻底摆脱写死地址）；配置了异机地址时才拼成绝对 http://。
export const resolveBaseURL = (): string => {
  const host = getBaseServer();
  if (typeof window !== "undefined" && host === window.location.host) return "/api/v1.0";
  return host ? `http://${host}/api/v1.0` : "/api/v1.0";
};

// ======== 用户服务（Iot-User-Service）地址分发 ========
// 拆分后认证 / 用户 / RBAC / 日志由用户服务（默认端口 8105）提供，媒体 / 组态仍在 Core（8104）。
// 归属用户服务的路径前缀（相对 /api/v1.0 之后的第一段）：
const USER_SERVICE_PREFIXES = ["/auth/", "/config/user/", "/config/rbac/", "/config/log/"];

/** 判断请求是否应发往用户服务 */
export function isUserServiceUrl(url?: string): boolean {
  if (!url) return false;
  const path = url.split("?")[0];
  const abs = path.startsWith("/") ? path : `/${path}`;
  return USER_SERVICE_PREFIXES.some(p => abs.startsWith(p));
}

/** 默认用户服务端口（与 Iot-User-Service configs/config.yaml 的 API.post 一致） */
const DEFAULT_USER_PORT = 8105;

/** 把 host:port 的端口换成用户服务端口；无端口时直接拼 8105 */
function swapPort(host: string, port: number): string {
  const idx = host.lastIndexOf(":");
  // 纯 IPv6（带多个冒号且无端口）不处理，原样返回由部署侧显式配置 UserServer
  if (idx <= 0 || host.indexOf(":") !== idx) return host;
  return `${host.slice(0, idx)}:${port}`;
}

/**
 * 解析用户服务地址（优先级从高到低）：
 * 1. platform-config.json 的 UserServer / 构建期 VITE_USER_SERVER；
 * 2. Core 地址同主机推导 8105；
 * 同源部署时返回空串，由反向代理按前缀分流。
 */
export const getUserBaseServer = (): string => {
  const explicit = normalizeServerAddr(
    (getConfig()?.UserServer as string) || (import.meta.env.VITE_USER_SERVER as string) || ""
  );
  if (explicit) return explicit;
  const core = getBaseServer();
  if (!core || (typeof window !== "undefined" && core === window.location.host)) return "";
  return swapPort(core, DEFAULT_USER_PORT);
};

/** 用户服务最终 baseURL（规则与 resolveBaseURL 一致） */
export const resolveUserBaseURL = (): string => {
  const host = getUserBaseServer();
  if (!host) return "/api/v1.0";
  if (typeof window !== "undefined" && host === window.location.host) return "/api/v1.0";
  return `http://${host}/api/v1.0`;
};

// ======== AI 智能问答服务（Iot-AI-Service）地址分发 ========
// 独立服务（默认端口 8106），承接 /ai/* 全部接口；鉴权仍由用户服务判定，
// 故这里只做「请求发到哪台机器」的地址解析。
const AI_SERVICE_PREFIXES = ["/ai/"];

/** 判断请求是否应发往 AI 服务 */
export function isAiServiceUrl(url?: string): boolean {
  if (!url) return false;
  const path = url.split("?")[0];
  const abs = path.startsWith("/") ? path : `/${path}`;
  return AI_SERVICE_PREFIXES.some(p => abs.startsWith(p));
}

/** 默认 AI 服务端口（与 Iot-AI-Service configs/config.yaml 的 API.post 一致） */
const DEFAULT_AI_PORT = 8106;

/**
 * 解析 AI 服务地址（优先级从高到低）：
 * 1. platform-config.json 的 AiServer / 构建期 VITE_AI_SERVER；
 * 2. Core 地址同主机推导 8106；
 * 同源部署时返回空串，由反向代理按前缀分流。
 */
export const getAiBaseServer = (): string => {
  const explicit = normalizeServerAddr(
    (getConfig()?.AiServer as string) || (import.meta.env.VITE_AI_SERVER as string) || ""
  );
  if (explicit) return explicit;
  const core = getBaseServer();
  if (!core || (typeof window !== "undefined" && core === window.location.host)) return "";
  return swapPort(core, DEFAULT_AI_PORT);
};

/** AI 服务最终 baseURL（规则与 resolveBaseURL 一致） */
export const resolveAiBaseURL = (): string => {
  const host = getAiBaseServer();
  if (!host) return "/api/v1.0";
  if (typeof window !== "undefined" && host === window.location.host) return "/api/v1.0";
  return `http://${host}/api/v1.0`;
};

// 免携带访问令牌的鉴权接口路径（否则 401 时会陷入刷新死循环）
const AUTH_FREE_PATHS = ["/auth/login", "/auth/refresh-token"];

// 访问令牌请求头：与 Core-Service handler/auth.go 的 HeaderAccountToken 保持一致（不使用 Authorization）
export const ACCOUNT_TOKEN_HEADER = "F-User-accountToken";
export const REFRESH_TOKEN_HEADER = "F-User-refreshToken";

// 全局唯一 HTTP 实例：统一 baseURL 动态解析、F-User-accountToken 注入、401 单飞刷新+重放、
// {Code,Msg,Data} 解包、按 code 分类弹消息、blob 下载、刷新失败登出。
// 业务 API 均经本文件封装调用；如需新增接口请直接复用此 http，不要再建第二个实例。
export const http = axios.create({
  timeout: 10000
});

// 根据 Code 范围显示不同类型的消息提示
function showMessage(code: number, msg: string) {
  if (code >= 200 && code < 300) {
    message(msg, { type: "success" });
  } else if (code >= 300 && code < 400) {
    message(msg, { type: "info" });
  } else if (code >= 400 && code < 500) {
    message(msg, { type: "warning" });
  } else {
    message(msg, { type: "error" });
  }
}

// 判断是否为鉴权接口（登录/刷新），这类请求不注入 token、也不触发 401 自动刷新
function isAuthUrl(url?: string): boolean {
  return !!url && AUTH_FREE_PATHS.some(p => url.includes(p));
}

// 请求拦截器 - 除登录/刷新外，统一注入 F-User-accountToken 访问令牌；
// 并按路径前缀分发：认证/用户/RBAC/日志 → 用户服务，/ai/* → AI 服务，其余 → Core。
http.interceptors.request.use(config => {
  // 每次请求时动态解析 baseURL，确保取到 platform-config.json 的最新地址
  config.baseURL = isAiServiceUrl(config.url)
    ? resolveAiBaseURL()
    : isUserServiceUrl(config.url)
      ? resolveUserBaseURL()
      : resolveBaseURL();
  if (!isAuthUrl(config.url)) {
    const token = getToken();
    if (token?.accessToken) {
      config.headers[ACCOUNT_TOKEN_HEADER] = token.accessToken;
    }
  }
  return config;
});

/** 刷新令牌单飞：并发 401 时只发一次刷新请求，其余请求等待同一 Promise。
 * 导出给裸 fetch 的 SSE 流（/ai/chat）复用：那条链路不走 axios 拦截器，401 需自己续签重试。 */
let refreshPromise: Promise<string> | null = null;
export function refreshAccessToken(): Promise<string> {
  if (refreshPromise) return refreshPromise;
  const current = getToken();
  if (!current?.refreshToken) {
    return Promise.reject(new Error("缺少刷新令牌"));
  }
  refreshPromise = http
    .post("/auth/refresh-token", null, {
      headers: { [REFRESH_TOKEN_HEADER]: current.refreshToken }
    })
    .then((res: any) => {
      const d = res?.Data || {};
      const expiresMs = Date.now() + Number(d.expires_in || 900) * 1000;
      // 仅更新令牌本身（username/roles 等保持 localStorage 原值）
      setToken({
        accessToken: d.access_token,
        refreshToken: d.refresh_token,
        expires: new Date(expiresMs)
      });
      // 新票证明会话还在：允许下一次真过期时再提示一遍
      logoutNotified = false;
      return d.access_token as string;
    })
    .finally(() => {
      refreshPromise = null;
    });
  return refreshPromise;
}

// 响应拦截器 - 统一处理后端返回格式 { Code, Msg, Data, Timestamp }
/** 已经提示过「登录已过期」就不再重复弹：组态画面几十张图同时 401 会一起走到这里 */
let logoutNotified = false;

http.interceptors.response.use(
  response => {
    // 二进制下载（导出 Excel 等）：透传完整 response，不走 {Code} 解包
    if (response.config.responseType === "blob") {
      return response;
    }
    const res = response.data;
    const code = res.Code;
    if (code >= 200 && code < 300) {
      return res;
    }
    showMessage(code, res.Msg || "请求失败");
    return Promise.reject(new Error(res.Msg || "请求失败"));
  },
  async error => {
    const status = error.response?.status;
    const original = error.config;
    // 401（access_token 过期/无效）：非鉴权接口且未重放过 → 刷新令牌后重放一次
    if (status === 401 && original && !original._retry && !isAuthUrl(original.url)) {
      original._retry = true;
      try {
        const newToken = await refreshAccessToken();
        original.headers = original.headers || {};
        original.headers[ACCOUNT_TOKEN_HEADER] = newToken;
        return http(original);
      } catch (e: any) {
        // 刷新失败：真正登出（清 token + 跳登录页），而非仅弹提示
        // 若后端已返回具体原因（如“登录 IP 已变化，该账号已全部退出”），下方拦截器已按 Msg 弹过提示，不再重复弹通用文案
        if (!e?.response && !logoutNotified) {
          logoutNotified = true;
          message("登录已过期，请重新登录", { type: "warning" });
        }
        try {
          const { useUserStoreHook } = await import("@/store/modules/user");
          await useUserStoreHook().logOut();
        } catch {
          /* 兼容登出异常，不阻断 */
        }
        return Promise.reject(error);
      }
    }
    if (error.response?.data) {
      let res: any = error.response.data;
      // blob 响应体中的错误（非 2xx）：先解析出 JSON 再取 Msg
      if (res instanceof Blob) {
        try {
          res = JSON.parse(await res.text());
        } catch {
          res = {};
        }
      }
      const code = res.Code || status;
      // 图片等渲染类请求带 silent：一个画面几十张图同时失败，弹窗会刷屏
      if (!original?.silent) showMessage(code, res.Msg || error.message);
    } else if (!original?.silent) {
      message(error.message || "网络请求失败", { type: "error" });
    }
    return Promise.reject(error);
  }
);

// ======== 系统信息 API ========

// formatUptime 将秒数格式化为运行时间字符串（与原后端语义一致）
function formatUptime(seconds: number): string {
  if (!seconds || seconds < 0) return "-";
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const mins = Math.floor((seconds % 3600) / 60);
  if (days > 0) return `${days}天 ${hours}小时 ${mins}分钟`;
  if (hours > 0) return `${hours}小时 ${mins}分钟`;
  return `${mins}分钟`;
}

// pickData 从 Promise.allSettled 结果中安全取出 res.Data（单接口失败不影响整体）
function pickData(settled: PromiseSettledResult<any>): any {
  return settled.status === "fulfilled" ? settled.value?.Data : undefined;
}

// ======== 配置管理 API ========

export const configApi = {
  // 驱动配置
  drive: {
    query: (params: { page: number; pageSize: number }) => http.post("/config/drive/query", params),
    count: (params: { page: number; pageSize: number }) => http.post("/config/drive/count", params),
    add: (data: any[]) => http.post("/config/drive/add", data),
    update: (data: any[]) => http.post("/config/drive/update", data),
    del: (ids: number[]) => http.post("/config/drive/del", { ids }),
    restart: (id: number) => http.post("/config/drive/restart", { id }),
    search: (params: { name?: string; types?: string[]; quantity: number }) => http.post("/config/drive/search", params)
  },
  // 点位配置
  point: {
    query: (params: { driveId?: number[]; page: number; pageSize: number }) => http.post("/config/point/query", params),
    count: (params: { driveId?: number[]; page: number; pageSize: number }) => http.post("/config/point/count", params),
    add: (data: any[]) => http.post("/config/point/add", data),
    update: (data: any[]) => http.post("/config/point/update", data),
    del: (ids: number[]) => http.post("/config/point/del", { ids }),
    search: (params: { tag?: string; driveIds?: number[]; quantity: number }) =>
      http.post("/config/point/search", params),
    // 采集器专属路由，Core 未注册（调了必 404）；实时值请走 utils/collectorPool（WS 首帧即全量快照），
    // 仅按需主动取值时才需要 readValue，且必须直连采集器而不是 Core
    readValue: (pointIds: number[]) => http.post("/point/read/value", pointIds),
    writeValue: (data: { PointId: number; Value: any; Type: string }[]) => http.post("/point/write/value", data)
  },
  // 报警配置
  alarm: {
    query: (params: { pointId?: number[]; page: number; pageSize: number }) => http.post("/config/alarm/query", params),
    count: (params: { pointId?: number[]; page: number; pageSize: number }) => http.post("/config/alarm/count", params),
    add: (data: any[]) => http.post("/config/alarm/add", data),
    update: (data: any[]) => http.post("/config/alarm/update", data),
    del: (ids: number[]) => http.post("/config/alarm/del", { ids }),
    search: (params: { tag?: string; pointIds?: number[]; groups?: number[]; quantity: number }) =>
      http.post("/config/alarm/search", params),
    status: (pointIds: number[]) => http.post("/alarm/status", pointIds)
  },
  // 报警数据
  alarmData: {
    query: (params: { alarmId?: number[]; page: number; pageSize: number }) =>
      http.post("/config/alarm-data/query", params),
    count: (params: { alarmId?: number[]; page: number; pageSize: number }) =>
      http.post("/config/alarm-data/count", params)
  },
  // 历史配置
  history: {
    query: (params: { pointId?: number[]; page: number; pageSize: number }) =>
      http.post("/config/history/query", params),
    count: (params: { pointId?: number[]; page: number; pageSize: number }) =>
      http.post("/config/history/count", params),
    add: (data: any[]) => http.post("/config/history/add", data),
    update: (data: any[]) => http.post("/config/history/update", data),
    del: (ids: number[]) => http.post("/config/history/del", { ids })
  },
  // 历史数据查询（InfluxDB）
  historyData: {
    query: (params: { pointId: number; startTime: string; endTime: string; page: number; pageSize: number }) =>
      http.post("/history/data/query", params)
  },
  // 点位 Tag 路径树（懒加载）
  tagTree: {
    children: (params: { tag_path: string }) => http.post("/tagtree/children", params),
    points: (params: { tag_path: string }) => http.post("/tagtree/points", params),
    rebuild: () => http.post("/tagtree/rebuild", {})
  },
  // 系统配置（config.yaml）
  systemConfig: {
    read: () => http.post("/system/config/read", {}),
    write: (data: any) => http.post("/system/config/write", data),
    reload: () => http.post("/system/config/reload", {})
  },
  // 系统性能信息
  systemInfo: {
    // ---- 单功能原始接口（返回 gopsutil 原始结果，供监控平台/调试直接使用）----
    host: () => http.get("/system/info/host"),
    hostUsers: () => http.get("/system/info/host/users"),
    virtualization: () => http.get("/system/info/host/virtualization"),
    sensors: () => http.get("/system/info/sensors"),
    cpuInfo: () => http.get("/system/info/cpu"),
    cpuCores: (logical = true) => http.get("/system/info/cpu/cores", { params: { logical } }),
    cpuPercent: (percpu = false) => http.get("/system/info/cpu/percent", { params: { percpu } }),
    cpuTimes: (percpu = false) => http.get("/system/info/cpu/times", { params: { percpu } }),
    memory: () => http.get("/system/info/mem"),
    swap: () => http.get("/system/info/mem/swap"),
    swapDevices: () => http.get("/system/info/mem/swapdevices"),
    diskPartitions: (all = false) => http.get("/system/info/disk", { params: { all } }),
    diskUsage: (path = "/") => http.get("/system/info/disk/usage", { params: { path } }),
    diskIO: () => http.get("/system/info/disk/io"),
    loadAvg: () => http.get("/system/info/load"),
    loadMisc: () => http.get("/system/info/load/misc"),
    netIO: (pernic = true) => http.get("/system/info/net", { params: { pernic } }),
    netInterfaces: () => http.get("/system/info/net/interfaces"),
    netProtocols: (protocols?: string[]) =>
      http.get("/system/info/net/protocols", {
        params: protocols ? { protocols: protocols.join(",") } : {}
      }),
    netConnections: (kind = "tcp") => http.get("/system/info/net/connections", { params: { kind } }),
    processes: () => http.get("/system/info/process"),
    pids: () => http.get("/system/info/process/pids"),

    // ---- 聚合接口：并行拉取页面所需模块，组装为旧版视图模型 ----
    // 返回值形如 { Data: { Timestamp, Host, OS, CPU, Memory, Disk } }，
    // 使 system-info / home 页面模板与读取代码无需改动（画面不动，仅重新绑定数据）。
    get: async () => {
      const results = await Promise.allSettled([
        http.get("/system/info/host"),
        http.get("/system/info/cpu"),
        http.get("/system/info/cpu/cores", { params: { logical: true } }),
        http.get("/system/info/cpu/cores", { params: { logical: false } }),
        http.get("/system/info/cpu/percent"),
        http.get("/system/info/mem"),
        http.get("/system/info/mem/swap"),
        http.get("/system/info/disk/usage", { params: { path: "/" } })
      ]);
      const [host, cpuInfo, logical, physical, percent, mem, swap, disk] = results.map(pickData);

      const cpu0 = Array.isArray(cpuInfo) ? cpuInfo[0] || {} : {};
      const cpuPercent = Array.isArray(percent) ? percent[0] : 0;

      return {
        Data: {
          Timestamp: new Date().toLocaleString("zh-CN", { hour12: false }),
          Host: { Hostname: host?.hostname || "-" },
          OS: {
            Name: host?.os || "-",
            Version: host?.platformVersion || "-",
            Platform: host?.platform || "-",
            Arch: host?.kernelArch || "-",
            Uptime: formatUptime(host?.uptime)
          },
          CPU: {
            ModelName: cpu0.modelName || "-",
            Frequency: cpu0.mhz ?? 0,
            Cores: logical ?? 0,
            PhysicalCores: physical ?? 0,
            UsagePercent: cpuPercent ?? 0
          },
          Memory: {
            Total: mem?.total ?? 0,
            Used: mem?.used ?? 0,
            Available: mem?.available ?? 0,
            UsagePercent: mem?.usedPercent ?? 0,
            SwapTotal: swap?.total ?? 0,
            SwapUsed: swap?.used ?? 0,
            SwapUsagePercent: swap?.usedPercent ?? 0
          },
          Disk: {
            Total: disk?.total ?? 0,
            Used: disk?.used ?? 0,
            Free: disk?.free ?? 0,
            UsagePercent: disk?.usedPercent ?? 0
          }
        }
      };
    }
  }
};

// exportConfig 以当前登录凭证（F-User-accountToken）下载配置 Excel。
// 浏览器导航/新标签（window.open）无法携带自定义请求头，会被统一鉴权 401，
// 故改用带鉴权的 axios(blob) 下载，自动复用拦截器的 token 注入与 401 刷新重放。
export async function exportConfig(type: string): Promise<void> {
  try {
    const resp: any = await http.get("/config/export", {
      params: { type },
      responseType: "blob"
    });
    const blob: Blob = resp.data;
    // 兼容：后端异常可能以 200 + JSON 返回，按 MIME 兜底识别并提示
    if (blob.type && blob.type.includes("application/json")) {
      const text = await blob.text();
      let msg = "导出失败";
      try {
        msg = JSON.parse(text).Msg || msg;
      } catch {
        /* 保留默认文案 */
      }
      message(msg, { type: "error" });
      return;
    }
    const url = window.URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    const stamp = new Date().toISOString().slice(0, 19).replace(/[:T]/g, "");
    a.download = `config_export_${type}_${stamp}.xlsx`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    window.URL.revokeObjectURL(url);
  } catch {
    /* 拦截器已提示错误（含 401 自动刷新重放） */
  }
}

// 导入 Excel 配置
export function importConfig(file: File) {
  const formData = new FormData();
  formData.append("file", file);
  return http.post("/config/import", formData, {
    headers: { "Content-Type": "multipart/form-data" }
  });
}

// ======== 鉴权 API ========
// 返回体经响应拦截后为 { Code, Msg, Data }；login/refresh 的 Data =
// { access_token, refresh_token, token_type, expires_in, access_key }
export const authApi = {
  login: (data: { access_key: string; password: string }) => http.post("/auth/login", data),
  refresh: (refreshToken: string) =>
    http.post("/auth/refresh-token", null, {
      headers: { [REFRESH_TOKEN_HEADER]: refreshToken }
    }),
  logout: () => {
    const refreshToken = getToken()?.refreshToken;
    return http.post("/auth/logout", null, {
      headers: refreshToken ? { [REFRESH_TOKEN_HEADER]: refreshToken } : {}
    });
  }
};

// ======== 登录用户（user_account）管理 API ========
// 位于 /config/user/*，由后端鉴权中间件保护；密码仅新增/改密时提交，列表不回传
export const userApi = {
  query: (params: { page: number; pageSize: number }) => http.post("/config/user/query", params),
  count: (params: { page: number; pageSize: number }) => http.post("/config/user/count", params),
  add: (data: {
    access_key: string;
    password: string;
    enable?: number;
    expire_at?: string | null;
    access_token_ttl?: string;
    refresh_token_ttl?: string;
  }) => http.post("/config/user/add", data),
  update: (data: {
    access_key: string;
    password?: string;
    enable?: number;
    expire_at?: string | null;
    access_token_ttl?: string;
    refresh_token_ttl?: string;
  }) => http.post("/config/user/update", data),
  del: (ids: number[]) => http.post("/config/user/del", { ids })
};

// ======== 操作日志（log_operate）查询 API ========
// 位于 /config/log/*（用户服务 8105）；types/operates 传库里的英文标识，空数组表示该维度不限。
// 返回行已带 type_name / operate_name 中文名，前端不再维护映射表。
export interface LogQueryParams {
  types?: string[];
  operates?: string[];
  operators?: string[];
  keyword?: string;
  start?: string;
  end?: string;
  page?: number;
  pageSize?: number;
}

export const logApi = {
  query: (params: LogQueryParams) => http.post("/config/log/query", params),
  count: (params: LogQueryParams) => http.post("/config/log/count", params),
  del: (ids: number[]) => http.post("/config/log/del", { ids })
};

// ======== AK/SK 接口账号（api_key）管理 API ========
// 位于 /config/apikey/*；secret_key 仅新增/重置时一次性返回
export const apiKeyApi = {
  query: (params: { page: number; pageSize: number }) => http.post("/config/apikey/query", params),
  count: (params: { page: number; pageSize: number }) => http.post("/config/apikey/count", params),
  add: (data: {
    access_key: string;
    name?: string;
    enable?: number;
    expire_at?: string | null;
    access_token_ttl?: string;
    refresh_token_ttl?: string;
  }) => http.post("/config/apikey/add", data),
  update: (data: {
    access_key: string;
    name?: string;
    enable?: number;
    expire_at?: string | null;
    access_token_ttl?: string;
    refresh_token_ttl?: string;
  }) => http.post("/config/apikey/update", data),
  resetSecret: (data: { access_key: string }) => http.post("/config/apikey/reset-secret", data),
  del: (ids: number[]) => http.post("/config/apikey/del", { ids })
};

// ======== RBAC 权限管理 API ========
// 位于 /config/rbac/*，由后端鉴权 + 权限中间件保护。角色/主体类型：1=业务 2=API。
// 绑定类接口统一用“集合替换”语义：get 返回 { ids:number[] }，set 提交 { ..., ids:number[] }。
export const rbacApi = {
  role: {
    query: (params: { role_type: number; keyword?: string; page?: number; pageSize?: number }) =>
      http.post("/config/rbac/role/query", params),
    count: (params: { role_type: number; keyword?: string }) => http.post("/config/rbac/role/count", params),
    add: (data: {
      role_type: number;
      role_code: string;
      role_name?: string;
      sort?: number;
      status?: number;
      remark?: string;
    }) => http.post("/config/rbac/role/add", data),
    update: (data: {
      role_type: number;
      id: number;
      role_code: string;
      role_name?: string;
      sort?: number;
      status?: number;
      remark?: string;
    }) => http.post("/config/rbac/role/update", data),
    del: (data: { role_type: number; id: number }) => http.post("/config/rbac/role/del", data)
  },
  perm: {
    query: (params?: { keyword?: string; page?: number; pageSize?: number }) =>
      http.post("/config/rbac/perm/query", params ?? {}),
    count: (params?: { keyword?: string }) => http.post("/config/rbac/perm/count", params ?? {}),
    add: (data: {
      perm_code: string;
      topic_key: string;
      action?: string;
      match_sort?: number;
      effect?: number;
      status?: number;
      remark?: string;
    }) => http.post("/config/rbac/perm/add", data),
    update: (data: {
      id: number;
      perm_code: string;
      topic_key: string;
      action?: string;
      match_sort?: number;
      effect?: number;
      status?: number;
      remark?: string;
    }) => http.post("/config/rbac/perm/update", data),
    del: (data: { id: number }) => http.post("/config/rbac/perm/del", data)
  },
  rolePerms: {
    get: (data: { role_type: number; role_id: number }) => http.post("/config/rbac/role/perms", data),
    set: (data: { role_type: number; role_id: number; ids: number[] }) => http.post("/config/rbac/role/perms/set", data)
  },
  subjectRoles: {
    get: (data: { subject_type: number; subject_id: number }) => http.post("/config/rbac/subject/roles", data),
    set: (data: { subject_type: number; subject_id: number; ids: number[] }) =>
      http.post("/config/rbac/subject/roles/set", data)
  },
  subjectPerms: {
    get: (data: { subject_type: number; subject_id: number }) => http.post("/config/rbac/subject/perms", data),
    set: (data: { subject_type: number; subject_id: number; ids: number[] }) =>
      http.post("/config/rbac/subject/perms/set", data)
  }
};

// ======== 媒体管理 API（RustFS 对象存储） ========
// 后端只负责“签发地址 + 列桶 + 删除”，文件字节由浏览器直连存储，元数据不落库。
// 因此 uploadTicket 成功不等于上传完成，上传后要重新 query 才能看到文件。

// MediaObject 一个对象（或一个目录前缀，isDir=true）
export interface MediaObject {
  key: string; // 完整对象 key，删除/取链均用它
  name: string; // 末段名称
  prefix: string; // 所在目录（含根前缀）
  relPath: string; // 去掉根前缀后的展示路径
  size: number;
  contentType: string;
  etag?: string;
  lastModified: string;
  isDir: boolean;
}

export interface MediaPage {
  objects: MediaObject[];
  total: number;
  hasMore: boolean;
  truncated: boolean; // total 触到后端扫描上限，不是桶内真实总量
  rootPrefix: string;
  maxUploadSize: number;
}

export interface MediaPresign {
  url: string;
  method: string;
  key: string;
  contentType?: string;
  expires: string;
}

export const mediaApi = {
  query: (params: {
    prefix?: string;
    recursive?: boolean;
    page?: number;
    pageSize?: number;
    // 排序在后端做（分页也在后端）：只传字段与方向，空 sortBy 表示按存储自然顺序（key 升序）
    sortBy?: string;
    sortOrder?: "asc" | "desc" | "";
  }) => http.post("/config/media/query", params),
  uploadTicket: (data: { fileName: string; dir?: string; contentType?: string; size?: number }) =>
    http.post("/config/media/add", data),
  // mkdir 复用 add 主题（同一份写入授权）：后端见 isDir=true 不签发直传地址，
  // 直接落一个 key 以 / 结尾的 0 字节占位对象来表达空目录，S3 没有真目录。
  mkdir: (data: { dir?: string; name: string }) =>
    http.post("/config/media/add", { dir: data.dir || "", fileName: data.name, isDir: true }),
  // confirm 上传完成回写索引（大小/ETag）；sync 全量扫描存储对齐索引。
  // 两者都复用 add 主题（属写入类动作），不新增权限条目。
  confirm: (key: string) => http.post("/config/media/add", { action: "confirm", key }),
  sync: () => http.post("/config/media/add", { action: "sync" }),
  // download 走带令牌的 GET（只有一个 Path 参数，传对象路径）：后端校验登录 + config:media:url
  // 权限 + 文件存在性后 302 到存储，XHR 自动跟随后拿 Blob 落盘。
  // 浏览器顶层导航带不了 F-User-accountToken，不能用 window.open。
  // silent 给组态图片用：几百张图并发失败时不能每张都弹一个提示框。
  // timeout: 0 —— 禁用全局 10s 超时：GLB 几十上百 MB、Core 还要从存储代转字节，
  // 10s 内根本传不完，会被 axios 中途掐断（服务端日志表现为代理下载 broken pipe）。
  download: (key: string, silent = false) =>
    http
      .get("/config/media/download", { params: { Path: key }, responseType: "blob", silent, timeout: 0 })
      .then((res: any) => res.data as Blob),
  del: (keys: string[]) => http.post("/config/media/del", { keys })
};

// presignPutUpload 把文件 PUT 到预签名地址。
// 关键：绝不能复用 http 实例——那会带上 F-User-accountToken，跨域预检直接失败，
// 而预签名 URL 本身就是凭证，再带令牌属于多余且会被 RustFS 当成未签名头。
// 用原生 XHR 而非 fetch，是为了拿到上传进度（fetch 无上传进度事件）。
export function presignPutUpload(opts: {
  url: string;
  file: File;
  contentType?: string;
  onProgress?: (percent: number) => void;
}): { promise: Promise<void>; abort: () => void } {
  const xhr = new XMLHttpRequest();
  xhr.open("PUT", opts.url, true);
  // 只设 Content-Type：对象元数据里存到的就是二进制的真实类型，列桶时预览才能正确渲染
  if (opts.contentType) xhr.setRequestHeader("Content-Type", opts.contentType);

  xhr.upload.onprogress = e => {
    if (e.lengthComputable) opts.onProgress?.(Math.round((e.loaded / e.total) * 100));
  };

  const promise = new Promise<void>((resolve, reject) => {
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        opts.onProgress?.(100);
        resolve();
        return;
      }
      // 存储端错误是 XML，这里只取状态码拼成人能看懂的一句
      reject(new Error(`上传失败：存储返回 ${xhr.status || "无响应"}`));
    };
    xhr.onerror = () => reject(new Error("上传失败：网络错误或跨域被拒（请检查存储端 CORS 与对外地址配置）"));
    xhr.ontimeout = () => reject(new Error("上传超时，可重试或调大上传地址有效期/单文件上限"));
    xhr.onabort = () => reject(new Error("上传已取消"));
    xhr.send(opts.file);
  });

  return { promise, abort: () => xhr.abort() };
}

// ======== 组态平台 API（/config/scada，v2 数据模型）========
// 数据模型见《组态平台设计文档 v2.0》：
//   · 画面正文（svg_xml / binding_json）直接存 MySQL，不再走对象存储；
//   · 画面有 draft / published / offline 三态，发布即生成版本快照；
//   · 点位元信息随画面 binding.points 清单走，采集 TAG 是绑定的唯一键。
// 接口一律 POST + JSON，沿用 {Code,Msg,Data} 返回约定；分页约定 page>0 且 pageSize>0 才分页。

/** 列表统一响应：数据与总数一次给全 */
export interface ScadaPage<T> {
  list: T[];
  total: number;
}

/** 项目 */
export interface ScadaProject {
  id: number;
  projectCode: string;
  projectName: string;
  description: string;
  sort: number;
  /** 项目下画面数（列表展示，非必填） */
  sceneCount?: number;
  createTime: string;
  updateTime: string;
}

/** 画面状态：草稿 / 已发布 / 已下线 */
export type ScadaSceneStatus = "draft" | "published" | "offline";

/**
 * 画面类型：2d=SVG 组态 / 3d=three.js 场景 / hybrid=3D+2D 标注（暂未开放）。
 * 3D 不是新系统，是同一张 scene 表的新类型：共用项目/版本/发布/列表，跨画面跳转只看 sceneCode。
 */
export type ScadaSceneType = "2d" | "3d" | "hybrid";

/** 画面列表行 */
export interface ScadaScene {
  id: number;
  projectId: number;
  projectCode: string;
  projectName: string;
  sceneCode: string;
  sceneName: string;
  /** 2d | 3d | hybrid */
  sceneType: ScadaSceneType;
  stageWidth: number;
  stageHeight: number;
  bgColor: string;
  thumbnailUrl: string;
  status: ScadaSceneStatus;
  /** 当前版本号；0 表示从未发布 */
  versionNo: number;
  /** 3D 节点数；2D 为 0 */
  nodeCount: number;
  /** 绑定条数 */
  bindingCount: number;
  publishedAt: string;
  createTime: string;
  updateTime: string;
}

/**
 * 3D 主文档（设计文档 §5.1）：stage/models/nodes/cameras/lighting/hotspots。
 * 这里只声明外层容器；节点变换、材质、相机预设等细节由 3D 编辑器与运行器自己定义。
 */
export interface ScadaDoc3D {
  stage?: Record<string, any>;
  models?: Array<Record<string, any>>;
  nodes?: Array<Record<string, any>>;
  cameras?: Array<Record<string, any>>;
  lighting?: Record<string, any>;
  hotspots?: Array<Record<string, any>>;
}

/** 编辑器 / 运行页拿到的完整画面内容（stage + svg/doc + binding） */
export interface ScadaSceneContent {
  id: number;
  projectId: number;
  projectCode: string;
  sceneCode: string;
  sceneName: string;
  sceneType: ScadaSceneType;
  status: ScadaSceneStatus;
  versionNo: number;
  /** true 表示返回的是草稿（预览），false 为已发布快照 */
  isDraft: boolean;
  stage: StageConfig;
  /** 2D 正文；3D 画面为空串 */
  svgXml: string;
  /** 3D 主文档；2D 为空对象 */
  doc: ScadaDoc3D;
  binding: BindingFile;
  publishedAt: string;
}

/** 版本快照（版本历史与回滚） */
export interface ScadaSceneVersion {
  id: number;
  sceneId: number;
  versionNo: number;
  changeNote: string;
  /** 快照元信息 JSON：图元数 / 绑定数 / 点位数 */
  snapshotMeta: string;
  createdBy: string;
  createTime: string;
}

export interface ScadaCollectorOption {
  id: string;
  name: string;
  baseUrl: string;
  wsUrl: string;
}

/** 短令牌。refresh 与 AK/SK 永不出 Core 进程，前端只能拿 accessToken 自己到期续签 */
export interface ScadaCollectorToken {
  collectorId: string;
  name: string;
  accessToken: string;
  tokenType: string;
  /** 秒 */
  expiresIn: number;
  wsUrl: string;
  baseUrl: string;
}

/** 采集服务实例（管理列表视图）。secret_key 永不返回，列表 SQL 也不查它 */
export interface ScadaCollectorAdmin {
  collectorKey: string;
  name: string;
  baseUrl: string;
  wsUrl: string;
  accessKey: string;
  accessTtl: string;
  refreshTtl: string;
  timeout: string;
  status: number;
  remark: string;
  createTime: string;
  updateTime: string;
}

/** 新增/修改入参。修改时 secretKey 留空 = 保持库中原值（后端回填旧 SK 再校验） */
export interface ScadaCollectorSavePayload {
  collectorKey: string;
  name: string;
  baseUrl: string;
  wsUrl: string;
  accessKey: string;
  secretKey: string;
  accessTtl: string;
  refreshTtl: string;
  timeout: string;
  status: number;
  remark: string;
}

export interface ScadaTagRoute {
  tag: string;
  collectorId: string;
  accessMode: string;
  dataType: string;
  unit: string;
}

/** 运行页下拉用的已发布画面 */
export interface ScadaPublishedScene {
  id: number;
  projectId: number;
  sceneCode: string;
  sceneName: string;
  sceneType: ScadaSceneType;
  projectName: string;
  versionNo: number;
  publishedAt: string;
}

export const scadaApi = {
  project: {
    list: (params: { keyword?: string; page?: number; pageSize?: number }) =>
      http.post("/config/scada/project/list", params),
    /** id 缺省为新增；projectCode 建立后不可改 */
    save: (data: { id?: number; projectCode: string; projectName: string; description?: string; sort?: number }) =>
      http.post("/config/scada/project/save", data),
    del: (ids: number[]) => http.post("/config/scada/project/del", { ids })
  },
  scene: {
    list: (params: {
      projectId?: number;
      keyword?: string;
      status?: ScadaSceneStatus;
      /** 2d | 3d | hybrid；不传=不限 */
      sceneType?: ScadaSceneType;
      page?: number;
      pageSize?: number;
    }) => http.post("/config/scada/scene/list", params),
    /** 运行页下拉：只返回已发布画面 */
    published: (params: { projectId?: number; keyword?: string; sceneType?: ScadaSceneType }) =>
      http.post("/config/scada/scene/published", params),
    /**
     * 取画面内容（stage + svgXml + binding）。
     * preview=true 返回草稿（编辑器预览用），否则只认已发布快照（运行页用）。
     * id 与 sceneCode 二选一。
     */
    content: (params: { id?: number; sceneCode?: string; preview?: boolean }) =>
      http.post("/config/scada/scene/content", params),
    /** 保存草稿（upsert）：id 缺省为新建，返回保存后的画面行 */
    save: (data: {
      id?: number;
      projectId: number;
      sceneCode: string;
      sceneName: string;
      /** 2d | 3d | hybrid；建立后不可改，修改时可不传 */
      sceneType?: ScadaSceneType;
      stageWidth: number;
      stageHeight: number;
      bgColor: string;
      svgXml: string;
      /** 3D 主文档；2D 传空对象 */
      doc?: ScadaDoc3D | Record<string, never>;
      binding: BindingFile;
      thumbnailUrl?: string;
      changeNote?: string;
    }) => http.post("/config/scada/scene/save", data),
    /** 复制画面：内容全套拷一份，编码/名称由调用方重新给 */
    copy: (data: { id: number; sceneCode: string; sceneName: string }) => http.post("/config/scada/scene/copy", data),
    del: (ids: number[]) => http.post("/config/scada/scene/del", { ids }),
    /** 发布：当前草稿落成版本快照并置为 published */
    publish: (data: { id: number; changeNote?: string }) => http.post("/config/scada/scene/publish", data),
    /** 下线：运行页不再可访问，历史版本保留 */
    offline: (id: number) => http.post("/config/scada/scene/offline", { id }),
    versions: (id: number) => http.post("/config/scada/scene/versions", { id }),
    /** 回滚：把指定版本的正文覆盖回画面，并计为新版本 */
    rollback: (data: { id: number; versionNo: number }) => http.post("/config/scada/scene/rollback", data)
  },
  collector: {
    /** 已启用的采集器实例，不含任何凭据 */
    list: () => http.post("/config/scada/collector/list", {}),
    /** force=true 跳过令牌池重新换发：前端拿旧令牌被采集器判 401 时用 */
    token: (collectorId: string, force = false) => http.post("/config/scada/collector/token", { collectorId, force }),
    /** 实例管理五条：与 list/token 同组，AK/SK 由 Core 代持 */
    query: (params: { keyword?: string; status?: number; page?: number; pageSize?: number }) =>
      http.post("/config/scada/collector/query", params),
    add: (data: ScadaCollectorSavePayload) => http.post("/config/scada/collector/add", data),
    update: (data: ScadaCollectorSavePayload) => http.post("/config/scada/collector/update", data),
    del: (keys: string[]) => http.post("/config/scada/collector/del", { keys }),
    /** 试换一次短令牌：只回 reachable + accessExpiresIn，不回令牌本身 */
    test: (data: ScadaCollectorSavePayload) => http.post("/config/scada/collector/test", data)
  }
};

/* ======== 天地图组态 API（天地图地图 + 覆盖物） ======== */

/**
 * 天地图地图与覆盖物接口。
 *
 * 与 scadaApi 的分工：scadaApi 管 2D/3D 画面（scene 表），mapApi 管天地图
 * （map_scene / map_overlay 两张表），两套互不复用编码空间。
 * 所有请求都是 POST JSON；实时值不走这里，仍由浏览器直连采集器（CollectorPointSource）。
 */
export const mapApi = {
  /** 列表：关键字（名称/编码）、项目名、状态、分页 */
  list: (params: { keyword?: string; projectName?: string; status?: MapStatus | ""; page?: number; pageSize?: number }) =>
    http.post("/config/scada/map/list", params),
  /** 取地图配置：preview=false 只认已发布（运行页），true 返回草稿（编辑器/预览） */
  get: (params: { id?: number; mapCode?: string; preview?: boolean }) => http.post("/config/scada/map/get", params),
  /** 新建/保存地图（id 缺省为新增）；maxBounds/config 传 null 表示清空 */
  save: (data: MapSceneSavePayload) => http.post("/config/scada/map/save", data),
  /** 删除地图：已发布的必须先下线（后端 409） */
  del: (ids: number[]) => http.post("/config/scada/map/del", { ids }),
  /** 发布：先重算覆盖物校验，有 error 回 409 */
  publish: (mapId: number) => http.post("/config/scada/map/publish", { mapId }),
  /** 下线：运行页不再可访问 */
  offline: (mapId: number) => http.post("/config/scada/map/offline", { mapId }),
  /** 运行页下拉：只返回已发布地图 */
  published: (params: { keyword?: string } = {}) => http.post("/config/scada/map/published", params),
  /** 天地图脚本参数（tk 唯一出口）；mapId/mapCode 可选，用于单图覆盖密钥 */
  token: (params: { mapId?: number; mapCode?: string } = {}) =>
    http.post("/config/scada/map/token", params) as Promise<{ Data: MapToken }>,
  /** 视口查询：矩形相交，limit+1 判 truncated；可传 signal 中止（拖动地图时连发） */
  overlays: (
    params: {
      mapId: number;
      preview?: boolean;
      zoom: number;
      minLng: number;
      minLat: number;
      maxLng: number;
      maxLat: number;
      limit?: number;
    },
    config?: { signal?: AbortSignal }
  ) => http.post("/config/scada/map/overlays", params, config) as Promise<{ Data: MapViewportResponse }>,
  /** 编辑器全量加载覆盖物（超单图上限时 truncated=true，提示先裁剪） */
  overlaysAll: (mapId: number) =>
    http.post("/config/scada/map/overlays/all", { mapId }) as Promise<{ Data: MapViewportResponse }>,
  overlayGet: (id: number) => http.post("/config/scada/map/overlay/get", { id }) as Promise<{ Data: MapOverlaySavePayload }>,
  /** 保存单个覆盖物：校验错误只回显不阻断（草稿可存），返回 check */
  overlaySave: (mapId: number, overlay: MapOverlaySavePayload) =>
    http.post("/config/scada/map/overlay/save", { mapId, overlay }) as Promise<{
      Data: { id: number; overlayKey: string; check: MapCheckResult };
    }>,
  overlayDel: (mapId: number, ids: number[]) => http.post("/config/scada/map/overlay/del", { mapId, ids }),
  /** 发布前校验：给 overlay 校验单条，给 overlays 校验一批，只给 mapId 校验库里全部 */
  overlayValidate: (data: { mapId: number; overlay?: MapOverlaySavePayload; overlays?: MapOverlaySavePayload[] }) =>
    http.post("/config/scada/map/overlay/validate", data) as Promise<{ Data: MapCheckResult }>,
  /** 按 TAG 反查覆盖物（运维定位用） */
  overlaySearch: (params: { tag: string; limit?: number }) =>
    http.post("/config/scada/map/overlay/search", params) as Promise<{ Data: { list: any[]; total: number } }>
};

/** 地图列表行 / 地图配置：供页面直接引用，避免各处重复 import 类型 */
export type { MapCheckResult, MapPublished, MapScene, MapStatus, MapToken, MapViewportResponse };

/* ======== 萤石云视频 API（Core 服务 /config/ezviz/*） ======== */

/** 萤石账号（列表行）：后端只回密文摘要，永不回 appSecret */
export interface EzvizAccount {
  accountId: number;
  accountName: string;
  appKey: string;
  platformDomain: string;
  enabled: boolean;
  remark: string;
  lastError: { code: string; msg: string };
  /** 空串表示从未成功同步 */
  lastSyncTime: string;
  createdAt: string;
  updatedAt: string;
}

/** 萤石通道（树第 3 层）：status 1 在线 / 0 离线 / -1 未上报 */
export interface EzvizChannel {
  deviceSerial: string;
  channelNo: number;
  channelName: string;
  status: number;
  /** 1 表示已开加密，播放需设备验证码 */
  isEncrypt: number;
  picUrl: string;
  videoLevel: number;
}

/** 萤石设备（树第 2 层：录像机 / 单机 IPC） */
export interface EzvizDevice {
  deviceSerial: string;
  deviceName: string;
  deviceType: string;
  status: number;
  netAddress: string;
  channels: EzvizChannel[];
}

/** 树节点上的账号：账号信息 + 设备列表 + 单账号失败原因 */
export interface EzvizTreeAccount {
  accountId: number;
  accountName: string;
  appKey: string;
  enabled: boolean;
  platformDomain: string;
  lastError: { code: string; msg: string };
  lastSyncTime: string;
  devices: EzvizDevice[];
  /** 单账号拉取失败时挂在这里，不影响其它账号 */
  error?: string;
}

/** 账号保存入参：id 缺省为新增；修改时 appSecret 留空表示不改 */
export interface EzvizAccountSavePayload {
  id?: number;
  accountName: string;
  appKey: string;
  appSecret?: string;
  platformDomain?: string;
  enabled?: boolean;
  remark?: string;
}

/** play 返回：后端生成的 ezopen 地址 + token（域名规则只留在后端一处） */
export interface EzvizPlayParams {
  accountId: number;
  deviceSerial: string;
  channelNo: number;
  channelName: string;
  accessToken: string;
  /** ezopen://{host}/{serial}/{channelNo}.{hd|sd}.live */
  url: string;
  isEncrypt: number;
  quality: "hd" | "sd";
  template: string;
}

/** 云台指令入参 */
export interface EzvizPtzPayload {
  accountId: number;
  deviceSerial: string;
  channelNo: number;
  action: "start" | "stop";
  /** 0–11 方向，16 电子放大 */
  direction: number;
  /** 0 慢 / 1 中 / 2 快 */
  speed: number;
}

/** 连通性测试结果：失败时 HTTP 仍 200，看 ok 字段 */
export interface EzvizTestResult {
  ok: boolean;
  msg?: string;
  expireTime?: string;
  ezvizCode?: number;
  remoteCode?: string;
}

/**
 * 萤石云账号 / 设备树 / 播放 / 云台接口。
 * 与用户服务无关，走 Core（http 拦截器按前缀分发，/config/ezviz/* 默认落 Core）。
 */
export const ezvizApi = {
  account: {
    list: (params: { keyword?: string; includeDisabled?: boolean } = {}) =>
      http.post("/config/ezviz/account/list", params) as Promise<{ Data: { list: EzvizAccount[] } }>,
    save: (data: EzvizAccountSavePayload) =>
      http.post("/config/ezviz/account/save", data) as Promise<{ Data: { accountId: number } }>,
    del: (ids: number[]) => http.post("/config/ezviz/account/del", { ids }),
    status: (id: number, enabled: boolean) => http.post("/config/ezviz/account/status", { id, enabled }),
    test: (id: number) => http.post("/config/ezviz/account/test", { id }) as Promise<{ Data: EzvizTestResult }>
  },
  /** accountId 缺省 = 全部启用账号；refresh 跳过进程内缓存 */
  tree: (params: { accountId?: number; refresh?: boolean } = {}) =>
    http.post("/config/ezviz/tree", params) as Promise<{
      Data: { accounts: EzvizTreeAccount[]; lazyLoadThreshold: number };
    }>,
  deviceChannels: (params: { accountId: number; deviceSerial: string; refresh?: boolean }) =>
    http.post("/config/ezviz/device/channels", params) as Promise<{ Data: { channels: EzvizChannel[] } }>,
  /**
   * 取播放参数。reason 只用于审计去重：open=打开通道（会记“查看摄像头”日志），
   * quality/validcode/retry 属于同一观看会话，不重复记。
   */
  play: (params: {
    accountId: number;
    deviceSerial: string;
    channelNo: number;
    quality?: "hd" | "sd";
    reason?: "open" | "quality" | "validcode" | "retry";
  }) => http.post("/config/ezviz/play", params) as Promise<{ Data: EzvizPlayParams }>,
  ptz: (data: EzvizPtzPayload) =>
    http.post("/config/ezviz/ptz/control", data) as Promise<{ Data: { action: string; direction: number } }>
};

/**
 * 取萤石子错误码。后端 5001–5009 放在 Data.ezvizCode（框架把 code 当 HTTP 状态，>599 会 panic），
 * 非 2xx 时 axios 抛的 error 里保留 response.data，从那里取。
 */
export function ezvizCodeOf(err: any): number {
  return Number(err?.response?.data?.Data?.ezvizCode || 0);
}

/** 取萤石远端原始错误码（排查凭证 / 频控时用） */
export function ezvizRemoteCodeOf(err: any): string {
  return String(err?.response?.data?.Data?.remoteCode || "");
}
