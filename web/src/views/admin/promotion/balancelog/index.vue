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
    api: new TableManagerAPI('/admin/promotion/balancelog/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
            { label: 'ID', prop: 'id', align: 'center', operator: 'BETWEEN', width: 70, sortable: 'custom' },
            {
                label: t('promotion.balancelog.channelId'),
                prop: 'channel_id',
                align: 'center',
                operator: 'ILIKE',
                render: 'tags',
                width: 100,
                comSearchRender: 'string',
            },
            {
                label: t('promotion.balancelog.promotionChannelName'),
                prop: 'promotion_channel.name',
                align: 'center',
                operator: 'ILIKE',
                render: 'tags',
            },
            { label: t('promotion.balancelog.amount'), prop: 'amount', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.balancelog.before'), prop: 'before', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.balancelog.after'), prop: 'after', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            {
                label: t('promotion.balancelog.memo'),
                prop: 'memo',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.balancelog.adminId'),
                prop: 'admin_id',
                align: 'center',
                operator: 'ILIKE',
                render: 'tags',
                width: 100,
                comSearchRender: 'string',
            },
            { label: t('promotion.balancelog.adminUsername'), prop: 'admin.username', align: 'center', operator: 'ILIKE', render: 'tags' },
            {
                label: t('promotion.balancelog.created_at'),
                prop: 'created_at',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                comSearchRender: 'datetime',
                sortable: 'custom',
                width: 160,
            },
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
            before: 0.0,
            after: 0.0,
        },
    },
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
