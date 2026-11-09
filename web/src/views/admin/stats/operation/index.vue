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
    api: new TableManagerAPI('/admin/stats/operation/'),
    table: {
        // 合计行无单一主键，日期分组键行行唯一，用日期作为行键
        pk: 'date',
        column: [
            // 公司 / 业务部门 / 业务员仅作公共搜索条件（筛选专用隐藏列，远程下拉严格级联：先选公司再选业务部门再选业务员）：
            // 后端按条件过滤明细后再按日合计，经关联字段 promotion_channel.* 下发子查询，与数据权限口径天然取交集
            {
                show: false,
                label: t('stats.operation.companyName'),
                prop: 'promotion_channel.company_id',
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
                    // 绑定公司/业务部门的账号锁定公司为本司：字段隐藏，锁定值由级联 hook 自动回填并在清空时还原
                    get disabled() {
                        return cascade.companyDisabled.value
                    },
                },
            },
            {
                show: false,
                label: t('stats.operation.promoterName'),
                prop: 'promotion_channel.promoter_id',
                operator: 'eq',
                // 绑定业务部门的账号隐藏业务部门筛选（锁定为自身的值仍由级联 hook 保留在查询条件中）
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
            {
                show: false,
                label: t('stats.operation.promotionChannelName'),
                prop: 'promotion_channel.id',
                operator: 'eq',
                comSearchRender: 'remoteSelect',
                // 绑定业务员的账号隐藏业务员筛选（锁定为自身的值仍由级联 hook 保留在查询条件中）
                get comSearchHidden() {
                    return cascade.channelHidden.value
                },
                comSearchRemote: {
                    remoteURL: '/admin/promotion/channel/options',
                    pk: 'id',
                    field: 'name',
                    get remoteWheres() {
                        return cascade.channelWheres.value
                    },
                    get disabled() {
                        return cascade.channelDisabled.value
                    },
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
            // 各项指标仅作展示与排序，不提供查询条件（operator: false 从公共搜索中剔除）
            { label: t('stats.operation.count'), prop: 'count', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.operation.paid'), prop: 'paid', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.operation.share'), prop: 'share', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.operation.active'), prop: 'active', align: 'center', operator: false, sortable: 'custom' },
            { label: t('stats.operation.amount'), prop: 'amount', align: 'center', operator: false, sortable: 'custom' },
        ],
        filter: {
            sort: 'date',
            order: 'desc',
        },
        // 只读合计数据，不提供增删改，禁用双击编辑
        dblClickNotEditColumn: ['all'],
    },
})

// 公司 → 业务部门 → 业务员 严格级联（筛选字段为关联字段，字段名与默认伪字段不同需显式指定）
const cascade = usePromotionCascade(tableManager, {
    company: 'promotion_channel.company_id',
    promoter: 'promotion_channel.promoter_id',
    channel: 'promotion_channel.id',
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
