<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTime } from '@/utils/time'
import { listMyCC, markAllCCRead, markCCRead, type CCItem } from '../api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listMyCC, {
  keyword: '',
  isRead: '',
})

const columnDefs = computed<ColumnDef[]>(() => [
  { key: 'title', label: t('workflow.todo.taskTitle'), locked: true },
  { key: 'defName', label: t('workflow.mine.defName') },
  { key: 'nodeName', label: t('workflow.todo.nodeName') },
  { key: 'initiatorName', label: t('workflow.todo.initiator') },
  { key: 'isRead', label: t('workflow.common.status') },
  { key: 'createdAt', label: t('workflow.mine.createdAt') },
])
const { visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.cc.list', columnDefs)

const drawerVisible = ref(false)
const activeInstanceId = ref('')

function openItem(row: CCItem) {
  activeInstanceId.value = row.instanceId
  drawerVisible.value = true
}

async function onRead(row: CCItem) {
  await markCCRead(row.id)
  ElMessage.success(t('common.success'))
  await load()
}

async function onReadAll() {
  await markAllCCRead()
  ElMessage.success(t('common.success'))
  await load()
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
          <el-select v-model="query.isRead" clearable style="width: 120px">
            <el-option :label="t('workflow.common.yes')" value="true" />
            <el-option :label="t('workflow.common.no')" value="false" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('workflow.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('workflow.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'workflow:cc:read'" type="primary" @click="onReadAll">{{ t('workflow.menu.cc') }} · {{ t('workflow.common.confirm') }}</el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isVisible('title')" :label="t('workflow.todo.taskTitle')" min-width="220" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openItem(row)">{{ row.title || row.defName }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('defName')" :label="t('workflow.mine.defName')" prop="defName" min-width="140" show-overflow-tooltip />
      <el-table-column v-if="isVisible('nodeName')" :label="t('workflow.todo.nodeName')" prop="nodeName" min-width="120" show-overflow-tooltip />
      <el-table-column v-if="isVisible('initiatorName')" :label="t('workflow.todo.initiator')" prop="initiatorName" min-width="110" />
      <el-table-column v-if="isVisible('isRead')" :label="t('workflow.common.status')" width="100">
        <template #default="{ row }">
          <el-tag size="small" :type="row.isRead ? 'success' : 'warning'">
            {{ row.isRead ? t('workflow.common.yes') : t('workflow.common.no') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('createdAt')" :label="t('workflow.mine.createdAt')" min-width="160">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('workflow.common.actions')" width="150" fixed="right">
        <template #default="{ row }">
          <el-button v-if="!row.isRead" v-perm="'workflow:cc:read'" link type="primary" @click="onRead(row)">{{ t('workflow.common.confirm') }}</el-button>
          <el-button link type="primary" @click="openItem(row)">{{ t('workflow.common.view') }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <InstanceDetailDrawer v-model="drawerVisible" :instance-id="activeInstanceId" @refreshed="load" />
    </template>
  </ListPageLayout>
</template>
