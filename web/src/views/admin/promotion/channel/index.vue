<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'add', 'edit', 'delete', 'comSearch', 'quickSearch', 'columnDisplay']"
        />
        <Table ref="tableRef" :manager="tableManager" />

        <DialogForm :manager="tableManager" v-model:form-items="tableManager.form.items!" />

        <SetScoreDialog :manager="tableManager" @refresh="tableManager.getData()" />

        <LogDialog :manager="tableManager" />
    </div>
</template>

<script setup lang="ts">
import type { ChannelLogType } from '@/api/admin/promotion'
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import { getDefaultOptButtons } from '@/components/table/index'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { auth } from '@/utils/common'
import { cloneDeep } from 'lodash-es'
import { onMounted, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import DialogForm from './dialogForm.vue'
import LogDialog from './logDialog.vue'
import SetScoreDialog from './setScoreDialog.vue'

const { t } = useI18n()
const tableRef = useTemplateRef('tableRef')

// 以下按钮均对应本页的独立权限节点（set_score、balance_log、score_log），需单独鉴权（自定义 name 的按钮不会被自动过滤）
const optButtons: OptButton[] = [
    {
        render: 'tip',
        name: 'set_score',
        title: t('promotion.channel.setScore'),
        text: '',
        type: 'warning',
        icon: 'lucide-trending-up',
        class: 'table-row-set-score',
        display: () => auth('set_score'),
        click: (row: TableRow) => {
            openSetScore(row)
        },
    },
    {
        render: 'tip',
        name: 'balance_log',
        title: t('promotion.channel.balanceLog'),
        text: '',
        type: 'success',
        icon: 'lucide-coins',
        class: 'table-row-balance-log',
        display: () => auth('balance_log'),
        click: (row: TableRow) => {
            openLog(row, 'balance_log')
        },
    },
    {
        render: 'tip',
        name: 'score_log',
        title: t('promotion.channel.scoreLog'),
        text: '',
        type: 'info',
        icon: 'lucide-star',
        class: 'table-row-score-log',
        display: () => auth('score_log'),
        click: (row: TableRow) => {
            openLog(row, 'score_log')
        },
    },
    ...getDefaultOptButtons(['edit', 'delete']),
]

// 打开设置经验弹窗：深克隆行数据，避免弹窗内的改动影响表格
const openSetScore = (row: TableRow) => {
    if (!row) return
    tableManager.form.extend!['set_score'] = cloneDeep(row)
    tableManager.form.operate = 'set_score'
}

// 打开变动记录弹窗：记录只读，无需克隆行数据，仅需渠道标识与名称
const openLog = (row: TableRow, operate: ChannelLogType) => {
    if (!row) return
    tableManager.form.extend!['log'] = { id: row.id, name: row.name }
    tableManager.form.operate = operate
}

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/promotion/channel/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
            { label: 'ID', prop: 'id', align: 'center', operator: 'BETWEEN', width: 70, sortable: 'custom' },
            {
                label: t('promotion.channel.promotionCompanyName'),
                prop: 'promotion_company.name',
                align: 'center',
                operator: 'ILIKE',
                render: 'tags',
            },
            {
                label: t('promotion.channel.promotionPromoterName'),
                prop: 'promotion_promoter.name',
                align: 'center',
                operator: 'ILIKE',
                render: 'tags',
            },
            {
                label: t('promotion.channel.name'),
                prop: 'name',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.channel.code'),
                prop: 'code',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
                // 仅作为搜索条件（公共搜索 / 快速搜索）参与查询，不在表格中展示该列
                show: false,
            },
            // 推广链接由后端按 prefix_url 配置与渠道编码拼接下发，仅展示不可搜索、不参与表单提交
            {
                label: t('promotion.channel.linkUrl'),
                prop: 'link_url',
                align: 'center',
                operator: false,
                render: 'copy',
                width: 290,
                showOverflowTooltip: true,
            },
            { label: t('promotion.channel.score'), prop: 'score', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.channel.level'), prop: 'level', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.channel.balance'), prop: 'balance', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.channel.totalAmount'), prop: 'total_amount', align: 'center', operator: 'BETWEEN', sortable: 'custom' },

            { label: t('promotion.channel.totalRecharge'), prop: 'total_recharge', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.channel.totalCount'), prop: 'total_count', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            // { label: t('promotion.channel.userId'), prop: 'user_id', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('common.weigh'), prop: 'weigh', align: 'center', operator: 'BETWEEN', width: 80, sortable: 'custom' },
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
            { label: t('common.operate'), align: 'center', width: 260, fixed: 'right', render: 'buttons', buttons: optButtons, operator: false },
        ],
        filter: {
            sort: 'weigh',
            order: 'desc',
        },
        dblClickNotEditColumn: ['status'],
    },
    form: {
        defaultItems: {
            total_recharge: 0.0,
            status: true,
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
</script>

<style scoped lang="scss"></style>
