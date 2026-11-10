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
                    <el-form-item :label="t('promotion.balancelog.channelId')" prop="channel_id">
                        <RemoteSelect
                            v-model="formItems.channel_id"
                            pk="id"
                            field="name"
                            remote-url="/admin/promotion/channel/options"
                            :empty-values="[null, 0]"
                            :value-on-clear="0"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.balancelog.amount')" prop="amount">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.amount"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.balancelog.amount') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.balancelog.before')" prop="before">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.before"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.balancelog.before') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.balancelog.after')" prop="after">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.after"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.balancelog.after') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.balancelog.memo')" prop="memo">
                        <el-input v-model="formItems.memo" :placeholder="t('common.pleaseEnter', { field: t('promotion.balancelog.memo') })" />
                    </el-form-item>

                    <el-form-item :label="t('promotion.balancelog.adminId')" prop="admin_id">
                        <RemoteSelect
                            v-model="formItems.admin_id"
                            pk="id"
                            field="username"
                            remote-url="/admin/auth/admin/list"
                            :empty-values="[null, 0]"
                            :value-on-clear="0"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.balancelog.created_at')" prop="created_at">
                        <el-date-picker
                            class="w100"
                            v-model="formItems.created_at"
                            type="datetime"
                            value-format="YYYY-MM-DD HH:mm:ss"
                            :placeholder="t('common.pleaseSelect', { field: t('promotion.balancelog.created_at') })"
                        />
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
    amount: [buildValidatorRule({ name: 'number', title: t('promotion.balancelog.amount') })],
    before: [buildValidatorRule({ name: 'number', title: t('promotion.balancelog.before') })],
    after: [buildValidatorRule({ name: 'number', title: t('promotion.balancelog.after') })],
}
</script>

<style scoped lang="scss"></style>
