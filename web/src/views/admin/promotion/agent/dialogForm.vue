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
                    <el-form-item :label="t('promotion.agent.userId')" prop="user_id">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.user_id"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.userId') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.agent.code')" prop="code">
                        <el-input v-model="formItems.code" :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.code') })" />
                    </el-form-item>

                    <el-form-item :label="t('promotion.agent.balance')" prop="balance">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.balance"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.balance') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.agent.totalAmount')" prop="total_amount">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.total_amount"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.totalAmount') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.agent.score')" prop="score">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.score"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.score') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.agent.level')" prop="level">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.level"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.level') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.agent.totalRecharge')" prop="total_recharge">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.total_recharge"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.totalRecharge') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.agent.totalCount')" prop="total_count">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.total_count"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.totalCount') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.agent.remark')" prop="remark">
                        <el-input
                            @keyup.enter.stop=""
                            @keyup.ctrl.enter="manager.submitForm(formRef)"
                            v-model="formItems.remark"
                            type="textarea"
                            :rows="3"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.agent.remark') })"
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
import { useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'

interface Props {
    manager: TableManagerInstance
}

defineProps<Props>()
const formItems = defineModel<AnyObj>('formItems', { required: true })

const config = useConfig()
const formRef = useTemplateRef('formRef')

const { t } = useI18n()

const rules: Partial<Record<string, FormItemRule[]>> = {
    user_id: [buildValidatorRule({ name: 'number', title: t('promotion.agent.userId') })],
    code: [buildValidatorRule({ name: 'required', title: t('promotion.agent.code') })],
    balance: [buildValidatorRule({ name: 'number', title: t('promotion.agent.balance') })],
    total_amount: [buildValidatorRule({ name: 'number', title: t('promotion.agent.totalAmount') })],
    score: [buildValidatorRule({ name: 'number', title: t('promotion.agent.score') })],
    level: [buildValidatorRule({ name: 'number', title: t('promotion.agent.level') })],
    total_recharge: [buildValidatorRule({ name: 'number', title: t('promotion.agent.totalRecharge') })],
    total_count: [buildValidatorRule({ name: 'number', title: t('promotion.agent.totalCount') })],
    remark: [buildValidatorRule({ name: 'required', title: t('promotion.agent.remark') })],
}
</script>

<style scoped lang="scss"></style>
