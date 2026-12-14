<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'comSearch', 'quickSearch', 'columnDisplay']"
            :quick-search-placeholder="t('stats.anchorreport.quickSearchTip')"
        >
            <el-button v-if="tableManager.auth('export')" type="primary" plain :loading="exporting" @click="onExport">
                {{ t('stats.anchorreport.exportBtn') }}
            </el-button>
        </TableHeader>
        <Table ref="tableRef" :manager="tableManager" show-summary :summary-method="summaryMethod" />
    </div>
</template>

<script setup lang="ts">
import { buildReportExportBody, exportReportCSV } from '@/api/admin/stats/report'
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import Table from '@/components/table/index.vue'
import { usePromotionCascade } from '@/hooks/usePromotionCascade'
import { useTableManager } from '@/hooks/useTableManager'
import { onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const tableRef = useTemplateRef('tableRef')

// 跨主播总计行（人数金额求和、库存取末日 null 跳过）
const summaryRow = ref<AnyObj>({})
const exporting = ref(false)

const money = (v: any) => (v === null || v === undefined ? '' : Number(v).toFixed(2))

// 参与合计的金额 / 数量列（inventory_end 快照可能为 null 亦纳入格式化）
const summaryCols = [
    'anchor_inflow',
    'consume_total',
    'inventory_end',
    'pickup_amount',
    'return_amount',
    'sub_user_count',
    'sub_direct_new',
    'sub_indirect_new',
    'sub_recharge_amount',
    'sub_total_count',
    'sub_total_direct',
    'sub_total_indirect',
    'sub_recharge_cum',
    'reward_today',
    'reward_cum',
    'reward_direct_cum',
    'reward_indirect_cum',
]

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/stats/anchorreport/'),
    table: {
        pk: 'user_id',
        column: [
            // 统计日期（主播×日明细，每主播每天一行），兼公共搜索 BETWEEN 过滤
            {
                label: t('stats.anchorreport.date'),
                prop: 'date',
                align: 'center',
                operator: 'BETWEEN',
                width: 120,
                comSearchRender: 'date',
            },
            // 公司 / 业务部门 / 业务员级联筛选
            {
                show: false,
                label: t('stats.anchorreport.companyName'),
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
                label: t('stats.anchorreport.promoterName'),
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
                label: t('stats.anchorreport.channelName'),
                prop: 'channel_id',
                operator: 'eq',
                comSearchRender: 'remoteSelect',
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
                label: t('stats.anchorreport.userId'),
                prop: 'user_id',
                align: 'center',
                operator: 'eq',
                width: 110,
                quickSearch: true,
            },
            {
                label: t('stats.anchorreport.userInfo'),
                prop: 'nickname',
                align: 'center',
                operator: 'LIKE',
                width: 160,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            { label: t('stats.anchorreport.joinTime'), prop: 'join_time', align: 'center', operator: false, width: 160 },
            { label: t('stats.anchorreport.anchorTime'), prop: 'anchor_time', align: 'center', operator: false, width: 160 },
            { label: t('stats.anchorreport.anchorAdminName'), prop: 'anchor_admin_name', align: 'center', operator: false, showOverflowTooltip: true },
            { label: t('stats.anchorreport.anchorInflow'), prop: 'anchor_inflow', align: 'center', operator: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.anchorreport.consumeTotal'), prop: 'consume_total', align: 'center', operator: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.anchorreport.inventoryEnd'), prop: 'inventory_end', align: 'center', operator: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.anchorreport.pickupAmount'), prop: 'pickup_amount', align: 'center', operator: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.anchorreport.returnAmount'), prop: 'return_amount', align: 'center', operator: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.anchorreport.subUserCount'), prop: 'sub_user_count', align: 'center', operator: false },
            { label: t('stats.anchorreport.subDirectNew'), prop: 'sub_direct_new', align: 'center', operator: false },
            { label: t('stats.anchorreport.subIndirectNew'), prop: 'sub_indirect_new', align: 'center', operator: false },
            { label: t('stats.anchorreport.subRechargeAmount'), prop: 'sub_recharge_amount', align: 'center', operator: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.anchorreport.subTotalCount'), prop: 'sub_total_count', align: 'center', operator: false },
            { label: t('stats.anchorreport.subTotalDirect'), prop: 'sub_total_direct', align: 'center', operator: false },
            { label: t('stats.anchorreport.subTotalIndirect'), prop: 'sub_total_indirect', align: 'center', operator: false },
            { label: t('stats.anchorreport.subRechargeCum'), prop: 'sub_recharge_cum', align: 'center', operator: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.anchorreport.rewardToday'), prop: 'reward_today', align: 'center', operator: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.anchorreport.rewardCum'), prop: 'reward_cum', align: 'center', operator: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.anchorreport.rewardDirectCum'), prop: 'reward_direct_cum', align: 'center', operator: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.anchorreport.rewardIndirectCum'), prop: 'reward_indirect_cum', align: 'center', operator: false, formatter: (_r, _c, v) => money(v) },
        ],
        dblClickNotEditColumn: ['all'],
    },
    after: {
        getData: ({ res }: any) => {
            summaryRow.value = res?.data?.data?.summary ?? {}
        },
    },
})

const summaryMethod = ({ columns }: { columns: { property?: string }[] }) => {
    return columns.map((col, index) => {
        if (index === 0) return t('stats.anchorreport.totalLabel')
        const prop = col.property ?? ''
        if (!summaryCols.includes(prop)) return ''
        const v = summaryRow.value[prop]
        if (v === undefined || v === null) return ''
        if (Number.isInteger(Number(v)) && ['sub_user_count', 'sub_direct_new', 'sub_indirect_new', 'sub_total_count', 'sub_total_direct', 'sub_total_indirect'].includes(prop)) {
            return String(Math.round(Number(v)))
        }
        return money(v)
    })
}

const onExport = () => {
    exporting.value = true
    exportReportCSV('/admin/stats/anchorreport/export', buildReportExportBody(tableManager), 'anchor_report').finally(() => {
        exporting.value = false
    })
}

const cascade = usePromotionCascade(tableManager, { lockIdentity: false })

onMounted(() => {
    tableManager.table.ref = tableRef.value
    tableManager.initCtx()
    tableManager.getData()
})
</script>

<style scoped lang="scss">
// 默认 fixed 布局下合计行是独立的 footer-wrapper，而横向滚动条嵌套在 body-wrapper > el-scrollbar 内，
// 两层容器都是 relative + overflow hidden，滚动条锚在 body 底边卡在数据与合计之间。
// 将两层容器同时改为 static 并放开溢出，滚动条改以 inner-wrapper 为容器落在全表底部，合计行位于滚动条上方
:deep(.el-table__body-wrapper),
:deep(.el-table__body-wrapper .el-scrollbar) {
    position: static;
    overflow: visible;
}
// 横向可滚时底部预留滚动条高度，避免其遮挡合计行下沿
:deep(.el-table--scrollable-x .el-table__footer-wrapper) {
    margin-bottom: 10px;
}
</style>
