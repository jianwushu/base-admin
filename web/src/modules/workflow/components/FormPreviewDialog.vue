<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { ArrowLeft } from '@element-plus/icons-vue'
import { simulateVersion, type DeptOption, type FormField, type GraphNode, type SimulateResult, type UserOption } from '../api'
import { initFormData, validateFormData } from '../utils/form'
import DynamicForm from './DynamicForm.vue'

const props = withDefaults(defineProps<{
  modelValue: boolean
  defName?: string
  fields?: FormField[]
  nodes?: GraphNode[]
  users?: UserOption[]
  depts?: DeptOption[]
  versionId?: string
  ensureSaved?: () => Promise<string | null>
}>(), {
  defName: '',
  fields: () => [],
  nodes: () => [],
  versionId: '',
})

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'result', res: SimulateResult | null): void
  (e: 'focus-node', nodeId: string): void
}>()
const { t } = useI18n()

const tab = ref<'applicant' | 'approver' | 'simulate'>('applicant')

const applicantTitle = ref('')
const applicantSummary = ref('')
const applicantData = ref<Record<string, any>>({})
const applicantError = ref('')

const approverNodeId = ref('')
const approverData = ref<Record<string, any>>({})

const simData = ref<Record<string, any>>({})
const simResult = ref<SimulateResult | null>(null)
const simRunning = ref(false)
const simError = ref('')

const fields = computed(() => props.fields || [])
const approveNodes = computed(() => (props.nodes || []).filter((n) => n.type === 'approve'))
const approverNode = computed(() => approveNodes.value.find((n) => n.id === approverNodeId.value) || null)
const approverPerms = computed(() => approverNode.value?.fieldPerms || {})

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    tab.value = 'applicant'
    applicantTitle.value = props.defName || ''
    applicantSummary.value = ''
    applicantError.value = ''
    applicantData.value = initFormData(fields.value)
    approverData.value = initFormData(fields.value)
    approverNodeId.value = approveNodes.value[0]?.id || ''
    simData.value = initFormData(fields.value)
    simResult.value = null
    simError.value = ''
    emit('result', null)
  },
)

function close() {
  emit('update:modelValue', false)
}

function submitApplicant() {
  if (!applicantTitle.value.trim()) {
    applicantError.value = t('workflow.apply.required', { label: t('workflow.apply.titleLabel') })
    ElMessage.warning(applicantError.value)
    return
  }
  const err = validateFormData(fields.value, applicantData.value, t)
  if (err) {
    applicantError.value = err
    ElMessage.warning(err)
    return
  }
  applicantError.value = ''
  ElMessage.success(t('workflow.preview.submitOk'))
}

async function runSimulate() {
  if (simRunning.value) return
  simRunning.value = true
  simError.value = ''
  try {
    const vid = props.ensureSaved ? await props.ensureSaved() : props.versionId
    if (!vid) {
      simError.value = t('workflow.preview.saveFailed')
      return
    }
    const res = await simulateVersion(vid, { formData: simData.value })
    simResult.value = res
    emit('result', res)
  } catch (e: any) {
    simError.value = e?.message || t('workflow.preview.simulateFailed')
  } finally {
    simRunning.value = false
  }
}
</script>

<template>
  <el-dialog
    :model-value="modelValue"
    fullscreen
    :show-close="false"
    class="wf-pv-dialog"
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
  >
    <template #header>
      <div class="wf-pv-head">
        <div class="wf-pv-head-left">
          <el-button link :icon="ArrowLeft" @click="close">{{ t('workflow.preview.exit') }}</el-button>
          <span class="wf-pv-divider" />
          <span class="wf-pv-name">{{ defName || t('workflow.design.title') }}</span>
          <el-tag size="small" effect="plain">{{ t('workflow.preview.badge') }}</el-tag>
        </div>
        <el-radio-group v-model="tab" size="default">
          <el-radio-button value="applicant">{{ t('workflow.preview.applicant') }}</el-radio-button>
          <el-radio-button value="approver">{{ t('workflow.preview.approver') }}</el-radio-button>
          <el-radio-button value="simulate">{{ t('workflow.preview.simulate') }}</el-radio-button>
        </el-radio-group>
        <div class="wf-pv-head-right">{{ t('workflow.preview.previewHint') }}</div>
      </div>
    </template>

    <div class="wf-pv">
      <!-- 申请人视角 -->
      <div v-if="tab === 'applicant'" class="wf-pv-stage">
        <div class="wf-pv-sheet">
          <div class="wf-pv-sheet-title">{{ t('workflow.apply.formTitle') }}</div>
          <div class="wf-pv-form">
            <div class="wf-pv-field">
              <div class="wf-pv-label"><span class="wf-pv-req">*</span>{{ t('workflow.apply.titleLabel') }}</div>
              <el-input v-model="applicantTitle" maxlength="200" show-word-limit :placeholder="t('workflow.apply.titlePlaceholder')" />
            </div>
            <div class="wf-pv-field">
              <div class="wf-pv-label">{{ t('workflow.apply.summary') }}</div>
              <el-input v-model="applicantSummary" maxlength="500" :placeholder="t('workflow.apply.summaryPlaceholder')" />
            </div>
          </div>
          <div class="wf-pv-sheet-divider" />
          <DynamicForm v-if="fields.length > 0" v-model="applicantData" :fields="fields" :users="users" :depts="depts" />
          <el-empty v-else :description="t('workflow.preview.noFields')" :image-size="60" />
          <div v-if="applicantError" class="wf-pv-error">{{ applicantError }}</div>
          <div class="wf-pv-actions">
            <el-button type="primary" @click="submitApplicant">{{ t('workflow.apply.submit') }}</el-button>
            <span class="wf-pv-actions-tip">{{ t('workflow.preview.submitTip') }}</span>
          </div>
        </div>
      </div>

      <!-- 审批人视角 -->
      <div v-else-if="tab === 'approver'" class="wf-pv-stage">
        <div v-if="approveNodes.length === 0" class="wf-pv-sheet">
          <el-empty :description="t('workflow.preview.noApproveNode')" />
        </div>
        <div v-else class="wf-pv-sheet">
          <div class="wf-pv-sheet-head">
            <div>
              <div class="wf-pv-sheet-title">{{ t('workflow.preview.approverTitle') }}</div>
              <div class="wf-pv-sub">{{ t('workflow.preview.approverHint') }}</div>
            </div>
            <el-select v-model="approverNodeId" style="width: 220px" :placeholder="t('workflow.preview.selectNode')">
              <el-option v-for="n in approveNodes" :key="n.id" :label="n.name || n.id" :value="n.id" />
            </el-select>
          </div>
          <div class="wf-pv-legend">
            <span class="wf-pv-legend-title">{{ t('workflow.preview.permLegend') }}</span>
            <span class="wf-pv-legend-item is-edit">{{ t('workflow.preview.permEdit') }}</span>
            <span class="wf-pv-legend-item is-read">{{ t('workflow.preview.permRead') }}</span>
            <span class="wf-pv-legend-item is-hide">{{ t('workflow.preview.permHide') }}</span>
          </div>
          <div class="wf-pv-form">
            <div class="wf-pv-field">
              <div class="wf-pv-label">{{ t('workflow.apply.titleLabel') }}</div>
              <el-input :model-value="defName" disabled />
            </div>
          </div>
          <div class="wf-pv-sheet-divider" />
          <DynamicForm
            v-if="fields.length > 0"
            v-model="approverData"
            :fields="fields"
            approval-mode
            :show-perm-badges="true"
            :field-perms="approverPerms"
            :users="users"
            :depts="depts"
          />
          <el-empty v-else :description="t('workflow.preview.noFields')" :image-size="60" />
        </div>
      </div>

      <!-- 流程试跑 -->
      <div v-else class="wf-pv-stage wf-pv-stage-wide">
        <div class="wf-pv-cols">
          <div class="wf-pv-card">
            <div class="wf-pv-card-title">{{ t('workflow.preview.simForm') }}</div>
            <div class="wf-pv-sub">{{ t('workflow.preview.runHint') }}</div>
            <DynamicForm v-if="fields.length > 0" v-model="simData" :fields="fields" :users="users" :depts="depts" />
            <el-empty v-else :description="t('workflow.preview.noFields')" :image-size="50" />
            <div v-if="simError" class="wf-pv-error">{{ simError }}</div>
            <div class="wf-pv-actions">
              <el-button type="primary" :loading="simRunning" @click="runSimulate">{{ t('workflow.design.simulateRun') }}</el-button>
            </div>
          </div>
          <div class="wf-pv-card">
            <div class="wf-pv-card-title">{{ t('workflow.design.simulateResult') }}</div>
            <el-alert v-for="(w, i) in simResult?.warnings || []" :key="i" :title="w" type="warning" :closable="false" class="mb-2" />
            <div v-if="!simResult" class="wf-pv-placeholder">{{ t('workflow.preview.noResult') }}</div>
            <template v-else>
              <div v-if="simResult.steps.length === 0" class="wf-pv-placeholder">{{ t('workflow.design.noSteps') }}</div>
              <el-timeline v-else class="pt-1">
                <el-timeline-item
                  v-for="s in simResult.steps"
                  :key="s.nodeId"
                  :type="s.skipped ? 'info' : 'primary'"
                  :timestamp="t(`workflow.nodeType.${s.nodeType}`)"
                >
                  <div class="flex items-center gap-2 flex-wrap">
                    <span class="font-medium text-slate-700">{{ s.nodeName }}</span>
                    <el-tag v-if="s.approveMode" size="small" effect="plain">{{ t(`workflow.mode.${s.approveMode}`) }}</el-tag>
                    <el-tag v-if="s.skipped" size="small" type="info">{{ t('workflow.design.skipped') }}</el-tag>
                    <el-button link type="primary" size="small" @click="emit('focus-node', s.nodeId)">{{ t('workflow.preview.locate') }}</el-button>
                  </div>
                  <div v-if="s.assignees && s.assignees.length > 0" class="mt-1 text-xs text-slate-500">
                    {{ t('workflow.design.approvedCount') }}：
                    <span v-for="(a, ai) in s.assignees" :key="a.id">
                      {{ a.nickname || a.username }}{{ a.originalName ? `（代理自 ${a.originalName}）` : '' }}{{ ai < s.assignees.length - 1 ? '、' : '' }}
                    </span>
                  </div>
                </el-timeline-item>
              </el-timeline>
            </template>
          </div>
        </div>
      </div>
    </div>
  </el-dialog>
</template>

<style scoped>
.wf-pv-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 0 20px;
  height: 56px;
  border-bottom: 1px solid #e2e8f0;
  background: #fff;
}
.wf-pv-head-left {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.wf-pv-divider {
  width: 1px;
  height: 16px;
  background: #e2e8f0;
}
.wf-pv-name {
  font-size: 15px;
  font-weight: 600;
  color: #1e293b;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wf-pv-head-right {
  width: 200px;
  text-align: right;
  font-size: 12px;
  color: #94a3b8;
}
.wf-pv {
  height: 100%;
  overflow: auto;
  background: #f1f5f9;
  padding: 24px;
  box-sizing: border-box;
}
.wf-pv-stage {
  max-width: 880px;
  margin: 0 auto;
}
.wf-pv-stage-wide {
  max-width: 1240px;
}
.wf-pv-sheet {
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 10px;
  padding: 24px 28px;
}
.wf-pv-sheet-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 12px;
}
.wf-pv-sheet-title {
  font-size: 17px;
  font-weight: 600;
  color: #1e293b;
  margin-bottom: 4px;
}
.wf-pv-sub {
  font-size: 12px;
  color: #94a3b8;
  margin-bottom: 12px;
}
.wf-pv-sheet-head .wf-pv-sub {
  margin-bottom: 0;
}
.wf-pv-form {
  display: grid;
  grid-template-columns: 1fr;
  gap: 12px;
}
.wf-pv-field {
  display: flex;
  flex-direction: column;
  gap: 5px;
}
.wf-pv-label {
  font-size: 13px;
  color: #475569;
}
.wf-pv-req {
  color: #dc2626;
  margin-right: 3px;
}
.wf-pv-sheet-divider {
  height: 1px;
  background: #eef2f7;
  margin: 18px 0;
}
.wf-pv-legend {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 14px;
}
.wf-pv-legend-title {
  font-size: 12px;
  color: #64748b;
}
.wf-pv-legend-item {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 4px;
}
.wf-pv-legend-item.is-edit {
  color: #2563eb;
  background: #eff6ff;
}
.wf-pv-legend-item.is-read {
  color: #64748b;
  background: #f1f5f9;
}
.wf-pv-legend-item.is-hide {
  color: #dc2626;
  background: #fef2f2;
}
.wf-pv-error {
  margin-top: 12px;
  font-size: 13px;
  color: #dc2626;
}
.wf-pv-actions {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: 20px;
  padding-top: 16px;
  border-top: 1px solid #eef2f7;
}
.wf-pv-actions-tip {
  font-size: 12px;
  color: #94a3b8;
}
.wf-pv-cols {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 16px;
  align-items: start;
}
.wf-pv-card {
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 10px;
  padding: 18px 20px;
}
.wf-pv-card-title {
  font-size: 14px;
  font-weight: 600;
  color: #1e293b;
  margin-bottom: 6px;
}
.wf-pv-placeholder {
  font-size: 13px;
  color: #94a3b8;
  padding: 32px 0;
  text-align: center;
}
</style>

<style>
.wf-pv-dialog .el-dialog__header {
  padding: 0;
  margin: 0;
}
.wf-pv-dialog .el-dialog__body {
  padding: 0;
  height: calc(100vh - 56px);
  overflow: hidden;
}
</style>
