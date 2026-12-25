<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTime } from '@/utils/time'
import {
  deleteDraft,
  deleteMyInstance,
  getMyStats,
  listMyInstances,
  remindInstance,
  withdrawInstance,
  type MyStats,
  type WfInstance,
} from '../api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const router = useRouter()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listMyInstances, {
  keyword: '',
  status: '',
})

const columnDefs = computed<ColumnDef[]>(() => [
  { key: 'instNo', label: t('workflow.mine.instNo'), locked: true },
  { key: 'title', label: t('workflow.apply.titleLabel') },
  { key: 'defName', label: t('workflow.mine.defName') },
  { key: 'status', label: t('workflow.mine.status') },
  { key: 'currentNodeNames', label: t('workflow.mine.currentNode') },
  { key: 'createdAt', label: t('workflow.mine.createdAt') },
])
const { visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.mine.list', columnDefs)

const stats = ref<MyStats>({ draft: 0, running: 0, approved: 0, rejected: 0, withdrawn: 0 })
const drawerVisible = ref(false)
const activeInstanceId = ref('')

async function refreshAll() {
  await load()
  stats.value = (await getMyStats().catch(() => stats.value)) || stats.value
}

function openDetail(row: WfInstance) {
  activeInstanceId.value = row.id
  drawerVisible.value = true
}

function openForm(row: WfInstance, mode: 'draft' | 'resubmit') {
  router.push({
    path: '/workflow/apply/create',
    query: mode === 'draft' ? { draftId: row.id, from: 'mine' } : { resubmitId: row.id, from: 'mine' },
  })
}

async function onWithdraw(row: WfInstance) {
  try {
    await ElMessageBox.confirm(t('workflow.mine.withdrawConfirm'), t('common.tip'), { type: 'warning' })
  } catch {
    return
  }
  await withdrawInstance(row.id, '')
  ElMessage.success(t('workflow.mine.withdrawnMsg'))
  await refreshAll()
}

async function onRemind(row: WfInstance) {
  try {
    await ElMessageBox.confirm(t('workflow.mine.remindConfirm'), t('common.tip'), { type: 'warning' })
  } catch {
    return
  }
  await remindInstance(row.id, '')
  ElMessage.success(t('workflow.mine.reminded'))
}

async function onDelete(row: WfInstance) {
  try {
    await ElMessageBox.confirm(t('workflow.mine.deleteConfirm'), t('common.tip'), { type: 'warning' })
  } catch {
    return
  }
  if (row.status === 'draft') {
    await deleteDraft(row.id)
  } else {
    await deleteMyInstance(row.id)
  }
  ElMessage.success(t('workflow.mine.deleted'))
  await refreshAll()
}

const statCards = computed(() => [
  { key: 'draft', label: t('workflow.mine.draft'), value: stats.value.draft, color: '#64748b' },
  { key: 'running', label: t('workflow.mine.running'), value: stats.value.running, color: '#2563eb' },
  { key: 'approved', label: t('workflow.mine.approved'), value: stats.value.approved, color: '#16a34a' },
  { key: 'rejected', label: t('workflow.mine.rejected'), value: stats.value.rejected, color: '#dc2626' },
  { key: 'withdrawn', label: t('workflow.mine.withdrawn'), value: stats.value.withdrawn, color: '#d97706' },
])

const state = reactive({ loaded: false })
onMounted(async () => {
  await refreshAll()
  state.loaded = true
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
    @refresh="refreshAll"
    @page-change="load"
    @reset-columns="resetColumns"
  >
    <template #search>
      <div class="w-full">
        <div class="grid gap-3 mb-3" style="grid-template-columns: repeat(auto-fit, minmax(140px, 1fr))">
          <div v-for="c in statCards" :key="c.key" class="rounded-lg border border-slate-200 bg-white px-3 py-2">
            <div class="text-xs text-slate-500">{{ c.label }}</div>
            <div class="text-xl font-semibold" :style="{ color: c.color }">{{ c.value }}</div>
          </div>
        </div>
        <el-form :inline="true" @submit.prevent="search">
          <el-form-item :label="t('workflow.common.keyword')">
            <el-input v-model="query.keyword" clearable style="width: 220px" @keyup.enter="search" />
          </el-form-item>
          <el-form-item :label="t('workflow.common.status')">
            <el-select v-model="query.status" clearable style="width: 140px">
              <el-option :label="t('workflow.mine.draft')" value="draft" />
              <el-option :label="t('workflow.mine.running')" value="running" />
              <el-option :label="t('workflow.mine.approved')" value="approved" />
              <el-option :label="t('workflow.mine.rejected')" value="rejected" />
              <el-option :label="t('workflow.mine.withdrawn')" value="withdrawn" />
              <el-option :label="t('workflow.status.terminated')" value="terminated" />
            </el-select>
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :icon="Search" native-type="submit">{{ t('workflow.common.search') }}</el-button>
            <el-button :icon="Refresh" @click="reset">{{ t('workflow.common.reset') }}</el-button>
          </el-form-item>
        </el-form>
      </div>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isVisible('instNo')" :label="t('workflow.mine.instNo')" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetail(row)">{{ row.instNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('title')" :label="t('workflow.apply.titleLabel')" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">{{ row.title || row.defName }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('defName')" :label="t('workflow.mine.defName')" prop="defName" min-width="130" show-overflow-tooltip />
      <el-table-column v-if="isVisible('status')" :label="t('workflow.mine.status')" width="100">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 'approved' ? 'success' : row.status === 'rejected' ? 'danger' : row.status === 'running' ? 'primary' : 'info'">
            {{ t(`workflow.status.${row.status}`) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('currentNodeNames')" :label="t('workflow.mine.currentNode')" prop="currentNodeNames" min-width="130" show-overflow-tooltip />
      <el-table-column v-if="isVisible('createdAt')" :label="t('workflow.mine.createdAt')" min-width="160">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('workflow.common.actions')" width="240" fixed="right">
        <template #default="{ row }">
          <div class="flex items-center gap-2 flex-wrap">
            <el-button link type="primary" @click="openDetail(row)">{{ t('workflow.common.view') }}</el-button>
            <el-button v-if="row.status === 'draft'" link type="primary" @click="openForm(row, 'draft')">{{ t('workflow.common.edit') }}</el-button>
            <el-button v-if="row.status === 'rejected' || row.status === 'withdrawn'" link type="primary" @click="openForm(row, 'resubmit')">{{ t('workflow.mine.resubmit') }}</el-button>
            <el-button v-if="row.status === 'running'" v-perm="'workflow:instance:withdraw'" link type="warning" @click="onWithdraw(row)">{{ t('workflow.mine.withdraw') }}</el-button>
            <el-button v-if="row.status === 'running'" v-perm="'workflow:instance:remind'" link type="primary" @click="onRemind(row)">{{ t('workflow.mine.remind') }}</el-button>
            <el-button v-if="row.status === 'draft' || row.status === 'rejected' || row.status === 'withdrawn'" link type="danger" @click="onDelete(row)">{{ t('workflow.mine.delete') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <InstanceDetailDrawer v-model="drawerVisible" :instance-id="activeInstanceId" @refreshed="refreshAll" />
    </template>
  </ListPageLayout>
</template>
