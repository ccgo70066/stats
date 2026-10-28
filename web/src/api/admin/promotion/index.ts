import request from '@/utils/request'

/**
 * 获取当前登录管理员绑定的推广公司 ID 列表
 * 新增推广员时用于将公司字段锁定为绑定公司（超管或未绑定时为空列表）
 */
export function getMyPromoterCompany() {
    return request<{ company_ids: number[] }>({
        url: '/admin/promotion/promoter/company',
        method: 'GET',
    })
}

/**
 * 设置推广渠道经验
 * 经验将被设为所选等级的充值门槛，渠道等级由后端按等级表门槛自动重算，变更原因记入积分变动日志
 * @param pk 渠道 ID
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
