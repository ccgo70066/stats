<template>
    <!-- memo 依赖需包含行数据：disabled/attr/popconfirm 等回调均按行求值，
         而渲染 key 在列配置无 prop 时不随行值变化，仅依赖列配置会让刷新后的行状态保持陈旧 -->
    <div v-memo="[props.columnConfig, props.row]">
        <template v-for="(btn, idx) in columnConfig.buttons" :key="idx">
            <template v-if="btn.display ? btn.display(row, columnConfig) : true">
                <!-- 常规按钮 -->
                <el-button
                    v-blur
                    v-if="btn.render == 'basic'"
                    @click="onButtonClick(btn)"
                    :class="btn.class"
                    size="small"
                    class="ag-table-render-buttons-item buttons-ml-6"
                    :type="btn.type"
                    :loading="btn.loading && btn.loading(row, columnConfig)"
                    :disabled="btn.disabled && btn.disabled(row, columnConfig)"
                    v-bind="invokeTableContextDataFun(btn.attr, { row, columnConfig, column, cellValue: btn, index })"
                >
                    <Icon v-if="btn.icon" size="14" color="var(--ag-bg-color-overlay)" :name="btn.icon" />
                    <div v-if="btn.text" class="text">{{ btn.text }}</div>
                </el-button>

                <!-- 带提示信息的按钮 -->
                <el-tooltip
                    v-if="btn.render == 'tip' && ((btn.name == 'edit' && props.manager.auth('update')) || btn.name != 'edit')"
                    :disabled="btn.title && !btn.disabledTip ? false : true"
                    :content="btn.title"
                    placement="top"
                    v-bind="invokeTableContextDataFun(columnConfig.customRenderAttr?.tooltip, { row, columnConfig, column, cellValue: btn, index })"
                >
                    <el-button
                        v-blur
                        @click="onButtonClick(btn)"
                        :class="btn.class"
                        size="small"
                        class="ag-table-render-buttons-item buttons-ml-6"
                        :type="btn.type"
                        :loading="btn.loading && btn.loading(row, columnConfig)"
                        :disabled="btn.disabled && btn.disabled(row, columnConfig)"
                        v-bind="invokeTableContextDataFun(btn.attr, { row, columnConfig, column, cellValue: btn, index })"
                    >
                        <Icon v-if="btn.icon" size="14" color="var(--ag-bg-color-overlay)" :name="btn.icon" />
                        <div v-if="btn.text" class="text">{{ btn.text }}</div>
                    </el-button>
                </el-tooltip>

                <!-- 带确认框的按钮 -->
                <el-popconfirm
                    v-if="btn.render == 'confirm' && ((btn.name == 'delete' && props.manager.auth('delete')) || btn.name != 'delete')"
                    :disabled="btn.disabled && btn.disabled(row, columnConfig)"
                    v-bind="invokeTableContextDataFun(btn.popconfirm, { row, columnConfig, column, cellValue: btn, index })"
                    @confirm="onButtonClick(btn)"
                >
                    <template #reference>
                        <div class="buttons-popconfirm-reference-box buttons-ml-6">
                            <el-tooltip
                                :disabled="btn.title ? false : true"
                                :content="btn.title"
                                placement="top"
                                v-bind="
                                    invokeTableContextDataFun(columnConfig.customRenderAttr?.tooltip, {
                                        row,
                                        columnConfig,
                                        column,
                                        cellValue: btn,
                                        index,
                                    })
                                "
                            >
                                <el-button
                                    v-blur
                                    :class="btn.class"
                                    size="small"
                                    class="ag-table-render-buttons-item"
                                    :type="btn.type"
                                    :loading="btn.loading && btn.loading(row, columnConfig)"
                                    :disabled="btn.disabled && btn.disabled(row, columnConfig)"
                                    v-bind="invokeTableContextDataFun(btn.attr, { row, columnConfig, column, cellValue: btn, index })"
                                >
                                    <Icon v-if="btn.icon" size="14" color="var(--ag-bg-color-overlay)" :name="btn.icon" />
                                    <div v-if="btn.text" class="text">{{ btn.text }}</div>
                                </el-button>
                            </el-tooltip>
                        </div>
                    </template>
                </el-popconfirm>

                <!-- 带提示的可拖拽按钮 -->
                <el-tooltip
                    v-if="btn.render == 'sort' && ((btn.name == 'sort' && props.manager.auth('sort')) || btn.name != 'sort')"
                    :disabled="btn.title && !btn.disabledTip ? false : true"
                    :content="btn.title"
                    placement="top"
                    v-bind="invokeTableContextDataFun(columnConfig.customRenderAttr?.tooltip, { row, columnConfig, column, cellValue: btn, index })"
                >
                    <el-button
                        :class="btn.class"
                        size="small"
                        class="ag-table-render-buttons-item move-button buttons-ml-6"
                        :type="btn.type"
                        :loading="btn.loading && btn.loading(row, columnConfig)"
                        :disabled="btn.disabled && btn.disabled(row, columnConfig)"
                        v-bind="invokeTableContextDataFun(btn.attr, { row, columnConfig, column, cellValue: btn, index })"
                    >
                        <Icon v-if="btn.icon" size="14" color="var(--ag-bg-color-overlay)" :name="btn.icon" />
                        <div v-if="btn.text" class="text">{{ btn.text }}</div>
                    </el-button>
                </el-tooltip>

                <!-- 下拉按钮：子项收进下拉菜单，无可见子项时整体隐藏 -->
                <el-dropdown
                    v-if="btn.render == 'dropdown' && visibleChildren(btn).length"
                    trigger="click"
                    class="ag-table-render-buttons-dropdown buttons-ml-6"
                    @command="(name: string) => onDropdownCommand(btn, name)"
                >
                    <el-button
                        v-blur
                        :class="btn.class"
                        size="small"
                        class="ag-table-render-buttons-item"
                        :type="btn.type"
                        :loading="btn.loading && btn.loading(row, columnConfig)"
                        :disabled="btn.disabled && btn.disabled(row, columnConfig)"
                        v-bind="invokeTableContextDataFun(btn.attr, { row, columnConfig, column, cellValue: btn, index })"
                    >
                        <Icon v-if="btn.icon" size="14" color="var(--ag-bg-color-overlay)" :name="btn.icon" />
                        <div v-if="btn.text" class="text">{{ btn.text }}</div>
                    </el-button>
                    <template #dropdown>
                        <el-dropdown-menu>
                            <el-dropdown-item
                                v-for="(child, cIdx) in visibleChildren(btn)"
                                :key="cIdx"
                                :command="child.name"
                                :disabled="child.disabled && child.disabled(row, columnConfig)"
                            >
                                <Icon v-if="child.icon" size="14" :name="child.icon" style="margin-right: 6px" />
                                <span>{{ child.title || child.text }}</span>
                            </el-dropdown-item>
                        </el-dropdown-menu>
                    </template>
                </el-dropdown>
            </template>
        </template>
    </div>
</template>

<script setup lang="ts">
import { invokeTableContextDataFun } from '@/components/table/index'
import { CellRendererProps } from '@/components/table/types'
import { ElMessageBox } from 'element-plus'

const props = defineProps<CellRendererProps>()

// 执行一个按钮（含下拉子项）的点击行为：自定义 click 优先，否则触发表格内事件
const runButtonAction = (btn: OptButton) => {
    if (typeof btn.click === 'function') {
        btn.click(props.row, props.columnConfig)
        return
    }
    props.manager.handleEvent(btn.name as TableEventName, props)
}

const onButtonClick = (btn: OptButton) => {
    runButtonAction(btn)
}

// 下拉子项按各自的 display 过滤，全部隐藏时下拉整体不渲染
const visibleChildren = (btn: OptButton): OptButton[] => {
    return (btn.children ?? []).filter((child) => (child.display ? child.display(props.row, props.columnConfig) : true))
}

// 下拉菜单项命令分发：子项 render=confirm 时先弹二次确认，确认后再执行
const onDropdownCommand = (btn: OptButton, name: string) => {
    const child = (btn.children ?? []).find((item) => item.name === name)
    if (!child) return

    if (child.render === 'confirm') {
        const attrs: AnyObj = invokeTableContextDataFun(child.popconfirm, {
            row: props.row,
            columnConfig: props.columnConfig,
            column: props.column,
            cellValue: child,
            index: props.index,
        })
        // popconfirm 的 confirmButtonType 为按钮色（如 danger），ElMessageBox 的 type 为语义图标，需将 danger 归一为 error
        const rawType = attrs.confirmButtonType
        const msgType = rawType === 'danger' ? 'error' : rawType || 'warning'
        ElMessageBox.confirm(attrs.title ?? child.title ?? '', child.title ?? '', {
            confirmButtonText: attrs.confirmButtonText,
            cancelButtonText: attrs.cancelButtonText,
            type: msgType,
        })
            .then(() => runButtonAction(child))
            .catch(() => {})
        return
    }

    runButtonAction(child)
}
</script>

<style scoped lang="scss">
.ag-table-render-buttons-item {
    .text {
        font-size: 14px;
    }
    .icon + .text {
        padding-left: 5px;
    }
    &.move-button {
        cursor: move;
    }
    &.el-button--small {
        padding: 5px;
        height: auto;
    }
}
.buttons-popconfirm-reference-box {
    display: inline-flex;
    vertical-align: middle;
}
.ag-table-render-buttons-dropdown {
    vertical-align: middle;
}
.buttons-ml-6 + .buttons-ml-6 {
    margin-left: 6px;
}
</style>
