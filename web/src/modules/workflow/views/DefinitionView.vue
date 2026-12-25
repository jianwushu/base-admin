<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useDict } from '@/kernel/composables/useDict'
import { resolveDictLabel } from '@/kernel/i18n'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTime } from '@/utils/time'
import {
  createDefinition,
  createDraftVersion,
  deleteDefinition,
  exportDefinition,
  importDefinition,
  listBizObjectOptions,
  listDefinitions,
  listVersions,
  rollbackVersion,
  setDefinitionStatus,
  updateDefinition,
  type BizObjectOption,
  type DefinitionExportPayload,
  type WfDefinition,
  type WfDefinitionVersion,
} from '../api'
import ScopeDialog from '../components/ScopeDialog.vue'

const { t } = useI18n()
const router = useRouter()
const categoryDict = useDict('wf_category')

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listDefinitions, {
  keyword: '',
  category: '',
  status: '',
})

const columnDefs = computed<ColumnDef[]>(() => [
  { key: 'code', label: t('workflow.definitions.code'), locked: true },
  { key: 'name', label: t('workflow.definitions.name') },
  { key: 'category', label: t('workflow.definitions.category') },
  { key: 'bizType', label: t('workflow.definitions.bizType') },
  { key: 'version', label: t('workflow.definitions.version') },
  { key: 'status', label: t('workflow.definitions.status') },
  { key: 'description', label: t('workflow.definitions.description') },
  { key: 'updatedAt', label: t('workflow.definitions.updatedAt') },
])
const { visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.definitions.list', columnDefs)

const bizObjects = ref<BizObjectOption[]>([])

const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)
const form = reactive({
  code: '',
  name: '',
  category: 'general',
  bizType: '',
  description: '',
  icon: '',
  sort: 0,
  startScope: 'custom' as 'all' | 'custom',
  allowWithdraw: false,
})

const scopeVisible = ref(false)
const scopeDefId = ref('')

const versionsVisible = ref(false)
const versions = ref<WfDefinitionVersion[]>([])
const versionsDef = ref<WfDefinition | null>(null)

const fileInput = ref<HTMLInputElement | null>(null)

function openDialog(row?: WfDefinition) {
  editingId.value = row?.id || ''
  form.code = row?.code || ''
  form.name = row?.name || ''
  form.category = row?.category || 'general'
  form.bizType = row?.bizType || ''
  form.description = row?.description || ''
  form.icon = row?.icon || ''
  form.sort = row?.sort ?? 0
  form.startScope = (row?.startScope as 'all' | 'custom') || 'custom'
  form.allowWithdraw = !!row?.settings?.allowWithdrawAfterFirstApprove
  dialogVisible.value = true
}

async function submit() {
  if (!form.code.trim() || !form.name.trim()) {
    ElMessage.warning(t('workflow.apply.required', { label: t('workflow.definitions.name') }))
    return
  }
  saving.value = true
  try {
    const payload = {
      code: form.code.trim(),
      name: form.name.trim(),
      category: form.category,
      bizType: form.bizType,
      description: form.description,
      icon: form.icon,
      sort: form.sort,
      startScope: form.startScope,
      settings: { allowWithdrawAfterFirstApprove: form.allowWithdraw },
    }
    if (editingId.value) {
      await updateDefinition(editingId.value, payload)
      ElMessage.success(t('common.success'))
      dialogVisible.value = false
      await load()
    } else {
      const def = await createDefinition(payload)
      ElMessage.success(t('common.success'))
      dialogVisible.value = false
      await load()
      if (def?.id) goDesign(def.id)
    }
  } finally {
    saving.value = false
  }
}

function goDesign(defId: string, versionId?: string) {
  router.push({ path: '/workflow/definitions/design', query: versionId ? { id: defId, versionId } : { id: defId } })
}

async function onToggleStatus(row: WfDefinition) {
  const next = row.status === 1 ? 0 : 1
  const confirmText = next === 1 ? t('workflow.definitions.enableConfirm') : t('workflow.definitions.disableConfirm')
  try {
    await ElMessageBox.confirm(confirmText, t('common.tip'), { type: 'warning' })
  } catch {
    return
  }
  if (next === 1 && !row.activeVersionId) {
    ElMessage.warning(t('workflow.definitions.noVersionTip'))
    return
  }
  await setDefinitionStatus(row.id, next as 0 | 1)
  ElMessage.success(next === 1 ? t('workflow.definitions.enabledMsg') : t('workflow.definitions.disabledMsg'))
  await load()
}

async function onDelete(row: WfDefinition) {
  try {
    await ElMessageBox.confirm(t('workflow.definitions.deleteConfirm', { name: row.name }), t('common.tip'), { type: 'warning' })
  } catch {
    return
  }
  await deleteDefinition(row.id)
  ElMessage.success(t('workflow.definitions.deleted'))
  await load()
}

async function onExport(row: WfDefinition) {
  const payload = await exportDefinition(row.id)
  const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `workflow-${row.code}.json`
  a.click()
  URL.revokeObjectURL(url)
}

function triggerImport() {
  fileInput.value?.click()
}

async function onFileChange(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  try {
    const text = await file.text()
    const payload = JSON.parse(text) as DefinitionExportPayload
    await importDefinition(payload)
    ElMessage.success(t('workflow.definitions.imported'))
    await load()
  } catch {
    ElMessage.error(t('workflow.definitions.importInvalid'))
  }
}

async function openVersions(row: WfDefinition) {
  versionsDef.value = row
  versions.value = await listVersions(row.id)
  versionsVisible.value = true
}

async function onNewDraft() {
  if (!versionsDef.value) return
  const ver = await createDraftVersion(versionsDef.value.id)
  ElMessage.success(t('workflow.design.draftCreated'))
  versionsVisible.value = false
  goDesign(versionsDef.value.id, ver.id)
}

async function onRollback(row: WfDefinitionVersion) {
  try {
    await ElMessageBox.confirm(t('workflow.definitions.rollbackConfirm', { version: row.version }), t('common.tip'), { type: 'warning' })
  } catch {
    return
  }
  await rollbackVersion(row.id)
  ElMessage.success(t('workflow.definitions.rolledBack'))
  if (versionsDef.value) versions.value = await listVersions(versionsDef.value.id)
  await load()
}

function versionTagType(status: string): 'success' | 'info' | 'warning' {
  if (status === 'published') return 'success'
  if (status === 'archived') return 'info'
  return 'warning'
}

onMounted(async () => {
  await load()
  bizObjects.value = (await listBizObjectOptions().catch(() => [])) || []
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="visibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="columnDefs"
    :total="total"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetColumns"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="search">
        <el-form-item :label="t('workflow.common.keyword')">
          <el-input v-model="query.keyword" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('workflow.definitions.category')">
          <el-select v-model="query.category" clearable style="width: 130px">
            <el-option v-for="d in categoryDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('workflow.common.status')">
          <el-select v-model="query.status" clearable style="width: 110px">
            <el-option :label="t('workflow.common.enabled')" value="1" />
            <el-option :label="t('workflow.common.disabled')" value="0" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('workflow.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('workflow.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'workflow:definition:import'" :icon="Upload" @click="triggerImport">{{ t('workflow.definitions.import') }}</el-button>
      <el-button v-perm="'workflow:definition:add'" type="primary" :icon="Plus" @click="openDialog()">{{ t('workflow.definitions.create') }}</el-button>
      <input ref="fileInput" type="file" accept=".json,application/json" class="hidden" @change="onFileChange" />
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isVisible('code')" :label="t('workflow.definitions.code')" prop="code" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isVisible('name')" :label="t('workflow.definitions.name')" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="goDesign(row.id)">{{ row.name }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('category')" :label="t('workflow.definitions.category')" width="100">
        <template #default="{ row }">{{ categoryDict.find((d) => d.value === row.category) ? resolveDictLabel(categoryDict.find((d) => d.value === row.category)!) : row.category }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('bizType')" :label="t('workflow.definitions.bizType')" min-width="130">
        <template #default="{ row }">
          <span v-if="row.bizType">{{ bizObjects.find((b) => b.code === row.bizType)?.name || row.bizType }}</span>
          <span v-else class="text-slate-400">{{ t('workflow.definitions.general') }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('version')" :label="t('workflow.definitions.version')" min-width="170">
        <template #default="{ row }">
          <span v-if="row.activeVersion > 0" class="mr-2">v{{ row.activeVersion }}</span>
          <el-tag v-if="row.latestVersionStatus" size="small" :type="versionTagType(row.latestVersionStatus)">
            {{ t(`workflow.definitions.${row.latestVersionStatus}`) }}
          </el-tag>
          <span v-if="row.activeVersion === 0" class="text-xs text-slate-400 ml-1">{{ t('workflow.definitions.noVersion') }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('status')" :label="t('workflow.definitions.status')" width="90">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
            {{ row.status === 1 ? t('workflow.common.enabled') : t('workflow.common.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('description')" :label="t('workflow.definitions.description')" prop="description" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isVisible('updatedAt')" :label="t('workflow.definitions.updatedAt')" min-width="150">
        <template #default="{ row }">{{ formatDateTime(row.updatedAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('workflow.common.actions')" width="300" fixed="right">
        <template #default="{ row }">
          <div class="flex items-center gap-2 flex-wrap">
            <el-button v-perm="'workflow:definition:edit'" link type="primary" @click="goDesign(row.id)">{{ t('workflow.definitions.design') }}</el-button>
            <el-button v-perm="'workflow:definition:edit'" link type="primary" @click="openDialog(row)">{{ t('workflow.common.edit') }}</el-button>
            <el-button v-perm="'workflow:definition:list'" link type="primary" @click="openVersions(row)">{{ t('workflow.definitions.versions') }}</el-button>
            <el-button v-perm="'workflow:definition:scope'" link type="primary" @click="scopeDefId = row.id; scopeVisible = true">{{ t('workflow.definitions.scope') }}</el-button>
            <el-button v-perm="'workflow:definition:edit'" link :type="row.status === 1 ? 'warning' : 'success'" @click="onToggleStatus(row)">
              {{ row.status === 1 ? t('workflow.definitions.disable') : t('workflow.definitions.enable') }}
            </el-button>
            <el-button v-perm="'workflow:definition:export'" link type="primary" @click="onExport(row)">{{ t('workflow.definitions.export') }}</el-button>
            <el-button v-perm="'workflow:definition:remove'" link type="danger" @click="onDelete(row)">{{ t('workflow.common.delete') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="editingId ? t('workflow.definitions.edit') : t('workflow.definitions.create')" width="620px">
        <el-form label-width="120px">
          <el-form-item :label="t('workflow.definitions.code')" required>
            <el-input v-model="form.code" :disabled="!!editingId" :placeholder="t('workflow.definitions.codePlaceholder')" maxlength="64" />
          </el-form-item>
          <el-form-item :label="t('workflow.definitions.name')" required>
            <el-input v-model="form.name" :placeholder="t('workflow.definitions.namePlaceholder')" maxlength="128" />
          </el-form-item>
          <el-form-item :label="t('workflow.definitions.category')">
            <el-select v-model="form.category" class="w-full">
              <el-option v-for="d in categoryDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('workflow.definitions.bizType')">
            <el-select v-model="form.bizType" clearable class="w-full">
              <el-option :label="t('workflow.definitions.general')" value="" />
              <el-option v-for="b in bizObjects" :key="b.code" :label="`${b.name} (${b.code})`" :value="b.code" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('workflow.definitions.description')">
            <el-input v-model="form.description" type="textarea" :rows="2" maxlength="500" :placeholder="t('workflow.definitions.descPlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('workflow.definitions.sort')">
            <el-input-number v-model="form.sort" :min="0" :max="9999" />
          </el-form-item>
          <el-form-item :label="t('workflow.definitions.startScope')">
            <el-radio-group v-model="form.startScope">
              <el-radio value="all">{{ t('workflow.definitions.allUsers') }}</el-radio>
              <el-radio value="custom">{{ t('workflow.definitions.custom') }}</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item :label="t('workflow.definitions.allowWithdraw')">
            <el-checkbox v-model="form.allowWithdraw">{{ t('workflow.definitions.allowWithdraw') }}</el-checkbox>
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>

      <el-drawer v-model="versionsVisible" :title="t('workflow.definitions.versions')" size="520px">
        <div class="mb-3">
          <el-button v-perm="'workflow:definition:edit'" type="primary" size="small" @click="onNewDraft">{{ t('workflow.definitions.newVersion') }}</el-button>
        </div>
        <el-table :data="versions" size="small" border>
          <el-table-column :label="t('workflow.definitions.version')" width="70">
            <template #default="{ row }">v{{ row.version }}</template>
          </el-table-column>
          <el-table-column :label="t('workflow.definitions.status')" width="90">
            <template #default="{ row }">
              <el-tag size="small" :type="versionTagType(row.status)">{{ t(`workflow.definitions.${row.status}`) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('workflow.definitions.publishNote')" prop="publishNote" min-width="120" show-overflow-tooltip />
          <el-table-column label="Time" min-width="140">
            <template #default="{ row }">{{ formatDateTime(row.publishedAt || row.createdAt) }}</template>
          </el-table-column>
          <el-table-column :label="t('workflow.common.actions')" width="140">
            <template #default="{ row }">
              <el-button link type="primary" size="small" @click="versionsVisible = false; goDesign(row.defId, row.id)">{{ t('workflow.common.view') }}</el-button>
              <el-button
                v-if="row.status === 'archived'"
                v-perm="'workflow:definition:publish'"
                link
                type="warning"
                size="small"
                @click="onRollback(row)"
              >
                {{ t('workflow.definitions.setActive') }}
              </el-button>
            </template>
          </el-table-column>
        </el-table>
      </el-drawer>

      <ScopeDialog v-model="scopeVisible" :def-id="scopeDefId" @saved="load" />
    </template>
  </ListPageLayout>
</template>
