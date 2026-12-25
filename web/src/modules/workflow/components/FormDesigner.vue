<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CopyDocument, Delete, EditPen, Plus, Rank } from '@element-plus/icons-vue'
import type { DeptOption, FormField, FormFieldType, GraphNode, SubTableColumn, UserOption, VisibleCondition } from '../api'
import { fieldKeyError, initFormData } from '../utils/form'
import DynamicForm from './DynamicForm.vue'

const props = withDefaults(defineProps<{
  modelValue: FormField[]
  readonly?: boolean
  nodes?: GraphNode[]
  users?: UserOption[]
  depts?: DeptOption[]
  title?: string
}>(), {
  readonly: false,
  nodes: () => [],
  title: '',
})

const emit = defineEmits<{ (e: 'update:modelValue', v: FormField[]): void }>()
const { t } = useI18n()

const PALETTE_GROUPS: { key: string; types: FormFieldType[] }[] = [
  { key: 'basic', types: ['text', 'textarea', 'number', 'money'] },
  { key: 'choice', types: ['select', 'radio', 'checkbox', 'dict', 'switch'] },
  { key: 'date', types: ['date', 'datetime', 'daterange'] },
  { key: 'org', types: ['user', 'dept'] },
  { key: 'advanced', types: ['subtable'] },
]
const ALL_TYPES: FormFieldType[] = [
  'text', 'textarea', 'number', 'money', 'date', 'datetime', 'daterange',
  'select', 'radio', 'checkbox', 'dict', 'user', 'dept', 'switch', 'subtable',
]
const VISIBLE_OPS: VisibleCondition['operator'][] = ['==', '!=', '>', '>=', '<', '<=', 'in']
const COL_TYPES: SubTableColumn['type'][] = ['text', 'number', 'select', 'date']

const fields = computed(() => props.modelValue || [])

const selectedKey = ref('')
const viewMode = ref<'applicant' | 'approver'>('applicant')
const approverNodeId = ref('')
const previewData = ref<Record<string, any>>(initFormData(props.modelValue || []))
const dragKey = ref('')
const batchOpen = ref(false)
const batchText = ref('')
const sheetRef = ref<HTMLElement | null>(null)

const approveNodes = computed(() => (props.nodes || []).filter((n) => n.type === 'approve'))
const approverNode = computed(() => approveNodes.value.find((n) => n.id === approverNodeId.value) || null)
const selectedField = computed(() => fields.value.find((f) => f.key === selectedKey.value) || null)
const groupOptions = computed(() => Array.from(new Set(fields.value.map((f) => (f.group || '').trim()).filter(Boolean))))
const otherFields = computed(() => fields.value.filter((f) => f.key !== selectedKey.value))
const targetField = computed(() => {
  const cond = selectedField.value?.visibleWhen
  if (!cond || !cond.field) return null
  return fields.value.find((f) => f.key === cond.field) || null
})

watch(
  () => fields.value.map((f) => f.key).join('|'),
  () => {
    if (selectedKey.value && !fields.value.some((f) => f.key === selectedKey.value)) {
      selectedKey.value = ''
    }
    previewData.value = { ...initFormData(fields.value), ...previewData.value }
  },
)

watch(selectedKey, () => {
  batchOpen.value = false
  batchText.value = ''
})

function patchAll(next: FormField[]) {
  emit('update:modelValue', next)
}

function patchByKey(key: string, p: Partial<FormField>) {
  patchAll(fields.value.map((f) => (f.key === key ? { ...f, ...p } : f)))
  if (p.key !== undefined && selectedKey.value === key && p.key !== key) {
    selectedKey.value = p.key
  }
}

function patchSelected(p: Partial<FormField>) {
  if (!selectedKey.value) return
  patchByKey(selectedKey.value, p)
}

function onKeyInput(v: string) {
  if (selectedField.value) patchByKey(selectedField.value.key, { key: v })
}

function nextFieldKey(): string {
  let seq = fields.value.length + 1
  while (fields.value.some((f) => f.key === `field_${seq}`)) seq++
  return `field_${seq}`
}

function defaultOptions(): FormField['options'] {
  return [
    { label: t('workflow.form.option1'), value: t('workflow.form.option1') },
    { label: t('workflow.form.option2'), value: t('workflow.form.option2') },
  ]
}

function createField(type: FormFieldType): FormField {
  const f: FormField = {
    key: nextFieldKey(),
    label: t(`workflow.fieldType.${type}`),
    type,
    span: type === 'textarea' || type === 'subtable' ? 3 : 1,
  }
  if (type === 'select' || type === 'radio' || type === 'checkbox') {
    f.options = defaultOptions()
  }
  if (type === 'subtable') {
    f.columns = [{ key: 'col_1', label: t('workflow.form.column1'), type: 'text' }]
  }
  return f
}

function changeType(v: FormFieldType) {
  const f = selectedField.value
  if (!f) return
  const p: Partial<FormField> = { type: v }
  if ((v === 'select' || v === 'radio' || v === 'checkbox') && !(f.options && f.options.length > 0)) {
    p.options = defaultOptions()
  }
  if (v === 'subtable' && !(f.columns && f.columns.length > 0)) {
    p.columns = [{ key: 'col_1', label: t('workflow.form.column1'), type: 'text' }]
  }
  patchSelected(p)
}

function insertFieldAt(type: FormFieldType, beforeKey?: string) {
  if (props.readonly) return
  const f = createField(type)
  const list = [...fields.value]
  const idx = beforeKey ? list.findIndex((x) => x.key === beforeKey) : -1
  if (idx >= 0) list.splice(idx, 0, f)
  else list.push(f)
  patchAll(list)
  selectField(f.key)
}

function addField(type: FormFieldType) {
  insertFieldAt(type)
}

function duplicateField(key: string) {
  if (props.readonly) return
  const idx = fields.value.findIndex((f) => f.key === key)
  if (idx < 0) return
  const src = fields.value[idx]
  let newKey = `${src.key}_copy`
  let seq = 2
  while (fields.value.some((f) => f.key === newKey)) newKey = `${src.key}_copy${seq++}`
  const copy: FormField = JSON.parse(JSON.stringify(src))
  copy.key = newKey
  copy.label = `${src.label} ${t('workflow.form.copySuffix')}`
  const list = [...fields.value]
  list.splice(idx + 1, 0, copy)
  patchAll(list)
  selectField(newKey)
}

function removeField(key: string) {
  if (props.readonly) return
  patchAll(fields.value.filter((f) => f.key !== key))
  if (selectedKey.value === key) selectedKey.value = ''
}

function moveField(key: string, delta: number) {
  if (props.readonly) return
  const idx = fields.value.findIndex((f) => f.key === key)
  const target = idx + delta
  if (idx < 0 || target < 0 || target >= fields.value.length) return
  const list = [...fields.value]
  const [item] = list.splice(idx, 1)
  list.splice(target, 0, item)
  patchAll(list)
}

function moveFieldTo(fromKey: string, toKey: string) {
  if (props.readonly || fromKey === toKey) return
  const fromIdx = fields.value.findIndex((f) => f.key === fromKey)
  const toIdx = fields.value.findIndex((f) => f.key === toKey)
  if (fromIdx < 0 || toIdx < 0) return
  const list = [...fields.value]
  const [item] = list.splice(fromIdx, 1)
  list.splice(toIdx, 0, item)
  patchAll(list)
}

function onFieldAction(action: 'up' | 'down' | 'duplicate' | 'delete', key: string) {
  if (action === 'up') moveField(key, -1)
  else if (action === 'down') moveField(key, 1)
  else if (action === 'duplicate') duplicateField(key)
  else removeField(key)
}

function selectField(key: string) {
  selectedKey.value = key
  nextTick(() => {
    const el = sheetRef.value?.querySelector(`[data-field-key="${CSS.escape(key)}"]`) as HTMLElement | null
    el?.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
  })
}

function clearSelect() {
  selectedKey.value = ''
}

function onPaletteDrag(e: DragEvent, type: FormFieldType) {
  if (props.readonly) return
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'copy'
    e.dataTransfer.setData('application/wf-field', type)
    e.dataTransfer.setData('text/plain', type)
  }
}

function onFieldDragStart(key: string) {
  dragKey.value = key
}

function onCanvasDrop(e: DragEvent) {
  e.preventDefault()
  if (props.readonly) return
  const paletteType = e.dataTransfer?.getData('application/wf-field') as FormFieldType | ''
  const targetEl = (e.target as HTMLElement | null)?.closest?.('[data-field-key]') as HTMLElement | null
  const targetKey = targetEl?.dataset?.fieldKey || ''
  if (paletteType && ALL_TYPES.includes(paletteType)) {
    insertFieldAt(paletteType, targetKey || undefined)
    dragKey.value = ''
    return
  }
  const moveKey = dragKey.value || e.dataTransfer?.getData('text/plain') || ''
  if (moveKey && fields.value.some((f) => f.key === moveKey) && targetKey && targetKey !== moveKey) {
    moveFieldTo(moveKey, targetKey)
  }
  dragKey.value = ''
}

function onOutlineDrag(e: DragEvent, key: string) {
  dragKey.value = key
  if (e.dataTransfer) {
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', key)
  }
}

function onOutlineDrop(targetKey: string) {
  if (dragKey.value && dragKey.value !== targetKey) moveFieldTo(dragKey.value, targetKey)
  dragKey.value = ''
}

function keyError(f: FormField): string {
  const code = fieldKeyError(f, fields.value)
  if (!code) return ''
  return t(`workflow.form.err_${code}`)
}

function spanOf(f: FormField): number {
  return Math.min(Math.max(f.span || 1, 1), 3)
}

function hasOptions(type: FormFieldType): boolean {
  return type === 'select' || type === 'radio' || type === 'checkbox'
}

function addOption() {
  const f = selectedField.value
  if (!f) return
  patchSelected({ options: [...(f.options || []), { label: '', value: '' }] })
}

function patchOption(oi: number, p: Partial<{ label: string; value: string }>) {
  const f = selectedField.value
  if (!f) return
  patchSelected({
    options: (f.options || []).map((o, i) => {
      if (i !== oi) return o
      const next = { ...o, ...p }
      // 存储值未填或仍与旧名称一致时，跟随选项名称自动同步，避免出现“名称为空/值与名称不一致导致下拉仍显示旧名称”
      if (p.label !== undefined && (o.value === '' || o.value === o.label)) {
        next.value = p.label
      }
      return next
    }),
  })
}

function removeOption(oi: number) {
  const f = selectedField.value
  if (!f) return
  patchSelected({ options: (f.options || []).filter((_, i) => i !== oi) })
}

function toggleBatch() {
  const f = selectedField.value
  if (!f) return
  if (batchOpen.value) {
    batchOpen.value = false
    return
  }
  batchText.value = (f.options || []).map((o) => (o.value && o.value !== o.label ? `${o.label}=${o.value}` : o.label)).join('\n')
  batchOpen.value = true
}

function applyBatch() {
  const f = selectedField.value
  if (!f) return
  const lines = batchText.value.split(/\r?\n/).map((s) => s.trim()).filter(Boolean)
  const options = lines.map((line, i) => {
    const idx = line.indexOf('=')
    if (idx > 0) {
      const label = line.slice(0, idx).trim()
      const value = line.slice(idx + 1).trim() || `opt_${i + 1}`
      return { label, value }
    }
    return { label: line, value: line }
  })
  patchSelected({ options })
  batchOpen.value = false
}

function addColumn() {
  const f = selectedField.value
  if (!f) return
  const cols = f.columns || []
  let seq = cols.length + 1
  while (cols.some((c) => c.key === `col_${seq}`)) seq++
  patchSelected({ columns: [...cols, { key: `col_${seq}`, label: '', type: 'text' }] })
}

function patchColumn(ci: number, p: Partial<SubTableColumn>) {
  const f = selectedField.value
  if (!f) return
  patchSelected({ columns: (f.columns || []).map((c, i) => (i === ci ? { ...c, ...p } : c)) })
}

function removeColumn(ci: number) {
  const f = selectedField.value
  if (!f) return
  patchSelected({ columns: (f.columns || []).filter((_, i) => i !== ci) })
}

function patchVisible(p: Partial<VisibleCondition>) {
  const f = selectedField.value
  if (!f) return
  const base: VisibleCondition = f.visibleWhen || { field: '', operator: '==', value: '' }
  patchSelected({ visibleWhen: { ...base, ...p } })
}

function setVisibleEnabled(enabled: boolean) {
  if (enabled) patchVisible({})
  else patchSelected({ visibleWhen: undefined })
}

function setSpan(v: string | number | boolean | undefined) {
  patchSelected({ span: Number(v) || 1 })
}
</script>

<template>
  <div class="wf-fd">
    <aside class="wf-fd-left">
      <div class="wf-fd-panel-title">{{ t('workflow.form.palette') }}</div>
      <div v-for="grp in PALETTE_GROUPS" :key="grp.key" class="wf-fd-group">
        <div class="wf-fd-group-title">{{ t(`workflow.form.group_${grp.key}`) }}</div>
        <div class="wf-fd-palette">
          <button
            v-for="ft in grp.types"
            :key="ft"
            type="button"
            class="wf-fd-pal-btn"
            :disabled="readonly"
            draggable
            @dragstart="onPaletteDrag($event, ft)"
            @click="addField(ft)"
          >
            {{ t(`workflow.fieldType.${ft}`) }}
          </button>
        </div>
      </div>
      <div class="wf-fd-panel-title wf-fd-mt">{{ t('workflow.form.outline') }}（{{ fields.length }}）</div>
      <div v-if="fields.length === 0" class="wf-fd-outline-empty">{{ t('workflow.form.empty') }}</div>
      <div v-else class="wf-fd-outline">
        <div
          v-for="f in fields"
          :key="f.key"
          class="wf-fd-outline-item"
          :class="{ active: selectedKey === f.key, error: !!fieldKeyError(f, fields) }"
          draggable
          @dragstart="onOutlineDrag($event, f.key)"
          @dragover.prevent
          @drop.stop="onOutlineDrop(f.key)"
          @click="selectField(f.key)"
        >
          <el-icon class="wf-fd-outline-drag"><Rank /></el-icon>
          <span class="wf-fd-outline-label">{{ f.label || t('workflow.form.labelPlaceholder') }}</span>
          <span class="wf-fd-outline-type">{{ t(`workflow.fieldType.${f.type}`) }}</span>
        </div>
      </div>
    </aside>

    <section class="wf-fd-center">
      <div class="wf-fd-toolbar">
        <div class="wf-fd-toolbar-left">
          <span class="wf-fd-panel-title">{{ t('workflow.form.canvas') }}</span>
          <span class="wf-fd-toolbar-hint">{{ t('workflow.form.canvasHint') }}</span>
        </div>
        <div class="wf-fd-toolbar-right">
          <el-radio-group v-model="viewMode" size="small">
            <el-radio-button value="applicant">{{ t('workflow.form.viewApplicant') }}</el-radio-button>
            <el-radio-button value="approver" :disabled="approveNodes.length === 0">{{ t('workflow.form.viewApprover') }}</el-radio-button>
          </el-radio-group>
          <el-select
            v-if="viewMode === 'approver'"
            v-model="approverNodeId"
            size="small"
            style="width: 170px"
            :placeholder="t('workflow.preview.selectNode')"
          >
            <el-option v-for="n in approveNodes" :key="n.id" :label="n.name || n.id" :value="n.id" />
          </el-select>
        </div>
      </div>

      <div ref="sheetRef" class="wf-fd-sheet-wrap" @dragover.prevent @drop="onCanvasDrop" @click.self="clearSelect">
        <div class="wf-fd-sheet" @click.self="clearSelect">
          <div class="wf-fd-sheet-title">{{ title || t('workflow.apply.formTitle') }}</div>
          <div v-if="viewMode === 'approver'" class="wf-fd-sheet-tip">{{ t('workflow.preview.approverHint') }}</div>
          <el-empty v-if="fields.length === 0" :description="t('workflow.form.emptyHint')" :image-size="70" />
          <DynamicForm
            v-else
            v-model="previewData"
            :fields="fields"
            designer
            :selected-key="selectedKey"
            :approval-mode="viewMode === 'approver'"
            :field-perms="approverNode?.fieldPerms || {}"
            :show-perm-badges="viewMode === 'approver'"
            :users="users"
            :depts="depts"
            @select-field="selectField"
            @field-action="onFieldAction"
            @drag-start="onFieldDragStart"
          />
        </div>
      </div>
    </section>

    <aside class="wf-fd-right">
      <template v-if="selectedField">
        <div class="wf-fd-right-head">
          <span class="wf-fd-panel-title">{{ t('workflow.form.fieldProps') }}</span>
          <div v-if="!readonly" class="wf-fd-right-actions">
            <el-button link size="small" :icon="CopyDocument" :title="t('workflow.form.duplicate')" @click="duplicateField(selectedField.key)" />
            <el-button link size="small" type="danger" :icon="Delete" :title="t('workflow.form.deleteField')" @click="removeField(selectedField.key)" />
          </div>
        </div>

        <div class="wf-fd-prop">
          <div class="wf-fd-prop-label">{{ t('workflow.form.label') }}</div>
          <el-input
            :model-value="selectedField.label"
            size="small"
            :disabled="readonly"
            :placeholder="t('workflow.form.labelPlaceholder')"
            @update:model-value="(v: string) => patchSelected({ label: v })"
          />
        </div>

        <div class="wf-fd-prop">
          <div class="wf-fd-prop-label">{{ t('workflow.form.key') }}</div>
          <el-input
            :model-value="selectedField.key"
            size="small"
            :disabled="readonly"
            :placeholder="t('workflow.form.keyPlaceholder')"
            :class="{ 'is-error': !!keyError(selectedField) }"
            @update:model-value="onKeyInput"
          />
          <div v-if="keyError(selectedField)" class="wf-fd-err">{{ keyError(selectedField) }}</div>
          <div v-else class="wf-fd-ok">{{ t('workflow.form.keyOk') }}</div>
        </div>

        <div class="wf-fd-prop">
          <div class="wf-fd-prop-label">{{ t('workflow.form.type') }}</div>
          <el-select
            :model-value="selectedField.type"
            size="small"
            class="w-full"
            :disabled="readonly"
            @update:model-value="(v: any) => changeType(v as FormFieldType)"
          >
            <el-option v-for="ft in ALL_TYPES" :key="ft" :label="t(`workflow.fieldType.${ft}`)" :value="ft" />
          </el-select>
        </div>

        <div class="wf-fd-prop">
          <div class="wf-fd-prop-label">{{ t('workflow.form.span') }}</div>
          <el-radio-group :model-value="spanOf(selectedField)" size="small" :disabled="readonly" @update:model-value="setSpan">
            <el-radio-button :value="1">{{ t('workflow.form.span1') }}</el-radio-button>
            <el-radio-button :value="2">{{ t('workflow.form.span2') }}</el-radio-button>
            <el-radio-button :value="3">{{ t('workflow.form.span3') }}</el-radio-button>
          </el-radio-group>
        </div>

        <div class="wf-fd-prop-row">
          <el-checkbox :model-value="!!selectedField.required" :disabled="readonly" @update:model-value="(v: any) => patchSelected({ required: !!v })">
            {{ t('workflow.form.required') }}
          </el-checkbox>
          <el-checkbox :model-value="!!selectedField.readonly" :disabled="readonly" @update:model-value="(v: any) => patchSelected({ readonly: !!v })">
            {{ t('workflow.form.readonly') }}
          </el-checkbox>
        </div>

        <div class="wf-fd-prop">
          <div class="wf-fd-prop-label">{{ t('workflow.form.placeholder') }}</div>
          <el-input
            :model-value="selectedField.placeholder"
            size="small"
            :disabled="readonly"
            @update:model-value="(v: string) => patchSelected({ placeholder: v })"
          />
        </div>

        <div class="wf-fd-prop">
          <div class="wf-fd-prop-label">{{ t('workflow.form.group') }}</div>
          <el-select
            :model-value="selectedField.group || ''"
            size="small"
            class="w-full"
            filterable
            allow-create
            default-first-option
            clearable
            :disabled="readonly"
            @update:model-value="(v: any) => patchSelected({ group: v || '' })"
          >
            <el-option v-for="g in groupOptions" :key="g" :label="g" :value="g" />
          </el-select>
        </div>

        <div v-if="selectedField.type !== 'subtable'" class="wf-fd-prop">
          <div class="wf-fd-prop-label">{{ t('workflow.form.defaultValue') }}</div>
          <el-select
            v-if="selectedField.type === 'select' || selectedField.type === 'radio'"
            :model-value="selectedField.defaultValue ?? ''"
            size="small"
            class="w-full"
            clearable
            :disabled="readonly"
            @update:model-value="(v: any) => patchSelected({ defaultValue: v ?? '' })"
          >
            <el-option v-for="opt in selectedField.options || []" :key="opt.value" :label="opt.label || opt.value" :value="opt.value" />
          </el-select>
          <el-input
            v-else
            :model-value="selectedField.defaultValue === undefined ? '' : String(selectedField.defaultValue)"
            size="small"
            :disabled="readonly"
            @update:model-value="(v: string) => patchSelected({ defaultValue: v })"
          />
        </div>

        <template v-if="selectedField.type === 'number' || selectedField.type === 'money'">
          <div class="wf-fd-prop-row">
            <div class="wf-fd-prop wf-fd-prop-half">
              <div class="wf-fd-prop-label">{{ t('workflow.form.unit') }}</div>
              <el-input :model-value="selectedField.unit" size="small" :disabled="readonly" @update:model-value="(v: string) => patchSelected({ unit: v })" />
            </div>
            <div class="wf-fd-prop wf-fd-prop-half">
              <div class="wf-fd-prop-label">{{ t('workflow.form.precision') }}</div>
              <el-input-number
                :model-value="selectedField.precision ?? 2"
                :min="0"
                :max="6"
                size="small"
                style="width: 100%"
                :disabled="readonly"
                @update:model-value="(v: any) => patchSelected({ precision: Number(v) || 0 })"
              />
            </div>
          </div>
          <div class="wf-fd-prop">
            <div class="wf-fd-prop-label">{{ t('workflow.form.sumFrom') }}</div>
            <el-select
              :model-value="selectedField.sumFrom || ''"
              size="small"
              class="w-full"
              clearable
              :disabled="readonly"
              @update:model-value="(v: any) => patchSelected({ sumFrom: v || '' })"
            >
              <el-option v-for="sf in fields.filter((x) => x.type === 'subtable')" :key="sf.key" :label="sf.label || sf.key" :value="sf.key" />
            </el-select>
          </div>
          <div class="wf-fd-prop">
            <div class="wf-fd-prop-label">{{ t('workflow.form.sumField') }}</div>
            <el-input :model-value="selectedField.sumField" size="small" :disabled="readonly" @update:model-value="(v: string) => patchSelected({ sumField: v })" />
          </div>
        </template>

        <div v-if="selectedField.type === 'dict'" class="wf-fd-prop">
          <div class="wf-fd-prop-label">{{ t('workflow.form.dictCode') }}</div>
          <el-input :model-value="selectedField.dictCode" size="small" :disabled="readonly" @update:model-value="(v: string) => patchSelected({ dictCode: v })" />
        </div>

        <div v-if="hasOptions(selectedField.type)" class="wf-fd-block">
          <div class="wf-fd-block-head">
            <span>{{ t('workflow.form.options') }}</span>
            <el-button v-if="!readonly" link type="primary" size="small" @click="toggleBatch">
              {{ batchOpen ? t('workflow.form.batchClose') : t('workflow.form.batchEdit') }}
            </el-button>
          </div>
          <template v-if="batchOpen">
            <el-input
              v-model="batchText"
              type="textarea"
              :rows="5"
              :placeholder="t('workflow.form.batchHint')"
            />
            <div class="wf-fd-batch-actions">
              <el-button size="small" type="primary" @click="applyBatch">{{ t('workflow.form.batchApply') }}</el-button>
            </div>
          </template>
          <template v-else>
            <div class="wf-fd-opt-head">
              <span>{{ t('workflow.form.optionName') }}</span>
              <span>{{ t('workflow.form.optionValue') }}</span>
              <span />
            </div>
            <div v-for="(opt, oi) in selectedField.options || []" :key="oi" class="wf-fd-two-col">
              <el-input :model-value="opt.label" size="small" :placeholder="t('workflow.form.optionName')" :disabled="readonly" @update:model-value="(v: string) => patchOption(oi, { label: v })" />
              <el-input :model-value="opt.value" size="small" :placeholder="t('workflow.form.optionValue')" :disabled="readonly" @update:model-value="(v: string) => patchOption(oi, { value: v })" />
              <el-button v-if="!readonly" link type="danger" size="small" :icon="Delete" @click="removeOption(oi)" />
            </div>
            <el-button v-if="!readonly" link type="primary" size="small" :icon="Plus" @click="addOption">{{ t('workflow.form.addOption') }}</el-button>
            <div class="wf-fd-opt-hint">{{ t('workflow.form.optionHint') }}</div>
          </template>
        </div>

        <div v-if="selectedField.type === 'subtable'" class="wf-fd-block">
          <div class="wf-fd-block-head">
            <span>{{ t('workflow.form.columns') }}</span>
          </div>
          <div v-for="(col, ci) in selectedField.columns || []" :key="ci" class="wf-fd-col-row">
            <div class="wf-fd-two-col">
              <el-input :model-value="col.label" size="small" :placeholder="t('workflow.form.colLabel')" :disabled="readonly" @update:model-value="(v: string) => patchColumn(ci, { label: v })" />
              <el-input :model-value="col.key" size="small" :placeholder="t('workflow.form.colKey')" :disabled="readonly" @update:model-value="(v: string) => patchColumn(ci, { key: v })" />
              <el-button v-if="!readonly" link type="danger" size="small" :icon="Delete" @click="removeColumn(ci)" />
            </div>
            <div class="wf-fd-inline-row">
              <el-select :model-value="col.type" size="small" style="width: 100px" :disabled="readonly" @update:model-value="(v: any) => patchColumn(ci, { type: v })">
                <el-option v-for="ct in COL_TYPES" :key="ct" :label="t(`workflow.fieldType.${ct}`)" :value="ct" />
              </el-select>
              <el-checkbox :model-value="!!col.required" :disabled="readonly" @update:model-value="(v: any) => patchColumn(ci, { required: !!v })">
                {{ t('workflow.form.required') }}
              </el-checkbox>
            </div>
          </div>
          <el-button v-if="!readonly" link type="primary" size="small" :icon="Plus" @click="addColumn">{{ t('workflow.form.addColumn') }}</el-button>
        </div>

        <div class="wf-fd-block">
          <div class="wf-fd-block-head">
            <el-checkbox :model-value="!!selectedField.visibleWhen" :disabled="readonly" @update:model-value="(v: any) => setVisibleEnabled(!!v)">
              {{ t('workflow.form.visibleWhen') }}
            </el-checkbox>
          </div>
          <template v-if="selectedField.visibleWhen">
            <el-select
              :model-value="selectedField.visibleWhen.field"
              size="small"
              class="w-full"
              :disabled="readonly"
              :placeholder="t('workflow.form.condField')"
              @update:model-value="(v: any) => patchVisible({ field: v })"
            >
              <el-option v-for="other in otherFields" :key="other.key" :label="other.label || other.key" :value="other.key" />
            </el-select>
            <div class="wf-fd-inline-row">
              <el-select
                :model-value="selectedField.visibleWhen.operator"
                size="small"
                style="width: 82px"
                :disabled="readonly"
                @update:model-value="(v: any) => patchVisible({ operator: v })"
              >
                <el-option v-for="op in VISIBLE_OPS" :key="op" :label="op" :value="op" />
              </el-select>
              <el-select
                v-if="targetField && (targetField.type === 'select' || targetField.type === 'radio' || targetField.type === 'checkbox') && (targetField.options || []).length > 0"
                :model-value="selectedField.visibleWhen.value"
                size="small"
                class="wf-fd-grow"
                :disabled="readonly"
                @update:model-value="(v: any) => patchVisible({ value: v })"
              >
                <el-option v-for="opt in targetField.options || []" :key="opt.value" :label="opt.label || opt.value" :value="opt.value" />
              </el-select>
              <el-input
                v-else
                :model-value="selectedField.visibleWhen.value"
                size="small"
                class="wf-fd-grow"
                :disabled="readonly"
                :placeholder="t('workflow.form.value')"
                @update:model-value="(v: string) => patchVisible({ value: v })"
              />
            </div>
          </template>
        </div>
      </template>

      <div v-else class="wf-fd-empty-prop">
        <el-icon :size="26"><EditPen /></el-icon>
        <div>{{ t('workflow.form.selectFieldTip') }}</div>
      </div>
    </aside>
  </div>
</template>

<style scoped>
.wf-fd {
  display: flex;
  gap: 10px;
  height: 100%;
  min-height: 0;
}
.wf-fd-left,
.wf-fd-right {
  flex-shrink: 0;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  padding: 10px;
  overflow: auto;
}
.wf-fd-left {
  width: 176px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.wf-fd-right {
  width: 300px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.wf-fd-center {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.wf-fd-panel-title {
  font-size: 12px;
  font-weight: 600;
  color: #475569;
  letter-spacing: 0.02em;
}
.wf-fd-mt {
  margin-top: 6px;
  padding-top: 10px;
  border-top: 1px solid #eef2f7;
}
.wf-fd-group-title {
  font-size: 11px;
  color: #94a3b8;
  margin-bottom: 4px;
}
.wf-fd-palette {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 4px;
}
.wf-fd-pal-btn {
  font-size: 12px;
  color: #334155;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  padding: 4px 2px;
  cursor: pointer;
  transition: border-color 0.15s, color 0.15s, background 0.15s;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.wf-fd-pal-btn:hover:not(:disabled) {
  border-color: #2563eb;
  color: #2563eb;
  background: #eff6ff;
}
.wf-fd-pal-btn:disabled {
  cursor: not-allowed;
  opacity: 0.6;
}
.wf-fd-outline {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.wf-fd-outline-empty {
  font-size: 12px;
  color: #94a3b8;
  padding: 6px 2px;
}
.wf-fd-outline-item {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 4px 6px;
  border-radius: 5px;
  font-size: 12px;
  color: #475569;
  cursor: pointer;
  border: 1px solid transparent;
}
.wf-fd-outline-item:hover {
  background: #f8fafc;
}
.wf-fd-outline-item.active {
  background: #eff6ff;
  border-color: #bfdbfe;
  color: #1d4ed8;
}
.wf-fd-outline-item.error {
  color: #dc2626;
}
.wf-fd-outline-drag {
  color: #cbd5e1;
  cursor: grab;
  flex-shrink: 0;
}
.wf-fd-outline-label {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wf-fd-outline-type {
  font-size: 11px;
  color: #94a3b8;
  flex-shrink: 0;
}
.wf-fd-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  padding: 6px 10px;
  flex-wrap: wrap;
}
.wf-fd-toolbar-left,
.wf-fd-toolbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
}
.wf-fd-toolbar-hint {
  font-size: 11px;
  color: #94a3b8;
}
.wf-fd-sheet-wrap {
  flex: 1;
  min-height: 0;
  overflow: auto;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #f1f5f9;
  padding: 18px;
}
.wf-fd-sheet {
  max-width: 860px;
  min-height: 100%;
  margin: 0 auto;
  background: #fff;
  border: 1px solid #e2e8f0;
  border-radius: 10px;
  padding: 22px 26px 30px;
  box-sizing: border-box;
}
.wf-fd-sheet-title {
  font-size: 16px;
  font-weight: 600;
  color: #1e293b;
  margin-bottom: 16px;
}
.wf-fd-sheet-tip {
  font-size: 12px;
  color: #2563eb;
  background: #eff6ff;
  border: 1px solid #dbeafe;
  border-radius: 6px;
  padding: 4px 8px;
  margin-bottom: 14px;
}
.wf-fd-right-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-bottom: 8px;
  border-bottom: 1px solid #eef2f7;
}
.wf-fd-right-actions {
  display: flex;
  align-items: center;
  gap: 2px;
}
.wf-fd-prop {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.wf-fd-prop-label {
  font-size: 12px;
  color: #64748b;
}
.wf-fd-prop-row {
  display: flex;
  align-items: center;
  gap: 14px;
  flex-wrap: wrap;
}
.wf-fd-prop-half {
  flex: 1;
  min-width: 0;
}
.wf-fd-err {
  font-size: 11px;
  color: #dc2626;
}
.wf-fd-ok {
  font-size: 11px;
  color: #16a34a;
}
.wf-fd-right :deep(.is-error .el-input__wrapper) {
  box-shadow: 0 0 0 1px #dc2626 inset;
}
.wf-fd-block {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-top: 8px;
  border-top: 1px solid #eef2f7;
}
.wf-fd-block-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  font-weight: 600;
  color: #475569;
}
.wf-fd-inline-row {
  display: flex;
  align-items: center;
  gap: 4px;
}
.wf-fd-two-col {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 24px;
  align-items: center;
  gap: 4px;
}
.wf-fd-two-col > :deep(.el-input) {
  width: 100%;
  min-width: 0;
}
.wf-fd-two-col > .el-button {
  justify-self: center;
}
.wf-fd-grow {
  flex: 1;
  min-width: 0;
}
.wf-fd-col-row {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 6px;
  border: 1px solid #eef2f7;
  border-radius: 6px;
}
.wf-fd-batch-actions {
  display: flex;
  justify-content: flex-end;
}
.wf-fd-opt-head {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 24px;
  gap: 4px;
  font-size: 11px;
  color: #94a3b8;
  padding: 0 2px;
}
.wf-fd-opt-hint {
  font-size: 11px;
  line-height: 1.4;
  color: #94a3b8;
}
.wf-fd-empty-prop {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: #94a3b8;
  font-size: 12px;
  text-align: center;
  padding: 20px 8px;
}
</style>
