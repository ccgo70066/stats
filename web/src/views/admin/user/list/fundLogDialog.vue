<template>
    <!-- 资金明细对话框 -->
    <el-drawer
        class="ag-operate-dialog"
        :close-on-click-modal="false"
        :model-value="manager.form.operate == 'fundlog'"
        @close="manager.toggleForm"
        size="70%"
    >
        <template #header>
            <div class="title">{{ t('user.list.fundLog') }}</div>
        </template>
        <div class="fund-log-user">
            <span class="fund-log-user-label">{{ t('user.list.nickname') }}</span>
            <span>{{ row?.nickname }}</span>
        </div>
        <div class="fund-log-table">
            <TableHeader
                :manager="fundLogManager"
                v-model:com-search="fundLogManager.comSearch"
                :buttons="['refresh', 'comSearch', 'quickSearch', 'columnDisplay']"
            />
            <Table ref="tableRef" :manager="fundLogManager" />
        </div>
    </el-drawer>
</template>

<script setup lang="ts">
import { UserFundLogAPI } from '@/api/admin/user'
import TableHeader from '@/components/table/header/index.vue'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'

interface Props {
    manager: TableManagerInstance
}

const props = defineProps<Props>()

const { t } = useI18n()
const tableRef = useTemplateRef('tableRef')

// 被查看的用户行数据，由列表页在打开弹窗时写入表单扩展数据
const row = computed(() => props.manager.form.extend!['fundlog'] as TableRow | undefined)

// 变动类型字典：1=增加,0=减少
const cateDict: Record<string, string> = {
    0: t('user.list.cateDecrease'),
    1: t('user.list.cateIncrease'),
}

// 变动来源字典
const fromDict: Record<string, string> = {
    10: t('user.list.fromRecharge'),
    11: t('user.list.fromInvite'),
    12: t('user.list.fromDecompose'),
    14: t('user.list.fromOfficial'),
    18: t('user.list.fromPromoCode'),
    20: t('user.list.fromBox'),
    22: t('user.list.fromBattle'),
    23: t('user.list.fromRoll'),
    25: t('user.list.fromOfficialPunishment'),
    31: t('user.list.fromBattleBack'),
}

// 明细按用户 ID 请求，用户 ID 由弹窗打开时写入请求实例
const fundLogApi = new UserFundLogAPI()

const fundLogManager = useTableManager({
    api: fundLogApi,
    table: {
        column: [
            { label: 'ID', prop: 'id', align: 'center', operator: 'BETWEEN', width: 90, sortable: 'custom' },
            {
                label: t('user.list.cate'),
                prop: 'cate',
                align: 'center',
                operator: 'eq',
                render: 'tag',
                dict: cateDict,
                custom: { 0: 'danger', 1: 'success' },
            },
            // from 为 SQL 保留字，此处仅用于展示，不参与筛选
            {
                label: t('user.list.from'),
                prop: 'from',
                align: 'center',
                operator: false,
                render: 'tag',
                dict: fromDict,
            },
            { label: t('user.list.originAmount'), prop: 'origin_amount', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('user.list.changeAmount'), prop: 'change_amount', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('user.list.afterAmount'), prop: 'amount', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            {
                label: t('user.list.comment'),
                prop: 'comment',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            // { label: t('user.list.adminId'), prop: 'admin_id', align: 'center', operator: 'eq', width: 100 },
            {
                label: t('user.list.createTime'),
                prop: 'create_time',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                comSearchRender: 'datetime',
                sortable: 'custom',
                width: 160,
            },
        ],
        filter: {
            sort: 'id',
            order: 'desc',
        },
        // 明细为只读数据，禁用双击编辑
        dblClickNotEditColumn: ['all'],
    },
})

// 弹窗内容在首次打开时才挂载，故每次打开重新绑定表格 ref 并按当前用户请求数据
watch(
    () => props.manager.form.operate,
    async (operate) => {
        if (operate != 'fundlog') return
        fundLogApi.userId = row.value?.id ?? ''
        fundLogManager.table.filter = { page: 1, limit: 10, sort: 'id', order: 'desc' }
        await nextTick()
        fundLogManager.table.ref = tableRef.value
        fundLogManager.getData()
    }
)

fundLogManager.initCtx()
</script>

<style scoped lang="scss">
.fund-log-user {
    display: flex;
    align-items: center;
    margin-bottom: 14px;

    .fund-log-user-label {
        width: 90px;
        color: var(--el-text-color-secondary);
    }
}
</style>
