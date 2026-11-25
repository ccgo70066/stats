<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'comSearch', 'quickSearch', 'columnDisplay']"
            :quick-search-placeholder="quickSearchPlaceholder"
        />
        <Table ref="tableRef" :manager="tableManager" />

        <SetAnchorDialog :manager="tableManager" @refresh="tableManager.getData()" />
        <ChannelDialog :manager="tableManager" @refresh="tableManager.getData()" />
        <BalanceDialog :manager="tableManager" @refresh="tableManager.getData()" />
        <FundLogDialog :manager="tableManager" />
    </div>
</template>

<script setup lang="ts">
import { banUser } from '@/api/admin/user'
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import Table from '@/components/table/index.vue'
import { usePromotionCascade } from '@/hooks/usePromotionCascade'
import { useTableManager } from '@/hooks/useTableManager'
import { auth } from '@/utils/common'
import { cloneDeep } from 'lodash-es'
import { onMounted, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import BalanceDialog from './balanceDialog.vue'
import ChannelDialog from './channelDialog.vue'
import FundLogDialog from './fundLogDialog.vue'
import SetAnchorDialog from './setAnchorDialog.vue'

const { t } = useI18n()
const tableRef = useTemplateRef('tableRef')

// 用户类型字典：1=普通用户,2=主播,3=robot
const userTypeDict: Record<string, string> = {
    1: t('user.list.userTypeNormal'),
    2: t('user.list.userTypeAnchor'),
    3: t('user.list.userTypeRobot'),
}

// 参与快速搜索的列：id、nickname、channel_code，三者都是业务库 aa_user 的真实列
// 其中 ID 为整型列，后端仅在关键词为纯数字时按 ID 等值匹配，其余关键词自动忽略 ID 条件
// 业务员名 / 业务部门名 / 公司名是服务层从主库补出的跨库字段，SQL 无法下推，加入快速搜索只会搜不到数据
const quickSearchPlaceholder = t('user.list.quickSearchTip')

// 用户状态字典：0=已封禁,1=正常
const userStatusDict: Record<string, string> = {
    0: t('user.list.statusBanned'),
    1: t('user.list.statusNormal'),
}

// 打开自定义操作弹窗：深克隆行数据，避免弹窗内的改动影响表格
const openDialog = (operate: string, row: TableRow) => {
    if (!row) return
    tableManager.form.extend![operate] = cloneDeep(row)
    tableManager.form.operate = operate
}

// 行操作按钮：均按独立权限节点鉴权，奖惩对用户类型不做限制（任何展示在列表的用户均可操作）
// 修改业务员同样不限制用户类型，弹窗内由公司 → 业务部门 → 业务员 三级联动下拉选定目标业务员，可见范围由后端数据权限收口；
// 末尾附可选的代理下拉，仅列所选业务员名下的启用代理，选中后同步改绑该用户自身的 agent_id（不随下级级联）
// 设置主播与修改主播权限共用同一入口（同一节点鉴权），弹窗内按用户类型区分标题与说明
// 奖惩合并为单一入口，奖励 / 后台充值 / 惩罚方向在弹窗内选择，仍分别受 user/reward、user/punish 节点控制
// 其中后台充值与奖励共用 user/reward 节点与奖励接口，仅在提交时以 type 区分
const optButtons: OptButton[] = [
    {
        render: 'tip',
        name: 'update_channel',
        title: t('user.list.updateChannel'),
        text: '',
        type: 'warning',
        icon: 'lucide-arrow-left-right',
        class: 'table-row-update-channel',
        display: () => auth('update_channel'),
        click: (row: TableRow) => {
            openDialog('update_channel', row)
        },
    },
    {
        render: 'tip',
        name: 'set_anchor',
        title: t('user.list.anchorSetting'),
        text: '',
        type: 'primary',
        icon: 'lucide-mic',
        class: 'table-row-set-anchor',
        display: () => auth('set_anchor'),
        click: (row: TableRow) => {
            openDialog('set_anchor', row)
        },
    },
    {
        render: 'tip',
        name: 'balance',
        title: t('user.list.rewardPunish'),
        text: '',
        type: 'success',
        icon: 'lucide-coins',
        class: 'table-row-balance',
        display: () => auth('reward') || auth('punish'),
        click: (row: TableRow) => {
            openDialog('balance', row)
        },
    },
    {
        render: 'tip',
        name: 'fundlog',
        title: t('user.list.fundLog'),
        text: '',
        type: 'info',
        icon: 'lucide-wallet',
        class: 'table-row-fundlog',
        display: () => auth('fundlog'),
        click: (row: TableRow) => {
            openDialog('fundlog', row)
        },
    },
    {
        render: 'confirm',
        name: 'ban',
        title: t('user.list.ban'),
        text: '',
        type: 'danger',
        icon: 'lucide-ban',
        class: 'table-row-ban',
        display: () => auth('ban'),
        popconfirm: ({ row }) => ({
            title:
                row?.status == 1 ? t('user.list.banConfirm', { nickname: row?.nickname }) : t('user.list.unbanConfirm', { nickname: row?.nickname }),
            confirmButtonText: t('common.confirm'),
            cancelButtonText: t('common.cancel'),
            confirmButtonType: row?.status == 1 ? 'danger' : 'primary',
        }),
        click: (row: TableRow) => {
            banUser(row.id, row.status == 1).then(() => {
                tableManager.getData()
            })
        },
    },
]

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/user/'),
    table: {
        column: [
            {
                label: 'ID',
                prop: 'id',
                align: 'center',
                operator: 'eq',
                width: 100,
                sortable: 'custom',
                quickSearch: true,
                // 代理用户（服务端判定 is_agent_user：parent_id=0 且 agent_id>0）的 ID 显示为橘色，与下方筛选条件同口径
                render: 'customTemplate',
                customTemplate: (row: TableRow) =>
                    row.is_agent_user ? `<span style="color: #ff8c00">${row.id}</span>` : String(row.id ?? ''),
            },
            {
                label: t('user.list.nickname'),
                prop: 'nickname',
                align: 'center',
                operator: 'ILIKE',
                sortable: false,
                quickSearch: true,
                showOverflowTooltip: true,
            },
            {
                label: t('user.list.type'),
                prop: 'type',
                align: 'center',
                operator: 'eq',
                render: 'tag',
                dict: userTypeDict,
                custom: { 1: 'info', 2: 'success', 3: 'warning' },
            },
            {
                label: t('user.list.agentUserId'),
                prop: 'agent_user_id',
                align: 'center',
                operator: 'eq',
                width: 130,
            },
            // 代理用户筛选：仅参与查询，命中者即 ID 显示为橘色的用户（后端展开为 parent_id=0 且 agent_id>0）
            {
                show: false,
                label: t('user.list.isAgentUser'),
                prop: 'is_agent_user',
                operator: 'eq',
                comSearchRender: 'select',
                dict: { 1: t('user.list.optYes'), 0: t('user.list.optNo') },
            },
            // 业务员 / 业务部门 / 公司 来自主库推广数据，仅展示，筛选交由下方的隐藏列（远程下拉）完成
            // 这三列由服务层跨库补全，业务库 SQL 无法下推，故一律不参与快速搜索（quickSearch）
            { label: t('user.list.channelCode'), prop: 'channel_code', align: 'center', operator: 'ILIKE', sortable: false, quickSearch: true },
            {
                label: t('user.list.channelName'),
                prop: 'channel_name',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('user.list.promoterName'),
                prop: 'promoter_name',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            {
                label: t('user.list.companyName'),
                prop: 'company_name',
                align: 'center',
                operator: false,
                sortable: false,
                showOverflowTooltip: true,
            },
            // 公司 / 业务部门 / 业务员字段 - 筛选专用（严格级联：先选公司才能选业务部门，选了业务部门才能选业务员）
            // 后端将这三个伪字段解析为业务员编码集合，并与数据权限白名单取交集（公司解析为名下全部业务部门的业务员）
            {
                show: false,
                label: t('user.list.companyName'),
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
                    // 绑定公司/业务部门的账号锁定公司为本司：字段隐藏，锁定值由级联 hook 自动回填并在清空时还原
                    get disabled() {
                        return cascade.companyDisabled.value
                    },
                },
            },
            {
                show: false,
                label: t('user.list.promoterName'),
                prop: 'promoter_id',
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
                label: t('user.list.channelName'),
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
            // 历史总充值、余额仅展示，不再参与查询
            { label: t('user.list.totalRecharge'), prop: 'total_recharge', align: 'center', operator: false, sortable: 'custom' },
            { label: t('user.list.balance'), prop: 'balance', align: 'center', operator: false, sortable: 'custom' },
            // 取回金额 = 已取回 + 取回中，服务层联查直接下推，仅展示
            { label: t('user.list.recoveryAmount'), prop: 'recovery_total', align: 'center', operator: false, sortable: false },
            {
                label: t('common.status'),
                prop: 'status',
                align: 'center',
                operator: 'eq',
                render: 'tag',
                dict: userStatusDict,
                custom: { 0: 'danger', 1: 'success' },
            },
            {
                label: t('user.list.joinTime'),
                prop: 'join_time',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                comSearchRender: 'datetime',
                sortable: 'custom',
                width: 160,
            },
            {
                label: t('user.list.loginTime'),
                prop: 'login_time',
                align: 'center',
                operator: 'BETWEEN',
                render: 'datetime',
                comSearchRender: 'datetime',
                sortable: 'custom',
                width: 160,
            },
            { label: t('common.operate'), align: 'center', width: 190, fixed: 'right', render: 'buttons', buttons: optButtons, operator: false },
        ],
        filter: {
            sort: 'join_time',
            order: 'desc',
        },
        // 外部业务库数据不提供增删改，禁用双击编辑
        dblClickNotEditColumn: ['all'],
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
