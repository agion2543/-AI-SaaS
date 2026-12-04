package service

import (
	"errors"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/repository"
	"go-web-gin-health/internal/utils"
)

// Merchant staff accounts reuse users with role=merchant_staff and the
// owner's merchant_id. Interface access is allowlisted in middleware;
// this service only lets the owner manage staff inside the same tenant.

type MerchantStaffView struct {
	ID          uint   `json:"id"`
	DisplayName string `json:"display_name"`
	Phone       string `json:"phone"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
}

func merchantStaffView(user model.User) MerchantStaffView {
	return MerchantStaffView{
		ID: user.ID, DisplayName: user.DisplayName,
		Phone: utils.MaskPhone(user.Phone), Status: user.Status,
		CreatedAt: user.CreatedAt.Format("2006-01-02 15:04"),
	}
}

func (s *MerchantService) ListMerchantStaff(merchantID uint) ([]MerchantStaffView, error) {
	var users []model.User
	if err := s.db.Where("merchant_id = ? AND role = ?", merchantID, "merchant_staff").
		Order("id ASC").Find(&users).Error; err != nil {
		return nil, err
	}
	views := make([]MerchantStaffView, 0, len(users))
	for _, user := range users {
		views = append(views, merchantStaffView(user))
	}
	return views, nil
}

func (s *MerchantService) CreateMerchantStaff(merchantID uint, req dto.CreateMerchantStaffRequest, audit AuditEvent) (*MerchantStaffView, error) {
	phone := normalizePhone(req.Phone)
	name := strings.TrimSpace(req.DisplayName)
	if name == "" {
		return nil, errors.New("店员姓名不能为空")
	}
	if !isValidMainlandPhone(phone) {
		return nil, errors.New("手机号必须为 11 位数字")
	}
	if len(req.Password) < 6 || len(req.Password) > 72 {
		return nil, errors.New("密码至少 6 位")
	}
	if _, err := s.users.FindByPhone(phone); err == nil {
		return nil, errors.New("该手机号已被注册")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	hash, err := utils.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}
	user := &model.User{
		UUID: uuid.NewString(), Email: newPendingEmail(), Phone: phone,
		MerchantID: &merchantID, Role: "merchant_staff", PasswordHash: hash,
		DisplayName: name, Status: "active", MemberLevel: "free",
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := repository.NewUserRepository(tx).Create(user); err != nil {
			return err
		}
		audit.Input.Action = "merchant_staff_created"
		audit.Input.TargetType = "merchant_staff"
		audit.Input.TargetID = user.ID
		audit.Input.MerchantID = &merchantID
		audit.Input.Detail = map[string]interface{}{"status_after": "active"}
		return AppendAuditTx(tx, audit)
	})
	if err != nil {
		return nil, err
	}
	view := merchantStaffView(*user)
	return &view, nil
}

func (s *MerchantService) UpdateMerchantStaffStatus(merchantID, staffID uint, status string, audit AuditEvent) (*MerchantStaffView, error) {
	if status != "active" && status != "disabled" {
		return nil, errors.New("状态无效")
	}
	var user model.User
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND merchant_id = ? AND role = ?", staffID, merchantID, "merchant_staff").
			First(&user).Error; err != nil {
			return errors.New("店员不存在")
		}
		before := user.Status
		if before == status {
			return nil
		}
		if err := tx.Model(&user).Update("status", status).Error; err != nil {
			return err
		}
		user.Status = status
		audit.Input.Action = "merchant_staff_status_updated"
		audit.Input.TargetType = "merchant_staff"
		audit.Input.TargetID = user.ID
		audit.Input.MerchantID = &merchantID
		audit.Input.Detail = map[string]interface{}{"status_before": before, "status_after": status}
		return AppendAuditTx(tx, audit)
	})
	if err != nil {
		return nil, err
	}
	view := merchantStaffView(user)
	return &view, nil
}

func (s *MerchantService) ResetMerchantStaffPassword(merchantID, staffID uint, password string, audit AuditEvent) error {
	if len(password) < 6 || len(password) > 72 {
		return errors.New("密码至少 6 位")
	}
	hash, err := utils.HashPassword(password)
	if err != nil {
		return err
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND merchant_id = ? AND role = ?", staffID, merchantID, "merchant_staff").
			First(&user).Error; err != nil {
			return errors.New("店员不存在")
		}
		if err := tx.Model(&user).Updates(map[string]interface{}{
			"password_hash": hash, "failed_login_attempts": 0,
			"last_failed_login_at": nil, "login_locked_until": nil,
		}).Error; err != nil {
			return err
		}
		audit.Input.Action = "merchant_staff_password_reset"
		audit.Input.TargetType = "merchant_staff"
		audit.Input.TargetID = user.ID
		audit.Input.MerchantID = &merchantID
		audit.Input.Detail = map[string]interface{}{"status_after": user.Status}
		return AppendAuditTx(tx, audit)
	})
}
