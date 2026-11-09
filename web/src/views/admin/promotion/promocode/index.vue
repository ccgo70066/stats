<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'add', 'edit', 'delete', 'comSearch', 'quickSearch', 'columnDisplay']"
        />
        <Table ref="tableRef" :manager="tableManager" />

        <DialogForm :manager="tableManager" v-model:form-items="tableManager.form.items!" />
    </div>
</template>

<script setup lang="ts">
import { TableManagerAPI } from '@/api/table'
import { getDefaultOptButtons } from '@/components/table/index'
import TableHeader from '@/components/table/header/index.vue'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { usePromotionCascade } from '@/hooks/usePromotionCascade'
import { ElMessage } from 'element-plus'
import { onMounted, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import DialogForm from './dialogForm.vue'

const { t } = useI18n()
const tableRef = useTemplateRef('tableRef')

// 已有使用次数的促销码不允许删除（服务端同样拦截），此处给出置灰与提示
const isUsed = (row?: TableRow) => Number(row?.use_count ?? 0) > 0

// 操作列默认按钮（编辑/删除），删除按钮按行置灰
const optButtons = getDefaultOptButtons(['edit', 'delete'])
optButtons.forEach((btn) => {
    if (btn.name === 'delete') {
        btn.disabled = (row: TableRow) => isUsed(row)
    }
})

// 类型字典：1=比例（受 promocode_max_limit 封顶），2=固定（金额）
const typeDict: Record<string, string> = {
    1: t('promotion.promocode.typeRatio'),
    2: t('promotion.promocode.typeFixed'),
}

// 状态字典：1=启用，0=禁用
const statusDict: Record<string, string> = {
    0: t('promotion.promocode.statusDisabled'),
    1: t('promotion.promocode.statusEnabled'),
}

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/promotion/promocode/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
            { label: 'ID', prop: 'id', align: 'center', operator: false, width: 70, sortable: 'custom' },
            {
                label: t('promotion.promocode.code'),
                prop: 'code',
                align: 'center',
                operator: 'ILIKE',
                quickSearch: true,
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.promocode.userId'),
                prop: 'user_id',
                align: 'center',
                operator: 'ILIKE',
                width: 110,
                sortable: 'custom',
                quickSearch: true,
            },
            {
                label: t('promotion.promocode.nickname'),
                prop: 'nickname',
                align: 'center',
                operator: false,
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.promocode.type'),
                prop: 'type',
                align: 'center',
                operator: 'eq',
                render: 'tag',
                dict: typeDict,
                custom: { 1: 'warning', 2: 'success' },
                width: 90,
            },
            { label: t('promotion.promocode.value'), prop: 'value', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.promocode.useCount'), prop: 'use_count', align: 'center', operator: false, sortable: 'custom', width: 100 },
            { label: t('promotion.promocode.totalAmount'), prop: 'total_amount', align: 'center', operator: false, sortable: 'custom' },
            // 业务员 / 业务部门 / 公司 由服务层跨库补全，仅展示；筛选交由下方隐藏列（远程下拉）完成
            {
                label: t('promotion.promocode.channelName'),
                prop: 'channel_name',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.promocode.promoterName'),
                prop: 'promoter_name',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.promocode.companyName'),
                prop: 'company_name',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            // 公司 → 业务部门 → 业务员 筛选专用隐藏列，严格级联；后端将这三个伪字段解析为业务员编码集合，
            // 并与数据权限白名单取交集（与用户列表 / 充值记录口径一致）
            {
                show: false,
                columnDisplayControl: false,
                label: t('promotion.promocode.companyName'),
                prop: 'company_id',
                operator: 'eq',
                get comSearchHidden() {
                    return cascade.companyHidden.value
                },
                comSearchRender: 'remoteSelect',
                comSearchRemote: {
                    remoteURL: '/admin/promotion/company/options',
                    pk: 'id',
                    field: 'name',
                    get disabled() {
                        return cascade.companyDisabled.value
                    },
                },
            },
            {
                show: false,
                columnDisplayControl: false,
                label: t('promotion.promocode.promoterName'),
                prop: 'promoter_id',
                operator: 'eq',
                get comSearchHidden() {
                    return cascade.promoterHidden.value
                },
                comSearchRender: 'remoteSelect',
                comSearchRemote: {
                    remoteURL: '/admin/promotion/promoter/options',
                    pk: 'id',
                    field: 'name',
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
                columnDisplayControl: false,
                label: t('promotion.promocode.channelName'),
                prop: 'channel_id',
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
                label: t('common.status'),
                prop: 'status',
                align: 'center',
                operator: 'eq',
                render: 'tag',
                dict: statusDict,
                custom: { 0: 'danger', 1: 'success' },
                width: 80,
            },
            {
                label: t('common.createdAt'),
                prop: 'create_time',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                comSearchRender: 'datetime',
                sortable: 'custom',
                width: 160,
            },
            {
                label: t('common.operate'),
                align: 'center',
                width: 160,
                fixed: 'right',
                render: 'buttons',
                buttons: optButtons,
                operator: false,
                // 被置灰的行内删除按钮提示不能删除的原因，其余按钮沿用各自 title
                customRenderAttr: {
                    tooltip: ({ row, cellValue }: TableContextData) => ({
                        content: cellValue?.name === 'delete' && isUsed(row) ? t('promotion.promocode.usedDeleteTip') : cellValue?.title,
                    }),
                },
            },
        ],
        filter: {
            sort: 'create_time',
            order: 'desc',
        },
        dblClickNotEditColumn: ['all'],
    },
    form: {
        defaultItems: {
            type: 1,
            status: 1,
            value: 0,
        },
    },
    before: {
        // 表头批量删除前置拦截：待删主键中存在已使用促销码时提示并阻止请求（行内删除已由按钮置灰拦截）
        delete: ({ pks }: { pks: string[] }) => {
            const targets = pks.map((pk) => String(pk))
            const pkField = tableManager.table.pk ?? 'id'
            const used = (tableManager.table.data ?? []).filter((row) => targets.includes(String(row[pkField])) && isUsed(row))
            if (used.length) {
                ElMessage.warning(t('promotion.promocode.usedDeleteTip'))
                return false
            }
        },
    },
})

// 公司 → 业务部门 → 业务员 严格级联（列配置中的 remoteWheres/disabled getter 引用本实例，渲染时才求值）
const cascade = usePromotionCascade(tableManager)

onMounted(() => {
    tableManager.table.ref = tableRef.value
    tableManager.initCtx()
    tableManager.getData()
})
</script>

<style scoped lang="scss"></style>
