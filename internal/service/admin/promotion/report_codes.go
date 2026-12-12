package promotion

import (
	"context"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"

	"gorm.io/gorm"
)

// ResolveChannelCodesByCascade 把渠道级联筛选（公司 / 业务部门 / 业务员 ID，任意组合按 AND 收敛）
// 解析为业务员编码集合，供以 channel_code 归属的业务库宽表（aa_stat_user_daily）自定义聚合下发过滤；
// 业务部门条件先沿 pid 树展开为自身与全部下级，口径与 ExpandPromoterWheres / 数据权限完全一致。
// filtered=false 表示未选中任何级联层级（调用方不加编码过滤）；
// filtered=true 且集合为空表示选中的层级下无业务员（自然零命中）
func ResolveChannelCodesByCascade(ctx context.Context, companyIDs, promoterIDs, channelIDs []int64) (codes []string, filtered bool, err error) {
	if len(companyIDs) == 0 && len(promoterIDs) == 0 && len(channelIDs) == 0 {
		return nil, false, nil
	}

	conds := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if len(companyIDs) > 0 {
		conds = append(conds, "company_id IN ?")
		args = append(args, companyIDs)
	}
	if len(promoterIDs) > 0 {
		e := &promoterExpander{}
		expanded, expErr := e.expand(ctx, promoterIDs)
		if expErr != nil {
			return nil, false, expErr
		}
		conds = append(conds, "promoter_id IN ?")
		args = append(args, expanded)
	}
	if len(channelIDs) > 0 {
		conds = append(conds, "id IN ?")
		args = append(args, channelIDs)
	}

	channels, err := gorm.G[model.PromotionChannel](database.DB().WithContext(ctx)).
		Select("code").Where(strings.Join(conds, " AND "), args...).Find(ctx)
	if err != nil {
		return nil, false, err
	}
	return channelCodesOf(channels), true, nil
}
