<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'add', 'edit', 'delete', 'rowExpansion', 'comSearch', 'quickSearch', 'columnDisplay']"
        />

        <!-- 设置合适的 max-height 实现隐藏布局主体部分本身的滚动条，这样就可以监听表格的 @scroll 了 -->
        <!-- max-height = 100vh - (当前布局顶栏高度 + 表头栏高度 + 表格上边距 + 预留的底部下边距) -->
        <Table
            ref="tableRef"
            :pagination="false"
            :manager="tableManager"
            :max-height="`calc(-${adminLayoutHeaderBarHeight[config.layout.mode as keyof typeof adminLayoutHeaderBarHeight] + 75 + 16}px + 100vh)`"
            @scroll="onScroll"
            @expand-change="onExpandChange"
        />

        <DialogForm :manager="tableManager" v-model:form-items="tableManager.form.items!" />
    </div>
</template>

<script setup lang="ts">
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import { getDefaultOptButtons } from '@/components/table/index'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { usePromotionCascade } from '@/hooks/usePromotionCascade'
import { useConfig } from '@/stores/config'
import { adminLayoutHeaderBarHeight } from '@/utils/layout'
import { cloneDeep, debounce } from 'lodash-es'
import { nextTick, onMounted, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import DialogForm from './dialogForm.vue'

const { t } = useI18n()
const config = useConfig()
const optButtons = getDefaultOptButtons(['edit', 'delete'])
const tableRef = useTemplateRef('tableRef')

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/promotion/promoter/'),
    table: {
        expandAll: true,
        column: [
            { type: 'selection', align: 'center', operator: false },
            {
                label: t('promotion.promoter.name'),
                prop: 'name',
                align: 'left',
                width: 280,
                operator: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            // ID 不再单设输入框，业务部门的下拉即一个精确（eq）查询，故本列只展示不参与搜索
            { label: 'ID', prop: 'id', align: 'center', operator: false, width: 70 },
            // 公司 / 业务部门 筛选专用隐藏列，严格级联：先选公司才能选业务部门（绑定公司、业务部门的账号由 hook 锁定）
            {
                show: false,
                columnDisplayControl: false,
                label: t('promotion.promoter.companyId'),
                prop: 'company_id',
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
                    get disabled() {
                        return cascade.companyDisabled.value
                    },
                },
            },
            {
                show: false,
                columnDisplayControl: false,
                label: t('promotion.promoter.promoterName'),
                prop: 'id',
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
                label: t('promotion.promoter.promotionCompanyName'),
                prop: 'promotion_company.name',
                align: 'center',
                operator: false,
                render: 'tags',
            },
            { label: t('promotion.promoter.adminUsername'), prop: 'admin.username', align: 'center', operator: false, render: 'tags' },
            { label: t('common.weigh'), prop: 'weigh', align: 'center', operator: false, width: 80 },
            { label: t('common.status'), prop: 'status', align: 'center', operator: 'eq', render: 'switch', width: 80 },
            {
                label: t('common.createdAt'),
                prop: 'created_at',
                align: 'center',
                operator: false,
                render: 'datetime',
                width: 160,
                sortable: 'custom',
            },
            { label: t('common.operate'), align: 'center', width: 140, fixed: 'right', render: 'buttons', buttons: optButtons, operator: false },
        ],
        filter: {
            sort: 'weigh',
            order: 'desc',
            // 树形模式不分页，传递足够大的 limit 避免后端默认分页截断树数据
            limit: 10000,
        },
        dblClickNotEditColumn: ['status'],
    },
    form: {
        defaultItems: {
            status: true,
        },
    },
})

onMounted(() => {
    tableManager.table.ref = tableRef.value
    tableManager.initCtx()
    tableManager.getData()
})

// 公司 → 业务部门 下拉级联（列配置中的 remoteWheres/disabled getter 引用本实例，渲染时才求值）
// 本页业务部门的筛选字段即自身主键 id，故将 promoter 指向 id，绑定业务部门 / 业务员的账号可直接锁定为自身
// 本页无业务员筛选字段，第三级不参与身份锁定（hook 默认会向 channel_id 回填业务员 ID）
const cascade = usePromotionCascade(tableManager, { company: 'company_id', promoter: 'id', lockChannelId: false })

// ========================== 以下为表格状态内存缓存功能 ==========================

/**
 * 内存缓存表格的一些状态数据，供数据刷新后恢复
 */
const sessionStateDefault = {
    expanded: [] as any[],
    scrollTop: 0,
    scrollLeft: 0,
    expandAll: true,
}
let sessionState = sessionStateDefault

/**
 * 记录表格行展开状态
 */
const onExpandChange = (row: any, expanded: boolean) => {
    if (expanded) {
        sessionState.expanded.push(row)
    } else {
        sessionState.expanded = sessionState.expanded.filter((item: any) => item.id !== row.id)
    }
}

/**
 * 记录表格滚动条位置
 */
const onScroll = debounce(({ scrollLeft, scrollTop }: { scrollLeft: number; scrollTop: number }) => {
    sessionState.scrollTop = scrollTop
    sessionState.scrollLeft = scrollLeft
}, 500)

/**
 * 记录表格行展开折叠状态
 */
const onUnfoldAll = (state: boolean) => {
    sessionState.expandAll = state
}

/**
 * 恢复已记录的表格状态
 */
const restoreState = () => {
    nextTick(() => {
        const sessionStateTemp = sessionState

        // 重置 sessionState 为默认值，恢复缓存的记录时将自动重设
        sessionState = cloneDeep(sessionStateDefault)

        for (const key in sessionStateTemp.expanded) {
            tableRef.value?.getElTableRef()?.toggleRowExpansion(sessionStateTemp.expanded[key], true)
        }
        nextTick(() => {
            if (sessionStateTemp.scrollTop || sessionStateTemp.scrollLeft) {
                tableRef.value?.getElTableRef()?.scrollTo({ top: sessionStateTemp.scrollTop || 0, left: sessionStateTemp.scrollLeft || 0 })
            }

            /**
             * expandAll 为 “是否默认展开所有行”
             * 此处表格数据已渲染，仅做顶部按钮状态标记用，不会实际上的执行展开折叠操作
             * 展开全部行之后，再只对某一行进行折叠时，expandAll 不会改变，所以此处并不根据 expandAll 值执行折叠展开所有行的操作
             */
            tableManager.table.expandAll = sessionStateTemp.expandAll
            onUnfoldAll(sessionStateTemp.expandAll)
        })
    })
}

tableManager.opts.before!.getData = () => {
    // 快速搜索时强制展开全部；其余情况保留当前展开状态（默认为全部展开，用户手动折叠后保持折叠）
    if (tableManager.table.filter!.quickSearchKeywords) {
        tableManager.table.expandAll = true
    }
}

// 表格顶部按钮事件触发后的钩子
tableManager.opts.after!.tableEvent = ({ event, data }) => {
    if (event == 'toggle-expansion') {
        onUnfoldAll(data.expanded)
    }
}

// 获取到表格数据后的钩子
tableManager.opts.after!.getData = () => {
    restoreState()
}
</script>

<style scoped lang="scss"></style>
