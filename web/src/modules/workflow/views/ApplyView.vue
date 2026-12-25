<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { listApplyCatalog, type ApplyCatalogItem } from '../api'

const { t } = useI18n()
const router = useRouter()
const loading = ref(false)
const items = ref<ApplyCatalogItem[]>([])
const keyword = ref('')
const activeCategory = ref('')

const categories = computed(() => {
  const set = new Set<string>()
  for (const it of items.value) set.add(it.category || 'general')
  return Array.from(set)
})

const filtered = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  return items.value.filter((it) => {
    if (activeCategory.value && (it.category || 'general') !== activeCategory.value) return false
    if (!kw) return true
    return (it.defName || '').toLowerCase().includes(kw) || (it.description || '').toLowerCase().includes(kw) || (it.defKey || '').toLowerCase().includes(kw)
  })
})

async function load() {
  loading.value = true
  try {
    items.value = (await listApplyCatalog()) || []
  } finally {
    loading.value = false
  }
}

function start(item: ApplyCatalogItem) {
  router.push({ path: '/workflow/apply/create', query: { defKey: item.defKey, from: 'apply' } })
}

onMounted(load)
</script>

<template>
  <div class="p-4 h-full overflow-auto">
    <div class="mb-4">
      <h2 class="text-lg font-semibold text-slate-800">{{ t('workflow.apply.title') }}</h2>
      <p class="text-xs text-slate-500 mt-1">{{ t('workflow.apply.subtitle') }}</p>
    </div>

    <div class="flex items-center gap-3 flex-wrap mb-4">
      <el-input v-model="keyword" clearable :placeholder="t('workflow.apply.searchPlaceholder')" style="width: 260px" />
      <el-radio-group v-model="activeCategory" size="small">
        <el-radio-button value="">{{ t('workflow.common.all') }}</el-radio-button>
        <el-radio-button v-for="c in categories" :key="c" :value="c">{{ c }}</el-radio-button>
      </el-radio-group>
    </div>

    <div v-loading="loading">
      <el-empty v-if="filtered.length === 0" :description="t('workflow.apply.empty')" />
      <div v-else class="grid gap-4" style="grid-template-columns: repeat(auto-fill, minmax(260px, 1fr))">
        <el-card v-for="item in filtered" :key="item.defId" shadow="hover" class="cursor-pointer" @click="start(item)">
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0">
              <div class="text-sm font-semibold text-slate-800 truncate">{{ item.defName }}</div>
              <div class="text-xs text-slate-400 mt-1">{{ item.defKey }} · v{{ item.version }}</div>
            </div>
            <el-tag size="small" effect="plain">{{ item.category || 'general' }}</el-tag>
          </div>
          <div class="text-xs text-slate-500 mt-3 min-h-8 line-clamp-2">{{ item.description || item.defName }}</div>
          <div class="mt-3 text-right">
            <el-button type="primary" size="small" @click.stop="start(item)">{{ t('workflow.apply.startNow') }}</el-button>
          </div>
        </el-card>
      </div>
    </div>
  </div>
</template>
