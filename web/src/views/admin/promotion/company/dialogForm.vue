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
                    <el-form-item :label="t('promotion.company.adminUsername')" prop="admin_username">
                        <el-input
                            v-if="manager.form.operate === 'create'"
                            v-model="formItems.admin_username"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.company.adminUsername') })"
                        />
                        <el-input v-else :model-value="formItems.admin?.username" disabled />
                    </el-form-item>

                    <el-form-item :label="t('promotion.company.adminPassword')" prop="admin_password">
                        <el-input
                            v-model="formItems.admin_password"
                            type="password"
                            show-password
                            :placeholder="
                                manager.form.operate === 'create'
                                    ? t('common.pleaseEnter', { field: t('promotion.company.adminPassword') })
                                    : t('promotion.company.adminPasswordHint')
                            "
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.company.name')" prop="name">
                        <el-input v-model="formItems.name" :placeholder="t('common.pleaseEnter', { field: t('promotion.company.name') })" />
                    </el-form-item>

                    <el-form-item :label="t('promotion.company.contact')" prop="contact">
                        <el-input v-model="formItems.contact" :placeholder="t('common.pleaseEnter', { field: t('promotion.company.contact') })" />
                    </el-form-item>

                    <el-form-item :label="t('promotion.company.mobile')" prop="mobile">
                        <el-input v-model="formItems.mobile" :placeholder="t('common.pleaseEnter', { field: t('promotion.company.mobile') })" />
                    </el-form-item>

                    <el-form-item :label="t('promotion.company.remark')" prop="remark">
                        <el-input
                            @keyup.enter.stop=""
                            @keyup.ctrl.enter="manager.submitForm(formRef)"
                            v-model="formItems.remark"
                            type="textarea"
                            :rows="3"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.company.remark') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('common.weigh')" prop="weigh">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.weigh"
                            :placeholder="t('common.pleaseEnter', { field: t('common.weigh') })"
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

// 登录账号名与密码仅新增时必填；编辑时账号名为只读展示、密码留空则不修改
// 两者长度均需 >= 6 位（编辑态密码留空不校验，填了才校验长度）
const minLenRule = (field: string): FormItemRule => ({
    min: 6,
    message: t('common.minLength', { field, min: 6 }),
    trigger: 'blur',
})
const rules = computed<Partial<Record<string, FormItemRule[]>>>(() =>
    props.manager.form.operate === 'create'
        ? {
              name: [buildValidatorRule({ name: 'required', title: t('promotion.company.name') })],
              admin_username: [
                  buildValidatorRule({ name: 'required', title: t('promotion.company.adminUsername') }),
                  minLenRule(t('promotion.company.adminUsername')),
              ],
              admin_password: [
                  buildValidatorRule({ name: 'required', title: t('promotion.company.adminPassword') }),
                  minLenRule(t('promotion.company.adminPassword')),
              ],
          }
        : {
              name: [buildValidatorRule({ name: 'required', title: t('promotion.company.name') })],
              admin_password: [minLenRule(t('promotion.company.adminPassword'))],
          }
)
</script>

<style scoped lang="scss"></style>
