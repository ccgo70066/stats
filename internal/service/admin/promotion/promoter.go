package promotion

import (
	"context"
	"errors"

	"github.com/ai-go-hub/ai-go-admin/internal/kit/bindx"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	"github.com/ai-go-hub/ai-go-admin/internal/service"

	"gorm.io/gorm"
)

// PromotionPromoterService 业务部门服务
type PromotionPromoterService struct {
	service.IService[model.PromotionPromoter]
	repo *repoPromotion.PromotionPromoterRepository
}

// NewPromotionPromoterService 创建业务部门服务实例
func NewPromotionPromoterService(repo *repoPromotion.PromotionPromoterRepository) *PromotionPromoterService {
	return &PromotionPromoterService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}

// promoterAdminGroupID 新增业务部门时自动创建的登录账号所属角色组 ID
const promoterAdminGroupID = uint(4)

// Create 覆写通用创建方法: 在同一事务内以前端输入的登录账号名创建 admin 账号（昵称取业务部门业务员码），并回填 admin_id
func (s *PromotionPromoterService) Create(ctx context.Context, tri *bindx.Tri[model.PromotionPromoter], opts service.Options) error {
	m := &tri.Model
	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		adminID, err := createAdminAccount(ctx, tx, m.AdminUsername, m.Name, m.AdminPassword, promoterAdminGroupID)
		if err != nil {
			return err
		}
		m.AdminID = int64(adminID)
		m.AdminUsername = ""
		m.AdminPassword = ""

		var q gorm.CreateInterface[model.PromotionPromoter] = gorm.G[model.PromotionPromoter](tx)
		if len(opts.SelectFields) > 0 {
			q = q.Select(opts.SelectFields[0], opts.SelectFields[1:])
		}
		if len(opts.OmitFields) > 0 {
			q = q.Omit(opts.OmitFields...)
		}
		return q.Create(ctx, m)
	})
}

// Delete 覆写通用删除方法: 在同一事务内删除业务部门记录并一并删除其关联的 admin 登录账号
func (s *PromotionPromoterService) Delete(ctx context.Context, opts service.Options) error {
	if len(opts.PrimaryKeyValues) == 0 {
		return errors.New("please select records to delete")
	}
	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先查出待删记录绑定的 admin_id，供删记录后同步删除账号
		var adminIDs []int64
		if err := tx.Model(new(model.PromotionPromoter)).Where("id IN ?", opts.PrimaryKeyValues).Pluck("admin_id", &adminIDs).Error; err != nil {
			return err
		}
		if _, err := gorm.G[model.PromotionPromoter](tx).Where("id IN ?", opts.PrimaryKeyValues).Delete(ctx); err != nil {
			return err
		}
		return deleteAdminAccounts(ctx, tx, adminIDs)
	})
}

// Update 覆写通用更新方法: 剔除 transient 登录账号字段后更新记录，
// 改名时同步更新绑定 admin 账号的昵称，密码非空时同步修改绑定 admin 账号的密码
func (s *PromotionPromoterService) Update(ctx context.Context, tri *bindx.Tri[model.PromotionPromoter], opts service.Options) error {
	password, _ := tri.Map["admin_password"].(string)
	name, _ := tri.Map["name"].(string)
	delete(tri.Map, "admin_password")
	delete(tri.Map, "admin_username")

	if err := s.IService.Update(ctx, tri, opts); err != nil {
		return err
	}

	// 昵称与密码均只在有变更时同步，两者皆未变更则无需定位绑定账号
	if name == "" && password == "" {
		return nil
	}
	rec, err := gorm.G[model.PromotionPromoter](s.repo.DB()).Where("id = ?", opts.PrimaryKeyValue).First(ctx)
	if err != nil {
		return err
	}
	if err := setAdminNickname(ctx, s.repo.DB(), uint(rec.AdminID), name); err != nil {
		return err
	}
	return setAdminPassword(ctx, s.repo.DB(), uint(rec.AdminID), password)
}
