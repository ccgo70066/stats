package user

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	"github.com/ai-go-hub/ai-go-admin/pkg/random"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// rechargeOrderQueue 后台充值订单通知队列名，全小写、下划线分隔；本项目不消费该队列，由业务系统消费后入账
const rechargeOrderQueue = "promotion_recharge_order"

// SetAnchor 设置主播身份并写入主播功能权限
// 已是主播的用户不再重复变更身份，仅调整权限，以支持后台随时修改主播权限；
// 升级身份时同步取消上级与绑定代理（parent_id / agent_id 置 0），口径对齐「添加代理」的主播变更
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
			return errors.New("user not found")
		}

		// 非主播才升级身份，已是主播时只改权限列；升级同时记录主播身份获取时间与授予操作人（推广报表口径），并取消上级与绑定代理
		if user.Type != biz.UserTypeAnchor {
			if err := tx.Model(&biz.User{}).Where("id = ?", id).Updates(map[string]any{
				"type":            biz.UserTypeAnchor,
				"anchor_time":     time.Now(),
				"anchor_admin_id": adminID,
				"parent_id":       0,
				"agent_id":        0,
			}).Error; err != nil {
				return fmt.Errorf("failed to set anchor identity: %w", err)
			}
		}
		return saveAnchorPowers(tx, id, powers)
	})
}

// AdjustBalance 为用户奖励（增加）或惩罚（扣减）余额，并在同一事务内写入资金明细
// 用户行与业务扩展行均加写锁，避免并发调整导致明细中的「变更前/变更后」与真实余额错位
// op 为奖惩操作类型：后台充值不改余额与明细，转由 createRechargeOrder 只补写充值订单并投递队列
func (s *Service) AdjustBalance(ctx context.Context, pk string, req dto.UserBalanceRequest, op int, adminID uint) error {
	id, err := parseID(pk)
	if err != nil {
		return err
	}
	amount := roundAmount(req.Amount)
	if amount <= 0 {
		return errors.New("amount must be greater than 0")
	}
	comment := strings.TrimSpace(req.Comment)
	if comment == "" {
		return errors.New("please fill in the remark")
	}
	user, err := s.assertUserVisible(ctx, adminID, id)
	if err != nil {
		return err
	}

	// 后台充值不增加余额，只生成充值订单并交由业务系统入账
	if op == dto.BalanceOpRecharge {
		return s.createRechargeOrder(ctx, user.ID, amount, adminID)
	}

	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user biz.User
		found, err := lockForUpdate(tx, &user, id)
		if err != nil {
			return err
		}
		if !found {
			return errors.New("user not found")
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
		if op == dto.BalanceOpPunish {
			from = biz.LogFromOfficialPunishment
			cate = biz.LogCateDecrease
			if before < amount {
				return errors.New("insufficient balance to apply the penalty")
			}
			after = roundAmount(before - amount)
		} else {
			after = roundAmount(before + amount)
		}

		if businessFound {
			if err := tx.Model(&biz.UserBusiness{}).Where("id = ?", id).Update("amount", after).Error; err != nil {
				return fmt.Errorf("adjust balance failed: %w", err)
			}
		} else {
			// 业务扩展表尚无该用户记录（历史数据缺失），增加余额时按零余额补建
			business.Amount = after
			if err := tx.Create(&business).Error; err != nil {
				return fmt.Errorf("adjust balance failed: %w", err)
			}
		}

		logRow := biz.UserBusinessLog{
			UserID:       id,
			Cate:         cate,
			From:         from,
			OriginAmount: before,
			ChangeAmount: amount,
			Amount:       after,
			Comment:      balanceComment(op, comment),
			AdminID:      adminID,
		}
		return gorm.G[biz.UserBusinessLog](tx).Create(ctx, &logRow)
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
		return errors.New("user not found")
	}
	return nil
}

// UpdateChannel 修改用户所属业务员：改写业务库 aa_user 的 channel_code，并沿 parent_id 树同步其全部下级用户
// 数据权限双向校验 —— 用户当前所属业务员须在可见范围内（复用 assertUserVisible），
// 目标业务员同样须由当前管理员可见，避免把用户「转出」或「转入」权限外的业务员；
// 目标业务员须为启用状态，禁用业务员不允许转入；
// 下级用户随源用户无条件迁往同一目标业务员，不再逐个校验其原业务员是否在可见范围内；
// 业务员名下的人数 / 收益等统计由业务系统与队列维护，此处不做迁移；
// agentID 非 0 时额外把该用户自身的 agent_id 改绑到所选代理（仅影响本人，不随下级级联），
// 代理须为启用状态且归属所选业务员（代理以业务员编码 code 关联业务员，校验其 code 与目标业务员编码一致）
func (s *Service) UpdateChannel(ctx context.Context, pk string, req dto.UserUpdateChannelRequest, adminID uint) error {
	id, err := parseID(pk)
	if err != nil {
		return err
	}
	user, err := s.assertUserVisible(ctx, adminID, id)
	if err != nil {
		return err
	}

	channel, err := gorm.G[model.PromotionChannel](database.DB().WithContext(ctx)).
		Select("id", "code", "status").
		Where("id = ?", req.ChannelID).
		First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("target promoter not found")
		}
		return err
	}
	if !channel.Status {
		return errors.New("target promoter is disabled and cannot receive transfers")
	}
	code := strings.TrimSpace(util.FromPtr(channel.Code))
	if code == "" {
		return errors.New("target promoter has no promoter code")
	}
	if code == user.ChannelCode && req.AgentID == 0 {
		return errors.New("user already belongs to this promoter")
	}

	// 校验目标代理：须启用且归属所选业务员（代理以 code 关联业务员），命中后取其主键写库
	var agentID int64
	if req.AgentID > 0 {
		agent, err := gorm.G[model.PromotionAgent](database.DB().WithContext(ctx)).
			Select("id", "code", "status").
			Where("id = ?", req.AgentID).
			First(ctx)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("target agent not found")
			}
			return err
		}
		if !agent.Status {
			return errors.New("target agent is disabled and cannot be bound")
		}
		if strings.TrimSpace(agent.Code) != code {
			return errors.New("target agent does not belong to the selected promoter")
		}
		agentID = int64(agent.ID)
	}

	codes, unrestricted, err := s.visibleChannelCodes(ctx, adminID)
	if err != nil {
		return err
	}
	if !unrestricted && !slices.Contains(codes, code) {
		return errors.New("no permission to transfer user to this promoter")
	}

	// 源用户与其全部下级在同一事务内批量改到目标业务员编码，保证整棵子树一致迁移；
	// 代理改绑仅作用于源用户自身，在下级迁移之后单独更新，避免影响下级
	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ids, err := SubtreeUserIDs(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err = gorm.G[biz.User](tx).Where("id IN ?", ids).Update(ctx, "channel_code", code); err != nil {
			return err
		}
		if agentID > 0 {
			if _, err = gorm.G[biz.User](tx).Where("id = ?", id).Update(ctx, "agent_id", agentID); err != nil {
				return err
			}
		}
		return nil
	})
}

// SubtreeUserIDs 沿业务库 aa_user.parent_id 树自 root 逐层下钻，收集 root 自身及其全部下级用户 ID
// 以 seen 集合去重，异常自指数据（如 parent_id 指向自身或形成环路）不会导致死循环
func SubtreeUserIDs(ctx context.Context, tx *gorm.DB, root uint) ([]uint, error) {
	seen := map[uint]struct{}{root: {}}
	frontier := []uint{root}
	for len(frontier) > 0 {
		children, err := gorm.G[biz.User](tx).
			Select("id").
			Where("parent_id IN ?", frontier).
			Find(ctx)
		if err != nil {
			return nil, err
		}
		next := make([]uint, 0, len(children))
		for _, c := range children {
			if _, ok := seen[c.ID]; ok {
				continue
			}
			seen[c.ID] = struct{}{}
			next = append(next, c.ID)
		}
		frontier = next
	}

	ids := make([]uint, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	return ids, nil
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
func balanceComment(op int, comment string) string {
	kind := "后台奖励："
	if op == dto.BalanceOpPunish {
		kind = "后台惩罚："
	}
	return kind + comment
}

// createRechargeOrder 后台充值：仅补写一笔 is_reorder=2、状态为系统下单的充值订单，
// 并向订单队列投递通知由业务系统消费入账，不改用户余额、累计充值与资金明细
// 队列投递失败不回滚订单，仅记录日志，订单保留可手动重发
func (s *Service) createRechargeOrder(ctx context.Context, userID uint, amount float64, adminID uint) error {
	now := time.Now()
	order := biz.PayxOrder{
		// 订单号沿用业务系统口径：秒级时间戳 + 4 位随机数（共 18 位），靠 order_no 唯一索引兜底防重
		OrderNo:   now.Format("20060102150405") + strconv.Itoa(random.Int(1000, 10000)),
		UserID:    userID,
		Amount:    amount,
		PayAmount: amount,
		// 后台充值无真实支付渠道，但 method_id 为非空且无默认值的列，必须显式写入 0
		MethodID:  0,
		Status:    biz.PayOrderStatusSysCreated,
		IsReorder: biz.PayOrderReorderBackendRecharge,
		CreatedAt: now,

		ReorderAdmin: util.Ptr(int64(adminID)),
		ReorderAt:    &now,
	}
	// 仅写下列必要列，三方交易号 / 币种 / 支付时间等交表默认值，以规避模型与真实表结构的列名差异
	if err := gorm.G[biz.PayxOrder](s.repo.DB().WithContext(ctx)).
		Select("order_no", "user_id", "method_id", "amount", "pay_amount", "status", "is_reorder",
			"created_at", "reorder_admin", "reorder_at").
		Create(ctx, &order); err != nil {
		return fmt.Errorf("create admin recharge order failed: %w", err)
	}

	body, err := json.Marshal(dto.RechargeOrderMessage{
		OrderNo: order.OrderNo,
		Time:    now.Format(time.DateTime),
	})
	if err != nil {
		return fmt.Errorf("assemble admin recharge order message failed: %w", err)
	}
	if err := queue.Publish(ctx, rechargeOrderQueue, body); err != nil {
		log.Printf("service/user: 后台充值订单 %s 投递队列 %s 失败: %v", order.OrderNo, rechargeOrderQueue, err)
	}
	return nil
}

// roundAmount 金额统一保留两位小数，与业务表 decimal(22,2) 对齐
func roundAmount(v float64) float64 {
	return math.Round(v*100) / 100
}
