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
    api: new TableManagerAPI('/admin/stats/promotion/'),
    table: {
        column: [
            { label: 'ID', prop: 'id', align: 'center', operator: 'BETWEEN', width: 70, sortable: 'custom' },
            {
                label: t('stats.promotion.channelId'),
                prop: 'channel_id',
                align: 'center',
                operator: 'ILIKE',
                render: 'tags',
                width: 100,
                comSearchRender: 'string',
            },
            { label: t('stats.promotion.promotionChannelName'), prop: 'promotion_channel.name', align: 'center', operator: 'ILIKE', render: 'tags' },
            {
                label: t('stats.promotion.date'),
                prop: 'date',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                width: 120,
                sortable: 'custom',
                comSearchRender: 'date',
                custom: { format: 'YYYY-MM-DD' },
            },
            { label: t('stats.promotion.shareRate'), prop: 'share_rate', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.promotion.totalAmount'), prop: 'total_amount', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.promotion.amount'), prop: 'amount', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.promotion.todayRecharge'), prop: 'today_recharge', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.promotion.yesterdayRecharge'), prop: 'yesterday_recharge', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.promotion.count'), prop: 'count', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.promotion.todayCount'), prop: 'today_count', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.promotion.yesterdayCount'), prop: 'yesterday_count', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.promotion.monthCount'), prop: 'month_count', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.promotion.lastMonthCount'), prop: 'last_month_count', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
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
