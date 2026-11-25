<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'comSearch', 'quickSearch', 'columnDisplay']"
        >
            <!-- 后台代代理发起提现（权限节点 promotion/agentwithdraw/add），非通用 create 节点，故不走内置 add 按钮 -->
            <el-button v-blur v-if="auth('add')" class="table-header-operate withdraw-add-btn" type="primary" @click="openCreate">
                <Icon size="16" :stroke-width="3" name="lucide-plus" color="#ffffff" />
                <span class="table-header-operate-text">{{ t('promotion.agentwithdraw.create') }}</span>
            </el-button>
        </TableHeader>
        <Table ref="tableRef" :manager="tableManager" />

        <CreateDialog :manager="tableManager" @refresh="tableManager.getData()" />
        <AuditDialog :manager="tableManager" @refresh="tableManager.getData()" />
    </div>
</template>

<script setup lang="ts">
import type { WithdrawAuditAction } from '@/api/admin/promotion'
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { usePromotionCascade } from '@/hooks/usePromotionCascade'
import { auth } from '@/utils/common'
import { onMounted, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import AuditDialog from './auditDialog.vue'
import CreateDialog from './createDialog.vue'
import PayeeCell from './payeeCell.vue'

const { t } = useI18n()
const tableRef = useTemplateRef('tableRef')

// 状态口径：0=待审核、1=已到账、2=已驳回、3=到账异常（平台币发放失败，可重发）、4=处理中（占位发放中，超时后可接手）
const statusDict = {
    '0': t('promotion.agentwithdraw.statusPending'),
    '1': t('promotion.agentwithdraw.statusPaid'),
    '2': t('promotion.agentwithdraw.statusRejected'),
    '3': t('promotion.agentwithdraw.statusFailed'),
    '4': t('promotion.agentwithdraw.statusProcessing'),
}
const statusCustom = { '0': 'warning', '1': 'success', '2': 'danger', '3': 'info', '4': 'primary' }

const typeDict = {
    bank: t('promotion.agentwithdraw.typeBank'),
    wallet: t('promotion.agentwithdraw.typeWallet'),
    coin: t('promotion.agentwithdraw.typeCoin'),
}
const typeCustom = { bank: 'primary', wallet: 'success', coin: 'warning' }

// 审核动作按「状态 + 提现方式」显示可用项：仅待审核可通过 / 驳回，到账异常只能重发或驳回
// 处理中为资金动作占位态，只在进程崩溃 / 超时时残留，按钮照常开放，由后端按占位时限判定能否接手
// 全部收进单个下拉按钮，无可用动作的行不渲染下拉；审核节点未授权时整体隐藏
const optButtons: OptButton[] = [
    {
        render: 'tip',
        name: 'approve',
        title: t('promotion.agentwithdraw.approve'),
        text: '',
        type: 'success',
        icon: 'lucide-circle-check',
        display: (row: TableRow) => auth('audit') && (row.status == 0 || row.status == 4),
        click: (row: TableRow) => openAudit(row, 'approve'),
    },
    {
        render: 'tip',
        name: 'retry',
        title: t('promotion.agentwithdraw.retry'),
        text: '',
        type: 'warning',
        icon: 'lucide-refresh-cw',
        display: (row: TableRow) => auth('audit') && (row.status == 3 || row.status == 4) && row.type == 'coin',
        click: (row: TableRow) => openAudit(row, 'retry'),
    },
    {
        render: 'tip',
        name: 'reject',
        title: t('promotion.agentwithdraw.reject'),
        text: '',
        type: 'danger',
        icon: 'lucide-circle-x',
        display: (row: TableRow) => auth('audit') && (row.status == 0 || row.status == 3 || row.status == 4),
        click: (row: TableRow) => openAudit(row, 'reject'),
    },
    {
        render: 'dropdown',
        name: 'more',
        title: t('common.operate'),
        text: '',
        type: 'primary',
        icon: 'lucide-ellipsis',
        class: 'table-row-more',
        children: [],
    },
]

// 打开审核抽屉：单据为只读展示，仅需行数据与本次动作
const openAudit = (row: TableRow, action: WithdrawAuditAction) => {
    if (!row) return
    tableManager.form.extend!['audit'] = { row, action }
    tableManager.form.operate = 'audit'
}

// 打开新增提现抽屉：代操作表单不依赖行数据
const openCreate = () => {
    tableManager.form.operate = 'create'
}

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/promotion/agentwithdraw/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
            // 搜索面板仅保留：公司 / 业务部门 / 业务员（代理）/ 代理用户ID / 状态；其余列一律退出搜索（operator: false）
            { label: 'ID', prop: 'id', align: 'center', operator: false, width: 70, sortable: 'custom' },
            {
                label: t('promotion.agentwithdraw.withdrawNo'),
                prop: 'withdraw_no',
                align: 'center',
                operator: false,
                width: 180,
                sortable: false,
                showOverflowTooltip: true,
            },
            // 公司 → 业务部门 → 代理 筛选专用隐藏列（提现单内的归属快照字段），严格级联
            {
                show: false,
                columnDisplayControl: false,
                label: t('promotion.agentwithdraw.companyId'),
                prop: 'company_id',
                operator: 'eq',
                get comSearchHidden() {
                    return cascade.companyHidden.value
                },
                comSearchRender: 'remoteSelect',
                comSearchRemote: {
                    remoteURL: '/admin/promotion/company/options',
                    pk: 'id',
                    field: 'name',
                    get disabled() {
                        return cascade.companyDisabled.value
                    },
                },
            },
            {
                show: false,
                columnDisplayControl: false,
                label: t('promotion.agentwithdraw.promoterId'),
                prop: 'promoter_id',
                operator: 'eq',
                get comSearchHidden() {
                    return cascade.promoterHidden.value
                },
                comSearchRender: 'remoteSelect',
                comSearchRemote: {
                    remoteURL: '/admin/promotion/promoter/options',
                    pk: 'id',
                    field: 'name',
                    get remoteWheres() {
                        return cascade.promoterWheres.value
                    },
                    get disabled() {
                        return cascade.promoterDisabled.value
                    },
                },
            },
            {
                show: false,
                columnDisplayControl: false,
                label: t('promotion.agentwithdraw.agent'),
                prop: 'agent_id',
                operator: 'eq',
                comSearchRender: 'remoteSelect',
                comSearchRemote: {
                    remoteURL: '/admin/promotion/agent/options',
                    pk: 'id',
                    field: 'code',
                    get remoteWheres() {
                        return cascade.channelWheres.value
                    },
                    get disabled() {
                        return cascade.channelDisabled.value
                    },
                },
            },
            {
                // 公司与业务部门名称为落单时快照列，与按 ID 过滤、数据权限同为一套归属口径
                label: t('promotion.agentwithdraw.promotionCompanyName'),
                prop: 'company_name',
                align: 'center',
                operator: false,
                render: 'tags',
            },
            {
                label: t('promotion.agentwithdraw.promotionPromoterName'),
                prop: 'promoter_name',
                align: 'center',
                operator: false,
                render: 'tags',
            },
            {
                // 代理用户ID：取自预加载的 promotion_agent.user_id（代理在业务库的绑定用户ID），同时开启展示与搜索
                label: t('promotion.agentwithdraw.agentUserId'),
                prop: 'promotion_agent.user_id',
                align: 'center',
                operator: 'eq',
                width: 130,
                sortable: false,
            },
            {
                // 代理名称为落单时快照，代理后续改名不影响历史单据
                label: t('promotion.agentwithdraw.agentName'),
                prop: 'agent_name',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.agentwithdraw.type'),
                prop: 'type',
                align: 'center',
                operator: false,
                render: 'tag',
                dict: typeDict,
                custom: typeCustom,
                width: 100,
                sortable: false,
            },
            {
                label: t('promotion.agentwithdraw.amount'),
                prop: 'amount',
                align: 'center',
                operator: false,
                width: 110,
                sortable: 'custom',
            },
            { label: t('promotion.agentwithdraw.fee'), prop: 'fee', align: 'center', operator: false, width: 100, sortable: 'custom' },
            {
                label: t('promotion.agentwithdraw.realAmount'),
                prop: 'real_amount',
                align: 'center',
                operator: false,
                width: 110,
                sortable: 'custom',
            },
            {
                // 收款信息为落单时快照，按提现方式渲染收款人 / 地址 / 到账用户
                label: t('promotion.agentwithdraw.payeeInfo'),
                prop: 'payee_name',
                align: 'center',
                operator: false,
                render: 'customRender',
                customRender: PayeeCell,
                width: 220,
                sortable: false,
            },
            {
                label: t('common.status'),
                prop: 'status',
                align: 'center',
                operator: 'eq',
                render: 'tag',
                dict: statusDict,
                custom: statusCustom,
                comSearchRender: 'select',
                width: 100,
                sortable: 'custom',
            },
            {
                label: t('promotion.agentwithdraw.auditFree'),
                prop: 'audit_free',
                align: 'center',
                operator: false,
                render: 'tag',
                dict: { true: t('promotion.agentwithdraw.auditFreeYes'), false: t('promotion.agentwithdraw.auditFreeNo') },
                custom: { true: 'success', false: 'info' },
                width: 90,
                sortable: false,
            },
            {
                label: t('promotion.agentwithdraw.memo'),
                prop: 'memo',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.agentwithdraw.auditRemark'),
                prop: 'audit_remark',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.agentwithdraw.adminUsername'),
                prop: 'admin.username',
                align: 'center',
                operator: false,
                render: 'tags',
                width: 120,
                sortable: false,
            },
            {
                label: t('promotion.agentwithdraw.auditedAt'),
                prop: 'audited_at',
                align: 'center',
                operator: false,
                render: 'datetime',
                width: 160,
                sortable: 'custom',
            },
            {
                label: t('common.createdAt'),
                prop: 'created_at',
                align: 'center',
                operator: false,
                render: 'datetime',
                width: 160,
                sortable: 'custom',
            },
            { label: t('common.operate'), align: 'center', width: 120, fixed: 'right', render: 'buttons', buttons: optButtons, operator: false },
        ],
        filter: {
            sort: 'id',
            order: 'desc',
        },
        dblClickNotEditColumn: ['all'],
    },
})

onMounted(() => {
    tableManager.table.ref = tableRef.value
    tableManager.initCtx()
    tableManager.getData()?.then(() => {
        tableManager.initDragSort()
    })
})

// 公司 → 业务部门 → 代理 严格级联（提现单已冗余三级归属快照，直接按本表字段过滤；
// hook 的第三级即本表的 agent_id，代理下拉按 promoter_id 收窄）
// 第三级为代理而非业务员记录，业务员 ID 并非 agent_id 的取值，故不按身份锁定/隐藏，可见范围由后端数据权限收口
const cascade = usePromotionCascade(tableManager, {
    company: 'company_id',
    promoter: 'promoter_id',
    channel: 'agent_id',
    lockChannelId: false,
})
</script>

<style scoped lang="scss">
.withdraw-add-btn {
    margin-left: 12px;
}
</style>
