<template>
    <!-- 渠道变动记录对话框：收益变动与积分变动共用，按当前操作类型切换列与请求接口 -->
    <el-dialog
        class="ag-operate-dialog channel-log-dialog"
        :close-on-click-modal="false"
        :model-value="!!logType"
        :title="logTitle"
        width="1000px"
        @close="manager.toggleForm"
    >
        <div class="channel-log-channel">
            <span class="channel-log-channel-label">{{ t('promotion.channel.name') }}</span>
            <span>{{ row?.name }}</span>
        </div>
        <div class="channel-log-table">
            <TableHeader :manager="logManager" v-model:com-search="logManager.comSearch" :buttons="['refresh', 'comSearch', 'quickSearch']" />
            <Table ref="tableRef" :manager="logManager" />
        </div>
    </el-dialog>
</template>

<script setup lang="ts">
import { ChannelLogAPI, type ChannelLogType } from '@/api/admin/promotion'
import TableHeader from '@/components/table/header/index.vue'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { dayjs } from 'element-plus'
import type { TableColumnCtx } from 'element-plus'
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'

interface Props {
    manager: TableManagerInstance
}

const props = defineProps<Props>()

const { t } = useI18n()
const tableRef = useTemplateRef('tableRef')

// 被查看的渠道行数据，由列表页在打开弹窗时写入表单扩展数据
const row = computed(() => props.manager.form.extend!['log'] as TableRow | undefined)

// 当前记录类型，列表页以操作标识区分两类按钮
const logType = computed<ChannelLogType | ''>(() => {
    const operate = props.manager.form.operate
    return operate == 'balance_log' || operate == 'score_log' ? operate : ''
})

const logTitle = computed(() => (logType.value == 'score_log' ? t('promotion.channel.scoreLog') : t('promotion.channel.balanceLog')))

// 记录为只读数据，两类记录仅「变更数」一列不同（收益取 amount，积分取 score）
const logColumns = (type: ChannelLogType): TableColumn[] => {
    const lang = type == 'score_log' ? 'promotion.score.log' : 'promotion.balancelog'
    const changeProp = type == 'score_log' ? 'score' : 'amount'

    return [
        { label: 'ID', prop: 'id', align: 'center', operator: 'BETWEEN', width: 80, sortable: 'custom' },
        { label: t(`${lang}.${changeProp}`), prop: changeProp, align: 'center', operator: 'BETWEEN', sortable: 'custom' },
        { label: t(`${lang}.before`), prop: 'before', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
        { label: t(`${lang}.after`), prop: 'after', align: 'center', operator: 'BETWEEN', sortable: 'custom' },
        {
            label: t(`${lang}.memo`),
            prop: 'memo',
            align: 'center',
            operator: 'ILIKE',
            sortable: false,
            quickSearch: true,
            showOverflowTooltip: true,
        },
        { label: t(`${lang}.adminUsername`), prop: 'admin.username', align: 'center', operator: 'ILIKE', render: 'tags' },
        {
            label: t(`${lang}.createtime`),
            prop: 'createtime',
            align: 'center',
            width: 170,
            sortable: 'custom',
            // createtime 存的是秒级时间戳，仅展示为时间日期，不参与公共搜索
            operator: false,
            formatter: (row: TableRow, _column: TableColumnCtx<TableRow>, cellValue: any) =>
                cellValue ? dayjs.unix(Number(cellValue)).format('YYYY-MM-DD HH:mm:ss') : cellValue,
        },
    ]
}

// 记录按渠道 ID 请求，渠道 ID 与记录类型均由弹窗打开时写入请求实例
const logApi = new ChannelLogAPI()

const logManager = useTableManager({
    api: logApi,
    table: {
        column: logColumns('balance_log'),
        filter: {
            page: 1,
            limit: 10,
            sort: 'id',
            order: 'desc',
        },
        // 不读取列表页 URL 上的查询条件，避免渠道页的搜索词串到记录弹窗
        acceptQuery: false,
        // 记录为只读数据，禁用双击编辑
        dblClickNotEditColumn: ['all'],
    },
})

// 弹窗内容在首次打开时才挂载，故每次打开重新绑定表格 ref 并按当前渠道请求数据
watch(
    () => props.manager.form.operate,
    async () => {
        if (!logType.value) return

        logApi.channelId = row.value?.id ?? ''
        logApi.logType = logType.value

        // 两类记录的列与公共搜索字段不同，需重置列配置和公共搜索数据
        logManager.comSearch.fieldData.clear()
        logManager.comSearch.form = {}
        logManager.table.column = logColumns(logType.value)
        logManager.handleEvent('reinit-com-search', {})
        logManager.table.filter = { page: 1, limit: 10, sort: 'id', order: 'desc' }
        logManager.table.data = []

        await nextTick()
        logManager.table.ref = tableRef.value
        logManager.getData()
    }
)

logManager.initCtx()
</script>

<style scoped lang="scss">
.channel-log-channel {
    display: flex;
    align-items: center;
    margin-bottom: 14px;

    .channel-log-channel-label {
        width: 90px;
        color: var(--el-text-color-secondary);
    }
}
</style>
