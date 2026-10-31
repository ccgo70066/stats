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
        // 合计行无单一主键，日期分组键行行唯一，用日期作为行键
        pk: 'date',
        column: [
            // 渠道 / 业务员仅作公共搜索条件（筛选专用隐藏列，远程下拉选择）：
            // 后端按条件过滤明细后再按日合计，选定渠道时仅合计该渠道，选定业务员时合计其名下全部渠道
            {
                show: false,
                label: t('stats.operation.promotionChannelName'),
                prop: 'promotion_channel.id',
                operator: 'IN',
                comSearchRender: 'remoteSelect',
                comSearchRemote: {
                    remoteURL: '/admin/promotion/channel/list',
                    pk: 'id',
                    field: 'name',
                    multiple: true,
                },
            },
            {
                show: false,
                label: t('stats.operation.promoterName'),
                prop: 'promotion_channel.promoter_id',
                operator: 'IN',
                comSearchRender: 'remoteSelect',
                comSearchRemote: {
                    remoteURL: '/admin/promotion/promoter/list',
                    pk: 'id',
                    field: 'name',
                    multiple: true,
                },
            },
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
            sort: 'date',
            order: 'desc',
        },
        // 只读合计数据，不提供增删改，禁用双击编辑
        dblClickNotEditColumn: ['all'],
    },
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
