package user

import (
	"context"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"

	"gorm.io/gorm"
)

// UserThirdRepository 业务库第三方绑定仓储
type UserThirdRepository struct {
	*repository.Repository[biz.UserThird]
}

// NewUserThirdRepository 创建业务库第三方绑定仓储实例（数据库实例为 database.extra 中的 mysql_one）
func NewUserThirdRepository() *UserThirdRepository {
	return &UserThirdRepository{
		Repository: repository.NewRepository[biz.UserThird](
			repository.WithDB(database.ExtraDB(ExtraDBName)),
		),
	}
}

// GetUserIDByOpenID 按第三方 openid 查询绑定的平台用户 ID，未绑定时返回 gorm.ErrRecordNotFound
func (r *UserThirdRepository) GetUserIDByOpenID(ctx context.Context, openid string) (int64, error) {
	row, err := gorm.G[biz.UserThird](r.DB().WithContext(ctx)).
		Where("openid = ?", openid).
		Order("id").
		First(ctx)
	if err != nil {
		return 0, err
	}
	return row.UserID, nil
}
