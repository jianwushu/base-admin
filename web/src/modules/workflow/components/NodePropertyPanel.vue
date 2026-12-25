<script setup lang="ts">
import { computed, ref, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowDown, ArrowRight, Connection as ConnectionIcon, Promotion, Share, Switch, User } from '@element-plus/icons-vue'
import type { DeptOption, FormField, GraphNode, RoleOption, UserOption } from '../api'
import {
  APPROVER_TYPE_OPTIONS,
  EMPTY_ACTION_OPTIONS,
  MULTI_MODE_OPTIONS,
  NODE_ACCENT,
  REJECT_STRATEGY_OPTIONS,
  TIMEOUT_ACTION_OPTIONS,
} from '../utils/graph'

const props = withDefaults(defineProps<{
  node: GraphNode
  formSchema?: FormField[]
  users?: UserOption[]
  roles?: RoleOption[]
  depts?: DeptOption[]
  readonly?: boolean
}>(), {
  formSchema: () => [],
  users: () => [],
  roles: () => [],
  depts: () => [],
  readonly: false,
})

const emit = defineEmits<{
  (e: 'update:node', v: GraphNode): void
  (e: 'delete'): void
}>()

const { t } = useI18n()

const isApprove = computed(() => props.node.type === 'approve')
const isCC = computed(() => props.node.type === 'cc')
const isStartOrEnd = computed(() => props.node.type === 'start' || props.node.type === 'end')
const isDeletable = computed(() => !isStartOrEnd.value)

const accent = computed(() => NODE_ACCENT[props.node.type] || '#64748b')

const nodeIcon = computed<Component>(() => {
  switch (props.node.type) {
    case 'approve':
      return User
    case 'cc':
      return Promotion
    case 'exclusive_gw':
      return Switch
    case 'parallel_fork':
      return Share
    case 'parallel_join':
      return ConnectionIcon
    default:
      return Switch
  }
})

const open = ref({ approver: true, multi: true, extra: false, perms: true })
function toggle(k: keyof typeof open.value) {
  open.value[k] = !open.value[k]
}

const approverType = computed({
  get: () => props.node.approverType || 'user',
  set: (v: string) => patch({ approverType: v as GraphNode['approverType'], approverIds: [] }),
})

const targetLabel = computed(() => {
  switch (approverType.value) {
    case 'user':
    case 'initiator_self':
      return t('workflow.design.targetUser')
    case 'role':
      return t('workflow.design.targetRole')
    case 'dept_leader':
    case 'multi_dept_leader':
      return t('workflow.design.targetDept')
    default:
      return t('workflow.design.approverIds')
  }
})

function patch(p: Partial<GraphNode>) {
  emit('update:node', { ...props.node, ...p })
}

function setApproverIds(v: string[]) {
  patch({ approverIds: v })
}

function permValue(key: string): 'read' | 'edit' | 'hide' {
  const v = props.node.fieldPerms?.[key]
  if (v === 'edit') return 'edit'
  if (v === 'hide') return 'hide'
  return 'read'
}

function setFieldPerm(key: string, val: string) {
  const next = { ...(props.node.fieldPerms || {}) }
  if (!val || val === 'read') {
    delete next[key]
  } else {
    next[key] = val
  }
  patch({ fieldPerms: next })
}

function setAllPerms(mode: 'read' | 'edit') {
  if (mode === 'read') {
    patch({ fieldPerms: {} })
    return
  }
  const next: Record<string, string> = {}
  for (const f of props.formSchema || []) next[f.key] = 'edit'
  patch({ fieldPerms: next })
}
</script>

<template>
  <div class="wf-prop">
    <div class="wf-prop-head">
      <span class="wf-prop-icon" :style="{ background: accent + '1a', color: accent }">
        <el-icon><component :is="nodeIcon" /></el-icon>
      </span>
      <div class="wf-prop-head-text">
        <div class="wf-prop-type">{{ t(`workflow.nodeType.${node.type}`) }}</div>
        <div class="wf-prop-name">{{ node.name || node.id }}</div>
      </div>
    </div>

    <div v-if="!isStartOrEnd" class="wf-sec">
      <button type="button" class="wf-sec-head" @click="toggle('approver')">
        <el-icon class="wf-sec-arrow"><ArrowDown v-if="open.approver" /><ArrowRight v-else /></el-icon>
        <span>{{ isApprove || isCC ? t('workflow.design.secApprover') : t('workflow.design.secBasic') }}</span>
      </button>
      <div v-show="open.approver" class="wf-sec-body">
        <el-form-item :label="t('workflow.design.nodeName')">
          <el-input :model-value="node.name" :disabled="readonly" @update:model-value="(v: string) => patch({ name: v })" />
        </el-form-item>

        <template v-if="isApprove || isCC">
          <el-form-item :label="t('workflow.design.approverType')">
            <el-select :model-value="approverType" :disabled="readonly" class="w-full" @update:model-value="(v: any) => (approverType = v)">
              <el-option v-for="at in APPROVER_TYPE_OPTIONS" :key="at" :label="t(`workflow.approverType.${at}`)" :value="at" />
            </el-select>
          </el-form-item>

          <el-form-item v-if="approverType === 'user' || approverType === 'initiator_self'" :label="targetLabel">
            <el-select
              :model-value="node.approverIds || []"
              multiple
              filterable
              :disabled="readonly"
              class="w-full"
              @update:model-value="setApproverIds"
            >
              <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
            </el-select>
          </el-form-item>

          <el-form-item v-else-if="approverType === 'role'" :label="targetLabel">
            <el-select
              :model-value="node.approverIds || []"
              multiple
              filterable
              :disabled="readonly"
              class="w-full"
              @update:model-value="setApproverIds"
            >
              <el-option v-for="r in roles" :key="r.id" :label="r.name" :value="r.id" />
            </el-select>
          </el-form-item>

          <template v-else-if="approverType === 'dept_leader' || approverType === 'multi_dept_leader'">
            <el-form-item :label="targetLabel">
              <el-select
                :model-value="node.approverIds || []"
                multiple
                filterable
                clearable
                :disabled="readonly"
                class="w-full"
                :placeholder="t('workflow.design.deptOptional')"
                @update:model-value="setApproverIds"
              >
                <el-option v-for="d in depts" :key="d.id" :label="d.name" :value="d.id" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('workflow.design.leaderLevel')">
              <el-input-number
                :model-value="node.leaderLevel ?? 1"
                :min="1"
                :max="10"
                :disabled="readonly"
                @update:model-value="(v: any) => patch({ leaderLevel: Number(v) || 1 })"
              />
            </el-form-item>
          </template>

          <el-form-item v-else-if="approverType === 'form_field'" :label="t('workflow.design.approverField')">
            <el-select
              :model-value="node.approverField || ''"
              filterable
              allow-create
              default-first-option
              :disabled="readonly"
              class="w-full"
              @update:model-value="(v: any) => patch({ approverField: v })"
            >
              <el-option v-for="f in formSchema" :key="f.key" :label="`${f.label} (${f.key})`" :value="f.key" />
            </el-select>
          </el-form-item>

          <el-form-item v-else-if="approverType === 'custom_resolver'" :label="t('workflow.design.resolverKey')">
            <el-input :model-value="node.resolverKey || ''" :disabled="readonly" @update:model-value="(v: string) => patch({ resolverKey: v })" />
          </el-form-item>
        </template>
      </div>
    </div>

    <div v-if="isApprove" class="wf-sec">
      <button type="button" class="wf-sec-head" @click="toggle('multi')">
        <el-icon class="wf-sec-arrow"><ArrowDown v-if="open.multi" /><ArrowRight v-else /></el-icon>
        <span>{{ t('workflow.design.secMulti') }}</span>
        <span class="wf-sec-hint">{{ t(`workflow.mode.${node.multiMode || 'any'}`) }}</span>
      </button>
      <div v-show="open.multi" class="wf-sec-body">
        <el-form-item :label="t('workflow.design.multiMode')">
          <el-select :model-value="node.multiMode || 'any'" :disabled="readonly" class="w-full" @update:model-value="(v: any) => patch({ multiMode: v })">
            <el-option v-for="m in MULTI_MODE_OPTIONS" :key="m" :label="t(`workflow.mode.${m}`)" :value="m" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="(node.multiMode || 'any') === 'percent'" :label="t('workflow.design.passThreshold')">
          <el-input-number
            :model-value="node.passThreshold ?? 100"
            :min="1"
            :max="100"
            :disabled="readonly"
            @update:model-value="(v: any) => patch({ passThreshold: Number(v) || 100 })"
          />
        </el-form-item>
        <el-form-item :label="t('workflow.design.emptyAction')">
          <el-select :model-value="node.emptyAction || 'auto_pass'" :disabled="readonly" class="w-full" @update:model-value="(v: any) => patch({ emptyAction: v })">
            <el-option v-for="a in EMPTY_ACTION_OPTIONS" :key="a" :label="t(`workflow.emptyAction.${a}`)" :value="a" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('workflow.design.rejectStrategy')">
          <el-select :model-value="node.rejectStrategy || 'to_start'" :disabled="readonly" class="w-full" @update:model-value="(v: any) => patch({ rejectStrategy: v })">
            <el-option v-for="s in REJECT_STRATEGY_OPTIONS" :key="s" :label="t(`workflow.rejectStrategy.${s}`)" :value="s" />
          </el-select>
        </el-form-item>
      </div>
    </div>

    <div v-if="isApprove" class="wf-sec">
      <button type="button" class="wf-sec-head" @click="toggle('extra')">
        <el-icon class="wf-sec-arrow"><ArrowDown v-if="open.extra" /><ArrowRight v-else /></el-icon>
        <span>{{ t('workflow.design.secExtra') }}</span>
        <span v-if="(node.timeoutHours ?? 0) > 0" class="wf-sec-hint">{{ t('workflow.design.timeoutHoursShort', { hours: node.timeoutHours }) }}</span>
      </button>
      <div v-show="open.extra" class="wf-sec-body">
        <el-form-item :label="t('workflow.design.timeoutHours')">
          <el-input-number
            :model-value="node.timeoutHours ?? 0"
            :min="0"
            :max="720"
            :disabled="readonly"
            @update:model-value="(v: any) => patch({ timeoutHours: Number(v) || 0 })"
          />
        </el-form-item>
        <el-form-item v-if="(node.timeoutHours ?? 0) > 0" :label="t('workflow.design.timeoutAction')">
          <el-select :model-value="node.timeoutAction || 'remind'" :disabled="readonly" class="w-full" @update:model-value="(v: any) => patch({ timeoutAction: v })">
            <el-option v-for="a in TIMEOUT_ACTION_OPTIONS" :key="a" :label="t(`workflow.timeoutAction.${a}`)" :value="a" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-checkbox :model-value="!!node.dedupeInitiator" :disabled="readonly" @update:model-value="(v: any) => patch({ dedupeInitiator: !!v })">
            {{ t('workflow.design.dedupeInitiator') }}
          </el-checkbox>
        </el-form-item>
        <el-form-item>
          <el-checkbox :model-value="!!node.dedupeAdjacent" :disabled="readonly" @update:model-value="(v: any) => patch({ dedupeAdjacent: !!v })">
            {{ t('workflow.design.dedupeAdjacent') }}
          </el-checkbox>
        </el-form-item>
      </div>
    </div>

    <div v-if="isApprove" class="wf-sec">
      <button type="button" class="wf-sec-head" @click="toggle('perms')">
        <el-icon class="wf-sec-arrow"><ArrowDown v-if="open.perms" /><ArrowRight v-else /></el-icon>
        <span>{{ t('workflow.design.secPerms') }}</span>
        <span class="wf-sec-hint">{{ t('workflow.design.permDefaultRead') }}</span>
      </button>
      <div v-show="open.perms" class="wf-sec-body">
        <div v-if="formSchema.length === 0" class="wf-perm-empty">{{ t('workflow.design.noFormFields') }}</div>
        <template v-else>
          <div v-if="!readonly" class="wf-perm-batch">
            <el-button size="small" plain @click="setAllPerms('read')">{{ t('workflow.design.permAllRead') }}</el-button>
            <el-button size="small" plain @click="setAllPerms('edit')">{{ t('workflow.design.permAllEdit') }}</el-button>
          </div>
          <div v-for="f in formSchema" :key="f.key" class="wf-perm-row">
            <span class="wf-perm-label" :title="f.label || f.key">{{ f.label || f.key }}</span>
            <el-radio-group
              :model-value="permValue(f.key)"
              size="small"
              :disabled="readonly"
              @update:model-value="(v: any) => setFieldPerm(f.key, String(v))"
            >
              <el-radio-button value="read">{{ t('workflow.preview.permRead') }}</el-radio-button>
              <el-radio-button value="edit">{{ t('workflow.preview.permEdit') }}</el-radio-button>
              <el-radio-button value="hide">{{ t('workflow.preview.permHide') }}</el-radio-button>
            </el-radio-group>
          </div>
        </template>
      </div>
    </div>

    <div v-if="!readonly && isDeletable" class="wf-prop-foot">
      <el-button type="danger" plain size="small" @click="emit('delete')">{{ t('workflow.design.deleteNode') }}</el-button>
    </div>
  </div>
</template>

<style scoped>
.wf-prop {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.wf-prop :deep(.el-form-item) {
  margin-bottom: 10px;
}
.wf-prop-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding-bottom: 10px;
  border-bottom: 1px solid #eef2f7;
}
.wf-prop-icon {
  width: 30px;
  height: 30px;
  border-radius: 7px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 15px;
  flex-shrink: 0;
}
.wf-prop-head-text {
  min-width: 0;
}
.wf-prop-type {
  font-size: 11px;
  color: #94a3b8;
  line-height: 1.3;
}
.wf-prop-name {
  font-size: 13px;
  font-weight: 600;
  color: #1e293b;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wf-sec {
  border: 1px solid #eef2f7;
  border-radius: 7px;
  overflow: hidden;
}
.wf-sec-head {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 5px;
  padding: 7px 8px;
  background: #f8fafc;
  border: none;
  cursor: pointer;
  font-size: 12px;
  font-weight: 600;
  color: #475569;
  text-align: left;
}
.wf-sec-arrow {
  font-size: 12px;
  color: #94a3b8;
}
.wf-sec-hint {
  margin-left: auto;
  font-size: 11px;
  font-weight: 400;
  color: #94a3b8;
}
.wf-sec-body {
  padding: 10px 8px 2px;
  border-top: 1px solid #eef2f7;
}
.wf-perm-empty {
  font-size: 12px;
  color: #94a3b8;
  padding-bottom: 8px;
}
.wf-perm-batch {
  display: flex;
  gap: 6px;
  margin-bottom: 8px;
}
.wf-perm-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 4px 0;
  border-bottom: 1px dashed #f1f5f9;
}
.wf-perm-row:last-child {
  border-bottom: none;
}
.wf-perm-label {
  font-size: 12px;
  color: #475569;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wf-prop-foot {
  padding-top: 4px;
}
</style>
