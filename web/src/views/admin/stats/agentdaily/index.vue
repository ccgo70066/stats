<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'comSearch', 'quickSearch', 'columnDisplay']"
            :quick-search-placeholder="t('stats.agentdaily.quickSearchTip')"
        >
            <el-button v-if="tableManager.auth('export')" type="primary" plain :loading="exporting" @click="onExport">
                {{ t('stats.agentdaily.exportBtn') }}
            </el-button>
        </TableHeader>
        <Table ref="tableRef" :manager="tableManager" show-summary :summary-method="summaryMethod" scrollbar-always-on />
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

// 区间总计行（后端 summary：增量列区间求和，累计与快照列取各代理截至区间末日的值）
const summaryRow = ref<AnyObj>({})
const exporting = ref(false)

// 金额为 0 显示为 -，null/undefined（未固化）留空；人数列取整
const money = (v: any) => (v === null || v === undefined ? '' : Number(v) === 0 ? '-' : Number(v).toFixed(2))
const int = (v: any) => (v === null || v === undefined ? '' : Number(v) === 0 ? '-' : String(Math.round(Number(v))))

// 合计行需按数值格式化的列：金额 money、人数 int，其余列（日期/代理ID/用户信息/注册时间）留空
const intCols = ['sub_user_count', 'sub_total_count']
const moneyCols = [
    'recharge_total',
    'consume_total',
    'inventory_end',
    'pickup_amount',
    'return_amount',
    'sub_recharge_amount',
    'sub_recharge_cum',
    'sub_admin_cum',
    'reward_today',
    'reward_cum',
]

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/stats/agentdaily/'),
    table: {
        pk: 'user_id',
        column: [
            // 公司 / 业务部门 / 业务员级联筛选（后端解析为业务员编码集合，命中代理自身 aa_user.channel_code）
            {
                show: false,
                label: t('stats.agentdaily.companyName'),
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
                label: t('stats.agentdaily.promoterName'),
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
                label: t('stats.agentdaily.channelName'),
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
            // 代理×日明细，每代理每天一行；日期与代理ID、用户信息冻结在左侧
            {
                label: t('stats.agentdaily.date'),
                prop: 'date',
                align: 'center',
                operator: 'BETWEEN',
                width: 120,
                fixed: 'left',
                sortable: 'custom',
                comSearchRender: 'date',
            },
            {
                label: t('stats.agentdaily.agentId'),
                prop: 'user_id',
                align: 'center',
                operator: 'eq',
                width: 110,
                fixed: 'left',
                sortable: 'custom',
                quickSearch: true,
            },
            {
                label: t('stats.agentdaily.userInfo'),
                prop: 'nickname',
                align: 'center',
                operator: 'LIKE',
                width: 150,
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            { label: t('stats.agentdaily.joinTime'), prop: 'join_time', align: 'center', operator: false, sortable: false, width: 160 },
            { label: t('stats.agentdaily.rechargeTotal'), prop: 'recharge_total', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.agentdaily.consumeTotal'), prop: 'consume_total', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            // 库存为当日 0 点快照，固化前不下发数值
            { label: t('stats.agentdaily.inventoryEnd'), prop: 'inventory_end', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.agentdaily.pickupAmount'), prop: 'pickup_amount', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.agentdaily.returnAmount'), prop: 'return_amount', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            // 下级人数/下级充值/分成按业务源现算（注册与充值发生即计入），无法进 SQL 排序
            { label: t('stats.agentdaily.subUserCount'), prop: 'sub_user_count', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => int(v) },
            { label: t('stats.agentdaily.subRechargeAmount'), prop: 'sub_recharge_amount', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.agentdaily.subTotalCount'), prop: 'sub_total_count', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => int(v) },
            // 累计列为该代理截至统计日的历史累计，非区间求和，不提供排序（排序需按行取末日值）
            { label: t('stats.agentdaily.subRechargeCum'), prop: 'sub_recharge_cum', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.agentdaily.subAdminCum'), prop: 'sub_admin_cum', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.agentdaily.rewardToday'), prop: 'reward_today', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.agentdaily.rewardCum'), prop: 'reward_cum', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
        ],
        filter: {
            sort: 'date',
            order: 'desc',
        },
        // 只读统计口径，不提供增删改，禁用双击编辑
        dblClickNotEditColumn: ['all'],
    },
    after: {
        getData: ({ res }: any) => {
            summaryRow.value = res?.data?.data?.summary ?? {}
        },
    },
})

// 合计行：首列「合计」，其余按后端总计取值格式化
const summaryMethod = ({ columns }: { columns: { property?: string }[] }) => {
    return columns.map((col, index) => {
        if (index === 0) return t('stats.agentdaily.totalLabel')
        const prop = col.property ?? ''
        const v = summaryRow.value[prop]
        if (v === undefined || v === null) return ''
        if (intCols.includes(prop)) return int(v)
        if (moneyCols.includes(prop)) return money(v)
        return ''
    })
}

const onExport = () => {
    exporting.value = true
    exportReportCSV('/admin/stats/agentdaily/export', buildReportExportBody(tableManager), 'agent_daily').finally(() => {
        exporting.value = false
    })
}

// 公司 → 业务部门 → 业务员 严格级联（业务员编码即代理自身渠道编码）
const cascade = usePromotionCascade(tableManager)

onMounted(() => {
    tableManager.table.ref = tableRef.value
    tableManager.initCtx()
    tableManager.getData()
})
</script>

<style scoped lang="scss">
// 默认 fixed 布局下合计行是独立的 footer-wrapper，而横向滚动条嵌套在 body-wrapper > el-scrollbar 内，
// 两层容器都是 relative + overflow hidden，滚动条锚在 body 底边卡在数据与合计之间。
// 将两层容器同时改为 static 并放开溢出，滚动条改以 inner-wrapper 为容器落在全表底部，合计行位于滚动条上方。
// 移出后滑块脱离了 el-scrollbar 根节点的 hover 感知范围（mouseleave 会将其 display:none 导致无法拖拽），
// 需配合 el-table 的 scrollbar-always-on 使其常显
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
