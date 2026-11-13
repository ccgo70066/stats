<template>
    <!-- 修改用户所属业务员：公司 → 业务部门 → 业务员 严格级联，选项接口已按当前账号的数据权限收口；
         末尾追加可选的代理下拉，仅列出所选业务员名下的启用代理，选中后同步改绑该用户自身的 agent_id -->
    <el-drawer
        class="ag-operate-dialog"
        :close-on-click-modal="false"
        :model-value="manager.form.operate == 'update_channel'"
        @close="manager.toggleForm"
        width="460px"
    >
        <template #header>
            <div class="title">{{ t('user.list.updateChannel') }}</div>
        </template>
        <div class="update-channel-tip">
            <el-alert type="info" :closable="false" show-icon :title="t('user.list.updateChannelTip')" />
        </div>
        <el-form label-width="110px" @submit.prevent="" v-loading="resolving">
            <el-form-item :label="t('user.list.id')">
                <span>{{ row?.id }}</span>
            </el-form-item>
            <el-form-item :label="t('user.list.nickname')">
                <span>{{ row?.nickname }}</span>
            </el-form-item>
            <el-form-item :label="t('user.list.channelCode')">
                <span>{{ row?.channel_code || t('common.noData') }}</span>
            </el-form-item>

            <!-- 绑定公司的账号锁定公司：选项接口只返回可见公司，锁定后仍展示以便确认归属 -->
            <el-form-item :label="t('user.list.companyName')">
                <RemoteSelect
                    v-model="form.companyId"
                    pk="id"
                    field="name"
                    remote-url="/admin/promotion/company/options"
                    :empty-values="[null, 0]"
                    :value-on-clear="0"
                    :disabled="companyDisabled"
                    :placeholder="placeholderOf(t('user.list.companyName'))"
                    @change="onCompanyChange"
                />
            </el-form-item>
            <el-form-item :label="t('user.list.promoterName')">
                <RemoteSelect
                    v-model="form.promoterId"
                    pk="id"
                    field="name"
                    remote-url="/admin/promotion/promoter/options"
                    :empty-values="[null, 0]"
                    :value-on-clear="0"
                    :disabled="!form.companyId"
                    :remote-wheres="promoterWheres"
                    :placeholder="promoterPlaceholder"
                    @change="onPromoterChange"
                />
            </el-form-item>
            <el-form-item :label="t('user.list.channelName')">
                <RemoteSelect
                    v-model="form.channelId"
                    pk="id"
                    field="name"
                    remote-url="/admin/promotion/channel/options"
                    :empty-values="[null, 0]"
                    :value-on-clear="0"
                    :disabled="!form.promoterId"
                    :remote-wheres="channelWheres"
                    :placeholder="channelPlaceholder"
                    @row="onChannelRow"
                />
            </el-form-item>
            <!-- 代理可选项：仅列出所选业务员名下的启用代理，不选则保持用户现有代理绑定不变；关键词按代理 ID / 绑定用户 ID / 编码模糊搜索 -->
            <el-form-item :label="t('user.list.agentName')">
                <RemoteSelect
                    v-model="form.agentId"
                    pk="id"
                    field="code"
                    remote-url="/admin/promotion/agent/options"
                    :empty-values="[null, 0]"
                    :value-on-clear="0"
                    :disabled="!form.channelId"
                    :remote-wheres="agentWheres"
                    :remote-search-fields="['id', 'user_id', 'code']"
                    :label-formatter="formatAgentLabel"
                    :placeholder="agentPlaceholder"
                />
            </el-form-item>
        </el-form>
        <template #footer>
            <el-button v-blur @click="manager.toggleForm()">{{ t('common.cancel') }}</el-button>
            <el-button v-blur type="primary" :disabled="!submittable" :loading="submitting" @click="submit">
                {{ t('common.confirm') }}
            </el-button>
        </template>
    </el-drawer>
</template>

<script setup lang="ts">
import { getMyChannelIdentity } from '@/api/admin/promotion'
import { setUserChannel } from '@/api/admin/user'
import { selectList } from '@/api/common'
import RemoteSelect from '@/components/agInput/components/remoteSelect.vue'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

interface Props {
    manager: TableManagerInstance
}

const props = defineProps<Props>()
const emit = defineEmits<{ (e: 'refresh'): void }>()

const { t } = useI18n()
const submitting = ref(false)
// 正在解析用户当前业务员（据业务员编码回显公司 / 业务部门 / 业务员三级取值）
const resolving = ref(false)

// 被操作的用户行数据，由列表页在打开弹窗时写入表单扩展数据
const row = computed(() => props.manager.form.extend!['update_channel'] as TableRow | undefined)

const form = reactive({ companyId: 0, promoterId: 0, channelId: 0, agentId: 0 })

// 已选业务员的编码：代理以下拉以 code（业务员编码）过滤该业务员名下的代理，仅用户主动切换业务员或回显时更新
const selectedChannelCode = ref('')

// 当前业务员的记录 ID，用于「目标业务员与当前业务员相同则不提交」判定；未能回显时为 0，任何选择都视为变更
const origin = reactive({ channelId: 0 })

// 绑定身份：公司账号锁定公司，业务部门账号额外把业务部门默认预填为自身（仍可切换为可见范围内的业务部门）
const lockedCompanyId = ref(0)
const lockedPromoterId = ref(0)
const companyDisabled = computed(() => lockedCompanyId.value > 0)

const placeholderOf = (field: string) => t('common.pleaseSelect', { field })
// 未选上级时给出提示而非普通的「请选择」，与筛选框的级联交互一致
const promoterPlaceholder = computed(() => (form.companyId ? placeholderOf(t('user.list.promoterName')) : t('user.list.selectCompanyFirst')))
const channelPlaceholder = computed(() => (form.promoterId ? placeholderOf(t('user.list.channelName')) : t('user.list.selectPromoterFirst')))
const agentPlaceholder = computed(() => (form.channelId ? placeholderOf(t('user.list.agentName')) : t('user.list.selectChannelFirst')))

// 业务部门仅可选已选公司名下的业务部门，业务员仅可选已选业务部门对接的启用业务员（仅启用业务员可转入，后端同样校验）
// 与筛选框级联口径一致，上级未选时不下发条件
const promoterWheres = computed<ComSearchData[]>(() => (form.companyId ? [{ field: 'company_id', value: form.companyId, operator: 'eq' }] : []))
const channelWheres = computed<ComSearchData[]>(() =>
    form.promoterId
        ? [
              { field: 'promoter_id', value: form.promoterId, operator: 'eq' },
              { field: 'status', value: 1, operator: 'eq' },
          ]
        : [{ field: 'status', value: 1, operator: 'eq' }]
)

// 代理仅可选所属业务员（code 匹配已选业务员编码）的启用代理（仅启用可绑定，后端同样校验）；上级未选时不下发 code 条件
const agentWheres = computed<ComSearchData[]>(() => {
    const conds: ComSearchData[] = [{ field: 'status', value: 1, operator: 'eq' }]
    if (selectedChannelCode.value) {
        conds.unshift({ field: 'code', value: selectedChannelCode.value, operator: 'eq' })
    }
    return conds
})

// 代理无名称字段且同一业务员名下 code 相同，标签额外拼接代理绑定的用户 ID 以便区分
const formatAgentLabel = (optionData: AnyObj) => `${optionData.code} (UID: ${optionData.user_id})`

// 用户主动切换业务员时取选中行的业务员编码作为代理过滤条件，并清空已选代理；编辑回填不触发 row，不影响回显
const onChannelRow = (channel: AnyObj) => {
    selectedChannelCode.value = channel?.code ? String(channel.code) : ''
    form.agentId = 0
}

// 用户主动切换公司时清空下级取值；编辑回填不触发 change，不影响回显
const onCompanyChange = () => {
    if (lockedPromoterId.value > 0) {
        form.promoterId = lockedPromoterId.value
    } else {
        form.promoterId = 0
    }
    form.channelId = 0
    selectedChannelCode.value = ''
    form.agentId = 0
}

const onPromoterChange = () => {
    form.channelId = 0
    selectedChannelCode.value = ''
    form.agentId = 0
}

// 按业务员编码取回业务员记录（选项接口同样经数据权限收窄，权限外的业务员取不到，此时三级取值留空由用户重选）
const loadChannelByCode = async (code: string) => {
    resolving.value = true
    try {
        const res = await selectList('/admin/promotion/channel/options', {
            selector: true,
            page: 1,
            limit: 1,
            wheres: [{ wheres: [{ field: 'code', value: code, operator: 'eq' }], or: false }],
        })
        const channel = res.data.data.list?.[0]
        if (!channel) return
        form.companyId = Number(channel.company_id) || 0
        form.promoterId = Number(channel.promoter_id) || 0
        form.channelId = Number(channel.id) || 0
        origin.channelId = form.channelId
        // 回显路径不触发业务员下拉的 row 事件，代理过滤条件在此同步补齐
        selectedChannelCode.value = String(channel.code || code)
    } catch {
        // 查询失败按未回显处理，用户仍可自上而下重新选择
    } finally {
        resolving.value = false
    }
}

const applyIdentity = () => {
    if (lockedCompanyId.value > 0) form.companyId = lockedCompanyId.value
    if (lockedPromoterId.value > 0) form.promoterId = lockedPromoterId.value
}

// 每次打开弹窗重新回显：先取绑定身份，再按当前业务员编码补齐三级取值
watch(
    () => props.manager.form.operate,
    async (operate) => {
        if (operate != 'update_channel') return

        form.companyId = 0
        form.promoterId = 0
        form.channelId = 0
        form.agentId = 0
        selectedChannelCode.value = ''
        origin.channelId = 0

        try {
            const res = await getMyChannelIdentity()
            lockedCompanyId.value = res.data.data.company_id ?? 0
            lockedPromoterId.value = res.data.data.promoter_id ?? 0
        } catch {
            lockedCompanyId.value = 0
            lockedPromoterId.value = 0
        }
        applyIdentity()

        const code = row.value?.channel_code
        if (code) await loadChannelByCode(String(code))
    }
)

// 目标业务员未选时不允许提交；业务员与当前相同且未选代理时也无变更可提交（选了代理则允许仅改绑代理）
const submittable = computed(() => form.channelId > 0 && (form.channelId != origin.channelId || form.agentId > 0))

const submit = () => {
    if (!row.value || !submittable.value) return

    submitting.value = true
    setUserChannel(row.value!.id, form.channelId, form.agentId)
        .then(() => {
            props.manager.toggleForm()
            emit('refresh')
        })
        .finally(() => {
            submitting.value = false
        })
}
</script>

<style scoped lang="scss">
.update-channel-tip {
    margin-bottom: 14px;
}
</style>
