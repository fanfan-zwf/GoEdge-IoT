<!--
  日期 2026-12-20
  作者：范范zwf
  作用：【编辑地图】右侧属性面板：基础信息、几何、样式、图标/文本、事件与信息窗。
  所有修改通过 patch 事件上抛，由页面写回 store 并重建覆盖物实例。
-->
<template>
  <div v-if="overlay" class="overlay-props">
    <!-- ① 基础：名称 / 分组 / 备注 / 排序 / 显隐 -->
    <section class="op-section">
      <div class="op-caption">
        <span>基础</span>
        <el-tag size="small" effect="plain">{{ overlay.overlayKey }}</el-tag>
        <el-button link size="small" type="primary" @click="emit('focus')">定位</el-button>
      </div>
      <div class="op-row">
        <label>名称</label>
        <el-input
          :model-value="overlay.overlayName"
          size="small"
          maxlength="60"
          @update:model-value="value => emit('patch', { overlayName: String(value ?? '') })"
        />
      </div>
      <div class="op-row">
        <label>分组</label>
        <el-input
          :model-value="overlay.groupName"
          size="small"
          maxlength="64"
          placeholder="同组在左侧折叠展示"
          @update:model-value="value => emit('patch', { groupName: String(value ?? '') })"
        />
      </div>
      <div class="op-row">
        <label>显隐</label>
        <el-switch
          :model-value="overlay.visible !== false"
          size="small"
          @change="value => emit('patch', { visible: !!value })"
        />
        <span class="op-hint">关掉后运行期也不显示（数据仍保留）</span>
      </div>
      <div class="op-row">
        <label>备注</label>
        <el-input
          :model-value="overlay.remark"
          size="small"
          maxlength="200"
          @update:model-value="value => emit('patch', { remark: String(value ?? '') })"
        />
      </div>
      <!-- 缩放门槛：运行页按当前缩放与 displayZoom 做一级滞回 -->
      <div class="op-row">
        <label>显示门槛</label>
        <el-input-number
          :model-value="overlay.displayZoom"
          :min="0"
          :max="22"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => emit('patch', { displayZoom: clampZoom(value) })"
        />
        <span class="op-hint">缩放 ≥ 该级才显示（0=全程）</span>
      </div>
      <div class="op-row">
        <label>缩放范围</label>
        <el-input-number
          :model-value="overlay.minZoom"
          :min="0"
          :max="22"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => emit('patch', { minZoom: clampZoom(value) })"
        />
        <span class="op-tilde">~</span>
        <el-input-number
          :model-value="overlay.maxZoom"
          :min="0"
          :max="22"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => emit('patch', { maxZoom: clampZoom(value) })"
        />
      </div>
    </section>

    <!-- ② 几何：按类型给不同的坐标编辑器（拖拽/节点编辑在画布上做） -->
    <section class="op-section">
      <div class="op-caption">
        <span>几何</span>
        <el-tag size="small" type="info" effect="plain">{{ MAP_OVERLAY_LABEL[overlay.overlayType] }}</el-tag>
      </div>

      <!-- 点类：单坐标 -->
      <template
        v-if="overlay.overlayType === 'Marker' || overlay.overlayType === 'Label' || overlay.overlayType === 'Image'"
      >
        <div class="op-row">
          <label>经纬度</label>
          <el-input-number
            :model-value="point[0]"
            :precision="6"
            :step="0.0001"
            :controls="false"
            size="small"
            class="op-num"
            @change="value => updatePoint(0, value)"
          />
          <el-input-number
            :model-value="point[1]"
            :precision="6"
            :step="0.0001"
            :controls="false"
            size="small"
            class="op-num"
            @change="value => updatePoint(1, value)"
          />
        </div>
      </template>

      <!-- 线/面：顶点表格（画布上开节点编辑更直观，这里用于精修） -->
      <template v-else-if="overlay.overlayType === 'Polyline' || overlay.overlayType === 'Polygon'">
        <div class="op-hint block">画布上可拖动节点精修；下面按序号微调：</div>
        <div v-for="(item, index) in points" :key="index" class="op-row">
          <label class="op-index">{{ index + 1 }}</label>
          <el-input-number
            :model-value="item[0]"
            :precision="6"
            :step="0.0001"
            :controls="false"
            size="small"
            class="op-num"
            @change="value => updateVertex(index, 0, value)"
          />
          <el-input-number
            :model-value="item[1]"
            :precision="6"
            :step="0.0001"
            :controls="false"
            size="small"
            class="op-num"
            @change="value => updateVertex(index, 1, value)"
          />
          <el-button link size="small" type="danger" @click="removeVertex(index)">删</el-button>
        </div>
        <div class="op-row">
          <el-button size="small" :disabled="!points.length" @click="appendVertex">追加顶点</el-button>
          <span class="op-hint">{{ overlay.overlayType === "Polygon" ? "至少 3 个点" : "至少 2 个点" }}</span>
        </div>
      </template>

      <!-- 圆：圆心 + 半径 -->
      <template v-else-if="overlay.overlayType === 'Circle'">
        <div class="op-row">
          <label>圆心</label>
          <el-input-number
            :model-value="circleCenter[0]"
            :precision="6"
            :step="0.0001"
            :controls="false"
            size="small"
            class="op-num"
            @change="value => updateCircleCenter(0, value)"
          />
          <el-input-number
            :model-value="circleCenter[1]"
            :precision="6"
            :step="0.0001"
            :controls="false"
            size="small"
            class="op-num"
            @change="value => updateCircleCenter(1, value)"
          />
        </div>
        <div class="op-row">
          <label>半径</label>
          <el-input-number
            :model-value="circleRadius"
            :min="1"
            :step="10"
            :controls="false"
            size="small"
            class="op-num"
            @change="updateCircleRadius"
          />
          <span class="op-hint">单位：米</span>
        </div>
      </template>

      <!-- 图片覆盖：bounds 四至 -->
      <template v-else>
        <div class="op-row">
          <label>西 / 南</label>
          <el-input-number
            :model-value="bounds.west"
            :precision="6"
            :step="0.0001"
            :controls="false"
            size="small"
            class="op-num"
            @change="value => updateBounds('west', value)"
          />
          <el-input-number
            :model-value="bounds.south"
            :precision="6"
            :step="0.0001"
            :controls="false"
            size="small"
            class="op-num"
            @change="value => updateBounds('south', value)"
          />
        </div>
        <div class="op-row">
          <label>东 / 北</label>
          <el-input-number
            :model-value="bounds.east"
            :precision="6"
            :step="0.0001"
            :controls="false"
            size="small"
            class="op-num"
            @change="value => updateBounds('east', value)"
          />
          <el-input-number
            :model-value="bounds.north"
            :precision="6"
            :step="0.0001"
            :controls="false"
            size="small"
            class="op-num"
            @change="value => updateBounds('north', value)"
          />
        </div>
        <div class="op-hint block">也可以在画布上用「图片覆盖」工具两点框选</div>
      </template>
    </section>

    <!-- ③ 样式：线/面/圆的颜色线宽与透明度 -->
    <section v-if="showStyle" class="op-section">
      <div class="op-caption"><span>样式</span></div>
      <div class="op-row">
        <label>{{ isFill ? "描边色" : "线色" }}</label>
        <el-color-picker
          :model-value="style.color"
          size="small"
          @change="value => patchStyle({ color: value || '' })"
        />
        <label class="op-label-inline">线宽</label>
        <el-input-number
          :model-value="style.weight"
          :min="1"
          :max="32"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchStyle({ weight: Math.max(1, Number(value ?? 1)) })"
        />
      </div>
      <div class="op-row">
        <label>线型</label>
        <el-select
          :model-value="style.lineStyle || 'solid'"
          size="small"
          class="op-select"
          @change="value => patchStyle({ lineStyle: value as 'solid' | 'dashed' })"
        >
          <el-option label="实线" value="solid" />
          <el-option label="虚线" value="dashed" />
        </el-select>
        <label class="op-label-inline">透明度</label>
        <el-input-number
          :model-value="style.opacity ?? 1"
          :min="0"
          :max="1"
          :step="0.1"
          :precision="2"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchStyle({ opacity: clamp01(value) })"
        />
      </div>
      <template v-if="isFill">
        <div class="op-row">
          <label>填充色</label>
          <el-color-picker
            :model-value="style.fillColor"
            size="small"
            @change="value => patchStyle({ fillColor: value || '' })"
          />
          <label class="op-label-inline">填充透明</label>
          <el-input-number
            :model-value="style.fillOpacity ?? 0.25"
            :min="0"
            :max="1"
            :step="0.05"
            :precision="2"
            :controls="false"
            size="small"
            class="op-num"
            @change="value => patchStyle({ fillOpacity: clamp01(value) })"
          />
        </div>
      </template>
    </section>

    <!-- ④ 图标（Marker）：媒体库选图 + 尺寸/锚点 -->
    <section v-if="overlay.overlayType === 'Marker'" class="op-section">
      <div class="op-caption"><span>图标</span></div>
      <div class="op-row">
        <label>图标</label>
        <el-input :model-value="icon.iconUrl || ''" size="small" placeholder="媒体库图片或外链" readonly />
        <el-button size="small" @click="pickerKind = 'icon'">选择</el-button>
      </div>
      <div v-if="iconPreview" class="op-preview">
        <img :src="iconPreview" alt="图标预览" />
      </div>
      <div class="op-row">
        <label>尺寸</label>
        <el-input-number
          :model-value="icon.iconSize?.[0] ?? 32"
          :min="1"
          :max="256"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchIconSize(0, value)"
        />
        <el-input-number
          :model-value="icon.iconSize?.[1] ?? 32"
          :min="1"
          :max="256"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchIconSize(1, value)"
        />
      </div>
      <div class="op-row">
        <label>锚点</label>
        <el-input-number
          :model-value="icon.iconAnchor?.[0] ?? 16"
          :min="-128"
          :max="256"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchIconAnchor(0, value)"
        />
        <el-input-number
          :model-value="icon.iconAnchor?.[1] ?? 32"
          :min="-128"
          :max="256"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchIconAnchor(1, value)"
        />
        <span class="op-hint">尖端对准坐标</span>
      </div>
    </section>

    <!-- ⑤ 图片（Image）：媒体库选图 + 尺寸/锚点，imageUrl 可绑定变量切换 -->
    <section v-if="overlay.overlayType === 'Image'" class="op-section">
      <div class="op-caption"><span>图片</span></div>
      <div class="op-row">
        <label>图片</label>
        <el-input :model-value="options.imageUrl || ''" size="small" placeholder="媒体库图片或外链" readonly />
        <el-button size="small" @click="pickerKind = 'imageIcon'">选择</el-button>
      </div>
      <div v-if="imagePreview" class="op-preview">
        <img :src="imagePreview" alt="图片预览" />
      </div>
      <div class="op-row">
        <label>尺寸</label>
        <el-input-number
          :model-value="options.imageSize?.[0] ?? 48"
          :min="1"
          :max="512"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchImageSize(0, value)"
        />
        <el-input-number
          :model-value="options.imageSize?.[1] ?? 48"
          :min="1"
          :max="512"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchImageSize(1, value)"
        />
      </div>
      <div class="op-row">
        <label>锚点</label>
        <el-input-number
          :model-value="options.imageAnchor?.[0] ?? 24"
          :min="-256"
          :max="512"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchImageAnchor(0, value)"
        />
        <el-input-number
          :model-value="options.imageAnchor?.[1] ?? 48"
          :min="-256"
          :max="512"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchImageAnchor(1, value)"
        />
        <span class="op-hint">锚点对准坐标</span>
      </div>
      <div class="op-row">
        <label>透明度</label>
        <el-input-number
          :model-value="options.opacity ?? 1"
          :min="0"
          :max="1"
          :step="0.1"
          :precision="2"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchOptions({ opacity: clamp01(value) })"
        />
        <label class="op-label-inline">层级</label>
        <el-input-number
          :model-value="options.zIndexOffset ?? 0"
          :min="-9999"
          :max="9999"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchOptions({ zIndexOffset: Math.round(numOf(value, options.zIndexOffset ?? 0)) })"
        />
      </div>
      <div class="op-hint block">绑定 imageUrl 后可随变量切图（媒体库图片走 302 预签名下载）</div>
    </section>

    <!-- ⑥ 文本（Label） -->
    <section v-if="overlay.overlayType === 'Label'" class="op-section">
      <div class="op-caption"><span>文本</span></div>
      <div class="op-row">
        <label>内容</label>
        <el-input
          :model-value="options.text || ''"
          size="small"
          maxlength="200"
          placeholder="静态文本；绑定 label 属性后由数据驱动"
          @update:model-value="value => patchOptions({ text: String(value ?? '') })"
        />
      </div>
      <div class="op-row">
        <label>偏移</label>
        <el-input-number
          :model-value="options.offset?.[0] ?? 0"
          :min="-500"
          :max="500"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchLabelOffset(0, value)"
        />
        <el-input-number
          :model-value="options.offset?.[1] ?? -16"
          :min="-500"
          :max="500"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchLabelOffset(1, value)"
        />
      </div>
      <div class="op-row">
        <label>字号/字色</label>
        <el-input-number
          :model-value="options.fontSize ?? 14"
          :min="8"
          :max="72"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchOptions({ fontSize: Number(value ?? 14) })"
        />
        <el-color-picker
          :model-value="options.fontColor || '#333333'"
          size="small"
          @change="value => patchOptions({ fontColor: value || '#333333' })"
        />
      </div>
      <div class="op-row">
        <label>背景色</label>
        <el-color-picker
          :model-value="options.backgroundColor || ''"
          size="small"
          show-alpha
          @change="value => patchOptions({ backgroundColor: value || '' })"
        />
        <label class="op-label-inline">边框</label>
        <el-input-number
          :model-value="options.borderLine ?? 0"
          :min="0"
          :max="16"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchOptions({ borderLine: Number(value ?? 0) })"
        />
        <el-color-picker
          :model-value="options.borderColor || '#ffffff'"
          size="small"
          @change="value => patchOptions({ borderColor: value || '#ffffff' })"
        />
      </div>
    </section>

    <!-- ⑦ 图片覆盖（ImageOverlay）：媒体库选图 + 预览 -->
    <section v-if="overlay.overlayType === 'ImageOverlay'" class="op-section">
      <div class="op-caption"><span>图片</span></div>
      <div class="op-row">
        <label>图片</label>
        <el-input :model-value="options.imageUrl || ''" size="small" placeholder="媒体库图片或外链" readonly />
        <el-button size="small" @click="pickerKind = 'image'">选择</el-button>
      </div>
      <div v-if="imagePreview" class="op-preview">
        <img :src="imagePreview" alt="图片预览" />
      </div>
      <div class="op-row">
        <label>透明度</label>
        <el-input-number
          :model-value="options.opacity ?? 1"
          :min="0"
          :max="1"
          :step="0.1"
          :precision="2"
          :controls="false"
          size="small"
          class="op-num"
          @change="value => patchOptions({ opacity: clamp01(value) })"
        />
      </div>
    </section>

    <!-- ⑧ 事件与信息窗：点击动作（无 / 打开新画面 / 打开画面 / 弹窗画面）+ 悬停光标 + 窗内容 -->
    <section class="op-section">
      <div class="op-caption"><span>事件与信息窗</span></div>
      <div class="op-row">
        <label>点击</label>
        <el-select :model-value="clickAction" size="small" class="op-select" @change="onActionChange">
          <el-option label="无动作" value="none" />
          <el-option label="打开新画面" value="openNew" />
          <el-option label="打开画面" value="open" />
          <el-option label="弹窗画面" value="popup" />
        </el-select>
        <label class="op-label-inline">悬停光标</label>
        <el-select
          :model-value="overlay.events?.hoverCursor || ''"
          size="small"
          class="op-cursor"
          filterable
          allow-create
          clearable
          default-first-option
          placeholder="默认"
          @change="value => patchEvents({ hoverCursor: String(value ?? '') })"
        >
          <el-option v-for="item in HOVER_CURSORS" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>
      </div>

      <!-- 打开/弹窗目标：目标类型 + 目标页面（2D/3D 共用 scene 编码，地图独立 mapCode） -->
      <template v-if="showTarget">
        <div class="op-row">
          <label>目标类型</label>
          <el-select :model-value="targetType" size="small" class="op-select" @change="onTargetTypeChange">
            <el-option v-for="item in targetTypeOptions" :key="item.value" :label="item.label" :value="item.value" />
          </el-select>
        </div>
        <div class="op-row">
          <label>目标页面</label>
          <el-select
            :model-value="overlay.events?.targetCode || ''"
            size="small"
            class="op-grow"
            filterable
            allow-create
            default-first-option
            :loading="targetsLoading"
            :placeholder="targetPlaceholder"
            @change="value => patchEvents({ targetCode: String(value ?? '') })"
            @visible-change="visible => visible && ensureTargets()"
          >
            <el-option
              v-for="item in targetOptions"
              :key="item.code"
              :label="item.name || item.code"
              :value="item.code"
            >
              <div class="op-target-option">
                <span class="op-target-name">{{ item.name || item.code }}</span>
                <span class="op-target-meta">{{ item.code }} · {{ item.meta }}</span>
              </div>
            </el-option>
          </el-select>
        </div>
        <!-- 弹窗不传 focus：openScadaPopup 只认画面内容，不支持节点定位 -->
        <div v-if="targetType === '3d' && clickAction !== 'popup'" class="op-row">
          <label>3D 定位</label>
          <el-input
            :model-value="overlay.events?.focus || ''"
            size="small"
            maxlength="64"
            placeholder="目标 3D 画面里要定位的节点 ID（可空）"
            @update:model-value="value => patchEvents({ focus: String(value ?? '') })"
          />
        </div>
        <div class="op-hint block">
          {{ targetsFailed ? "目标列表加载失败，可直接输入编码；运行态要求目标已发布。" : actionHint }}
        </div>
      </template>

      <!-- 信息窗不再是一个动作：窗内容有值时，点击先按原格式弹信息窗，再执行上面的动作 -->
      <div class="op-row">
        <label>窗标题</label>
        <el-input
          :model-value="overlay.infoWindow?.title || ''"
          size="small"
          maxlength="100"
          @update:model-value="value => patchInfoWindow({ title: String(value ?? '') })"
        />
      </div>
      <div class="op-row align-top">
        <label>窗内容</label>
        <el-input
          :model-value="overlay.infoWindow?.content || ''"
          type="textarea"
          :rows="3"
          size="small"
          maxlength="500"
          placeholder="支持 {TAG} 占位：运行期换成点位当前值，例如 出水流量 {[c1]/净水站/流量}"
          @update:model-value="value => patchInfoWindow({ content: String(value ?? '') })"
        />
      </div>
      <div class="op-hint block">
        窗内容有值时，点击会先以信息窗弹出（{TAG} 换成实时值），再执行上面的打开/弹窗动作。
      </div>
    </section>

    <!-- 媒体库选图弹窗：只回传 key，落库地址统一走 mediaStoredHref。
         MediaPicker 的开关是 defineModel<boolean>()（默认 v-model），这里必须用 v-model 绑定；
         写成 v-model:visible 会绑到不存在的 prop 上，点「选择」弹窗永远不会出现。 -->
    <MediaPicker v-model="pickerVisible" @select="onMediaPicked" />
  </div>

  <el-empty v-else :image-size="48" description="在左侧选择或画布上点击一个覆盖物" />
</template>

<script setup lang="ts">
/**
 * 覆盖物属性面板。
 *
 * 数据流：面板只发 patch（浅合并），由 edit/index.vue 写 store 并调 canvas.applyOverlay 重建实例。
 * 这样「输入框连续键入」与「天地图实例重建」解耦：重建失败不会回滚用户输入，只在问题抽屉里记一条。
 */
import { computed, ref, watch } from "vue";
import { mapApi, scadaApi } from "@/api/config";
import type {
  MapBounds,
  MapEventTargetType,
  MapLngLat,
  MapOverlay,
  MapOverlayEvents,
  MapOverlayIcon,
  MapOverlayInfoWindow,
  MapOverlayOptions,
  MapOverlayStyle
} from "../../types";
import { MAP_OVERLAY_LABEL } from "../../types";
import { mediaKeyOf, mediaStoredHref, loadMediaUrl } from "../../../utils/media-url";
import MediaPicker from "../../../edit/components/MediaPicker.vue";

const props = defineProps<{ overlay: MapOverlay | null }>();

const emit = defineEmits<{
  patch: [patch: Partial<MapOverlay>];
  focus: [];
}>();

/* ------------------------------ 几何 ------------------------------ */

/** 点类几何（Marker/Label/Image）：容错成 [lng,lat] */
const point = computed<MapLngLat>(() => {
  const geom = props.overlay?.geom;
  if (Array.isArray(geom) && geom.length >= 2) return [Number(geom[0]) || 0, Number(geom[1]) || 0];
  return [118.796, 32.058];
});

/** 线/面顶点（容错成 [lng,lat][]） */
const points = computed<MapLngLat[]>(() => {
  const geom = props.overlay?.geom;
  if (!Array.isArray(geom)) return [];
  return geom
    .filter((item: any) => Array.isArray(item) && item.length >= 2)
    .map((item: any) => [Number(item[0]) || 0, Number(item[1]) || 0] as MapLngLat);
});

/** 圆心 */
const circleCenter = computed<MapLngLat>(() => {
  const center = props.overlay?.geom?.center;
  if (Array.isArray(center) && center.length >= 2) return [Number(center[0]) || 0, Number(center[1]) || 0];
  return [118.796, 32.058];
});

/** 圆半径（米） */
const circleRadius = computed(() => Math.max(1, Number(props.overlay?.geom?.radius ?? 100)));

/** 图片覆盖范围 */
const bounds = computed<MapBounds>(() => {
  const raw = props.overlay?.geom?.bounds;
  if (Array.isArray(raw) && raw.length >= 2) {
    return {
      west: Number(raw[0]?.[0]) || 0,
      south: Number(raw[0]?.[1]) || 0,
      east: Number(raw[1]?.[0]) || 0,
      north: Number(raw[1]?.[1]) || 0
    };
  }
  return { west: 0, south: 0, east: 0, north: 0 };
});

/** 数字兜底：输入框清空时保留原值（几何不能是 null） */
function numOf(value: number | undefined | null, fallback = 0): number {
  const num = Number(value);
  return Number.isFinite(num) ? num : fallback;
}

function updatePoint(index: 0 | 1, value: number | undefined | null): void {
  if (!props.overlay) return;
  const next: MapLngLat = [point.value[0], point.value[1]];
  next[index] = numOf(value, next[index]);
  emit("patch", { geom: next, lng: next[0], lat: next[1] });
}

function updateVertex(index: number, axis: 0 | 1, value: number | undefined | null): void {
  const list = points.value.map(item => [...item] as MapLngLat);
  if (!list[index]) return;
  list[index][axis] = numOf(value, list[index][axis]);
  emit("patch", { geom: list });
}

function removeVertex(index: number): void {
  const list = points.value.filter((_, i) => i !== index);
  emit("patch", { geom: list });
}

/** 追加顶点：以最后一个顶点为基准偏移一点（避免完全重合导致面积为 0） */
function appendVertex(): void {
  const list = points.value.map(item => [...item] as MapLngLat);
  const last = list[list.length - 1] ?? [118.796, 32.058];
  list.push([last[0] + 0.001, last[1] + 0.001]);
  emit("patch", { geom: list });
}

function updateCircleCenter(index: 0 | 1, value: number | undefined | null): void {
  const next: MapLngLat = [circleCenter.value[0], circleCenter.value[1]];
  next[index] = numOf(value, next[index]);
  emit("patch", { geom: { center: next, radius: circleRadius.value } });
}

function updateCircleRadius(value: number | undefined | null): void {
  const radius = Math.max(1, Math.round(numOf(value, circleRadius.value)));
  emit("patch", { geom: { center: circleCenter.value, radius } });
}

function updateBounds(key: "west" | "south" | "east" | "north", value: number | undefined | null): void {
  const next = { ...bounds.value };
  next[key] = numOf(value, next[key]);
  // 归一化：西<东、南<北（后端也会归一化，这里先保证预览正确）
  const normalized: MapBounds = {
    west: Math.min(next.west, next.east),
    south: Math.min(next.south, next.north),
    east: Math.max(next.west, next.east),
    north: Math.max(next.south, next.north)
  };
  emit("patch", {
    geom: {
      bounds: [
        [normalized.west, normalized.south],
        [normalized.east, normalized.north]
      ]
    }
  });
}

/* ------------------------------ 样式/图标/文本 ------------------------------ */

/** 当前类型是否有线面样式 */
const showStyle = computed(() => {
  const type = props.overlay?.overlayType;
  return type === "Polyline" || type === "Polygon" || type === "Circle";
});

/** 是否面（有填充） */
const isFill = computed(() => props.overlay?.overlayType === "Polygon" || props.overlay?.overlayType === "Circle");

const style = computed<MapOverlayStyle>(() => props.overlay?.style ?? {});
const icon = computed<MapOverlayIcon>(() => props.overlay?.icon ?? { iconSize: [32, 32], iconAnchor: [16, 32] });
const options = computed<MapOverlayOptions>(() => props.overlay?.options ?? {});

function clamp01(value: number | undefined | null): number {
  const num = Number(value);
  if (!Number.isFinite(num)) return 0;
  return Math.min(1, Math.max(0, num));
}

function clampZoom(value: number | undefined | null): number {
  const num = Math.round(Number(value));
  if (!Number.isFinite(num)) return 0;
  return Math.min(22, Math.max(0, num));
}

function patchStyle(patch: Partial<MapOverlayStyle>): void {
  emit("patch", { style: { ...style.value, ...patch } });
}

function patchOptions(patch: Partial<MapOverlayOptions>): void {
  emit("patch", { options: { ...options.value, ...patch } });
}

function patchEvents(patch: Partial<MapOverlayEvents>): void {
  emit("patch", { events: { ...(props.overlay?.events ?? {}), ...patch } });
}

function patchInfoWindow(patch: Partial<MapOverlayInfoWindow>): void {
  emit("patch", { infoWindow: { ...(props.overlay?.infoWindow ?? {}), ...patch } });
}

/* --------------------------- 事件跳转目标 --------------------------- */

/** 常用悬停光标（allow-create 可输入任意 CSS cursor 值） */
const HOVER_CURSORS = [
  { label: "手型 pointer", value: "pointer" },
  { label: "十字 crosshair", value: "crosshair" },
  { label: "移动 move", value: "move" },
  { label: "帮助 help", value: "help" },
  { label: "等待 wait", value: "wait" },
  { label: "抓取 grab", value: "grab" },
  { label: "放大 zoom-in", value: "zoom-in" },
  { label: "缩小 zoom-out", value: "zoom-out" },
  { label: "禁止 not-allowed", value: "not-allowed" }
] as const;

/** 点击动作（UI 概念，落库时映射到 events.click + openMode；信息窗由窗内容独立触发，不算动作） */
type ClickActionKey = "none" | "openNew" | "open" | "popup";

/** 当前点击动作：openScreen 按 openMode 拆成「打开新画面（新标签）/ 打开画面（本标签）」 */
const clickAction = computed<ClickActionKey>(() => {
  const ev = props.overlay?.events;
  if (ev?.click === "popupPanel") return "popup";
  if (ev?.click === "openScreen") return ev.openMode === "global" ? "openNew" : "open";
  return "none";
});

/** 是否展示目标配置区（打开新画面/打开画面/弹窗画面） */
const showTarget = computed(
  () => clickAction.value === "openNew" || clickAction.value === "open" || clickAction.value === "popup"
);

/** 当前跳转目标类型（未配置按 2d） */
const targetType = computed<MapEventTargetType>(() => props.overlay?.events?.targetType ?? "2d");

/** 目标类型下拉：弹窗只支持 2D/3D 画面，地图没有可弹的画面正文 */
const targetTypeOptions = computed<Array<{ label: string; value: MapEventTargetType }>>(() => {
  const list: Array<{ label: string; value: MapEventTargetType }> = [
    { label: "2D 画面", value: "2d" },
    { label: "3D 画面", value: "3d" }
  ];
  if (clickAction.value !== "popup") list.push({ label: "地图", value: "map" });
  return list;
});

/** 下拉选项 */
interface TargetOption {
  code: string;
  name: string;
  meta: string;
}

/** 画面 / 地图候选（懒加载一次，失败允许手输编码） */
const targetScenes = ref<
  Array<{ sceneCode: string; sceneName: string; sceneType: string; status: string; versionNo: number }>
>([]);
const targetMaps = ref<Array<{ mapCode: string; mapName: string; status: string }>>([]);
const targetsLoading = ref(false);
const targetsFailed = ref(false);

/** 状态 → 短标签：已发布显示版本号，其余草稿/下线 */
function targetStatusText(status: string, versionNo = 0): string {
  if (status === "published") return versionNo > 0 ? `v${versionNo}` : "已发布";
  if (status === "offline") return "已下线";
  return "草稿";
}

/**
 * 当前目标类型的候选列表。
 * 2D/3D 共用 scene_code，按 scene_type 分：3d 单独，其余（2d/hybrid/老数据）归 2D；
 * 地图是独立的 map_code 空间。
 */
const targetOptions = computed<TargetOption[]>(() => {
  if (targetType.value === "map") {
    return targetMaps.value.map(item => ({
      code: item.mapCode,
      name: item.mapName,
      meta: targetStatusText(item.status)
    }));
  }
  const want3d = targetType.value === "3d";
  return targetScenes.value
    .filter(item => (item.sceneType === "3d") === want3d)
    .map(item => ({ code: item.sceneCode, name: item.sceneName, meta: targetStatusText(item.status, item.versionNo) }));
});

const targetPlaceholder = computed(() => (targetType.value === "map" ? "选择地图或输入编码" : "选择画面或输入编码"));

/** 动作说明：三种动作在不同页面语义不同，直接写清避免误解 */
const actionHint = computed(() => {
  if (clickAction.value === "popup")
    return "弹窗画面：在当前页叠一层画面弹窗（最多 3 层，2D/3D 都支持）；预览态读草稿，运行态要求目标已发布。";
  if (clickAction.value === "openNew")
    return "打开新画面：预览页新开一条框架标签（保留当前地图标签）；运行页是单例标签，与「打开画面」等价。";
  return "打开画面：原地换成目标页面，标签条目同步替换；预览态跳预览路由，运行态跳已发布页面。";
});

/** 拉取候选列表：编辑期允许选草稿，是否已发布在选项后提示，运行期由目标页面自己拦 */
async function loadTargets(): Promise<void> {
  if (targetsLoading.value) return;
  targetsLoading.value = true;
  targetsFailed.value = false;
  try {
    const [sceneRes, mapRes] = await Promise.all([
      scadaApi.scene.list({ page: 0, pageSize: 0 }),
      mapApi.list({ page: 0, pageSize: 0 })
    ]);
    targetScenes.value = Array.isArray((sceneRes as any)?.Data?.list) ? (sceneRes as any).Data.list : [];
    targetMaps.value = Array.isArray((mapRes as any)?.Data?.list) ? (mapRes as any).Data.list : [];
  } catch {
    targetScenes.value = [];
    targetMaps.value = [];
    targetsFailed.value = true;
  } finally {
    targetsLoading.value = false;
  }
}

/** 懒加载：切到打开/弹窗动作或展开目标下拉时才拉 */
function ensureTargets(): void {
  if (targetsLoading.value || targetScenes.value.length || targetMaps.value.length) return;
  void loadTargets();
}

/** 点击动作切换：动作决定 click/openMode，「打开/弹窗」时补默认目标类型并拉起候选列表 */
function onActionChange(value: unknown): void {
  const action = (value === "openNew" || value === "open" || value === "popup" ? value : "none") as ClickActionKey;
  const patch: Partial<MapOverlayEvents> = {};
  if (action === "openNew") {
    patch.click = "openScreen";
    patch.openMode = "global";
  } else if (action === "open") {
    patch.click = "openScreen";
    patch.openMode = "self";
  } else if (action === "popup") {
    patch.click = "popupPanel";
  } else {
    patch.click = "none";
  }

  if (action === "openNew" || action === "open" || action === "popup") {
    if (!props.overlay?.events?.targetType) patch.targetType = "2d";
    // 弹窗不支持地图目标：历史若配了地图，切到弹窗时回到 2D
    if (action === "popup" && props.overlay?.events?.targetType === "map") {
      patch.targetType = "2d";
      patch.targetCode = "";
    }
    ensureTargets();
  }
  patchEvents(patch);
}

/** 目标类型切换：三种目标编码空间不同（2D/3D 共用 scene_code，地图是 map_code），旧编码必然无效 */
function onTargetTypeChange(value: unknown): void {
  const next: MapEventTargetType = value === "3d" || value === "map" ? value : "2d";
  if (next === targetType.value) return;
  patchEvents({ targetType: next, targetCode: "" });
}

// 刷新后回显：已配置打开/弹窗动作的覆盖物选中时就把候选拉回来，否则下拉只显示原始编码
watch(
  () => [props.overlay?.overlayKey, clickAction.value] as const,
  () => {
    if (showTarget.value) ensureTargets();
  },
  { immediate: true }
);

function patchIcon(patch: Partial<MapOverlayIcon>): void {
  emit("patch", { icon: { ...icon.value, ...patch } });
}

function patchIconSize(index: 0 | 1, value: number | undefined | null): void {
  const size: [number, number] = [icon.value.iconSize?.[0] ?? 32, icon.value.iconSize?.[1] ?? 32];
  size[index] = Math.max(1, Math.round(numOf(value, size[index])));
  patchIcon({ iconSize: size });
}

function patchIconAnchor(index: 0 | 1, value: number | undefined | null): void {
  const anchor: [number, number] = [icon.value.iconAnchor?.[0] ?? 16, icon.value.iconAnchor?.[1] ?? 32];
  anchor[index] = Math.round(numOf(value, anchor[index]));
  patchIcon({ iconAnchor: anchor });
}

function patchLabelOffset(index: 0 | 1, value: number | undefined | null): void {
  const offset: [number, number] = [options.value.offset?.[0] ?? 0, options.value.offset?.[1] ?? -16];
  offset[index] = Math.round(numOf(value, offset[index]));
  patchOptions({ offset });
}

/** Image 图片尺寸（options.imageSize） */
function patchImageSize(index: 0 | 1, value: number | undefined | null): void {
  const size: [number, number] = [options.value.imageSize?.[0] ?? 48, options.value.imageSize?.[1] ?? 48];
  size[index] = Math.max(1, Math.round(numOf(value, size[index])));
  patchOptions({ imageSize: size });
}

/** Image 图片锚点（options.imageAnchor） */
function patchImageAnchor(index: 0 | 1, value: number | undefined | null): void {
  const anchor: [number, number] = [options.value.imageAnchor?.[0] ?? 24, options.value.imageAnchor?.[1] ?? 48];
  anchor[index] = Math.round(numOf(value, anchor[index]));
  patchOptions({ imageAnchor: anchor });
}

/* ------------------------------ 图片选择与预览 ------------------------------ */

/** 选图目标：Marker 图标 / Image 图片 / ImageOverlay 覆盖图 */
const pickerKind = ref<"" | "icon" | "imageIcon" | "image">("");
const pickerVisible = computed({
  get: () => pickerKind.value !== "",
  set: (value: boolean) => {
    if (!value) pickerKind.value = "";
  }
});

/** 选中的媒体库 key → 落库地址 */
function onMediaPicked(key: string): void {
  const href = mediaStoredHref(key);
  if (pickerKind.value === "icon") patchIcon({ iconUrl: href });
  else if (pickerKind.value === "imageIcon") patchOptions({ imageUrl: href });
  else if (pickerKind.value === "image") patchOptions({ imageUrl: href });
  pickerKind.value = "";
}

/** 预览地址：媒体库 key 走 blob，外链直接用 */
const iconPreview = ref("");
const imagePreview = ref("");

async function resolvePreview(href: string | undefined): Promise<string> {
  const value = String(href ?? "").trim();
  if (!value) return "";
  const key = mediaKeyOf(value);
  if (!key) return value.startsWith("data:") || /^https?:\/\//i.test(value) || value.startsWith("/") ? value : "";
  try {
    return await loadMediaUrl(key);
  } catch {
    return "";
  }
}

watch(
  () => [props.overlay?.overlayKey, icon.value.iconUrl, options.value.imageUrl] as const,
  async () => {
    iconPreview.value = await resolvePreview(icon.value.iconUrl);
    imagePreview.value = await resolvePreview(options.value.imageUrl);
  },
  { immediate: true }
);
</script>

<style scoped lang="scss">
/* 面板：纵向滚动，区块之间细分隔线 */
.overlay-props {
  padding-bottom: 12px;
}

.op-section {
  padding: 8px 12px;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

/* 区块标题 */
.op-caption {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 6px;
  font-size: 13px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

/* 一行表单项 */
.op-row {
  display: flex;
  gap: 6px;
  align-items: center;
  margin-bottom: 6px;

  &.align-top {
    align-items: flex-start;
  }

  > label {
    flex: 0 0 64px;
    font-size: 12px;
    color: var(--el-text-color-regular);
    text-align: right;
  }

  :deep(.el-input) {
    flex: 1;
    min-width: 0;
  }
}

/* 内联小标签（同一行放两个属性时） */
.op-label-inline {
  flex: 0 0 auto !important;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

/* 数字输入：固定窄宽，两个并排 */
.op-num {
  width: 96px;
  flex-shrink: 0;
}

/* 下拉与光标输入 */
.op-select {
  width: 120px;
  flex-shrink: 0;
}

.op-cursor {
  width: 80px;
  flex: 0 0 80px !important;
}

/* 顶点序号 */
.op-index {
  flex: 0 0 18px !important;
  text-align: center !important;
}

/* 提示文案 */
.op-hint {
  font-size: 11px;
  color: var(--el-text-color-secondary);

  &.block {
    display: block;
    margin-bottom: 6px;
  }
}

.op-tilde {
  color: var(--el-text-color-secondary);
}

/* 图片预览：限高，避免把面板撑爆 */
.op-preview {
  display: flex;
  justify-content: center;
  padding: 4px 0 8px;

  img {
    max-width: 100%;
    max-height: 96px;
    object-fit: contain;
    background: var(--el-fill-color-lighter);
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 4px;
  }
}
</style>
