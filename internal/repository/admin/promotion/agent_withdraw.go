package promotion

import (
	"context"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionAgentWithdrawRepository 代理收益提现单仓储
type PromotionAgentWithdrawRepository struct {
	*repository.Repository[model.PromotionAgentWithdraw]
}

// NewPromotionAgentWithdrawRepository 创建代理收益提现单仓储实例
func NewPromotionAgentWithdrawRepository() *PromotionAgentWithdrawRepository {
	return &PromotionAgentWithdrawRepository{
		Repository: repository.NewRepository[model.PromotionAgentWithdraw](),
	}
}

// SumAmountByStatuses 汇总指定代理在指定单据状态下的申请提现金额，无单据时为零值
// 泛型 API 无 Sum 聚合，此处使用传统 API 拼装聚合查询
func (r *PromotionAgentWithdrawRepository) SumAmountByStatuses(ctx context.Context, agentID uint, statuses []int8) (float64, error) {
	var total float64
	err := r.DB().WithContext(ctx).Model(&model.PromotionAgentWithdraw{}).
		Where("agent_id = ? AND status IN ?", agentID, statuses).
		Select("COALESCE(SUM(amount), 0)").
		Scan(&total).Error
	return total, err
}
