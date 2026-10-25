<template>
    <div>
        <template v-if="isArray(cellValue)">
            <template v-for="(tag, idx) in cellValue" :key="idx">
                <el-tag
                    v-if="![null, undefined, ''].includes(tag)"
                    class="m-4"
                    :type="getTagType(tag, columnConfig.custom, idx)"
                    effect="light"
                    size="default"
                    v-bind="invokeTableContextDataFun(props.columnConfig.customRenderAttr?.tag, { row, columnConfig, column, cellValue, index })"
                >
                    {{ !isEmpty(columnConfig.dict) ? (columnConfig.dict[tag] ?? tag) : tag }}
                </el-tag>
            </template>
        </template>
        <template v-else>
            <el-tag
                v-if="![null, undefined, ''].includes(cellValue)"
                :type="getTagType(cellValue, columnConfig.custom, 0)"
                effect="light"
                size="default"
                v-bind="invokeTableContextDataFun(props.columnConfig.customRenderAttr?.tag, { row, columnConfig, column, cellValue, index })"
            >
                {{ !isEmpty(columnConfig.dict) ? (columnConfig.dict[cellValue] ?? cellValue) : cellValue }}
            </el-tag>
        </template>
    </div>
</template>

<script setup lang="ts">
import { invokeTableContextDataFun } from '@/components/table/index'
import { CellRendererProps } from '@/components/table/types'
import { TagProps } from 'element-plus'
import { isArray, isEmpty } from 'lodash-es'

const props = defineProps<CellRendererProps>()

// 调色板：未指定 custom 映射时，按标签在数组中的下标循环取色，同一单元格内相邻标签颜色必然不同
const TAG_PALETTE: TagProps['type'][] = ['success', 'warning', 'danger', 'info', 'primary']

const getTagType = (value: string, custom: any, idx: number): TagProps['type'] => {
    return !isEmpty(custom) && custom[value] ? custom[value] : TAG_PALETTE[idx % TAG_PALETTE.length]
}
</script>

<style scoped lang="scss">
.m-4 {
    margin: 4px;
}
</style>
