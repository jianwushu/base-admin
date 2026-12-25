<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTime } from '@/utils/time'
import { listDoneTasks, type TaskItem } from '../api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listDoneTasks, {
  keyword: '',
  status: '',
})

const columnDefs = computed<ColumnDef[]>(() => [
  { key: 'title', label: t('workflow.todo.taskTitle'), locked: true },
  { key: 'defName', label: t('workflow.mine.defName') },
  { key: 'nodeName', label: t('workflow.todo.nodeName') },
  { key: 'initiatorName', label: t('workflow.todo.initiator') },
  { key: 'status', label: t('workflow.common.status') },
  { key: 'handledAt', label: t('workflow.todo.done') },
])
const { visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.done.list', columnDefs)

const drawerVisible = ref(false)
const activeInstanceId = ref('')

function openTask(row: TaskItem) {
  activeInstanceId.value = row.instanceId
  drawerVisible.value = true
}

onMounted(load)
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
          <el-input v-model="query.keyword" clearable style="width: 220px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('workflow.common.status')">
          <el-select v-model="query.status" clearable style="width: 140px">
            <el-option :label="t('workflow.status.approved')" value="approved" />
            <el-option :label="t('workflow.status.rejected')" value="rejected" />
            <el-option :label="t('workflow.status.transferred')" value="transferred" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('workflow.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('workflow.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isVisible('title')" :label="t('workflow.todo.taskTitle')" min-width="220" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openTask(row)">{{ row.title || row.defName }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('defName')" :label="t('workflow.mine.defName')" prop="defName" min-width="140" show-overflow-tooltip />
      <el-table-column v-if="isVisible('nodeName')" :label="t('workflow.todo.nodeName')" prop="nodeName" min-width="130" show-overflow-tooltip />
      <el-table-column v-if="isVisible('initiatorName')" :label="t('workflow.todo.initiator')" prop="initiatorName" min-width="110" />
      <el-table-column v-if="isVisible('status')" :label="t('workflow.common.status')" width="110">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 'approved' ? 'success' : row.status === 'rejected' ? 'danger' : 'info'">
            {{ t(`workflow.status.${row.status}`) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('handledAt')" :label="t('workflow.todo.done')" min-width="160">
        <template #default="{ row }">{{ formatDateTime(row.handledAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('workflow.common.actions')" width="100" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openTask(row)">{{ t('workflow.common.view') }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <InstanceDetailDrawer v-model="drawerVisible" :instance-id="activeInstanceId" />
    </template>
  </ListPageLayout>
</template>
