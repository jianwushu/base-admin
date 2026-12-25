<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTime } from '@/utils/time'
import {
  createDelegate,
  deleteDelegate,
  listDefinitionOptions,
  listDelegates,
  listUserOptions,
  updateDelegate,
  type DefinitionOption,
  type UserOption,
  type WfDelegate,
} from '../api'

const { t } = useI18n()
const { loading, list, total, page, pageSize, load } = useTable(listDelegates, {})

const columnDefs = computed<ColumnDef[]>(() => [
  { key: 'delegateeName', label: t('workflow.delegate.delegatee'), locked: true },
  { key: 'defKey', label: t('workflow.delegate.defKey') },
  { key: 'startAt', label: t('workflow.delegate.startAt') },
  { key: 'endAt', label: t('workflow.delegate.endAt') },
  { key: 'status', label: t('workflow.delegate.status') },
  { key: 'remark', label: t('workflow.delegate.remark') },
])
const { visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.delegate.list', columnDefs)

const users = ref<UserOption[]>([])
const defs = ref<DefinitionOption[]>([])
const dialogVisible = ref(false)
const editingId = ref('')
const saving = ref(false)
const form = reactive({
  delegateeId: '',
  defKey: '',
  range: [] as string[],
  status: 1,
  remark: '',
})

async function loadOptions() {
  const [u, d] = await Promise.all([
    listUserOptions().catch(() => []),
    listDefinitionOptions().catch(() => []),
  ])
  users.value = u || []
  defs.value = d || []
}

function openDialog(row?: WfDelegate) {
  editingId.value = row?.id || ''
  form.delegateeId = row?.delegateeId || ''
  form.defKey = row?.defKey || ''
  form.range = row ? [row.startAt, row.endAt] : []
  form.status = row?.status ?? 1
  form.remark = row?.remark || ''
  dialogVisible.value = true
}

async function submit() {
  if (!form.delegateeId) {
    ElMessage.warning(t('workflow.delegate.delegateeRequired'))
    return
  }
  if (form.range.length !== 2) {
    ElMessage.warning(t('workflow.delegate.timeRequired'))
    return
  }
  saving.value = true
  try {
    const payload = {
      delegateeId: form.delegateeId,
      defKey: form.defKey,
      startAt: form.range[0],
      endAt: form.range[1],
      status: form.status,
      remark: form.remark,
    }
    if (editingId.value) {
      await updateDelegate(editingId.value, payload)
    } else {
      await createDelegate(payload)
    }
    ElMessage.success(t('workflow.delegate.saved'))
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onDelete(row: WfDelegate) {
  try {
    await ElMessageBox.confirm(t('workflow.delegate.deleteConfirm'), t('common.tip'), { type: 'warning' })
  } catch {
    return
  }
  await deleteDelegate(row.id)
  ElMessage.success(t('common.success'))
  await load()
}

onMounted(async () => {
  await Promise.all([load(), loadOptions()])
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
    :show-search="false"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetColumns"
  >
    <template #search>
      <el-form :inline="true">
        <el-form-item>
          <el-button :icon="Refresh" @click="load">{{ t('workflow.common.refresh') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'workflow:delegate:manage'" type="primary" :icon="Plus" @click="openDialog()">{{ t('workflow.delegate.create') }}</el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isVisible('delegateeName')" :label="t('workflow.delegate.delegatee')" prop="delegateeName" min-width="130" />
      <el-table-column v-if="isVisible('defKey')" :label="t('workflow.delegate.defKey')" min-width="160">
        <template #default="{ row }">{{ row.defKey || t('workflow.delegate.allFlows') }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('startAt')" :label="t('workflow.delegate.startAt')" min-width="160">
        <template #default="{ row }">{{ formatDateTime(row.startAt) }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('endAt')" :label="t('workflow.delegate.endAt')" min-width="160">
        <template #default="{ row }">{{ formatDateTime(row.endAt) }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('status')" :label="t('workflow.delegate.status')" width="90">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
            {{ row.status === 1 ? t('workflow.common.enabled') : t('workflow.common.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('remark')" :label="t('workflow.delegate.remark')" prop="remark" min-width="160" show-overflow-tooltip />
      <el-table-column :label="t('workflow.common.actions')" width="150" fixed="right">
        <template #default="{ row }">
          <el-button v-perm="'workflow:delegate:manage'" link type="primary" @click="openDialog(row)">{{ t('workflow.common.edit') }}</el-button>
          <el-button v-perm="'workflow:delegate:manage'" link type="danger" @click="onDelete(row)">{{ t('workflow.delegate.delete') }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="editingId ? t('workflow.delegate.edit') : t('workflow.delegate.create')" width="520px">
        <el-form label-width="100px">
          <el-form-item :label="t('workflow.delegate.delegatee')" required>
            <el-select v-model="form.delegateeId" filterable class="w-full">
              <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('workflow.delegate.defKey')">
            <el-select v-model="form.defKey" clearable class="w-full" :placeholder="t('workflow.delegate.allFlows')">
              <el-option v-for="d in defs" :key="d.code" :label="d.name" :value="d.code" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('workflow.delegate.startAt')" required>
            <el-date-picker
              v-model="form.range"
              type="datetimerange"
              value-format="YYYY-MM-DD HH:mm:ss"
              class="w-full"
            />
          </el-form-item>
          <el-form-item :label="t('workflow.delegate.status')">
            <el-switch v-model="form.status" :active-value="1" :inactive-value="0" />
          </el-form-item>
          <el-form-item :label="t('workflow.delegate.remark')">
            <el-input v-model="form.remark" type="textarea" :rows="2" maxlength="500" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
