<!--
  日期 2026-12-20
  作者：范范zwf
  作用：【编辑地图】地图设置抽屉：基础信息、底图与配色、中心/缩放、maxBounds、控件、默认事件。
-->
<template>
  <el-drawer v-model="visible" title="地图设置" size="420px" append-to-body>
    <div class="map-settings">
      <!-- ① 基础信息（编码发布后不可改，后端会 409） -->
      <section class="ms-section">
        <div class="ms-caption">基础信息</div>
        <div class="ms-row">
          <label>地图名称</label>
          <el-input
            :model-value="store.scene.mapName"
            size="small"
            maxlength="60"
            @update:model-value="value => store.patchScene({ mapName: String(value ?? '') })"
          />
        </div>
        <div class="ms-row">
          <label>地图编码</label>
          <el-input
            :model-value="store.scene.mapCode"
            size="small"
            maxlength="64"
            :disabled="store.scene.status === 'published'"
            @update:model-value="value => store.patchScene({ mapCode: String(value ?? '') })"
          />
        </div>
        <div class="ms-row">
          <label>所属项目</label>
          <el-input
            :model-value="store.scene.projectName"
            size="small"
            maxlength="60"
            @update:model-value="value => store.patchScene({ projectName: String(value ?? '') })"
          />
        </div>
        <div class="ms-row">
          <label>备注</label>
          <el-input
            :model-value="store.scene.remark"
            size="small"
            maxlength="200"
            @update:model-value="value => store.patchScene({ remark: String(value ?? '') })"
          />
        </div>
      </section>

      <!-- ② 底图 -->
      <section class="ms-section">
        <div class="ms-caption">底图</div>
        <div class="ms-row">
          <label>底图类型</label>
          <el-select
            :model-value="store.scene.baseMapType"
            size="small"
            class="ms-grow"
            @change="value => store.patchScene({ baseMapType: String(value) })"
          >
            <el-option v-for="item in MAP_BASE_TYPES" :key="item.value" :label="item.label" :value="item.value" />
          </el-select>
        </div>
        <div class="ms-hint">
          保存后对运行页生效；编辑器画布需重新载入后切换（天地图 JS API 4.0 不支持配色样式，地图样式字段仅保留兼容）
        </div>
      </section>

      <!-- ③ 默认显示范围（对齐 3D 的默认视角：打开地图与「回到初始视野」都按它定位） -->
      <section class="ms-section">
        <div class="ms-caption">
          <span>默认显示范围</span>
          <el-button link size="small" type="primary" @click="takeDefaultView">以当前视野设为默认</el-button>
        </div>
        <div class="ms-row">
          <label>中心点</label>
          <el-input-number
            :model-value="store.scene.center?.lng ?? 118.796"
            :precision="6"
            :step="0.0001"
            :controls="false"
            size="small"
            class="ms-num"
            @change="value => patchCenter('lng', value)"
          />
          <el-input-number
            :model-value="store.scene.center?.lat ?? 32.058"
            :precision="6"
            :step="0.0001"
            :controls="false"
            size="small"
            class="ms-num"
            @change="value => patchCenter('lat', value)"
          />
        </div>
        <div class="ms-row">
          <label>初始缩放</label>
          <el-input-number
            :model-value="store.scene.initZoom"
            :min="1"
            :max="22"
            :controls="false"
            size="small"
            class="ms-num"
            @change="value => store.patchScene({ initZoom: clampZoom(value, 12) })"
          />
          <el-button link size="small" @click="takeZoom">取当前缩放</el-button>
        </div>
        <div class="ms-row">
          <label>缩放范围</label>
          <el-input-number
            :model-value="store.scene.minZoom"
            :min="1"
            :max="22"
            :controls="false"
            size="small"
            class="ms-num"
            @change="value => store.patchScene({ minZoom: clampZoom(value, 4) })"
          />
          <span class="ms-tilde">~</span>
          <el-input-number
            :model-value="store.scene.maxZoom"
            :min="1"
            :max="22"
            :controls="false"
            size="small"
            class="ms-num"
            @change="value => store.patchScene({ maxZoom: clampZoom(value, 18) })"
          />
        </div>
        <div class="ms-hint">
          打开地图、预览/运行页「回到初始视野」都按它定位；会话内切走标签再回来会保留离开时的视野，刷新后回到这里。
        </div>
      </section>

      <!-- ④ maxBounds：手填或取当前视野，可清空 -->
      <section class="ms-section">
        <div class="ms-caption">
          <span>可视范围 maxBounds</span>
          <el-button link size="small" type="primary" @click="takeViewport">取当前视野</el-button>
          <el-button link size="small" :disabled="!store.scene.maxBounds" @click="clearBounds">清空</el-button>
        </div>
        <div v-if="store.scene.maxBounds" class="ms-bounds">
          <div class="ms-row">
            <label>西 / 南</label>
            <el-input-number
              :model-value="store.scene.maxBounds.west"
              :precision="6"
              :step="0.001"
              :controls="false"
              size="small"
              class="ms-num"
              @change="value => patchBounds('west', value)"
            />
            <el-input-number
              :model-value="store.scene.maxBounds.south"
              :precision="6"
              :step="0.001"
              :controls="false"
              size="small"
              class="ms-num"
              @change="value => patchBounds('south', value)"
            />
          </div>
          <div class="ms-row">
            <label>东 / 北</label>
            <el-input-number
              :model-value="store.scene.maxBounds.east"
              :precision="6"
              :step="0.001"
              :controls="false"
              size="small"
              class="ms-num"
              @change="value => patchBounds('east', value)"
            />
            <el-input-number
              :model-value="store.scene.maxBounds.north"
              :precision="6"
              :step="0.001"
              :controls="false"
              size="small"
              class="ms-num"
              @change="value => patchBounds('north', value)"
            />
          </div>
        </div>
        <div v-else class="ms-hint">未限制：可拖动到任意位置。点「取当前视野」把当前画布范围设为边界。</div>
      </section>

      <!-- ⑤ 控件勾选 -->
      <section class="ms-section">
        <div class="ms-caption">控件</div>
        <div class="ms-checks">
          <el-checkbox :model-value="controls.zoom !== false" @change="value => patchControls({ zoom: !!value })">
            缩放条
          </el-checkbox>
          <el-checkbox :model-value="controls.scale !== false" @change="value => patchControls({ scale: !!value })">
            比例尺
          </el-checkbox>
          <el-checkbox :model-value="controls.mapType !== false" @change="value => patchControls({ mapType: !!value })">
            底图切换
          </el-checkbox>
          <el-checkbox
            :model-value="controls.overview === true"
            @change="value => patchControls({ overview: !!value })"
          >
            缩略图
          </el-checkbox>
        </div>
      </section>

      <!-- ⑥ 运行页默认事件（固定策略，只展示不可改） -->
      <section class="ms-section">
        <div class="ms-caption">运行页默认事件</div>
        <div class="ms-event">moveend / zoomend → 按视野增量拉取覆盖物</div>
        <div class="ms-event">click（空白处）→ 关闭信息窗</div>
        <div class="ms-hint">这些是运行页的固定策略，避免编辑出「拖图不刷新」的地图</div>
      </section>
    </div>
  </el-drawer>
</template>

<script setup lang="ts">
/**
 * 地图设置抽屉：直接读写 store.scene（保存时整行回写）。
 *
 * 「取当前中心 / 取当前缩放 / 取当前视野」通过 props 回调向画布取实时值：
 * 地图配置里存的是初始视野，不是编辑器当前视野，必须由用户显式取一次。
 */
import { computed } from "vue";
import type { MapBounds, MapLngLat, MapSceneConfig } from "../../types";
import { MAP_BASE_TYPES } from "../../types";
import { useMapEditorStore } from "../store";

const visible = defineModel<boolean>({ default: false });

const props = defineProps<{
  /** 画布当前中心 */
  getCenter: () => MapLngLat;
  /** 画布当前缩放 */
  getZoom: () => number;
  /** 画布当前视野（含外扩，用作 maxBounds 偏大一点，保证能拖回） */
  getViewport: () => { minLng: number; minLat: number; maxLng: number; maxLat: number } | null;
}>();

const store = useMapEditorStore();

/** 控件勾选（config.controls） */
const controls = computed<NonNullable<MapSceneConfig["controls"]>>(() => (store.scene.config?.controls ?? {}) as any);

function clampZoom(value: number | undefined | null, fallback: number): number {
  const num = Math.round(Number(value));
  if (!Number.isFinite(num)) return fallback;
  return Math.min(22, Math.max(1, num));
}

function patchCenter(axis: "lng" | "lat", value: number | undefined | null): void {
  const current = store.scene.center ?? { lng: 118.796, lat: 32.058 };
  const next = { ...current, [axis]: Number(value ?? current[axis]) };
  store.patchScene({ center: next });
}

/** 以当前画布视野一次写入默认显示范围（中心 + 缩放），对齐 3D「以当前视角覆盖默认视角」 */
function takeDefaultView(): void {
  const center = props.getCenter();
  store.patchScene({
    center: { lng: Number(center[0].toFixed(6)), lat: Number(center[1].toFixed(6)) },
    initZoom: clampZoom(props.getZoom(), store.scene.initZoom)
  });
}

/** 取当前缩放作为初始缩放 */
function takeZoom(): void {
  store.patchScene({ initZoom: clampZoom(props.getZoom(), store.scene.initZoom) });
}

/** 取当前视野作为 maxBounds（归一化 + 夹到经纬度范围） */
function takeViewport(): void {
  const vp = props.getViewport();
  if (!vp) return;
  const next: MapBounds = {
    west: Math.max(-180, Math.min(vp.minLng, vp.maxLng)),
    south: Math.max(-90, Math.min(vp.minLat, vp.maxLat)),
    east: Math.min(180, Math.max(vp.minLng, vp.maxLng)),
    north: Math.min(90, Math.max(vp.minLat, vp.maxLat))
  };
  store.patchScene({ maxBounds: next });
}

function clearBounds(): void {
  store.patchScene({ maxBounds: null });
}

function patchBounds(key: keyof MapBounds, value: number | undefined | null): void {
  const current = store.scene.maxBounds;
  if (!current) return;
  const next = { ...current, [key]: Number(value ?? current[key]) };
  store.patchScene({ maxBounds: next });
}

function patchControls(patch: NonNullable<MapSceneConfig["controls"]>): void {
  const config = { ...(store.scene.config ?? {}) };
  config.controls = { ...(config.controls ?? {}), ...patch };
  store.patchScene({ config });
}
</script>

<style scoped lang="scss">
.map-settings {
  padding-bottom: 16px;
}

.ms-section {
  padding: 8px 0 10px;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.ms-caption {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 8px;
  font-size: 13px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.ms-row {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 6px;

  > label {
    flex: 0 0 72px;
    font-size: 12px;
    color: var(--el-text-color-regular);
    text-align: right;
  }
}

.ms-grow {
  flex: 1;
  min-width: 0;
}

.ms-num {
  width: 110px;
  flex-shrink: 0;
}

.ms-tilde {
  color: var(--el-text-color-secondary);
}

.ms-hint {
  font-size: 11px;
  line-height: 1.6;
  color: var(--el-text-color-secondary);
}

.ms-checks {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
}

.ms-event {
  padding: 3px 0;
  font-size: 12px;
  color: var(--el-text-color-regular);
}
</style>
