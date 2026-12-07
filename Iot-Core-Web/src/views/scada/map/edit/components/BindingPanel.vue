<!--
  日期 2026-12-20
  作者：范范zwf
  作用：【编辑地图】右侧绑定面板：属性白名单下拉、点位选择、calc、条件规则、兜底/无效值。
-->
<template>
  <div class="map-binding-panel">
    <!-- 未选中覆盖物 -->
    <el-empty v-if="!overlay" :image-size="44" description="先在左侧选择一个覆盖物" />

    <template v-else>
      <!-- 顶部说明：当前覆盖物 + 绑定条数 -->
      <div class="mbp-head">
        <span class="mbp-title">{{ overlay.overlayName || overlay.overlayKey }}</span>
        <el-tag size="small" type="info" effect="plain">{{ overlay.overlayType }}</el-tag>
        <el-tag size="small" effect="plain">{{ entries.length }} 条绑定</el-tag>
      </div>

      <!-- 一张卡片 = 一个属性的绑定 -->
      <div v-for="entry in entries" :key="entry.prop" class="bind-card">
        <div class="bind-card-head">
          <span class="bind-prop">{{ propLabel(entry.prop) }}</span>
          <el-tag size="small" effect="plain">{{ entry.targetType }}</el-tag>
          <el-button link size="small" type="danger" class="bind-del" @click="removeBinding(entry.prop)">
            删除
          </el-button>
        </div>

        <!-- 绑定点位：可搜索可手输（规范 tag 带 [采集器] 前缀） -->
        <div class="bind-row">
          <label class="bind-label">点位</label>
          <el-select
            :model-value="entry.tag ?? ''"
            size="small"
            filterable
            clearable
            allow-create
            default-first-option
            class="bind-control"
            placeholder="选择或输入点位 TAG"
            @change="value => patch(entry, { tag: String(value ?? '') })"
          >
            <el-option v-for="item in pointOptions" :key="item.tag" :label="item.label" :value="item.tag">
              <div class="point-option">
                <span class="point-name">{{ item.name || item.tag }}</span>
                <span class="point-meta">{{ item.dataType }}{{ item.unit ? ` · ${item.unit}` : "" }}</span>
              </div>
            </el-option>
          </el-select>
          <el-button size="small" :icon="Aim" class="bind-pick" @click="openPicker(entry)">选点</el-button>
        </div>

        <!-- 计算表达式（变量固定 value） -->
        <div class="bind-row">
          <label class="bind-label">计算</label>
          <el-input
            :model-value="entry.calc ?? ''"
            size="small"
            class="bind-control"
            placeholder="可空，例如 value*0.1"
            @update:model-value="value => patch(entry, { calc: String(value ?? '') })"
          />
        </div>

        <!-- 条件规则 -->
        <div class="bind-cond">
          <div class="bind-cond-head">
            <span>条件规则</span>
            <el-button link size="small" :icon="Plus" @click="addRule(entry)">添加</el-button>
          </div>
          <div v-if="entry.conditions.length" class="bind-hint">按顺序匹配，命中即输出对应结果</div>
          <MapConditionalRow
            v-for="(rule, index) in entry.conditions"
            :key="index"
            :rule="rule"
            :target-type="entry.targetType"
            :overlay-type="overlay.overlayType"
            :prop="entry.prop"
            :point-type="pointTypeOf(entry.tag)"
            :index="index"
            :total="entry.conditions.length"
            @update:rule="next => updateRule(entry, index, next)"
            @remove="removeRule(entry, index)"
            @move="dir => moveRule(entry, index, dir)"
          />
          <div v-if="!entry.conditions.length" class="bind-hint">无条件时直接输出点位值</div>
        </div>

        <!-- 兜底值 / 无效值 -->
        <div class="bind-row">
          <label class="bind-label">兜底</label>
          <div class="bind-control">
            <MapValueEditor
              :model-value="entry.default"
              :target-type="entry.targetType"
              :overlay-type="overlay.overlayType"
              :prop="entry.prop"
              placeholder="无数据/未命中时输出"
              @update:model-value="value => patch(entry, { default: value })"
            />
          </div>
        </div>
        <div class="bind-row">
          <label class="bind-label">无效值</label>
          <div class="bind-control bind-invalid">
            <MapValueEditor
              :model-value="entry.invalid ?? entry.default"
              :target-type="entry.targetType"
              :overlay-type="overlay.overlayType"
              :prop="entry.prop"
              placeholder="数据无效时输出（空=用兜底）"
              @update:model-value="value => patch(entry, { invalid: value })"
            />
            <el-button
              link
              size="small"
              :disabled="entry.invalid === undefined"
              @click="patch(entry, { invalid: undefined })"
            >
              清空
            </el-button>
          </div>
        </div>

        <!-- 开关 / 优先级 / 备注 -->
        <div class="bind-row">
          <label class="bind-label">启用</label>
          <el-switch
            :model-value="entry.enabled !== false"
            size="small"
            @change="value => patch(entry, { enabled: !!value })"
          />
          <label class="bind-label">优先级</label>
          <el-input-number
            :model-value="Number(entry.priority ?? 0)"
            :controls="false"
            size="small"
            class="bind-priority"
            @change="value => patch(entry, { priority: Number(value ?? 0) })"
          />
        </div>
        <div class="bind-row">
          <label class="bind-label">备注</label>
          <el-input
            :model-value="entry.remark ?? ''"
            size="small"
            class="bind-control"
            maxlength="100"
            @update:model-value="value => patch(entry, { remark: String(value ?? '') })"
          />
        </div>
      </div>

      <!-- 添加属性绑定：白名单里还没绑的属性 -->
      <el-select
        v-if="addableProps.length"
        :model-value="''"
        size="small"
        filterable
        class="bind-add"
        placeholder="添加属性绑定"
        @change="addBinding"
      >
        <el-option
          v-for="meta in addableProps"
          :key="meta.prop"
          :label="`${meta.label}（${meta.prop} · ${meta.targetType}）`"
          :value="meta.prop"
        />
      </el-select>
      <div v-else class="bind-hint">该类型的属性都已绑定</div>
    </template>

    <!-- 选点弹窗：回填带 `[采集器]` 前缀的规范 tag -->
    <RePointSelector
      v-model:visible="pickerVisible"
      :multiple="false"
      :default-collector-id="pickerCollectorId"
      @confirm="onPicked"
    />
  </div>
</template>

<script setup lang="ts">
/**
 * 绑定面板（地图版）。
 *
 * 与 2D 的差别只有两处：
 *   1) 可绑定属性按「覆盖物类型」从 prop-meta 白名单取，不再看 SVG 标签；
 *   2) 目标类型多了 lnglat/point/array/bounds，值编辑器换成 MapValueEditor。
 * 求值链、条件算子、兜底/无效语义完全沿用 2D（运行时 binding-map 已对齐）。
 */
import { computed, ref } from "vue";
import { Aim, Plus } from "@element-plus/icons-vue";
import type { PointDataType } from "../../../types/view-config";
import type { MapBinding, MapConditionRule, MapOverlay } from "../../types";
import { emptyMapBinding, mapPropsOf, mapPropMetaOf, mapDefaultBindingValue } from "../../prop-meta";
import { useMapEditorStore } from "../store";
import { bareScadaTag, scadaTagCollector } from "@/utils/scadaTag";
import type { ScadaPickedPoint } from "@/utils/scadaTag";
import RePointSelector from "@/components/RePointSelector";
import MapConditionalRow from "./MapConditionalRow.vue";
import MapValueEditor from "./MapValueEditor.vue";

const props = defineProps<{ overlay: MapOverlay | null }>();

const store = useMapEditorStore();

/** 当前覆盖物的绑定条目 */
const entries = computed<MapBinding[]>(() => props.overlay?.bindings ?? []);

/** 已绑定的属性名 */
const usedProps = computed(() => new Set(entries.value.map(entry => entry.prop)));

/** 还能添加的属性 */
const addableProps = computed(() => {
  if (!props.overlay) return [];
  return mapPropsOf(props.overlay.overlayType).filter(meta => !usedProps.value.has(meta.prop));
});

/** 点位下拉候选：本地点位字典（选点器回填过的） */
const pointOptions = computed(() =>
  store.points.map(item => ({
    tag: item.tag,
    label: item.pointName ? `${item.pointName}（${item.tag}）` : item.tag,
    name: item.pointName ?? "",
    dataType: item.dataType ?? "",
    unit: item.unit ?? ""
  }))
);

function propLabel(prop: string): string {
  if (!props.overlay) return prop;
  return mapPropMetaOf(props.overlay.overlayType, prop)?.label ?? prop;
}

/** 点位数据类型：用于条件对比值归一 */
function pointTypeOf(tag?: string): PointDataType | undefined {
  if (!tag) return undefined;
  return store.pointDict[bareScadaTag(tag)]?.dataType;
}

/** 修改绑定：写回 store（同 prop 覆盖） */
function patch(entry: MapBinding, next: Partial<MapBinding>): void {
  if (!props.overlay) return;
  store.upsertBinding(props.overlay.overlayKey, { ...entry, ...next });
}

/** 新增属性绑定 */
function addBinding(prop: string): void {
  if (!props.overlay) return;
  store.upsertBinding(props.overlay.overlayKey, emptyMapBinding(props.overlay.overlayType, prop));
}

function removeBinding(prop: string): void {
  if (!props.overlay) return;
  store.removeBinding(props.overlay.overlayKey, prop);
}

/** 新增条件：默认 eq，结果按属性类型给初值（数值 0 / 布尔 false / 颜色蓝…） */
function addRule(entry: MapBinding): void {
  const rule: MapConditionRule = { op: "eq", val: "", result: defaultResultFor(entry) };
  patch(entry, { conditions: [...entry.conditions, rule] });
}

function defaultResultFor(entry: MapBinding): unknown {
  return mapDefaultBindingValue(entry.prop);
}

function updateRule(entry: MapBinding, index: number, rule: MapConditionRule): void {
  const next = [...entry.conditions];
  next[index] = rule;
  patch(entry, { conditions: next });
}

function removeRule(entry: MapBinding, index: number): void {
  patch(entry, { conditions: entry.conditions.filter((_, i) => i !== index) });
}

function moveRule(entry: MapBinding, index: number, dir: -1 | 1): void {
  const target = index + dir;
  if (target < 0 || target >= entry.conditions.length) return;
  const next = [...entry.conditions];
  const [item] = next.splice(index, 1);
  next.splice(target, 0, item);
  patch(entry, { conditions: next });
}

/* ------------------------------ 选点 ------------------------------ */

const pickerVisible = ref(false);
const pickerCollectorId = ref("");
/** 待回填的绑定 prop（弹窗开着时切覆盖物也不会写错行） */
const pickingProp = ref("");

function openPicker(entry: MapBinding): void {
  pickingProp.value = entry.prop;
  pickerCollectorId.value = scadaTagCollector(entry.tag) || "";
  pickerVisible.value = true;
}

/** 选点回填：并入点位元信息 + 写入规范 tag */
function onPicked(list: ScadaPickedPoint[]): void {
  const picked = list[0];
  const prop = pickingProp.value;
  pickingProp.value = "";
  const entry = entries.value.find(item => item.prop === prop);
  if (!picked || !entry) return;
  store.upsertPointMeta({
    tag: picked.tag,
    pointName: picked.name || picked.remoteTag,
    dataType: (picked.dataType || "string") as PointDataType,
    unit: picked.unit,
    group: "",
    collectorId: picked.collectorId,
    accessMode: (picked.accessMode || "read") as "read" | "write" | "readwrite"
  });
  patch(entry, { tag: picked.tag });
}
</script>

<style scoped lang="scss">
/* 面板：纵向滚动 */
.map-binding-panel {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  padding: 8px 12px;
  overflow-y: auto;
}

/* 顶部条 */
.mbp-head {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 8px;

  .mbp-title {
    max-width: 150px;
    overflow: hidden;
    font-size: 13px;
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

/* 单个属性卡片 */
.bind-card {
  padding: 8px;
  margin-bottom: 8px;
  background: var(--el-fill-color-blank);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
}

.bind-card-head {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 4px;

  .bind-prop {
    font-size: 13px;
    font-weight: 600;
  }

  .bind-del {
    margin-left: auto;
  }
}

/* 一行表单项 */
.bind-row {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 4px;
}

.bind-label {
  flex: 0 0 54px;
  font-size: 12px;
  color: var(--el-text-color-regular);
  text-align: right;
}

.bind-control {
  flex: 1;
  min-width: 0;
}

.bind-pick {
  flex-shrink: 0;
}

.bind-invalid {
  display: flex;
  gap: 2px;
  align-items: center;
}

.bind-priority {
  width: 72px;
  flex-shrink: 0;
}

/* 条件区 */
.bind-cond {
  padding: 4px 0;
  margin: 4px 0;
  border-top: 1px dashed var(--el-border-color-lighter);
  border-bottom: 1px dashed var(--el-border-color-lighter);
}

.bind-cond-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  color: var(--el-text-color-regular);
}

.bind-hint {
  padding: 2px 0;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.bind-add {
  width: 100%;
}

/* 点位下拉选项 */
.point-option {
  display: flex;
  gap: 8px;
  align-items: center;

  .point-name {
    max-width: 150px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .point-meta {
    margin-left: auto;
    font-size: 11px;
    color: var(--el-text-color-secondary);
  }
}
</style>
