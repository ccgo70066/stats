<template>
    <div>
        <el-input :model-value="text" readonly>
            <template #append>
                <el-tooltip :content="$t('common.copy')" placement="top">
                    <el-button v-blur :disabled="!text" @click="onCopy">
                        <Icon size="16" color="#606266" name="lucide-copy" />
                    </el-button>
                </el-tooltip>
            </template>
        </el-input>
    </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { CellRendererProps } from '@/components/table/types'
import { copy } from '@/utils/common'

const props = defineProps<CellRendererProps>()
const { t } = useI18n()

// 单元格值可能为数字等非字符串类型，统一转为文本后再展示与复制
const text = computed(() => (props.cellValue === undefined || props.cellValue === null ? '' : String(props.cellValue).trim()))

const onCopy = async () => {
    if (!text.value) return
    const ok = await copy(text.value)
    if (ok) {
        ElMessage.success(t('common.copySuccess'))
    } else {
        ElMessage.error(t('common.copyFailed'))
    }
}
</script>
