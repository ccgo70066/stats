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
                    <el-form-item :label="t('stats.promotion.channelId')" prop="channel_id">
                        <RemoteSelect
                            v-model="formItems.channel_id"
                            pk="id"
                            field="name"
                            remote-url="/admin/promotion/channel/options"
                            :empty-values="[null, 0]"
                            :value-on-clear="0"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.promotion.date')" prop="date">
                        <el-date-picker
                            class="w100"
                            v-model="formItems.date"
                            value-format="YYYY-MM-DDTHH:mm:ssZ"
                            type="date"
                            :placeholder="t('common.pleaseSelect', { field: t('stats.promotion.date') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.promotion.shareRate')" prop="share_rate">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.share_rate"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.promotion.shareRate') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.promotion.totalAmount')" prop="total_amount">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.total_amount"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.promotion.totalAmount') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.promotion.amount')" prop="amount">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.amount"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.promotion.amount') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.promotion.todayRecharge')" prop="today_recharge">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.today_recharge"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.promotion.todayRecharge') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.promotion.yesterdayRecharge')" prop="yesterday_recharge">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.yesterday_recharge"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.promotion.yesterdayRecharge') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.promotion.count')" prop="count">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.count"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.promotion.count') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.promotion.todayCount')" prop="today_count">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.today_count"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.promotion.todayCount') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.promotion.yesterdayCount')" prop="yesterday_count">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.yesterday_count"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.promotion.yesterdayCount') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.promotion.monthCount')" prop="month_count">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.month_count"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.promotion.monthCount') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('stats.promotion.lastMonthCount')" prop="last_month_count">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.last_month_count"
                            :placeholder="t('common.pleaseEnter', { field: t('stats.promotion.lastMonthCount') })"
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
    date: [buildValidatorRule({ name: 'date', title: t('stats.promotion.date') })],
    share_rate: [buildValidatorRule({ name: 'number', title: t('stats.promotion.shareRate') })],
    total_amount: [buildValidatorRule({ name: 'number', title: t('stats.promotion.totalAmount') })],
    amount: [buildValidatorRule({ name: 'number', title: t('stats.promotion.amount') })],
    today_recharge: [buildValidatorRule({ name: 'number', title: t('stats.promotion.todayRecharge') })],
    yesterday_recharge: [buildValidatorRule({ name: 'number', title: t('stats.promotion.yesterdayRecharge') })],
    count: [buildValidatorRule({ name: 'number', title: t('stats.promotion.count') })],
    today_count: [buildValidatorRule({ name: 'number', title: t('stats.promotion.todayCount') })],
    yesterday_count: [buildValidatorRule({ name: 'number', title: t('stats.promotion.yesterdayCount') })],
    month_count: [buildValidatorRule({ name: 'number', title: t('stats.promotion.monthCount') })],
    last_month_count: [buildValidatorRule({ name: 'number', title: t('stats.promotion.lastMonthCount') })],
}
</script>

<style scoped lang="scss"></style>
