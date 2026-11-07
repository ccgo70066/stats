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
import { useTableManager } from '@/hooks/useTableManager'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/stats/agent/'),
    table: {
        column: [
            { label: 'ID', prop: 'id', align: 'center', operator: false, width: 70, sortable: 'custom' },
            { label: t('stats.agent.agentId'), prop: 'agent_id', align: 'center', operator: false, render: 'tags', width: 100 },
            // 代理表以 code 记录所属渠道，名称筛选经归属关联下发子查询，无需额外授予代理列表权限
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

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
