import type { FormField } from '../api'

type Translate = (key: string, named?: Record<string, any>) => string

function toNumber(v: any): number | null {
  if (v === null || v === undefined || v === '') return null
  const n = Number(v)
  return Number.isNaN(n) ? null : n
}

export function evalVisible(field: FormField, data: Record<string, any>): boolean {
  const cond = field.visibleWhen
  if (!cond || !cond.field) return true
  const actual = data[cond.field]
  if (actual === undefined || actual === null || actual === '') return false
  switch (cond.operator) {
    case '==':
      return String(actual) === String(cond.value)
    case '!=':
      return String(actual) !== String(cond.value)
    case 'in':
      return String(cond.value)
        .split(',')
        .map((s) => s.trim())
        .includes(String(actual))
    case '>':
    case '>=':
    case '<':
    case '<=': {
      const a = toNumber(actual)
      const b = toNumber(cond.value)
      if (a === null || b === null) return false
      if (cond.operator === '>') return a > b
      if (cond.operator === '>=') return a >= b
      if (cond.operator === '<') return a < b
      return a <= b
    }
    default:
      return true
  }
}

export function initFormData(fields: FormField[]): Record<string, any> {
  const out: Record<string, any> = {}
  for (const f of fields) {
    if (f.defaultValue !== undefined && f.defaultValue !== null && f.defaultValue !== '') {
      out[f.key] = f.defaultValue
    } else if (f.type === 'subtable') {
      out[f.key] = []
    } else if (f.type === 'checkbox' || f.type === 'daterange') {
      out[f.key] = []
    }
  }
  return out
}

function isEmpty(v: any): boolean {
  if (v === undefined || v === null) return true
  if (typeof v === 'string') return v.trim() === ''
  if (Array.isArray(v)) return v.length === 0
  return false
}

export function validateFormData(fields: FormField[], data: Record<string, any>, t: Translate): string | null {
  for (const f of fields) {
    if (!evalVisible(f, data)) continue
    const val = data[f.key]
    if (f.required && isEmpty(val)) {
      return t('workflow.apply.required', { label: f.label })
    }
    if (isEmpty(val)) continue
    if ((f.type === 'number' || f.type === 'money') && toNumber(val) === null) {
      return `${f.label}: ${t('workflow.form.type')} ${t('workflow.fieldType.number')}`
    }
    if (f.type === 'subtable' && Array.isArray(val)) {
      for (let i = 0; i < val.length; i++) {
        const row = val[i] || {}
        for (const col of f.columns || []) {
          if (col.required && isEmpty(row[col.key])) {
            return `${f.label} #${i + 1} - ${col.label} ${t('workflow.form.required')}`
          }
        }
      }
    }
  }
  return null
}

export interface SchemaError {
  index: number
  key: string
  label: string
  code: 'label' | 'empty' | 'pattern' | 'dup' | 'column'
}

const KEY_PATTERN = /^[A-Za-z_][A-Za-z0-9_]*$/

/** 校验表单字段定义：标签非空、字段键合法且唯一、子表列键唯一 */
export function validateFormSchema(fields: FormField[]): SchemaError | null {
  const seen = new Set<string>()
  for (let i = 0; i < fields.length; i++) {
    const f = fields[i]
    const label = (f.label || '').trim()
    const key = (f.key || '').trim()
    if (!label) return { index: i, key, label, code: 'label' }
    if (!key) return { index: i, key, label, code: 'empty' }
    if (!KEY_PATTERN.test(key)) return { index: i, key, label, code: 'pattern' }
    if (seen.has(key)) return { index: i, key, label, code: 'dup' }
    seen.add(key)
    if (f.type === 'subtable') {
      const cols = new Set<string>()
      for (const col of f.columns || []) {
        const ck = (col.key || '').trim()
        if (!ck || cols.has(ck)) return { index: i, key, label, code: 'column' }
        cols.add(ck)
      }
    }
  }
  return null
}

/** 单字段键错误（供设计器实时提示） */
export function fieldKeyError(field: FormField, fields: FormField[]): 'empty' | 'pattern' | 'dup' | '' {
  const key = (field.key || '').trim()
  if (!key) return 'empty'
  if (!KEY_PATTERN.test(key)) return 'pattern'
  if (fields.filter((f) => (f.key || '').trim() === key).length > 1) return 'dup'
  return ''
}

export function sumSubtable(rows: any[], colKey: string): number {
  if (!Array.isArray(rows)) return 0
  return rows.reduce((acc, row) => {
    const n = toNumber(row?.[colKey])
    return acc + (n ?? 0)
  }, 0)
}

/** 申请页表头只读信息项（申请人、部门、日期、单号等） */
export interface DocMetaItem {
  label: string
  value: string
  muted?: boolean
}

/** 按单据布局拆分字段：非子表进表头，子表进明细区 */
export function splitDocFields(fields: FormField[]): { header: FormField[]; details: FormField[] } {
  const header: FormField[] = []
  const details: FormField[] = []
  for (const f of fields) {
    if (f.type === 'subtable') details.push(f)
    else header.push(f)
  }
  return { header, details }
}

/** 合并审批时可编辑字段（仅 edit 权限字段放行） */
export function pickEditableFields(fields: FormField[], data: Record<string, any>, perms: Record<string, string>): Record<string, any> {
  const out: Record<string, any> = {}
  for (const f of fields) {
    if (perms[f.key] === 'edit' && data[f.key] !== undefined) {
      out[f.key] = data[f.key]
    }
  }
  return out
}
