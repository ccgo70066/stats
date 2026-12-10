<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'comSearch', 'quickSearch', 'columnDisplay']"
            :quick-search-placeholder="quickSearchPlaceholder"
        />
        <Table ref="tableRef" :manager="tableManager" show-summary :summary-method="summaryMethod" />
    </div>
</template>

<script setup lang="ts">
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import Table from '@/components/table/index.vue'
import { usePromotionCascade } from '@/hooks/usePromotionCascade'
import { useTableManager } from '@/hooks/useTableManager'
import { onMounted, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const tableRef = useTemplateRef('tableRef')

// 充值金额合计（跨分页，取自后端 summary.amount，与列表同一套筛选条件）
const totalAmount = ref(0)

// 订单状态字典：0=支付失败,1=支付成功,3=系统下单,4=渠道下单,5=已退款
// 对账口径下列表仅返回支付成功（status=1）的记录，字典保留其余项以防未来放开筛选
const statusDict: Record<string, string> = {
    0: t('user.recharge.statusFailed'),
    1: t('user.recharge.statusSuccess'),
    3: t('user.recharge.statusSysCreated'),
    4: t('user.recharge.statusChanCreated'),
    5: t('user.recharge.statusRefunded'),
}

// 下单用户类型字典：本列表口径仅放开普通用户(1)与主播(2)，其余内部账号不呈现
const userTypeDict: Record<string, string> = {
    1: t('user.recharge.userTypeNormal'),
    2: t('user.recharge.userTypeAnchor'),
}

// 补单标记字典：0=正常,1=补单,2=后台充值（奖惩中「后台充值」操作生成的补单订单）
const reorderDict: Record<string, string> = {
    0: t('user.recharge.reorderNormal'),
    1: t('user.recharge.reorderSupplement'),
    2: t('user.recharge.reorderBackend'),
}

// 参与快速搜索的列：user_id、order_no（均为业务库 aa_payx_order 的真实列）
// 其中 user_id 为整型列，后端仅在关键词为纯数字时按用户 ID 等值匹配
// 业务员名 / 业务部门名是服务层跨库补出的字段，上级裂变用户 ID 由 JOIN aa_user 取 id，均 SQL 无法下推，不参与快速搜索
const quickSearchPlaceholder = t('user.recharge.quickSearchTip')

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/user/recharge/'),
    table: {
        column: [
            {
                label: t('user.recharge.userId'),
                prop: 'user_id',
                align: 'center',
                operator: 'eq',
                width: 110,
                sortable: 'custom',
                quickSearch: true,
                // 代理用户（服务端判定 is_agent_user：aa_user.is_agent=1，与用户列表同口径）的下单用户 ID 显示为橘色
                render: 'customTemplate',
                customTemplate: (row: TableRow) =>
                    row.is_agent_user ? `<span style="color: #ff8c00">${row.user_id}</span>` : String(row.user_id ?? ''),
            },
            // 代理用户筛选：仅参与查询，命中者即下单用户 ID 显示为橘色的记录（后端按 aa_user.is_agent=1 过滤）
            {
                show: false,
                label: t('user.recharge.isAgentUser'),
                prop: 'is_agent_user',
                operator: 'eq',
                comSearchRender: 'select',
                dict: { 1: t('user.recharge.optYes'), 0: t('user.recharge.optNo') },
            },
            // 用户类型由 JOIN aa_user 取出，仅展示（SQL 可下推但口径已由服务层限定，不开放筛选）
            {
                label: t('user.recharge.userType'),
                prop: 'user_type',
                align: 'center',
                operator: false,
                sortable: false,
                width: 90,
                render: 'tag',
                dict: userTypeDict,
                custom: { 1: 'info', 2: 'success' },
            },
            {
                label: t('user.recharge.amount'),
                prop: 'amount',
                align: 'center',
                operator: 'BETWEEN',
                sortable: 'custom',
            },
            {
                label: t('user.recharge.parentUserId'),
                prop: 'parent_user_id',
                align: 'center',
                operator: false,
                sortable: false,
                width: 110,
                // 无上级时后端返回 0，展示为空
                formatter: (_row, _column, cellValue) => (cellValue ? cellValue : ''),
            },
            // 业务员 / 业务部门 仅展示，筛选交由下方隐藏列（远程下拉）完成；这两列由服务层跨库补全，不参与快速搜索
            {
                label: t('user.recharge.channelName'),
                prop: 'channel_name',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('user.recharge.promoterName'),
                prop: 'promoter_name',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            // 公司 / 业务部门 / 业务员字段 - 筛选专用（严格级联：先选公司才能选业务部门，选了业务部门才能选业务员）
            // 后端将这三个伪字段解析为业务员编码集合，并与数据权限白名单取交集（与用户列表口径一致）
            {
                show: false,
                label: t('user.recharge.companyName'),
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
                label: t('user.recharge.promoterName'),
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
                label: t('user.recharge.channelName'),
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
                label: t('user.recharge.status'),
                prop: 'status',
                align: 'center',
                operator: false,
                render: 'tag',
                dict: statusDict,
                custom: { 1: 'success' },
            },
            {
                label: t('user.recharge.isReorder'),
                prop: 'is_reorder',
                align: 'center',
                operator: 'IN',
                sortable: false,
                width: 100,
                render: 'tag',
                dict: reorderDict,
                custom: { 0: 'success', 1: 'warning', 2: 'danger' },
            },
            // 操作人昵称：仅后台充值（is_reorder=2）记录由服务层按 reorder_admin 跨库补全，其余为空
            {
                label: t('user.recharge.operatorNick'),
                prop: 'operator_nick',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('user.recharge.createdTime'),
                prop: 'created_at',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                comSearchRender: 'datetime',
                sortable: 'custom',
                width: 160,
            },
            {
                label: t('user.recharge.paidTime'),
                prop: 'paid_at',
                align: 'center',
                operator: false,
                render: 'datetime',
                sortable: 'custom',
                width: 160,
            },
            {
                label: t('user.recharge.orderNo'),
                prop: 'order_no',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
        ],
        filter: {
            sort: 'created_at',
            order: 'desc',
        },
        // 外部业务库的对账数据，只读，禁用双击编辑
        dblClickNotEditColumn: ['all'],
    },
    after: {
        // 列表加载完成后回填后端返回的充值金额合计，供合计行读取
        getData: ({ res }: any) => {
            totalAmount.value = res?.data?.data?.summary?.amount ?? 0
        },
    },
})

// 合计行：首列显示「合计」，充值金额列显示跨分页合计，其余列留空
const summaryMethod = ({ columns }: { columns: { property?: string }[] }) => {
    return columns.map((col, index) => {
        if (index === 0) return t('user.recharge.totalLabel')
        if (col.property === 'amount') return Number(totalAmount.value).toFixed(2)
        return ''
    })
}

// 公司 → 业务部门 → 业务员 严格级联（列配置中的 remoteWheres/disabled getter 引用本实例，渲染时才求值）
const cascade = usePromotionCascade(tableManager)

onMounted(() => {
    tableManager.table.ref = tableRef.value
    tableManager.initCtx()
    tableManager.getData()
})
</script>

<style scoped lang="scss">
/* 合计行置顶：el-table 无合计行位置配置，inner-wrapper 本身是 flex column，
   用 order 把 footer-wrapper 重排到表头（order 0）与表体之间 */
:deep(.el-table__footer-wrapper) {
    order: 1;
}
:deep(.el-table__body-wrapper) {
    order: 2;
}
</style>
