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
                    <el-form-item v-if="companyFieldVisible" :label="t('promotion.promoter.companyId')" prop="company_id">
                        <RemoteSelect
                            v-model="formItems.company_id"
                            pk="id"
                            field="name"
                            remote-url="/admin/promotion/company/options"
                            :empty-values="[null, 0]"
                            :value-on-clear="0"
                            @change="onCompanyChange"
                        />
                    </el-form-item>
                    <el-form-item :label="t('promotion.promoter.pId')" prop="p_id">
                        <RemoteSelect
                            v-model="formItems.p_id"
                            pk="id"
                            field="name"
                            remote-url="/admin/promotion/promoter/options"
                            :empty-values="[null, 0]"
                            :value-on-clear="0"
                            :disabled="!formItems.company_id"
                            :remote-wheres="parentWheres"
                            :placeholder="
                                formItems.company_id
                                    ? t('common.pleaseSelect', { field: t('promotion.promoter.pId') })
                                    : t('promotion.promoter.pIdDisabledTip')
                            "
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.promoter.adminUsername')" prop="admin_username">
                        <el-input
                            v-if="manager.form.operate === 'create'"
                            v-model="formItems.admin_username"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.promoter.adminUsername') })"
                        />
                        <el-input v-else :model-value="formItems.admin?.username" disabled />
                    </el-form-item>

                    <el-form-item :label="t('promotion.promoter.adminPassword')" prop="admin_password">
                        <el-input
                            v-model="formItems.admin_password"
                            type="password"
                            show-password
                            :placeholder="
                                manager.form.operate === 'create'
                                    ? t('common.pleaseEnter', { field: t('promotion.promoter.adminPassword') })
                                    : t('promotion.promoter.adminPasswordHint')
                            "
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.promoter.name')" prop="name">
                        <el-input v-model="formItems.name" :placeholder="t('common.pleaseEnter', { field: t('promotion.promoter.name') })" />
                    </el-form-item>

                    <el-form-item :label="t('common.weigh')" prop="weigh">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.weigh"
                            :placeholder="t('common.pleaseEnter', { field: t('common.weigh') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.promoter.remark')" prop="remark">
                        <el-input
                            @keyup.enter.stop=""
                            @keyup.ctrl.enter="manager.submitForm(formRef)"
                            v-model="formItems.remark"
                            type="textarea"
                            :rows="3"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.promoter.remark') })"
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
import { getMyPromoterCompany } from '@/api/admin/promotion'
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

// 上级仅可选已选公司名下的业务部门（未选公司时下拉已禁用，此处以 0 兜底下发过滤条件）
const parentWheres = computed<ComSearchData[]>(() => [
    {
        field: 'company_id',
        value: formItems.value.company_id ?? 0,
        operator: 'eq',
    },
])

// 用户主动切换公司时清空已选上级（编辑回填不走 change 事件，不影响回显）
const onCompanyChange = () => {
    formItems.value.p_id = 0
}

// 当前用户绑定公司的缓存（拉取一次后长期保留，已绑定时公司字段全程不渲染，
// 避免提交成功关闭抽屉的动画期间表单重渲染导致公司下拉重新挂载而发起多余请求）
const companyLocked = ref(false)

// 绑定公司 ID（锁定后回填新增默认值用）
const lockedCompanyId = ref(0)

// 绑定状态确认中（确认前不渲染公司字段，避免锁定账号闪现可编辑公司下拉后又收起）
const companyChecking = ref(false)

// 拉取当前用户绑定的公司：绑定则锁定公司字段；preset 为 true（新增）时同时将公司值预填为绑定公司
const applyMyCompany = async (preset: boolean) => {
    // 已确认过绑定的用户直接复用缓存，不再重复请求 /company
    if (companyLocked.value) {
        companyChecking.value = false
        if (preset) formItems.value.company_id = lockedCompanyId.value
        return
    }
    companyChecking.value = true
    try {
        const res = await getMyPromoterCompany()
        const ids = res.data.data.company_ids ?? []
        if (ids.length > 0) {
            companyLocked.value = true
            lockedCompanyId.value = ids[0]
            if (preset) formItems.value.company_id = ids[0]
        }
    } catch {
        // 未绑定公司或查询失败：保持自由选择
    } finally {
        companyChecking.value = false
    }
}

// 公司字段是否渲染：已绑定用户始终不渲染；未确认绑定时暂不渲染，确认未绑定后恢复
const companyFieldVisible = computed(
    () => !companyLocked.value && (!companyChecking.value || !['create', 'update'].includes(props.manager.form.operate ?? ''))
)

// 监听表单开关：新增/编辑时确认绑定状态（已确认过则走缓存），关闭时不再重置锁定态
watch(
    () => [props.manager.form.operate, props.manager.form.loading] as const,
    ([operate, loading]) => {
        if ((operate !== 'create' && operate !== 'update') || loading) return
        applyMyCompany(operate === 'create')
    },
    { immediate: true }
)

// 公司为必填（远程下拉空值为 0，需自定义校验）；登录账号名与密码仅新增时必填，编辑时账号名为只读展示、密码留空则不修改；名称必填
// 登录账号名与密码长度均需 >= 6 位（编辑态密码留空不校验，填了才校验长度）
const minLenRule = (field: string): FormItemRule => ({
    min: 6,
    message: t('common.minLength', { field, min: 6 }),
    trigger: 'blur',
})
const rules = computed<Partial<Record<string, FormItemRule[]>>>(() => {
    const result: Partial<Record<string, FormItemRule[]>> = {
        company_id: [
            {
                required: true,
                trigger: 'change',
                validator: (rule: any, val: any, callback: Function) => {
                    if (!val) {
                        return callback(new Error(t('common.pleaseSelect', { field: t('promotion.promoter.companyId') })))
                    }
                    return callback()
                },
            },
        ],
        // 名称必填
        name: [buildValidatorRule({ name: 'required', title: t('promotion.promoter.name') })],
        // 密码长度校验新增/编辑都适用（编辑态非必填，留空时 async-validator 自动跳过）
        admin_password: [minLenRule(t('promotion.promoter.adminPassword'))],
    }

    if (props.manager.form.operate === 'create') {
        result.admin_username = [
            buildValidatorRule({ name: 'required', title: t('promotion.promoter.adminUsername') }),
            minLenRule(t('promotion.promoter.adminUsername')),
        ]
        result.admin_password = [
            buildValidatorRule({ name: 'required', title: t('promotion.promoter.adminPassword') }),
            minLenRule(t('promotion.promoter.adminPassword')),
        ]
    }

    return result
})
</script>

<style scoped lang="scss"></style>
