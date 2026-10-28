package promotion

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/kit/bindx"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	"github.com/ai-go-hub/ai-go-admin/internal/service"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PromotionChannelService 推广渠道服务
type PromotionChannelService struct {
	service.IService[model.PromotionChannel]
	repo *repoPromotion.PromotionChannelRepository
}

// NewPromotionChannelService 创建推广渠道服务实例
func NewPromotionChannelService(repo *repoPromotion.PromotionChannelRepository) *PromotionChannelService {
	return &PromotionChannelService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}

// Create 覆写通用创建方法: 校验明文密码非空并加密后入库
func (s *PromotionChannelService) Create(ctx context.Context, tri *bindx.Tri[model.PromotionChannel], opts service.Options) error {
	if tri.Model.PlainPassword == "" {
		return errors.New("登录密码不能为空")
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(tri.Model.PlainPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("密码加密失败: %w", err)
	}
	// PlainPassword 为 gorm:"-" 字段不会入库，此处仅表达语义：明文不落库
	tri.Model.PlainPassword = ""
	tri.Model.Password = string(hashed)

	return s.IService.Create(ctx, tri, opts)
}

// Update 覆写通用更新方法: 密码留空则移除字段不更新（保留旧密码），非空则加密后写入
func (s *PromotionChannelService) Update(ctx context.Context, tri *bindx.Tri[model.PromotionChannel], opts service.Options) error {
	// tri.Map["password"] 来自 transient 的 PlainPassword（json:"password"），而非密文字段 Password（json:"-"）
	if password, _ := tri.Map["password"].(string); password != "" {
		hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("密码加密失败: %w", err)
		}
		tri.Map["password"] = string(hashed)
	} else {
		delete(tri.Map, "password")
	}

	return s.IService.Update(ctx, tri, opts)
}

// SetScore 按所选等级设置渠道经验: 以该等级的充值门槛覆盖渠道积分，并按等级表门槛重算渠道等级，
// 同时把本次变更写入积分变动日志表。整体在一个事务内完成，并对渠道行加锁，
// 避免并发调整导致日志中的「变更前/变更后」与实际行数据错位
func (s *PromotionChannelService) SetScore(ctx context.Context, pk string, levelID uint, memo string, adminID uint) error {
	memo = strings.TrimSpace(memo)
	if pk == "" {
		return errors.New("缺少渠道 ID")
	}
	if memo == "" {
		return errors.New("请填写调整原因")
	}

	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 行锁读取待调整的渠道（泛型 API 未暴露 Clauses，此处使用传统 API）
		var channel model.PromotionChannel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&channel, "id = ?", pk).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("渠道不存在")
			}
			return err
		}

		level, err := gorm.G[model.PromotionLevel](tx).Where("id = ? AND status = ?", levelID, true).First(ctx)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("等级不存在或已禁用")
			}
			return err
		}

		after := level.Score
		var before float64
		if channel.Score != nil {
			before = *channel.Score
		}

		// 等级重算: 取启用等级中门槛不超过变更后经验的最大等级，无任何匹配则归 0
		var newLevel int64
		reached, err := gorm.G[model.PromotionLevel](tx).
			Where("status = ? AND score <= ?", true, after).
			Order("score DESC, level DESC").
			First(ctx)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			newLevel = reached.Level
		}

		if err := tx.Model(new(model.PromotionChannel)).Where("id = ?", channel.ID).
			Updates(map[string]any{"score": after, "level": newLevel}).Error; err != nil {
			return err
		}

		now := time.Now().Unix()
		operator := int64(adminID)
		scoreLog := model.PromotionScoreLog{
			ChannelID:  int64(channel.ID),
			Score:      after - before,
			Before:     before,
			After:      after,
			Memo:       &memo,
			AdminID:    &operator,
			Createtime: &now,
		}
		return gorm.G[model.PromotionScoreLog](tx).Create(ctx, &scoreLog)
	})
}
