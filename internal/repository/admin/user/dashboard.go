package user

import (
	"context"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
)

// CountUsers 统计用户数，codes 语义与用户列表的业务员白名单一致（nil=不限制，空切片=无可见数据）
// 仅统计普通用户（type=1），主播 / robot 等内部账号不计入
// day 非 nil 时只统计该日（左闭右开）注册的用户，供「今日新增用户数」使用
func (r *UserRepository) CountUsers(ctx context.Context, codes []string, day *Period) (int64, error) {
	if codes != nil && len(codes) == 0 {
		return 0, nil
	}

	tx := r.DB().WithContext(ctx).Table(r.Quote(biz.User{}.TableName())).
		Where("type = ?", biz.UserTypeUser)
	if codes != nil {
		tx = tx.Where("channel_code IN ?", codes)
	}
	if day != nil {
		tx = tx.Where("join_time >= ? AND join_time < ?", day.From, day.To)
	}

	var count int64
	if err := tx.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// SumRecharge 统计充值金额合计，口径与充值记录列表一致（仅支付成功、按订单创建时间归入窗口，且仅普通用户的充值）；
// 订单不直接携带业务员，归属取下单用户在用户表上的业务员编码，
// codes 语义与充值列表的业务员白名单一致（nil=不限制，空切片=无可见数据）
// day 非 nil 时只统计该日（左闭右开）的订单，供「今日充值金额」使用
func (r *RechargeRepository) SumRecharge(ctx context.Context, codes []string, day *Period) (float64, error) {
	if codes != nil && len(codes) == 0 {
		return 0, nil
	}

	tx := r.DB().WithContext(ctx).
		Table(r.Quote(biz.PayxOrder{}.TableName())+" AS "+orderAlias).
		Joins(r.userJoin()).
		Where(orderAlias+".status = ?", biz.PayOrderStatusSuccess).
		Where(orderUserAlias+".type = ?", biz.UserTypeUser)
	if codes != nil {
		tx = tx.Where(orderUserAlias+".channel_code IN ?", codes)
	}
	if day != nil {
		tx = tx.Where(orderAlias+".created_at >= ? AND "+orderAlias+".created_at < ?", day.From, day.To)
	}

	var amount float64
	// COALESCE 兜底空结果集，避免聚合行缺失时 Scan 报「no rows in result set」
	if err := tx.Select("COALESCE(SUM(" + orderAlias + ".amount), 0) AS amount").
		Scan(&amount).Error; err != nil {
		return 0, err
	}
	return amount, nil
}

// TodayPeriod 返回当日（本地时区，左闭右开）的统计窗口
func TodayPeriod(now time.Time) Period {
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return Period{From: from, To: from.AddDate(0, 0, 1)}
}
