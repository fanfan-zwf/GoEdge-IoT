import axios from "axios";
import type { App } from "vue";

/**
 * 平台默认配置：所有界面/主题/存储配置的唯一出处。
 * public/platform-config.json 只保留后端服务地址（部署期唯一需要改的内容），
 * 加载后按字段合并覆盖这里的默认值；文件里没写的字段一律沿用默认值。
 */
export const DEFAULT_PLATFORM_CONFIG: PlatformConfigs = {
  Title: "Iot-Core",
  FixedHeader: true,
  HiddenSideBar: false,
  MultiTagsCache: false,
  KeepAlive: true,
  Locale: "zh",
  Layout: "vertical",
  Theme: "industrialConsole",
  DarkMode: true,
  ThemeMode: "dark",
  Grey: false,
  Weak: false,
  HideTabs: false,
  HideFooter: false,
  Stretch: false,
  SidebarStatus: true,
  EpThemeColor: "#4dd0e1",
  ShowLogo: true,
  Watermark: false,
  TagsStyle: "chrome",
  MenuArrowIconNoTransition: false,
  CachingAsyncRoutes: false,
  TooltipEffect: "light",
  ResponsiveStorageNameSpace: "responsive-core-",
  MenuSearchHistory: 6,
  MapConfigure: {
    amapKey: "adc139d56406f3844c8f1cf1c6b65c41",
    options: {
      resizeEnable: true,
      center: [113.6401, 34.72468],
      zoom: 12
    }
  }
};

const { VITE_PUBLIC_PATH } = import.meta.env;

// 初始即为默认值：store / 布局等模块在平台配置加载前就会读取标题、主题、存储命名空间，
// 保证这些顶层取值永远拿到有效默认值，而不是 undefined。
let config: PlatformConfigs = { ...DEFAULT_PLATFORM_CONFIG };

const setConfig = (cfg?: unknown) => {
  config = Object.assign(config, cfg);
};

const getConfig = (key?: string): PlatformConfigs => {
  if (typeof key === "string") {
    const arr = key.split(".");
    if (arr && arr.length) {
      let data = config;
      arr.forEach(v => {
        if (data && typeof data[v] !== "undefined") {
          data = data[v];
        } else {
          data = null;
        }
      });
      return data;
    }
  }
  return config;
};

/** 获取项目动态全局配置（platform-config.json 覆盖默认值） */
export const getPlatformConfig = async (app: App): Promise<undefined> => {
  app.config.globalProperties.$config = getConfig();
  return axios({
    method: "get",
    url: `${VITE_PUBLIC_PATH}platform-config.json`
  })
    .then(({ data: config }) => {
      let $config = app.config.globalProperties.$config;
      // 自动注入系统配置
      if (app && $config && typeof config === "object") {
        $config = Object.assign($config, config);
        app.config.globalProperties.$config = $config;
        // 设置全局配置
        setConfig($config);
      }
      return $config;
    })
    .catch(() => {
      throw "请在public文件夹下添加platform-config.json配置文件";
    });
};

/** 本地响应式存储的命名空间 */
const responsiveStorageNameSpace = () => getConfig().ResponsiveStorageNameSpace;

export { getConfig, setConfig, responsiveStorageNameSpace };
