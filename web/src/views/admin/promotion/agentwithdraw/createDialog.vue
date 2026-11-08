<template>
    <!-- 后台代代理发起收益提现抽屉 -->
    <el-drawer
        class="ag-operate-dialog"
        :close-on-click-modal="false"
        :model-value="manager.form.operate == 'create'"
        @close="manager.toggleForm"
        width="460px"
    >
        <template #header>
            <div class="title">{{ t('promotion.agentwithdraw.create') }}</div>
        </template>

        <el-form ref="formRef" :model="form" :rules="rules" label-position="top" @submit.prevent="">
            <el-form-item :label="t('promotion.agentwithdraw.agent')" prop="agent_id">
                <RemoteSelect
                    v-model="form.agent_id"
                    pk="id"
                    field="code"
                    remote-url="/admin/promotion/agent/options"
                    :placeholder="t('promotion.agentwithdraw.selectAgent')"
                    @row="onAgentChange"
                />
            </el-form-item>

            <!-- 选中代理后展示提现须知：余额 / 限额 / 手续费率 / 该方式收款账号 -->
            <template v-if="rule">
                <el-form-item :label="t('promotion.agentwithdraw.balance')">
                    <span>{{ rule.balance }}</span>
                </el-form-item>

                <div class="rule-tip">
                    <el-alert type="info" :closable="false" show-icon :title="minAmountTip" />
                    <el-alert v-if="rule.fee_rate > 0" type="info" :closable="false" show-icon :title="feeRateTip" />
                    <el-alert v-if="missingPayee" type="warning" :closable="false" show-icon :title="noPayeeTip" />
                </div>

                <el-form-item :label="t('promotion.agentwithdraw.type')" prop="type">
                    <el-select v-model="form.type" :placeholder="t('common.pleaseSelect', { field: t('promotion.agentwithdraw.type') })">
                        <el-option :label="t('promotion.agentwithdraw.typeBank')" value="bank" />
                        <el-option :label="t('promotion.agentwithdraw.typeWallet')" value="wallet" />
                        <el-option :label="t('promotion.agentwithdraw.typeCoin')" value="coin" />
                    </el-select>
                </el-form-item>

                <el-form-item :label="t('promotion.agentwithdraw.amount')" prop="amount">
                    <el-input-number v-model="form.amount" :min="0" :precision="2" :step="1" controls-position="right" class="w100" />
                </el-form-item>

                <!-- 平台币到账用户：远程检索，默认预选代理绑定用户 -->
                <el-form-item v-if="form.type == 'coin'" :label="t('promotion.agentwithdraw.coinUser')" prop="user_id">
                    <el-select
                        v-model="form.user_id"
                        filterable
                        remote
                        clearable
                        reserve-keyword
                        :remote-method="onCoinUserSearch"
                        :loading="coinSearching"
                        :placeholder="t('promotion.agentwithdraw.coinUserTip')"
                    >
                        <el-option v-for="u in coinUsers" :key="u.id" :label="`${u.nickname} (UID: ${u.id})`" :value="u.id" />
                    </el-select>
                </el-form-item>
            </template>

            <el-form-item :label="t('promotion.agentwithdraw.memo')" prop="memo">
                <el-input
                    @keyup.enter.stop=""
                    @keyup.ctrl.enter="submit"
                    v-model="form.memo"
                    type="textarea"
                    :rows="3"
                    maxlength="255"
                    show-word-limit
                    :placeholder="t('common.pleaseEnter', { field: t('promotion.agentwithdraw.memo') })"
                />
            </el-form-item>
        </el-form>

        <template #footer>
            <el-button v-blur @click="manager.toggleForm()">{{ t('common.cancel') }}</el-button>
            <el-button v-blur type="primary" :loading="submitting" :disabled="!rule" @click="submit">{{ t('common.confirm') }}</el-button>
        </template>
    </el-drawer>
</template>

<script setup lang="ts">
import { createAgentWithdraw, getAgentWithdrawRule, searchAgentCoinUsers, type AgentWithdrawRule } from '@/api/admin/promotion'
import RemoteSelect from '@/components/agInput/components/remoteSelect.vue'
import { buildValidatorRule } from '@/utils/validate'
import type { FormInstance, FormItemRule } from 'element-plus'
import { computed, reactive, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'

interface Props {
    manager: TableManagerInstance
}

const props = defineProps<Props>()
const emit = defineEmits<{ (e: 'refresh'): void }>()

const { t } = useI18n()
const formRef = useTemplateRef<FormInstance>('formRef')
const submitting = ref(false)

// 选中代理的提现须知，未选代理时隐藏方式 / 金额等后续表单项
const rule = ref<AgentWithdrawRule | null>(null)

const form = reactive<{
    agent_id: number | null
    type: 'bank' | 'wallet' | 'coin' | ''
    amount: number | null
    user_id: number | null
    memo: string
}>({
    agent_id: null,
    type: '',
    amount: null,
    user_id: null,
    memo: '',
})

const minAmountTip = computed(() => t('promotion.agentwithdraw.minAmountTip', { amount: rule.value?.min_amount ?? 0 }))
const feeRateTip = computed(() => t('promotion.agentwithdraw.feeRateTip', { rate: rule.value?.fee_rate ?? 0 }))

// 所选方式的收款账号是否缺失：bank / wallet 需在代理收款账号中预先维护，coin 无此校验
const missingPayee = computed(() => {
    if (!rule.value || !form.type || form.type == 'coin') return false
    return !rule.value.payments.some((p) => p.type == form.type)
})
const noPayeeTip = computed(() =>
    t('promotion.agentwithdraw.noPayee', {
        type: form.type == 'bank' ? t('promotion.agentwithdraw.typeBank') : form.type == 'wallet' ? t('promotion.agentwithdraw.typeWallet') : '',
    })
)

const rules = computed<Partial<Record<string, FormItemRule[]>>>(() => ({
    agent_id: [
        buildValidatorRule({
            name: 'required',
            title: t('promotion.agentwithdraw.agent'),
            trigger: 'change',
            message: t('common.pleaseSelect', { field: t('promotion.agentwithdraw.agent') }),
        }),
    ],
    type: [
        buildValidatorRule({
            name: 'required',
            title: t('promotion.agentwithdraw.type'),
            trigger: 'change',
            message: t('common.pleaseSelect', { field: t('promotion.agentwithdraw.type') }),
        }),
    ],
    amount: [
        buildValidatorRule({ name: 'required', title: t('promotion.agentwithdraw.amount') }),
        buildValidatorRule({ name: 'number', title: t('promotion.agentwithdraw.amount') }),
    ],
    user_id: form.type == 'coin' ? [buildValidatorRule({ name: 'required', title: t('promotion.agentwithdraw.coinUser'), trigger: 'change' })] : [],
}))

// ===== 平台币目标用户检索 =====
const coinUsers = ref<{ id: number; nickname: string }[]>([])
const coinSearching = ref(false)

const onCoinUserSearch = (keyword: string) => {
    if (!keyword) return
    coinSearching.value = true
    searchAgentCoinUsers(keyword)
        .then((res) => {
            coinUsers.value = res.data.data.list ?? []
        })
        .finally(() => {
            coinSearching.value = false
        })
}

// 切换代理：重新拉取须知，并以代理绑定用户预选平台币到账用户（精确命中才预选）
const onAgentChange = (row: AnyObj) => {
    form.type = ''
    form.user_id = null
    coinUsers.value = []
    rule.value = null
    if (!row?.id) return

    getAgentWithdrawRule(row.id).then((res) => {
        rule.value = res.data.data
        const bound = rule.value?.coin_user_id ?? 0
        if (bound <= 0) return
        searchAgentCoinUsers(String(bound))
            .then((searchRes) => {
                const hit = (searchRes.data.data.list ?? []).find((u) => u.id == bound)
                if (hit) {
                    coinUsers.value = [hit]
                    form.user_id = hit.id
                }
            })
            .catch(() => {})
    })
}

// 每次打开抽屉重置表单，避免上次的输入残留
watch(
    () => props.manager.form.operate,
    (operate) => {
        if (operate == 'create') {
            form.agent_id = null
            form.type = ''
            form.amount = null
            form.user_id = null
            form.memo = ''
            rule.value = null
            coinUsers.value = []
            formRef.value?.clearValidate()
        }
    }
)

const submit = () => {
    const formEl = formRef.value
    if (!rule.value || !formEl) return

    formEl.validate((valid: boolean) => {
        if (!valid) return

        submitting.value = true
        createAgentWithdraw({
            agent_id: Number(form.agent_id),
            type: form.type as 'bank' | 'wallet' | 'coin',
            amount: Number(form.amount),
            user_id: Number(form.user_id ?? 0),
            memo: form.memo,
        })
            .then(() => {
                props.manager.toggleForm()
                emit('refresh')
            })
            .finally(() => {
                submitting.value = false
            })
    })
}
</script>

<style scoped lang="scss">
.rule-tip {
    display: flex;
    flex-direction: column;
    gap: 8px;
    margin-bottom: 18px;
}

.w100 {
    width: 100%;
}
</style>
