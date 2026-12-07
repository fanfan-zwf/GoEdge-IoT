import { withInstall } from "@pureadmin/utils";
import rePointSelector from "./src/index.vue";

/** 采集器点位选择器：选采集器 → 直连读 tag_tree / 搜索点位 → 回传选中的点位 */
export const RePointSelector = withInstall(rePointSelector);

export default RePointSelector;
