import { getMyChannelIdentity } from '@/api/admin/promotion'
import { isArray } from 'lodash-es'
import { computed, ref, watch } from 'vue'

/**
 * 推广公司 → 业务员 → 渠道 三级下拉的公共搜索严格级联（均为单选）
 *
 * 配合列配置 comSearchRemote 中的 remoteWheres / disabled 使用（两者均以 getter 取本 hook 返回的响应值）：
 * - 业务员下拉仅显示已选公司名下的业务员，未选公司时禁用
 * - 下拉仅显示已选业务员对接的渠道，未选业务员时禁用
 * - 上级选中项变化时，自动清空全部下级已选值，强制按新范围重新选择
 *
 * 绑定身份锁定（取 /admin/promotion/channel/identity，超管与未绑定账号返回 0 即不锁）：
 * - 绑定公司的账号：公司固定为所属公司，隐藏公司筛选字段（值仍保留在查询条件中）
 * - 绑定业务员的账号：公司固定为所属公司且隐藏，业务员仍展示（不隐藏）且不禁用，
 *   默认预填自身、可切换为可见范围内的业务员（选项接口已由后端数据权限收口），清空时回落为自身
 *   （业务员固定为自身后，渠道仍随 pid 树覆盖其全部下级的渠道，与后端展开口径一致）
 * - 隐藏通过列配置 comSearchHidden 移除表单项 UI，锁定值仍回填至 comSearch.form 以保持下级级联收窄与后端口径一致
 *
 * 下拉数据源为推广公司 / 业务员 / 渠道三个下拉选项接口（POST /options，只验登录不验权限节点，以免权限
 * 受限的公司 / 业务员账号一打开查询就 403），各自的可见范围已由后端数据权限收口，
 * 级联条件（company_id / promoter_id）通过选项接口的通用 wheres 下发过滤（单选提交 eq 等值条件）。
 */
export interface PromotionCascadeOptions {
    // 公司筛选在公共搜索表单中的字段名（业务库列表为伪字段 company_id，统计类列表为关联字段 promotion_channel.company_id）
    company?: string
    // 业务员筛选字段名
    promoter?: string
    // 渠道筛选字段名
    channel?: string
}

// /identity 返回当前登录账号绑定的推广体系身份，模块级缓存：多页复用同一结果
// 查询失败按未绑定处理（不锁定）并清除缓存，下次进入页面可重试；切换账号必然重新登录刷新页面，缓存天然失效
let identityPromise: Promise<{ company_id: number; promoter_id: number }> | null = null
const loadChannelIdentity = () => {
    if (!identityPromise) {
        identityPromise = getMyChannelIdentity()
            .then((res) => ({ company_id: res.data.data.company_id ?? 0, promoter_id: res.data.data.promoter_id ?? 0 }))
            .catch(() => {
                identityPromise = null
                return { company_id: 0, promoter_id: 0 }
            })
    }
    return identityPromise
}

export function usePromotionCascade(manager: TableManagerInstance, options: PromotionCascadeOptions = {}) {
    const companyProp = options.company ?? 'company_id'
    const promoterProp = options.promoter ?? 'promoter_id'
    const channelProp = options.channel ?? 'channel_id'

    // 空值判定：''/null/undefined 视为未选中
    const isBlank = (val: unknown) => val === '' || val === null || val === undefined

    // 取字段已选值：单选存的是标量，未选中返回 ''；兼容历史数组形态时取首项
    const selectedOf = (prop: string): string | number | '' => {
        const val = manager.comSearch.form[prop]
        if (isArray(val)) return val.length ? (val[0] as string | number) : ''
        return isBlank(val) ? '' : (val as string | number)
    }

    const companyId = computed(() => selectedOf(companyProp))
    const promoterId = computed(() => selectedOf(promoterProp))

    // ===== 绑定身份锁定 =====
    const lockedCompanyId = ref(0)
    const lockedPromoterId = ref(0)
    const companyLocked = computed(() => lockedCompanyId.value > 0)
    const promoterLocked = computed(() => lockedPromoterId.value > 0)

    loadChannelIdentity().then((identity) => {
        if (identity.company_id > 0) {
            lockedCompanyId.value = identity.company_id
            manager.comSearch.form[companyProp] = identity.company_id
        }
        if (identity.promoter_id > 0) {
            lockedPromoterId.value = identity.promoter_id
            manager.comSearch.form[promoterProp] = identity.promoter_id
        }
    })

    // 锁定字段被清空（点「重置」重新初始化表单等路径）时立刻还原为绑定值
    // flush sync 保证在重置事件随后发出的列表查询前完成回填，查询条件不丢锁定值
    watch(
        () => manager.comSearch.form[companyProp],
        (val) => {
            if (companyLocked.value && isBlank(val)) manager.comSearch.form[companyProp] = lockedCompanyId.value
        },
        { flush: 'sync' }
    )
    watch(
        () => manager.comSearch.form[promoterProp],
        (val) => {
            if (promoterLocked.value && isBlank(val)) manager.comSearch.form[promoterProp] = lockedPromoterId.value
        },
        { flush: 'sync' }
    )

    // ===== 级联过滤与禁用 =====
    // 业务员下拉的附加过滤：按已选公司收窄
    const promoterWheres = computed<ComSearchData[]>(() =>
        companyId.value !== '' ? [{ field: 'company_id', value: companyId.value, operator: 'eq' }] : []
    )

    // 渠道下拉的附加过滤：按已选业务员收窄（严格联动下业务员必选，渠道归属其业务员，公司范围天然成立；
    // 选中部门节点时后端沿 pid 树展开为自身与全部下级，eq 单值即可表达）
    const channelWheres = computed<ComSearchData[]>(() =>
        promoterId.value !== '' ? [{ field: 'promoter_id', value: promoterId.value, operator: 'eq' }] : []
    )

    // 锁定即禁用；此外未选上级时禁用下级
    // 业务员例外：绑定业务员的账号不禁用，默认预填自身但可切换为可见范围内的业务员
    // （选项接口已按数据权限收口，仅返回自身及下级），清空时由下方还原 watch 回落为自身
    const companyDisabled = companyLocked
    const promoterDisabled = computed(() => companyId.value === '')
    const channelDisabled = computed(() => promoterId.value === '')

    // 绑定身份时隐藏对应筛选字段（仅隐藏 UI，锁定值仍由上方 watch 保留在查询条件中）
    // 公司账号隐藏公司；业务员账号仅隐藏公司，业务员字段保留展示且可切换（默认预填自身）
    const companyHidden = companyLocked
    const promoterHidden = computed(() => false)

    // 上级选中项变化即清空下级已选值（单选未选中态为空串；仅在非空时赋值，避免无谓触发下级组件的重新拉取；
    // 被锁定的下级字段不参与清空，其值由还原 watch 保持恒定）
    watch(companyId, () => {
        if (!promoterLocked.value && selectedOf(promoterProp) !== '') manager.comSearch.form[promoterProp] = ''
        if (selectedOf(channelProp) !== '') manager.comSearch.form[channelProp] = ''
    })
    watch(promoterId, () => {
        if (selectedOf(channelProp) !== '') manager.comSearch.form[channelProp] = ''
    })

    return {
        promoterWheres,
        channelWheres,
        companyDisabled,
        promoterDisabled,
        channelDisabled,
        companyHidden,
        promoterHidden,
    }
}
