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
        <Table ref="tableRef" :manager="tableManager" show-summary :summary-method="summaryMethod" scrollbar-always-on />

        <el-dialog v-model="detailVisible" :title="detail.title" width="360px" align-center>
            <el-descriptions :column="1" border>
                <el-descriptions-item v-for="it in detail.rows" :key="it.label" :label="it.label">{{ it.value }}</el-descriptions-item>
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

// 跨用户总计行（人数金额求和、快照取末日），盈亏为 null 时置空
const summaryRow = ref<AnyObj>({})
const exporting = ref(false)

// 金额为 0 显示为 -，null/undefined（未固化）留空
const money = (v: any) => (v === null || v === undefined ? '' : Number(v) === 0 ? '-' : Number(v).toFixed(2))

// 用户类型展示：主播 / 用户代理（is_agent）/ 用户，与后端 userReportTypeLabel 同口径
const typeLabel = (row: TableRow) => (row.user_type === 2 ? t('stats.userreport.typeAnchor') : row.is_agent === 1 ? t('stats.userreport.typeAgent') : t('stats.userreport.typeNormal'))

// 合计行需金额格式的列（父列 recharge_amount / welfare_total 走链接渲染，明细列已移除不再单列）
const moneyCols = ['recharge_amount', 'recharge_admin', 'welfare_total', 'inventory_end', 'balance_end', 'pickup_amount', 'profit_loss']

// 父列 → 拆分明细：渠道充值金额拆数字币/信用卡/饰品，福利金额拆 5 项；明细列不单列展示，点击父列数值弹窗查看
const detailMap: Record<string, { label: string; children: { prop: string; label: string }[] }> = {
    recharge_amount: {
        label: t('stats.userreport.rechargeAmount'),
        children: [
            { prop: 'recharge_coin', label: t('stats.userreport.rechargeCoin') },
            { prop: 'recharge_card', label: t('stats.userreport.rechargeCard') },
            { prop: 'recharge_skin', label: t('stats.userreport.rechargeSkin') },
        ],
    },
    welfare_total: {
        label: t('stats.userreport.welfareTotal'),
        children: [
            { prop: 'welfare_free_box', label: t('stats.userreport.welfareFreeBox') },
            { prop: 'welfare_roll', label: t('stats.userreport.welfareRoll') },
            { prop: 'welfare_admin_grant', label: t('stats.userreport.welfareGrant') },
            { prop: 'recharge_bonus_promo', label: t('stats.userreport.bonusPromo') },
            { prop: 'recharge_bonus_method', label: t('stats.userreport.bonusMethod') },
        ],
    },
}

const detailVisible = ref(false)
const detail = ref<{ title: string; rows: { label: string; value: string }[] }>({ title: '', rows: [] })

const openDetail = (prop: string, source: AnyObj) => {
    const cfg = detailMap[prop]
    if (!cfg) return
    const rows: { label: string; value: string }[] = []
    if (source.date) rows.push({ label: t('stats.userreport.date'), value: String(source.date) })
    rows.push({ label: cfg.label, value: money(source[prop]) })
    for (const c of cfg.children) rows.push({ label: c.label, value: money(source[c.prop]) })
    detail.value = { title: cfg.label, rows }
    detailVisible.value = true
}

// 父列数值渲染为可点击 a 链接，点击弹窗查看该行拆分明细
const DetailLink = defineComponent({
    inheritAttrs: false,
    props: {
        renderColumnConfig: { type: Object, default: () => ({}) },
        renderRow: { type: Object, default: () => ({}) },
        renderValue: { default: null },
    },
    setup(props) {
        return () => h('a', { class: 'report-detail-link', onClick: () => openDetail((props.renderColumnConfig as AnyObj).prop, props.renderRow as AnyObj) }, money(props.renderValue))
    },
})

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/stats/userreport/'),
    table: {
        pk: 'user_id',
        column: [
            // 统计日期（用户×日明细，每用户每天一行），兼公共搜索 BETWEEN 过滤；与用户ID一起冻结在左侧
            {
                label: t('stats.userreport.date'),
                prop: 'date',
                align: 'center',
                operator: 'BETWEEN',
                width: 120,
                fixed: 'left',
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
                fixed: 'left',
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
                label: t('stats.userreport.country'),
                prop: 'country',
                align: 'center',
                operator: false,
                sortable: false,
                width: 110,
                showOverflowTooltip: true,
            },
            {
                label: t('stats.userreport.userType'),
                prop: 'user_type',
                align: 'center',
                // 只统计普通用户（后端固定剔主播与代理），类型列仅展示不参与筛选
                operator: false,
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
            // 渠道充值金额 / 福利金额为父列，数值渲染为可点击链接弹窗查看拆分；后台充值金额仍单列展示
            { label: t('stats.userreport.rechargeAmount'), prop: 'recharge_amount', align: 'center', operator: false, sortable: 'custom', render: 'customRender', customRender: DetailLink },
            { label: t('stats.userreport.rechargeAdmin'), prop: 'recharge_admin', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.welfareTotal'), prop: 'welfare_total', align: 'center', operator: false, sortable: false, render: 'customRender', customRender: DetailLink },
            { label: t('stats.userreport.inventoryEnd'), prop: 'inventory_end', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.balanceEnd'), prop: 'balance_end', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.pickupAmount'), prop: 'pickup_amount', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.profitLoss'), prop: 'profit_loss', align: 'center', operator: false, sortable: 'custom', formatter: (_r, _c, v) => money(v) },
            { label: t('stats.userreport.joinTime'), prop: 'join_time', align: 'center', operator: false, sortable: 'custom', width: 160 },
            { label: t('stats.userreport.loginTime'), prop: 'login_time', align: 'center', operator: false, sortable: 'custom', width: 160 },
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

// 合计行：首列「合计」；父列渲染为可点击链接（点击弹窗查看整段合计拆分），其余金额列取总计值
const summaryMethod = ({ columns }: { columns: { property?: string }[] }): any[] => {
    return columns.map((col, index) => {
        if (index === 0) return t('stats.userreport.totalLabel')
        const prop = col.property ?? ''
        if (detailMap[prop]) return h('a', { class: 'report-detail-link', onClick: () => openDetail(prop, summaryRow.value) }, money(summaryRow.value[prop]))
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
// 父列数值渲染为链接样式，提示可点击查看拆分
:deep(.report-detail-link) {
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
