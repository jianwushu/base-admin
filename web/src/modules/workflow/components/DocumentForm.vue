<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus } from '@element-plus/icons-vue'
import { useDict } from '@/kernel/composables/useDict'
import { resolveDictLabel } from '@/kernel/i18n'
import type { DeptOption, FormField, SubTableColumn, UserOption } from '../api'
import { evalVisible, splitDocFields, sumSubtable, type DocMetaItem } from '../utils/form'

const props = withDefaults(defineProps<{
  fields: FormField[]
  modelValue: Record<string, any>
  title: string
  summary: string
  meta?: DocMetaItem[]
  users?: UserOption[]
  depts?: DeptOption[]
}>(), {
  meta: () => [],
  users: () => [],
  depts: () => [],
})

const emit = defineEmits<{
  (e: 'update:modelValue', v: Record<string, any>): void
  (e: 'update:title', v: string): void
  (e: 'update:summary', v: string): void
}>()
const { t } = useI18n()

const split = computed(() => splitDocFields(props.fields))
const headerFields = computed(() => split.value.header.filter((f) => evalVisible(f, props.modelValue)))
const detailFields = computed(() => split.value.details.filter((f) => evalVisible(f, props.modelValue)))

const metaLines = computed(() => {
  const lines: DocMetaItem[][] = []
  for (let i = 0; i < props.meta.length; i += 2) lines.push(props.meta.slice(i, i + 2))
  return lines
})

interface HeaderSection {
  title: string
  lines: FormField[][]
}

function isFull(f: FormField): boolean {
  return f.type === 'textarea' || (f.span || 1) >= 2
}

function packLines(fields: FormField[]): FormField[][] {
  const lines: FormField[][] = []
  let cur: FormField[] = []
  for (const f of fields) {
    if (isFull(f)) {
      if (cur.length) {
        lines.push(cur)
        cur = []
      }
      lines.push([f])
    } else {
      cur.push(f)
      if (cur.length === 2) {
        lines.push(cur)
        cur = []
      }
    }
  }
  if (cur.length) lines.push(cur)
  return lines
}

const headerSections = computed<HeaderSection[]>(() => {
  const groups: { title: string; fields: FormField[] }[] = []
  for (const f of headerFields.value) {
    const title = (f.group || '').trim()
    const last = groups[groups.length - 1]
    if (last && last.title === title) last.fields.push(f)
    else groups.push({ title, fields: [f] })
  }
  return groups.map((g) => ({ title: g.title, lines: packLines(g.fields) }))
})

function setVal(key: string, val: any) {
  emit('update:modelValue', { ...props.modelValue, [key]: val })
}

function isDisabled(f: FormField): boolean {
  return !!f.readonly
}

function dictRef(code: string) {
  return useDict(code)
}

function rowsOf(f: FormField): any[] {
  return Array.isArray(props.modelValue[f.key]) ? props.modelValue[f.key] : []
}

function addRow(f: FormField) {
  const rows = [...rowsOf(f)]
  rows.push({})
  setVal(f.key, rows)
}

function removeRow(f: FormField, idx: number) {
  const rows = [...rowsOf(f)]
  rows.splice(idx, 1)
  setVal(f.key, rows)
}

function setCell(f: FormField, idx: number, colKey: string, val: any) {
  const rows = [...rowsOf(f)]
  rows[idx] = { ...(rows[idx] || {}), [colKey]: val }
  setVal(f.key, rows)
}

function totalText(f: FormField): string {
  const col = f.sumField || ''
  if (!col) return ''
  const source = f.sumFrom ? props.modelValue[f.sumFrom] : rowsOf(f)
  const total = sumSubtable(Array.isArray(source) ? source : [], col)
  const colDef: SubTableColumn | undefined = (f.columns || []).find((c) => c.key === col)
  const prec = colDef?.precision ?? 2
  return `${t('workflow.apply.detailTotal')}：${total.toFixed(prec)}${colDef?.unit || f.unit || ''}`
}
</script>

<template>
  <div class="wf-doc">
    <section class="wf-doc-section">
      <div class="wf-doc-section-title">{{ t('workflow.apply.headerSection') }}</div>
      <div class="wf-doc-grid">
        <div
          v-for="(line, li) in metaLines"
          :key="`meta-${li}`"
          class="wf-doc-line"
          :class="{ 'is-single': line.length === 1 }"
        >
          <div v-for="(m, mi) in line" :key="mi" class="wf-doc-row">
            <div class="wf-doc-label">{{ m.label }}</div>
            <div class="wf-doc-value is-readonly" :class="{ 'is-muted': m.muted }">{{ m.value }}</div>
          </div>
        </div>

        <div class="wf-doc-line is-single">
          <div class="wf-doc-row">
            <div class="wf-doc-label"><span class="wf-doc-req">*</span>{{ t('workflow.apply.titleLabel') }}</div>
            <div class="wf-doc-value">
              <el-input
                :model-value="title"
                maxlength="200"
                show-word-limit
                :placeholder="t('workflow.apply.titlePlaceholder')"
                @update:model-value="(v: string) => emit('update:title', v)"
              />
            </div>
          </div>
        </div>

        <div class="wf-doc-line is-single">
          <div class="wf-doc-row">
            <div class="wf-doc-label">{{ t('workflow.apply.summary') }}</div>
            <div class="wf-doc-value">
              <el-input
                :model-value="summary"
                maxlength="500"
                :placeholder="t('workflow.apply.summaryPlaceholder')"
                @update:model-value="(v: string) => emit('update:summary', v)"
              />
            </div>
          </div>
        </div>

        <template v-for="(sec, si) in headerSections" :key="si">
          <div v-if="sec.title" class="wf-doc-line is-single wf-doc-group-row">
            <div class="wf-doc-group-title">{{ sec.title }}</div>
          </div>
          <div
            v-for="(line, li) in sec.lines"
            :key="li"
            class="wf-doc-line"
            :class="{ 'is-single': line.length === 1 }"
          >
            <div v-for="f in line" :key="f.key" class="wf-doc-row">
              <div class="wf-doc-label">
                <span v-if="f.required" class="wf-doc-req">*</span>{{ f.label }}
              </div>
              <div class="wf-doc-value">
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
                  :rows="2"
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
                <el-input
                  v-else
                  :model-value="modelValue[f.key]"
                  :disabled="isDisabled(f)"
                  @update:model-value="(v: string) => setVal(f.key, v)"
                />
              </div>
            </div>
          </div>
        </template>
      </div>
    </section>

    <section v-for="f in detailFields" :key="f.key" class="wf-doc-section">
      <div class="wf-doc-section-title">
        <span v-if="f.required" class="wf-doc-req">*</span>{{ f.label }}
      </div>
      <div class="wf-doc-detail">
        <el-table :data="rowsOf(f)" size="small" border :empty-text="t('workflow.apply.emptyDetail')">
          <el-table-column type="index" width="52" label="#" />
          <el-table-column v-for="col in f.columns || []" :key="col.key" :label="col.label" :min-width="col.width || 140">
            <template #header>
              <span v-if="col.required" class="wf-doc-req">*</span>{{ col.label }}
            </template>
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
          <el-table-column v-if="!isDisabled(f)" :label="t('workflow.common.actions')" width="72" fixed="right">
            <template #default="{ $index }">
              <el-button link type="danger" size="small" @click="removeRow(f, $index)">{{ t('common.delete') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
        <div class="wf-doc-detail-foot">
          <el-button size="small" :icon="Plus" :disabled="isDisabled(f)" @click="addRow(f)">
            {{ t('workflow.apply.addDetailRow') }}
          </el-button>
          <span v-if="f.sumField" class="wf-doc-total">{{ totalText(f) }}</span>
        </div>
      </div>
    </section>
  </div>
</template>

<style>
.wf-doc {
  display: flex;
  flex-direction: column;
  gap: 18px;
}
.wf-doc-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.wf-doc-section-title {
  font-size: 13px;
  font-weight: 600;
  color: #334155;
  padding-bottom: 6px;
  border-bottom: 1px solid #e2e8f0;
}
.wf-doc-grid {
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  overflow: hidden;
  background: #fff;
}
.wf-doc-line {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.wf-doc-line.is-single {
  grid-template-columns: minmax(0, 1fr);
}
.wf-doc-row {
  display: grid;
  grid-template-columns: 112px minmax(0, 1fr);
  min-width: 0;
  border-bottom: 1px solid #e2e8f0;
}
.wf-doc-line:not(.is-single) .wf-doc-row + .wf-doc-row {
  border-left: 1px solid #e2e8f0;
}
.wf-doc-grid > .wf-doc-line:last-child .wf-doc-row {
  border-bottom: none;
}
.wf-doc-label {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 8px 10px;
  background: #f8fafc;
  border-right: 1px solid #e2e8f0;
  font-size: 13px;
  line-height: 18px;
  color: #475569;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wf-doc-value {
  display: flex;
  align-items: center;
  min-width: 0;
  padding: 5px 8px;
}
.wf-doc-value > * {
  flex: 1 1 auto;
  min-width: 0;
}
.wf-doc-value.is-readonly {
  padding: 8px 12px;
  font-size: 13px;
  color: #1e293b;
}
.wf-doc-value.is-muted {
  color: #94a3b8;
}
.wf-doc-req {
  color: #dc2626;
  margin-right: 2px;
}
.wf-doc-group-row {
  background: #f8fafc;
  border-bottom: 1px solid #e2e8f0;
}
.wf-doc-group-title {
  padding: 6px 12px;
  font-size: 12px;
  font-weight: 600;
  color: #64748b;
}
.wf-doc-detail {
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  overflow: hidden;
  background: #fff;
}
.wf-doc-detail-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 10px;
  border-top: 1px solid #e2e8f0;
  background: #f8fafc;
}
.wf-doc-total {
  font-size: 12px;
  color: #475569;
}
@media (max-width: 760px) {
  .wf-doc-line {
    grid-template-columns: minmax(0, 1fr);
  }
  .wf-doc-line:not(.is-single) .wf-doc-row + .wf-doc-row {
    border-left: none;
  }
}
</style>
