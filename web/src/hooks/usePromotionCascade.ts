import { isArray } from 'lodash-es'
import { computed, watch } from 'vue'

/**
 * 推广公司 → 业务员 → 渠道 三级下拉的公共搜索严格级联（均为单选）
 *
 * 配合列配置 comSearchRemote 中的 remoteWheres / disabled 使用（两者均以 getter 取本 hook 返回的响应值）：
 * - 业务员下拉仅显示已选公司名下的业务员，未选公司时禁用
 * - 下拉仅显示已选业务员对接的渠道，未选业务员时禁用
 * - 上级选中项变化时，自动清空全部下级已选值，强制按新范围重新选择
 *
 * 下拉数据源为推广公司 / 推广员 / 渠道三个列表接口，各自的可见范围已由后端数据权限收口，
 * 级联条件（company_id / promoter_id）通过列表接口的通用 wheres 下发过滤（单选提交 eq 等值条件）。
 */
export interface PromotionCascadeOptions {
    // 公司筛选在公共搜索表单中的字段名（业务库列表为伪字段 company_id，统计类列表为关联字段 promotion_channel.company_id）
    company?: string
    // 业务员筛选字段名
    promoter?: string
    // 渠道筛选字段名
    channel?: string
}

export function usePromotionCascade(manager: TableManagerInstance, options: PromotionCascadeOptions = {}) {
    const companyProp = options.company ?? 'company_id'
    const promoterProp = options.promoter ?? 'promoter_id'
    const channelProp = options.channel ?? 'channel_id'

    // 取字段已选值：单选存的是标量，''/null/undefined 视为未选中；兼容历史数组形态时取首项
    const selectedOf = (prop: string): string | number | '' => {
        const val = manager.comSearch.form[prop]
        if (isArray(val)) return val.length ? (val[0] as string | number) : ''
        return val === null || val === undefined ? '' : (val as string | number)
    }

    const companyId = computed(() => selectedOf(companyProp))
    const promoterId = computed(() => selectedOf(promoterProp))

    // 业务员下拉的附加过滤：按已选公司收窄
    const promoterWheres = computed<ComSearchData[]>(() =>
        companyId.value !== '' ? [{ field: 'company_id', value: companyId.value, operator: 'eq' }] : []
    )

    // 渠道下拉的附加过滤：按已选业务员收窄（严格联动下业务员必选，渠道归属其对接专员，公司范围天然成立；
    // 选中部门节点时后端沿 pid 树展开为自身与全部下级，eq 单值即可表达）
    const channelWheres = computed<ComSearchData[]>(() =>
        promoterId.value !== '' ? [{ field: 'promoter_id', value: promoterId.value, operator: 'eq' }] : []
    )

    // 未选上级时禁用下级
    const promoterDisabled = computed(() => companyId.value === '')
    const channelDisabled = computed(() => promoterId.value === '')

    // 上级选中项变化即清空下级已选值（单选未选中态为空串；仅在非空时赋值，避免无谓触发下级组件的重新拉取）
    watch(companyId, () => {
        if (selectedOf(promoterProp) !== '') manager.comSearch.form[promoterProp] = ''
        if (selectedOf(channelProp) !== '') manager.comSearch.form[channelProp] = ''
    })
    watch(promoterId, () => {
        if (selectedOf(channelProp) !== '') manager.comSearch.form[channelProp] = ''
    })

    return {
        promoterWheres,
        channelWheres,
        promoterDisabled,
        channelDisabled,
    }
}
