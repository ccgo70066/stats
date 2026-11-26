<template>
    <!-- 代理收益提现审核抽屉 -->
    <el-drawer
        class="ag-operate-dialog"
        :close-on-click-modal="false"
        :model-value="manager.form.operate == 'audit'"
        @close="manager.toggleForm"
        width="520px"
    >
        <template #header>
            <div class="title">{{ actionTitle }}</div>
        </template>

        <div v-if="action != 'approve'" class="audit-tip">
            <el-alert type="info" :closable="false" show-icon :title="actionTip" />
        </div>

        <el-descriptions :column="1" border size="small">
            <el-descriptions-item :label="t('promotion.agentwithdraw.withdrawNo')">{{ row?.withdraw_no }}</el-descriptions-item>
            <el-descriptions-item :label="t('promotion.agentwithdraw.agentName')">{{ row?.agent_name || '-' }}</el-descriptions-item>
            <el-descriptions-item :label="t('promotion.agentwithdraw.type')">{{ typeText }}</el-descriptions-item>
            <el-descriptions-item :label="t('promotion.agentwithdraw.amount')">{{ row?.amount }}</el-descriptions-item>
            <el-descriptions-item :label="t('promotion.agentwithdraw.fee')">{{ row?.fee }}</el-descriptions-item>
            <el-descriptions-item :label="t('promotion.agentwithdraw.realAmount')">{{ row?.real_amount }}</el-descriptions-item>
            <el-descriptions-item :label="t('promotion.agentwithdraw.payeeInfo')">
                <PayeeCell :render-row="row" />
            </el-descriptions-item>
            <el-descriptions-item :label="t('promotion.agentwithdraw.status')">
                <el-tag :type="statusTagType" effect="light" size="small">{{ statusText }}</el-tag>
                <span v-if="row?.audit_free" class="audit-free-flag">{{ t('promotion.agentwithdraw.auditFreeYes') }}</span>
            </el-descriptions-item>
            <el-descriptions-item :label="t('promotion.agentwithdraw.memo')">{{ row?.memo || '-' }}</el-descriptions-item>
            <el-descriptions-item :label="t('promotion.agentwithdraw.auditRemark')">{{ row?.audit_remark || '-' }}</el-descriptions-item>
            <el-descriptions-item :label="t('common.createdAt')">{{ row?.created_at || '-' }}</el-descriptions-item>
        </el-descriptions>

        <el-form ref="formRef" :model="form" :rules="rules" label-position="top" class="audit-form" @submit.prevent="">
            <el-form-item :label="remarkLabel" prop="remark">
                <el-input
                    @keyup.enter.stop=""
                    @keyup.ctrl.enter="submit"
                    v-model="form.remark"
                    type="textarea"
                    :rows="3"
                    maxlength="255"
                    show-word-limit
                    :placeholder="t('common.pleaseEnter', { field: remarkLabel })"
                />
            </el-form-item>
        </el-form>

        <template #footer>
            <el-button v-blur @click="manager.toggleForm()">{{ t('common.cancel') }}</el-button>
            <el-button v-blur :type="actionButtonType" :loading="submitting" @click="submit">{{ t('common.confirm') }}</el-button>
        </template>
    </el-drawer>
</template>

<script setup lang="ts">
import { auditAgentWithdraw, type WithdrawAuditAction } from '@/api/admin/promotion'
import { buildValidatorRule } from '@/utils/validate'
import type { FormInstance, FormItemRule, TagProps } from 'element-plus'
import { computed, reactive, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import PayeeCell from './payeeCell.vue'

interface Props {
    manager: TableManagerInstance
}

interface AuditRow extends TableRow {
    id: number
    withdraw_no?: string
    agent_name?: string
    type?: string
    amount?: number
    fee?: number
    real_amount?: number
    status?: number
    audit_free?: boolean
    memo?: string
    audit_remark?: string
    created_at?: string
}

const props = defineProps<Props>()
const emit = defineEmits<{ (e: 'refresh'): void }>()

const { t } = useI18n()
const formRef = useTemplateRef<FormInstance>('formRef')
const submitting = ref(false)

// 被审核的提现单与审核动作，由列表页在打开抽屉时写入表单扩展数据
const extend = computed(() => props.manager.form.extend!['audit'] as { row?: AuditRow; action?: WithdrawAuditAction } | undefined)
const row = computed(() => extend.value?.row)
const action = computed<WithdrawAuditAction>(() => extend.value?.action ?? 'approve')

const typeLabels: Record<string, string> = {
    bank: t('promotion.agentwithdraw.typeBank'),
    wallet: t('promotion.agentwithdraw.typeWallet'),
    coin: t('promotion.agentwithdraw.typeCoin'),
}
const statusLabels: Record<string, string> = {
    '0': t('promotion.agentwithdraw.statusPending'),
    '1': t('promotion.agentwithdraw.statusPaid'),
    '2': t('promotion.agentwithdraw.statusRejected'),
    '3': t('promotion.agentwithdraw.statusFailed'),
    '4': t('promotion.agentwithdraw.statusProcessing'),
}
const statusTagTypes: Record<string, TagProps['type']> = {
    '0': 'warning',
    '1': 'success',
    '2': 'danger',
    '3': 'info',
    '4': 'primary',
}

const typeText = computed(() => typeLabels[row.value?.type ?? ''] ?? row.value?.type ?? '-')
const statusText = computed(() => statusLabels[String(row.value?.status ?? '')] ?? '-')
const statusTagType = computed<TagProps['type']>(() => statusTagTypes[String(row.value?.status ?? '')] ?? 'primary')

const actionTitles: Record<WithdrawAuditAction, string> = {
    approve: t('promotion.agentwithdraw.approve'),
    reject: t('promotion.agentwithdraw.reject'),
    retry: t('promotion.agentwithdraw.retry'),
}
const actionTitle = computed(() => actionTitles[action.value])

// 驳回必须留原因，通过 / 重发的备注可留空
const remarkLabel = computed(() => (action.value == 'reject' ? t('promotion.agentwithdraw.rejectReason') : t('promotion.agentwithdraw.auditRemark')))
const actionButtonType = computed(() => (action.value == 'reject' ? 'danger' : 'primary'))

// 提示语按「提现方式 + 动作」给出，重点说明资金去向，避免审核人误判
const actionTip = computed(() => {
    const isCoin = row.value?.type == 'coin'
    // 接手残留的处理中单：资金动作可能已执行，需告知审核人结果由后端按发放记录收敛
    if (row.value?.status == 4) {
        return t('promotion.agentwithdraw.processingTip')
    }
    switch (action.value) {
        case 'reject':
            return t('promotion.agentwithdraw.rejectTip', { amount: row.value?.amount ?? 0 })
        case 'retry':
            return t('promotion.agentwithdraw.retryTip')
        default:
            return isCoin
                ? t('promotion.agentwithdraw.approveCoinTip', { amount: row.value?.real_amount ?? 0 })
                : t('promotion.agentwithdraw.approveTip')
    }
})

const form = reactive<{ remark: string }>({
    remark: '',
})

const rules = computed<Partial<Record<string, FormItemRule[]>>>(() => ({
    remark: action.value == 'reject' ? [buildValidatorRule({ name: 'required', title: t('promotion.agentwithdraw.rejectReason') })] : [],
}))

// 每次打开抽屉重置表单，避免上次的输入残留
watch(
    () => props.manager.form.operate,
    (operate) => {
        if (operate == 'audit') {
            form.remark = ''
            formRef.value?.clearValidate()
        }
    }
)

const submit = () => {
    const formEl = formRef.value
    if (!row.value || !formEl) return

    formEl.validate((valid: boolean) => {
        if (!valid) return

        submitting.value = true
        auditAgentWithdraw(row.value!.id, { action: action.value, remark: form.remark })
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
.audit-tip {
    margin-bottom: 14px;
}

.audit-form {
    margin-top: 14px;
}

.audit-free-flag {
    margin-left: 8px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
}
</style>
