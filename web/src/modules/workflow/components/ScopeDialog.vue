<script setup lang="ts">
import { ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import {
  getScopes,
  listDeptOptions,
  listRoleOptions,
  listUserOptions,
  saveScopes,
  type DeptOption,
  type RoleOption,
  type UserOption,
} from '../api'

interface RuleRow {
  targetType: 'user' | 'role' | 'dept'
  targetId: string
  includeSub: boolean
}

const props = defineProps<{
  modelValue: boolean
  defId: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'saved'): void
}>()
const { t } = useI18n()

const startScope = ref<'all' | 'custom'>('custom')
const startRules = ref<RuleRow[]>([])
const queryRules = ref<RuleRow[]>([])
const users = ref<UserOption[]>([])
const roles = ref<RoleOption[]>([])
const depts = ref<DeptOption[]>([])
const saving = ref(false)

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    const [u, r, d] = await Promise.all([
      listUserOptions().catch(() => []),
      listRoleOptions().catch(() => []),
      listDeptOptions().catch(() => []),
    ])
    users.value = u || []
    roles.value = r || []
    depts.value = d || []
    const data = await getScopes(props.defId)
    startScope.value = data.startScope === 'all' ? 'all' : 'custom'
    const mapRule = (x: any): RuleRow => ({
      targetType: x.targetType,
      targetId: x.targetId,
      includeSub: x.includeSub !== false,
    })
    startRules.value = (data.startRules || []).map(mapRule)
    queryRules.value = (data.queryRules || []).map(mapRule)
  },
)

function addRule(list: RuleRow[]) {
  list.push({ targetType: 'user', targetId: '', includeSub: true })
}

function removeRule(list: RuleRow[], idx: number) {
  list.splice(idx, 1)
}

function optionsOf(type: string) {
  if (type === 'role') return roles.value.map((r) => ({ id: r.id, name: r.name }))
  if (type === 'dept') return depts.value.map((d) => ({ id: d.id, name: d.name }))
  return users.value.map((u) => ({ id: u.id, name: u.nickname || u.username }))
}

function setRuleType(rule: RuleRow, type: 'user' | 'role' | 'dept') {
  rule.targetType = type
  rule.targetId = ''
  rule.includeSub = type === 'dept'
}

async function submit() {
  const clean = (rows: RuleRow[]) =>
    rows
      .filter((r) => r.targetId)
      .map((r) => ({ targetType: r.targetType, targetId: r.targetId, includeSub: r.includeSub }))
  saving.value = true
  try {
    await saveScopes(props.defId, {
      startScope: startScope.value,
      startRules: clean(startRules.value),
      queryRules: clean(queryRules.value),
    })
    ElMessage.success(t('workflow.definitions.scopeSaved'))
    emit('saved')
    emit('update:modelValue', false)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-dialog
    :model-value="modelValue"
    :title="t('workflow.definitions.scope')"
    width="760px"
    @update:model-value="(v: boolean) => emit('update:modelValue', v)"
  >
    <el-form label-width="120px">
      <el-form-item :label="t('workflow.definitions.startScope')">
        <el-radio-group v-model="startScope">
          <el-radio value="all">{{ t('workflow.definitions.allUsers') }}</el-radio>
          <el-radio value="custom">{{ t('workflow.definitions.custom') }}</el-radio>
        </el-radio-group>
      </el-form-item>

      <el-form-item v-if="startScope === 'custom'" :label="t('workflow.definitions.startRules')">
        <div class="w-full flex flex-col gap-2">
          <div v-for="(rule, idx) in startRules" :key="idx" class="flex items-center gap-2 flex-wrap">
            <el-select :model-value="rule.targetType" style="width: 100px" @update:model-value="(v: any) => setRuleType(rule, v)">
              <el-option :label="t('workflow.definitions.targetType')" value="user" disabled />
              <el-option label="user" value="user" />
              <el-option label="role" value="role" />
              <el-option label="dept" value="dept" />
            </el-select>
            <el-select v-model="rule.targetId" filterable style="flex: 1; min-width: 160px">
              <el-option v-for="o in optionsOf(rule.targetType)" :key="o.id" :label="o.name" :value="o.id" />
            </el-select>
            <el-checkbox v-if="rule.targetType === 'dept'" v-model="rule.includeSub">{{ t('workflow.definitions.includeSub') }}</el-checkbox>
            <el-button link type="danger" @click="removeRule(startRules, idx)">✕</el-button>
          </div>
          <div>
            <el-button size="small" link type="primary" @click="addRule(startRules)">+ {{ t('workflow.definitions.addRule') }}</el-button>
          </div>
        </div>
      </el-form-item>

      <el-form-item :label="t('workflow.definitions.queryRules')">
        <div class="w-full flex flex-col gap-2">
          <div v-for="(rule, idx) in queryRules" :key="idx" class="flex items-center gap-2 flex-wrap">
            <el-select :model-value="rule.targetType" style="width: 100px" @update:model-value="(v: any) => setRuleType(rule, v)">
              <el-option label="user" value="user" />
              <el-option label="role" value="role" />
              <el-option label="dept" value="dept" />
            </el-select>
            <el-select v-model="rule.targetId" filterable style="flex: 1; min-width: 160px">
              <el-option v-for="o in optionsOf(rule.targetType)" :key="o.id" :label="o.name" :value="o.id" />
            </el-select>
            <el-checkbox v-if="rule.targetType === 'dept'" v-model="rule.includeSub">{{ t('workflow.definitions.includeSub') }}</el-checkbox>
            <el-button link type="danger" @click="removeRule(queryRules, idx)">✕</el-button>
          </div>
          <div>
            <el-button size="small" link type="primary" @click="addRule(queryRules)">+ {{ t('workflow.definitions.addRule') }}</el-button>
          </div>
        </div>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="emit('update:modelValue', false)">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>
