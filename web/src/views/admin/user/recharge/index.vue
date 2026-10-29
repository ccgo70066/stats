<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'comSearch', 'quickSearch', 'columnDisplay']"
            :quick-search-placeholder="quickSearchPlaceholder"
        />
        <Table ref="tableRef" :manager="tableManager" />
    </div>
</template>

<script setup lang="ts">
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { onMounted, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const tableRef = useTemplateRef('tableRef')

// 订单状态字典：0=支付失败,1=支付成功,3=系统下单,4=渠道下单,5=已退款
// 对账口径下列表仅返回支付成功（status=1）的记录，字典保留其余项以防未来放开筛选
const statusDict: Record<string, string> = {
    0: t('user.recharge.statusFailed'),
    1: t('user.recharge.statusSuccess'),
    3: t('user.recharge.statusSysCreated'),
    4: t('user.recharge.statusChanCreated'),
    5: t('user.recharge.statusRefunded'),
}

// 参与快速搜索的列：user_id、order_no（均为业务库 aa_payx_order 的真实列）
// 其中 user_id 为整型列，后端仅在关键词为纯数字时按用户 ID 等值匹配
// 渠道名 / 业务员名 / 上级昵称是服务层跨库补出的字段，SQL 无法下推，不参与快速搜索
const quickSearchPlaceholder = t('user.recharge.quickSearchTip')

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/user/recharge/'),
    table: {
        column: [
            {
                label: t('user.recharge.userId'),
                prop: 'user_id',
                align: 'center',
                operator: 'eq',
                width: 110,
                sortable: 'custom',
                quickSearch: true,
            },
            // 渠道 / 业务员 仅展示，筛选交由下方隐藏列（远程下拉）完成；这两列由服务层跨库补全，不参与快速搜索
            {
                label: t('user.recharge.channelName'),
                prop: 'channel_name',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('user.recharge.promoterName'),
                prop: 'promoter_name',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            // 渠道字段 - 筛选专用
            {
                show: false,
                label: t('user.recharge.channelName'),
                prop: 'channel_id',
                operator: 'IN',
                comSearchRender: 'remoteSelect',
                comSearchRemote: {
                    remoteURL: '/admin/promotion/channel/list',
                    pk: 'id',
                    field: 'name',
                    multiple: true,
                },
            },
            // 业务员字段 - 筛选专用
            {
                show: false,
                label: t('user.recharge.promoterName'),
                prop: 'promoter_id',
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
                label: t('user.recharge.amount'),
                prop: 'amount',
                align: 'center',
                operator: 'BETWEEN',
                sortable: 'custom',
            },
            {
                label: t('user.recharge.parentNick'),
                prop: 'parent_nick',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('user.recharge.status'),
                prop: 'status',
                align: 'center',
                operator: false,
                render: 'tag',
                dict: statusDict,
                custom: { 1: 'success' },
            },
            {
                label: t('user.recharge.createdTime'),
                prop: 'created_at',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                comSearchRender: 'datetime',
                sortable: 'custom',
                width: 160,
            },
            {
                label: t('user.recharge.paidTime'),
                prop: 'paid_at',
                align: 'center',
                operator: false,
                render: 'datetime',
                sortable: 'custom',
                width: 160,
            },
            {
                label: t('user.recharge.orderNo'),
                prop: 'order_no',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
        ],
        filter: {
            sort: 'created_at',
            order: 'desc',
        },
        // 外部业务库的对账数据，只读，禁用双击编辑
        dblClickNotEditColumn: ['all'],
    },
})

onMounted(() => {
    tableManager.table.ref = tableRef.value
    tableManager.initCtx()
    tableManager.getData()
})
</script>

<style scoped lang="scss"></style>
