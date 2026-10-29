<template>
    <!-- 奖惩对话框：弹窗内选择奖励 / 惩罚，提交后调整主播余额并写入资金明细 -->
    <el-drawer class="ag-operate-dialog" :close-on-click-modal="false" :model-value="visible" @close="manager.toggleForm" width="460px">
        <template #header>
            <div class="title">{{ t('user.list.rewardPunish') }}</div>
        </template>
        <div class="balance-tip">
            <el-alert :type="isReward ? 'info' : 'warning'" :closable="false" show-icon :title="tip" />
        </div>
        <el-form ref="formRef" :model="form" :rules="rules" label-width="110px" @submit.prevent="">
            <el-form-item :label="t('user.list.id')">
                <span>{{ row?.id }}</span>
            </el-form-item>

            <el-form-item :label="t('user.list.nickname')">
                <span>{{ row?.nickname }}</span>
            </el-form-item>

            <el-form-item :label="t('user.list.balance')">
                <span>{{ row?.balance ?? 0 }}</span>
            </el-form-item>

            <el-form-item :label="t('user.list.direction')" prop="direction">
                <el-radio-group v-model="form.direction">
                    <el-radio v-if="canReward" value="reward" :border="true">{{ t('user.list.reward') }}</el-radio>
                    <el-radio v-if="canPunish" value="punish" :border="true">{{ t('user.list.punish') }}</el-radio>
                </el-radio-group>
            </el-form-item>

            <el-form-item :label="t('user.list.amount')" prop="amount">
                <el-input-number
                    v-model="form.amount"
                    :min="0.01"
                    :precision="2"
                    :step="1"
                    controls-position="right"
                    class="balance-amount"
                    :placeholder="t('common.pleaseEnter', { field: t('user.list.amount') })"
                />
            </el-form-item>

            <el-form-item :label="t('user.list.comment')" prop="comment">
                <el-input
                    @keyup.enter.stop=""
                    @keyup.ctrl.enter="submit"
                    v-model="form.comment"
                    type="textarea"
                    :rows="3"
                    maxlength="200"
                    show-word-limit
                    :placeholder="t('common.pleaseEnter', { field: t('user.list.comment') })"
                />
            </el-form-item>
        </el-form>
        <template #footer>
            <el-button v-blur @click="manager.toggleForm()">{{ t('common.cancel') }}</el-button>
            <el-button v-blur type="primary" :loading="submitting" @click="submit">{{ t('common.confirm') }}</el-button>
        </template>
    </el-drawer>
</template>

<script setup lang="ts">
import { punishUser, rewardUser } from '@/api/admin/user'
import { auth } from '@/utils/common'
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

const visible = computed(() => props.manager.form.operate == 'balance')

// 被操作的用户行数据，由列表页在打开弹窗时写入表单扩展数据
const row = computed(() => props.manager.form.extend!['balance'] as TableRow | undefined)

// 奖励、惩罚各自独立授权，弹窗内只呈现当前管理员有权限的方向
const canReward = computed(() => auth('reward'))
const canPunish = computed(() => auth('punish'))

type Direction = 'reward' | 'punish'
const form = reactive<{ direction: Direction; amount: number | undefined; comment: string }>({
    direction: 'reward',
    amount: undefined,
    comment: '',
})

const isReward = computed(() => form.direction == 'reward')
const tip = computed(() => (isReward.value ? t('user.list.rewardTip') : t('user.list.punishTip')))

// 每次打开弹窗重置表单，避免上次的输入残留；方向默认取有权限的那一项
watch(visible, (open) => {
    if (!open) return
    form.direction = canReward.value ? 'reward' : 'punish'
    form.amount = undefined
    form.comment = ''
    formRef.value?.clearValidate()
})

const rules = computed<Partial<Record<string, FormItemRule[]>>>(() => ({
    amount: [buildValidatorRule({ name: 'required', title: t('user.list.amount'), trigger: 'change' })],
    comment: [buildValidatorRule({ name: 'required', title: t('user.list.comment') })],
}))

const submit = () => {
    const formEl = formRef.value
    if (!row.value || !formEl) return

    formEl.validate((valid: boolean) => {
        if (!valid) return

        submitting.value = true
        const payload = { amount: Number(form.amount), comment: form.comment }
        const adjust = isReward.value ? rewardUser : punishUser
        adjust(row.value!.id, payload)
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
.balance-tip {
    margin-bottom: 14px;
}

.balance-amount {
    width: 100%;
}
</style>
