<template>
    <div>
        {{ datetime }}
    </div>
</template>

<script setup lang="ts">
import { CellRendererProps } from '@/components/table/types'
import { dayjs } from 'element-plus'
import { computed } from 'vue'

const props = defineProps<CellRendererProps>()

// 日期时间字符串（可带小数秒与尾部时区偏移），如 Go 输出的 RFC3339：2026-11-10T02:00:00+03:00
const dateTimeRe = /^(\d{4}-\d{2}-\d{2})[T ](\d{2}:\d{2}:\d{2})(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?$/

const datetime = computed(() => {
    const value = props.cellValue
    // 零值时间（Go 零值 / MySQL 零日期）与空值统一显示为 "-"
    if (!value || String(value).startsWith('0001-01-01') || String(value).startsWith('0000-00-00')) {
        return '-'
    }
    const format = props.columnConfig.custom?.format ? props.columnConfig.custom.format : 'YYYY-MM-DD HH:mm:ss'
    // 带时区偏移的时间按所属时区的字面量展示，不换算成浏览器所在时区：
    // 先去掉尾部偏移量再以本地时间解析，格式化后的墙钟时间与后端字符串中的原始时间一致
    const matched = String(value).match(dateTimeRe)
    if (matched) {
        return dayjs(`${matched[1]} ${matched[2]}`).format(format)
    }
    return dayjs(value).format(format)
})
</script>
