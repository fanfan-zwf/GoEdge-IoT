<template>
  <div class="home-container">
    <!-- 欢迎卡片 -->
    <el-card class="welcome-card" shadow="hover">
      <div class="welcome-content">
        <div class="welcome-icon">
          <el-icon :size="60"><Monitor /></el-icon>
        </div>
        <div class="welcome-text">
          <h1>{{ t("home.welcome") }}</h1>
          <p class="subtitle">{{ t("home.subtitle") }}</p>
          <p class="description">{{ t("home.description") }}</p>
        </div>
      </div>
    </el-card>

    <!-- 主题皮肤展示 -->
    <el-card shadow="never" class="theme-card">
      <template #header>
        <div class="card-header">
          <el-icon><Brush /></el-icon>
          <span>{{ t("skin.groupIndustrial") }} · 5</span>
        </div>
      </template>
      <el-row :gutter="16">
        <el-col v-for="skin in skins" :key="skin.theme" :xs="12" :sm="8" :md="4">
          <div class="skin-cell" :style="{ background: skin.preview }">
            <span class="skin-label">{{ skin.label }}</span>
          </div>
        </el-col>
      </el-row>
      <p class="theme-tip">
        <el-icon><InfoFilled /></el-icon>
        {{ t("home.description") }}
      </p>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { Monitor, Brush, InfoFilled } from "@element-plus/icons-vue";

const { t } = useI18n();

/** 5 个主题的展示信息（配色仅用于首页预览，实际主题在设置抽屉中切换） */
const skins = computed(() => [
  { theme: "industrialConsole", label: t("skin.console"), preview: "linear-gradient(135deg,#0b1622 0%,#12344a 100%)" },
  { theme: "industrialBlueprint", label: t("skin.blueprint"), preview: "linear-gradient(135deg,#f7f4ea 0%,#dbe7f5 100%)" },
  { theme: "industrialPanel", label: t("skin.panel"), preview: "linear-gradient(135deg,#2b2b2b 0%,#4a3a2a 100%)" },
  { theme: "light", label: "Light", preview: "linear-gradient(135deg,#ffffff 0%,#eef1f6 100%)" },
  { theme: "dark", label: "Dark", preview: "linear-gradient(135deg,#1b2a47 0%,#0e1626 100%)" }
]);
</script>

<style scoped lang="scss">
.home-container {
  padding: 20px;
}

.welcome-card {
  margin-bottom: 20px;

  .welcome-content {
    display: flex;
    gap: 30px;
    align-items: center;
    padding: 20px;

    .welcome-icon {
      padding: 20px;
      color: var(--ind-accent, #409eff);
      background: linear-gradient(135deg, var(--ind-bg-2, #e8f4fd) 0%, var(--ind-panel, #d4e8f7) 100%);
      border: 1px solid var(--ind-border, transparent);
      border-radius: 16px;
    }

    .welcome-text {
      h1 {
        margin: 0 0 10px;
        font-size: 28px;
        color: var(--ind-fg, var(--el-text-color-primary));
      }

      .subtitle {
        margin: 0 0 8px;
        font-size: 16px;
        color: var(--ind-fg-muted, var(--el-text-color-regular));
      }

      .description {
        margin: 0;
        font-size: 14px;
        color: var(--ind-fg-dim, var(--el-text-color-secondary));
      }
    }
  }
}

.theme-card {
  .card-header {
    display: flex;
    gap: 8px;
    align-items: center;
    font-size: 16px;
    font-weight: 600;

    .el-icon {
      color: var(--ind-accent, var(--el-color-primary));
    }
  }

  .skin-cell {
    display: flex;
    align-items: flex-end;
    height: 90px;
    margin-bottom: 12px;
    overflow: hidden;
    border: 1px solid var(--ind-border, var(--pure-border-color));
    border-radius: 12px;

    .skin-label {
      padding: 6px 10px;
      margin: 6px;
      font-size: 13px;
      font-weight: 600;
      color: #fff;
      background: rgb(0 0 0 / 35%);
      border-radius: 6px;
      backdrop-filter: blur(2px);
    }
  }

  .theme-tip {
    display: flex;
    gap: 6px;
    align-items: center;
    margin: 4px 0 0;
    font-size: 13px;
    color: var(--ind-fg-dim, var(--el-text-color-secondary));
  }
}
</style>
