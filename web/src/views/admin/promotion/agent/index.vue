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
    api: new TableManagerAPI('/admin/promotion/agent/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
            { label: 'ID', prop: 'id', align: 'center', operator: 'BETWEEN', width: 70, sortable: 'custom' },
            { label: t('promotion.agent.userId'), prop: 'user_id', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            {
                label: t('promotion.agent.code'),
                prop: 'code',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            { label: t('promotion.agent.balance'), prop: 'balance', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.agent.totalAmount'), prop: 'total_amount', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.agent.score'), prop: 'score', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.agent.level'), prop: 'level', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.agent.totalRecharge'), prop: 'total_recharge', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.agent.totalCount'), prop: 'total_count', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('common.status'), prop: 'status', align: 'center', operator: 'eq', render: 'switch', width: 80, sortable: 'custom' },
            {
                label: t('common.createdAt'),
                prop: 'created_at',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                width: 160,
                sortable: 'custom',
                comSearchRender: 'datetime',
            },
            { label: t('common.operate'), align: 'center', width: 100, fixed: 'right', render: 'buttons', buttons: optButtons, operator: false },
        ],
        filter: {
            sort: 'id',
            order: 'desc',
        },
        dblClickNotEditColumn: ['status'],
    },
    form: {
        defaultItems: {
            balance: 0.0,
            total_amount: 0.0,
            total_recharge: 0.0,
            status: 1,
        },
    },
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
