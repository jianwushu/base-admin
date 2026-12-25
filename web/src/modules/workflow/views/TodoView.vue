<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTime } from '@/utils/time'
import { listTodoTasks, type TaskItem } from '../api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listTodoTasks, {
  keyword: '',
  defKey: '',
})

const columnDefs = computed<ColumnDef[]>(() => [
  { key: 'title', label: t('workflow.todo.taskTitle'), locked: true },
  { key: 'defName', label: t('workflow.mine.defName') },
  { key: 'nodeName', label: t('workflow.todo.nodeName') },
  { key: 'initiatorName', label: t('workflow.todo.initiator') },
  { key: 'createdAt', label: t('workflow.todo.createdAt') },
])
const { visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.todo.list', columnDefs)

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
          <el-input v-model="query.keyword" clearable style="width: 220px" :placeholder="t('workflow.todo.taskTitle')" @keyup.enter="search" />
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
      <el-table-column v-if="isVisible('createdAt')" :label="t('workflow.todo.createdAt')" min-width="160">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('workflow.common.actions')" width="140" fixed="right">
        <template #default="{ row }">
          <el-button v-perm="'workflow:task:handle'" link type="primary" @click="openTask(row)">{{ t('workflow.todo.approve') }}</el-button>
          <el-button link type="primary" @click="openTask(row)">{{ t('workflow.common.view') }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <InstanceDetailDrawer v-model="drawerVisible" :instance-id="activeInstanceId" @refreshed="load" />
    </template>
  </ListPageLayout>
</template>
