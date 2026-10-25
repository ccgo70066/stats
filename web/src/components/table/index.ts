import { DefaultOptButType } from '@/components/table/types'
import i18n from '@/lang/index'
import { TableColumnCtx } from 'element-plus'
import { isArray, isUndefined } from 'lodash-es'

/**
 * 获取单元格值
 */
export const getCellValue = (row: TableRow, columnConfig: TableColumn, column: TableColumnCtx<TableRow>, index: number) => {
    if (!columnConfig.prop) {
        return ''
    }

    const prop = columnConfig.prop
    let cellValue: any = row[prop]

    // 字段 prop 带 . 比如 user.nickname
    if (prop.indexOf('.') > -1) {
        const fieldNameArr = prop.split('.')
        cellValue = row[fieldNameArr[0]]
        for (let index = 1; index < fieldNameArr.length; index++) {
            cellValue = cellValue ? (cellValue[fieldNameArr[index]] ?? '') : ''
        }
    }

    // 若无值，尝试取默认值
    if ([undefined, null, ''].includes(cellValue) && columnConfig.default !== undefined) {
        cellValue = columnConfig.default
    }

    // 渲染前格式化
    if (columnConfig.formatter && typeof columnConfig.formatter == 'function') {
        cellValue = columnConfig.formatter(row, column, cellValue, index)
    }

    return cellValue
}

/*
 * 默认按钮组
 */
export const getDefaultOptButtons = (optButType: DefaultOptButType[] = ['sort', 'edit', 'delete']): OptButton[] => {
    const optButtonsPre: Map<string, OptButton> = new Map([
        [
            // 拖动排序按钮
            'sort',
            {
                render: 'sort',
                name: 'sort',
                title: i18n.global.t('common.dragSort'),
                text: '',
                type: 'info',
                icon: 'lucide-fold-vertical',
                class: 'table-row-sort',
            },
        ],
        [
            // 编辑按钮
            'edit',
            {
                render: 'tip',
                name: 'edit',
                title: i18n.global.t('common.edit'),
                text: '',
                type: 'primary',
                icon: 'lucide-pencil',
                class: 'table-row-edit',
            },
        ],
        [
            // 删除按钮
            'delete',
            {
                render: 'confirm',
                name: 'delete',
                title: i18n.global.t('common.delete'),
                text: '',
                type: 'danger',
                icon: 'lucide-trash',
                class: 'table-row-delete',
                popconfirm: {
                    confirmButtonText: i18n.global.t('common.delete'),
                    cancelButtonText: i18n.global.t('common.cancel'),
                    confirmButtonType: 'danger',
                    title: i18n.global.t('common.deleteSelectedRecords'),
                },
            },
        ],
    ])

    const optButtons: OptButton[] = []
    for (const key in optButType) {
        if (optButtonsPre.has(optButType[key])) {
            optButtons.push(optButtonsPre.get(optButType[key])!)
        }
    }
    return optButtons
}

/**
 * 将带 children 的数组降维，然后寻找 index 所在的行
 */
export const findIndexRow = (data: TableRow[], findIdx: number, keyIndex: number | TableRow = -1): number | TableRow => {
    for (const key in data) {
        if (typeof keyIndex == 'number') {
            keyIndex++
        }

        if (keyIndex == findIdx) {
            return data[key]
        }

        if (data[key].children) {
            keyIndex = findIndexRow(data[key].children, findIdx, keyIndex)
            if (typeof keyIndex != 'number') {
                return keyIndex
            }
        }
    }

    return keyIndex
}

/**
 * 调用一个接受表格上下文数据的任意属性计算函数
 */
export const invokeTableContextDataFun = <T>(
    fun: TableContextDataFun<T> | undefined,
    context: TableContextData,
    defaultValue: any = {}
): Partial<T> => {
    if (isUndefined(fun)) {
        return defaultValue
    } else if (typeof fun === 'function') {
        return fun(context)
    }
    return fun
}

// ==================== 列宽自适应 ====================

// 自控宽度或无法估算的渲染列，跳过自动估算
const AUTO_SIZE_SKIP_RENDER = ['buttons', 'image', 'switch', 'customRender', 'customTemplate', 'slot']
const AUTO_SIZE_CELL_PADDING = 18 // .cell 左右内边距(16px) + 边框/滚动余量
const AUTO_SIZE_TAG_EXTRA = 30 // 单个 tag 边框/内边距等装饰宽度
const AUTO_SIZE_TAGS_MARGIN = 8 // tags 渲染器单标签额外 margin (m-4: 左右各 4px)
const AUTO_SIZE_IMAGE_WIDTH = 46 // 单张图片宽度(36px) + 左右 margin(10px)
const AUTO_SIZE_MIN_WIDTH = 60
const AUTO_SIZE_MAX_WIDTH = 480
const AUTO_SIZE_TREE_LEVEL_WIDTH = 20 // 树形表格每层缩进占位
const AUTO_SIZE_SORTABLE_EXTRA = 24 // 表头排序图标占位

/**
 * 估算一段文本的渲染宽度（按 14px 字号近似：普通字符 7.5px，中文/全角 14px）
 */
export const estimateTextWidth = (text: string): number => {
    let width = 0
    for (const ch of text) {
        width += /[\u2e80-\u9fff\uf900-\ufaff\u3000-\u303f\uff00-\uffef]/.test(ch) ? 14 : 7.5
    }
    return width
}

/**
 * 取单元格用于估算的显示值（模拟 getCellValue 的取值/默认值/字典翻译，不调用 formatter）
 */
const resolveDisplayValue = (row: TableRow, columnConfig: TableColumn): any => {
    if (!columnConfig.prop) {
        return ''
    }

    let value: any = row[columnConfig.prop]
    if (columnConfig.prop.indexOf('.') > -1) {
        const fieldNameArr = columnConfig.prop.split('.')
        value = row[fieldNameArr[0]]
        for (let index = 1; index < fieldNameArr.length; index++) {
            value = value ? (value[fieldNameArr[index]] ?? '') : ''
        }
    }

    if ([undefined, null, ''].includes(value) && columnConfig.default !== undefined) {
        value = columnConfig.default
    }

    // 字典翻译后的文本参与估算
    if (!isUndefined(columnConfig.dict) && !isUndefined(value) && value !== null && value !== '') {
        const translated = columnConfig.dict[String(value)]
        if (translated !== undefined) {
            value = translated
        }
    }

    return value
}

/**
 * 估算单个单元格内容的渲染宽度（不含单元格内边距）
 */
const estimateCellWidth = (row: TableRow, columnConfig: TableColumn): number => {
    const value = resolveDisplayValue(row, columnConfig)
    const isEmptyValue = (v: any) => [null, undefined, ''].includes(v)
    const textWidth = (v: any) => estimateTextWidth(String(v))

    switch (columnConfig.render) {
        case 'images': {
            const list = isArray(value) ? value : [value]
            return list.filter((item) => !isEmptyValue(item)).length * AUTO_SIZE_IMAGE_WIDTH
        }
        case 'tag': {
            if (isEmptyValue(value)) return 0
            return textWidth(value) + AUTO_SIZE_TAG_EXTRA
        }
        case 'tags': {
            const list = isArray(value) ? value : [value]
            let width = 0
            for (const item of list) {
                if (isEmptyValue(item)) continue
                width += textWidth(item) + AUTO_SIZE_TAG_EXTRA + AUTO_SIZE_TAGS_MARGIN
            }
            return width
        }
        default: {
            if (isEmptyValue(value)) return 0
            if (isArray(value)) {
                return estimateTextWidth(value.filter((item) => !isEmptyValue(item)).map(String).join(', '))
            }
            return textWidth(value)
        }
    }
}

/**
 * 按当前页数据自动估算表格列宽（写入 minWidth，不覆盖手动设置的 width）
 * 内容超过上限宽度时自动开启 showOverflowTooltip 兜底省略
 */
export const autoSizeColumn = (table: TableInterface) => {
    if (!table.column?.length) return
    const data = table.data ?? []

    for (const columnConfig of table.column) {
        if (columnConfig.show === false) continue
        if (!columnConfig.prop) continue
        if (columnConfig.width) continue
        if (columnConfig.render && AUTO_SIZE_SKIP_RENDER.includes(columnConfig.render)) continue

        // 表头宽度（label + 排序图标占位）
        let width = estimateTextWidth(String(columnConfig.label ?? '')) + (columnConfig.sortable ? AUTO_SIZE_SORTABLE_EXTRA : 0)

        // 内容宽度，树形数据按层级补充缩进占位
        const walk = (rows: TableRow[], level: number) => {
            for (const row of rows) {
                const cellWidth = estimateCellWidth(row, columnConfig) + level * AUTO_SIZE_TREE_LEVEL_WIDTH
                if (cellWidth > width) width = cellWidth
                if (isArray(row.children) && row.children.length) {
                    walk(row.children, level + 1)
                }
            }
        }
        walk(data, 0)

        // 内容实际需要加上单元格内边距后再参与上下限裁剪
        const actualWidth = width + AUTO_SIZE_CELL_PADDING
        columnConfig.minWidth = Math.round(Math.min(Math.max(actualWidth, AUTO_SIZE_MIN_WIDTH), AUTO_SIZE_MAX_WIDTH))

        // 超过上限的内容将被省略，自动开启 tooltip 兜底
        if (actualWidth > AUTO_SIZE_MAX_WIDTH) {
            columnConfig.showOverflowTooltip = true
        }
    }
}
