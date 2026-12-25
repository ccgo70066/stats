import { TableManagerAPI } from '@/api/table'
import request from '@/utils/request'

// 业务员变动记录接口挂在业务员控制器下（权限节点 promotion/channel/{balance_log,score_log}），业务员 ID 以路径参数限定
const channelControllerURL = '/admin/promotion/channel/'

// 代理变动记录、收款账号、设置积分接口挂在代理控制器下（权限节点 promotion/agent/{balance_log,score_log,payment,set_score}），口径对齐业务员
const agentControllerURL = '/admin/promotion/agent/'

// 代理收益提现接口挂在独立的提现控制器下（权限节点 promotion/agentwithdraw/{read,add,audit}），资金口径对齐业务员提现
const agentWithdrawControllerURL = '/admin/promotion/agentwithdraw/'

/**
 * 业务员变动记录类型：收益变动 / 积分变动
 */
export type ChannelLogType = 'balance_log' | 'score_log'

/**
 * 获取当前登录管理员绑定的推广公司 ID 列表
 * 新增业务部门时用于将公司字段锁定为绑定公司（超管或未绑定时为空列表）
 */
export function getMyPromoterCompany() {
    return request<{ company_ids: number[] }>({
        url: '/admin/promotion/promoter/company',
        method: 'GET',
    })
}

/**
 * 获取当前登录管理员绑定的推广公司、业务部门与业务员 ID
 * 新增/编辑业务员与三联筛选时用于锁定对应字段：按公司→业务部门→业务员的窄口径优先给出，某层不锁定时返回 0
 * @returns company_id=绑定公司 ID，promoter_id=绑定业务部门 ID，channel_id=绑定业务员 ID，channel_code=绑定业务员编码（供以 code 归属的页面锁定）；超管或未绑定推广体系时数值项为 0、编码为空串
 */
export function getMyChannelIdentity() {
    return request<{ company_id: number; promoter_id: number; channel_id: number; channel_code: string }>({
        url: '/admin/promotion/channel/identity',
        method: 'GET',
    })
}

/**
 * 获取比例类型促销码的封顶值
 * 取业务库 aa_config 中 promocode_max_limit 配置，供促销码表单在「比例」类型下限制数值输入上限
 * @returns max_limit=封顶值，enabled=配置是否存在且可解析（不存在时前端不设上限）
 */
export function getPromocodeMaxLimit() {
    return request<{ max_limit: number; enabled: boolean }>({
        url: '/admin/promotion/promocode/max_limit',
        method: 'GET',
    })
}

/**
 * 设置业务员经验
 * 经验将被设为所选等级的充值门槛，业务员等级由后端按等级表门槛自动重算，变更原因记入积分变动日志
 * @param pk 业务员 ID
 * @param data level_id=目标等级 ID，memo=调整原因
 */
export function setChannelScore(pk: string | number, data: { level_id: number; memo: string }) {
    return request(
        {
            url: '/admin/promotion/channel/set_score/' + pk,
            method: 'POST',
            data,
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 业务员收款账号：银行卡信息（收款人姓名、收款账号、收款银行名称）
 */
export interface ChannelPaymentBank {
    payee_name: string
    account: string
    bank_name: string
}

/**
 * 业务员收款账号：钱包信息（币种、交易地址）
 */
export interface ChannelPaymentWallet {
    currency: string
    address: string
}

/**
 * 业务员收款账号记录（后端返回，按 type 区分 bank / wallet）
 */
export interface ChannelPaymentRow {
    id: number
    channel_id: number
    type: 'bank' | 'wallet'
    payee_name: string
    account: string
    bank_name: string
    currency: string
    address: string
}

/**
 * 获取指定业务员的收款账号（银行卡 / 钱包各最多一条）
 * @param pk 业务员 ID
 */
export function getChannelPayments(pk: string | number) {
    return request<{ list: ChannelPaymentRow[] }>({
        url: `${channelControllerURL}payment/${pk}`,
        method: 'GET',
    })
}

/**
 * 保存指定业务员的收款账号：bank / wallet 任一为空对象表示清空该方式，后端按 (channel_id, type) 幂等写入
 * @param pk 业务员 ID
 * @param data bank=银行卡信息，wallet=钱包信息
 */
export function saveChannelPayments(pk: string | number, data: { bank: ChannelPaymentBank; wallet: ChannelPaymentWallet }) {
    return request(
        {
            url: `${channelControllerURL}payment/${pk}`,
            method: 'POST',
            data,
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 提现审核动作
 * approve=通过并执行到账、reject=驳回并退回冻结金额、retry=重发平台币到账（仅「到账异常」单）
 */
export type WithdrawAuditAction = 'approve' | 'reject' | 'retry'

/**
 * 审核推广提现单
 * 通过：银行卡 / 钱包置为已到账（打款在系统外完成），平台币则立即给目标用户加币；
 * 驳回：原额退回业务员余额并写一条收益变动日志；重发：仅用于平台币加币失败的「到账异常」单
 * @param pk 提现单 ID
 * @param data action=审核动作，remark=审核备注（驳回必填原因）
 */
export function auditWithdraw(pk: string | number, data: { action: WithdrawAuditAction; remark?: string }) {
    return request(
        {
            url: `/admin/promotion/withdraw/audit/${pk}`,
            method: 'POST',
            data,
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 业务员变动记录请求 API
 * 记录以路径参数限定业务员（后端据此校验业务员数据权限），表格的筛选、分页、排序条件仍走标准 wheres
 */
export class ChannelLogAPI extends TableManagerAPI {
    // 当前查询的业务员 ID，由变动记录弹窗在打开时写入
    public channelId: string | number = ''

    // 当前查询的记录类型，决定请求哪个业务员子接口，同样由弹窗在打开时写入
    public logType: ChannelLogType = 'balance_log'

    constructor() {
        super(channelControllerURL)
    }

    /**
     * 指定业务员的变动记录列表
     * @param filter 数据过滤条件
     */
    list<T = TableManagerListAPIDefaultData>(filter: TableInterface['filter'] = {}) {
        return request<T>({
            url: `${this.controllerURL}${this.logType}/${this.channelId}`,
            method: 'POST',
            data: filter,
        })
    }
}

/**
 * 代理变动记录类型：收益变动 / 积分变动（口径对齐业务员）
 */
export type AgentLogType = 'balance_log' | 'score_log'

/**
 * 代理收款账号记录（后端返回，按 type 区分 bank / wallet）
 */
export interface AgentPaymentRow {
    id: number
    agent_id: number
    type: 'bank' | 'wallet'
    payee_name: string
    account: string
    bank_name: string
    currency: string
    address: string
}

/**
 * 设置推广代理经验
 * 经验将被设为所选等级的充值门槛，代理等级由后端按等级表门槛自动重算，变更原因记入积分变动日志
 * @param pk 代理 ID
 * @param data level_id=目标等级 ID，memo=调整原因
 */
export function setAgentScore(pk: string | number, data: { level_id: number; memo: string }) {
    return request(
        {
            url: `${agentControllerURL}set_score/` + pk,
            method: 'POST',
            data,
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 获取指定代理的收款账号（银行卡 / 钱包各最多一条）
 * @param pk 代理 ID
 */
export function getAgentPayments(pk: string | number) {
    return request<{ list: AgentPaymentRow[] }>({
        url: `${agentControllerURL}payment/${pk}`,
        method: 'GET',
    })
}

/**
 * 保存指定代理的收款账号：bank / wallet 任一为空对象表示清空该方式，后端按 (agent_id, type) 幂等写入
 * @param pk 代理 ID
 * @param data bank=银行卡信息，wallet=钱包信息
 */
export function saveAgentPayments(pk: string | number, data: { bank: ChannelPaymentBank; wallet: ChannelPaymentWallet }) {
    return request(
        {
            url: `${agentControllerURL}payment/${pk}`,
            method: 'POST',
            data,
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 将用户添加为代理：后端以所选业务员名义创建代理记录，并同步变更用户的代理身份、
 * 可选的主播身份与所属业务员（已有上级/绑定代理时一并清空，仅变更本人）
 * @param data user_id=目标用户 ID，channel_id=目标业务员 ID，set_anchor=是否设置为主播，promotion_from=推广来源(0其它/1主播侧/2视频侧/3社群侧)
 */
export function addAgentUser(data: {
    user_id: number
    channel_id: number
    set_anchor: boolean
    promotion_from: number
}) {
    return request(
        {
            url: `${agentControllerURL}add_user`,
            method: 'POST',
            data,
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 代理变动记录请求 API
 * 记录以路径参数限定代理（后端据此校验代理数据权限），表格的筛选、分页、排序条件仍走标准 wheres
 */
export class AgentLogAPI extends TableManagerAPI {
    // 当前查询的代理 ID，由变动记录弹窗在打开时写入
    public agentId: string | number = ''

    // 当前查询的记录类型，决定请求哪个代理子接口，同样由弹窗在打开时写入
    public logType: AgentLogType = 'balance_log'

    constructor() {
        super(agentControllerURL)
    }

    /**
     * 指定代理的变动记录列表
     * @param filter 数据过滤条件
     */
    list<T = TableManagerListAPIDefaultData>(filter: TableInterface['filter'] = {}) {
        return request<T>({
            url: `${this.controllerURL}${this.logType}/${this.agentId}`,
            method: 'POST',
            data: filter,
        })
    }
}

/**
 * 后台代代理发起收益提现的请求体（字段为后端 snake_case，请求未开启大小写转换）
 * type=bank/wallet/coin；coin 需传 user_id（平台币到账用户）
 */
export interface AgentWithdrawCreatePayload {
    agent_id: number
    type: 'bank' | 'wallet' | 'coin'
    amount: number
    user_id: number
    memo: string
}

/**
 * 代理提现须知（后端 GET /rule/:pk 返回）：余额 + 限额 + 免审核额度 + 已维护收款账号 + 绑定用户
 */
export interface AgentWithdrawRule {
    agent_id: number
    agent_name: string
    balance: number
    min_amount: number
    fee_rate: number
    audit_free_amount: number
    audit_free_coin: number
    payments: AgentPaymentRow[]
    coin_user_id: number
}

/**
 * 获取指定代理的提现须知（供新增提现弹窗展示余额 / 限额 / 收款账号）
 * @param pk 代理 ID
 */
export function getAgentWithdrawRule(pk: string | number) {
    return request<AgentWithdrawRule>({
        url: `${agentWithdrawControllerURL}rule/${pk}`,
        method: 'GET',
    })
}

/**
 * 后台代代理发起收益提现（同事务冻结扣减代理余额并落单，命中免审核额度直接到账）
 * @param data 提现代理、方式、金额、备注等
 */
export function createAgentWithdraw(data: AgentWithdrawCreatePayload) {
    return request(
        {
            url: `${agentWithdrawControllerURL}add`,
            method: 'POST',
            data,
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 审核代理提现单：通过 / 驳回 / 重发到账，口径与业务员 auditWithdraw 一致
 * @param pk 提现单 ID
 * @param data action=审核动作，remark=审核备注（驳回必填原因）
 */
export function auditAgentWithdraw(pk: string | number, data: { action: WithdrawAuditAction; remark?: string }) {
    return request(
        {
            url: `${agentWithdrawControllerURL}audit/${pk}`,
            method: 'POST',
            data,
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 平台币提现的目标用户检索（状态正常的普通用户与主播）
 * @param keyword 用户 ID 或昵称关键词
 */
export function searchAgentCoinUsers(keyword: string) {
    return request<{ list: { id: number; nickname: string }[] }>({
        url: `${agentWithdrawControllerURL}coin_users`,
        method: 'POST',
        data: { keyword },
    })
}
