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
    api: new TableManagerAPI('/admin/promotion/level/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
            { label: 'ID', prop: 'id', align: 'center', operator: false, width: 70, sortable: 'custom' },
            {
                label: t('promotion.level.name'),
                prop: 'name',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            { label: t('promotion.level.level'), prop: 'level', align: 'center', operator: false, sortable: 'custom' },
            { label: t('promotion.level.score'), prop: 'score', align: 'center', operator: false, sortable: 'custom' },
            { label: t('promotion.level.giveRate'), prop: 'give_rate', align: 'center', operator: false, sortable: 'custom' },
            { label: t('common.status'), prop: 'status', align: 'center', operator: 'eq', render: 'switch', width: 80, sortable: 'custom' },
            {
                label: t('common.createdAt'),
                prop: 'created_at',
                align: 'center',
                operator: false,
                render: 'datetime',
                width: 160,
                sortable: 'custom',
                comSearchRender: 'datetime',
            },
            { label: t('common.operate'), align: 'center', width: 100, fixed: 'right', render: 'buttons', buttons: optButtons, operator: false },
        ],
        filter: {
            sort: 'level',
            order: 'asc',
        },
        dblClickNotEditColumn: ['status'],
        // 等级数据量小，进入页面不自动展开公共搜索表单，需要时由表头按钮切换
        showComSearch: false,
    },
    form: {
        defaultItems: {
            score: 0.0,
            give_rate: 0.0,
            status: true,
        },
    },
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
