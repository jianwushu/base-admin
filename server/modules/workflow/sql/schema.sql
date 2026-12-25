-- workflow 模块建表脚本（PostgreSQL 16+，Token 执行流 + 版本化流程定义）
-- 由人工执行，禁止程序自动迁移。单体系统不含任何 tenant_id 字段（租户系统另执行 tenant.sql）。

-- 1. 流程定义主表
CREATE TABLE IF NOT EXISTS wf_definition (
    id                uuid         PRIMARY KEY,
    code              varchar(64)  NOT NULL,
    name              varchar(128) NOT NULL,
    biz_type          varchar(64)  NOT NULL DEFAULT '',
    category          varchar(64)  NOT NULL DEFAULT 'general',
    description       varchar(500) NOT NULL DEFAULT '',
    icon              varchar(64)  NOT NULL DEFAULT '',
    sort              int          NOT NULL DEFAULT 0,
    status            smallint     NOT NULL DEFAULT 0,
    start_scope       varchar(16)  NOT NULL DEFAULT 'custom',
    settings          jsonb        NOT NULL DEFAULT '{}'::jsonb,
    active_version_id uuid,
    active_version    int          NOT NULL DEFAULT 0,
    version           int          NOT NULL DEFAULT 1,
    created_by        uuid,
    created_at        timestamptz  NOT NULL DEFAULT now(),
    updated_by        uuid,
    updated_at        timestamptz  NOT NULL DEFAULT now(),
    deleted_at        timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_wf_definition_code ON wf_definition (code) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uk_wf_definition_biz_active ON wf_definition (biz_type) WHERE deleted_at IS NULL AND status = 1 AND biz_type <> '';
CREATE INDEX IF NOT EXISTS idx_wf_definition_category ON wf_definition (category) WHERE deleted_at IS NULL;

COMMENT ON COLUMN wf_definition.id                IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_definition.code              IS '流程编码（租户内唯一）';
COMMENT ON COLUMN wf_definition.name              IS '流程名称';
COMMENT ON COLUMN wf_definition.biz_type          IS '绑定的业务对象标识（为空表示通用手工发起流程）';
COMMENT ON COLUMN wf_definition.category          IS '流程分类';
COMMENT ON COLUMN wf_definition.description       IS '流程说明';
COMMENT ON COLUMN wf_definition.icon              IS '图标';
COMMENT ON COLUMN wf_definition.sort              IS '排序值（升序）';
COMMENT ON COLUMN wf_definition.status            IS '启停状态：1启用 0停用';
COMMENT ON COLUMN wf_definition.start_scope       IS '发起范围：all全部用户 custom指定范围';
COMMENT ON COLUMN wf_definition.settings          IS '高级配置 JSON，如 {"allowWithdrawAfterFirstApprove":false}';
COMMENT ON COLUMN wf_definition.active_version_id IS '当前生效的已发布版本ID';
COMMENT ON COLUMN wf_definition.active_version    IS '当前生效版本号（0表示未发布）';
COMMENT ON COLUMN wf_definition.version           IS '定义乐观锁版本号';
COMMENT ON COLUMN wf_definition.created_by        IS '创建人用户ID';
COMMENT ON COLUMN wf_definition.created_at        IS '创建时间';
COMMENT ON COLUMN wf_definition.updated_by        IS '更新人用户ID';
COMMENT ON COLUMN wf_definition.updated_at        IS '更新时间';
COMMENT ON COLUMN wf_definition.deleted_at        IS '软删除时间，为空表示未删除';

-- 2. 流程定义版本表（画布与表单单一数据源，已发布版本不可修改）
CREATE TABLE IF NOT EXISTS wf_definition_version (
    id           uuid         PRIMARY KEY,
    def_id       uuid         NOT NULL,
    version      int          NOT NULL,
    status       varchar(16)  NOT NULL DEFAULT 'draft',
    graph        jsonb        NOT NULL DEFAULT '{}'::jsonb,
    form_schema  jsonb        NOT NULL DEFAULT '[]'::jsonb,
    publish_note varchar(256) NOT NULL DEFAULT '',
    published_at timestamptz,
    created_by   uuid,
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_by   uuid,
    updated_at   timestamptz  NOT NULL DEFAULT now(),
    deleted_at   timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS uk_wf_definition_version ON wf_definition_version (def_id, version) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_definition_version_def ON wf_definition_version (def_id) WHERE deleted_at IS NULL;

COMMENT ON COLUMN wf_definition_version.id           IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_definition_version.def_id       IS '所属流程定义ID';
COMMENT ON COLUMN wf_definition_version.version      IS '版本号（同定义内递增）';
COMMENT ON COLUMN wf_definition_version.status       IS '版本状态：draft草稿 published已发布 archived已归档';
COMMENT ON COLUMN wf_definition_version.graph        IS '流程图 JSON：{"nodes":[],"edges":[]}';
COMMENT ON COLUMN wf_definition_version.form_schema  IS '表单字段配置 JSON 数组';
COMMENT ON COLUMN wf_definition_version.publish_note IS '发布说明';
COMMENT ON COLUMN wf_definition_version.published_at IS '发布时间，未发布为空';
COMMENT ON COLUMN wf_definition_version.created_by   IS '创建人用户ID';
COMMENT ON COLUMN wf_definition_version.created_at   IS '创建时间';
COMMENT ON COLUMN wf_definition_version.updated_by   IS '更新人用户ID';
COMMENT ON COLUMN wf_definition_version.updated_at   IS '更新时间';
COMMENT ON COLUMN wf_definition_version.deleted_at   IS '软删除时间，为空表示未删除';

-- 3. 流程定义权限范围表
CREATE TABLE IF NOT EXISTS wf_definition_scope (
    id          uuid        PRIMARY KEY,
    def_id      uuid        NOT NULL,
    scope_type  varchar(16) NOT NULL DEFAULT 'start',
    target_type varchar(16) NOT NULL,
    target_id   uuid        NOT NULL,
    include_sub boolean     NOT NULL DEFAULT true,
    created_by  uuid,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_by  uuid,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    deleted_at  timestamptz
);
CREATE INDEX IF NOT EXISTS idx_wf_definition_scope_def ON wf_definition_scope (def_id, scope_type) WHERE deleted_at IS NULL;

COMMENT ON COLUMN wf_definition_scope.id          IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_definition_scope.def_id      IS '所属流程定义ID';
COMMENT ON COLUMN wf_definition_scope.scope_type  IS '范围类型：start发起权限 query查询共享权限';
COMMENT ON COLUMN wf_definition_scope.target_type IS '目标类型：user用户 role角色 dept部门';
COMMENT ON COLUMN wf_definition_scope.target_id   IS '目标对象ID（用户/角色/部门ID）';
COMMENT ON COLUMN wf_definition_scope.include_sub IS '部门目标是否包含子部门：true包含 false不包含';
COMMENT ON COLUMN wf_definition_scope.created_by  IS '创建人用户ID';
COMMENT ON COLUMN wf_definition_scope.created_at  IS '创建时间';
COMMENT ON COLUMN wf_definition_scope.updated_by  IS '更新人用户ID';
COMMENT ON COLUMN wf_definition_scope.updated_at  IS '更新时间';
COMMENT ON COLUMN wf_definition_scope.deleted_at  IS '软删除时间，为空表示未删除';

-- 4. 流程实例表（含草稿）
CREATE TABLE IF NOT EXISTS wf_instance (
    id                  uuid         PRIMARY KEY,
    inst_no             varchar(64)  NOT NULL,
    def_id              uuid         NOT NULL,
    def_key             varchar(64)  NOT NULL,
    def_name            varchar(128) NOT NULL DEFAULT '',
    version_id          uuid         NOT NULL,
    version             int          NOT NULL DEFAULT 1,
    biz_type            varchar(64)  NOT NULL DEFAULT '',
    biz_id              uuid,
    title               varchar(200) NOT NULL DEFAULT '',
    summary             varchar(500) NOT NULL DEFAULT '',
    form_data           jsonb        NOT NULL DEFAULT '{}'::jsonb,
    self_assignees      jsonb        NOT NULL DEFAULT '{}'::jsonb,
    initiator_id        uuid         NOT NULL,
    initiator_name      varchar(64)  NOT NULL DEFAULT '',
    initiator_dept_id   uuid,
    initiator_dept_name varchar(64)  NOT NULL DEFAULT '',
    status              varchar(16)  NOT NULL DEFAULT 'running',
    current_node_names  varchar(512) NOT NULL DEFAULT '',
    initiator_deleted   boolean      NOT NULL DEFAULT false,
    started_at          timestamptz,
    finished_at         timestamptz,
    duration_sec        bigint       NOT NULL DEFAULT 0,
    lock_version        int          NOT NULL DEFAULT 1,
    created_by          uuid,
    created_at          timestamptz  NOT NULL DEFAULT now(),
    updated_by          uuid,
    updated_at          timestamptz  NOT NULL DEFAULT now(),
    deleted_at          timestamptz
);
CREATE INDEX IF NOT EXISTS idx_wf_instance_initiator ON wf_instance (initiator_id, status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_instance_biz       ON wf_instance (biz_type, biz_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_instance_status    ON wf_instance (status, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_instance_def       ON wf_instance (def_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_wf_instance_def_key   ON wf_instance (def_key) WHERE deleted_at IS NULL;

COMMENT ON COLUMN wf_instance.id                  IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_instance.inst_no             IS '流程单号（重提复用）';
COMMENT ON COLUMN wf_instance.def_id              IS '流程定义ID';
COMMENT ON COLUMN wf_instance.def_key             IS '流程定义编码快照';
COMMENT ON COLUMN wf_instance.def_name            IS '流程定义名称快照';
COMMENT ON COLUMN wf_instance.version_id          IS '发起时锁定的流程版本ID';
COMMENT ON COLUMN wf_instance.version             IS '发起时锁定的版本号';
COMMENT ON COLUMN wf_instance.biz_type            IS '业务对象标识（通用流程为空）';
COMMENT ON COLUMN wf_instance.biz_id              IS '业务单据ID';
COMMENT ON COLUMN wf_instance.title               IS '申请标题';
COMMENT ON COLUMN wf_instance.summary             IS '申请摘要';
COMMENT ON COLUMN wf_instance.form_data           IS '表单数据 JSON 对象';
COMMENT ON COLUMN wf_instance.self_assignees      IS '运行期自选审批人 JSON：{"nodeKey":["userId"]}';
COMMENT ON COLUMN wf_instance.initiator_id        IS '发起人用户ID';
COMMENT ON COLUMN wf_instance.initiator_name      IS '发起人姓名快照';
COMMENT ON COLUMN wf_instance.initiator_dept_id   IS '发起人部门ID快照';
COMMENT ON COLUMN wf_instance.initiator_dept_name IS '发起人部门名称快照';
COMMENT ON COLUMN wf_instance.status              IS '实例状态：draft草稿 running审批中 approved已通过 rejected已驳回 withdrawn已撤回 terminated已终止';
COMMENT ON COLUMN wf_instance.current_node_names  IS '当前待处理节点名称（多分支以顿号分隔）';
COMMENT ON COLUMN wf_instance.initiator_deleted   IS '发起人是否已隐藏：true已隐藏 false未隐藏';
COMMENT ON COLUMN wf_instance.started_at          IS '发起时间（草稿为空）';
COMMENT ON COLUMN wf_instance.finished_at         IS '结束时间，未结束为空';
COMMENT ON COLUMN wf_instance.duration_sec        IS '审批耗时（秒）';
COMMENT ON COLUMN wf_instance.lock_version        IS '实例乐观锁版本号';
COMMENT ON COLUMN wf_instance.created_by          IS '创建人用户ID';
COMMENT ON COLUMN wf_instance.created_at          IS '创建时间';
COMMENT ON COLUMN wf_instance.updated_by          IS '更新人用户ID';
COMMENT ON COLUMN wf_instance.updated_at          IS '更新时间';
COMMENT ON COLUMN wf_instance.deleted_at          IS '软删除时间，为空表示未删除';

-- 5. 并行分支执行流表（Token 模型）
CREATE TABLE IF NOT EXISTS wf_execution (
    id               uuid        PRIMARY KEY,
    instance_id      uuid        NOT NULL,
    parent_exec_id   uuid,
    fork_node_key    varchar(64) NOT NULL DEFAULT '',
    current_node_key varchar(64) NOT NULL,
    status           varchar(16) NOT NULL DEFAULT 'active',
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_wf_execution_instance ON wf_execution (instance_id, status);
CREATE INDEX IF NOT EXISTS idx_wf_execution_parent   ON wf_execution (parent_exec_id);

COMMENT ON COLUMN wf_execution.id               IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_execution.instance_id      IS '所属流程实例ID';
COMMENT ON COLUMN wf_execution.parent_exec_id   IS '父执行流ID（并行分叉子执行流为空表示根执行流）';
COMMENT ON COLUMN wf_execution.fork_node_key    IS '来源并行分叉节点键';
COMMENT ON COLUMN wf_execution.current_node_key IS '当前所在节点键';
COMMENT ON COLUMN wf_execution.status           IS '执行流状态：active活跃 waiting_join等待汇聚 completed已完成 cancelled已取消';
COMMENT ON COLUMN wf_execution.created_at       IS '创建时间';
COMMENT ON COLUMN wf_execution.updated_at       IS '更新时间';

-- 6. 审批任务表（待办 / 已办 / 加签子任务）
CREATE TABLE IF NOT EXISTS wf_task (
    id                     uuid          PRIMARY KEY,
    instance_id            uuid          NOT NULL,
    execution_id           uuid          NOT NULL,
    node_key               varchar(64)   NOT NULL,
    node_name              varchar(128)  NOT NULL,
    task_type              varchar(16)   NOT NULL DEFAULT 'approve',
    approve_mode           varchar(16)   NOT NULL DEFAULT 'any',
    approve_percent        int           NOT NULL DEFAULT 0,
    seq_order              int           NOT NULL DEFAULT 0,
    parent_task_id         uuid,
    add_sign_type          varchar(16)   NOT NULL DEFAULT '',
    assignee_id            uuid          NOT NULL,
    assignee_name          varchar(64)   NOT NULL DEFAULT '',
    original_assignee_id   uuid,
    original_assignee_name varchar(64)   NOT NULL DEFAULT '',
    status                 varchar(16)   NOT NULL DEFAULT 'pending',
    comment                varchar(1000) NOT NULL DEFAULT '',
    due_at                 timestamptz,
    remind_count           int           NOT NULL DEFAULT 0,
    handled_at             timestamptz,
    created_at             timestamptz   NOT NULL DEFAULT now(),
    updated_at             timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_wf_task_assignee  ON wf_task (assignee_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_wf_task_instance  ON wf_task (instance_id, node_key);
CREATE INDEX IF NOT EXISTS idx_wf_task_execution ON wf_task (execution_id, node_key);
CREATE INDEX IF NOT EXISTS idx_wf_task_due       ON wf_task (due_at) WHERE status = 'pending' AND due_at IS NOT NULL;

COMMENT ON COLUMN wf_task.id                     IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_task.instance_id            IS '所属流程实例ID';
COMMENT ON COLUMN wf_task.execution_id           IS '所属执行流ID';
COMMENT ON COLUMN wf_task.node_key               IS '节点键';
COMMENT ON COLUMN wf_task.node_name              IS '节点名称快照';
COMMENT ON COLUMN wf_task.task_type              IS '任务类型：approve审批 add_sign加签子任务';
COMMENT ON COLUMN wf_task.approve_mode           IS '审批模式：any或签 all会签 percent比例会签 sequential依次审批';
COMMENT ON COLUMN wf_task.approve_percent        IS '比例会签通过百分比（1~100）';
COMMENT ON COLUMN wf_task.seq_order              IS '依次审批顺序号';
COMMENT ON COLUMN wf_task.parent_task_id         IS '加签对应的父任务ID';
COMMENT ON COLUMN wf_task.add_sign_type          IS '加签类型：空普通任务 before前加签 after后加签';
COMMENT ON COLUMN wf_task.assignee_id            IS '当前处理人用户ID（含代理后的实际处理人）';
COMMENT ON COLUMN wf_task.assignee_name          IS '当前处理人姓名快照';
COMMENT ON COLUMN wf_task.original_assignee_id   IS '原审批人用户ID（转办或代理委托前）';
COMMENT ON COLUMN wf_task.original_assignee_name IS '原审批人姓名快照';
COMMENT ON COLUMN wf_task.status                 IS '任务状态：pending待处理 approved已同意 rejected已驳回 cancelled已取消 transferred已转办 waiting等待激活';
COMMENT ON COLUMN wf_task.comment                IS '处理意见';
COMMENT ON COLUMN wf_task.due_at                 IS '超时时间，为空表示不限时';
COMMENT ON COLUMN wf_task.remind_count           IS '催办次数';
COMMENT ON COLUMN wf_task.handled_at             IS '处理时间';
COMMENT ON COLUMN wf_task.created_at             IS '创建时间';
COMMENT ON COLUMN wf_task.updated_at             IS '更新时间';

-- 7. 审批流转记录表（只追加审计轨迹）
CREATE TABLE IF NOT EXISTS wf_history (
    id            uuid          PRIMARY KEY,
    instance_id   uuid          NOT NULL,
    task_id       uuid,
    node_key      varchar(64)   NOT NULL DEFAULT '',
    node_name     varchar(128)  NOT NULL DEFAULT '',
    action        varchar(32)   NOT NULL,
    operator_id   uuid,
    operator_name varchar(64)   NOT NULL DEFAULT '',
    comment       varchar(1000) NOT NULL DEFAULT '',
    target_info   varchar(256)  NOT NULL DEFAULT '',
    attachments   jsonb         NOT NULL DEFAULT '{}'::jsonb,
    duration_sec  bigint        NOT NULL DEFAULT 0,
    created_at    timestamptz   NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_wf_history_instance ON wf_history (instance_id, created_at ASC);

COMMENT ON COLUMN wf_history.id            IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_history.instance_id   IS '所属流程实例ID';
COMMENT ON COLUMN wf_history.task_id       IS '关联任务ID';
COMMENT ON COLUMN wf_history.node_key      IS '节点键';
COMMENT ON COLUMN wf_history.node_name     IS '节点名称';
COMMENT ON COLUMN wf_history.action        IS '动作：submit提交 resubmit重提 approve同意 reject驳回 withdraw撤回 terminate终止 transfer转办 add_sign加签 cc抄送 auto_pass自动通过 delegate代理 remind催办';
COMMENT ON COLUMN wf_history.operator_id   IS '操作人用户ID（系统动作为空）';
COMMENT ON COLUMN wf_history.operator_name IS '操作人姓名';
COMMENT ON COLUMN wf_history.comment       IS '处理意见';
COMMENT ON COLUMN wf_history.target_info   IS '目标信息（退回节点/转办对象/加签人/抄送人等）';
COMMENT ON COLUMN wf_history.attachments   IS '附件信息 JSON 对象';
COMMENT ON COLUMN wf_history.duration_sec  IS '任务处理耗时（秒）';
COMMENT ON COLUMN wf_history.created_at    IS '创建时间';

-- 8. 抄送记录表
CREATE TABLE IF NOT EXISTS wf_cc (
    id          uuid         PRIMARY KEY,
    instance_id uuid         NOT NULL,
    node_key    varchar(64)  NOT NULL DEFAULT '',
    node_name   varchar(128) NOT NULL DEFAULT '',
    user_id     uuid         NOT NULL,
    user_name   varchar(64)  NOT NULL DEFAULT '',
    is_read     boolean      NOT NULL DEFAULT false,
    read_at     timestamptz,
    created_at  timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_wf_cc_user     ON wf_cc (user_id, is_read, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_wf_cc_instance ON wf_cc (instance_id);

COMMENT ON COLUMN wf_cc.id          IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_cc.instance_id IS '所属流程实例ID';
COMMENT ON COLUMN wf_cc.node_key    IS '抄送节点键';
COMMENT ON COLUMN wf_cc.node_name   IS '抄送节点名称';
COMMENT ON COLUMN wf_cc.user_id     IS '接收人用户ID';
COMMENT ON COLUMN wf_cc.user_name   IS '接收人姓名快照';
COMMENT ON COLUMN wf_cc.is_read     IS '是否已读：true已读 false未读';
COMMENT ON COLUMN wf_cc.read_at     IS '已读时间，未读为空';
COMMENT ON COLUMN wf_cc.created_at  IS '创建时间';

-- 9. 审批代理规则表
CREATE TABLE IF NOT EXISTS wf_delegate (
    id             uuid         PRIMARY KEY,
    delegator_id   uuid         NOT NULL,
    delegator_name varchar(64)  NOT NULL DEFAULT '',
    delegatee_id   uuid         NOT NULL,
    delegatee_name varchar(64)  NOT NULL DEFAULT '',
    def_key        varchar(64)  NOT NULL DEFAULT '',
    start_at       timestamptz  NOT NULL,
    end_at         timestamptz  NOT NULL,
    status         smallint     NOT NULL DEFAULT 1,
    remark         varchar(500) NOT NULL DEFAULT '',
    created_by     uuid,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_by     uuid,
    updated_at     timestamptz  NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);
CREATE INDEX IF NOT EXISTS idx_wf_delegate_active ON wf_delegate (delegator_id, status, start_at, end_at) WHERE deleted_at IS NULL;

COMMENT ON COLUMN wf_delegate.id             IS '主键ID（UUIDv7）';
COMMENT ON COLUMN wf_delegate.delegator_id   IS '委托人（被代理审批人）用户ID';
COMMENT ON COLUMN wf_delegate.delegator_name IS '委托人姓名快照';
COMMENT ON COLUMN wf_delegate.delegatee_id   IS '代理人用户ID';
COMMENT ON COLUMN wf_delegate.delegatee_name IS '代理人姓名快照';
COMMENT ON COLUMN wf_delegate.def_key        IS '适用流程编码（为空表示全部流程）';
COMMENT ON COLUMN wf_delegate.start_at       IS '代理生效开始时间';
COMMENT ON COLUMN wf_delegate.end_at         IS '代理生效结束时间';
COMMENT ON COLUMN wf_delegate.status         IS '状态：1启用 0停用';
COMMENT ON COLUMN wf_delegate.remark         IS '备注';
COMMENT ON COLUMN wf_delegate.created_by     IS '创建人用户ID';
COMMENT ON COLUMN wf_delegate.created_at     IS '创建时间';
COMMENT ON COLUMN wf_delegate.updated_by     IS '更新人用户ID';
COMMENT ON COLUMN wf_delegate.updated_at     IS '更新时间';
COMMENT ON COLUMN wf_delegate.deleted_at     IS '软删除时间，为空表示未删除';
