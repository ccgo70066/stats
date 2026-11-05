<template>
    <!-- 奖惩对话框：弹窗内选择奖励 / 惩罚 / 后台充值，前两项调整主播余额并写入资金明细，后台充值只生成订单 -->
    <el-drawer class="ag-operate-dialog" :close-on-click-modal="false" :model-value="visible" @close="manager.toggleForm" width="460px">
        <template #header>
            <div class="title">{{ t('user.list.rewardPunish') }}</div>
        </template>
        <div class="balance-tip">
            <el-alert :type="form.direction == 'punish' ? 'warning' : 'info'" :closable="false" show-icon :title="tip" />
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
                    <!-- 后台充值与奖励共用 user/reward 节点，有奖励权限即可见 -->
                    <el-radio v-if="canReward" value="recharge" :border="true">{{ t('user.list.backendRecharge') }}</el-radio>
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
import { BalanceOp, punishUser, rewardUser } from '@/api/admin/user'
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
// 后台充值与奖励同受 user/reward 节点控制，仍走奖励接口（提交时由 type 区分）
const canReward = computed(() => auth('reward'))
const canPunish = computed(() => auth('punish'))

type Direction = 'reward' | 'recharge' | 'punish'
const form = reactive<{ direction: Direction; amount: number | undefined; comment: string }>({
    direction: 'reward',
    amount: undefined,
    comment: '',
})

// 提示文案与操作类型联动，仅惩罚为警示色
const tip = computed(() => {
    if (form.direction == 'punish') return t('user.list.punishTip')
    if (form.direction == 'recharge') return t('user.list.rechargeTip')
    return t('user.list.rewardTip')
})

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
        // 惩罚走独立接口，奖励与后台充值共用奖励接口（后台充值不改余额，仅生成充值订单并投递队列）
        const submit =
            form.direction == 'punish'
                ? punishUser(row.value!.id, payload)
                : rewardUser(row.value!.id, {
                      ...payload,
                      type: form.direction == 'recharge' ? BalanceOp.recharge : BalanceOp.reward,
                  })
        submit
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
