<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'add', 'edit', 'delete', 'comSearch', 'quickSearch', 'columnDisplay']"
        />
        <Table :manager="tableManager" />

        <DialogForm :manager="tableManager" v-model:form-items="tableManager.form.items!" />
    </div>
</template>

<script setup lang="ts">
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import { getDefaultOptButtons } from '@/components/table/index'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { useI18n } from 'vue-i18n'
import DialogForm from './dialogForm.vue'

const { t } = useI18n()
const optButtons = getDefaultOptButtons(['edit', 'delete'])

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/stats/promotion/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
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
            { label: t('common.operate'), align: 'center', width: 100, fixed: 'right', render: 'buttons', buttons: optButtons, operator: false },
        ],
        filter: {
            sort: 'id',
            order: 'desc',
        },
    },
    form: {
        defaultItems: {
            share_rate: 0.0,
            total_amount: 0.0,
            amount: 0.0,
            today_recharge: 0.0,
            yesterday_recharge: 0.0,
        },
    },
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
