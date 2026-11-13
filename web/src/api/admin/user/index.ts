import { TableManagerAPI } from '@/api/table'
import request from '@/utils/request'

// 用户相关操作接口：数据位于外部业务库，仅提供列表、主播设置、修改所属业务员、奖惩、封禁、资金明细
const controllerURL = '/admin/user/'

/**
 * 主播功能权限，与后端 AnchorPowers 的 JSON 字段一一对应
 * 开关列 1=开启、0=关闭；档位与出红列存放序号，0=未设置
 */
export interface UserAnchorPowers {
    base_box_power: number // 开箱功能
    box_play_level: number // 开箱出红档位（1-5 档）
    box_play_level2: number // 开箱出金档位（1-5 档）
    box_play_level3: number // 开箱出紫档位（1-5 档）
    battle_power: number // 对战功能
    battle_level: number // 对战出红档位（1-5 档）
    battle_level2: number // 对战出金档位（1-5 档）
    battle_level3: number // 对战出紫档位（1-5 档）
    box_bottom_power: number // 开箱不走沉底
    battle_bottom_power: number // 对战不走沉底
    amount_level: number // 出红功能（1-10 次必出红）
    roll_power: number // ROLL 房功能
    recovery_power: number // 取回功能
}

/**
 * 奖励 / 惩罚提交数据，金额恒为正数，增减方向由接口区分
 * type 仅奖励接口使用：1=奖励（默认），3=后台充值（不改余额，仅生成充值订单并投递队列）
 */
export interface UserBalancePayload {
    amount: number
    comment: string
    type?: number
}

/**
 * 奖惩操作类型，与后端 dto.BalanceOp* 一一对应
 */
export const BalanceOp = {
    reward: 1,
    punish: 2,
    recharge: 3,
} as const

/**
 * 将用户设置为主播，同时写入主播功能权限
 * @param pk 用户 ID
 * @param powers 主播功能权限
 */
export function setUserAnchor(pk: string | number, powers: UserAnchorPowers) {
    return request(
        {
            url: controllerURL + 'set_anchor/' + pk,
            method: 'POST',
            data: { powers },
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 修改用户所属业务员
 * 提交主库业务员 ID（promotion_channel.id），后端解析为业务员编码后写入业务库；
 * 源用户与目标业务员均须在当前账号的数据权限范围内，否则由后端拒绝；
 * 代理 ID（promotion_agent.id）可选，传 0 表示不变更代理绑定，非 0 时后端校验代理启用且归属所选业务员后仅改绑该用户自身的 agent_id
 * @param pk 用户 ID
 * @param channelId 目标业务员 ID
 * @param agentId 目标代理 ID，0 表示不变更
 */
export function setUserChannel(pk: string | number, channelId: string | number, agentId: string | number) {
    return request(
        {
            url: controllerURL + 'update_channel/' + pk,
            method: 'POST',
            data: { channel_id: channelId, agent_id: agentId },
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 奖励主播（增加余额并记录资金明细），payload 携带后台充值类型时改为只生成充值订单并通知业务系统入账
 * @param pk 用户 ID
 * @param data amount=奖励金额，comment=备注，type=操作类型
 */
export function rewardUser(pk: string | number, data: UserBalancePayload) {
    return request(
        {
            url: controllerURL + 'reward/' + pk,
            method: 'POST',
            data,
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 惩罚主播（扣减余额并记录资金明细，余额不足时由后端拒绝）
 * @param pk 用户 ID
 * @param data amount=惩罚金额，comment=备注
 */
export function punishUser(pk: string | number, data: UserBalancePayload) {
    return request(
        {
            url: controllerURL + 'punish/' + pk,
            method: 'POST',
            data,
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 封禁 / 解封用户
 * @param pk 用户 ID
 * @param banned true=封禁，false=解封
 */
export function banUser(pk: string | number, banned: boolean) {
    return request(
        {
            url: controllerURL + 'ban/' + pk,
            method: 'POST',
            data: { banned },
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 资金明细请求 API
 * 明细以路径参数限定用户（后端据此校验数据权限），表格的筛选、分页、排序条件仍走标准的 wheres
 */
export class UserFundLogAPI extends TableManagerAPI {
    // 当前查询的用户 ID，由明细弹窗在打开时写入
    public userId: string | number = ''

    constructor() {
        super(controllerURL)
    }

    /**
     * 指定用户的资金明细列表
     * @param filter 数据过滤条件
     */
    list<T = TableManagerListAPIDefaultData>(filter: TableInterface['filter'] = {}) {
        return request<T>({
            url: `${this.controllerURL}fundlog/${this.userId}`,
            method: 'POST',
            data: filter,
        })
    }
}

/**
 * 控制台 KPI 汇总，口径与用户 / 充值记录列表一致（后端按数据权限限定可见业务员）
 */
export interface DashboardSummary {
    total_users: number
    today_new_users: number
    total_recharge: number
    today_recharge: number
}

/**
 * 控制台 KPI 汇总：总用户数 / 今日新增用户数 / 总充值金额 / 今日充值金额
 */
export function fetchDashboardSummary() {
    return request<DashboardSummary>({
        url: controllerURL + 'dashboard/summary',
        method: 'POST',
    })
}
