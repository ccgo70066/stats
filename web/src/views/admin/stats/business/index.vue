<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'comSearch', 'quickSearch', 'columnDisplay']"
        >
            <el-button v-if="tableManager.auth('export')" type="primary" plain :loading="exporting" @click="onExport">
                {{ t('stats.business.exportBtn') }}
            </el-button>
        </TableHeader>
        <Table ref="tableRef" :manager="tableManager" show-summary :summary-method="summaryMethod" />
    </div>
</template>

<script setup lang="ts">
import { buildReportExportBody, exportReportCSV } from '@/api/admin/stats/report'
import { TableManagerAPI } from '@/api/table'
import { autoSizeColumn } from '@/components/table/index'
import TableHeader from '@/components/table/header/index.vue'
import Table from '@/components/table/index.vue'
import { usePromotionCascade } from '@/hooks/usePromotionCascade'
import { useTableManager } from '@/hooks/useTableManager'
import { ArrowDown } from '@element-plus/icons-vue'
import { ElIcon } from 'element-plus'
import { h, onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const tableRef = useTemplateRef('tableRef')

// 区间总计行（后端 summary：人数按日累计、金额求和、比率合并计算、快照取末日，未固化为 null）
const summaryRow = ref<AnyObj>({})
const exporting = ref(false)

// 各列合计行的展示格式：人数取整、金额两位小数、比率带百分号、快照 null 置空
const colKinds: Record<string, 'int' | 'money' | 'rate'> = {
    new_users: 'int',
    new_paid: 'int',
    active_users: 'int',
    recharge_users: 'int',
    complete_rate: 'rate',
    pay_rate: 'rate',
    recharge_amount: 'money',
    recharge_coin: 'money',
    recharge_card: 'money',
    recharge_skin: 'money',
    recharge_admin: 'money',
    balance_end: 'money',
    inventory_end: 'money',
    pickup_amount: 'money',
}

const money = (v: any) => (v === null || v === undefined ? '' : Number(v).toFixed(2))
const rate = (v: any) => (v === null || v === undefined ? '' : Number(v).toFixed(2) + '%')

// 数字币 / 信用卡 / 饰品充值金额细分列默认折叠，通过充值金额表头后的箭头展开收起
const rechargeDetailExpanded = ref(false)
const rechargeDetailProps = ['recharge_coin', 'recharge_card', 'recharge_skin']

const toggleRechargeDetail = (e: MouseEvent) => {
    // 阻止冒泡避免触发充值金额列的表头点击排序
    e.stopPropagation()
    rechargeDetailExpanded.value = !rechargeDetailExpanded.value
    for (const col of tableManager.table.column) {
        if (col.prop && rechargeDetailProps.includes(col.prop)) {
            col.show = rechargeDetailExpanded.value
        }
    }
    // 新展开的列此前未参与列宽种子估算，切换后重新估算
    autoSizeColumn(tableManager.table)
}

// 细分列展开显示时表头置灰，标识其为充值金额的拆分列
const rechargeDetailHeader = ({ column }: { column: { label?: string } }) => h('span', { class: 'recharge-detail-label' }, column.label)

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/stats/business/'),
    table: {
        // 合计行无单一主键，日期分组键行行唯一，用日期作为行键
        pk: 'date',
        column: [
            // 公司 / 业务部门 / 业务员仅作公共搜索条件（后端解析为业务员编码集合，与数据权限取交集，含无渠道数据）
            {
                show: false,
                label: t('stats.business.companyName'),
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
                label: t('stats.business.promoterName'),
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
                label: t('stats.business.channelName'),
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
                label: t('stats.business.date'),
                prop: 'date',
                align: 'center',
                operator: 'BETWEEN',
                width: 120,
                sortable: 'custom',
                comSearchRender: 'date',
            },
            // 各项指标仅展示与排序，不提供查询条件
            { label: t('stats.business.newUsers'), prop: 'new_users', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.business.newPaid'), prop: 'new_paid', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.business.completeRate'), prop: 'complete_rate', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => rate(v) },
            { label: t('stats.business.payRate'), prop: 'pay_rate', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => rate(v) },
            { label: t('stats.business.activeUsers'), prop: 'active_users', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.business.rechargeUsers'), prop: 'recharge_users', align: 'center', operator: false, sortable: 'custom' },
            {
                label: t('stats.business.rechargeAmount'),
                prop: 'recharge_amount',
                align: 'center',
                operator: false,
                sortable: 'custom',
                formatter: (_r, _c, v) => money(v),
                renderHeader: ({ column }) =>
                    h('span', { class: 'recharge-detail-header' }, [
                        column.label,
                        h(
                            ElIcon,
                            { class: ['recharge-detail-arrow', { expanded: rechargeDetailExpanded.value }], onClick: toggleRechargeDetail },
                            () => h(ArrowDown)
                        ),
                    ]),
            },
            {
                show: false,
                label: t('stats.business.rechargeCoin'),
                prop: 'recharge_coin',
                align: 'center',
                operator: false,
                sortable: 'custom',
                formatter: (_r, _c, v) => money(v),
                renderHeader: rechargeDetailHeader,
            },
            {
                show: false,
                label: t('stats.business.rechargeCard'),
                prop: 'recharge_card',
                align: 'center',
                operator: false,
                sortable: 'custom',
                formatter: (_r, _c, v) => money(v),
                renderHeader: rechargeDetailHeader,
            },
            {
                show: false,
                label: t('stats.business.rechargeSkin'),
                prop: 'recharge_skin',
                align: 'center',
                operator: false,
                sortable: 'custom',
                formatter: (_r, _c, v) => money(v),
                renderHeader: rechargeDetailHeader,
            },
            { label: t('stats.business.rechargeAdmin'), prop: 'recharge_admin', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            // 余额 / 库存为区间最后一天快照，未固化时为空
            { label: t('stats.business.balanceEnd'), prop: 'balance_end', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.business.inventoryEnd'), prop: 'inventory_end', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => money(v) },
            { label: t('stats.business.pickupAmount'), prop: 'pickup_amount', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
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

// 合计行：首列「合计」，其余按后端总计行取值格式化
const summaryMethod = ({ columns }: { columns: { property?: string }[] }) => {
    return columns.map((col, index) => {
        if (index === 0) return t('stats.business.totalLabel')
        const prop = col.property ?? ''
        const v = summaryRow.value[prop]
        if (v === undefined || v === null) return ''
        switch (colKinds[prop]) {
            case 'rate':
                return rate(v)
            case 'money':
                return money(v)
            case 'int':
                return String(Math.round(Number(v)))
            default:
                return ''
        }
    })
}

const onExport = () => {
    exporting.value = true
    exportReportCSV('/admin/stats/business/export', buildReportExportBody(tableManager), 'business_daily').finally(() => {
        exporting.value = false
    })
}

// 公司 → 业务部门 → 业务员 严格级联（伪字段为默认字段名，无需显式指定）
const cascade = usePromotionCascade(tableManager)

onMounted(() => {
    tableManager.table.ref = tableRef.value
    tableManager.initCtx()
    tableManager.getData()
})
</script>

<style scoped lang="scss">
:deep(.recharge-detail-header) {
    display: inline-flex;
    align-items: center;
    gap: 2px;
}
:deep(.recharge-detail-arrow) {
    cursor: pointer;
    transition: transform 0.2s;
    // 展开/收起箭头置灰，作为次级操作标识
    color: var(--el-text-color-secondary);
    &.expanded {
        transform: rotate(180deg);
    }
}
// 展开显示的细分列表头置灰
:deep(.recharge-detail-label) {
    color: var(--el-text-color-secondary);
}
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
