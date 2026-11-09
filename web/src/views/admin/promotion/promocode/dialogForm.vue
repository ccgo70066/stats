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
                    <!-- 所属用户：远程下拉数据源经数据权限收窄，仅可选当前管理员可见业务员下的用户 -->
                    <el-form-item :label="t('promotion.promocode.userId')" prop="user_id">
                        <RemoteSelect
                            v-model="formItems.user_id"
                            pk="id"
                            field="nickname"
                            remote-url="/admin/user/options"
                            :remote-search-fields="['id', 'nickname']"
                            :empty-values="[null, 0]"
                            :value-on-clear="0"
                            :placeholder="t('common.pleaseSelect', { field: t('promotion.promocode.userId') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.promocode.code')" prop="code">
                        <el-input
                            v-model="formItems.code"
                            maxlength="50"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.promocode.code') })"
                        />
                    </el-form-item>

                    <el-form-item :label="t('promotion.promocode.type')" prop="type">
                        <el-radio-group v-model="formItems.type">
                            <el-radio :value="1">{{ t('promotion.promocode.typeRatio') }}</el-radio>
                            <el-radio :value="2">{{ t('promotion.promocode.typeFixed') }}</el-radio>
                        </el-radio-group>
                    </el-form-item>

                    <el-form-item :label="t('promotion.promocode.value')" prop="value">
                        <el-input-number
                            class="w100"
                            controls-position="right"
                            v-model="formItems.value"
                            :min="0"
                            :precision="2"
                            :max="valueMax"
                            :placeholder="t('common.pleaseEnter', { field: t('promotion.promocode.value') })"
                        />
                        <div class="ag-form-item-tip" v-if="isRatio && ratioLimitEnabled">
                            {{ t('promotion.promocode.ratioLimitTip', { max: ratioLimit }) }}
                        </div>
                    </el-form-item>

                    <el-form-item :label="t('common.status')" prop="status">
                        <el-radio-group v-model="formItems.status">
                            <el-radio :value="1">{{ t('promotion.promocode.statusEnabled') }}</el-radio>
                            <el-radio :value="0">{{ t('promotion.promocode.statusDisabled') }}</el-radio>
                        </el-radio-group>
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
import { getPromocodeMaxLimit } from '@/api/admin/promotion'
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

// 比例类型封顶值：取业务库 aa_config 的 promocode_max_limit，仅在「比例」类型下限制输入上限
const ratioLimit = ref(0)
// 配置是否存在且可解析：缺失时不设上限，交由后端与业务系统兜底
const ratioLimitEnabled = ref(false)

const isRatio = computed(() => formItems.value.type === 1)
// 仅比例类型封顶，固定类型（金额）不设上限
const valueMax = computed(() => (isRatio.value && ratioLimitEnabled.value ? ratioLimit.value : undefined))

// 拉取封顶值，失败时保持不设上限
const fetchRatioLimit = async () => {
    try {
        const res = await getPromocodeMaxLimit()
        ratioLimit.value = res.data.data.max_limit ?? 0
        ratioLimitEnabled.value = !!res.data.data.enabled
    } catch {
        ratioLimitEnabled.value = false
    }
}

// 表单打开时拉取封顶值（每次打开刷新，以反映业务库配置的最新变化）
watch(
    () => [props.manager.form.operate, props.manager.form.loading] as const,
    ([operate, loading]) => {
        if ((operate !== 'create' && operate !== 'update') || loading) return
        fetchRatioLimit()
    },
    { immediate: true }
)

const rules: Partial<Record<string, FormItemRule[]>> = {
    user_id: [buildValidatorRule({ name: 'required', title: t('promotion.promocode.userId') })],
    code: [buildValidatorRule({ name: 'required', title: t('promotion.promocode.code') })],
    type: [buildValidatorRule({ name: 'required', title: t('promotion.promocode.type') })],
    value: [buildValidatorRule({ name: 'number', title: t('promotion.promocode.value') })],
}
</script>

<style scoped lang="scss">
.ag-form-item-tip {
    width: 100%;
    color: var(--el-text-color-secondary);
    font-size: 12px;
    line-height: 1.4;
}
</style>
