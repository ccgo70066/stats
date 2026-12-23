<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'delete', 'comSearch', 'quickSearch', 'columnDisplay']"
        >
            <!-- 添加代理入口：不走内置 add（其提交泛型 create 手填字段），改为选用户 + 选业务员的专属弹窗 -->
            <template #refreshAppend>
                <el-tooltip v-if="auth('add_user')" :content="t('promotion.agent.addUser')" placement="top">
                    <el-button v-blur @click="openAddUser" class="table-header-operate btns-ml-12" type="primary">
                        <Icon size="16" :stroke-width="3" name="lucide-plus" color="#ffffff" />
                        <span class="table-header-operate-text">{{ t('promotion.agent.addUser') }}</span>
                    </el-button>
                </el-tooltip>
            </template>
        </TableHeader>
        <Table :manager="tableManager" />

        <DialogForm :manager="tableManager" v-model:form-items="tableManager.form.items!" />

        <AddUserDialog :manager="tableManager" @refresh="tableManager.getData()" />

        <SetScoreDialog :manager="tableManager" @refresh="tableManager.getData()" />

        <PaymentDialog :manager="tableManager" />

        <LogDialog :manager="tableManager" />
    </div>
</template>

<script setup lang="ts">
import type { AgentLogType } from '@/api/admin/promotion'
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import { getDefaultOptButtons } from '@/components/table/index'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { usePromotionCascade } from '@/hooks/usePromotionCascade'
import { auth } from '@/utils/common'
import { cloneDeep } from 'lodash-es'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AddUserDialog from './addUserDialog.vue'
import DialogForm from './dialogForm.vue'
import LogDialog from './logDialog.vue'
import PaymentDialog from './paymentDialog.vue'
import SetScoreDialog from './setScoreDialog.vue'

const { t } = useI18n()

// 编辑显示在外层（走渲染器内置的 edit 鉴权分支 auth('update')）；其余操作项过多，统一收进单个下拉按钮
// 下拉子项各自按独立权限节点鉴权（set_score、balance_log、score_log、payment、delete）；删除为 confirm 子项，点击将弹二次确认框
const optButtons: OptButton[] = [
    {
        render: 'tip',
        name: 'set_score',
        title: t('promotion.agent.setScore'),
        text: '',
        type: 'warning',
        icon: 'lucide-trending-up',
        display: () => auth('set_score'),
        click: (row: TableRow) => {
            openSetScore(row)
        },
    },
    {
        render: 'tip',
        name: 'balance_log',
        title: t('promotion.agent.balanceLog'),
        text: '',
        type: 'success',
        icon: 'lucide-coins',
        display: () => auth('balance_log'),
        click: (row: TableRow) => {
            openLog(row, 'balance_log')
        },
    },
    {
        render: 'tip',
        name: 'score_log',
        title: t('promotion.agent.scoreLog'),
        text: '',
        type: 'info',
        icon: 'lucide-star',
        display: () => auth('score_log'),
        click: (row: TableRow) => {
            openLog(row, 'score_log')
        },
    },
    {
        render: 'tip',
        name: 'payment',
        title: t('promotion.agent.payment'),
        text: '',
        type: 'primary',
        icon: 'lucide-credit-card',
        display: () => auth('payment'),
        click: (row: TableRow) => {
            openPayment(row)
        },
    },
    ...getDefaultOptButtons(['delete']).map((btn) => ({
        ...btn,
        display: () => auth('delete'),
    })),

    {
        render: 'dropdown',
        name: 'more',
        title: t('common.operate'),
        text: '',
        type: 'primary',
        icon: 'lucide-ellipsis',
        class: 'table-row-more',
        children: [],
    },
]

// 打开添加代理弹窗：无需行数据，具体取值由弹窗内选择
const openAddUser = () => {
    tableManager.form.operate = 'add_user'
}

// 打开设置经验弹窗：深克隆行数据，避免弹窗内的改动影响表格
const openSetScore = (row: TableRow) => {
    if (!row) return
    tableManager.form.extend!['set_score'] = cloneDeep(row)
    tableManager.form.operate = 'set_score'
}

// 打开变动记录弹窗：记录只读，无需克隆行数据，仅需代理标识与编码
const openLog = (row: TableRow, operate: AgentLogType) => {
    if (!row) return
    tableManager.form.extend!['log'] = { id: row.id, code: row.code }
    tableManager.form.operate = operate
}

// 打开收款账号弹窗：仅需代理标识与编码，具体收款账号由弹窗内部按代理拉取
const openPayment = (row: TableRow) => {
    if (!row) return
    tableManager.form.extend!['payment'] = { id: row.id, code: row.code }
    tableManager.form.operate = 'payment'
}

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/promotion/agent/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
            { label: t('promotion.agent.agentUserId'), prop: 'user_id', align: 'center', operator: 'eq', sortable: 'custom' },
            // 用户昵称：后端按 user_id 跨库从业务库 aa_user 批量补出，非主库列，不参与查询与排序；默认隐藏，可在列显示中勾选
            {
                label: t('promotion.agent.userNickname'),
                prop: 'user_nickname',
                align: 'center',
                operator: false,
                showOverflowTooltip: true,
                show: false,
            },
            // 公司 → 业务部门 三级联动筛选专用隐藏列（业务员级见下方「业务员推广码」之后的隐藏列）：
            // 严格级联（未选上级禁用下级、上级变化清空下级），选项由各 options 接口按角色数据权限收窄，绑定身份时对应层级自动锁定并隐藏
            {
                show: false,
                columnDisplayControl: false,
                label: t('promotion.agent.companyName'),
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
                label: t('promotion.agent.promoterName'),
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
                    // getter 保证每次渲染取到最新的已选公司，选项随之收窄并在上级变化时重新拉取
                    get remoteWheres() {
                        return cascade.promoterWheres.value
                    },
                    get disabled() {
                        return cascade.promoterDisabled.value
                    },
                },
            },
            // 列表展示字段按需求顺序：所属公司、所属部门、所属业务员、业务员推广码、代理用户ID、用户昵称、积分、代理等级、累计充值、累计人数、总分成、分成余额、状态、成为代理时间
            // 所属公司 / 所属部门 / 所属业务员 均由 code 关联到业务员后取其归属（promotion_channel → 公司/业务部门），不参与查询（查询由下方隐藏列承担）
            {
                label: t('promotion.agent.agentCompany'),
                prop: 'promotion_channel.promotion_company.name',
                align: 'center',
                operator: false,
                render: 'tags',
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.agent.agentPromoter'),
                prop: 'promotion_channel.promotion_promoter.name',
                align: 'center',
                operator: false,
                render: 'tags',
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.agent.agentChannel'),
                prop: 'promotion_channel.name',
                align: 'center',
                operator: false,
                render: 'tags',
                showOverflowTooltip: true,
            },
            // 业务员推广码即代理 code（原渠道编码），仅展示不作查询；其「业务员」三级联动筛选见下方隐藏列
            { label: t('promotion.agent.promotionCode'), prop: 'code', align: 'center', operator: false, sortable: false, showOverflowTooltip: true },
            // 业务员级筛选隐藏列：prop 同为 code，须严格置于上方可见 code 列之后，避免列显示开关按 prop 命中隐藏列
            {
                show: false,
                columnDisplayControl: false,
                label: t('promotion.agent.channelName'),
                prop: 'code',
                operator: 'eq',
                get comSearchHidden() {
                    return cascade.channelHidden.value
                },
                comSearchRender: 'remoteSelect',
                comSearchRemote: {
                    // 代理以 code（业务员编码）归属业务员，下拉以 code 为绑定值、name 为显示值
                    remoteURL: '/admin/promotion/channel/options',
                    pk: 'code',
                    field: 'name',
                    get remoteWheres() {
                        return cascade.channelWheres.value
                    },
                    get disabled() {
                        return cascade.channelDisabled.value
                    },
                },
            },
            // 以下指标列仅作展示与排序，不提供查询条件（operator: false 从公共搜索中剔除）；代理等级仍保留 BETWEEN 查询
            { label: t('promotion.agent.score'), prop: 'score', align: 'center', operator: false, sortable: 'custom' },
            { label: t('promotion.agent.agentLevel'), prop: 'level', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
            { label: t('promotion.agent.totalRecharge'), prop: 'total_recharge', align: 'center', operator: false, sortable: 'custom' },
            { label: t('promotion.agent.totalCount'), prop: 'total_count', align: 'center', operator: false, sortable: 'custom' },
            { label: t('promotion.agent.totalShare'), prop: 'total_amount', align: 'center', operator: false, sortable: 'custom' },
            { label: t('promotion.agent.shareBalance'), prop: 'balance', align: 'center', operator: false, sortable: 'custom' },
            // { label: t('common.status'), prop: 'status', align: 'center', operator: 'eq', render: 'switch', width: 80, sortable: 'custom' },
            // 添加人：取「添加代理」时落库的管理员，预加载 add_admin 展示用户名；其他途径创建的代理此列为空
            {
                label: t('promotion.agent.addAdmin'),
                prop: 'add_admin.username',
                align: 'center',
                operator: false,
                sortable: false,
                render: 'tags',
                showOverflowTooltip: true,
            },
            {
                label: t('promotion.agent.registerTime'),
                prop: 'created_at',
                align: 'center',
                operator: false,
                render: 'datetime',
                width: 160,
                sortable: 'custom',
            },
            { label: t('common.operate'), align: 'center', width: 180, fixed: 'right', render: 'buttons', buttons: optButtons, operator: false },
        ],
        filter: {
            sort: 'id',
            order: 'desc',
        },
        // 去掉编辑功能：禁用单元格双击进入编辑弹窗（'all' 命中 column-dblclick 的排除分支）
        dblClickNotEditColumn: ['all'],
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

// 公司 → 业务部门 → 业务员 严格级联（列配置中的 remoteWheres/disabled/comSearchHidden getter 引用本实例，渲染时才求值）
// 代理以 code（业务员编码）归属业务员，故第三级字段指向 code 并声明其值为业务员编码（绑定业务员账号据此锁定）
const cascade = usePromotionCascade(tableManager, {
    company: 'company_id',
    promoter: 'promoter_id',
    channel: 'code',
    channelValueIsCode: true,
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
