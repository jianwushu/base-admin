<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ConditionGroup, ConditionRule, FormField } from '../api'

defineOptions({ name: 'ConditionEditor' })

const props = withDefaults(defineProps<{
  modelValue?: ConditionGroup
  fields?: FormField[]
  depth?: number
}>(), {
  modelValue: () => ({ logic: 'and', rules: [], groups: [] }),
  fields: () => [],
  depth: 0,
})

const emit = defineEmits<{ (e: 'update:modelValue', v: ConditionGroup): void }>()
const { t } = useI18n()

const OPERATORS = ['eq', 'ne', 'gt', 'gte', 'lt', 'lte', 'in', 'contains']

const group = computed(() => ({
  logic: props.modelValue?.logic || 'and',
  rules: props.modelValue?.rules || [],
  groups: props.modelValue?.groups || [],
}))

function patch(next: Partial<ConditionGroup>) {
  emit('update:modelValue', { ...group.value, ...next })
}

function setLogic(v: string) {
  patch({ logic: v as 'and' | 'or' })
}

function addRule() {
  patch({ rules: [...group.value.rules, { field: '', operator: 'eq', value: '' }] })
}

function removeRule(idx: number) {
  const rules = [...group.value.rules]
  rules.splice(idx, 1)
  patch({ rules })
}

function patchRule(idx: number, key: keyof ConditionRule, val: any) {
  const rules = group.value.rules.map((r, i) => (i === idx ? { ...r, [key]: val } : r))
  patch({ rules })
}

function addGroup() {
  patch({ groups: [...group.value.groups, { logic: 'and', rules: [], groups: [] }] })
}

function removeGroup(idx: number) {
  const groups = [...group.value.groups]
  groups.splice(idx, 1)
  patch({ groups })
}

function patchGroup(idx: number, val: ConditionGroup) {
  const groups = group.value.groups.map((g, i) => (i === idx ? val : g))
  patch({ groups })
}
</script>

<template>
  <div class="wf-cond" :class="{ 'wf-cond-nested': depth > 0 }">
    <div class="wf-cond-head">
      <el-select :model-value="group.logic" size="small" style="width: 150px" @update:model-value="setLogic">
        <el-option value="and" :label="t('workflow.design.logicAnd')" />
        <el-option value="or" :label="t('workflow.design.logicOr')" />
      </el-select>
      <el-button size="small" link type="primary" @click="addRule">+ {{ t('workflow.design.addRule') }}</el-button>
      <el-button v-if="depth < 2" size="small" link type="primary" @click="addGroup">+ {{ t('workflow.design.addGroup') }}</el-button>
    </div>

    <div v-for="(rule, idx) in group.rules" :key="`r-${idx}`" class="wf-cond-row">
      <el-select
        :model-value="rule.field"
        size="small"
        filterable
        allow-create
        default-first-option
        :placeholder="t('workflow.form.key')"
        style="width: 128px"
        @update:model-value="(v: any) => patchRule(idx, 'field', v)"
      >
        <el-option v-for="f in fields" :key="f.key" :label="f.label" :value="f.key" />
      </el-select>
      <el-select
        :model-value="rule.operator"
        size="small"
        style="width: 96px"
        @update:model-value="(v: any) => patchRule(idx, 'operator', v)"
      >
        <el-option v-for="op in OPERATORS" :key="op" :label="op" :value="op" />
      </el-select>
      <el-input
        :model-value="rule.value === undefined || rule.value === null ? '' : String(rule.value)"
        size="small"
        style="flex: 1; min-width: 90px"
        :placeholder="rule.operator === 'in' ? 'a,b,c' : t('workflow.form.value')"
        @update:model-value="(v: string) => patchRule(idx, 'value', v)"
      />
      <el-button size="small" link type="danger" @click="removeRule(idx)">✕</el-button>
    </div>

    <div v-for="(sub, idx) in group.groups" :key="`g-${idx}`" class="wf-cond-group">
      <ConditionEditor
        :model-value="sub"
        :fields="fields"
        :depth="depth + 1"
        @update:model-value="(v: ConditionGroup) => patchGroup(idx, v)"
      />
      <el-button size="small" link type="danger" @click="removeGroup(idx)">✕</el-button>
    </div>
  </div>
</template>

<style scoped>
.wf-cond {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.wf-cond-nested {
  border-left: 2px solid #e2e8f0;
  padding-left: 8px;
}
.wf-cond-head {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.wf-cond-row {
  display: flex;
  align-items: center;
  gap: 6px;
}
.wf-cond-group {
  display: flex;
  align-items: flex-start;
  gap: 4px;
}
</style>
