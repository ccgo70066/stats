<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'comSearch', 'quickSearch', 'columnDisplay']"
            :quick-search-placeholder="t('stats.userreport.quickSearchTip')"
        >
            <el-button v-if="tableManager.auth('export')" type="primary" plain :loading="exporting" @click="onExport">
                {{ t('stats.userreport.exportBtn') }}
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

// 跨用户总计行（人数金额求和、快照取末日），盈亏为 null 时置空
const summaryRow = ref<AnyObj>({})
const exporting = ref(false)

const money = (v: any) => (v === null || v === undefined ? '' : Number(v).toFixed(2))

// 用户类型展示：主播 / 用户代理（is_agent）/ 用户，与后端 userReportTypeLabel 同口径
const typeLabel = (row: TableRow) => (row.user_type === 2 ? t('stats.userreport.typeAnchor') : row.is_agent === 1 ? t('stats.userreport.typeAgent') : t('stats.userreport.typeNormal'))

const moneyCols = [
    'recharge_amount',
    'recharge_coin',
    'recharge_card',
    'recharge_skin',
    'recharge_admin',
    'welfare_total',
    'welfare_free_box',
    'welfare_roll',
    'welfare_admin_grant',
    'recharge_bonus_promo',
    'recharge_bonus_method',
    'inventory_end',
    'balance_end',
    'pickup_amount',
    'profit_loss',
]

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/stats/userreport/'),
    table: {
        pk: 'user_id',
        column: [
            // 统计日期（用户×日明细，每用户每天一行），兼公共搜索 BETWEEN 过滤
            {
                label: t('stats.userreport.date'),
                prop: 'date',
                align: 'center',
                operator: 'BETWEEN',
                width: 120,
                comSearchRender: 'date',
            },
            // 公司 / 业务部门 / 业务员级联筛选
            {
                show: false,
                label: t('stats.userreport.companyName'),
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
                label: t('stats.userreport.promoterName'),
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
                label: t('stats.userreport.channelName'),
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
                label: t('stats.userreport.userId'),
                prop: 'user_id',
                align: 'center',
                operator: 'eq',
                width: 110,
                sortable: 'custom',
                quickSearch: true,
            },
            {
                label: t('stats.userreport.userInfo'),
                prop: 'nickname',
                align: 'center',
                operator: 'LIKE',
                width: 160,
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            {
                label: t('stats.userreport.userType'),
                prop: 'user_type',
                align: 'center',
                // 用户类型筛选：空=默认剔主播（1用户/2主播/3代理）；后端按 user_type + is_agent 组合下推
                operator: 'IN',
                comSearchRender: 'select',
                dict: { 1: t('stats.userreport.typeNormal'), 2: t('stats.userreport.typeAnchor'), 3: t('stats.userreport.typeAgent') },
                sortable: false,
                width: 100,
                render: 'customTemplate',
                customTemplate: (row: TableRow) => typeLabel(row),
            },
            {
                label: t('stats.userreport.parentId'),
                prop: 'parent_id',
                align: 'center',
                operator: false,
                sortable: false,
                width: 110,
                formatter: (_r, _c, v) => (v ? String(v) : ''),
            },
            { label: t('stats.userreport.rechargeAmount'), prop: 'recharge_amount', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.rechargeCoin'), prop: 'recharge_coin', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.rechargeCard'), prop: 'recharge_card', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.rechargeSkin'), prop: 'recharge_skin', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.rechargeAdmin'), prop: 'recharge_admin', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.welfareTotal'), prop: 'welfare_total', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.welfareFreeBox'), prop: 'welfare_free_box', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.welfareRoll'), prop: 'welfare_roll', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.welfareGrant'), prop: 'welfare_admin_grant', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.bonusPromo'), prop: 'recharge_bonus_promo', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.bonusMethod'), prop: 'recharge_bonus_method', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.inventoryEnd'), prop: 'inventory_end', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.balanceEnd'), prop: 'balance_end', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.pickupAmount'), prop: 'pickup_amount', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.profitLoss'), prop: 'profit_loss', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.joinTime'), prop: 'join_time', align: 'center', operator: false, sortable: false, width: 160 },
            { label: t('stats.userreport.loginTime'), prop: 'login_time', align: 'center', operator: false, sortable: false, width: 160 },
        ],
        filter: {
            sort: 'date',
            order: 'desc',
        },
        dblClickNotEditColumn: ['all'],
    },
    after: {
        getData: ({ res }: any) => {
            summaryRow.value = res?.data?.data?.summary ?? {}
        },
    },
})

// 合计行：首列「合计」，各金额列取总计值（快照列后端已按末日处理，null 则空）
const summaryMethod = ({ columns }: { columns: { property?: string }[] }) => {
    return columns.map((col, index) => {
        if (index === 0) return t('stats.userreport.totalLabel')
        const prop = col.property ?? ''
        if (!moneyCols.includes(prop)) return ''
        return money(summaryRow.value[prop])
    })
}

const onExport = () => {
    exporting.value = true
    exportReportCSV('/admin/stats/userreport/export', buildReportExportBody(tableManager), 'user_report').finally(() => {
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
