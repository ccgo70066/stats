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
                    <el-form-item :label="t('promotion.promoter.companyId')" prop="company_id">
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
                    <el-form-item :label="t('promotion.promoter.pId')" prop="p_id">
                        <RemoteSelect
                            v-model="formItems.p_id"
                            pk="id"
                            field="name"
                            remote-url="/admin/promotion/promoter/list"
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
import RemoteSelect from '@/components/agInput/components/remoteSelect.vue'
import { useConfig } from '@/stores/config'
import { buildValidatorRule } from '@/utils/validate'
import type { FormItemRule } from 'element-plus'
import { computed, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'

interface Props {
    manager: TableManagerInstance
}

const props = defineProps<Props>()
const formItems = defineModel<AnyObj>('formItems', { required: true })

const config = useConfig()
const formRef = useTemplateRef('formRef')

const { t } = useI18n()

// 上级仅可选已选公司名下的专员（未选公司时下拉已禁用，此处以 0 兜底下发过滤条件）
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

// 公司为必填（远程下拉空值为 0，需自定义校验）；登录账号名与密码仅新增时必填，编辑时账号名为只读展示、密码留空则不修改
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
    }

    if (props.manager.form.operate === 'create') {
        result.admin_username = [buildValidatorRule({ name: 'required', title: t('promotion.promoter.adminUsername') })]
        result.admin_password = [buildValidatorRule({ name: 'required', title: t('promotion.promoter.adminPassword') })]
    }

    return result
})
</script>

<style scoped lang="scss"></style>
