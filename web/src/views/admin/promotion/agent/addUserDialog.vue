<template>
    <!-- 添加代理：选择业务库用户与目标业务员，确认后创建代理记录并同步变更用户身份 -->
    <el-drawer
        class="ag-operate-dialog"
        :close-on-click-modal="false"
        :model-value="manager.form.operate == 'add_user'"
        @close="manager.toggleForm"
        width="460px"
    >
        <template #header>
            <div class="title">{{ t('promotion.agent.addUser') }}</div>
        </template>
        <div class="add-user-tip">
            <el-alert type="info" :closable="false" show-icon :title="t('promotion.agent.addUserTip')" />
        </div>
        <el-form label-width="110px" @submit.prevent="">
            <!-- 用户检索：按 ID / 昵称过滤，仅列非代理用户（已是代理的由后端拒绝，这里预先过滤） -->
            <el-form-item :label="t('promotion.agent.pickUser')">
                <RemoteSelect
                    v-model="form.userId"
                    pk="id"
                    field="nickname"
                    remote-url="/admin/user/options"
                    :remote-search-fields="['id', 'nickname']"
                    :remote-wheres="userWheres"
                    :label-formatter="formatUserLabel"
                    :placeholder="placeholderOf(t('promotion.agent.pickUser'))"
                    @row="onUserRow"
                />
            </el-form-item>
            <!-- 目标业务员：仅列启用业务员，选项已按当前账号的数据权限收窄 -->
            <el-form-item :label="t('promotion.agent.channelName')">
                <RemoteSelect
                    v-model="form.channelId"
                    pk="id"
                    field="name"
                    remote-url="/admin/promotion/channel/options"
                    :remote-search-fields="['id', 'name']"
                    :remote-wheres="channelWheres"
                    :label-formatter="formatChannelLabel"
                    :placeholder="placeholderOf(t('promotion.agent.channelName'))"
                />
            </el-form-item>
            <el-form-item :label="t('promotion.agent.setAnchor')">
                <el-switch v-model="form.setAnchor" />
            </el-form-item>
            <!-- 推广来源：写入业务库 aa_user.promotion_from，默认其它 -->
            <el-form-item :label="t('promotion.agent.promotionFrom')">
                <el-select
                    v-model="form.promotionFrom"
                    :placeholder="placeholderOf(t('promotion.agent.promotionFrom'))"
                >
                    <el-option
                        v-for="opt in promotionFromOptions"
                        :key="opt.value"
                        :label="opt.label"
                        :value="opt.value"
                    />
                </el-select>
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
import { addAgentUser } from '@/api/admin/promotion'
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

// 是否设置为主播默认开启；推广来源默认其它（0）
const form = reactive({ userId: 0, channelId: 0, setAnchor: true, promotionFrom: 0 })

// 推广来源选项，与后端 promotion_from 口径一致
const promotionFromOptions = computed(() => [
    { value: 1, label: t('promotion.agent.promotionFromAnchor') },
    { value: 2, label: t('promotion.agent.promotionFromVideo') },
    { value: 3, label: t('promotion.agent.promotionFromCommunity') },
    { value: 0, label: t('promotion.agent.promotionFromOther') },
])

const placeholderOf = (field: string) => t('common.pleaseSelect', { field })

// 候选用户剔除已是代理者，与后端拒绝口径一致
const userWheres = computed<ComSearchData[]>(() => [{ field: 'is_agent_user', value: 0, operator: 'eq' }])
const channelWheres = computed<ComSearchData[]>(() => [{ field: 'status', value: 1, operator: 'eq' }])

// 用户无唯一可读标识，标签拼接 ID 便于确认所选用户
const formatUserLabel = (optionData: AnyObj) => `${optionData.id} ${optionData.nickname ?? ''}`

// 业务员可能存在同名，标签拼接编码便于区分
const formatChannelLabel = (optionData: AnyObj) => `${optionData.name ?? ''}（${optionData.code ?? ''}）`

// 选中用户后回显其当前业务员：行数据仅带 channel_code，按编码反查可见范围内的业务员 ID；
// 无业务员、已停用或反查不到（如不在当前账号数据权限内）时置空由操作者自选，与后端校验口径一致；
// 序号守卫丢弃连续切换用户时的过期响应
let channelEchoSeq = 0
const onUserRow = (row: AnyObj) => {
    const seq = ++channelEchoSeq
    const code = String(row?.channel_code ?? '').trim()
    if (!code) {
        form.channelId = 0
        return
    }
    selectList('/admin/promotion/channel/options', {
        selector: true,
        page: 1,
        wheres: [{ wheres: [...channelWheres.value, { field: 'code', value: code, operator: 'eq' }], or: false }],
    }).then((res) => {
        if (seq != channelEchoSeq) return
        form.channelId = res.data.data.list?.[0]?.id ?? 0
    })
}

// 每次打开重新选择，避免上次残留的半成品提交
watch(
    () => props.manager.form.operate,
    (operate) => {
        if (operate != 'add_user') return
        form.userId = 0
        form.channelId = 0
        form.setAnchor = true
        form.promotionFrom = 0
    }
)

const submittable = computed(() => form.userId > 0 && form.channelId > 0)

const submit = () => {
    if (!submittable.value) return

    submitting.value = true
    addAgentUser({
        user_id: form.userId,
        channel_id: form.channelId,
        set_anchor: form.setAnchor,
        promotion_from: form.promotionFrom,
    })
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
.add-user-tip {
    margin-bottom: 14px;
}
</style>
