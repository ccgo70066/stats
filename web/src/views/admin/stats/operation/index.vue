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
    api: new TableManagerAPI('/admin/stats/operation/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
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
            { label: t('common.operate'), align: 'center', width: 100, fixed: 'right', render: 'buttons', buttons: optButtons, operator: false },
        ],
        filter: {
            sort: 'id',
            order: 'desc',
        },
    },
    form: {
        defaultItems: {
            amount: 0.0,
        },
    },
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
