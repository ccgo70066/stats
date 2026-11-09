package promotion

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// minAdminAccountFieldLen 登录账号名与密码的最小长度（字符数），推广公司、业务员创建账号及改密均需满足
const minAdminAccountFieldLen = 6

// createAdminAccount 在事务 tx 内创建一个管理员登录账号，并回填指定角色组 groupID（0 表示不分配）
// username 为前端输入的登录账号名，nickname 为展示昵称（取公司名/业务员名），
// password 为明文（内部 bcrypt 加密），返回新账号主键 ID
// 与推广记录共用同一事务，保证账号与记录的创建原子一致
func createAdminAccount(ctx context.Context, tx *gorm.DB, username, nickname, password string, groupID uint) (uint, error) {
	if username == "" {
		return 0, errors.New("登录账号名不能为空")
	}
	if password == "" {
		return 0, errors.New("登录账号密码不能为空")
	}
	if utf8.RuneCountInString(username) < minAdminAccountFieldLen {
		return 0, fmt.Errorf("登录账号名长度不能少于 %d 位", minAdminAccountFieldLen)
	}
	if utf8.RuneCountInString(password) < minAdminAccountFieldLen {
		return 0, fmt.Errorf("登录账号密码长度不能少于 %d 位", minAdminAccountFieldLen)
	}

	// 用户名唯一校验，避免撞上唯一索引给出晦涩的数据库错误
	if _, err := gorm.G[model.Admin](tx).Where("username = ?", username).First(ctx); err == nil {
		return 0, fmt.Errorf("登录账号已存在: %s", username)
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, err
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return 0, fmt.Errorf("密码加密失败: %w", err)
	}

	// 昵称为空时回退使用登录账号名
	if nickname == "" {
		nickname = username
	}

	admin := model.Admin{
		Username: username,
		Nickname: nickname,
		Password: string(hashed),
		Status:   "enable",
		Avatar:   new("/static/images/avatar.png"),
	}
	if err := gorm.G[model.Admin](tx).Create(ctx, &admin); err != nil {
		return 0, fmt.Errorf("创建登录账号失败: %w", err)
	}

	// 分配固定角色组（groupID 为 0 时跳过）
	if groupID > 0 {
		access := model.AdminGroupAccess{UID: admin.ID, GroupID: groupID}
		if err := gorm.G[model.AdminGroupAccess](tx).Create(ctx, &access); err != nil {
			return 0, fmt.Errorf("分配登录账号角色组失败: %w", err)
		}
	}

	return admin.ID, nil
}

// deleteAdminAccounts 在事务 tx 内删除给定 admin_id 列表对应的登录账号及其角色组关联
// 自动过滤 0 值（未绑定账号的记录），adminIDs 为空时直接返回
func deleteAdminAccounts(ctx context.Context, tx *gorm.DB, adminIDs []int64) error {
	uids := make([]uint, 0, len(adminIDs))
	for _, id := range adminIDs {
		if id > 0 {
			uids = append(uids, uint(id))
		}
	}
	if len(uids) == 0 {
		return nil
	}

	// 先删角色组关联，再物理删除账号（Admin 含软删字段，需 Unscoped 硬删，泛型接口未暴露 Unscoped 故用传统 API）
	if _, err := gorm.G[model.AdminGroupAccess](tx).Where("uid IN ?", uids).Delete(ctx); err != nil {
		return fmt.Errorf("删除登录账号角色组关联失败: %w", err)
	}
	if err := tx.Unscoped().Where("id IN ?", uids).Delete(new(model.Admin)).Error; err != nil {
		return fmt.Errorf("删除登录账号失败: %w", err)
	}
	return nil
}

// setAdminPassword 更新指定 admin 账号的密码（password 为明文，内部 bcrypt 加密）
// adminID 为 0 或 password 为空时不执行任何操作（编辑时密码留空即不修改）
func setAdminPassword(ctx context.Context, db *gorm.DB, adminID uint, password string) error {
	if adminID == 0 || password == "" {
		return nil
	}
	if utf8.RuneCountInString(password) < minAdminAccountFieldLen {
		return fmt.Errorf("登录账号密码长度不能少于 %d 位", minAdminAccountFieldLen)
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("密码加密失败: %w", err)
	}
	if err := db.WithContext(ctx).Model(new(model.Admin)).Where("id = ?", adminID).Update("password", string(hashed)).Error; err != nil {
		return fmt.Errorf("更新登录账号密码失败: %w", err)
	}
	return nil
}

// setAdminNickname 更新指定 admin 账号的昵称（用于推广公司/业务员改名时同步绑定账号的展示昵称）
// adminID 为 0 或 nickname 为空时不执行任何操作（未改名或未绑定账号时保持原状）
func setAdminNickname(ctx context.Context, db *gorm.DB, adminID uint, nickname string) error {
	if adminID == 0 || nickname == "" {
		return nil
	}
	if err := db.WithContext(ctx).Model(new(model.Admin)).Where("id = ?", adminID).Update("nickname", nickname).Error; err != nil {
		return fmt.Errorf("更新登录账号昵称失败: %w", err)
	}
	return nil
}

// SyncNicknameToPromotionRecords 将 admin 账号的昵称回写至其绑定的推广公司/业务员/渠道记录的 name（setAdminNickname 的反向同步）
// 公司/业务员/渠道用户在个人中心或管理员管理中修改昵称时，同步到公司表/业务员表/渠道表；
// 仅更新绑定了该账号且名称与昵称不一致的记录，未绑定时三张表均命中 0 行自然跳过
func SyncNicknameToPromotionRecords(ctx context.Context, db *gorm.DB, adminID uint, nickname string) error {
	if adminID == 0 || nickname == "" {
		return nil
	}
	if _, err := gorm.G[model.PromotionCompany](db).Where("admin_id = ? AND name <> ?", adminID, nickname).Update(ctx, "name", nickname); err != nil {
		return fmt.Errorf("同步推广公司名称失败: %w", err)
	}
	if _, err := gorm.G[model.PromotionPromoter](db).Where("admin_id = ? AND name <> ?", adminID, nickname).Update(ctx, "name", nickname); err != nil {
		return fmt.Errorf("同步业务员名称失败: %w", err)
	}
	if _, err := gorm.G[model.PromotionChannel](db).Where("admin_id = ? AND name <> ?", adminID, nickname).Update(ctx, "name", nickname); err != nil {
		return fmt.Errorf("同步推广渠道名称失败: %w", err)
	}
	return nil
}
