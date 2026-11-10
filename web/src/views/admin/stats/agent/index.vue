<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'comSearch', 'quickSearch', 'columnDisplay']"
        />
        <Table :manager="tableManager" />
    </div>
</template>

<script setup lang="ts">
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import Table from '@/components/table/index.vue'
import { usePromotionCascade } from '@/hooks/usePromotionCascade'
import { useTableManager } from '@/hooks/useTableManager'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/stats/agent/'),
    table: {
        column: [
            { label: t('stats.agent.agentUserId'), prop: 'promotion_agent.user_id', align: 'center', operator: 'eq' },
            // 公司 / 业务部门仅作公共搜索条件（筛选专用隐藏列，远程下拉严格级联：先选公司再选业务部门）：
            // 经关联字段 promotion_agent.* 下发子查询，与数据权限口径天然取交集
            {
                show: false,
                label: t('stats.agent.companyName'),
                prop: 'promotion_agent.company_id',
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
                    get disabled() {
                        return cascade.companyDisabled.value
                    },
                },
            },
            {
                show: false,
                label: t('stats.agent.promoterName'),
                prop: 'promotion_agent.promoter_id',
                operator: 'eq',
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
            // 所属业务员（原所属渠道）：展示列取后端嵌套预加载的业务员名称，筛选由下方隐藏的 code 列承担；
            // 代理以 code（业务员编码）归属业务员，后端预加载 PromotionAgent.PromotionChannel 后沿其取 name，仅展示不查询
            {
                label: t('stats.agent.agentCode'),
                prop: 'promotion_agent.promotion_channel.name',
                align: 'center',
                operator: false,
                render: 'tags',
                showOverflowTooltip: true,
            },
            // 业务员编码列（筛选专用隐藏列）：下拉选择并与公司 / 业务部门三级联动，选项按角色数据权限收窄；
            // 查询与快速搜索仍按 code 下发，与数据权限口径天然一致；
            // 紧置于公司 / 部门之后，使三个联动字段在查询区相邻
            {
                show: false,
                label: t('stats.agent.agentCode'),
                prop: 'promotion_agent.code',
                operator: 'eq',
                quickSearch: true,
                get comSearchHidden() {
                    return cascade.channelHidden.value
                },
                comSearchRender: 'remoteSelect',
                comSearchRemote: {
                    // 业务员下拉以 code（业务员编码）为绑定值、name 为显示值，随已选业务部门收窄
                    remoteURL: '/admin/promotion/channel/options',
                    pk: 'code',
                    field: 'name',
                    get remoteWheres() {
                        return cascade.channelWheres.value
                    },
                    get disabled() {
                        return cascade.channelDisabled.value
                    },
                },
            },
            // 代理用户ID：代理绑定用户（promotion_agent.user_id），非统计行 agent_id 自增主键；单个精确查询（eq）
            // 分成比例范围查询（BETWEEN），置于日期之前
            {
                label: t('stats.agent.date'),
                prop: 'date',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                width: 120,
                sortable: 'custom',
                comSearchRender: 'date',
                custom: { format: 'YYYY-MM-DD' },
            },
            { label: t('stats.agent.shareRate'), prop: 'share_rate', align: 'center', operator: false, sortable: 'custom' },
            // 以下指标列仅作展示与排序，不提供查询条件（operator: false 从公共搜索中剔除）
            { label: t('stats.agent.totalAmount'), prop: 'total_amount', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.agent.amount'), prop: 'amount', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.agent.todayRecharge'), prop: 'today_recharge', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.agent.yesterdayRecharge'), prop: 'yesterday_recharge', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.agent.count'), prop: 'count', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.agent.todayCount'), prop: 'today_count', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.agent.yesterdayCount'), prop: 'yesterday_count', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.agent.monthCount'), prop: 'month_count', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.agent.lastMonthCount'), prop: 'last_month_count', align: 'center', operator: false, sortable: 'custom' },
        ],
        filter: {
            sort: 'id',
            order: 'desc',
        },
        dblClickNotEditColumn: ['all'],
    },
})

// 公司 → 业务部门 → 业务员 严格级联（筛选字段为关联字段，字段名与默认伪字段不同需显式指定）
// 代理以 code（业务员编码）归属业务员，故第三级字段指向 promotion_agent.code 并声明其值为业务员编码（绑定业务员账号据此锁定）
const cascade = usePromotionCascade(tableManager, {
    company: 'promotion_agent.company_id',
    promoter: 'promotion_agent.promoter_id',
    channel: 'promotion_agent.code',
    channelValueIsCode: true,
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
