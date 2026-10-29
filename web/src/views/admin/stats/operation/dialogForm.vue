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
                    <el-form-item :label="t('stats.operation.channelId')" prop="channel_id">
                        <RemoteSelect
                            v-model="formItems.channel_id"
                            pk="id"
                            field="name"
                            remote-url="/admin/promotion/channel/list"
                            :empty-values="[null, 0]"
                            :value-on-clear="0"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.operation.date')" prop="date">
                        <el-date-picker
                            class="w100"
                            v-model="formItems.date"
                            value-format="YYYY-MM-DDTHH:mm:ssZ"
                            type="date"
                            :placeholder="t('common.pleaseSelect', { field: t('stats.operation.date') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.operation.count')" prop="count">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.count"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.operation.count') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.operation.paid')" prop="paid">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.paid"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.operation.paid') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.operation.share')" prop="share">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.share"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.operation.share') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.operation.active')" prop="active">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.active"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.operation.active') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.operation.amount')" prop="amount">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.amount"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.operation.amount') })"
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
    date: [buildValidatorRule({ name: 'date', title: t('stats.operation.date') })],
    count: [buildValidatorRule({ name: 'number', title: t('stats.operation.count') })],
    paid: [buildValidatorRule({ name: 'number', title: t('stats.operation.paid') })],
    share: [buildValidatorRule({ name: 'number', title: t('stats.operation.share') })],
    active: [buildValidatorRule({ name: 'number', title: t('stats.operation.active') })],
    amount: [buildValidatorRule({ name: 'number', title: t('stats.operation.amount') })],
}
</script>

<style scoped lang="scss"></style>
