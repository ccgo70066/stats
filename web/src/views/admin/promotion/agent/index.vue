<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'add', 'edit', 'delete', 'comSearch', 'quickSearch', 'columnDisplay']"
        />
        <Table :manager="tableManager" />

        <DialogForm :manager="tableManager" v-model:form-items="tableManager.form.items!" />

        <SetScoreDialog :manager="tableManager" @refresh="tableManager.getData()" />

        <PaymentDialog :manager="tableManager" />

        <LogDialog :manager="tableManager" />
    </div>
</template>

<script setup lang="ts">
import type { AgentLogType } from '@/api/admin/promotion'
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import { getDefaultOptButtons } from '@/components/table/index'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { auth } from '@/utils/common'
import { cloneDeep } from 'lodash-es'
import { useI18n } from 'vue-i18n'
import DialogForm from './dialogForm.vue'
import LogDialog from './logDialog.vue'
import PaymentDialog from './paymentDialog.vue'
import SetScoreDialog from './setScoreDialog.vue'

const { t } = useI18n()

// 编辑显示在外层（走渲染器内置的 edit 鉴权分支 auth('update')）；其余操作项过多，统一收进单个下拉按钮
// 下拉子项各自按独立权限节点鉴权（set_score、balance_log、score_log、payment、delete）；删除为 confirm 子项，点击将弹二次确认框
const optButtons: OptButton[] = [
    ...getDefaultOptButtons(['edit']),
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
                name: 'set_score',
                title: t('promotion.agent.setScore'),
                text: '',
                type: 'warning',
                icon: 'lucide-trending-up',
                display: () => auth('set_score'),
                click: (row: TableRow) => {
                    openSetScore(row)
                },
            },
            {
                render: 'tip',
                name: 'balance_log',
                title: t('promotion.agent.balanceLog'),
                text: '',
                type: 'success',
                icon: 'lucide-coins',
                display: () => auth('balance_log'),
                click: (row: TableRow) => {
                    openLog(row, 'balance_log')
                },
            },
            {
                render: 'tip',
                name: 'score_log',
                title: t('promotion.agent.scoreLog'),
                text: '',
                type: 'info',
                icon: 'lucide-star',
                display: () => auth('score_log'),
                click: (row: TableRow) => {
                    openLog(row, 'score_log')
                },
            },
            {
                render: 'tip',
                name: 'payment',
                title: t('promotion.agent.payment'),
                text: '',
                type: 'primary',
                icon: 'lucide-credit-card',
                display: () => auth('payment'),
                click: (row: TableRow) => {
                    openPayment(row)
                },
            },
            ...getDefaultOptButtons(['delete']).map((btn) => ({
                ...btn,
                display: () => auth('delete'),
            })),
        ],
    },
]

// 打开设置经验弹窗：深克隆行数据，避免弹窗内的改动影响表格
const openSetScore = (row: TableRow) => {
    if (!row) return
    tableManager.form.extend!['set_score'] = cloneDeep(row)
    tableManager.form.operate = 'set_score'
}

// 打开变动记录弹窗：记录只读，无需克隆行数据，仅需代理标识与编码
const openLog = (row: TableRow, operate: AgentLogType) => {
    if (!row) return
    tableManager.form.extend!['log'] = { id: row.id, code: row.code }
    tableManager.form.operate = operate
}

// 打开收款账号弹窗：仅需代理标识与编码，具体收款账号由弹窗内部按代理拉取
const openPayment = (row: TableRow) => {
    if (!row) return
    tableManager.form.extend!['payment'] = { id: row.id, code: row.code }
    tableManager.form.operate = 'payment'
}

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/promotion/agent/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
            { label: 'ID', prop: 'id', align: 'center', operator: 'BETWEEN', width: 70, sortable: 'custom' },
            { label: t('promotion.agent.userId'), prop: 'user_id', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            {
                label: t('promotion.agent.code'),
                prop: 'code',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            { label: t('promotion.agent.balance'), prop: 'balance', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.agent.totalAmount'), prop: 'total_amount', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.agent.score'), prop: 'score', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.agent.level'), prop: 'level', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.agent.totalRecharge'), prop: 'total_recharge', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.agent.totalCount'), prop: 'total_count', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('common.status'), prop: 'status', align: 'center', operator: 'eq', render: 'switch', width: 80, sortable: 'custom' },
            {
                label: t('common.createdAt'),
                prop: 'created_at',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                width: 160,
                sortable: 'custom',
                comSearchRender: 'datetime',
            },
            { label: t('common.operate'), align: 'center', width: 120, fixed: 'right', render: 'buttons', buttons: optButtons, operator: false },
        ],
        filter: {
            sort: 'id',
            order: 'desc',
        },
        dblClickNotEditColumn: ['status'],
    },
    form: {
        defaultItems: {
            balance: 0.0,
            total_amount: 0.0,
            total_recharge: 0.0,
            status: 1,
        },
    },
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
