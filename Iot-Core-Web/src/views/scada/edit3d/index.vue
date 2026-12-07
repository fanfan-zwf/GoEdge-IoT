<!--
  日期 2026-12-05
  作者：范范zwf
  作用：【组态编辑】3D 场景编辑器：模型/节点树、变换与材质覆盖、点击行为、相机预设、保存发布。
  与 2D 编辑器共用 scene 表的版本/发布流程；3D 正文存 doc_json（scene_type='3d'）。
-->
<template>
  <!-- 编辑器根容器：顶部工具栏 + 左侧节点树 + 中间画布 + 右侧属性面板 -->
  <div class="scada-edit3d">
    <div class="ed-toolbar">
      <el-button :icon="Back" size="small" @click="backToScreen">{{ t("scada.edBackList") }}</el-button>
      <!-- 画面设置：与 2D 编辑器同位置，点画面名弹出（名称 / 画布宽高 / 背景色 + 应用） -->
      <el-popover v-model:visible="infoPop" placement="bottom-start" :width="300" trigger="click">
        <template #reference>
          <button type="button" class="scene-title" :title="t('scada.edSceneSetting')">
            {{ meta.sceneName || meta.sceneCode || t("scada.edUntitled") }}
            <el-icon><ArrowDown /></el-icon>
          </button>
        </template>
        <div class="scene-form">
          <div class="sf-row">
            <span class="sf-label">{{ t("scada.screenName") }}</span>
            <el-input v-model="meta.sceneName" size="small" maxlength="60" />
          </div>
          <div class="sf-row">
            <span class="sf-label">{{ t("scada.canvasWidth") }}</span>
            <el-input-number v-model="stageWidth" size="small" :min="320" :max="7680" :controls="false" @change="applyStage" />
          </div>
          <div class="sf-row">
            <span class="sf-label">{{ t("scada.canvasHeight") }}</span>
            <el-input-number v-model="stageHeight" size="small" :min="240" :max="4320" :controls="false" @change="applyStage" />
          </div>
          <div class="sf-row">
            <span class="sf-label">{{ t("scada.edBackground") }}</span>
            <el-color-picker v-model="stageBg" size="small" @change="applyStage" />
          </div>
          <div class="sf-foot">
            <el-button size="small" type="primary" @click="applySceneSetting">{{ t("scada.edApply") }}</el-button>
          </div>
        </div>
      </el-popover>
      <el-tag size="small" type="success" effect="plain">3D</el-tag>
      <el-tag v-if="meta.versionNo" size="small" effect="plain">v{{ meta.versionNo }}</el-tag>
      <el-tag v-if="dirty" size="small" type="warning" effect="plain">{{ t("scada.edUnsaved") }}</el-tag>
      <!-- 模型加载进度：GLB 逐个到位 -->
      <el-tag v-if="progress.total && progress.done < progress.total" size="small" type="info" effect="plain">
        {{ t("scada.scene3dModelProgress", { done: progress.done, total: progress.total }) }}
      </el-tag>
      <div class="grow" />
      <!-- 地面栅格：开关 + 格距（米），与 2D 网格同一种交互；存进 doc.stage.grid 随画面发布 -->
      <el-checkbox v-model="gridVisible" size="small" @change="applyGrid">{{ t("scada.edGrid") }}</el-checkbox>
      <el-input-number
        v-model="gridSize"
        :min="0.1"
        :max="1000"
        :step="0.5"
        :controls="false"
        :value-on-clear="null"
        :disabled="!gridVisible"
        size="small"
        class="grid-size"
        :title="t('scada.ed3dGridSize')"
        @change="applyGrid"
      />
      <el-button :icon="Aim" size="small" :disabled="!doc.models?.length" @click="fitView">
        {{ t("scada.scene3dFitView") }}
      </el-button>
      <el-button :icon="Plus" size="small" @click="modelPicker = true">{{ t("scada.ed3dAddModel") }}</el-button>
      <el-button :icon="Refresh" circle size="small" :loading="loading" @click="reload" />
      <!-- 预览：与 2D 一致，先存草稿再开预览标签（读未发布内容） -->
      <el-button size="small" :icon="View" :disabled="!meta.sceneCode" @click="openPreview">
        {{ t("scada.edPreview") }}
      </el-button>
      <el-button v-perms="'scada:scene:publish'" size="small" :disabled="!meta.id" @click="publish">
        {{ t("scada.actionPublish") }}
      </el-button>
      <el-button v-perms="'scada:scene:save'" type="primary" size="small" :loading="saving" @click="save()">
        {{ t("scada.actionSave") }}
      </el-button>
    </div>

    <el-splitter class="ed-body">
      <!-- 左侧：模型 → 节点树（可拖拽改宽，与 2D 编辑器同一种交互） -->
      <el-splitter-panel size="240px" min="180px" max="420px">
        <aside class="ed-left">
        <div class="panel-title">{{ t("scada.ed3dModels") }}</div>
        <el-empty v-if="!doc.models?.length" :description="t('scada.ed3dNoModel')" :image-size="50" />
        <!-- 模型 → 命名节点：树形展示，模型可折叠；点节点内容选中，点箭头只做展开收起 -->
        <el-tree
          v-else
          ref="modelTreeRef"
          :data="modelTree"
          node-key="key"
          :props="{ label: 'label', children: 'children' }"
          default-expand-all
          :expand-on-click-node="false"
          highlight-current
          @node-click="onTreeClick"
        >
          <template #default="{ data }">
            <span class="tree-node" :title="data.label">
              <el-icon class="node-icon">
                <Box v-if="data.kind === 'model'" />
                <Document v-else />
              </el-icon>
              <span class="node-label">{{ data.label }}</span>
              <span v-if="data.kind === 'node' && data.type" class="node-kind">{{ data.type }}</span>
              <el-button
                v-if="data.kind === 'model'"
                class="node-del"
                link
                type="danger"
                size="small"
                :icon="Delete"
                @click.stop="removeModel(data.modelId)"
              />
            </span>
          </template>
        </el-tree>
        </aside>
      </el-splitter-panel>

      <!-- 中间：three.js 画布；留白用场景背景色，不再铺死黑 -->
      <el-splitter-panel min="320px">
        <div ref="hostEl" v-loading="loading" class="ed-canvas" :style="{ background: canvasMarginBg }" />
      </el-splitter-panel>

      <!-- 右侧：属性面板（可拖拽改宽） -->
      <el-splitter-panel size="336px" min="280px" max="560px">
        <aside class="ed-right">
        <!-- 相机预设：切换 / 以当前视角覆盖 -->
        <div class="panel-title">{{ t("scada.ed3dCamera") }}</div>
        <div class="cam-row">
          <el-select v-model="cameraId" size="small" class="cam-pick" @change="pickCamera">
            <el-option v-for="c in doc.cameras ?? []" :key="c.cameraId" :label="c.title || c.cameraId" :value="c.cameraId" />
          </el-select>
          <el-button size="small" @click="saveCurrentView">{{ t("scada.ed3dSaveView") }}</el-button>
        </div>

        <!-- 未选中任何对象 -->
        <el-empty v-if="sel.kind === 'none'" :description="t('scada.ed3dPickNode')" :image-size="46" />

        <!-- 模型属性 -->
        <template v-else-if="currentModel">
          <div class="panel-title">{{ t("scada.ed3dModel") }}：{{ currentModel.modelId }}</div>
          <el-form label-width="76px" size="small" class="prop-form">
            <el-form-item :label="t('scada.ed3dTitle')">
              <el-input v-model="currentModel.title" maxlength="40" />
            </el-form-item>
            <!-- rotation 文档存弧度、面板按度录入；position/scale 直通 -->
            <el-form-item v-for="axis in AXES" :key="`m-${axis.key}`" :label="t(`scada.ed3d${axis.label}`)">
              <div class="vec3">
                <el-input-number
                  v-for="i in 3"
                  :key="i"
                  :model-value="axisValue(currentModel, axis.key, i - 1)"
                  :controls="false"
                  :step="axis.step"
                  @update:model-value="v => setAxisValue(currentModel!, axis.key, i - 1, Number(v ?? 0))"
                  @change="syncModel"
                />
              </div>
            </el-form-item>
          </el-form>

          <!-- 自转：先找中心、确认轴，再开始旋转；速度只在旋转时显示 -->
          <div class="panel-title">{{ t("scada.ed3dSpin") }}</div>
          <el-form label-width="76px" size="small" class="prop-form">
            <el-form-item :label="t('scada.ed3dSpinCenter')">
              <div class="vec3">
                <el-input-number
                  v-for="i in 3"
                  :key="i"
                  :model-value="spinOf(currentModel).center?.[i - 1] ?? 0"
                  :controls="false"
                  :step="0.1"
                  @update:model-value="v => setSpinCenter(currentModel!, i - 1, Number(v ?? 0))"
                />
              </div>
            </el-form-item>
            <div class="spin-tip">
              <el-button size="small" :icon="Aim" @click="findSpinCenter(currentModel!)">{{ t("scada.ed3dSpinFindCenter") }}</el-button>
              <span class="spin-hint">{{ t("scada.ed3dSpinCenterHint") }}</span>
            </div>
            <el-form-item :label="t('scada.ed3dSpinAxis')">
              <el-select :model-value="spinAxisOf(spinOf(currentModel))" size="small" @update:model-value="v => setSpinAxis(currentModel!, String(v))">
                <el-option label="X" value="x" />
                <el-option label="Y" value="y" />
                <el-option label="Z" value="z" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('scada.ed3dSpinEnable')">
              <el-switch :model-value="spinOf(currentModel).enabled === true" @update:model-value="v => toggleSpin(currentModel!, !!v)" />
            </el-form-item>
            <el-form-item v-if="spinOf(currentModel).enabled === true" :label="t('scada.ed3dSpinSpeed')">
              <el-input-number
                :model-value="spinOf(currentModel).speed ?? 30"
                :controls="false"
                :step="5"
                @update:model-value="v => setSpinSpeed(currentModel!, Number(v ?? 0))"
              />
            </el-form-item>
          </el-form>
        </template>

        <!-- 节点属性 -->
        <template v-else-if="currentNode">
          <div class="panel-title">{{ t("scada.ed3dNode") }}：{{ currentNode.nodeId }}</div>
          <el-form label-width="76px" size="small" class="prop-form">
            <el-form-item :label="t('scada.ed3dTitle')">
              <el-input v-model="currentNode.title" maxlength="40" />
            </el-form-item>
            <el-form-item :label="t('scada.ed3dVisible')">
              <el-switch v-model="currentNode.visible" :active-value="true" :inactive-value="false" @change="syncNode" />
            </el-form-item>
            <el-form-item v-for="axis in AXES" :key="`n-${axis.key}`" :label="t(`scada.ed3d${axis.label}`)">
              <div class="vec3">
                <el-input-number
                  v-for="i in 3"
                  :key="i"
                  :model-value="axisValue(currentNode, axis.key, i - 1)"
                  :controls="false"
                  :step="axis.step"
                  @update:model-value="v => setAxisValue(currentNode!, axis.key, i - 1, Number(v ?? 0))"
                  @change="syncNode"
                />
              </div>
            </el-form-item>
          </el-form>

          <!-- 自转：先找中心、确认轴，再开始旋转；速度只在旋转时显示 -->
          <div class="panel-title">{{ t("scada.ed3dSpin") }}</div>
          <el-form label-width="76px" size="small" class="prop-form">
            <el-form-item :label="t('scada.ed3dSpinCenter')">
              <div class="vec3">
                <el-input-number
                  v-for="i in 3"
                  :key="i"
                  :model-value="spinOf(currentNode).center?.[i - 1] ?? 0"
                  :controls="false"
                  :step="0.1"
                  @update:model-value="v => setSpinCenter(currentNode!, i - 1, Number(v ?? 0))"
                />
              </div>
            </el-form-item>
            <div class="spin-tip">
              <el-button size="small" :icon="Aim" @click="findSpinCenter(currentNode!)">{{ t("scada.ed3dSpinFindCenter") }}</el-button>
              <span class="spin-hint">{{ t("scada.ed3dSpinCenterHint") }}</span>
            </div>
            <el-form-item :label="t('scada.ed3dSpinAxis')">
              <el-select :model-value="spinAxisOf(spinOf(currentNode))" size="small" @update:model-value="v => setSpinAxis(currentNode!, String(v))">
                <el-option label="X" value="x" />
                <el-option label="Y" value="y" />
                <el-option label="Z" value="z" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('scada.ed3dSpinEnable')">
              <el-switch :model-value="spinOf(currentNode).enabled === true" @update:model-value="v => toggleSpin(currentNode!, !!v)" />
            </el-form-item>
            <el-form-item v-if="spinOf(currentNode).enabled === true" :label="t('scada.ed3dSpinSpeed')">
              <el-input-number
                :model-value="spinOf(currentNode).speed ?? 30"
                :controls="false"
                :step="5"
                @update:model-value="v => setSpinSpeed(currentNode!, Number(v ?? 0))"
              />
            </el-form-item>
          </el-form>

          <!-- 材质覆盖：只写用户改过的字段，其余保留模型自带 -->
          <div class="panel-title">{{ t("scada.ed3dMaterial") }}</div>
          <el-form label-width="76px" size="small" class="prop-form">
            <el-form-item :label="t('scada.ed3dColor')">
              <el-color-picker v-model="material.color" @change="syncNode" />
            </el-form-item>
            <el-form-item :label="t('scada.ed3dOpacity')">
              <el-slider
                v-model="material.opacity"
                :min="0"
                :max="1"
                :step="0.05"
                :show-tooltip="false"
                class="slider"
                @change="syncNode"
              />
            </el-form-item>
            <el-form-item :label="t('scada.ed3dMetalness')">
              <el-slider v-model="material.metalness" :min="0" :max="1" :step="0.05" class="slider" @change="syncNode" />
            </el-form-item>
            <el-form-item :label="t('scada.ed3dRoughness')">
              <el-slider v-model="material.roughness" :min="0" :max="1" :step="0.05" class="slider" @change="syncNode" />
            </el-form-item>
            <el-form-item :label="t('scada.ed3dWireframe')">
              <el-switch v-model="material.wireframe" @change="syncNode" />
            </el-form-item>
          </el-form>

          <!-- 事件：与 2D 事件共用一套动作语义（弹窗/切换画面同名同义），3D 节点当前只响应单击 -->
          <div class="panel-title">
            {{ t("scada.edEventSection") }}
            <el-tag size="small" effect="plain" class="panel-tag">{{ t("scada.edEventClick") }}</el-tag>
          </div>
          <el-form label-width="76px" size="small" class="prop-form">
            <el-form-item :label="t('scada.edActionKind')">
              <el-select v-model="click.type" @change="onClickTypeChange">
                <el-option value="none" :label="t('scada.ed3dClickNone')" />
                <el-option value="popup" :label="t('scada.edActionPopup')" />
                <el-option value="panel2d" :label="t('scada.ed3dClickPanel')" />
                <el-option value="scene3d" :label="t('scada.edActionScreen')" />
                <el-option value="url" :label="t('scada.edActionUrl')" />
                <el-option value="camera" :label="t('scada.ed3dClickCamera')" />
              </el-select>
            </el-form-item>
            <el-form-item
              v-if="click.type === 'popup' || click.type === 'panel2d' || click.type === 'scene3d'"
              :label="t('scada.edEventTarget')"
            >
              <!-- 目标画面：弹窗/侧滑面板只能承载 2D 画面，切换画面则 2D/3D 都可选；支持手输编码 -->
              <div class="event-row">
                <el-select
                  v-model="click.sceneCode"
                  filterable
                  clearable
                  allow-create
                  default-first-option
                  size="small"
                  :placeholder="t('scada.edEventTargetPick')"
                  @change="syncNode"
                >
                  <el-option
                    v-for="s in targetSceneOptions"
                    :key="s.sceneCode"
                    :label="`${s.sceneType === '3d' ? '[3D] ' : ''}${s.sceneName || s.sceneCode}（${s.sceneCode}）`"
                    :value="s.sceneCode"
                  >
                    <div class="scene-option">
                      <span class="scene-name">{{ s.sceneName || s.sceneCode }}</span>
                      <span class="scene-code">{{ s.sceneType === '3d' ? `[3D] ${s.sceneCode}` : s.sceneCode }}</span>
                      <span class="scene-status">{{ sceneStatus(s) }}</span>
                    </div>
                  </el-option>
                </el-select>
                <el-button
                  v-if="click.type === 'popup'"
                  size="small"
                  :loading="previewing === click.sceneCode"
                  :disabled="!click.sceneCode"
                  @click="previewTarget"
                >
                  {{ t("scada.edEventTargetPreview") }}
                </el-button>
              </div>
            </el-form-item>
            <el-form-item v-else-if="click.type === 'camera'" :label="t('scada.ed3dCamera')">
              <el-select v-model="click.cameraId" @change="syncNode">
                <el-option v-for="c in doc.cameras ?? []" :key="c.cameraId" :label="c.title || c.cameraId" :value="c.cameraId" />
              </el-select>
            </el-form-item>
            <!-- 打开链接：只允许站内路径，运行时 router.push（与 2D 事件同一套校验） -->
            <el-form-item v-else-if="click.type === 'url'" :label="t('scada.edEventUrl')">
              <el-input v-model="click.url" size="small" maxlength="512" :placeholder="t('scada.edEventUrlHint')" @change="syncNode" />
            </el-form-item>
            <el-form-item v-if="click.type === 'scene3d'" :label="t('scada.edEventFocus')">
              <el-input v-model="click.focus" size="small" maxlength="64" :placeholder="t('scada.edEventFocusHint')" @change="syncNode" />
            </el-form-item>
            <div v-if="targetWarning" class="target-hint">{{ targetWarning }}</div>
          </el-form>
        </template>

        <!-- 数据绑定：节点与模型根通用（模型根 id 就是 modelId），一条规则只改一个属性，求值链与 2D 完全同构 -->
        <template v-if="bindingTargetId">
          <div class="panel-title">{{ t("scada.ed3dBindings") }}</div>
          <div v-for="(b, bi) in targetBindings" :key="bi" class="bind-card">
            <div class="bind-head">
              <el-tag size="small" effect="plain">{{ propLabel(b.prop) }}</el-tag>
              <span class="bind-tag" :title="b.tag">{{ b.tag || t("scada.ed3dNoTag") }}</span>
              <el-button link type="danger" size="small" :icon="Delete" @click="removeBinding(bi)" />
            </div>
            <el-form label-width="64px" size="small" class="prop-form">
              <el-form-item :label="t('scada.ed3dProp')">
                <el-select v-model="b.prop" size="small" @change="onPropChange(b)">
                  <el-option v-for="p in PROP_OPTIONS" :key="p" :label="propLabel(p)" :value="p" />
                </el-select>
              </el-form-item>
              <el-form-item :label="t('scada.edPoint')">
                <div class="bind-point">
                  <el-input v-model="b.tag" size="small" :placeholder="t('scada.edPointPick')" />
                  <el-button size="small" :icon="Aim" @click="openPointPicker(b)" />
                </div>
              </el-form-item>
              <!-- 前置计算：只做算术（value*0.1 这类），比较与字符串判断走条件规则 -->
              <el-form-item :label="t('scada.edCalc')">
                <el-input
                  :model-value="b.calc ?? ''"
                  size="small"
                  maxlength="200"
                  :placeholder="t('scada.edCalcHint')"
                  @update:model-value="v => (b.calc = String(v ?? ''))"
                />
              </el-form-item>
            </el-form>
            <!-- 条件规则：按顺序命中第一条，全部未命中用兜底值 -->
            <div class="cond-head">
              <span>{{ t("scada.edConditions") }}</span>
              <el-button link type="primary" size="small" :icon="Plus" @click="addCondition(b)">
                {{ t("scada.edConditionAdd") }}
              </el-button>
            </div>
            <div v-for="(c, ci) in b.conditions ?? []" :key="ci" class="cond-row">
              <el-select v-model="c.op" size="small" class="cond-op">
                <el-option v-for="op in OPS" :key="op" :label="opLabelText(op)" :value="op" />
              </el-select>
              <el-input
                :model-value="valueText(c.val)"
                size="small"
                class="cond-val"
                :placeholder="t('scada.edVal')"
                @update:model-value="v => (c.val = parseCompare(c.op, String(v)) as any)"
              />
              <el-select
                v-if="enumOptionsOf(b)"
                :model-value="valueText(c.result)"
                size="small"
                class="cond-res"
                @update:model-value="v => (c.result = v)"
              >
                <el-option v-for="opt in enumOptionsOf(b) || []" :key="opt.value" :label="opt.label" :value="opt.value" />
              </el-select>
              <el-switch
                v-else-if="b.targetType === 'boolean'"
                :model-value="boolOf(c.result)"
                size="small"
                class="cond-res"
                @update:model-value="v => (c.result = !!v)"
              />
              <el-input
                v-else
                :model-value="valueText(c.result)"
                size="small"
                class="cond-res"
                :placeholder="t('scada.edResult')"
                @update:model-value="v => (c.result = parseValue(b.targetType, String(v)) as any)"
              />
              <el-button link type="danger" size="small" :icon="Delete" @click="removeCondition(b, ci)" />
            </div>

            <!-- 兜底值 / 无效值 / 启用 / 备注：与 2D 绑定面板同构，求值链已支持（binding3d） -->
            <el-form label-width="64px" size="small" class="prop-form">
              <el-form-item :label="t('scada.edDefault')">
                <!-- 枚举用下拉（文案按语言、写入仍存原值）；布尔用开关，与 2D 同构 -->
                <div class="bind-point">
                  <el-select v-if="enumOptionsOf(b)" :model-value="valueText(b.default)" size="small" @update:model-value="v => (b.default = v)">
                    <el-option v-for="opt in enumOptionsOf(b) || []" :key="opt.value" :label="opt.label" :value="opt.value" />
                  </el-select>
                  <el-switch
                    v-else-if="b.targetType === 'boolean'"
                    :model-value="boolOf(b.default)"
                    size="small"
                    @update:model-value="v => (b.default = !!v)"
                  />
                  <el-input
                    v-else
                    :model-value="valueText(b.default)"
                    size="small"
                    @update:model-value="v => (b.default = parseValue(b.targetType, String(v)))"
                  />
                  <!-- 与无效值行的清空按钮等宽占位，保证两行输入框右边界对齐 -->
                  <el-button link size="small" class="bind-clear-ghost" tabindex="-1">{{ t("scada.edClear") }}</el-button>
                </div>
              </el-form-item>
              <el-form-item :label="t('scada.edInvalid')">
                <div class="bind-point">
                  <el-select v-if="enumOptionsOf(b)" :model-value="valueText(b.invalid)" size="small" @update:model-value="v => (b.invalid = v)">
                    <el-option v-for="opt in enumOptionsOf(b) || []" :key="opt.value" :label="opt.label" :value="opt.value" />
                  </el-select>
                  <el-switch
                    v-else-if="b.targetType === 'boolean'"
                    :model-value="boolOf(b.invalid)"
                    size="small"
                    @update:model-value="v => (b.invalid = !!v)"
                  />
                  <el-input
                    v-else
                    :model-value="valueText(b.invalid)"
                    size="small"
                    :placeholder="t('scada.edInvalidHint')"
                    @update:model-value="v => (b.invalid = parseValue(b.targetType, String(v)))"
                  />
                  <el-button link size="small" :disabled="b.invalid === undefined" @click="b.invalid = undefined">
                    {{ t("scada.edClear") }}
                  </el-button>
                </div>
              </el-form-item>
              <el-form-item :label="t('scada.edEnabled')">
                <el-switch :model-value="b.enabled !== false" size="small" @update:model-value="v => (b.enabled = !!v)" />
              </el-form-item>
              <el-form-item :label="t('scada.remark')">
                <el-input
                  :model-value="b.remark ?? ''"
                  size="small"
                  maxlength="100"
                  @update:model-value="v => (b.remark = String(v ?? ''))"
                />
              </el-form-item>
            </el-form>
          </div>
          <el-button size="small" :icon="Plus" class="add-bind" @click="addBinding">
            {{ t("scada.edBindAdd") }}
          </el-button>
        </template>

        <!-- 问题：模型加载失败 / 节点找不到 -->
        <template v-if="issues.length">
          <div class="panel-title">{{ t("scada.issues") }}</div>
          <ul class="issue-list">
            <li v-for="(msg, i) in issues" :key="i">{{ msg }}</li>
          </ul>
        </template>
        </aside>
      </el-splitter-panel>
    </el-splitter>

    <!-- 模型选择弹窗：从文件列表挑 .glb -->
    <ModelPicker v-model="modelPicker" @select="addModel" />

    <!-- 采集器选点：与 2D 绑定共用同一个弹窗，回填带 `[采集器]` 前缀的规范 tag -->
    <RePointSelector v-model:visible="pointPicker" :multiple="false" @confirm="onPointPicked" />
  </div>
</template>

<script setup lang="ts">
/**
 * 3D 场景编辑器（最小可用版）：
 *   - 载入/新建 3D 画面（scene_type='3d'，正文 doc_json）；
 *   - 添加模型（媒体库 .glb）、节点树、变换/材质覆盖、点击行为、相机预设；
 *   - 保存调 scadaApi.scene.save（svgXml 留空、doc 整体提交），发布沿用 2D 流程。
 *
 * 与 three.js 的交互全部收敛到 runtime3d/scene3d-runtime：
 * doc 是唯一数据源，改完属性调 syncNode/syncModel 立即反映到场景。
 */
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";
import { ElMessage, ElMessageBox } from "element-plus";
import { Aim, ArrowDown, Back, Box, Delete, Document, Plus, Refresh, View } from "@element-plus/icons-vue";
import { scadaApi } from "@/api/config";
import type { ScadaSceneContent } from "@/api/config";
import { openScadaPopup } from "../runtime/popup-service";
import type { ConditionOp, PointDataType } from "../types/view-config";
import type { Binding3DEntry, Binding3DFile, Binding3DTargetType } from "../runtime3d/binding3d";
import { bareScadaTag } from "@/utils/scadaTag";
import type { ScadaPickedPoint } from "@/utils/scadaTag";
import { createScene3DRuntime, applyNodeMaterial, applyTransform } from "../runtime3d/scene3d-runtime";
import type { Scene3DNodeInfo, Scene3DRuntime } from "../runtime3d/scene3d-runtime";
import type { Scada3DModel, Scada3DNode, ScadaDoc3DFull, Spin3DConfig, Stage3D } from "../runtime3d/types";
import { DEFAULT_CAMERA } from "../runtime3d/types";
import { mediaStoredHref } from "../utils/media-url";
import { openScenePreview3D, sceneTabTitle, setSceneTabTitle } from "../utils/open-tab";
import ModelPicker from "./components/ModelPicker.vue";
import RePointSelector from "@/components/RePointSelector";

defineOptions({ name: "ScadaEdit3D" });

const { t, te } = useI18n();
const route = useRoute();
const router = useRouter();

/** 变换三轴定义：输入框按 position/rotation/scale 三个向量渲染 */
const AXES: Array<{ key: "position" | "rotation" | "scale"; label: "Position" | "Rotation" | "Scale"; step: number }> = [
  { key: "position", label: "Position", step: 0.1 },
  { key: "rotation", label: "Rotation", step: 0.05 },
  { key: "scale", label: "Scale", step: 0.1 }
];

const hostEl = ref<HTMLElement>();
const loading = ref(false);
const saving = ref(false);
const dirty = ref(false);
const modelPicker = ref(false);
const progress = reactive({ done: 0, total: 0 });
const issues = ref<string[]>([]);

/** 画面元信息 */
const meta = reactive({ id: 0, projectId: 0, projectCode: "", sceneCode: "", sceneName: "", versionNo: 0 });
/** 画面设置弹层（点顶部画面名弹出，与 2D 编辑器同位置） */
const infoPop = ref(false);

/** 3D 主文档：编辑期唯一数据源 */
const doc = reactive<ScadaDoc3DFull>({
  stage: defaultStage(),
  models: [],
  nodes: [],
  cameras: [{ ...DEFAULT_CAMERA }],
  lighting: {},
  hotspots: []
});

/** 当前选中：none / model / node */
const sel = reactive<{ kind: "none" | "model" | "node"; modelId: string; nodeId: string }>({
  kind: "none",
  modelId: "",
  nodeId: ""
});

/** 模型内命名节点（模型异步加载后刷新） */
const nodeInfos = ref<Scene3DNodeInfo[]>([]);
/** 当前相机预设 id */
const cameraId = ref("default");

/** three.js 实例放普通变量，不进 ref */
let runtime: Scene3DRuntime | null = null;

/** 缺省画面参数：1 单位 = 1 米，30fps 预算 */
function defaultStage(width = 1920, height = 1080): Stage3D {
  return {
    width,
    height,
    background: { type: "color", color: "#0b1220" },
    renderer: {
      antialias: true,
      pixelRatioMax: 2,
      toneMapping: "ACESFilmicToneMapping",
      toneMappingExposure: 1,
      shadowEnabled: true
    },
    units: { scale: "meter", up: "Y" },
    budget: { maxDrawCalls: 300, maxTriangles: 800000, targetFps: 30, minFps: 20 },
    grid: { visible: true }
  };
}

/* ---------------- 画面设置 ---------------- */

/** 背景色/宽高是与 doc.stage 双向同步的本地副本（el-input-number 要 number） */
const stageBg = computed({
  get: () => doc.stage?.background?.color ?? "#0b1220",
  set: (v: string) => {
    if (!doc.stage) doc.stage = defaultStage();
    doc.stage.background = { ...(doc.stage.background ?? { type: "color" }), type: "color", color: v || "#0b1220" };
  }
});
const stageWidth = computed({
  get: () => Number(doc.stage?.width ?? 1920),
  set: (v: number) => {
    if (!doc.stage) doc.stage = defaultStage();
    doc.stage.width = Math.max(320, Math.round(v || 1920));
  }
});
const stageHeight = computed({
  get: () => Number(doc.stage?.height ?? 1080),
  set: (v: number) => {
    if (!doc.stage) doc.stage = defaultStage();
    doc.stage.height = Math.max(240, Math.round(v || 1080));
  }
});

/** 画面设置变更：背景色立即改场景底色；宽高就是画布尺寸，改视图比例（与 2D 画布同义） */
function applyStage(): void {
  runtime?.setBackground(doc.stage?.background?.type === "transparent" ? null : stageBg.value);
  runtime?.setViewSize(stageWidth.value, stageHeight.value);
  dirty.value = true;
}

/** 画面设置弹层「应用」：立即生效并收起弹层（与 2D 同名交互） */
function applySceneSetting(): void {
  applyStage();
  infoPop.value = false;
}

/** 画布留白背景：跟随场景背景色（透明时露出页面底色），不再用死黑 #0b1220 */
const canvasMarginBg = computed(() =>
  doc.stage?.background?.type === "transparent" ? "var(--el-bg-color-page)" : stageBg.value
);

/* ---------------- 地面栅格 ---------------- */

/** 栅格是否显示（缺省显示：地面线给模型一个空间基准） */
const gridVisible = computed({
  get: () => doc.stage?.grid?.visible !== false,
  set: (v: boolean) => {
    if (!doc.stage) doc.stage = defaultStage();
    doc.stage.grid = { ...(doc.stage.grid ?? {}), visible: v };
  }
});

/** 自动格距：运行时按模型尺寸回传，作者没显式设置时显示这个值 */
const autoGridSize = ref(1);

/** 栅格格距（米）：未设置时显示自动值；清空即恢复自动（按模型尺寸推算） */
const gridSize = computed({
  get: () => Number(doc.stage?.grid?.size ?? autoGridSize.value),
  set: (v: number | null) => {
    if (!doc.stage) doc.stage = defaultStage();
    const grid = { ...(doc.stage.grid ?? {}) };
    if (v == null || !(Number(v) > 0)) delete grid.size;
    else grid.size = Math.max(0.1, Number(v));
    doc.stage.grid = grid;
  }
});

/** 栅格设置立即反映到场景（传 0 表示让运行时按模型尺寸自动推算） */
function applyGrid(): void {
  runtime?.setGrid(gridVisible.value, Number(doc.stage?.grid?.size ?? 0));
  dirty.value = true;
}

/* ---------------- 选中对象 ---------------- */

/** 左侧树节点：模型为父节点、命名节点为子节点，模型行可折叠 */
type ModelTreeNode = {
  key: string;
  kind: "model" | "node";
  modelId: string;
  nodeId: string;
  label: string;
  type: string;
  children?: ModelTreeNode[];
};

const modelTree = computed<ModelTreeNode[]>(() =>
  (doc.models ?? []).map(m => ({
    key: `model:${m.modelId}`,
    kind: "model",
    modelId: m.modelId,
    nodeId: "",
    label: m.title || m.modelId,
    type: "",
    children: nodesOfModel(m.modelId).map(n => ({
      key: `node:${n.nodeId}`,
      kind: "node",
      modelId: m.modelId,
      nodeId: n.nodeId,
      label: n.nodeId,
      type: n.type
    }))
  }))
);

const modelTreeRef = ref<{ setCurrentKey: (key?: string) => void } | null>(null);

/** 树里当前选中项：画布点选、列表点选都同步高亮 */
const currentTreeKey = computed(() => {
  if (sel.kind === "model") return `model:${sel.modelId}`;
  if (sel.kind === "node") return `node:${sel.nodeId}`;
  return "";
});

watch(
  [currentTreeKey, modelTree],
  () => {
    // 模型异步加载后树 data 会重建，高亮要重新打一次
    void nextTick(() => modelTreeRef.value?.setCurrentKey(currentTreeKey.value || undefined));
  },
  { immediate: true, flush: "post" }
);

/** 树节点点击：模型选中模型，命名节点选中节点 */
function onTreeClick(data: ModelTreeNode): void {
  if (data.kind === "model") selectModel(data.modelId);
  else selectNode(data.nodeId, data.modelId);
}

const currentModel = computed<Scada3DModel | null>(() =>
  sel.kind === "model" ? (doc.models ?? []).find(m => m.modelId === sel.modelId) ?? null : null
);

const currentNode = computed<Scada3DNode | null>(() =>
  sel.kind === "node" ? (doc.nodes ?? []).find(n => n.nodeId === sel.nodeId) ?? null : null
);

/** 选中节点的材质表单（节点没配材质时补一个空对象，改哪项才写哪项） */
const material = computed<NonNullable<Scada3DNode["material"]>>(() => {
  const cfg = currentNode.value;
  if (!cfg) return {};
  if (!cfg.material) cfg.material = { clonePerNode: true };
  return cfg.material;
});

/** 选中节点的点击行为（缺省不响应） */
const click = computed<NonNullable<Scada3DNode["onClick"]>>(() => {
  const cfg = currentNode.value;
  if (!cfg) return { type: "none" };
  if (!cfg.onClick) cfg.onClick = { type: "none" };
  return cfg.onClick;
});

/* ---------------- 点击事件：目标画面 ---------------- */

/** 目标画面候选（status/versionNo 用于提示是否已发布） */
const sceneOptions = ref<
  Array<{ sceneCode: string; sceneName?: string; sceneType?: string; status?: string; versionNo?: number }>
>([]);
/** 画面列表只拉一次（编辑器内新增的画面不常见，刷新页面即可） */
let scenesLoaded = false;

/** 加载目标画面列表：失败不阻断编辑，仍可手输编码 */
async function loadSceneOptions(): Promise<void> {
  if (scenesLoaded) return;
  scenesLoaded = true;
  try {
    const res: any = await scadaApi.scene.list({ page: 1, pageSize: 200 });
    sceneOptions.value = Array.isArray(res?.Data?.list) ? res.Data.list : [];
  } catch {
    sceneOptions.value = [];
  }
}

/** 目标画面状态：与 2D 事件一致，已发布显示版本号，其余显示草稿/下线 */
function sceneStatus(scene: { status?: string; versionNo?: number }): string {
  if (scene.status === "published") return `v${scene.versionNo ?? 1}`;
  if (scene.status === "offline") return t("scada.statusOffline");
  return t("scada.vDraft");
}

/** 目标候选：侧滑面板只能承载 2D 画面，弹窗与切换画面 2D/3D 都可选 */
const targetSceneOptions = computed(() =>
  click.value.type === "panel2d"
    ? sceneOptions.value.filter(item => item.sceneType !== "3d")
    : sceneOptions.value
);

/** 目标画面提示：自引用/未找到/未发布，与 2D 事件同一套文案 */
const targetWarning = computed(() => {
  const type = click.value.type;
  if (type !== "popup" && type !== "panel2d" && type !== "scene3d") return "";
  const code = String(click.value.sceneCode ?? "").trim();
  if (!code) return "";
  if (code === meta.sceneCode) return t("scada.edEventSelf");
  const scene = sceneOptions.value.find(item => item.sceneCode === code);
  if (!scene) return t("scada.edEventSceneUnknown");
  if (type === "panel2d" && scene.sceneType === "3d") return t("scada.ed3dTarget2dOnly");
  if (scene.status && scene.status !== "published") return t("scada.edEventUnpublished");
  return "";
});

/** 切换动作类型：清掉与当前类型无关的参数，避免旧值残留到 JSON */
function onClickTypeChange(): void {
  const cfg = click.value;
  if (cfg.type === "none" || cfg.type === "camera") cfg.sceneCode = "";
  if (cfg.type !== "camera") cfg.cameraId = "";
  if (cfg.type !== "scene3d") cfg.focus = "";
  if (cfg.type !== "url") cfg.url = "";
  syncNode();
}

/** 弹窗目标预览：走全局宿主读草稿，与 2D 事件的预览按钮同一实现 */
const previewing = ref("");
async function previewTarget(): Promise<void> {
  const code = String(click.value.sceneCode ?? "").trim();
  if (!code || previewing.value) return;
  previewing.value = code;
  try {
    await openScadaPopup({ code, preview: true });
  } finally {
    previewing.value = "";
  }
}

/* ---------------- 数据绑定 ---------------- */

/** 3D 可绑定属性 → 输出类型（决定求值归一与编辑控件）
 *  节点与模型根通用：整体变换用 vector3，分量用 number/angle，材质属性逐个列出 */
const PROP_TYPES: Record<string, Binding3DTargetType> = {
  visible: "boolean",
  position: "vector3",
  "position.x": "number",
  "position.y": "number",
  "position.z": "number",
  rotation: "vector3",
  "rotation.x": "angle",
  "rotation.y": "angle",
  "rotation.z": "angle",
  scale: "vector3",
  "scale.uniform": "number",
  "scale.x": "number",
  "scale.y": "number",
  "scale.z": "number",
  "spin.enabled": "boolean",
  "spin.speed": "number",
  renderOrder: "number",
  frustumCulled: "boolean",
  castShadow: "boolean",
  receiveShadow: "boolean",
  "material.color": "color",
  "material.emissive": "color",
  "material.emissiveIntensity": "number",
  "material.opacity": "number",
  "material.transparent": "boolean",
  "material.visible": "boolean",
  "material.metalness": "number",
  "material.roughness": "number",
  "material.wireframe": "boolean",
  "material.side": "enum",
  "material.depthTest": "boolean",
  "material.depthWrite": "boolean",
  "material.blending": "enum"
};

/** 属性下拉选项：顺序即新增绑定时的默认挑选顺序 */
const PROP_OPTIONS = Object.keys(PROP_TYPES);

/** 新绑定的兜底值：向量给零（缩放给一）、渲染面给正面，避免空值直接写坏属性 */
const PROP_DEFAULTS: Record<string, unknown> = {
  position: "0,0,0",
  rotation: "0,0,0",
  scale: "1,1,1",
  "scale.uniform": 1,
  "spin.enabled": false,
  "spin.speed": 30,
  "material.side": "front",
  "material.blending": "normal"
};

/** 枚举属性的可选值：label 是 i18n key（写入/比较仍用 value 原值），下拉按当前语言显示 */
const PROP_ENUMS: Record<string, Array<{ value: string; label: string }>> = {
  "material.side": [
    { value: "front", label: "scada.ed3dSideFront" },
    { value: "back", label: "scada.ed3dSideBack" },
    { value: "double", label: "scada.ed3dSideDouble" }
  ],
  "material.blending": [
    { value: "normal", label: "scada.ed3dBlendNormal" },
    { value: "additive", label: "scada.ed3dBlendAdditive" },
    { value: "subtractive", label: "scada.ed3dBlendSubtractive" },
    { value: "multiply", label: "scada.ed3dBlendMultiply" }
  ]
};

/** 属性显示名：i18n key + 轴后缀，未登记的直接显示原 prop */
const PROP_LABELS: Record<string, { key: string; suffix?: string }> = {
  visible: { key: "scada.ed3dVisible" },
  position: { key: "scada.ed3dPosition" },
  "position.x": { key: "scada.ed3dPosition", suffix: " X" },
  "position.y": { key: "scada.ed3dPosition", suffix: " Y" },
  "position.z": { key: "scada.ed3dPosition", suffix: " Z" },
  rotation: { key: "scada.ed3dRotation" },
  "rotation.x": { key: "scada.ed3dRotation", suffix: " X" },
  "rotation.y": { key: "scada.ed3dRotation", suffix: " Y" },
  "rotation.z": { key: "scada.ed3dRotation", suffix: " Z" },
  scale: { key: "scada.ed3dScale" },
  "scale.uniform": { key: "scada.ed3dScaleUniform" },
  "scale.x": { key: "scada.ed3dScale", suffix: " X" },
  "scale.y": { key: "scada.ed3dScale", suffix: " Y" },
  "scale.z": { key: "scada.ed3dScale", suffix: " Z" },
  "spin.enabled": { key: "scada.ed3dSpin" },
  "spin.speed": { key: "scada.ed3dSpinSpeed" },
  renderOrder: { key: "scada.ed3dRenderOrder" },
  frustumCulled: { key: "scada.ed3dFrustumCulled" },
  castShadow: { key: "scada.ed3dCastShadow" },
  receiveShadow: { key: "scada.ed3dReceiveShadow" },
  "material.color": { key: "scada.ed3dColor" },
  "material.emissive": { key: "scada.ed3dEmissive" },
  "material.emissiveIntensity": { key: "scada.ed3dEmissiveIntensity" },
  "material.opacity": { key: "scada.ed3dOpacity" },
  "material.transparent": { key: "scada.ed3dTransparent" },
  "material.visible": { key: "scada.ed3dMaterialVisible" },
  "material.metalness": { key: "scada.ed3dMetalness" },
  "material.roughness": { key: "scada.ed3dRoughness" },
  "material.wireframe": { key: "scada.ed3dWireframe" },
  "material.side": { key: "scada.ed3dSide" },
  "material.depthTest": { key: "scada.ed3dDepthTest" },
  "material.depthWrite": { key: "scada.ed3dDepthWrite" },
  "material.blending": { key: "scada.ed3dBlending" }
};

/** 条件算子全集（与 2D 同一条求值链，直接复用 matchCondition） */
const OPS: ConditionOp[] = ["eq", "ne", "gt", "gte", "lt", "lte", "between", "in", "nin", "isNull", "notNull", "regex", "always"];

/** 3D 绑定文件：编辑期响应式副本，保存时整体提交 */
const bindingRef = ref<Binding3DFile>(emptyBinding3D());

/** 空绑定文件 */
function emptyBinding3D(): Binding3DFile {
  return { version: "1.0", sceneCode: "", points: [], bindings: [] };
}

/** 载入内容里的 binding：只做结构兜底，条目原样保留（含未知字段） */
function normalizeBinding3D(raw: unknown): Binding3DFile {
  const file = (raw ?? {}) as Partial<Binding3DFile>;
  return {
    version: String(file.version ?? "1.0"),
    sceneCode: String(file.sceneCode ?? ""),
    points: Array.isArray(file.points) ? file.points : [],
    bindings: Array.isArray(file.bindings) ? file.bindings : [],
    runtime: file.runtime
  };
}

/** 当前绑定目标：节点 id 或模型根 id（模型根的 name 就是 modelId，运行时能查到） */
const bindingTargetId = computed(() => (sel.kind === "node" ? sel.nodeId : sel.kind === "model" ? sel.modelId : ""));

/** 当前选中对象的绑定条目（在 bindingRef 里按目标 id 过滤） */
const targetBindings = computed<Binding3DEntry[]>(() => {
  const id = bindingTargetId.value;
  return id ? (bindingRef.value.bindings ?? []).filter(entry => entry.nodeId === id) : [];
});

/** 属性显示名 */
function propLabel(prop: string): string {
  const meta = PROP_LABELS[prop];
  return meta ? `${t(meta.key)}${meta.suffix ?? ""}` : prop;
}

/** 切换属性：同步输出类型与合规兜底值，清掉旧条件结果 */
function onPropChange(entry: Binding3DEntry): void {
  entry.targetType = PROP_TYPES[entry.prop] ?? "string";
  entry.default = PROP_DEFAULTS[entry.prop] ?? "";
  for (const rule of entry.conditions ?? []) rule.result = "";
  dirty.value = true;
}

/** 枚举属性的候选值（label 已按当前语言翻译）；非枚举属性返回 null（模板据此切下拉/输入框） */
function enumOptionsOf(entry: Binding3DEntry): Array<{ label: string; value: string }> | null {
  const list = PROP_ENUMS[entry.prop];
  return list ? list.map(item => ({ label: t(item.label), value: item.value })) : null;
}

/** 条件算子显示名：语言包按当前语言出文案，未知算子回退原值 */
function opLabelText(op: string): string {
  const key = `scada.condOp.${op}`;
  return te(key) ? t(key) : op;
}

/** 布尔值显示：兼容 true/1 等历史写法（与 2D ValueEditor 同口径） */
function boolOf(value: unknown): boolean {
  if (value === true) return true;
  const text = String(value ?? "").trim().toLowerCase();
  return text === "true" || text === "1";
}

/* ---- 选点：复用 2D 绑定的采集器选点弹窗 ---- */

const pointPicker = ref(false);
/** 正在选点的绑定：弹窗开着时切节点也不会写错行 */
let pickingEntry: Binding3DEntry | null = null;

/** 打开选点弹窗（目标绑定固定） */
function openPointPicker(entry: Binding3DEntry): void {
  pickingEntry = entry;
  pointPicker.value = true;
}

/** 选点回调：规范 tag 写绑定，元信息并入 points（保存时随 binding 落库） */
function onPointPicked(list: ScadaPickedPoint[]): void {
  const picked = list[0];
  const entry = pickingEntry;
  pickingEntry = null;
  if (!picked || !entry) return;
  entry.tag = picked.tag;
  if (!bindingRef.value.points) bindingRef.value.points = [];
  const points = bindingRef.value.points;
  const bare = bareScadaTag(picked.remoteTag);
  const existing = points.find(point => bareScadaTag(point.tag) === bare);
  const meta = {
    tag: picked.remoteTag,
    pointName: picked.name || picked.remoteTag,
    dataType: (picked.dataType || "float") as PointDataType,
    unit: picked.unit,
    collectorId: picked.collectorId
  };
  if (existing) Object.assign(existing, meta);
  else points.push(meta);
  dirty.value = true;
}

/** 值 → 输入框文本（数组按逗号拼） */
function valueText(value: unknown): string {
  if (value === null || value === undefined) return "";
  if (Array.isArray(value)) return value.join(",");
  if (typeof value === "boolean") return value ? "true" : "false";
  return String(value);
}

/** 文本 → 绑定输出值：按目标类型归一，非法输入保留原文本交给运行期兜底 */
function parseValue(type: Binding3DTargetType, text: string): unknown {
  const raw = text.trim();
  if (!raw) return "";
  switch (type) {
    case "number":
    case "angle": {
      const num = Number(raw);
      return Number.isFinite(num) ? num : raw;
    }
    case "boolean":
      return raw === "true" || raw === "1";
    case "vector3": {
      const nums = raw.split(",").map(part => Number(part.trim()));
      return nums.length === 3 && nums.every(n => Number.isFinite(n)) ? nums : raw;
    }
    default:
      return raw;
  }
}

/** 文本 → 条件对比值：between/in/nin 存数组，其余按标量推断 */
function parseCompare(op: ConditionOp, text: string): unknown {
  if (op === "isNull" || op === "notNull" || op === "always") return undefined;
  const raw = text.trim();
  if (op === "between" || op === "in" || op === "nin") {
    return raw
      .split(/[,;]/)
      .map(part => part.trim())
      .filter(Boolean)
      .map(inferScalar);
  }
  return inferScalar(raw);
}

/** 标量推断：布尔字面量 → boolean，数字串 → number，其余保留文本 */
function inferScalar(text: string): unknown {
  if (text === "true") return true;
  if (text === "false") return false;
  if (text === "") return "";
  const num = Number(text);
  return Number.isFinite(num) ? num : text;
}

/** 新增一条绑定：挑第一个未占用的属性，默认不绑点位 */
function addBinding(): void {
  const target = bindingTargetId.value;
  if (!target) return;
  const used = new Set(targetBindings.value.map(entry => entry.prop));
  const prop = PROP_OPTIONS.find(key => !used.has(key)) ?? PROP_OPTIONS[0];
  if (!bindingRef.value.bindings) bindingRef.value.bindings = [];
  bindingRef.value.bindings.push({
    nodeId: target,
    prop,
    targetType: PROP_TYPES[prop] ?? "string",
    tag: "",
    conditions: [],
    default: PROP_DEFAULTS[prop] ?? ""
  });
  dirty.value = true;
}

/** 删除一条绑定（按当前目标视图的下标反查真实条目） */
function removeBinding(index: number): void {
  const entry = targetBindings.value[index];
  if (!entry) return;
  bindingRef.value.bindings = (bindingRef.value.bindings ?? []).filter(item => item !== entry);
  dirty.value = true;
}

/** 新增一条条件规则（顺序匹配，命中第一条） */
function addCondition(entry: Binding3DEntry): void {
  if (!entry.conditions) entry.conditions = [];
  entry.conditions.push({ op: "eq", val: "", result: "" });
  dirty.value = true;
}

/** 删除一条条件规则 */
function removeCondition(entry: Binding3DEntry, index: number): void {
  entry.conditions = (entry.conditions ?? []).filter((_, i) => i !== index);
  dirty.value = true;
}

/** 保存前整理点位清单：补上绑定用到但未登记的 tag，清掉没人引用的元信息 */
function syncPointList(): void {
  const file = bindingRef.value;
  const used = new Map<string, string>();
  for (const entry of file.bindings ?? []) {
    const tag = String(entry.tag ?? "").trim();
    if (!tag) continue;
    const bare = bareScadaTag(tag);
    if (bare && !used.has(bare)) used.set(bare, tag);
  }
  const points = (file.points ?? []).filter(point => used.has(bareScadaTag(point.tag)));
  for (const [bare, tag] of used) {
    if (!points.some(point => bareScadaTag(point.tag) === bare)) points.push({ tag, dataType: "float" });
  }
  file.points = points;
  file.sceneCode = meta.sceneCode;
}

/** 某模型下的命名节点 */
function nodesOfModel(modelId: string): Scene3DNodeInfo[] {
  return nodeInfos.value.filter(n => n.modelId === modelId);
}

/** 选中模型：确保变换结构存在，表单可直接绑定 */
function selectModel(modelId: string): void {
  sel.kind = "model";
  sel.modelId = modelId;
  sel.nodeId = "";
  const model = (doc.models ?? []).find(m => m.modelId === modelId);
  if (model) ensureTransform(model);
}

/** 选中节点：没有配置就补一条最小配置（nodeId + modelId），保存时随 doc 落库 */
function selectNode(nodeId: string, modelId: string): void {
  sel.kind = "node";
  sel.modelId = modelId;
  sel.nodeId = nodeId;
  ensureNodeCfg(nodeId, modelId);
}

/** 找/建节点配置 */
function ensureNodeCfg(nodeId: string, modelId: string): Scada3DNode {
  if (!doc.nodes) doc.nodes = [];
  let cfg = doc.nodes.find(n => n.nodeId === nodeId);
  if (!cfg) {
    cfg = { nodeId, modelId, visible: true };
    doc.nodes.push(cfg);
  }
  ensureTransform(cfg);
  return cfg;
}

/** 确保变换三个向量存在（模板直接绑定数组下标） */
function ensureTransform(target: Scada3DModel | Scada3DNode): void {
  if (!target.transform) target.transform = {};
  const tr = target.transform;
  tr.position = tr.position ?? [0, 0, 0];
  tr.rotation = tr.rotation ?? [0, 0, 0];
  tr.scale = tr.scale ?? [1, 1, 1];
}

/* ---------------- 变换 / 自转（面板按度，文档存弧度） ---------------- */

/** 面板显示值：rotation 文档存弧度、面板按度显示；position/scale 直通 */
function axisValue(target: Scada3DModel | Scada3DNode, key: "position" | "rotation" | "scale", index: number): number {
  const value = target.transform?.[key]?.[index] ?? (key === "scale" ? 1 : 0);
  return key === "rotation" ? Math.round(((value * 180) / Math.PI) * 100) / 100 : value;
}

/** 面板录入 → 文档：rotation 度转弧度，其余直通 */
function setAxisValue(target: Scada3DModel | Scada3DNode, key: "position" | "rotation" | "scale", index: number, value: number): void {
  const vec = target.transform?.[key];
  if (!vec) return;
  vec[index] = key === "rotation" ? (value * Math.PI) / 180 : value;
}

/** 自转目标的 id：模型用 modelId，节点用 nodeId（两者都带 modelId，所以用 nodeId 判别） */
function spinTargetId(target: Scada3DModel | Scada3DNode): string {
  return "nodeId" in target ? target.nodeId : target.modelId;
}

/** 读自转配置（不写 doc）：未配置时返回默认值供面板显示 */
function spinOf(target: Scada3DModel | Scada3DNode): Spin3DConfig {
  return target.spin ?? { enabled: false, axis: [0, 1, 0], speed: 30 };
}

/** 确保自转配置存在且三个字段完整 */
function ensureSpin(target: Scada3DModel | Scada3DNode): Spin3DConfig {
  if (!target.spin) target.spin = { enabled: false, axis: [0, 1, 0], speed: 30 };
  target.spin.axis = target.spin.axis ?? [0, 1, 0];
  target.spin.speed = target.spin.speed ?? 30;
  return target.spin;
}

/** 自转配置变更：写 doc + 立即同步运行时，并刷新轴辅助线 */
function applySpin(target: Scada3DModel | Scada3DNode): void {
  runtime?.setSpin(spinTargetId(target), target.spin?.enabled ? target.spin : null);
  refreshSpinAxis();
  dirty.value = true;
}

/** 开启/关闭自转：首次开启自动锁定包围盒中心，避免绕模型原点甩飞 */
function toggleSpin(target: Scada3DModel | Scada3DNode, on: boolean): void {
  const spin = ensureSpin(target);
  spin.enabled = on;
  if (on && !spin.center) {
    const center = runtime?.nodeCenter(spinTargetId(target));
    if (center) spin.center = center;
  }
  applySpin(target);
}

/** 轴下拉显示值：取绝对值最大的分量当主轴 */
function spinAxisOf(spin: Spin3DConfig): string {
  const [x, y, z] = spin.axis ?? [0, 1, 0];
  const abs = [Math.abs(x), Math.abs(y), Math.abs(z)];
  if (abs[0] >= abs[1] && abs[0] >= abs[2]) return "x";
  return abs[1] >= abs[2] ? "y" : "z";
}

/** 切主轴（正负方向用速度的正负号表达） */
function setSpinAxis(target: Scada3DModel | Scada3DNode, axis: string): void {
  const map: Record<string, [number, number, number]> = { x: [1, 0, 0], y: [0, 1, 0], z: [0, 0, 1] };
  ensureSpin(target).axis = map[axis] ?? [0, 1, 0];
  applySpin(target);
}

/** 速度（度/秒，负值反向） */
function setSpinSpeed(target: Scada3DModel | Scada3DNode, value: number): void {
  ensureSpin(target).speed = value;
  applySpin(target);
}

/** 找中心：取节点世界包围盒中心填进配置，之后仍可逐分量微调 */
function findSpinCenter(target: Scada3DModel | Scada3DNode): void {
  const center = runtime?.nodeCenter(spinTargetId(target));
  if (!center) {
    ElMessage.warning(t("scada.ed3dSpinNoCenter"));
    return;
  }
  ensureSpin(target).center = center;
  applySpin(target);
  ElMessage.success(t("scada.ed3dSpinCenterFound"));
}

/** 手调中心某一分量（未设中心时从原点开始） */
function setSpinCenter(target: Scada3DModel | Scada3DNode, index: number, value: number): void {
  const spin = ensureSpin(target);
  const center = spin.center ?? [0, 0, 0];
  center[index] = value;
  spin.center = center;
  applySpin(target);
}

/**
 * 刷新自转轴辅助线：选中模型/节点就显示（即使未开启自转），
 * 轴穿过旋转中心，作者先确认中心与轴，再点开始旋转。
 */
function refreshSpinAxis(): void {
  const target = currentModel.value ?? currentNode.value;
  runtime?.showSpinAxis(target ? spinTargetId(target) : null);
}

// 切换模型/节点或取消选中时，轴辅助线跟着刷新
watch([() => sel.kind, () => sel.modelId, () => sel.nodeId], () => refreshSpinAxis());

/** 模型变换立即反映到场景 */
function syncModel(): void {
  const model = currentModel.value;
  if (!model) return;
  const root = runtime?.objectOf(model.modelId);
  if (root) applyTransform(root, model.transform);
  dirty.value = true;
}

/** 节点变换/材质/可见性立即反映到场景 */
function syncNode(): void {
  const cfg = currentNode.value;
  if (!cfg) return;
  const obj = runtime?.objectOf(cfg.nodeId);
  if (obj) {
    obj.visible = cfg.visible !== false;
    applyTransform(obj, cfg.transform);
    if (cfg.material) applyNodeMaterial(obj, cfg.material);
  }
  dirty.value = true;
}

/* ---------------- 模型 ---------------- */

/** code 里只留字母数字下划线中划线，避免 modelId 带路径/空格 */
function sanitizeId(raw: string): string {
  return (raw || "")
    .replace(/\.[a-z0-9]+$/i, "")
    .replace(/[^\w-]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 60) || `model-${Date.now()}`;
}

/** 从媒体库 key 添加模型：url 存相对 /download 地址（换部署不改库）；只收 .glb */
function addModel(key: string): void {
  if (!/\.glb$/i.test(key.split(/[?#]/)[0].trim())) {
    ElMessage.warning(t("scada.ed3dGlbOnly"));
    return;
  }
  if (!doc.models) doc.models = [];
  const file = key.split("/").pop() || key;
  let modelId = sanitizeId(file);
  let n = 1;
  while (doc.models.some(m => m.modelId === modelId)) modelId = `${sanitizeId(file)}-${++n}`;
  doc.models.push({
    modelId,
    title: file,
    url: mediaStoredHref(key),
    compressed: "none",
    pickable: true
  });
  dirty.value = true;
  void rebuild();
}

/** 删除模型：连同它的节点配置一起删 */
function removeModel(modelId: string): void {
  doc.models = (doc.models ?? []).filter(m => m.modelId !== modelId);
  doc.nodes = (doc.nodes ?? []).filter(n => n.modelId !== modelId);
  if (sel.modelId === modelId) sel.kind = "none";
  dirty.value = true;
  void rebuild();
}

/* ---------------- 相机 ---------------- */

/** 适配视图：把全部模型框进视野（导入后看不到模型时一键找回） */
function fitView(): void {
  runtime?.fitView();
}

/** 切换相机预设（编辑器里立即应用，不改 doc） */
function pickCamera(): void {
  runtime?.applyCamera(cameraId.value);
}

/** 以当前视角覆盖当前相机预设（相机位置 + 控制目标） */
function saveCurrentView(): void {
  if (!runtime) return;
  if (!doc.cameras?.length) doc.cameras = [{ ...DEFAULT_CAMERA }];
  const preset = doc.cameras.find(c => c.cameraId === cameraId.value) ?? doc.cameras[0];
  const p = runtime.camera.position;
  const tgt = runtime.controls.target;
  preset.position = [round3(p.x), round3(p.y), round3(p.z)];
  preset.target = [round3(tgt.x), round3(tgt.y), round3(tgt.z)];
  preset.fov = runtime.camera.fov;
  dirty.value = true;
  ElMessage.success(t("common.saveSuccess"));
}

/** 坐标保留 3 位小数，避免 doc 里出现一长串浮点尾数 */
function round3(v: number): number {
  return Math.round(v * 1000) / 1000;
}

/* ---------------- 装配 ---------------- */

/** 刷新节点树（模型异步加载完成后调用） */
function refreshNodeInfos(): void {
  nodeInfos.value = runtime?.listNodes() ?? [];
}

/** 重建 three.js 场景（增删模型后调用；属性修改不重建） */
async function rebuild(): Promise<void> {
  runtime?.dispose();
  runtime = null;
  nodeInfos.value = [];
  issues.value = [];
  progress.done = 0;
  progress.total = (doc.models ?? []).length;
  const container = hostEl.value;
  if (!container) return;
  runtime = await createScene3DRuntime(container, doc, {
    onNodeClick: hit => {
      if (hit.modelId) selectNode(hit.nodeId, hit.modelId);
    },
    // 栅格只给编辑器当空间基准，运行/预览页不画
    showGrid: true,
    onIssue: msg => issues.value.push(msg),
    onGridStep: step => {
      autoGridSize.value = step;
    },
    onProgress: (done, total) => {
      progress.done = done;
      progress.total = total;
      refreshNodeInfos();
      // 模型加载完成后才能取到中心，这里补一次轴辅助线
      refreshSpinAxis();
    }
  });
  runtime.applyCamera(cameraId.value);
  // 模型全部就绪后再刷一次，保证节点树完整
  refreshNodeInfos();
  // 重建后恢复当前选中对象的轴辅助线
  refreshSpinAxis();
}

/** 重新拉当前画面内容并重建（工具栏刷新） */
async function reload(): Promise<void> {
  await boot();
}

/** 内容 → 本地 doc（未知字段原样保留，保存不丢） */
function setDoc(next: ScadaDoc3DFull): void {
  const fallback = defaultStage(Number(doc.stage?.width ?? 1920), Number(doc.stage?.height ?? 1080));
  doc.stage = next.stage ? { ...fallback, ...next.stage } : fallback;
  doc.models = Array.isArray(next.models) ? next.models : [];
  doc.nodes = Array.isArray(next.nodes) ? next.nodes : [];
  doc.cameras = Array.isArray(next.cameras) && next.cameras.length ? next.cameras : [{ ...DEFAULT_CAMERA }];
  doc.lighting = next.lighting ?? {};
  doc.hotspots = Array.isArray(next.hotspots) ? next.hotspots : [];
  for (const key of Object.keys(next)) {
    if (!(key in doc)) (doc as any)[key] = (next as any)[key];
  }
  cameraId.value = doc.cameras[0]?.cameraId ?? "default";
}

/**
 * 页面启动：
 *   - target 是数字按 id 取草稿；否则按编码取（编码不存在视为新建，从 query 取预填参数）；
 *   - 内容里的 doc 为空时给出默认舞台，保证编辑器开箱可用。
 */
async function boot(): Promise<void> {
  const target = String(route.params.target ?? "");
  const qCode = String(route.query.sceneCode ?? "");
  const qName = String(route.query.sceneName ?? "");
  const qProject = Number(route.query.projectId ?? 0);
  const qWidth = Number(route.query.width ?? 0);
  const qHeight = Number(route.query.height ?? 0);

  meta.id = 0;
  meta.projectId = qProject;
  meta.projectCode = String(route.query.projectCode ?? "");
  meta.sceneCode = qCode || (/^\d+$/.test(target) ? "" : target);
  meta.sceneName = qName;
  meta.versionNo = 0;
  bindingRef.value = emptyBinding3D();
  sel.kind = "none";
  dirty.value = false;
  issues.value = [];
  setDoc({});

  // 新建：先用 query 的画布尺寸铺默认舞台
  if (!/^\d+$/.test(target)) {
    setDoc({ stage: defaultStage(qWidth || 1920, qHeight || 1080) });
  }

  loading.value = true;
  try {
    const res: any = await scadaApi.scene.content(
      /^\d+$/.test(target) ? { id: Number(target), preview: true } : { sceneCode: target || meta.sceneCode, preview: true }
    );
    const content: ScadaSceneContent = res?.Data;
    if (content) {
      meta.id = content.id;
      meta.projectId = content.projectId;
      meta.projectCode = content.projectCode ?? meta.projectCode;
      meta.sceneCode = content.sceneCode;
      meta.sceneName = content.sceneName || meta.sceneName;
      meta.versionNo = content.versionNo;
      bindingRef.value = normalizeBinding3D(content.binding);
      const rawDoc = (content.doc ?? {}) as ScadaDoc3DFull;
      setDoc(rawDoc);
      // 3D 文件缺画布参数时用 scene 行回填，避免保存时把宽高写回 1920
      if (!rawDoc.stage?.width && content.stage) {
        doc.stage = defaultStage(content.stage.width || 1920, content.stage.height || 1080);
      }
    }
  } catch {
    // 编码不存在（新建）或没有草稿：按新建处理，预填参数已在上面就位
    if (/^\d+$/.test(target)) {
      ElMessage.error(t("scada.edNeedScene"));
      return;
    }
  } finally {
    loading.value = false;
  }

  if (!meta.sceneCode) {
    ElMessage.error(t("scada.edNeedScene"));
    return;
  }
  if (!meta.projectId) {
    ElMessage.error(t("scada.edNoProject"));
    return;
  }
  await rebuild();
  // 与 2D 一致：boot 拿到真实画面名后主动补一次标题（watch 兜后续改名）
  syncEditorTabTitle();
}

/**
 * 标签标题：{画面名}-编辑。
 * 刷新后标签是按路由 meta 重建的（只剩「编辑组态」），拿到真实画面名后补回来，与 2D 编辑器一致。
 */
function syncEditorTabTitle(): void {
  const name = meta.sceneName || meta.sceneCode;
  if (!name) return;
  setSceneTabTitle(route.path, sceneTabTitle(name, t("scada.actionEdit")));
}

// 画面设置里改名、boot 拉到内容，都会反映到 meta.sceneName，标签跟着走
watch(() => meta.sceneName, syncEditorTabTitle);

/* ---------------- 保存 / 发布 ---------------- */

/** 保存草稿：3D 走 doc（svgXml 传空串），绑定原样带回 */
async function save(silent = false): Promise<boolean> {
  if (!meta.projectId) {
    ElMessage.error(t("scada.edNoProject"));
    return false;
  }
  if (!meta.sceneName.trim()) {
    ElMessage.error(t("scada.edNeedName"));
    return false;
  }
  saving.value = true;
  try {
    // 点位清单按绑定引用重建，避免存下没人用的元信息
    syncPointList();
    const res: any = await scadaApi.scene.save({
      id: meta.id || undefined,
      projectId: meta.projectId,
      sceneCode: meta.sceneCode,
      sceneName: meta.sceneName.trim(),
      sceneType: "3d",
      stageWidth: Number(doc.stage?.width ?? 1920),
      stageHeight: Number(doc.stage?.height ?? 1080),
      bgColor: doc.stage?.background?.color ?? "#0b1220",
      svgXml: "",
      doc: JSON.parse(JSON.stringify(doc)),
      binding: JSON.parse(JSON.stringify(bindingRef.value))
    });
    const data = res?.Data ?? {};
    meta.id = Number(data.id ?? meta.id);
    meta.versionNo = Number(data.versionNo ?? meta.versionNo);
    dirty.value = false;
    if (!silent) ElMessage.success(t("scada.edSaveOk", { v: meta.versionNo }));
    return true;
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.edSaveFailed"));
    return false;
  } finally {
    saving.value = false;
  }
}

/** 预览：有改动先保存，再在框架标签栏打开 3D 预览页（与 2D 同一套流程） */
async function openPreview(): Promise<void> {
  if (dirty.value || !meta.id) {
    const ok = await save(true);
    if (!ok) return;
  }
  openScenePreview3D(router, meta.sceneCode, meta.sceneName, t("scada.edPreview"));
}

/** 发布：有未保存修改先保存，确认后生成新版本 */
async function publish(): Promise<void> {
  if (!meta.id || dirty.value) {
    const ok = await save(true);
    if (!ok) return;
  }
  if (!meta.id) return;
  try {
    await ElMessageBox.confirm(t("scada.publishConfirm", { name: meta.sceneName }), t("common.warning"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel")
    });
  } catch {
    return;
  }
  try {
    const res: any = await scadaApi.scene.publish({ id: meta.id });
    meta.versionNo = Number(res?.Data?.versionNo ?? meta.versionNo);
    ElMessage.success(t("scada.publishOk", { version: meta.versionNo }));
  } catch (e: any) {
    ElMessage.error(e?.message ?? t("scada.publishFailed"));
  }
}

/** 返回画面列表 */
function backToScreen(): void {
  void router.push("/scada/screen").catch(() => undefined);
}

onMounted(() => {
  void boot();
  void loadSceneOptions();
});

onBeforeUnmount(() => {
  runtime?.dispose();
  runtime = null;
});
</script>

<style lang="scss" scoped>
/* 编辑器根容器：纵向铺满视口 */
.scada-edit3d {
  display: flex;
  flex-direction: column;
  height: calc(100vh - 130px);
  padding: 10px;
  background: var(--el-bg-color);
}

/* 顶部工具栏 */
.ed-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
  padding-bottom: 8px;

  .scene-title {
    display: inline-flex;
    gap: 4px;
    align-items: center;
    max-width: 260px;
    padding: 2px 6px;
    overflow: hidden;
    font-size: 14px;
    font-weight: 600;
    color: var(--el-text-color-primary);
    text-overflow: ellipsis;
    white-space: nowrap;
    cursor: pointer;
    background: transparent;
    border: none;
    border-radius: 4px;

    &:hover {
      background: var(--el-fill-color-light);
    }

    .el-icon {
      flex: none;
      font-size: 12px;
      color: var(--el-text-color-secondary);
    }
  }

  .grow {
    flex: 1;
  }

  /* 栅格格距输入：固定窄宽，与按钮行对齐 */
  .grid-size {
    width: 88px;
  }
}

/* 三栏主体：左右两栏可拖拽改宽（与 2D 编辑器同一套 splitter 交互） */
.ed-body {
  flex: 1;
  min-height: 0;

  /* 面板自己管滚动，避免 splitter 面板再套一层滚动条 */
  :deep(.el-splitter-panel) {
    overflow: hidden;
  }

  /* 分隔条自带拖拽热区，补上左右拖拽光标提示 */
  :deep(.el-splitter-bar__dragger) {
    cursor: col-resize;
  }
}

/* 左右侧栏共用：铺满 splitter 面板 */
.ed-left,
.ed-right {
  display: flex;
  box-sizing: border-box;
  flex-direction: column;
  gap: 6px;
  width: 100%;
  height: 100%;
  padding: 8px;
  overflow: auto;
  background: var(--el-fill-color-blank);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
}

/* 面板小标题 */
.panel-title {
  margin-top: 4px;
  font-size: 12px;
  font-weight: 600;
  color: var(--el-text-color-regular);
}

/* 事件标题旁的触发方式标签 */
.panel-tag {
  margin-left: 6px;
  font-weight: 400;
}

/* 模型 / 节点树：模型为父节点，命名节点为子节点 */
.tree-node {
  display: flex;
  flex: 1;
  gap: 6px;
  align-items: center;
  min-width: 0;
  padding-right: 2px;
  font-size: 13px;

  .node-icon {
    flex: none;
  }

  .node-label {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .node-kind {
    flex: none;
    font-size: 11px;
    color: var(--el-text-color-secondary);
  }

  .node-del {
    flex: none;
    margin-left: auto;
  }
}

/* 树本体：透明背景、行高紧凑，与左侧面板其它内容对齐 */
.ed-left :deep(.el-tree) {
  font-size: 13px;
  background: transparent;
}

.ed-left :deep(.el-tree-node__content) {
  height: 26px;
  border-radius: 4px;
}

/* 画面设置弹层：名称 / 画布宽高 / 背景 + 应用（与 2D 同一种表单） */
.scene-form {
  .sf-row {
    display: flex;
    gap: 8px;
    align-items: center;
    margin-bottom: 8px;
  }

  .sf-label {
    flex: 0 0 64px;
    font-size: 12px;
    color: var(--el-text-color-regular);
    text-align: right;
  }

  .sf-foot {
    text-align: right;
  }
}

/* 画布：占满中间；真正的渲染画布由运行时按画布尺寸比例居中，多余区域留白 */
.ed-canvas {
  position: relative;
  box-sizing: border-box;
  width: 100%;
  height: 100%;
  overflow: hidden;
  background: var(--el-bg-color-page);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;

  /* 视图边界：给画布描一圈细边，作者能看出实际画面范围 */
  :deep(canvas) {
    display: block;
    box-shadow: 0 0 0 1px rgb(148 163 184 / 35%);
  }
}

/* 属性表单：压缩行距 */
.prop-form {
  :deep(.el-form-item) {
    margin-bottom: 8px;
  }
}

/* 三个分量的输入行 */
.vec3 {
  display: flex;
  gap: 4px;
  width: 100%;

  .el-input-number {
    flex: 1;
    min-width: 0;
  }
}

/* 滑杆压缩 */
.slider {
  width: 100%;
}

/* 相机行 */
.cam-row {
  display: flex;
  gap: 6px;

  .cam-pick {
    flex: 1;
  }
}

/* 事件目标画面行：下拉 + 预览按钮（与 2D 事件一致） */
.event-row {
  display: flex;
  gap: 4px;
  width: 100%;

  .el-select {
    flex: 1;
    min-width: 0;
  }
}

/* 事件目标提示：自引用/未发布/编码不存在 */
.target-hint {
  margin: -2px 0 8px 76px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--el-color-warning);
}

/* 自转：找中心按钮 + 说明一行排开 */
.spin-tip {
  display: flex;
  gap: 6px;
  align-items: center;
  margin: 0 0 6px 76px;
}

.spin-hint {
  font-size: 12px;
  line-height: 1.4;
  color: var(--el-text-color-secondary);
}

/* 目标画面下拉项：名称/编码/状态三列，与 2D 事件一致 */
.scene-option {
  display: flex;
  gap: 8px;
  align-items: center;

  .scene-name {
    max-width: 150px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .scene-code {
    font-size: 11px;
    color: var(--el-text-color-secondary);
  }

  .scene-status {
    margin-left: auto;
    font-size: 11px;
    color: var(--el-text-color-secondary);
  }
}

/* 绑定卡片：一条规则一卡 */
.bind-point {
  display: flex;
  gap: 4px;
  width: 100%;

  .el-input,
  .el-select {
    flex: 1;
    min-width: 0;
  }
}

/* 兜底值行与无效值行的清空按钮等宽占位，保证两行右边界对齐 */
.bind-clear-ghost {
  visibility: hidden;
  pointer-events: none;
}

.bind-card {
  padding: 6px 8px;
  background: var(--el-fill-color-blank);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;

  .prop-form {
    margin-top: 4px;
  }
}

/* 卡片头：属性 tag + 点位 + 删除 */
.bind-head {
  display: flex;
  gap: 6px;
  align-items: center;

  .bind-tag {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    font-size: 12px;
    color: var(--el-text-color-secondary);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
}

/* 条件区标题行：标题 + 添加按钮 */
.cond-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-top: 4px;
  margin-top: 4px;
  font-size: 12px;
  color: var(--el-text-color-regular);
  border-top: 1px dashed var(--el-border-color-lighter);

  .el-button {
    padding: 0;
  }
}

/* 一条条件：算子 + 对比值 + 结果 + 删除，窄面板挤在一行 */
.cond-row {
  display: flex;
  gap: 4px;
  align-items: center;
  margin-top: 4px;

  .cond-op {
    /* 算子名按语言显示（中文最长 4 字），给足宽度不截断 */
    width: 88px;
    flex: none;
  }

  .cond-val,
  .cond-res {
    flex: 1;
    min-width: 0;
  }
}

/* 添加绑定按钮铺满 */
.add-bind {
  width: 100%;
}

/* 问题列表 */
.issue-list {
  margin: 0;
  padding-left: 16px;
  font-size: 12px;
  line-height: 1.8;
  color: var(--el-color-warning);
}
</style>
