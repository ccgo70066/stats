<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'comSearch', 'quickSearch', 'columnDisplay']"
        />
        <Table ref="tableRef" :manager="tableManager" />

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
import PayeeCell from './payeeCell.vue'

const { t } = useI18n()
const tableRef = useTemplateRef('tableRef')

// 状态口径：0=待审核、1=已到账、2=已驳回、3=到账异常（平台币发放失败，可重发）、4=处理中（占位发放中，超时后可接手）
const statusDict = {
    '0': t('promotion.withdraw.statusPending'),
    '1': t('promotion.withdraw.statusPaid'),
    '2': t('promotion.withdraw.statusRejected'),
    '3': t('promotion.withdraw.statusFailed'),
    '4': t('promotion.withdraw.statusProcessing'),
}
const statusCustom = { '0': 'warning', '1': 'success', '2': 'danger', '3': 'info', '4': 'primary' }

const typeDict = {
    bank: t('promotion.withdraw.typeBank'),
    wallet: t('promotion.withdraw.typeWallet'),
    coin: t('promotion.withdraw.typeCoin'),
}
const typeCustom = { bank: 'primary', wallet: 'success', coin: 'warning' }

// 审核动作按「状态 + 提现方式」显示可用项：仅待审核可通过 / 驳回，到账异常只能重发或驳回
// 处理中为资金动作占位态，只在进程崩溃 / 超时时残留，按钮照常开放，由后端按占位时限判定能否接手
// 全部收进单个下拉按钮，无可用动作的行不渲染下拉；审核节点未授权时整体隐藏
const optButtons: OptButton[] = [
    {
        render: 'dropdown',
        name: 'more',
        title: t('common.operate'),
        text: '',
        type: 'primary',
        icon: 'lucide-ellipsis',
        class: 'table-row-more',
        children: [
            {
                render: 'tip',
                name: 'approve',
                title: t('promotion.withdraw.approve'),
                text: '',
                type: 'success',
                icon: 'lucide-circle-check',
                display: (row: TableRow) => auth('audit') && (row.status == 0 || row.status == 4),
                click: (row: TableRow) => openAudit(row, 'approve'),
            },
            {
                render: 'tip',
                name: 'retry',
                title: t('promotion.withdraw.retry'),
                text: '',
                type: 'warning',
                icon: 'lucide-refresh-cw',
                display: (row: TableRow) => auth('audit') && (row.status == 3 || row.status == 4) && row.type == 'coin',
                click: (row: TableRow) => openAudit(row, 'retry'),
            },
            {
                render: 'tip',
                name: 'reject',
                title: t('promotion.withdraw.reject'),
                text: '',
                type: 'danger',
                icon: 'lucide-circle-x',
                display: (row: TableRow) => auth('audit') && (row.status == 0 || row.status == 3 || row.status == 4),
                click: (row: TableRow) => openAudit(row, 'reject'),
            },
        ],
    },
]

// 打开审核抽屉：单据为只读展示，仅需行数据与本次动作
const openAudit = (row: TableRow, action: WithdrawAuditAction) => {
    if (!row) return
    tableManager.form.extend!['audit'] = { row, action }
    tableManager.form.operate = 'audit'
}

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/promotion/withdraw/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
            { label: 'ID', prop: 'id', align: 'center', operator: 'BETWEEN', width: 70, sortable: 'custom' },
            {
                label: t('promotion.withdraw.withdrawNo'),
                prop: 'withdraw_no',
                align: 'center',
                operator: 'ILIKE',
                width: 180,
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            // 公司 → 业务部门 → 业务员 筛选专用隐藏列（提现单内的归属快照字段），严格级联
            {
                show: false,
                columnDisplayControl: false,
                label: t('promotion.withdraw.companyId'),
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
                label: t('promotion.withdraw.promoterId'),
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
                label: t('promotion.withdraw.channel'),
                prop: 'channel_id',
                operator: 'eq',
                comSearchRender: 'remoteSelect',
                // 绑定业务员的账号隐藏业务员筛选（锁定为自身的值仍由级联 hook 保留在查询条件中）
                get comSearchHidden() {
                    return cascade.channelHidden.value
                },
                comSearchRemote: {
                    remoteURL: '/admin/promotion/channel/options',
                    pk: 'id',
                    field: 'name',
                    get remoteWheres() {
                        return cascade.channelWheres.value
                    },
                    get disabled() {
                        return cascade.channelDisabled.value
                    },
                },
            },
            {
                // 公司与业务部门名称为申请时快照列，与按 ID 过滤、数据权限同为一套归属口径
                label: t('promotion.withdraw.promotionCompanyName'),
                prop: 'company_name',
                align: 'center',
                operator: false,
                render: 'tags',
            },
            {
                label: t('promotion.withdraw.promotionPromoterName'),
                prop: 'promoter_name',
                align: 'center',
                operator: false,
                render: 'tags',
            },
            {
                // 业务员名称为申请时快照，业务员后续改名不影响历史单据
                label: t('promotion.withdraw.channelName'),
                prop: 'channel_name',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.withdraw.type'),
                prop: 'type',
                align: 'center',
                operator: 'eq',
                render: 'tag',
                dict: typeDict,
                custom: typeCustom,
                comSearchRender: 'select',
                width: 100,
                sortable: false,
            },
            { label: t('promotion.withdraw.amount'), prop: 'amount', align: 'center', operator: 'BETWEEN', width: 110, sortable: 'custom' },
            { label: t('promotion.withdraw.fee'), prop: 'fee', align: 'center', operator: 'BETWEEN', width: 100, sortable: 'custom' },
            {
                label: t('promotion.withdraw.realAmount'),
                prop: 'real_amount',
                align: 'center',
                operator: 'BETWEEN',
                width: 110,
                sortable: 'custom',
            },
            {
                // 收款信息为申请时快照，按提现方式渲染收款人 / 地址 / 到账用户
                label: t('promotion.withdraw.payeeInfo'),
                prop: 'payee_name',
                align: 'center',
                operator: 'ILIKE',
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
                label: t('promotion.withdraw.auditFree'),
                prop: 'audit_free',
                align: 'center',
                operator: false,
                render: 'tag',
                dict: { true: t('promotion.withdraw.auditFreeYes'), false: t('promotion.withdraw.auditFreeNo') },
                custom: { true: 'success', false: 'info' },
                width: 90,
                sortable: false,
            },
            {
                label: t('promotion.withdraw.memo'),
                prop: 'memo',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.withdraw.auditRemark'),
                prop: 'audit_remark',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.withdraw.adminUsername'),
                prop: 'admin.username',
                align: 'center',
                operator: 'ILIKE',
                render: 'tags',
                width: 120,
                sortable: false,
            },
            {
                label: t('promotion.withdraw.auditedAt'),
                prop: 'audited_at',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                comSearchRender: 'datetime',
                width: 160,
                sortable: 'custom',
            },
            {
                label: t('common.createdAt'),
                prop: 'created_at',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                comSearchRender: 'datetime',
                width: 160,
                sortable: 'custom',
            },
            { label: t('common.operate'), align: 'center', width: 90, fixed: 'right', render: 'buttons', buttons: optButtons, operator: false },
        ],
        filter: {
            sort: 'id',
            order: 'desc',
        },
    },
})

onMounted(() => {
    tableManager.table.ref = tableRef.value
    tableManager.initCtx()
    tableManager.getData()?.then(() => {
        tableManager.initDragSort()
    })
})

// 公司 → 业务部门 → 业务员 严格级联（提现单已冗余三级归属快照，直接按本表字段过滤）
const cascade = usePromotionCascade(tableManager, {
    company: 'company_id',
    promoter: 'promoter_id',
    channel: 'channel_id',
})
</script>

<style scoped lang="scss"></style>
