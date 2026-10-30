package user

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	"github.com/ai-go-hub/ai-go-admin/internal/service"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SetAnchor 设置主播身份并写入主播功能权限
// 已是主播的用户不再重复变更身份，仅调整权限，以支持后台随时修改主播权限
func (s *Service) SetAnchor(ctx context.Context, pk string, powers biz.AnchorPowers, adminID uint) error {
	id, err := parseID(pk)
	if err != nil {
		return err
	}
	if _, err := s.assertUserVisible(ctx, adminID, id); err != nil {
		return err
	}

	powers = powers.Normalize()
	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user biz.User
		found, err := lockForUpdate(tx, &user, id)
		if err != nil {
			return err
		}
		if !found {
			return errors.New("用户不存在")
		}

		// 非主播才升级身份，已是主播时只改权限列
		if user.Type != biz.UserTypeAnchor {
			if err := tx.Model(&biz.User{}).Where("id = ?", id).Update("type", biz.UserTypeAnchor).Error; err != nil {
				return fmt.Errorf("设置主播身份失败: %w", err)
			}
		}
		return saveAnchorPowers(tx, id, powers)
	})
}

// AdjustBalance 为主播用户奖励（增加）或惩罚（扣减）余额，并在同一事务内写入资金明细
// 用户行与业务扩展行均加写锁，避免并发调整导致明细中的「变更前/变更后」与真实余额错位
func (s *Service) AdjustBalance(ctx context.Context, pk string, req dto.UserBalanceRequest, reward bool, adminID uint) error {
	id, err := parseID(pk)
	if err != nil {
		return err
	}
	amount := roundAmount(req.Amount)
	if amount <= 0 {
		return errors.New("金额必须大于 0")
	}
	comment := strings.TrimSpace(req.Comment)
	if comment == "" {
		return errors.New("请填写备注")
	}
	if _, err := s.assertUserVisible(ctx, adminID, id); err != nil {
		return err
	}

	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user biz.User
		found, err := lockForUpdate(tx, &user, id)
		if err != nil {
			return err
		}
		if !found {
			return errors.New("用户不存在")
		}
		// 仅主播用户可奖惩（奖励、惩罚需单独授权，且业务上只针对主播）
		if user.Type != biz.UserTypeAnchor {
			return errors.New("仅主播用户可进行奖励 / 惩罚")
		}

		var business biz.UserBusiness
		businessFound, err := lockForUpdate(tx, &business, id)
		if err != nil {
			return err
		}
		if !businessFound {
			business.ID = id
		}

		before := business.Amount
		after := before
		cate := biz.LogCateIncrease
		from := biz.LogFromOfficialBonus
		if reward {
			after = roundAmount(before + amount)
		} else {
			from = biz.LogFromOfficialPunishment
			cate = biz.LogCateDecrease
			if before < amount {
				return errors.New("余额不足，无法完成惩罚")
			}
			after = roundAmount(before - amount)
		}

		if businessFound {
			if err := tx.Model(&biz.UserBusiness{}).Where("id = ?", id).Update("amount", after).Error; err != nil {
				return fmt.Errorf("调整余额失败: %w", err)
			}
		} else {
			// 业务扩展表尚无该用户记录（历史数据缺失），奖励时按零余额补建
			business.Amount = after
			if err := tx.Create(&business).Error; err != nil {
				return fmt.Errorf("调整余额失败: %w", err)
			}
		}

		log := biz.UserBusinessLog{
			UserID:       id,
			Cate:         cate,
			From:         from,
			OriginAmount: before,
			ChangeAmount: amount,
			Amount:       after,
			Comment:      balanceComment(reward, comment),
			AdminID:      adminID,
		}
		return gorm.G[biz.UserBusinessLog](tx).Create(ctx, &log)
	})
}

// SetBan 封禁 / 解封用户（仅切换业务库用户状态，不额外记录日志）
func (s *Service) SetBan(ctx context.Context, pk string, banned bool, adminID uint) error {
	id, err := parseID(pk)
	if err != nil {
		return err
	}
	if _, err := s.assertUserVisible(ctx, adminID, id); err != nil {
		return err
	}

	status := biz.UserStatusNormal
	if banned {
		status = biz.UserStatusBanned
	}

	affected, err := gorm.G[biz.User](s.repo.DB().WithContext(ctx)).
		Where("id = ?", id).Update(ctx, "status", status)
	if err != nil {
		return err
	}
	if affected == 0 {
		return errors.New("用户不存在")
	}
	return nil
}

// FundLogs 指定用户的资金明细列表
// 用户 ID 取自路径参数并强制校验数据权限，避免前端伪造条件查询他人明细
func (s *Service) FundLogs(ctx context.Context, pk string, opts service.Options, adminID uint) ([]biz.UserBusinessLog, int64, error) {
	id, err := parseID(pk)
	if err != nil {
		return nil, 0, err
	}
	if _, err := s.assertUserVisible(ctx, adminID, id); err != nil {
		return nil, 0, err
	}

	opts.Wheres = append([]service.WhereGroup{{
		Wheres: []service.Where{{Field: "user_id", Operator: "eq", Value: id}},
	}}, opts.Wheres...)

	list, err := s.logSvc.List(ctx, opts)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.logSvc.Count(ctx, opts)
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// lockForUpdate 以 FOR UPDATE 锁读取单行，返回是否命中记录
// 泛型 API 未暴露 Clauses，此处使用传统 API
func lockForUpdate(tx *gorm.DB, dest any, id uint) (bool, error) {
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(dest, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// saveAnchorPowers 写入主播功能权限，业务扩展表无该用户记录时补建一行
// 使用「列名 → 值」映射更新，使值为 0（关闭）的权限列同样写入，结构体更新会跳过零值字段
func saveAnchorPowers(tx *gorm.DB, userID uint, powers biz.AnchorPowers) error {
	var business biz.UserBusiness
	found, err := lockForUpdate(tx, &business, userID)
	if err != nil {
		return err
	}
	if !found {
		business = biz.UserBusiness{ID: userID, AnchorPowers: powers}
		return tx.Create(&business).Error
	}
	return tx.Model(&biz.UserBusiness{}).Where("id = ?", userID).Updates(powers.ColumnValues()).Error
}

// balanceComment 组装资金明细备注，区分后台奖励与后台惩罚
func balanceComment(reward bool, comment string) string {
	kind := "后台惩罚："
	if reward {
		kind = "后台奖励："
	}
	return kind + comment
}

// roundAmount 金额统一保留两位小数，与业务表 decimal(22,2) 对齐
func roundAmount(v float64) float64 {
	return math.Round(v*100) / 100
}
