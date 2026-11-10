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

        <PaymentDialog :manager="tableManager" />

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
import { usePromotionCascade } from '@/hooks/usePromotionCascade'
import { auth } from '@/utils/common'
import { cloneDeep } from 'lodash-es'
import { onMounted, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import DialogForm from './dialogForm.vue'
import LogDialog from './logDialog.vue'
import PaymentDialog from './paymentDialog.vue'
import SetScoreDialog from './setScoreDialog.vue'

const { t } = useI18n()
const tableRef = useTemplateRef('tableRef')

// 编辑显示在外层（走渲染器内置的 edit 鉴权分支 auth('update')）；其余操作项过多，统一收进单个下拉按钮
// 下拉子项各自按独立权限节点鉴权（set_score、balance_log、score_log、payment、delete）；删除为 confirm 子项，点击将弹二次确认框
const optButtons: OptButton[] = [
    ...getDefaultOptButtons(['edit', 'delete']),
    {
        render: 'dropdown',
        name: 'more',
        title: t('common.operate'),
        text: '',
        type: 'primary',
        icon: 'lucide-ellipsis',
        class: 'table-row-more',
        // children: [
        //     {
        //         render: 'tip',
        //         name: 'set_score',
        //         title: t('promotion.channel.setScore'),
        //         text: '',
        //         type: 'warning',
        //         icon: 'lucide-trending-up',
        //         display: () => auth('set_score'),
        //         click: (row: TableRow) => {
        //             openSetScore(row)
        //         },
        //     },
        //     {
        //         render: 'tip',
        //         name: 'balance_log',
        //         title: t('promotion.channel.balanceLog'),
        //         text: '',
        //         type: 'success',
        //         icon: 'lucide-coins',
        //         display: () => auth('balance_log'),
        //         click: (row: TableRow) => {
        //             openLog(row, 'balance_log')
        //         },
        //     },
        //     {
        //         render: 'tip',
        //         name: 'score_log',
        //         title: t('promotion.channel.scoreLog'),
        //         text: '',
        //         type: 'info',
        //         icon: 'lucide-star',
        //         display: () => auth('score_log'),
        //         click: (row: TableRow) => {
        //             openLog(row, 'score_log')
        //         },
        //     },
        //     {
        //         render: 'tip',
        //         name: 'payment',
        //         title: t('promotion.channel.payment'),
        //         text: '',
        //         type: 'primary',
        //         icon: 'lucide-credit-card',
        //         display: () => auth('payment'),
        //         click: (row: TableRow) => {
        //             openPayment(row)
        //         },
        //     },
        //     ...getDefaultOptButtons(['delete']).map((btn) => ({
        //         ...btn,
        //         display: () => auth('delete'),
        //     })),
        // ],
    },
]

// 打开设置经验弹窗：深克隆行数据，避免弹窗内的改动影响表格
const openSetScore = (row: TableRow) => {
    if (!row) return
    tableManager.form.extend!['set_score'] = cloneDeep(row)
    tableManager.form.operate = 'set_score'
}

// 打开变动记录弹窗：记录只读，无需克隆行数据，仅需业务员标识与名称
const openLog = (row: TableRow, operate: ChannelLogType) => {
    if (!row) return
    tableManager.form.extend!['log'] = { id: row.id, name: row.name }
    tableManager.form.operate = operate
}

// 打开收款账号弹窗：仅需业务员标识与名称，具体收款账号由弹窗内部按业务员拉取
const openPayment = (row: TableRow) => {
    if (!row) return
    tableManager.form.extend!['payment'] = { id: row.id, name: row.name }
    tableManager.form.operate = 'payment'
}

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/promotion/channel/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
            { label: 'ID', prop: 'id', align: 'center', operator: false, width: 70, sortable: 'custom' },
            // 公司 → 业务部门 → 业务员 筛选专用隐藏列，严格级联：未选上级时下级禁用，上级变化自动清空下级
            // 业务员下拉绑定主键 id（eq），即一个精确查询，因此上方可见的 ID 列不再参与搜索
            {
                show: false,
                columnDisplayControl: false,
                label: t('promotion.channel.companyId'),
                prop: 'company_id',
                operator: 'eq',
                // 绑定公司/业务部门的账号隐藏公司筛选（锁定值仍由级联 hook 保留在查询条件中）
                get comSearchHidden() {
                    return cascade.companyHidden.value
                },
                comSearchRender: 'remoteSelect',
                comSearchRemote: {
                    remoteURL: '/admin/promotion/company/options',
                    pk: 'id',
                    field: 'name',
                    // 绑定公司/业务部门的账号锁定公司为本司：字段隐藏，锁定值由级联 hook 自动回填并在清空时还原
                    get disabled() {
                        return cascade.companyDisabled.value
                    },
                },
            },
            {
                show: false,
                columnDisplayControl: false,
                label: t('promotion.channel.promoterId'),
                prop: 'promoter_id',
                operator: 'eq',
                // 绑定业务部门的账号隐藏业务部门筛选（锁定为自身的值仍由级联 hook 保留在查询条件中）
                get comSearchHidden() {
                    return cascade.promoterHidden.value
                },
                comSearchRender: 'remoteSelect',
                comSearchRemote: {
                    remoteURL: '/admin/promotion/promoter/options',
                    pk: 'id',
                    field: 'name',
                    // getter 保证每次渲染取到最新的已选公司，选项随之收窄并在上级变化时重新拉取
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
                label: t('promotion.channel.channel'),
                prop: 'id',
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
                label: t('promotion.channel.promotionCompanyName'),
                prop: 'promotion_company.name',
                align: 'center',
                operator: false,
                render: 'tags',
            },
            {
                label: t('promotion.channel.promotionPromoterName'),
                prop: 'promotion_promoter.name',
                align: 'center',
                operator: false,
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
            // 推广链接由后端按 prefix_url 配置与业务员编码拼接下发，仅展示不可搜索、不参与表单提交
            {
                label: t('promotion.channel.linkUrl'),
                prop: 'link_url',
                align: 'center',
                operator: false,
                render: 'copy',
                width: 290,
                showOverflowTooltip: true,
            },
            // 积分、余额、总收益、累计充值、累计人数、权重、创建时间仅展示，不再参与查询
            // { label: t('promotion.channel.score'), prop: 'score', align: 'center', operator: false, sortable: 'custom' },
            // { label: t('promotion.channel.level'), prop: 'level', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            // { label: t('promotion.channel.balance'), prop: 'balance', align: 'center', operator: false, sortable: 'custom' },
            // { label: t('promotion.channel.totalAmount'), prop: 'total_amount', align: 'center', operator: false, sortable: 'custom' },

            { label: t('promotion.channel.totalRecharge'), prop: 'total_recharge', align: 'center', operator: false, sortable: 'custom' },
            { label: t('promotion.channel.totalCount'), prop: 'total_count', align: 'center', operator: false, sortable: 'custom' },
            // { label: t('promotion.channel.userId'), prop: 'user_id', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            // { label: t('common.weigh'), prop: 'weigh', align: 'center', operator: false, width: 80, sortable: 'custom' },
            { label: t('common.status'), prop: 'status', align: 'center', operator: 'eq', render: 'switch', width: 80, sortable: 'custom' },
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

// 公司 → 业务部门 → 业务员 严格级联（列配置中的 remoteWheres/disabled getter 引用本实例，渲染时才求值）
// 本页业务员的筛选字段即自身主键 id，故将 channel 指向 id
const cascade = usePromotionCascade(tableManager, { company: 'company_id', promoter: 'promoter_id', channel: 'id' })
</script>

<style scoped lang="scss"></style>
