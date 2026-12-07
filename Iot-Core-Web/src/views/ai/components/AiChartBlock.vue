<!--
  AI 回答中的图表块（ECharts 增补包）。

  数据两段式：action 只给"怎么画"（标题/类型/traceId/阈值），x/y 点按 traceId
  调 /ai/tool/series 二次拉取 —— 曲线永不进模型上下文，也不撑大会话记录。
  渲染要点：time 轴直接吃 ISO8601 字符串；缺数点为 null 自动断线（不补 0）；
  阈值画 markLine、超限区间画 markArea（区间由后端算好）。
-->
<template>
  <div class="ai-chart" :class="{ 'is-compact': compact }">
    <div class="ai-chart__head">
      <span class="ai-chart__title" :title="action.title">{{ action.title }}</span>
      <span v-if="metaText" class="ai-chart__meta">{{ metaText }}</span>
    </div>

    <div class="ai-chart__body">
      <div ref="chartEl" class="ai-chart__canvas" />

      <div v-if="loading || error || empty" class="ai-chart__state">
        <template v-if="loading">
          <el-icon class="is-loading"><Loading /></el-icon>
          <span>{{ t("ai.chartLoading") }}</span>
        </template>
        <template v-else-if="error">
          <span>{{ t("ai.chartError") }}</span>
          <el-button link type="primary" size="small" @click="load">{{ t("ai.chartRetry") }}</el-button>
        </template>
        <span v-else>{{ t("ai.chartEmpty") }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from "vue";
import { useI18n } from "vue-i18n";
import { Loading } from "@element-plus/icons-vue";
import echarts from "@/plugins/echarts";
import type { ECharts } from "echarts/core";
import { aiApi } from "@/api/ai";
import type { AiChartAction, AiChartSeries } from "@/api/ai";

const props = defineProps<{
  action: AiChartAction;
  /** 紧凑模式：组态抽屉等窄容器里使用 */
  compact?: boolean;
}>();

const { t } = useI18n();

const chartEl = ref<HTMLDivElement | null>(null);
/** ECharts 实例必须 shallowRef：深度代理会破坏内部状态 */
const chart = shallowRef<ECharts | null>(null);
const series = shallowRef<AiChartSeries | null>(null);
const loading = ref(true);
const error = ref(false);
const empty = ref(false);

/** 请求序号：chartId 变化或组件卸载后，旧请求的迟到结果不得写状态 */
let seq = 0;
let resizeObserver: ResizeObserver | null = null;

/** 图下方的元信息：降采样点数 / 采样间隔 */
const metaText = computed(() => {
  const s = series.value;
  if (!s) return "";
  const parts: string[] = [];
  if (s.downsampled && s.pointCount) parts.push(t("ai.chartDownsampled", { n: s.pointCount }));
  if (s.interval) parts.push(`Δt ${s.interval}`);
  return parts.join(" · ");
});

/** 标题 + 曲线 + 阈值线 / 超限区间 → ECharts option */
function buildOption(s: AiChartSeries) {
  const name = props.action.seriesName || s.tag || "value";
  const data = s.x.map((time, i) => [time, s.y[i] ?? null]);
  const threshold = Number(props.action.threshold || s.threshold || 0);
  const ranges = s.overLimit || [];

  return {
    animation: false,
    grid: { left: 10, right: 18, top: 14, bottom: 26, containLabel: true },
    tooltip: {
      trigger: "axis",
      confine: true,
      valueFormatter: (v: unknown) => (v == null ? "-" : `${v}${s.unit || ""}`)
    },
    xAxis: {
      type: "time",
      axisTick: { show: false },
      axisLabel: { hideOverlap: true, fontSize: 11 }
    },
    yAxis: {
      type: "value",
      scale: true,
      name: props.action.yAxisName || "",
      nameTextStyle: { fontSize: 11 },
      axisLabel: { fontSize: 11 }
    },
    dataZoom: [{ type: "inside" }],
    series: [
      {
        name,
        type: props.action.chartType,
        showSymbol: false,
        connectNulls: false,
        data,
        lineStyle: { width: 1.6 },
        itemStyle: { color: "#409eff" },
        areaStyle: props.action.showArea ? { opacity: 0.12 } : undefined,
        markLine:
          threshold > 0
            ? {
                silent: true,
                symbol: "none",
                label: { formatter: String(threshold), position: "insideEndTop", fontSize: 10 },
                lineStyle: { color: "#f56c6c", type: "dashed", width: 1 },
                data: [{ yAxis: threshold }]
              }
            : undefined,
        markArea: ranges.length
          ? {
              silent: true,
              itemStyle: { color: "rgba(245, 108, 108, 0.12)" },
              data: ranges.map(r => [{ xAxis: r.start }, { xAxis: r.end }])
            }
          : undefined
      }
    ]
  };
}

/** 首次 init 后注册 ResizeObserver；容器尺寸变化（侧栏折叠/抽屉拉伸）自动重排 */
function ensure_chart(): ECharts | null {
  const el = chartEl.value;
  if (!el) return null;
  if (!chart.value) {
    chart.value = echarts.init(el);
    resizeObserver = new ResizeObserver(() => chart.value?.resize());
    resizeObserver.observe(el);
  }
  return chart.value;
}

function render() {
  const s = series.value;
  if (!s) return;
  const inst = ensure_chart();
  if (!inst) return;
  inst.setOption(buildOption(s), true);
  inst.resize();
}

/** 按 traceId 拉取曲线数据 */
async function load() {
  const cur = ++seq;
  loading.value = true;
  error.value = false;
  empty.value = false;
  try {
    const res = await aiApi.toolSeries({ traceId: props.action.traceId });
    if (cur !== seq) return;
    const s = res?.Data;
    if (!s || !s.x?.length) {
      empty.value = true;
      series.value = null;
      return;
    }
    series.value = s;
    await nextTick();
    if (cur !== seq) return;
    render();
  } catch {
    if (cur !== seq) return;
    error.value = true;
    series.value = null;
  } finally {
    if (cur === seq) loading.value = false;
  }
}

onMounted(load);

// 同一气泡内多个图表时按 chartId 区分；chartId 不变则不重复拉取
watch(
  () => props.action.chartId,
  () => void load()
);

onBeforeUnmount(() => {
  seq += 1;
  resizeObserver?.disconnect();
  resizeObserver = null;
  chart.value?.dispose();
  chart.value = null;
});
</script>

<style scoped lang="scss">
.ai-chart {
  margin-top: 8px;
  min-width: min(320px, 100%);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 8px;
  background: var(--el-bg-color);
  overflow: hidden;

  &.is-compact {
    min-width: min(260px, 100%);
  }

  &__head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
    padding: 8px 10px 0;
  }

  &__title {
    font-size: 13px;
    font-weight: 600;
    color: var(--el-text-color-primary);
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  &__meta {
    flex: none;
    font-size: 11px;
    color: var(--el-text-color-secondary);
  }

  &__body {
    position: relative;
    height: 260px;

    .is-compact & {
      height: 200px;
    }
  }

  &__canvas {
    width: 100%;
    height: 100%;
  }

  &__state {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
    background: var(--el-bg-color);
  }
}
</style>
