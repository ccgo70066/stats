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
                    <el-form-item :label="t('promotion.channel.companyId')" prop="company_id">
                        <RemoteSelect
                            v-model="formItems.company_id"
                            pk="id"
                            field="name"
                            remote-url="/admin/promotion/company/list"
                            :empty-values="[null, 0]"
                            :value-on-clear="0"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.channel.promoterId')" prop="promoter_id">
                        <RemoteSelect
                            v-model="formItems.promoter_id"
                            pk="id"
                            field="name"
                            remote-url="/admin/promotion/promoter/list"
                            :empty-values="[null, 0]"
                            :value-on-clear="0"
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
