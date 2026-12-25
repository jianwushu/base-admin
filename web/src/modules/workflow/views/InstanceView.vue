<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Download, Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { http } from '@/kernel/http'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTime } from '@/utils/time'
import {
  adminBatchRemoveInstances,
  adminPurgeInstances,
  adminRemoveInstance,
  listDefinitionOptions,
  listInstances,
  terminateInstance,
  type DefinitionOption,
  type WfInstance,
} from '../api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listInstances, {
  keyword: '',
  defKey: '',
  status: '',
  startDate: '',
  endDate: '',
})

const columnDefs = computed<ColumnDef[]>(() => [
  { key: 'instNo', label: t('workflow.instances.instNo'), locked: true },
  { key: 'title', label: t('workflow.instances.titleCol') },
  { key: 'defName', label: t('workflow.instances.defName') },
  { key: 'initiatorName', label: t('workflow.instances.initiator') },
  { key: 'status', label: t('workflow.common.status') },
  { key: 'currentNodeNames', label: t('workflow.instances.currentNode') },
  { key: 'createdAt', label: t('workflow.instances.createdAt') },
  { key: 'finishedAt', label: t('workflow.instances.finishedAt') },
])
const { visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.instances.list', columnDefs)

const defs = ref<DefinitionOption[]>([])
const drawerVisible = ref(false)
const activeInstanceId = ref('')
const selectedRows = ref<WfInstance[]>([])

const purgeVisible = ref(false)
const purging = ref(false)
const purgeForm = reactive({
  defKey: '',
  statuses: [] as string[],
  finishBefore: '',
  onlyInitiatorDeleted: false,
  dryRun: false,
})

const TERMINAL = ['approved', 'rejected', 'withdrawn', 'terminated']

function isTerminal(status: string): boolean {
  return TERMINAL.includes(status)
}

function openDetail(row: WfInstance) {
  activeInstanceId.value = row.id
  drawerVisible.value = true
}

function onSelectionChange(rows: WfInstance[]) {
  selectedRows.value = rows
}

async function onExport() {
  const res = await http.get('/workflow/instances/export', {
    params: { ...query },
    responseType: 'blob',
  })
  const blob = new Blob([res.data], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `workflow_instances_${Date.now()}.csv`
  a.click()
  URL.revokeObjectURL(url)
}

async function onTerminate(row: WfInstance) {
  try {
    const res = await ElMessageBox.prompt(t('workflow.instances.terminateReason'), t('workflow.instances.terminate'), {
      inputValidator: (v: string) => (v && v.trim() ? true : t('workflow.instances.terminateReasonRequired')),
      type: 'warning',
    })
    await terminateInstance(row.id, res.value)
    ElMessage.success(t('common.success'))
    await load()
  } catch {
    // cancelled
  }
}

async function onRemove(row: WfInstance) {
  try {
    await ElMessageBox.confirm(t('workflow.instances.removeConfirm'), t('common.tip'), { type: 'warning' })
  } catch {
    return
  }
  await adminRemoveInstance(row.id)
  ElMessage.success(t('common.success'))
  await load()
}

async function onBatchRemove() {
  const rows = selectedRows.value.filter((r) => isTerminal(r.status))
  if (rows.length === 0) {
    ElMessage.warning(t('workflow.instances.selectRows'))
    return
  }
  try {
    await ElMessageBox.confirm(t('workflow.instances.batchRemoveConfirm', { count: rows.length }), t('common.tip'), { type: 'warning' })
  } catch {
    return
  }
  const res = await adminBatchRemoveInstances(rows.map((r) => r.id))
  ElMessage.success(t('workflow.instances.purgeResult', { matched: rows.length, removed: res.removed }))
  await load()
}

function openPurge() {
  purgeForm.defKey = ''
  purgeForm.statuses = []
  purgeForm.finishBefore = ''
  purgeForm.onlyInitiatorDeleted = false
  purgeForm.dryRun = false
  purgeVisible.value = true
}

async function submitPurge() {
  purging.value = true
  try {
    const res = await adminPurgeInstances({ ...purgeForm })
    ElMessage.success(t('workflow.instances.purgeResult', { matched: res.matched, removed: res.removed }))
    if (!purgeForm.dryRun) {
      purgeVisible.value = false
      await load()
    }
  } finally {
    purging.value = false
  }
}

onMounted(async () => {
  await load()
  defs.value = (await listDefinitionOptions().catch(() => [])) || []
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
        <el-form-item :label="t('workflow.instances.defName')">
          <el-select v-model="query.defKey" clearable style="width: 160px">
            <el-option v-for="d in defs" :key="d.code" :label="d.name" :value="d.code" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('workflow.common.status')">
          <el-select v-model="query.status" clearable style="width: 130px">
            <el-option :label="t('workflow.status.running')" value="running" />
            <el-option :label="t('workflow.status.approved')" value="approved" />
            <el-option :label="t('workflow.status.rejected')" value="rejected" />
            <el-option :label="t('workflow.status.withdrawn')" value="withdrawn" />
            <el-option :label="t('workflow.status.terminated')" value="terminated" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('workflow.common.startDate')">
          <el-date-picker v-model="query.startDate" type="date" value-format="YYYY-MM-DD" style="width: 140px" />
        </el-form-item>
        <el-form-item :label="t('workflow.common.endDate')">
          <el-date-picker v-model="query.endDate" type="date" value-format="YYYY-MM-DD" style="width: 140px" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('workflow.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('workflow.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'workflow:instance:export'" :icon="Download" @click="onExport">{{ t('workflow.instances.export') }}</el-button>
      <el-button v-perm="'workflow:instance:remove'" type="danger" plain @click="onBatchRemove">{{ t('workflow.instances.batchRemove') }}</el-button>
      <el-button v-perm="'workflow:instance:remove'" type="danger" plain @click="openPurge">{{ t('workflow.instances.purge') }}</el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe @selection-change="onSelectionChange">
      <el-table-column type="selection" width="46" :selectable="(row: WfInstance) => isTerminal(row.status)" />
      <el-table-column v-if="isVisible('instNo')" :label="t('workflow.instances.instNo')" min-width="170" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetail(row)">{{ row.instNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('title')" :label="t('workflow.instances.titleCol')" min-width="190" show-overflow-tooltip>
        <template #default="{ row }">{{ row.title || row.defName }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('defName')" :label="t('workflow.instances.defName')" prop="defName" min-width="130" show-overflow-tooltip />
      <el-table-column v-if="isVisible('initiatorName')" :label="t('workflow.instances.initiator')" prop="initiatorName" min-width="100" />
      <el-table-column v-if="isVisible('status')" :label="t('workflow.common.status')" width="100">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 'approved' ? 'success' : row.status === 'rejected' ? 'danger' : row.status === 'running' ? 'primary' : 'info'">
            {{ t(`workflow.status.${row.status}`) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('currentNodeNames')" :label="t('workflow.instances.currentNode')" prop="currentNodeNames" min-width="130" show-overflow-tooltip />
      <el-table-column v-if="isVisible('createdAt')" :label="t('workflow.instances.createdAt')" min-width="160">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('finishedAt')" :label="t('workflow.instances.finishedAt')" min-width="160">
        <template #default="{ row }">{{ formatDateTime(row.finishedAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('workflow.common.actions')" width="200" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openDetail(row)">{{ t('workflow.common.view') }}</el-button>
          <el-button v-if="row.status === 'running'" v-perm="'workflow:instance:terminate'" link type="warning" @click="onTerminate(row)">{{ t('workflow.instances.terminate') }}</el-button>
          <el-button v-if="isTerminal(row.status)" v-perm="'workflow:instance:remove'" link type="danger" @click="onRemove(row)">{{ t('workflow.instances.remove') }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <InstanceDetailDrawer v-model="drawerVisible" :instance-id="activeInstanceId" @refreshed="load" />
      <el-dialog v-model="purgeVisible" :title="t('workflow.instances.purgeTitle')" width="520px">
        <el-form label-width="150px">
          <el-form-item :label="t('workflow.instances.defKey')">
            <el-select v-model="purgeForm.defKey" clearable class="w-full">
              <el-option v-for="d in defs" :key="d.code" :label="d.name" :value="d.code" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('workflow.common.status')">
            <el-select v-model="purgeForm.statuses" multiple clearable class="w-full">
              <el-option :label="t('workflow.status.approved')" value="approved" />
              <el-option :label="t('workflow.status.rejected')" value="rejected" />
              <el-option :label="t('workflow.status.withdrawn')" value="withdrawn" />
              <el-option :label="t('workflow.status.terminated')" value="terminated" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('workflow.instances.finishBefore')">
            <el-date-picker v-model="purgeForm.finishBefore" type="date" value-format="YYYY-MM-DD" class="w-full" />
          </el-form-item>
          <el-form-item :label="t('workflow.instances.onlyInitiatorDeleted')">
            <el-switch v-model="purgeForm.onlyInitiatorDeleted" />
          </el-form-item>
          <el-form-item :label="t('workflow.instances.dryRun')">
            <el-switch v-model="purgeForm.dryRun" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="purgeVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="danger" :loading="purging" @click="submitPurge">{{ t('common.confirm') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
