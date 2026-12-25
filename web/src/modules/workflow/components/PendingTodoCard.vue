<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { formatDateTime } from '@/utils/time'
import { listTodoTasks, type TaskItem } from '../api'

defineProps<{ payload?: Record<string, any> }>()

const { t } = useI18n()
const router = useRouter()
const items = ref<TaskItem[]>([])
const total = ref(0)

onMounted(async () => {
  try {
    const res = await listTodoTasks({ page: 1, pageSize: 5 })
    items.value = res?.list || []
    total.value = res?.total || 0
  } catch {
    items.value = []
  }
})

function goTodo() {
  router.push('/workflow/todo')
}
</script>

<template>
  <el-card shadow="never">
    <template #header>
      <div class="flex items-center justify-between">
        <span>{{ t('workflow.todoCard.title') }}（{{ total }}）</span>
        <el-button link type="primary" size="small" @click="goTodo">{{ t('workflow.todoCard.viewAll') }}</el-button>
      </div>
    </template>
    <div v-if="items.length === 0" class="text-sm text-slate-400 py-4 text-center">{{ t('workflow.todoCard.empty') }}</div>
    <ul v-else class="divide-y divide-slate-100">
      <li
        v-for="it in items"
        :key="it.id"
        class="py-2.5 -mx-2 px-2 rounded flex items-center justify-between gap-2 cursor-pointer hover:bg-slate-50"
        @click="goTodo"
      >
        <div class="min-w-0">
          <div class="text-sm text-slate-700 truncate">{{ it.title || it.defName }}</div>
          <div class="text-xs text-slate-400 truncate">{{ it.defName }} · {{ it.nodeName }} · {{ it.initiatorName }}</div>
        </div>
        <span class="text-xs text-slate-400 shrink-0">{{ formatDateTime(it.createdAt, '') }}</span>
      </li>
    </ul>
  </el-card>
</template>
