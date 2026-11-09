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
            { label: 'ID', prop: 'id', align: 'center', operator: false, width: 70, sortable: 'custom' },
            { label: t('stats.agent.agentId'), prop: 'agent_id', align: 'center', operator: false, render: 'tags', width: 100 },
            // 代理表以 code 记录所属业务员，名称筛选经归属关联下发子查询，无需额外授予代理列表权限
            {
                label: t('stats.agent.agentCode'),
                prop: 'promotion_agent.code',
                align: 'center',
                operator: 'ILIKE',
                render: 'tags',
                quickSearch: true,
                showOverflowTooltip: true,
            },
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
            // 以下指标列仅作展示与排序，不提供查询条件（operator: false 从公共搜索中剔除）
            { label: t('stats.agent.shareRate'), prop: 'share_rate', align: 'center', operator: false, sortable: 'custom' },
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
    },
})

// 公司 → 业务部门 严格级联（筛选字段为关联字段，字段名与默认伪字段不同需显式指定）
// 本页无业务员筛选字段（代理以 code 即业务员编码归属），不按身份锁定/隐藏第三级，可见范围由后端数据权限收口
const cascade = usePromotionCascade(tableManager, {
    company: 'promotion_agent.company_id',
    promoter: 'promotion_agent.promoter_id',
    lockChannelId: false,
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
