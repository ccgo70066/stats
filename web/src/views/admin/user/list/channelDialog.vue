<template>
    <!-- 修改用户所属业务员：公司 → 业务部门 → 业务员 严格级联，选项接口已按当前账号的数据权限收口 -->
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

const form = reactive({ companyId: 0, promoterId: 0, channelId: 0 })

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

// 用户主动切换公司时清空下级取值；编辑回填不触发 change，不影响回显
const onCompanyChange = () => {
    if (lockedPromoterId.value > 0) {
        form.promoterId = lockedPromoterId.value
    } else {
        form.promoterId = 0
    }
    form.channelId = 0
}

const onPromoterChange = () => {
    form.channelId = 0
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

// 目标业务员未选或与当前业务员相同时不允许提交
const submittable = computed(() => form.channelId > 0 && form.channelId != origin.channelId)

const submit = () => {
    if (!row.value || !submittable.value) return

    submitting.value = true
    setUserChannel(row.value!.id, form.channelId)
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
