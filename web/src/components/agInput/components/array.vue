<template>
    <div class="w100">
        <el-row :gutter="10">
            <el-col v-for="f in fields" :key="'h-' + f.key" :span="fieldSpan" class="ag-array-cell">{{ f.title }}</el-col>
            <el-col :span="2" class="ag-array-action1" style="display: flex; align-items: center">
                <el-button v-blur size="small" @click="onAddArrayItem" icon="el-icon-plus" circle />
            </el-col>
        </el-row>
        <el-row class="ag-array-item" v-for="(item, idx) in list" :gutter="10" :key="idx">
            <el-col v-for="f in fields" :key="f.key" :span="fieldSpan">
                <el-input v-model="item[f.key]"></el-input>
            </el-col>
            <el-col :span="actionSpan">
                <el-button v-blur @click="onDelArrayItem(idx)" size="small" icon="el-icon-delete" circle />
            </el-col>
        </el-row>
    </div>
</template>

<script setup lang="ts">
import { computed, reactive } from 'vue'
import { useI18n } from 'vue-i18n'

interface Props {
    keyTitle?: string
    valueTitle?: string
    // 动态字段定义：{ 字段名: 列标题 }，例如 { t1: '标题', v1: '数值', r1: '概率' }
    // 传入时模型值为 Array<Record<字段名, string>>；未传入时回退到 key/value 两列
    fields?: Record<string, string>
}
type AgInputArrayItem = Record<string, any>

const { t } = useI18n()

const props = withDefaults(defineProps<Props>(), {
    keyTitle: '',
    valueTitle: '',
    fields: undefined,
})

const model = defineModel<AgInputArrayItem[] | null>({ default: () => [] })
const list = computed<AgInputArrayItem[]>(() => model.value ?? [])

const state = reactive({
    keyTitle: props.keyTitle ? props.keyTitle : t('common.arrayKey'),
    valueTitle: props.valueTitle ? props.valueTitle : t('common.arrayValue'),
})

// 归一化字段定义：优先使用传入的 fields，否则回退到 key/value 双列
const fields = computed<{ key: string; title: string }[]>(() => {
    if (props.fields && Object.keys(props.fields).length > 0) {
        return Object.entries(props.fields).map(([key, title]) => ({ key, title: String(title ?? '') }))
    }
    return [
        { key: 'key', title: state.keyTitle },
        { key: 'value', title: state.valueTitle },
    ]
})

// 依据字段数量分配列宽，末尾留给删除按钮
const fieldSpan = computed(() => {
    const n = fields.value.length
    if (n <= 1) return 20
    if (n === 2) return 10
    if (n === 3) return 7
    return Math.max(3, Math.floor(20 / n))
})
const actionSpan = computed(() => Math.max(2, 24 - fieldSpan.value * fields.value.length))

const buildEmptyItem = (): AgInputArrayItem => {
    const item: AgInputArrayItem = {}
    for (const f of fields.value) item[f.key] = ''
    return item
}

const onAddArrayItem = () => {
    model.value = [...(model.value ?? []), buildEmptyItem()]
}

const onDelArrayItem = (idx: number) => {
    model.value = (model.value ?? []).filter((_, i) => i !== idx)
}
</script>

<style scoped lang="scss">
.ag-array-cell {
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 5px 0;
    color: var(--el-text-color-secondary);
}
.ag-array-item {
    margin-bottom: 6px;
}
.ag-add-array-item {
    float: right;
}
</style>
