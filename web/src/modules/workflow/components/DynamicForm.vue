<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Bottom, CopyDocument, Delete, Rank, Top } from '@element-plus/icons-vue'
import { useDict } from '@/kernel/composables/useDict'
import { resolveDictLabel } from '@/kernel/i18n'
import { listDeptOptions, listUserOptions, type DeptOption, type FormField, type UserOption } from '../api'
import { evalVisible, sumSubtable } from '../utils/form'

const props = withDefaults(defineProps<{
  fields: FormField[]
  modelValue: Record<string, any>
  fieldPerms?: Record<string, string>
  approvalMode?: boolean
  users?: UserOption[]
  depts?: DeptOption[]
  designer?: boolean
  selectedKey?: string
  showPermBadges?: boolean
}>(), {
  fieldPerms: () => ({}),
  approvalMode: false,
  designer: false,
  selectedKey: '',
  showPermBadges: false,
})

const emit = defineEmits<{
  (e: 'update:modelValue', v: Record<string, any>): void
  (e: 'select-field', key: string): void
  (e: 'field-action', action: 'up' | 'down' | 'duplicate' | 'delete', key: string): void
  (e: 'drag-start', key: string): void
}>()
const { t } = useI18n()

const localUsers = ref<UserOption[]>([])
const localDepts = ref<DeptOption[]>([])

onMounted(async () => {
  const needUsers = props.users === undefined
  const needDepts = props.depts === undefined
  if (!needUsers && !needDepts) return
  try {
    const [u, d] = await Promise.all([
      needUsers ? listUserOptions() : Promise.resolve([]),
      needDepts ? listDeptOptions() : Promise.resolve([]),
    ])
    if (needUsers) localUsers.value = u || []
    if (needDepts) localDepts.value = d || []
  } catch {
    // 选项加载失败不影响表单渲染
  }
})

const users = computed(() => props.users ?? localUsers.value)
const depts = computed(() => props.depts ?? localDepts.value)

function setVal(key: string, val: any) {
  emit('update:modelValue', { ...props.modelValue, [key]: val })
}

function permMode(f: FormField): 'edit' | 'hide' | 'read' {
  const p = props.fieldPerms[f.key]
  if (p === 'edit') return 'edit'
  if (p === 'hide') return 'hide'
  return 'read'
}

function isDisabled(f: FormField): boolean {
  if (f.readonly) return true
  if (!props.approvalMode) return false
  return props.fieldPerms[f.key] !== 'edit'
}

function isHidden(f: FormField): boolean {
  if (props.designer) return false
  if (props.approvalMode && props.fieldPerms[f.key] === 'hide' && !props.showPermBadges) return true
  return !evalVisible(f, props.modelValue)
}

function spanOf(f: FormField): number {
  return Math.min(Math.max(f.span || 1, 1), 3)
}

function itemClass(f: FormField): Record<string, boolean> {
  return {
    'wf-form-full': f.type === 'subtable',
    'is-selected': props.designer && props.selectedKey === f.key,
    'is-cond-hidden': props.designer && !evalVisible(f, props.modelValue),
    'is-perm-edit': props.showPermBadges && props.approvalMode && permMode(f) === 'edit',
    'is-perm-hide': props.showPermBadges && props.approvalMode && permMode(f) === 'hide',
  }
}

function permBadge(f: FormField): string {
  if (!props.showPermBadges || !props.approvalMode) return ''
  const mode = permMode(f)
  if (mode === 'edit') return t('workflow.preview.permEdit')
  if (mode === 'hide') return t('workflow.preview.permHide')
  return t('workflow.preview.permRead')
}

function onItemClick(f: FormField) {
  if (props.designer) emit('select-field', f.key)
}

function onDragStart(e: DragEvent, key: string) {
  e.stopPropagation()
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', key)
  }
  emit('drag-start', key)
}

const sections = computed(() => {
  const out: { title: string; fields: FormField[] }[] = []
  for (const f of props.fields || []) {
    const title = (f.group || '').trim()
    const last = out[out.length - 1]
    if (last && last.title === title) last.fields.push(f)
    else out.push({ title, fields: [f] })
  }
  return out
    .map((s) => ({ title: s.title, fields: s.fields.filter((f) => !isHidden(f)) }))
    .filter((s) => s.fields.length > 0)
})

function dictRef(code: string) {
  return useDict(code)
}

function addRow(f: FormField) {
  const rows = Array.isArray(props.modelValue[f.key]) ? [...props.modelValue[f.key]] : []
  rows.push({})
  setVal(f.key, rows)
}

function removeRow(f: FormField, idx: number) {
  const rows = Array.isArray(props.modelValue[f.key]) ? [...props.modelValue[f.key]] : []
  rows.splice(idx, 1)
  setVal(f.key, rows)
}

function setCell(f: FormField, idx: number, colKey: string, val: any) {
  const rows = Array.isArray(props.modelValue[f.key]) ? [...props.modelValue[f.key]] : []
  rows[idx] = { ...(rows[idx] || {}), [colKey]: val }
  setVal(f.key, rows)
}

function sumText(f: FormField): string {
  const source = f.sumFrom ? props.modelValue[f.sumFrom] : props.modelValue[f.key]
  const col = f.sumField || ''
  if (!col) return ''
  const total = sumSubtable(Array.isArray(source) ? source : [], col)
  return `${f.label}: ${total}${f.unit || ''}`
}
</script>

<template>
  <div class="wf-form-sections">
    <div v-for="(sec, si) in sections" :key="si" class="wf-form-section">
      <div v-if="sec.title" class="wf-form-section-title">{{ sec.title }}</div>
      <div class="wf-form-grid">
        <template v-for="f in sec.fields" :key="f.key">
          <div
            class="wf-form-item"
            :class="itemClass(f)"
            :style="f.type === 'subtable' ? undefined : { gridColumn: `span ${spanOf(f)}` }"
            :data-field-key="f.key"
            @click="onItemClick(f)"
          >
            <div v-if="designer" class="wf-field-tools" @click.stop>
              <span class="wf-field-drag" draggable="true" :title="t('workflow.form.dragTip')" @dragstart="onDragStart($event, f.key)">
                <el-icon><Rank /></el-icon>
              </span>
              <el-button link size="small" :icon="Top" :title="t('workflow.form.moveUp')" @click="emit('field-action', 'up', f.key)" />
              <el-button link size="small" :icon="Bottom" :title="t('workflow.form.moveDown')" @click="emit('field-action', 'down', f.key)" />
              <el-button link size="small" :icon="CopyDocument" :title="t('workflow.form.duplicate')" @click="emit('field-action', 'duplicate', f.key)" />
              <el-button link size="small" type="danger" :icon="Delete" :title="t('workflow.form.deleteField')" @click="emit('field-action', 'delete', f.key)" />
            </div>

            <template v-if="f.type === 'subtable'">
              <div class="wf-form-label-row">
                <div class="wf-form-label">
                  <span v-if="f.required" class="text-red-500 mr-1">*</span>{{ f.label }}
                </div>
                <span v-if="designer && !evalVisible(f, modelValue)" class="wf-cond-badge">{{ t('workflow.form.condHidden') }}</span>
                <span v-if="permBadge(f)" class="wf-perm-badge" :class="`is-${permMode(f)}`">{{ permBadge(f) }}</span>
              </div>
              <el-table :data="Array.isArray(modelValue[f.key]) ? modelValue[f.key] : []" size="small" border>
                <el-table-column type="index" width="50" label="#" />
                <el-table-column v-for="col in f.columns || []" :key="col.key" :label="col.label" :min-width="col.width || 120">
                  <template #default="{ row, $index }">
                    <el-select
                      v-if="col.type === 'select'"
                      :model-value="row[col.key]"
                      :disabled="isDisabled(f)"
                      size="small"
                      class="w-full"
                      @update:model-value="(v: any) => setCell(f, $index, col.key, v)"
                    >
                      <el-option v-for="opt in col.options || []" :key="opt.value" :label="opt.label || opt.value" :value="opt.value" />
                    </el-select>
                    <el-date-picker
                      v-else-if="col.type === 'date'"
                      :model-value="row[col.key]"
                      :disabled="isDisabled(f)"
                      type="date"
                      value-format="YYYY-MM-DD"
                      size="small"
                      class="w-full"
                      @update:model-value="(v: any) => setCell(f, $index, col.key, v)"
                    />
                    <el-input-number
                      v-else-if="col.type === 'number'"
                      :model-value="row[col.key]"
                      :disabled="isDisabled(f)"
                      :precision="col.precision ?? 2"
                      :controls="false"
                      size="small"
                      class="w-full"
                      @update:model-value="(v: any) => setCell(f, $index, col.key, v)"
                    />
                    <el-input
                      v-else
                      :model-value="row[col.key]"
                      :disabled="isDisabled(f)"
                      size="small"
                      @update:model-value="(v: string) => setCell(f, $index, col.key, v)"
                    />
                  </template>
                </el-table-column>
                <el-table-column v-if="!isDisabled(f)" :label="t('common.actions')" width="70">
                  <template #default="{ $index }">
                    <el-button link type="danger" size="small" @click="removeRow(f, $index)">{{ t('common.delete') }}</el-button>
                  </template>
                </el-table-column>
              </el-table>
              <div class="mt-1 flex items-center gap-3">
                <el-button v-if="!isDisabled(f)" size="small" @click="addRow(f)">{{ t('form.addColumn') }}</el-button>
                <span v-if="f.sumField" class="text-xs text-slate-500">{{ sumText(f) }}</span>
              </div>
            </template>

            <template v-else>
              <div class="wf-form-label-row">
                <div class="wf-form-label">
                  <span v-if="f.required" class="text-red-500 mr-1">*</span>{{ f.label }}
                </div>
                <span v-if="designer && !evalVisible(f, modelValue)" class="wf-cond-badge">{{ t('workflow.form.condHidden') }}</span>
                <span v-if="permBadge(f)" class="wf-perm-badge" :class="`is-${permMode(f)}`">{{ permBadge(f) }}</span>
              </div>
              <el-input
                v-if="f.type === 'text'"
                :model-value="modelValue[f.key]"
                :placeholder="f.placeholder"
                :disabled="isDisabled(f)"
                clearable
                @update:model-value="(v: string) => setVal(f.key, v)"
              />
              <el-input
                v-else-if="f.type === 'textarea'"
                :model-value="modelValue[f.key]"
                type="textarea"
                :rows="3"
                :placeholder="f.placeholder"
                :disabled="isDisabled(f)"
                @update:model-value="(v: string) => setVal(f.key, v)"
              />
              <el-input-number
                v-else-if="f.type === 'number' || f.type === 'money'"
                :model-value="modelValue[f.key]"
                :disabled="isDisabled(f)"
                :precision="f.precision ?? (f.type === 'money' ? 2 : 0)"
                :min="f.min"
                :max="f.max"
                :controls="false"
                class="w-full"
                @update:model-value="(v: any) => setVal(f.key, v)"
              >
                <template v-if="f.unit" #suffix>{{ f.unit }}</template>
              </el-input-number>
              <el-date-picker
                v-else-if="f.type === 'date'"
                :model-value="modelValue[f.key]"
                type="date"
                value-format="YYYY-MM-DD"
                :disabled="isDisabled(f)"
                class="w-full"
                @update:model-value="(v: any) => setVal(f.key, v)"
              />
              <el-date-picker
                v-else-if="f.type === 'datetime'"
                :model-value="modelValue[f.key]"
                type="datetime"
                value-format="YYYY-MM-DD HH:mm:ss"
                :disabled="isDisabled(f)"
                class="w-full"
                @update:model-value="(v: any) => setVal(f.key, v)"
              />
              <el-date-picker
                v-else-if="f.type === 'daterange'"
                :model-value="modelValue[f.key]"
                type="daterange"
                value-format="YYYY-MM-DD"
                :disabled="isDisabled(f)"
                class="w-full"
                @update:model-value="(v: any) => setVal(f.key, v)"
              />
              <el-select
                v-else-if="f.type === 'select'"
                :model-value="modelValue[f.key]"
                :disabled="isDisabled(f)"
                clearable
                class="w-full"
                @update:model-value="(v: any) => setVal(f.key, v)"
              >
                <el-option v-for="opt in f.options || []" :key="opt.value" :label="opt.label || opt.value" :value="opt.value" />
              </el-select>
              <el-radio-group
                v-else-if="f.type === 'radio'"
                :model-value="modelValue[f.key]"
                :disabled="isDisabled(f)"
                @update:model-value="(v: any) => setVal(f.key, v)"
              >
                <el-radio v-for="opt in f.options || []" :key="opt.value" :value="opt.value">{{ opt.label || opt.value }}</el-radio>
              </el-radio-group>
              <el-checkbox-group
                v-else-if="f.type === 'checkbox'"
                :model-value="Array.isArray(modelValue[f.key]) ? modelValue[f.key] : []"
                :disabled="isDisabled(f)"
                @update:model-value="(v: any) => setVal(f.key, v)"
              >
                <el-checkbox v-for="opt in f.options || []" :key="opt.value" :value="opt.value">{{ opt.label || opt.value }}</el-checkbox>
              </el-checkbox-group>
              <el-select
                v-else-if="f.type === 'dict'"
                :model-value="modelValue[f.key]"
                :disabled="isDisabled(f)"
                clearable
                class="w-full"
                @update:model-value="(v: any) => setVal(f.key, v)"
              >
                <el-option
                  v-for="d in dictRef(f.dictCode || '').value"
                  :key="d.value"
                  :label="resolveDictLabel(d)"
                  :value="d.value"
                />
              </el-select>
              <el-select
                v-else-if="f.type === 'user'"
                :model-value="Array.isArray(modelValue[f.key]) ? modelValue[f.key] : (modelValue[f.key] ? [modelValue[f.key]] : [])"
                multiple
                filterable
                :disabled="isDisabled(f)"
                class="w-full"
                @update:model-value="(v: any) => setVal(f.key, v)"
              >
                <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
              </el-select>
              <el-select
                v-else-if="f.type === 'dept'"
                :model-value="modelValue[f.key]"
                filterable
                clearable
                :disabled="isDisabled(f)"
                class="w-full"
                @update:model-value="(v: any) => setVal(f.key, v)"
              >
                <el-option v-for="d in depts" :key="d.id" :label="d.name" :value="d.id" />
              </el-select>
              <el-switch
                v-else-if="f.type === 'switch'"
                :model-value="!!modelValue[f.key]"
                :disabled="isDisabled(f)"
                @update:model-value="(v: any) => setVal(f.key, !!v)"
              />
              <el-input v-else :model-value="modelValue[f.key]" :disabled="isDisabled(f)" @update:model-value="(v: string) => setVal(f.key, v)" />
            </template>
          </div>
        </template>
      </div>
    </div>
  </div>
</template>

<style scoped>
.wf-form-sections {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.wf-form-section {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.wf-form-section-title {
  font-size: 13px;
  font-weight: 600;
  color: #334155;
  padding-bottom: 6px;
  border-bottom: 1px solid #e2e8f0;
}
.wf-form-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px 18px;
}
.wf-form-item {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  border-radius: 6px;
}
.wf-form-full {
  grid-column: 1 / -1;
}
.wf-form-label-row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.wf-form-label {
  font-size: 13px;
  color: #475569;
  line-height: 20px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wf-cond-badge,
.wf-perm-badge {
  flex-shrink: 0;
  font-size: 11px;
  line-height: 16px;
  padding: 0 5px;
  border-radius: 4px;
  white-space: nowrap;
}
.wf-cond-badge {
  color: #64748b;
  background: #f1f5f9;
  border: 1px dashed #cbd5e1;
}
.wf-perm-badge.is-edit {
  color: #2563eb;
  background: #eff6ff;
}
.wf-perm-badge.is-read {
  color: #64748b;
  background: #f1f5f9;
}
.wf-perm-badge.is-hide {
  color: #dc2626;
  background: #fef2f2;
}
.wf-form-item.is-cond-hidden > :not(.wf-field-tools) {
  opacity: 0.72;
}
.wf-form-item.is-cond-hidden {
  outline: 1px dashed #cbd5e1;
  outline-offset: 4px;
  border-radius: 6px;
}
.wf-form-item.is-perm-hide > :not(.wf-field-tools) {
  opacity: 0.55;
}
.wf-field-tools {
  display: none;
  position: absolute;
  top: -26px;
  right: 0;
  z-index: 5;
  align-items: center;
  gap: 2px;
  padding: 1px 4px;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  box-shadow: 0 2px 6px rgba(15, 23, 42, 0.08);
}
.wf-form-item:hover > .wf-field-tools,
.wf-form-item.is-selected > .wf-field-tools {
  display: flex;
}
.wf-field-drag {
  display: inline-flex;
  align-items: center;
  padding: 2px 3px;
  cursor: grab;
  color: #94a3b8;
}
.wf-form-item.is-selected {
  outline: 2px solid #2563eb;
  outline-offset: 6px;
}
</style>
