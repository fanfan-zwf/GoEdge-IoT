<template>
  <el-drawer
    :model-value="modelValue"
    :title="t('scada.propsTitle')"
    size="420px"
    class="scada-props-drawer"
    @update:model-value="v => emit('update:modelValue', v)"
  >
    <template v-if="item">
      <div class="props-head">
        <span class="props-name">{{ item.title || item.name || item.id }}</span>
        <el-tag size="small" effect="plain">{{ item.id }}</el-tag>
      </div>
      <div class="props-help">{{ t("scada.propsHelp") }}</div>

      <!-- 标识：uid 落成 SVG 的 <g id>，名称只给人看；改名由父组件同步规则引用 -->
      <section class="props-group">
        <div class="props-group-title">{{ t("scada.groupIdentity") }}</div>
        <div class="id-row">
          <span class="prop-label">{{ t("scada.uidLabel") }}</span>
          <el-input
            v-model="uidDraft"
            size="small"
            :disabled="disabled"
            :placeholder="t('scada.uidPlaceholder')"
            @change="commitUid"
          />
        </div>
        <div class="id-row">
          <span class="prop-label">{{ t("scada.titleLabel") }}</span>
          <el-input
            v-model="titleDraft"
            size="small"
            :disabled="disabled"
            :placeholder="t('scada.titlePlaceholder')"
            @change="commitTitle"
          />
        </div>
        <div class="id-ops">
          <el-button link size="small" :disabled="disabled" @click="useUidAsTitle">
            {{ t("scada.nameUseUid") }}
          </el-button>
        </div>
        <div class="geo-note">{{ t("scada.uidHint") }}</div>
      </section>

      <!-- 几何：x/y/w/h 是 item 字段的投影，不另存一份 -->
      <section class="props-group">
        <div class="props-group-title">{{ t("scada.groupGeometry") }}</div>
        <div class="geo-grid">
          <label class="geo-field">
            <span>{{ t("scada.geoX") }}</span>
            <el-input-number
              :model-value="round(geo.x)"
              size="small"
              :precision="2"
              :step="1"
              controls-position="right"
              :disabled="disabled"
              @change="v => setGeo('x', v)"
            />
          </label>
          <label class="geo-field">
            <span>{{ t("scada.geoY") }}</span>
            <el-input-number
              :model-value="round(geo.y)"
              size="small"
              :precision="2"
              :step="1"
              controls-position="right"
              :disabled="disabled"
              @change="v => setGeo('y', v)"
            />
          </label>
          <label class="geo-field">
            <span>{{ t("scada.geoW") }}</span>
            <el-input-number
              :model-value="round(geo.w)"
              size="small"
              :precision="2"
              :min="1"
              :step="1"
              controls-position="right"
              :disabled="disabled"
              @change="v => setGeo('w', v)"
            />
          </label>
          <label class="geo-field">
            <span>{{ t("scada.geoH") }}</span>
            <el-input-number
              :model-value="round(geo.h)"
              size="small"
              :precision="2"
              :min="1"
              :step="1"
              controls-position="right"
              :disabled="disabled"
              @change="v => setGeo('h', v)"
            />
          </label>
          <label class="geo-field geo-rotate">
            <span>{{ t("scada.geoRotate") }}</span>
            <el-input-number
              :model-value="round(geo.rotate)"
              size="small"
              :precision="1"
              :step="1"
              controls-position="right"
              :disabled="disabled"
              @change="v => setGeo('rotate', v)"
            />
          </label>
        </div>
        <div class="geo-note">{{ t("scada.geoHint") }}</div>
        <div class="geo-ops">
          <el-button link size="small" :icon="RefreshLeft" :disabled="disabled" @click="resetGeo">
            {{ t("scada.propResetOne") }}
          </el-button>
          <el-button link size="small" :icon="Star" :disabled="disabled" :title="t('scada.geoDefaultHint')" @click="setGeoDefault">
            {{ t("scada.propSetDefault") }}
          </el-button>
        </div>

        <PropField
          v-for="spec in shapeSpecs"
          :key="spec.key"
          :spec="spec"
          :label="t(labelKeyOf(spec, item?.name))"
          :value="valueOf(spec)"
          :default-value="effectiveDefault(spec)"
          :disabled="disabled"
          :has-same="hasSame"
          @update="v => setValue(spec, v)"
          @reset="resetOne(spec)"
          @apply="applyOne(spec)"
          @set-default="setAsDefault(spec)"
        />
      </section>

      <!-- 图片：来源是 data URL，不进通用属性行（一屏 base64 没法手改） -->
      <section v-if="isImage" class="props-group">
        <div class="props-group-title">{{ t("scada.groupImage") }}</div>
        <div class="image-row">
          <div class="image-thumb" :class="{ 'is-empty': !imageSrc }">
            <img v-if="imageSrc" :src="imageSrc" :alt="item.title || item.id" />
            <span v-else>{{ t("scada.imageEmpty") }}</span>
          </div>
          <div class="image-ops">
            <el-button size="small" :disabled="disabled" @click="pickImageSource">
              {{ imageSrc ? t("scada.imageReplace") : t("scada.imagePick") }}
            </el-button>
            <el-button
              size="small"
              :icon="Picture"
              :disabled="disabled || !canMedia"
              :title="canMedia ? '' : t('scada.mediaPickNoPerm')"
              @click="mediaVisible = true"
            >
              {{ t("scada.imageFromMedia") }}
            </el-button>
            <el-button v-if="imageSrc" link size="small" :disabled="disabled" @click="clearImageSource">
              {{ t("scada.imageClear") }}
            </el-button>
          </div>
        </div>
        <PropField
          v-for="spec in imageSpecs"
          :key="spec.key"
          :spec="spec"
          :label="t(labelKeyOf(spec, item?.name))"
          :value="valueOf(spec)"
          :default-value="effectiveDefault(spec)"
          :disabled="disabled"
          :has-same="hasSame"
          @update="v => setValue(spec, v)"
          @reset="resetOne(spec)"
          @apply="applyOne(spec)"
          @set-default="setAsDefault(spec)"
        />
        <div class="geo-note">{{ t("scada.imageHint") }}</div>
      </section>

      <section v-for="g in propGroups" :key="g.key" class="props-group">
        <div class="props-group-title">{{ t(g.labelKey) }}</div>
        <!-- 文本的两只颜色不是“填充/边框”：字身颜色与字形描边，不写清楚就会拿错 -->
        <div v-if="g.key === 'color' && isText" class="props-help">{{ t("scada.propTextColorHint") }}</div>
        <PropField
          v-for="spec in g.specs"
          :key="spec.key"
          :spec="spec"
          :label="t(labelKeyOf(spec, item?.name))"
          :value="valueOf(spec)"
          :default-value="effectiveDefault(spec)"
          :disabled="disabled"
          :has-same="hasSame"
          @update="v => setValue(spec, v)"
          @reset="resetOne(spec)"
          @apply="applyOne(spec)"
          @set-default="setAsDefault(spec)"
        />
      </section>

      <!-- 权限：有权限字典时用多选，没有就退化成逗号分隔的手填 -->
      <section v-if="permSpec" class="props-group">
        <div class="props-group-title">{{ t("scada.groupPerm") }}</div>
        <div class="prop-row">
          <span class="prop-label" :title="permHint">{{ permLabel }}</span>
          <div class="prop-ctl">
            <el-select
              v-if="permOptions"
              :model-value="permValue"
              multiple
              filterable
              collapse-tags
              collapse-tags-tooltip
              size="small"
              :loading="permLoading"
              :disabled="disabled"
              :placeholder="t('scada.permPlaceholder')"
              @change="v => setValue(permSpec!, (v as string[]).join(','))"
            >
              <el-option v-for="o in permOptions" :key="o.value" :label="o.label" :value="o.value" />
            </el-select>
            <el-input
              v-else
              :model-value="permText"
              size="small"
              :disabled="disabled"
              :placeholder="t('scada.permPlaceholder')"
              @change="v => setValue(permSpec!, v)"
            />
          </div>
          <div class="prop-ops">
            <el-button
              link
              size="small"
              :icon="RefreshLeft"
              :disabled="disabled"
              :title="t('scada.propResetOne')"
              @click="resetOne(permSpec)"
            />
            <el-button
              link
              size="small"
              :icon="CopyDocument"
              :disabled="disabled || !hasSame"
              :title="t('scada.propApplyAttr')"
              @click="applyOne(permSpec)"
            />
            <el-button
              link
              size="small"
              :icon="Star"
              :disabled="disabled"
              :title="t('scada.propSetDefault')"
              @click="setAsDefault(permSpec)"
            />
          </div>
        </div>
        <div v-if="permFallback" class="geo-note">{{ t("scada.permDictUnavailable") }}</div>
      </section>

      <div class="props-foot">
        <el-button size="small" @click="emit('open-rules')">{{ t("scada.propBindOpen") }}</el-button>
        <el-button size="small" @click="emit('reset-all')">{{ t("scada.propReset") }}</el-button>
        <el-button v-if="hasCustomDefaults" size="small" type="danger" plain @click="clearAllDefaults">
          {{ t("scada.propDefaultClear") }}
        </el-button>
      </div>
    </template>
    <el-empty v-else :image-size="64" :description="t('scada.propsEmpty')" />
  </el-drawer>
  <!-- 选图弹窗挂在抽屉外：画布自带「样式」tab 的图片按钮在抽屉没打开时也要能拉起它 -->
  <ScadaMediaPicker v-model="mediaVisible" @picked="onMediaPicked" />
</template>

<script setup lang="ts">
/**
 * 图元属性面板（自研，补编辑器右侧面板没有的东西）：
 *   · 几何组的 x/y/长/宽/旋转是 item 字段的投影视图，读=换算、写=回写，不另存；
 *   · 属性按 几何/颜色/样式/字体/权限 分组，控件类型由 prop-schema 决定；
 *   · 每一行都能"恢复默认""应用到同类""设为画面默认"（默认值存 config.scada_defaults）；
 *   · 数据绑定不在这里做，跳规则面板配 styleMapping/textMapping/srcMapping。
 *
 * 为什么不直接改编辑器自带面板：它只平铺 props、没有宽高/旋转，也没有分组与
 * 逐属性恢复；两边改的是同一份 item.props，所以同时打开也不会打架。
 */
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { ElMessage, ElMessageBox } from "element-plus";
import { CopyDocument, Picture, RefreshLeft, Star } from "@element-plus/icons-vue";
import type { WebtopoDoneJsonItem, WebtopoPropItem } from "webtopo-svg-edit";
import type { PropSpec } from "./prop-schema";
import { defaultValueOf, labelKeyOf, normalizePropValue, propSpecOf, specsFor } from "./prop-schema";
import { isImageItem, isTextItem } from "./library";
import { imageErrorKey, pickImageFile, readImage } from "./image-utils";
import { screenDefaultsFor, setScreenDefaults } from "./store";
import { toSpecUid } from "./converter";
import { isValidUid } from "./naming";
import { hasPerms } from "@/utils/auth";
import { useUserStoreHook } from "@/store/modules/user";
import { rbacApi } from "@/api/config";
import PropField from "./prop-field.vue";
import ScadaMediaPicker from "./media-picker.vue";

defineOptions({ name: "ScadaPropsPanel" });

const props = defineProps<{
  modelValue: boolean;
  item: WebtopoDoneJsonItem | null;
  /** 画布上的全部实例：uid/名称的唯一性必须以整幅画面为准 */
  allItems?: WebtopoDoneJsonItem[];
  sameItems?: WebtopoDoneJsonItem[];
  disabled?: boolean;
}>();

const emit = defineEmits<{
  (e: "update:modelValue", v: boolean): void;
  (e: "change"): void;
  (e: "rename", p: { uid?: string; title?: string }): void;
  (e: "open-rules"): void;
  (e: "reset-all"): void;
}>();

const { t } = useI18n();

// ---------- 分组 ----------

const specs = computed(() => (props.item?.name ? specsFor(props.item.name) : []));
const isText = computed(() => isTextItem(props.item));
const isImage = computed(() => isImageItem(props.item));
const shapeSpecs = computed(() => specs.value.filter(s => s.group === "shape"));
// 图片来源不放通用属性行：值是一整段 data URL，由专门的“选择图片”按钮维护
const imageSpecs = computed(() => specs.value.filter(s => s.group === "image" && s.key !== "src"));
const srcSpec = computed(() => propSpecOf("src") ?? null);
// 权限是通用项（复合图元也要）：不靠 specsFor，直接取 schema 里的 perm 规格
const permSpec = computed(() => propSpecOf("perm") ?? null);
const propGroups = computed(() => {
  const order: Array<{ key: string; labelKey: string }> = [
    { key: "color", labelKey: "scada.groupColor" },
    { key: "style", labelKey: "scada.groupStyle" },
    { key: "font", labelKey: "scada.groupFont" }
  ];
  return order
    .map(g => ({ ...g, specs: specs.value.filter(s => s.group === g.key) }))
    .filter(g => g.specs.length > 0);
});

const hasSame = computed(() => (props.sameItems ?? []).some(x => x.id !== props.item?.id));

// ---------- 标识与名称 ----------

const uidDraft = ref("");
const titleDraft = ref("");
/** 落库后实际的 uid（非法字符会被转换器归一化，面板显示归一化后的值） */
const persistedUid = computed(() => (props.item ? toSpecUid(props.item.id, "node") : ""));
/** 输入框显示值：历史脏数据（归一化后仍不合法）先空着，让用户重填一个合法的 */
const specUid = computed(() => (isValidUid(persistedUid.value) ? persistedUid.value : ""));
/** 同一画面的其他实例：改名查重只和它们比 */
const others = computed(() => (props.allItems ?? []).filter(x => x.id !== props.item?.id));

watch(
  () => [props.item?.id, props.item?.title] as const,
  () => {
    uidDraft.value = specUid.value;
    titleDraft.value = String(props.item?.title ?? "");
  },
  { immediate: true }
);

function commitUid(): void {
  const it = props.item;
  if (!it || props.disabled) return;
  const cur = persistedUid.value;
  const raw = String(it.id ?? "").trim();
  const next = uidDraft.value.trim();
  // raw !== cur 说明旧 id 含非法字符，即使不改名也要提交一次把它规范化，否则规则永远对不上
  if (next === cur && raw === cur) return;
  if (!isValidUid(next)) {
    ElMessage.error(t("scada.uidInvalid"));
    uidDraft.value = specUid.value;
    return;
  }
  if (others.value.some(x => toSpecUid(x.id, "node") === next)) {
    ElMessage.error(t("scada.uidDup", { uid: next }));
    uidDraft.value = specUid.value;
    return;
  }
  emit("rename", { uid: next });
}

function commitTitle(): void {
  const it = props.item;
  if (!it || props.disabled) return;
  const cur = String(it.title ?? "");
  const next = titleDraft.value.trim();
  if (next === cur) return;
  if (!next) {
    ElMessage.error(t("scada.titleEmpty"));
    titleDraft.value = cur;
    return;
  }
  if (others.value.some(x => String(x.title ?? "").trim() === next)) {
    ElMessage.error(t("scada.titleDup", { title: next }));
    titleDraft.value = cur;
    return;
  }
  emit("rename", { title: next });
}

/** 不想维护两个名字时：名称直接取 uid（两个输入框同值，查重各自独立） */
function useUidAsTitle(): void {
  titleDraft.value = uidDraft.value.trim();
  commitTitle();
}

// ---------- 属性读写 ----------

function clone<T>(v: T): T {
  return v === undefined ? v : JSON.parse(JSON.stringify(v));
}

function rawValue(key: string): unknown {
  return props.item?.props?.[key]?.val;
}

function valueOf(spec: PropSpec): unknown {
  const raw = rawValue(spec.key);
  return raw === undefined ? effectiveDefault(spec) : raw;
}

/** 有效默认值：画面默认值优先，其次 prop-schema 的出厂默认值 */
function effectiveDefault(spec: PropSpec): unknown {
  const map = screenDefaults.value;
  return Object.prototype.hasOwnProperty.call(map, spec.key) ? clone(map[spec.key]) : defaultValueOf(spec, t);
}

function setValue(spec: PropSpec, v: unknown): void {
  const it = props.item;
  if (!it || props.disabled) return;
  if (!it.props) it.props = {};
  const val = normalizePropValue(spec, v);
  const cur = it.props[spec.key];
  if (cur) cur.val = val;
  else it.props[spec.key] = { title: t(spec.labelKey), type: spec.type, val } as WebtopoPropItem;
  emit("change");
}

// ---------- 图片 ----------

const imageSrc = computed(() => {
  const raw = rawValue("src");
  return raw === undefined || raw === null ? "" : String(raw);
});

/** 媒体库入口：没有列桶权限就不显示按钮，也不发请求 */
const mediaVisible = ref(false);
const canMedia = computed(() => hasPerms("config:media:query"));

/**
 * 首次选图按原比例把图元框调成合适大小（中心不动）：默认框是 4:3，
 * 宽图/长图直接撑进去会被 stretch 拉变形。换图不再动几何，免得白调尺寸。
 */
function fitImageBox(w: number, h: number): void {
  if (!(w > 0) || !(h > 0)) return;
  const g = geo.value;
  const ratio = h / w;
  let tw = Math.min(Math.max(w, 80), 320);
  let th = tw * ratio;
  if (th > 320) {
    th = 320;
    tw = th / ratio;
  }
  const cx = g.x + g.w / 2;
  const cy = g.y + g.h / 2;
  setGeo("w", Math.round(tw));
  setGeo("h", Math.round(th));
  const after = geo.value;
  setGeo("x", cx - after.w / 2);
  setGeo("y", cy - after.h / 2);
}

async function pickImageSource(): Promise<void> {
  const spec = srcSpec.value;
  if (!spec || props.disabled) return;
  const file = await pickImageFile();
  if (!file) return;
  try {
    const img = await readImage(file);
    const first = !imageSrc.value;
    setValue(spec, img.dataUrl);
    if (first) fitImageBox(img.width, img.height);
    ElMessage.success(t("scada.imagePicked", { name: img.name }));
  } catch (err) {
    ElMessage.error(t(imageErrorKey(err)));
  }
}

/** 媒体库选中：已在选择器里读过字节转 data URI，这里只落属性 */
function onMediaPicked(p: { key: string; name: string; dataUrl: string; width: number; height: number }): void {
  const spec = srcSpec.value;
  if (!spec || props.disabled) return;
  const first = !imageSrc.value;
  setValue(spec, p.dataUrl);
  if (first) fitImageBox(p.width, p.height);
  ElMessage.success(t("scada.imagePickedMedia", { name: p.name }));
}

function clearImageSource(): void {
  const spec = srcSpec.value;
  if (!spec || props.disabled) return;
  setValue(spec, "");
}

/**
 * 画布自带「样式」tab 里的图片按钮由 dist 补丁渲染。它不直接调宿主逻辑，
 * 只派发 scada-image-pick（detail: { uid, mode }），由这里按 uid 认领：
 * 选中态变了就丢弃，避免把图写到别的图元上。
 */
function onStyleImagePick(e: Event): void {
  const d = (e as CustomEvent<{ uid?: unknown; mode?: unknown }>).detail;
  const uid = String(d?.uid ?? "");
  if (!uid || uid !== String(props.item?.id ?? "")) return;
  if (props.disabled) return;
  const mode = String(d?.mode ?? "");
  if (mode === "media") {
    if (!canMedia.value) {
      ElMessage.warning(t("scada.mediaPickNoPerm"));
      return;
    }
    mediaVisible.value = true;
  } else if (mode === "local") {
    void pickImageSource();
  } else if (mode === "clear") {
    clearImageSource();
  }
}

onMounted(() => window.addEventListener("scada-image-pick", onStyleImagePick));
onBeforeUnmount(() => window.removeEventListener("scada-image-pick", onStyleImagePick));

function resetOne(spec: PropSpec | null): void {
  if (spec) setValue(spec, effectiveDefault(spec));
}

const sameList = computed(() =>
  (props.sameItems ?? []).filter(x => x.id !== props.item?.id && x.name === props.item?.name)
);

async function applyOne(spec: PropSpec | null): Promise<void> {
  if (!spec) return;
  if (!sameList.value.length) {
    ElMessage.info(t("scada.applyToSameNone"));
    return;
  }
  try {
    await ElMessageBox.confirm(
      t("scada.propApplyAttrConfirm", { n: sameList.value.length, name: t(spec.labelKey) }),
      t("scada.propApplyAttr"),
      { type: "warning" }
    );
  } catch {
    return;
  }
  const val = clone(valueOf(spec));
  for (const x of sameList.value) {
    if (!x.props) x.props = {};
    const cur = x.props[spec.key];
    if (cur) cur.val = clone(val);
    else x.props[spec.key] = { title: t(spec.labelKey), type: spec.type, val: clone(val) } as WebtopoPropItem;
  }
  emit("change");
  ElMessage.success(t("scada.applyToSameDone", { n: sameList.value.length }));
}

// ---------- 画面级默认值 ----------

const screenDefaults = computed(() => (props.item?.name ? screenDefaultsFor(props.item.name) : {}));
const hasCustomDefaults = computed(() => Object.keys(screenDefaults.value).length > 0);

function setAsDefault(spec: PropSpec | null): void {
  const it = props.item;
  if (!spec || !it?.name) return;
  const next = { ...screenDefaultsFor(it.name), [spec.key]: clone(valueOf(spec)) };
  if (!setScreenDefaults(it.name, next)) {
    ElMessage.warning(t("scada.propDefaultFailed"));
    return;
  }
  emit("change");
  ElMessage.success(t("scada.propDefaultDone", { name: t(spec.labelKey) }));
}

async function clearAllDefaults(): Promise<void> {
  const it = props.item;
  if (!it?.name) return;
  try {
    await ElMessageBox.confirm(
      t("scada.propDefaultClearConfirm", { name: it.title || it.name }),
      t("scada.propDefaultClear"),
      { type: "warning" }
    );
  } catch {
    return;
  }
  if (!setScreenDefaults(it.name, null)) {
    ElMessage.warning(t("scada.propDefaultFailed"));
    return;
  }
  emit("change");
  ElMessage.success(t("scada.propDefaultCleared"));
}

// ---------- 几何 ----------

function num(v: unknown, def = 0): number {
  const n = typeof v === "number" ? v : Number(v);
  return Number.isFinite(n) ? n : def;
}

function round(v: number): number {
  return Math.round(v * 100) / 100;
}

/**
 * 显示的是"包围盒左上角"（未旋转）。编辑器里宽高是绕 bbox 中心缩放的，
 * 所以 x/y 不能直接取 item.x/item.y：scale≠1 时要补中心偏移。
 * 反过来写宽度时把 x 补上 (新宽-旧宽)/2，保证左上角不动 —— 这与编辑器
 * 拖右侧控制点的行为一致。
 */
const geo = computed(() => {
  const it = props.item;
  if (!it) return { x: 0, y: 0, w: 0, h: 0, rotate: 0 };
  const ab = it.actual_bound ?? { x: 0, y: 0, width: 100, height: 100 };
  const bw = num(ab.width, 100) || 100;
  const bh = num(ab.height, 100) || 100;
  const sx = num(it.scale_x, 1) || 1;
  const sy = num(it.scale_y, 1) || 1;
  return {
    x: num(it.x) + num(ab.x) + (bw / 2) * (1 - sx),
    y: num(it.y) + num(ab.y) + (bh / 2) * (1 - sy),
    w: bw * sx,
    h: bh * sy,
    rotate: num(it.rotate)
  };
});

function setGeo(key: "x" | "y" | "w" | "h" | "rotate", v: number | undefined): void {
  const it = props.item;
  if (!it || v === undefined || props.disabled) return;
  if (key === "rotate") {
    it.rotate = v;
    emit("change");
    return;
  }
  const ab = it.actual_bound ?? { x: 0, y: 0, width: 100, height: 100 };
  const bw = num(ab.width, 100) || 100;
  const bh = num(ab.height, 100) || 100;
  const sx = num(it.scale_x, 1) || 1;
  const sy = num(it.scale_y, 1) || 1;
  if (key === "x") {
    it.x = v - num(ab.x) - (bw / 2) * (1 - sx);
  } else if (key === "y") {
    it.y = v - num(ab.y) - (bh / 2) * (1 - sy);
  } else if (key === "w") {
    const next = Math.max(1, v);
    it.x = num(it.x) + (next - bw * sx) / 2;
    it.scale_x = next / bw;
  } else {
    const next = Math.max(1, v);
    it.y = num(it.y) + (next - bh * sy) / 2;
    it.scale_y = next / bh;
  }
  emit("change");
}

/**
 * 几何默认值：只存 长/宽/旋转（geoW/geoH/geoRotate）。
 * X/Y 是放置位置，不设默认 —— 否则每次拖进画布都叠在同一个点上。
 */
function setGeoDefault(): void {
  const it = props.item;
  if (!it?.name) return;
  const g = geo.value;
  const next = {
    ...screenDefaultsFor(it.name),
    geoW: round(g.w),
    geoH: round(g.h),
    geoRotate: round(g.rotate)
  };
  if (!setScreenDefaults(it.name, next)) {
    ElMessage.warning(t("scada.propDefaultFailed"));
    return;
  }
  emit("change");
  ElMessage.success(t("scada.geoDefaultDone"));
}

function resetGeo(): void {
  const it = props.item;
  if (!it?.name) return;
  const defs = screenDefaultsFor(it.name);
  if (!("geoW" in defs) && !("geoH" in defs) && !("geoRotate" in defs)) {
    ElMessage.info(t("scada.geoDefaultNone"));
    return;
  }
  const rot = Number(defs.geoRotate);
  const w = Number(defs.geoW);
  const h = Number(defs.geoH);
  if (Number.isFinite(rot)) setGeo("rotate", rot);
  if (Number.isFinite(w) && w > 0) setGeo("w", w);
  if (Number.isFinite(h) && h > 0) setGeo("h", h);
}

// ---------- 权限字典 ----------

interface PermOption {
  label: string;
  value: string;
}

const permOptions = ref<PermOption[] | null>(null);
const permLoading = ref(false);
const permFallback = ref(false);
let permTried = false;

const permValue = computed<string[]>(() => {
  const raw = rawValue("perm");
  if (Array.isArray(raw)) return raw.map(String);
  return String(raw ?? "")
    .split(",")
    .map(s => s.trim())
    .filter(Boolean);
});

const permText = computed(() => permValue.value.join(","));
const permLabel = computed(() => (permSpec.value ? t(permSpec.value.labelKey) : t("scada.groupPerm")));
const permHint = computed<string>(() => {
  const spec = permSpec.value;
  if (!spec) return "";
  const v = effectiveDefault(spec);
  return v !== null && typeof v === "object" ? JSON.stringify(v) : String(v ?? "");
});

/**
 * 权限字典：有 config:rbac:perm:query 就查全量字典；没有权限时退化为
 * "当前账号持有的权限码"，最后再退化成手填 —— 不让 403 弹一次全局错误。
 */
async function loadPermDict(): Promise<void> {
  if (permTried) return;
  permTried = true;
  if (hasPerms("config:rbac:perm:query")) {
    permLoading.value = true;
    try {
      const res: any = await rbacApi.perm.query({ page: 0, pageSize: 0 });
      const list = (res?.Data ?? []) as Array<{ perm_code?: string; topic_key?: string; effect?: number }>;
      const opts = list
        .filter(p => p.perm_code && (p.effect === undefined || p.effect === 1))
        .map(p => ({
          value: String(p.perm_code),
          label: p.topic_key ? `${p.perm_code} · ${p.topic_key}` : String(p.perm_code)
        }));
      opts.sort(
        (a, b) =>
          Number(b.value.startsWith("scada:")) - Number(a.value.startsWith("scada:")) ||
          a.value.localeCompare(b.value)
      );
      if (opts.length) {
        permOptions.value = opts;
        permFallback.value = false;
      } else {
        permFallback.value = true;
      }
    } catch {
      permFallback.value = true;
    } finally {
      permLoading.value = false;
    }
  } else {
    const mine = (useUserStoreHook().permissions ?? []).filter(c => c && c !== "*:*:*");
    if (mine.length) {
      permOptions.value = mine.map(c => ({ value: c, label: c }));
    }
    permFallback.value = true;
  }
}

watch(
  () => props.modelValue,
  v => {
    if (v) loadPermDict();
  },
  { immediate: true }
);
</script>

<style scoped lang="scss">
.props-head {
  display: flex;
  gap: 8px;
  align-items: center;
  margin-bottom: 4px;

  .props-name {
    overflow: hidden;
    font-size: 14px;
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

.props-help,
.geo-note {
  margin: 4px 0 8px;
  font-size: 11px;
  line-height: 1.5;
  color: var(--el-text-color-secondary);
}

.props-group {
  padding: 8px 0 4px;
  border-top: 1px dashed var(--el-border-color-lighter);

  &:first-of-type {
    border-top: none;
  }
}

.props-group-title {
  margin-bottom: 4px;
  font-size: 12px;
  font-weight: 600;
  color: var(--el-text-color-secondary);
}

.geo-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;

  .geo-field {
    display: flex;
    gap: 4px;
    align-items: center;
    min-width: 0;

    > span {
      flex: none;
      width: 32px;
      font-size: 12px;
      color: var(--el-text-color-regular);
    }

    :deep(.el-input-number) {
      width: 100%;
    }
  }

  .geo-rotate {
    grid-column: span 2;
  }
}

.geo-ops {
  display: flex;
  gap: 12px;
  align-items: center;
  margin: -2px 0 4px;

  .el-button {
    margin-left: 0;
    font-size: 12px;
  }
}

.id-row {
  display: flex;
  gap: 4px;
  align-items: center;
  margin-bottom: 6px;

  .prop-label {
    flex: none;
    width: 40px;
    font-size: 12px;
    color: var(--el-text-color-regular);
  }

  :deep(.el-input) {
    width: 100%;
  }
}

.id-ops {
  display: flex;
  gap: 12px;
  align-items: center;
  margin: -2px 0 4px;

  .el-button {
    margin-left: 0;
    font-size: 12px;
  }
}

.image-row {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  margin-bottom: 6px;
}

.image-thumb {
  display: flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 96px;
  height: 72px;
  overflow: hidden;
  font-size: 11px;
  color: var(--el-text-color-secondary);
  background: var(--el-fill-color-lighter);
  border: 1px dashed var(--el-border-color);
  border-radius: 4px;

  img {
    width: 100%;
    height: 100%;
    object-fit: contain;
  }

  &.is-empty {
    background: repeating-linear-gradient(45deg, var(--el-fill-color-lighter), var(--el-fill-color-lighter) 6px, transparent 6px, transparent 12px);
  }
}

.image-ops {
  display: flex;
  flex-direction: column;
  gap: 4px;
  align-items: flex-start;

  .el-button {
    margin-left: 0;
  }
}

.props-foot {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding-top: 12px;
  margin-top: 8px;
  border-top: 1px dashed var(--el-border-color-lighter);

  .el-button {
    margin-left: 0;
  }
}
</style>