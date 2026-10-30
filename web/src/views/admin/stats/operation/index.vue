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
    api: new TableManagerAPI('/admin/stats/operation/'),
    table: {
        column: [
            { label: 'ID', prop: 'id', align: 'center', operator: 'BETWEEN', width: 70, sortable: 'custom' },
            {
                label: t('stats.operation.channelId'),
                prop: 'channel_id',
                align: 'center',
                operator: 'ILIKE',
                render: 'tags',
                width: 100,
                comSearchRender: 'string',
            },
            { label: t('stats.operation.promotionChannelName'), prop: 'promotion_channel.name', align: 'center', operator: 'ILIKE', render: 'tags' },
            {
                label: t('stats.operation.date'),
                prop: 'date',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                width: 120,
                sortable: 'custom',
                comSearchRender: 'date',
                custom: { format: 'YYYY-MM-DD' },
            },
            { label: t('stats.operation.count'), prop: 'count', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.operation.paid'), prop: 'paid', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.operation.share'), prop: 'share', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.operation.active'), prop: 'active', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('stats.operation.amount'), prop: 'amount', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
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
