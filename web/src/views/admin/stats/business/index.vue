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
        <Table ref="tableRef" :manager="tableManager" show-summary :summary-method="summaryMethod" scrollbar-always-on />

        <el-dialog v-model="rechargeVisible" :title="t('stats.business.rechargeAmount')" width="360px" align-center>
            <el-descriptions :column="1" border>
                <el-descriptions-item :label="t('stats.business.date')">{{ rechargeRow.date }}</el-descriptions-item>
                <el-descriptions-item :label="t('stats.business.rechargeAmount')">{{ money(rechargeRow.recharge_amount) }}</el-descriptions-item>
                <el-descriptions-item :label="t('stats.business.rechargeCoin')">{{ money(rechargeRow.recharge_coin) }}</el-descriptions-item>
                <el-descriptions-item :label="t('stats.business.rechargeCard')">{{ money(rechargeRow.recharge_card) }}</el-descriptions-item>
                <el-descriptions-item :label="t('stats.business.rechargeSkin')">{{ money(rechargeRow.recharge_skin) }}</el-descriptions-item>
            </el-descriptions>
        </el-dialog>
    </div>
</template>

<script setup lang="ts">
import { buildReportExportBody, exportReportCSV } from '@/api/admin/stats/report'
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import Table from '@/components/table/index.vue'
import { usePromotionCascade } from '@/hooks/usePromotionCascade'
import { useTableManager } from '@/hooks/useTableManager'
import { defineComponent, h, onMounted, ref, useTemplateRef } from 'vue'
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
    recharge_admin: 'money',
    balance_end: 'money',
    inventory_end: 'money',
    pickup_amount: 'money',
}

// 金额为 0 显示为 -，null/undefined（未固化）留空
const money = (v: any) => (v === null || v === undefined ? '' : Number(v) === 0 ? '-' : Number(v).toFixed(2))
const rate = (v: any) => (v === null || v === undefined ? '' : Number(v) === 0 ? '-' : Number(v).toFixed(2) + '%')
const int = (v: any) => (v === null || v === undefined ? '' : Number(v) === 0 ? '-' : String(Math.round(Number(v))))

// 数字币 / 信用卡 / 饰品为充值金额的拆分口径，不作为表格列展示，点击某行充值金额链接弹窗查看该行拆分
const rechargeVisible = ref(false)
const rechargeRow = ref<AnyObj>({})

const openRecharge = (row: AnyObj) => {
    rechargeRow.value = row
    rechargeVisible.value = true
}

// 充值金额单元格渲染为可点击的 a 链接，提示可点击并弹窗查看拆分
const RechargeAmountLink = defineComponent({
    inheritAttrs: false,
    props: {
        renderRow: { type: Object, default: () => ({}) },
        renderValue: { default: null },
    },
    setup(props) {
        return () => h('a', { class: 'recharge-amount-link', onClick: () => openRecharge(props.renderRow as AnyObj) }, money(props.renderValue))
    },
})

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
            { label: t('stats.business.newUsers'), prop: 'new_users', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => int(v) },
            { label: t('stats.business.newPaid'), prop: 'new_paid', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => int(v) },
            { label: t('stats.business.completeRate'), prop: 'complete_rate', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => rate(v) },
            { label: t('stats.business.payRate'), prop: 'pay_rate', align: 'center', operator: false, sortable: false, formatter: (_r, _c, v) => rate(v) },
            { label: t('stats.business.activeUsers'), prop: 'active_users', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => int(v) },
            { label: t('stats.business.rechargeUsers'), prop: 'recharge_users', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => int(v) },
            // 充值金额渲染为可点击链接，点击查看该行数字币/信用卡/饰品拆分
            {
                label: t('stats.business.rechargeAmount'),
                prop: 'recharge_amount',
                align: 'center',
                operator: false,
                sortable: 'custom',
                render: 'customRender',
                customRender: RechargeAmountLink,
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

// 合计行：首列「合计」，其余按后端总计行取值格式化；充值金额列为可点击链接（返回 VNode），故返回值放宽为 any[]
const summaryMethod = ({ columns }: { columns: { property?: string }[] }): any[] => {
    return columns.map((col, index) => {
        if (index === 0) return t('stats.business.totalLabel')
        const prop = col.property ?? ''
        const v = summaryRow.value[prop]
        if (v === undefined || v === null) return ''
        // 充值金额合计同样渲染为可点击链接，点击弹窗查看整段区间拆分（日期行为“总计”）
        if (prop === 'recharge_amount') {
            return h('a', { class: 'recharge-amount-link', onClick: () => openRecharge(summaryRow.value) }, money(v))
        }
        switch (colKinds[prop]) {
            case 'rate':
                return rate(v)
            case 'money':
                return money(v)
            case 'int':
                return int(v)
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
// 充值金额单元格渲染为链接样式，提示可点击查看拆分
:deep(.recharge-amount-link) {
    color: var(--el-color-primary);
    text-decoration: underline;
    text-underline-offset: 2px;
    cursor: pointer;
}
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
