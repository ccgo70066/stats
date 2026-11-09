<template>
    <!-- 设置业务员经验对话框 -->
    <el-drawer
        class="ag-operate-dialog"
        :close-on-click-modal="false"
        :model-value="manager.form.operate == 'set_score'"
        @close="manager.toggleForm"
        width="460px"
    >
        <template #header>
            <div class="title">{{ t('promotion.channel.setScore') }}</div>
        </template>
        <div class="set-score-tip">
            <el-alert type="info" :closable="false" show-icon :title="t('promotion.channel.setScoreTip')" />
        </div>
        <el-form ref="formRef" :model="form" :rules="rules" label-position="top" @submit.prevent="">
            <el-form-item :label="t('promotion.channel.name')">
                <span>{{ row?.name }}</span>
            </el-form-item>

            <el-form-item :label="t('promotion.channel.currentScore')">
                <span>{{ row?.score ?? 0 }}/Lv{{ row?.level }}</span>
            </el-form-item>

            <el-form-item :label="t('promotion.channel.setLevel')" prop="level_id">
                <RemoteSelect
                    v-model="form.level_id"
                    pk="id"
                    field="name"
                    remote-url="/admin/promotion/level/list"
                    :empty-values="[null, 0]"
                    :value-on-clear="null"
                    :placeholder="t('common.pleaseSelect', { field: t('promotion.channel.setLevel') })"
                />
            </el-form-item>

            <el-form-item :label="t('promotion.channel.reason')" prop="memo">
                <el-input
                    @keyup.enter.stop=""
                    @keyup.ctrl.enter="submit"
                    v-model="form.memo"
                    type="textarea"
                    :rows="3"
                    maxlength="255"
                    show-word-limit
                    :placeholder="t('common.pleaseEnter', { field: t('promotion.channel.reason') })"
                />
            </el-form-item>
        </el-form>
        <template #footer>
            <el-button v-blur @click="manager.toggleForm()">{{ t('common.cancel') }}</el-button>
            <el-button v-blur type="primary" :loading="submitting" @click="submit">{{ t('common.confirm') }}</el-button>
        </template>
    </el-drawer>
</template>

<script setup lang="ts">
import { setChannelScore } from '@/api/admin/promotion'
import RemoteSelect from '@/components/agInput/components/remoteSelect.vue'
import { buildValidatorRule } from '@/utils/validate'
import type { FormInstance, FormItemRule } from 'element-plus'
import { computed, reactive, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'

interface Props {
    manager: TableManagerInstance
}

const props = defineProps<Props>()
const emit = defineEmits<{ (e: 'refresh'): void }>()

const { t } = useI18n()
const formRef = useTemplateRef<FormInstance>('formRef')
const submitting = ref(false)

// 被设置的业务员行数据，由列表页在打开弹窗时写入表单扩展数据
const row = computed(() => props.manager.form.extend!['set_score'] as TableRow | undefined)

const form = reactive<{ level_id: number | null; memo: string }>({
    level_id: null,
    memo: '',
})

const rules = computed<Partial<Record<string, FormItemRule[]>>>(() => ({
    level_id: [
        buildValidatorRule({
            name: 'required',
            title: t('promotion.channel.setLevel'),
            trigger: 'change',
            message: t('common.pleaseSelect', { field: t('promotion.channel.setLevel') }),
        }),
    ],
    memo: [buildValidatorRule({ name: 'required', title: t('promotion.channel.reason') })],
}))

// 每次打开弹窗重置表单，避免上次的输入残留
watch(
    () => props.manager.form.operate,
    (operate) => {
        if (operate == 'set_score') {
            form.level_id = null
            form.memo = ''
            formRef.value?.clearValidate()
        }
    }
)

const submit = () => {
    const formEl = formRef.value
    if (!row.value || !formEl) return

    formEl.validate((valid: boolean) => {
        if (!valid) return

        submitting.value = true
        setChannelScore(row.value!.id, { level_id: Number(form.level_id), memo: form.memo })
            .then(() => {
                props.manager.toggleForm()
                emit('refresh')
            })
            .finally(() => {
                submitting.value = false
            })
    })
}
</script>

<style scoped lang="scss">
.set-score-tip {
    margin-bottom: 14px;
}
</style>
