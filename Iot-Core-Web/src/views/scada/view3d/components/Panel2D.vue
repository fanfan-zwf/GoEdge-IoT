<!--
  日期 2026-12-05
  作者：范范zwf
  作用：【3D 运行页】2D 详情侧滑面板：3D 节点 onClick=panel2d 时嵌入该设备的 2D 画面。
  与 2D 运行页共用 attachSceneRuntime（同一条求值链与采集器订阅），关闭抽屉即释放运行时。
  panel2d 按设计文档 §13.4 走侧滑面板；popup 走全局弹窗栈，scene3d 整页跳转，三者互不影响。
-->
<template>
  <!-- 抽屉尺寸按画面自适应：宽 62%，内容区交给 SVG 等比铺满 -->
  <el-drawer v-model="visible" :title="title || sceneCode" size="62%" destroy-on-close class="panel2d-drawer">
    <!-- 加载失败：保留原因并提供重试 -->
    <el-empty v-if="fatal" :image-size="60" :description="fatal">
      <el-button type="primary" @click="load">{{ t("scada.retry") }}</el-button>
    </el-empty>
    <template v-else>
      <!-- 断线必须说出来：静默的最后帧在现场会被当成实时值 -->
      <el-alert
        v-for="link in downLinks"
        :key="link.collectorId"
        :title="t('scada.linkDown', { name: link.name, msg: link.message || t('scada.linkUnknown') })"
        type="error"
        show-icon
        :closable="false"
        class="panel2d-alert"
      />
      <el-alert
        v-if="issues.length"
        :title="t('scada.panel2dIssues', { n: issues.length })"
        type="warning"
        show-icon
        :closable="false"
        class="panel2d-alert"
      />
      <!-- 2D 画面宿主：binding-runner 直接注入净化后的 svg -->
      <div ref="hostEl" v-loading="loading" class="panel2d-host" />
    </template>
  </el-drawer>
</template>

<script setup lang="ts">
/**
 * 2D 详情面板：给定画面编码，独立装配一套 2D 运行时。
 * 面板里的事件动作按“宿主”处理：切画面关面板后交给 3D 页分流，
 * 弹窗走全局弹窗栈，closePanel 关面板自己。
 */
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { scadaApi } from "@/api/config";
import type { ScadaSceneContent } from "@/api/config";
import type { RunnerIssue } from "../../runtime/binding-runner";
import type { BindingRunner } from "../../runtime/binding-runner";
import type { CollectorPointSource } from "../../runtime/point-source";
import { attachSceneRuntime } from "../../runtime/scene-runtime";
import { runScadaAction } from "../../runtime/action-runner";
import type { ScadaActionHost } from "../../runtime/action-runner";
import { openScadaPopup } from "../../runtime/popup-service";
import type { LinkInfo } from "@/utils/collectorPool";

defineOptions({ name: "ScadaPanel2D" });

const props = defineProps<{
  /** 2D 画面编码 */
  sceneCode: string;
  /** 草稿预览：跟随 3D 页当前模式 */
  preview: boolean;
  /** 抽屉标题（缺省显示编码） */
  title?: string;
}>();

const emit = defineEmits<{
  /** 面板内切画面：关面板后交给 3D 页按目标类型分流（focus 为要定位的 3D 节点） */
  open: [code: string, focus?: string];
}>();

const { t } = useI18n();
/** 抽屉开关由父组件 v-model:visible 控制 */
const visible = defineModel<boolean>("visible", { default: false });

const hostEl = ref<HTMLElement>();
const loading = ref(false);
const fatal = ref("");
const issues = ref<RunnerIssue[]>([]);
const links = ref<LinkInfo[]>([]);

/** 断线的采集器（面板顶部红条） */
const downLinks = computed(() => links.value.filter(link => link.state === "down"));

/** 运行时实例放普通变量：Vue 代理会包住类实例与 DOM 句柄，dispose 容易拿不回原对象 */
let runner: BindingRunner | null = null;
let source: CollectorPointSource | null = null;
/** 每次装配一个唯一 ownerId，避免与主画面/其它面板的写动作节流互相干扰 */
let seq = 0;

/** 面板内的事件宿主：跳转交给 3D 页，弹窗走全局栈，closePanel 关自己 */
const actionHost: ScadaActionHost = {
  openScreen: (code, focus) => {
    visible.value = false;
    emit("open", code, focus);
  },
  openPopup: code => void openScadaPopup({ code, preview: props.preview }),
  closePanel: () => (visible.value = false)
};

/** 释放当前面板的运行时 */
function dispose(): void {
  source?.stop();
  runner?.dispose();
  source = null;
  runner = null;
  issues.value = [];
  links.value = [];
  fatal.value = "";
}

/** 装载 2D 画面：拉内容 → attachSceneRuntime → 挂问题/连接状态 */
async function load(): Promise<void> {
  dispose();
  if (!props.sceneCode) return;
  loading.value = true;
  try {
    const res: any = await scadaApi.scene.content({ sceneCode: props.sceneCode, preview: props.preview });
    const content: ScadaSceneContent = res?.Data;
    if (!content?.svgXml) throw new Error(t("scada.emptyContent"));
    await nextTick();
    const container = hostEl.value;
    if (!container) throw new Error(t("scada.noContainer"));

    const handle = await attachSceneRuntime(content, container, `scada-panel2d-${++seq}`, {
      onIssue: issue => {
        const key = `${issue.level}|${issue.elementId}|${issue.prop}|${issue.msg}`;
        if (!issues.value.some(item => `${item.level}|${item.elementId}|${item.prop}|${item.msg}` === key)) {
          issues.value.push(issue);
        }
      },
      onLink: (next, pointSource, nextRunner) => {
        links.value = next;
        // 全部实例断线时清值回退 invalid/default，不能让画面停在最后一帧
        if (pointSource.downAll()) nextRunner.reset();
      },
      onAction: (action, elementId, pointSource, owner) =>
        void runScadaAction(action, pointSource, owner, elementId, actionHost)
    });
    runner = handle.runner;
    source = handle.source;
    issues.value = [...issues.value, ...handle.runner.issues];
    links.value = handle.source.links();
    if (!handle.connected && handle.runner.tags().length) {
      issues.value.push({ level: "error", elementId: "", prop: "", msg: t("scada.noCollector") });
    }
  } catch (e: any) {
    fatal.value = e?.message ?? String(e);
  } finally {
    loading.value = false;
  }
}

/** 打开或换画面时重新装载；抽屉有过渡，等 DOM 到位再取宿主容器 */
watch(
  () => [visible.value, props.sceneCode] as const,
  async ([open]) => {
    if (!open) return;
    await nextTick();
    await load();
  },
  { immediate: true }
);

onBeforeUnmount(dispose);
</script>

<style lang="scss" scoped>
/* 断线/问题提示条间距 */
.panel2d-alert {
  margin-bottom: 8px;
}

/* 画面宿主：撑满抽屉内容区并居中 */
.panel2d-host {
  display: flex;
  align-items: center;
  justify-content: center;
  height: calc(100vh - 180px);
  overflow: hidden;
  background: var(--el-fill-color-lighter);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;

  :deep(svg) {
    max-width: 100%;
    max-height: 100%;
  }
}
</style>
