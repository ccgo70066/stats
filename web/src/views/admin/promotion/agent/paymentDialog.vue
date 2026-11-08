<template>
    <!-- 代理收款账号对话框：银行卡与钱包两种方式，每种最多维护一条 -->
    <el-drawer
        class="ag-operate-dialog"
        :close-on-click-modal="false"
        :model-value="manager.form.operate == 'payment'"
        @close="manager.toggleForm"
        width="460px"
    >
        <template #header>
            <div class="title">{{ t('promotion.agent.payment') }}</div>
        </template>
        <div v-loading="loading">
            <el-form ref="formRef" :model="form" label-position="top" @submit.prevent="">
                <el-form-item :label="t('promotion.agent.code')">
                    <span>{{ row?.code }}</span>
                </el-form-item>

                <el-divider content-position="left">{{ t('promotion.agent.bankInfo') }}</el-divider>
                <el-form-item :label="t('promotion.agent.payeeName')" prop="bank.payee_name">
                    <el-input v-model="form.bank.payee_name" :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.payeeName') })" />
                </el-form-item>
                <el-form-item :label="t('promotion.agent.account')" prop="bank.account">
                    <el-input v-model="form.bank.account" :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.account') })" />
                </el-form-item>
                <el-form-item :label="t('promotion.agent.bankName')" prop="bank.bank_name">
                    <el-input v-model="form.bank.bank_name" :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.bankName') })" />
                </el-form-item>

                <el-divider content-position="left">{{ t('promotion.agent.walletInfo') }}</el-divider>
                <el-form-item :label="t('promotion.agent.currency')" prop="wallet.currency">
                    <el-select
                        v-model="form.wallet.currency"
                        clearable
                        :placeholder="t('common.pleaseSelect', { field: t('promotion.agent.currency') })"
                        class="w100"
                    >
                        <el-option v-for="opt in currencyOptions" :key="opt.value" :label="opt.label" :value="opt.value" />
                    </el-select>
                </el-form-item>
                <el-form-item :label="t('promotion.agent.txAddress')" prop="wallet.address">
                    <el-input v-model="form.wallet.address" :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.txAddress') })" />
                </el-form-item>
            </el-form>
        </div>
        <template #footer>
            <el-button v-blur @click="manager.toggleForm()">{{ t('common.cancel') }}</el-button>
            <el-button v-blur type="primary" :loading="submitting" @click="submit">{{ t('common.confirm') }}</el-button>
        </template>
    </el-drawer>
</template>

<script setup lang="ts">
import { getAgentPayments, saveAgentPayments } from '@/api/admin/promotion'
import type { AgentPaymentRow } from '@/api/admin/promotion'
import type { FormInstance } from 'element-plus'
import { ElMessage } from 'element-plus'
import { computed, reactive, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'

interface Props {
    manager: TableManagerInstance
}

const props = defineProps<Props>()
const emit = defineEmits<{ (e: 'refresh'): void }>()

const { t } = useI18n()
const formRef = useTemplateRef<FormInstance>('formRef')
const loading = ref(false)
const submitting = ref(false)

// 币种下拉选项，后续新增币种只需在此追加（当前仅 USDT）
const currencyOptions = [{ label: 'USDT', value: 'USDT' }]

// 被维护的代理行数据，由列表页在打开弹窗时写入表单扩展数据
const row = computed(() => props.manager.form.extend!['payment'] as { id: number; code: string } | undefined)

const emptyForm = () => ({
    bank: { payee_name: '', account: '', bank_name: '' },
    wallet: { currency: '', address: '' },
})
const form = reactive(emptyForm())

// 依据后端返回的记录（按 type 区分）回填表单，无记录时保持空
const fill = (list: AgentPaymentRow[]) => {
    const next = emptyForm()
    for (const item of list) {
        if (item.type === 'bank') {
            next.bank = { payee_name: item.payee_name ?? '', account: item.account ?? '', bank_name: item.bank_name ?? '' }
        } else if (item.type === 'wallet') {
            next.wallet = { currency: item.currency ?? '', address: item.address ?? '' }
        }
    }
    Object.assign(form, next)
}

// 每次打开弹窗重新拉取该代理的收款账号，避免上次的输入残留
watch(
    () => props.manager.form.operate,
    (operate) => {
        if (operate != 'payment') return
        Object.assign(form, emptyForm())
        formRef.value?.clearValidate()
        if (!row.value) return
        loading.value = true
        getAgentPayments(row.value.id)
            .then((res) => fill(res.data.data.list ?? []))
            .finally(() => {
                loading.value = false
            })
    }
)

// 任一字段有值即视为该方式已启用，需完整填写；全部为空表示清空该方式，允许提交
const validateSection = (values: string[], label: string): boolean => {
    const anyFilled = values.some((v) => v.trim() !== '')
    if (!anyFilled) return true
    if (values.some((v) => v.trim() === '')) {
        ElMessage.warning(t('common.pleaseEnter', { field: label }))
        return false
    }
    return true
}

const submit = () => {
    if (!row.value) return

    const okBank = validateSection([form.bank.payee_name, form.bank.account, form.bank.bank_name], t('promotion.agent.bankInfo'))
    const okWallet = validateSection([form.wallet.currency, form.wallet.address], t('promotion.agent.walletInfo'))
    if (!okBank || !okWallet) return

    submitting.value = true
    saveAgentPayments(row.value!.id, { bank: form.bank, wallet: form.wallet })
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
.w100 {
    width: 100%;
}
</style>
