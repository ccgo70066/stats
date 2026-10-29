<template>
    <!-- 对话框表单 -->
    <el-drawer
        class="ag-operate-dialog"
        :close-on-click-modal="false"
        :model-value="['create', 'update'].includes(manager.form.operate!)"
        @close="manager.toggleForm"
        :destroy-on-close="true"
        :draggable="true"
        size="45%"
    >
        <template #header>
            <div class="title">
                {{ manager.form.operate == 'create' ? t('common.add') : t('common.edit') }}
            </div>
        </template>
        <el-scrollbar v-loading="manager.form.loading" class="ag-table-form-scrollbar">
            <div
                class="ag-operate-form"
                :class="'ag-' + manager.form.operate + '-form'"
                :style="config.layout.shrink ? '' : 'width: calc(100% - ' + manager.form.labelWidth! / 2 + 'px)'"
            >
                <el-form
                    ref="formRef"
                    @submit.prevent=""
                    @keyup.enter="manager.submitForm(formRef)"
                    :model="formItems"
                    :label-position="config.layout.shrink ? 'top' : 'right'"
                    :label-width="manager.form.labelWidth + 'px'"
                    :rules="rules"
                    v-if="!manager.form.loading"
                >
                    <el-form-item v-if="companyFieldVisible" :label="t('promotion.channel.companyId')" prop="company_id">
                        <RemoteSelect
                            v-model="formItems.company_id"
                            pk="id"
                            field="name"
                            remote-url="/admin/promotion/company/list"
                            :empty-values="[null, 0]"
                            :value-on-clear="0"
                            @change="onCompanyChange"
                        />
                    </el-form-item>

                    <el-form-item v-if="promoterFieldVisible" :label="t('promotion.channel.promoterId')" prop="promoter_id">
                        <RemoteSelect
                            v-model="formItems.promoter_id"
                            pk="id"
                            field="name"
                            remote-url="/admin/promotion/promoter/list"
                            :empty-values="[null, 0]"
                            :value-on-clear="0"
                            :disabled="!promoterCompanyId"
                            :remote-wheres="promoterWheres"
                            :placeholder="
                                promoterCompanyId
                                    ? t('common.pleaseSelect', { field: t('promotion.channel.promoterId') })
                                    : t('promotion.channel.promoterDisabledTip')
                            "
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.channel.name')" prop="name">
                        <el-input v-model="formItems.name" :placeholder="t('common.pleaseEnter', { field: t('promotion.channel.name') })" />
                    </el-form-item>

                    <el-form-item :label="t('promotion.channel.code')" prop="code">
                        <el-input v-model="formItems.code" :placeholder="t('common.pleaseEnter', { field: t('promotion.channel.code') })" />
                    </el-form-item>

                    <el-form-item :label="t('promotion.channel.username')" prop="username">
                        <el-input v-model="formItems.username" :placeholder="t('common.pleaseEnter', { field: t('promotion.channel.username') })" />
                    </el-form-item>

                    <el-form-item :label="t('promotion.channel.password')" prop="password">
                        <el-input
                            v-model="formItems.password"
                            type="password"
                            show-password
                            :placeholder="
                                manager.form.operate === 'create'
                                    ? t('common.pleaseEnter', { field: t('promotion.channel.password') })
                                    : t('promotion.channel.passwordHint')
                            "
                        />
                    </el-form-item>

<!--                     <el-form-item :label="t('promotion.channel.score')" prop="score"> -->
<!--                         <el-input-number -->
<!--                             class="w100" -->
<!--                             controls-position="right" -->
<!--                             v-model="formItems.score" -->
<!--                             :placeholder="t('common.pleaseEnter', { field: t('promotion.channel.score') })" -->
<!--                         /> -->
<!--                     </el-form-item> -->

<!--                     <el-form-item :label="t('promotion.channel.level')" prop="level"> -->
<!--                         <el-input-number -->
<!--                             class="w100" -->
<!--                             controls-position="right" -->
<!--                             v-model="formItems.level" -->
<!--                             :placeholder="t('common.pleaseEnter', { field: t('promotion.channel.level') })" -->
<!--                         /> -->
<!--                     </el-form-item> -->

<!--                     <el-form-item :label="t('promotion.channel.totalRecharge')" prop="total_recharge"> -->
<!--                         <el-input-number -->
<!--                             class="w100" -->
<!--                             controls-position="right" -->
<!--                             v-model="formItems.total_recharge" -->
<!--                             :placeholder="t('common.pleaseEnter', { field: t('promotion.channel.totalRecharge') })" -->
<!--                         /> -->
<!--                     </el-form-item> -->

<!--                     <el-form-item :label="t('promotion.channel.totalCount')" prop="total_count"> -->
<!--                         <el-input-number -->
<!--                             class="w100" -->
<!--                             controls-position="right" -->
<!--                             v-model="formItems.total_count" -->
<!--                             :placeholder="t('common.pleaseEnter', { field: t('promotion.channel.totalCount') })" -->
<!--                         /> -->
<!--                     </el-form-item> -->

<!--                     <el-form-item :label="t('promotion.channel.userId')" prop="user_id"> -->
<!--                         <el-input-number -->
<!--                             class="w100" -->
<!--                             controls-position="right" -->
<!--                             v-model="formItems.user_id" -->
<!--                             :placeholder="t('common.pleaseEnter', { field: t('promotion.channel.userId') })" -->
<!--                         /> -->
<!--                     </el-form-item> -->

                    <el-form-item :label="t('common.weigh')" prop="weigh">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.weigh"
                            :placeholder="t('common.pleaseEnter', { field: t('common.weigh') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.channel.remark')" prop="remark">
                        <el-input
                            @keyup.enter.stop=""
                            @keyup.ctrl.enter="manager.submitForm(formRef)"
                            v-model="formItems.remark"
                            type="textarea"
                            :rows="3"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.channel.remark') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('common.status')" prop="status">
                        <el-switch v-model="formItems.status" />
                    </el-form-item>
                </el-form>
            </div>
        </el-scrollbar>
        <template #footer>
            <div :style="'width: calc(100% - ' + manager.form.labelWidth! / 1.8 + 'px)'">
                <el-button v-blur @click="manager.toggleForm()">{{ t('common.cancel') }}</el-button>
                <el-button v-blur :loading="manager.form.submitLoading" @click="manager.submitForm(formRef)" type="primary">
                    {{ manager.form.operatePKs && manager.form.operatePKs.length > 1 ? t('common.saveAndContinue') : t('common.save') }}
                </el-button>
            </div>
        </template>
    </el-drawer>
</template>

<script setup lang="ts">
import { getMyChannelIdentity } from '@/api/admin/promotion'
import RemoteSelect from '@/components/agInput/components/remoteSelect.vue'
import { useConfig } from '@/stores/config'
import { buildValidatorRule } from '@/utils/validate'
import type { FormItemRule } from 'element-plus'
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'

interface Props {
    manager: TableManagerInstance
}

const props = defineProps<Props>()
const formItems = defineModel<AnyObj>('formItems', { required: true })

const config = useConfig()
const formRef = useTemplateRef('formRef')

const { t } = useI18n()

// 当前用户绑定身份（仅拉取一次后长期保留，已锁定的字段全程不渲染，避免提交成功关闭抽屉的
// 动画期间表单重渲染导致远程下拉重新挂载，触发无权限的 company/list、promoter/list 请求）
const lockedCompanyId = ref(0)
const lockedPromoterId = ref(0)
const identityLoaded = ref(false)

// 绑定状态确认中（确认前不渲染公司与对接专员字段，避免误发无权限的远程请求）
const identityChecking = ref(false)

// 公司已绑定 → 隐藏公司字段；对接专员已绑定 → 隐藏公司和对接专员字段（公司取专员所属公司）
const companyLocked = computed(() => lockedCompanyId.value > 0)
const promoterLocked = computed(() => lockedPromoterId.value > 0)

// 新增态预填绑定值（编辑态保留记录原值）
const applyLocked = (preset: boolean) => {
    if (!preset) return
    if (companyLocked.value) formItems.value.company_id = lockedCompanyId.value
    if (promoterLocked.value) formItems.value.promoter_id = lockedPromoterId.value
}

// 拉取当前用户的绑定身份，失败时保持自由选择
const applyMyIdentity = async (preset: boolean) => {
    // 已确认过绑定身份的用户直接复用缓存，不再重复请求 /identity
    if (identityLoaded.value) {
        applyLocked(preset)
        return
    }
    identityChecking.value = true
    try {
        const res = await getMyChannelIdentity()
        lockedCompanyId.value = res.data.data.company_id ?? 0
        lockedPromoterId.value = res.data.data.promoter_id ?? 0
        identityLoaded.value = true
    } catch {
        // 未绑定公司/专员或查询失败：不锁定字段
    } finally {
        // 先预填再结束确认态，保证字段渲染时已携带绑定值
        applyLocked(preset)
        identityChecking.value = false
    }
}

// 表单打开且绑定状态尚未确认时，两个字段都先不渲染
const identityPending = computed(() => identityChecking.value && ['create', 'update'].includes(props.manager.form.operate ?? ''))
const companyFieldVisible = computed(() => !companyLocked.value && !identityPending.value)
const promoterFieldVisible = computed(() => !promoterLocked.value && !identityPending.value)

// 对接专员可用的公司范围：公司字段被锁定时以绑定公司兜底（避免编辑历史 company_id 为 0 的渠道时无法选择专员）
const promoterCompanyId = computed(() => formItems.value.company_id || (companyLocked.value ? lockedCompanyId.value : 0))

// 对接专员与公司已联动：仅可选已选公司名下的专员（未选公司时下拉已禁用，此处以 0 兜底下发过滤条件）
const promoterWheres = computed<ComSearchData[]>(() => [
    {
        field: 'company_id',
        value: promoterCompanyId.value,
        operator: 'eq',
    },
])

// 用户主动切换/清空公司时清空已选对接专员（编辑回填不走 change 事件，不影响回显）
const onCompanyChange = () => {
    formItems.value.promoter_id = 0
}

// 监听表单开关：新增/编辑时确认绑定状态（已确认过则走缓存），仅新增态预填绑定值，编辑态保留记录原值
watch(
    () => [props.manager.form.operate, props.manager.form.loading] as const,
    ([operate, loading]) => {
        if ((operate !== 'create' && operate !== 'update') || loading) return
        applyMyIdentity(operate === 'create')
    },
    { immediate: true }
)

// 登录密码仅新增时必填（提交后由后端加密入库），编辑时留空表示不修改原密码
const rules = computed<Partial<Record<string, FormItemRule[]>>>(() => {
    const result: Partial<Record<string, FormItemRule[]>> = {
        company_id: [buildValidatorRule({ name: 'required', title: t('promotion.channel.companyId') })],
        promoter_id: [buildValidatorRule({ name: 'required', title: t('promotion.channel.promoterId') })],
        name: [buildValidatorRule({ name: 'required', title: t('promotion.channel.name') })],
        code: [buildValidatorRule({ name: 'required', title: t('promotion.channel.code') })],
        username: [buildValidatorRule({ name: 'required', title: t('promotion.channel.username') })],
        score: [buildValidatorRule({ name: 'number', title: t('promotion.channel.score') })],
        level: [buildValidatorRule({ name: 'number', title: t('promotion.channel.level') })],
        total_recharge: [buildValidatorRule({ name: 'number', title: t('promotion.channel.totalRecharge') })],
        total_count: [buildValidatorRule({ name: 'number', title: t('promotion.channel.totalCount') })],
        user_id: [buildValidatorRule({ name: 'number', title: t('promotion.channel.userId') })],
    }

    if (props.manager.form.operate === 'create') {
        result.password = [buildValidatorRule({ name: 'required', title: t('promotion.channel.password') })]
    }

    return result
})
</script>

<style scoped lang="scss"></style>
