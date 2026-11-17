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
// 分两阶段：
// 1. 种子估算（autoSizeColumn）：数据到达后、渲染前用 canvas 按实际字体测量内容宽度，写入 minWidth
// 2. 渲染后截断检测（refineAutoSizeColumn）：读取真实 DOM 的 .cell scrollWidth，仅对仍被截断的列
//    在封顶宽度内自动加宽（覆盖估算误差与无法估算的装饰渲染器），超出封顶则省略号 + tooltip 兜底

// 种子阶段无法估算内容宽度的渲染列（渲染后截断检测仍会接管兜底）
const AUTO_SIZE_SKIP_RENDER = ['buttons', 'switch', 'customRender', 'customTemplate', 'slot']
const AUTO_SIZE_CELL_PADDING = 18 // .cell 左右内边距(16px) + 边框/滚动余量
const AUTO_SIZE_TAG_EXTRA = 30 // 单个 tag 边框/内边距等装饰宽度
const AUTO_SIZE_TAGS_MARGIN = 8 // tags 渲染器单标签额外 margin (m-4: 左右各 4px)
const AUTO_SIZE_IMAGE_WIDTH = 46 // 单张图片宽度(36px) + 左右 margin(10px)
const AUTO_SIZE_MIN_WIDTH = 60
const AUTO_SIZE_MAX_WIDTH = 480
const AUTO_SIZE_TREE_LEVEL_WIDTH = 20 // 树形表格每层缩进占位
const AUTO_SIZE_SORTABLE_EXTRA = 24 // 表头排序图标占位
const AUTO_SIZE_SAMPLE_ROWS = 30 // 截断检测采样的最大行数

// canvas 文本测量上下文与结果缓存（key = 字体|文本）
let measureCtx: CanvasRenderingContext2D | null | undefined
const measureCache = new Map<string, number>()
// 测量字体，渲染后由 refineAutoSizeColumn 从实际单元格同步，兜底 Element Plus 默认 14px
let measureFont = '14px'

/**
 * 估算一段文本的渲染宽度（canvas 按当前字体实测，结果缓存；异常环境兜底为字符宽度近似）
 */
export const estimateTextWidth = (text: string): number => {
    if (!text) return 0
    const key = measureFont + '|' + text
    const cached = measureCache.get(key)
    if (cached !== undefined) return cached

    if (measureCtx === undefined) {
        measureCtx = document.createElement('canvas').getContext('2d')
    }
    let width: number
    if (measureCtx) {
        measureCtx.font = measureFont
        width = measureCtx.measureText(text).width
    } else {
        // canvas 不可用时兜底：中文/全角按字号全宽，普通字符按半宽近似
        width = 0
        for (const ch of text) {
            width += /[\u2e80-\u9fff\uf900-\ufaff\u3000-\u303f\uff00-\uffef]/.test(ch) ? 14 : 7.5
        }
    }
    // 防止长文本翻页累积过多缓存
    if (measureCache.size > 5000) measureCache.clear()
    measureCache.set(key, width)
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
        case 'datetime': {
            // 时间列按格式化模板取样实测，避免拿原始时间戳估算
            const format = columnConfig.custom?.format ?? 'YYYY-MM-DD HH:mm:ss'
            const sample = format.includes('HH') ? '0000-00-00 00:00:00' : '0000-00-00'
            return estimateTextWidth(sample)
        }
        case 'image':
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
 * 阶段一：按当前页数据自动估算表格列宽种子（写入 minWidth，不覆盖手动设置的 width）
 */
export const autoSizeColumn = (table: TableInterface) => {
    if (table.autoSize === false) return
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
        const cap = columnConfig.contentMaxWidth ?? AUTO_SIZE_MAX_WIDTH
        const actualWidth = width + AUTO_SIZE_CELL_PADDING
        columnConfig.minWidth = Math.round(Math.min(Math.max(actualWidth, AUTO_SIZE_MIN_WIDTH), cap))

        // 超过上限的内容将被省略，自动开启 tooltip 兜底
        if (actualWidth > cap && columnConfig.showOverflowTooltip !== false) {
            columnConfig.showOverflowTooltip = true
        }
    }
}

/**
 * 获取一个 .cell 元素的内容实际宽度：内容未溢出时等于自身宽度，溢出时 scrollWidth 即为完整内容宽度
 *（依赖单元格 nowrap + overflow hidden 的全局样式）
 */
const cellContentWidth = (cell: Element | null | undefined): number => {
    const inner = cell ? cell.querySelector('.cell') : null
    return inner ? inner.scrollWidth : 0
}

/**
 * 阶段二：表格渲染完成后，以真实 DOM 实测截断情况并修正列宽
 * @param table 表格管家 table 状态
 * @param rootEl el-table 根 DOM 元素
 * @param columns el-table 内部实际渲染的列上下文数组（store.states.columns，含选择列等，顺序与 DOM 一致）
 */
export const refineAutoSizeColumn = (table: TableInterface, rootEl: HTMLElement, columns: Array<{ property?: string }>) => {
    if (table.autoSize === false) return
    if (!table.column?.length || !columns?.length) return

    const headerCells = rootEl.querySelectorAll<HTMLElement>('.el-table__header-wrapper tr th.el-table__cell')
    if (!headerCells.length) return
    const bodyRows = rootEl.querySelectorAll<HTMLElement>('.el-table__body-wrapper tbody tr')

    // 从实际表头单元格同步测量字体，供下次种子估算使用（字体/字号随主题变化时自适应）
    const firstInner = headerCells[0]?.querySelector<HTMLElement>('.cell')
    if (firstInner) {
        const font = getComputedStyle(firstInner).font
        if (font) measureFont = font
    }

    columns.forEach((columnCtx, index) => {
        const prop = columnCtx.property
        if (!prop) return
        const columnConfig = table.column!.find((item) => item.prop === prop && item.show !== false)
        if (!columnConfig) return
        // 手动定宽的列不参与
        if (columnConfig.width) return

        // 表头 + 采样行实测取最大值（装饰类渲染器的真实宽度在这里被自然测得，无需估算常量）
        let observed = cellContentWidth(headerCells[index])
        for (let r = 0; r < Math.min(bodyRows.length, AUTO_SIZE_SAMPLE_ROWS); r++) {
            const tds = bodyRows[r].children
            // 树形/空数据等行结构不一致时跳过
            if (tds.length !== columns.length) continue
            const width = cellContentWidth(tds[index])
            if (width > observed) observed = width
        }

        const cap = columnConfig.contentMaxWidth ?? AUTO_SIZE_MAX_WIDTH
        const current = Number(columnConfig.minWidth) || 0

        // 只在实测超出当前宽度时加宽（实测等于自身宽度说明未截断）
        if (observed > current) {
            columnConfig.minWidth = Math.min(Math.round(observed), cap)
            // 加宽到封顶仍容纳不下时省略号兜底，并自动开启 tooltip
            if (observed > cap && columnConfig.showOverflowTooltip !== false) {
                columnConfig.showOverflowTooltip = true
            }
        }
    })
}
