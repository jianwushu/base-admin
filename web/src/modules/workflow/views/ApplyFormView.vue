<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowLeft } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  getInstanceDetail,
  listApplyCatalog,
  listDeptOptions,
  listUserOptions,
  saveDraft,
  startApply,
  type DeptOption,
  type FormField,
  type SelfAssigneeNode,
  type UserOption,
  type WfInstance,
} from '../api'
import DocumentForm from '../components/DocumentForm.vue'
import { initFormData, validateFormData, type DocMetaItem } from '../utils/form'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()

type Mode = 'new' | 'draft' | 'resubmit'
const mode = computed<Mode>(() => (route.query.resubmitId ? 'resubmit' : route.query.draftId ? 'draft' : 'new'))
const from = computed(() => String(route.query.from || 'apply'))

const loading = ref(false)
const saving = ref(false)
const notFound = ref(false)
const dirty = ref(false)
let ready = false

const defName = ref('')
const defKey = ref('')
const defVersion = ref(0)
const instNo = ref('')
const draftId = ref('')
const resubmitId = ref('')
const fields = ref<FormField[]>([])
const selfNodes = ref<SelfAssigneeNode[]>([])
const users = ref<UserOption[]>([])
const depts = ref<DeptOption[]>([])

const form = reactive({
  title: '',
  summary: '',
  formData: {} as Record<string, any>,
  selfAssignees: {} as Record<string, string[]>,
})

function today(): string {
  const d = new Date()
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

const meta = computed<DocMetaItem[]>(() => {
  const u = auth.user
  const deptName = depts.value.find((d) => d.id === u?.deptId)?.name || '-'
  return [
    { label: t('workflow.apply.applicant'), value: u?.nickname || u?.username || '-' },
    { label: t('workflow.apply.applicantDept'), value: deptName },
    { label: t('workflow.apply.applyDate'), value: today() },
    { label: t('workflow.apply.instNo'), value: instNo.value || t('workflow.apply.instNoPlaceholder'), muted: !instNo.value },
  ]
})

watch(
  () => [form.title, form.summary, JSON.stringify(form.formData), JSON.stringify(form.selfAssignees)],
  () => {
    if (ready) dirty.value = true
  },
)

function applyInstance(inst: WfInstance | null) {
  form.title = inst?.title || defName.value || ''
  form.summary = inst?.summary || ''
  const base = initFormData(fields.value)
  form.formData = { ...base, ...(inst?.formData || {}) }
  const selfMap: Record<string, string[]> = {}
  for (const n of selfNodes.value) {
    const existing = inst?.selfAssignees?.[n.nodeKey]
    selfMap[n.nodeKey] = Array.isArray(existing) ? [...existing] : []
  }
  form.selfAssignees = selfMap
}

async function load() {
  loading.value = true
  notFound.value = false
  ready = false
  try {
    const [u, d] = await Promise.all([
      listUserOptions().catch(() => [] as UserOption[]),
      listDeptOptions().catch(() => [] as DeptOption[]),
    ])
    users.value = u || []
    depts.value = d || []

    if (mode.value === 'new') {
      const key = String(route.query.defKey || '')
      const list = key ? (await listApplyCatalog().catch(() => [])) || [] : []
      const item = list.find((c) => c.defKey === key) || null
      if (!item) {
        notFound.value = true
        return
      }
      defName.value = item.defName
      defKey.value = item.defKey
      defVersion.value = item.version
      fields.value = item.formSchema || []
      selfNodes.value = item.selfAssigneeNodes || []
      applyInstance(null)
    } else {
      const id = String(mode.value === 'draft' ? route.query.draftId : route.query.resubmitId)
      if (!id) {
        notFound.value = true
        return
      }
      const detail = await getInstanceDetail(id)
      const inst = detail.instance
      defName.value = inst.defName
      defKey.value = inst.defKey
      defVersion.value = inst.version
      if (mode.value === 'draft') {
        instNo.value = inst.instNo
        draftId.value = inst.id
      }
      if (mode.value === 'resubmit') resubmitId.value = inst.id
      fields.value = detail.formSchema || []
      selfNodes.value = (detail.graph?.nodes || [])
        .filter((n) => n.type === 'approve' && n.approverType === 'initiator_self')
        .map((n) => ({ nodeKey: n.id, nodeName: n.name }))
      applyInstance(inst)
    }
    await nextTick()
    dirty.value = false
  } catch {
    notFound.value = true
  } finally {
    ready = true
    loading.value = false
  }
}

function goBack() {
  router.push(from.value === 'mine' ? '/workflow/mine' : '/workflow/apply')
}

async function onSaveDraft() {
  if (!form.title.trim()) {
    ElMessage.warning(t('workflow.apply.required', { label: t('workflow.apply.titleLabel') }))
    return
  }
  saving.value = true
  try {
    const inst = await saveDraft({
      id: mode.value === 'draft' ? draftId.value : undefined,
      defKey: defKey.value,
      title: form.title,
      formData: form.formData,
      selfAssignees: form.selfAssignees,
    })
    if (mode.value === 'new') {
      draftId.value = inst.id
      instNo.value = inst.instNo || ''
      dirty.value = false
      router.replace({ path: route.path, query: { draftId: inst.id, from: from.value } })
    } else {
      dirty.value = false
    }
    ElMessage.success(t('workflow.apply.draftSaved'))
  } finally {
    saving.value = false
  }
}

async function onSubmit() {
  if (!form.title.trim()) {
    ElMessage.warning(t('workflow.apply.required', { label: t('workflow.apply.titleLabel') }))
    return
  }
  const err = validateFormData(fields.value, form.formData, t)
  if (err) {
    ElMessage.warning(err)
    return
  }
  for (const n of selfNodes.value) {
    if (!(form.selfAssignees[n.nodeKey] || []).length) {
      ElMessage.warning(t('workflow.apply.required', { label: `${n.nodeName} - ${t('workflow.apply.selfAssignee')}` }))
      return
    }
  }
  saving.value = true
  try {
    const payload: Record<string, any> = {
      defKey: defKey.value,
      title: form.title,
      summary: form.summary,
      formData: form.formData,
      selfAssignees: form.selfAssignees,
    }
    if (mode.value === 'draft' && draftId.value) payload.draftId = draftId.value
    if (mode.value === 'resubmit' && resubmitId.value) payload.resubmitInstanceId = resubmitId.value
    await startApply(payload)
    dirty.value = false
    ElMessage.success(t('workflow.apply.started'))
    goBack()
  } finally {
    saving.value = false
  }
}

onBeforeRouteLeave(async () => {
  if (!dirty.value) return true
  try {
    await ElMessageBox.confirm(t('workflow.apply.leaveConfirm'), t('workflow.common.tip'), { type: 'warning' })
    return true
  } catch {
    return false
  }
})

onMounted(load)
</script>

<template>
  <div class="wf-apply-page">
    <div class="wf-apply-head">
      <div class="wf-apply-head-left">
        <el-tooltip :content="t('workflow.common.back')" placement="bottom">
          <el-button :icon="ArrowLeft" circle size="small" @click="goBack" />
        </el-tooltip>
        <span class="wf-apply-title">{{ defName || t('workflow.apply.formTitle') }}</span>
        <span v-if="defKey" class="wf-apply-code">{{ defKey }} · v{{ defVersion }}</span>
        <el-tag v-if="mode === 'draft'" size="small" type="info" effect="plain">{{ t('workflow.status.draft') }}</el-tag>
        <el-tag v-else-if="mode === 'resubmit'" size="small" type="warning" effect="plain">{{ t('workflow.mine.resubmit') }}</el-tag>
      </div>
      <div class="wf-apply-head-right">
        <el-button v-if="mode !== 'resubmit'" :loading="saving" :disabled="notFound" @click="onSaveDraft">
          {{ t('workflow.apply.draft') }}
        </el-button>
        <el-button type="primary" :loading="saving" :disabled="notFound" @click="onSubmit">
          {{ t('workflow.apply.submit') }}
        </el-button>
      </div>
    </div>

    <div v-loading="loading" class="wf-apply-body">
      <el-result v-if="notFound && !loading" icon="warning" :title="t('workflow.apply.noDef')">
        <template #extra>
          <el-button type="primary" @click="goBack">{{ t('workflow.apply.backToCatalog') }}</el-button>
        </template>
      </el-result>
      <div v-else class="wf-apply-sheet">
        <DocumentForm
          v-model="form.formData"
          v-model:title="form.title"
          v-model:summary="form.summary"
          :fields="fields"
          :meta="meta"
          :users="users"
          :depts="depts"
        />
        <section v-if="selfNodes.length > 0" class="wf-doc-section">
          <div class="wf-doc-section-title">{{ t('workflow.apply.selfAssignee') }}</div>
          <div class="wf-doc-grid">
            <div v-for="n in selfNodes" :key="n.nodeKey" class="wf-doc-line is-single">
              <div class="wf-doc-row">
                <div class="wf-doc-label"><span class="wf-doc-req">*</span>{{ n.nodeName }}</div>
                <div class="wf-doc-value">
                  <el-select
                    v-model="form.selfAssignees[n.nodeKey]"
                    multiple
                    filterable
                    :placeholder="t('workflow.apply.selectUsers')"
                    class="w-full"
                  >
                    <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
                  </el-select>
                </div>
              </div>
            </div>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>

<style scoped>
.wf-apply-page {
  display: flex;
  flex-direction: column;
  height: 100%;
  background: #f1f5f9;
}
.wf-apply-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 20px;
  background: #fff;
  border-bottom: 1px solid #e2e8f0;
  flex-shrink: 0;
}
.wf-apply-head-left {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.wf-apply-title {
  font-size: 15px;
  font-weight: 600;
  color: #1e293b;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wf-apply-code {
  font-size: 12px;
  color: #94a3b8;
  white-space: nowrap;
}
.wf-apply-head-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}
.wf-apply-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 20px;
}
.wf-apply-sheet {
  max-width: 1120px;
  margin: 0 auto;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 10px;
  padding: 22px 26px;
}
</style>
