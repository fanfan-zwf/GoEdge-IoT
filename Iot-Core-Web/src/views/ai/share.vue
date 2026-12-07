<!--
  AI 会话分享页（/ai/share/:key，免登录只读）：
  由 AI 服务 /ai/share/view 匿名接口返回「正常完成」的 user/assistant 正文，
  不含思考过程 / 反馈按钮；链接过期或取消分享后显示失败提示。
-->
<template>
  <div class="ai-share-page">
    <div v-loading="loading" class="ai-share-page__card">
      <header class="ai-share-page__head">
        <div class="ai-share-page__title">{{ title || t("ai.sharePageTitle") }}</div>
        <div class="ai-share-page__meta">
          <el-tag size="small" effect="plain">{{ t("ai.shareReadOnly") }}</el-tag>
          <span v-if="updatedAt">{{ t("ai.shareUpdatedAt", { time: updatedAt }) }}</span>
        </div>
      </header>

      <el-scrollbar class="ai-share-page__body">
        <el-result v-if="error" icon="warning" :title="t('ai.sharePageFailed')" :sub-title="error" />
        <template v-else>
          <div v-for="(m, i) in list" :key="i" class="ai-share-msg" :class="`is-${m.role}`">
            <div class="ai-share-msg__bubble">{{ m.content }}</div>
            <div class="ai-share-msg__time">{{ m.createdAt }}</div>
          </div>
          <el-empty v-if="!loading && !list.length" :description="t('ai.shareEmpty')" :image-size="56" />
        </template>
      </el-scrollbar>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute } from "vue-router";
import { aiApi } from "@/api/ai";
import type { AiShareViewItem } from "@/api/ai";

defineOptions({ name: "AiShare" });

const route = useRoute();
const { t } = useI18n();

const loading = ref(true);
const error = ref("");
const title = ref("");
const updatedAt = ref("");
const list = ref<AiShareViewItem[]>([]);

onMounted(async () => {
  const key = String(route.params.key || "");
  try {
    const res = await aiApi.shareView({ shareKey: key });
    const data = res?.Data;
    title.value = data?.title || "";
    updatedAt.value = data?.updatedAt || "";
    list.value = data?.list || [];
  } catch (e: any) {
    // 404=不存在或已过期；其它错误取后端 Msg
    error.value = e?.response?.data?.Msg || t("ai.sharePageFailed");
  } finally {
    loading.value = false;
  }
});
</script>

<style scoped lang="scss">
.ai-share-page {
  display: flex;
  justify-content: center;
  min-height: 100vh;
  padding: 32px 16px;
  background: var(--el-fill-color-lighter);

  &__card {
    display: flex;
    flex-direction: column;
    width: min(900px, 100%);
    max-height: calc(100vh - 64px);
    border-radius: 8px;
    background: var(--el-bg-color);
    box-shadow: var(--el-box-shadow-light);
    overflow: hidden;
  }

  &__head {
    flex: none;
    padding: 18px 22px;
    border-bottom: 1px solid var(--el-border-color-lighter);
  }

  &__title {
    font-size: 18px;
    font-weight: 600;
    color: var(--el-text-color-primary);
    word-break: break-all;
  }

  &__meta {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-top: 8px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }

  &__body {
    flex: 1;
    min-height: 200px;
    padding: 16px 22px;
  }
}

.ai-share-msg {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  margin-bottom: 14px;

  &.is-user {
    align-items: flex-end;

    .ai-share-msg__bubble {
      background: var(--el-color-primary-light-9);
      border-color: var(--el-color-primary-light-7);
    }
  }

  &__bubble {
    max-width: 82%;
    padding: 10px 14px;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 8px;
    background: var(--el-fill-color-light);
    color: var(--el-text-color-primary);
    font-size: 14px;
    line-height: 1.7;
    white-space: pre-wrap;
    word-break: break-word;
  }

  &__time {
    margin-top: 4px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
}
</style>
