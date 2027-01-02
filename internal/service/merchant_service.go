package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/repository"
	"go-web-gin-health/internal/utils"
)

type MerchantService struct {
	cfg        *config.Config
	db         *gorm.DB
	merchants  *repository.MerchantRepository
	users      *repository.UserRepository
	stores     *repository.StoreRepository
	products   *repository.StoreProductRepository
	leads      *repository.CustomerLeadRepository
	promotions *repository.PromotionRepository
	plans      *repository.MerchantPlanRepository
	orders     *repository.OrderRepository
	packages   *repository.PackageRepository
	cards      *repository.CardRepository
	codes      *repository.VerificationCodeRepository
	systems    *repository.SystemRepository
	ai         *AIService
	// opsScriptCache holds the AI-generated content script per
	// merchant+scenario+Beijing date so a page refresh returns the same
	// script instead of generating (and recording usage) again. See
	// OpsContentScripts in ops_dashboard_service.go.
	opsScriptCacheMu sync.Mutex
	opsScriptCache   map[string]OpsContentScript
	opsScriptCalls   map[string]*opsContentScriptCall
}

func NewMerchantService(cfg *config.Config, db *gorm.DB) *MerchantService {
	return &MerchantService{
		cfg:        cfg,
		db:         db,
		merchants:  repository.NewMerchantRepository(db),
		users:      repository.NewUserRepository(db),
		stores:     repository.NewStoreRepository(db),
		products:   repository.NewStoreProductRepository(db),
		leads:      repository.NewCustomerLeadRepository(db),
		promotions: repository.NewPromotionRepository(db),
		plans:      repository.NewMerchantPlanRepository(db),
		orders:     repository.NewOrderRepository(db),
		packages:   repository.NewPackageRepository(db),
		cards:      repository.NewCardRepository(db),
		codes:      repository.NewVerificationCodeRepository(db),
		systems:    repository.NewSystemRepository(db),
		ai:         NewAIService(cfg),
	}
}

func (s *MerchantService) SendRegisterCode(req dto.SendSMSCodeRequest) error {
	phone := normalizePhone(req.Phone)
	if !isValidMainlandPhone(phone) {
		return errors.New("\u624b\u673a\u53f7\u5fc5\u987b\u4e3a 11 \u4f4d\u6570\u5b57")
	}
	if _, err := s.users.FindByPhone(phone); err == nil {
		return errors.New("\u8054\u7cfb\u4eba\u624b\u673a\u53f7\u5df2\u88ab\u6ce8\u518c")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return s.issueMerchantVerificationCode(phone, "merchant_register", nil)
}

func (s *MerchantService) Register(req dto.MerchantRegisterRequest, audit ...AuditEvent) (*model.Merchant, *model.User, string, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.ContactPhone = normalizePhone(req.ContactPhone)
	req.SMSCode = strings.TrimSpace(req.SMSCode)

	if req.Name == "" {
		return nil, nil, "", errors.New("\u5546\u5bb6\u540d\u79f0\u4e0d\u80fd\u4e3a\u7a7a")
	}
	if !isValidMainlandPhone(req.ContactPhone) {
		return nil, nil, "", errors.New("\u8054\u7cfb\u4eba\u624b\u673a\u53f7\u5fc5\u987b\u4e3a 11 \u4f4d\u6570\u5b57")
	}
	if len(req.Password) < 6 {
		return nil, nil, "", errors.New("\u5bc6\u7801\u81f3\u5c11 6 \u4f4d")
	}
	if req.Password != req.ConfirmPassword {
		return nil, nil, "", errors.New("\u4e24\u6b21\u8f93\u5165\u7684\u5bc6\u7801\u4e0d\u4e00\u81f4")
	}
	// Consent must be explicit and for the current document version; check
	// before consuming the SMS code so a rejected attempt keeps the code.
	if !req.AgreedTerms || strings.TrimSpace(req.AgreementVersion) != LegalDocsVersion {
		return nil, nil, "", errors.New("请先阅读并勾选同意《商家服务协议》《隐私政策》《订阅服务规则》《商家数据处理与委托协议》")
	}
	if err := s.consumeMerchantVerificationCode(req.ContactPhone, "merchant_register", req.SMSCode, nil); err != nil {
		return nil, nil, "", err
	}

	if _, err := s.merchants.FindByName(req.Name); err == nil {
		return nil, nil, "", errors.New("\u5546\u5bb6\u540d\u79f0\u5df2\u5b58\u5728\uff0c\u8bf7\u66f4\u6362\u540e\u91cd\u8bd5")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, "", err
	}

	if _, err := s.users.FindByPhone(req.ContactPhone); err == nil {
		return nil, nil, "", errors.New("\u8054\u7cfb\u4eba\u624b\u673a\u53f7\u5df2\u88ab\u6ce8\u518c")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, "", err
	}

	hash, err := utils.HashPassword(req.Password)
	if err != nil {
		return nil, nil, "", err
	}

	var merchant *model.Merchant
	var user *model.User

	err = s.db.Transaction(func(tx *gorm.DB) error {
		merchantRepo := repository.NewMerchantRepository(tx)
		userRepo := repository.NewUserRepository(tx)

		planName := model.MerchantBasicFreePlanName
		var trialExpireAt *time.Time
		if req.ProductLine == "zhongcaoka" {
			planName = model.MerchantZhongcaokaPlanName
			expire := time.Now().AddDate(0, 0, model.ZhongcaokaTrialDays)
			trialExpireAt = &expire
		}
		merchant = &model.Merchant{
			Name:                  req.Name,
			ContactPhone:          req.ContactPhone,
			Status:                "active",
			SubscriptionPlan:      planName,
			SubscriptionStatus:    model.MerchantSubscriptionStatusFree,
			SubscriptionExpireAt:  trialExpireAt,
			SubscriptionExpiredAt: trialExpireAt,
		}
		if err := merchantRepo.Create(merchant); err != nil {
			return err
		}

		user = &model.User{
			UUID:         uuid.NewString(),
			Email:        newPendingEmail(),
			Phone:        req.ContactPhone,
			MerchantID:   ptrUint(uint(merchant.ID)),
			Role:         "merchant_admin",
			PasswordHash: hash,
			DisplayName:  req.Name,
			Status:       "active",
			MemberLevel:  "free",
		}
		if err := userRepo.Create(user); err != nil {
			return err
		}

		// Registration self-activates the basic-free entitlement in the same
		// transaction as the merchant/user rows; no per-merchant review queue.
		merchantID := merchant.ID
		consentActor := AuditActor{ID: user.ID, Type: "merchant_admin"}
		if len(audit) > 0 {
			consentActor.IP = audit[0].Actor.IP
			consentActor.UserAgent = audit[0].Actor.UserAgent
		}
		if err := AppendAuditTx(tx, AuditEvent{
			Actor: consentActor,
			Input: AuditRecordInput{
				Action:     "merchant_terms_agreed",
				TargetType: "merchant",
				TargetID:   merchant.ID,
				MerchantID: &merchantID,
				Detail: map[string]interface{}{
					"agreement_version":          LegalDocsVersion,
					"privacy_version":            LegalDocsVersion,
					"subscription_rules_version": LegalDocsVersion,
					"data_processing_version":    LegalDocsVersion,
				},
			},
		}); err != nil {
			return err
		}
		if err := AppendAuditTx(tx, AuditEvent{
			Actor: AuditActor{ID: user.ID, Type: "merchant_admin"},
			Input: AuditRecordInput{
				Action:     "merchant_self_service_free_activated",
				TargetType: "merchant",
				TargetID:   merchant.ID,
				TargetName: merchant.Name,
				MerchantID: &merchantID,
				Detail:     map[string]interface{}{"status": "active", "subscription_status": model.MerchantSubscriptionStatusFree, "subscription_plan": model.MerchantBasicFreePlanName},
			},
		}); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return nil, nil, "", err
	}

	token, err := utils.GenerateUserToken(s.cfg.JWTSecret, *user, 72)
	return merchant, user, token, err
}

// ResubmitOnboarding clears a rejection back to a clean pending state. It
// is only callable while the merchant is pending AND carries a rejection
// record (non-empty review reason with a review time); editing merchant
// info does not resubmit. NOTE: AppendAuditTx stores only the audit
// purpose, not the event Detail, so the previous reason is not recoverable
// from the audit row after it is cleared here — only the rejection and the
// resubmission (actor, time, merchant) remain on record. The service still
// passes previous_reason in the audit event Detail, matching the refund
// review precedent.
func (s *MerchantService) ResubmitOnboarding(merchantID uint, audit ...AuditEvent) (*model.Merchant, error) {
	var merchant model.Merchant
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&merchant, merchantID).Error; err != nil {
			return errors.New("商家信息不存在")
		}
		if merchant.Status != "pending" {
			return errors.New("当前商家不是待审核状态，无需重新提交")
		}
		if strings.TrimSpace(merchant.ReviewReason) == "" || merchant.ReviewedAt == nil {
			return errors.New("当前没有被拒绝的审核记录，无需重新提交")
		}
		previousReason := merchant.ReviewReason
		merchant.ReviewReason = ""
		merchant.ReviewedBy = 0
		merchant.ReviewedAt = nil
		if err := tx.Save(&merchant).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "merchant"
			event.Input.TargetID = merchant.ID
			event.Input.TargetName = merchant.Name
			event.Input.MerchantID = &merchant.ID
			if event.Input.Detail == nil {
				event.Input.Detail = map[string]interface{}{}
			}
			event.Input.Detail["previous_reason"] = previousReason
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &merchant, nil
}

func (s *MerchantService) Login(req dto.MerchantLoginRequest) (*model.Merchant, *model.User, string, error) {
	phone := normalizePhone(req.Phone)
	if !isValidMainlandPhone(phone) {
		return nil, nil, "", errors.New("\u624b\u673a\u53f7\u5fc5\u987b\u4e3a 11 \u4f4d\u6570\u5b57")
	}
	// login_type is optional for backward compatibility: older clients send
	// only phone+password. "code" selects SMS-code login (scene merchant_login).
	loginType := strings.TrimSpace(req.LoginType)
	if loginType == "" {
		loginType = "password"
	}
	if loginType != "password" && loginType != "code" {
		return nil, nil, "", errors.New("不支持的登录方式")
	}

	user, err := s.users.FindByPhone(phone)
	if err != nil {
		// Deliberately distinct from the wrong-password message so the login
		// page can guide an unregistered phone to registration. The
		// merchant reset-code endpoint already reveals the same fact
		// ("商家账号不存在"), so this adds no new enumeration surface.
		return nil, nil, "", errors.New("该手机号未注册，请先注册")
	}
	if user.Role != "merchant_admin" && user.Role != "merchant_staff" {
		return nil, nil, "", errors.New("该账号不是商家账号")
	}
	if user.Status != "active" {
		return nil, nil, "", errors.New("账号已被禁用")
	}
	if user.Role == "merchant_staff" && loginType == "code" {
		return nil, nil, "", errors.New("店员账号请使用手机号和密码登录")
	}
	if loginType == "code" {
		if err := s.consumeMerchantVerificationCode(phone, "merchant_login", strings.TrimSpace(req.SMSCode), &user.ID); err != nil {
			return nil, nil, "", err
		}
		if err := resetUserLoginLock(s.db, user.ID); err != nil {
			return nil, nil, "", err
		}
		clearUserLoginLock(user)
	} else {
		authenticated, err := authenticateUserPassword(s.db, user.ID, req.Password, "merchant_login_locked", user.MerchantID)
		if err != nil {
			return nil, nil, "", err
		}
		user = authenticated
	}
	if user.Role != "merchant_admin" && user.Role != "merchant_staff" {
		return nil, nil, "", errors.New("该账号不是商家账号")
	}
	if user.MerchantID == nil {
		return nil, nil, "", errors.New("\u5546\u5bb6\u4fe1\u606f\u4e0d\u5b58\u5728")
	}

	merchant, err := s.merchants.FindByID(*user.MerchantID)
	if err != nil {
		return nil, nil, "", errors.New("\u5546\u5bb6\u4fe1\u606f\u4e0d\u5b58\u5728")
	}
	if merchant.Status == "suspended" {
		return nil, nil, "", errors.New("\u5546\u5bb6\u5df2\u88ab\u7981\u7528")
	}

	token, err := utils.GenerateUserToken(s.cfg.JWTSecret, *user, 72)
	return merchant, user, token, err
}

// SendLoginCode issues a one-time code for merchant SMS-code login
// (scene merchant_login): hosted PNVS when configured, otherwise the
// explicit-development fixed code, otherwise it fails closed.
func (s *MerchantService) SendLoginCode(req dto.MerchantSendLoginCodeRequest) error {
	phone := normalizePhone(req.Phone)
	if !isValidMainlandPhone(phone) {
		return errors.New("手机号必须为 11 位数字")
	}
	user, err := s.users.FindByPhone(phone)
	if err != nil || user.Role != "merchant_admin" {
		return errors.New("商家账号不存在")
	}
	return s.issueMerchantVerificationCode(phone, "merchant_login", &user.ID)
}

func (s *MerchantService) SendPasswordResetCode(req dto.MerchantSendPasswordResetCodeRequest) error {
	phone := normalizePhone(req.Phone)
	if !isValidMainlandPhone(phone) {
		return errors.New("手机号必须为 11 位数字")
	}
	user, err := s.users.FindByPhone(phone)
	if err != nil || user.Role != "merchant_admin" {
		return errors.New("商家账号不存在")
	}
	return s.issueMerchantVerificationCode(phone, "merchant_reset_password", &user.ID)
}

func (s *MerchantService) ResetPassword(req dto.MerchantResetPasswordRequest) error {
	phone := normalizePhone(req.Phone)
	req.SMSCode = strings.TrimSpace(req.SMSCode)
	if !isValidMainlandPhone(phone) {
		return errors.New("手机号必须为 11 位数字")
	}
	if len(req.NewPassword) < 6 {
		return errors.New("新密码至少 6 位")
	}
	if req.NewPassword != req.ConfirmPassword {
		return errors.New("两次输入的新密码不一致")
	}
	user, err := s.users.FindByPhone(phone)
	if err != nil || user.Role != "merchant_admin" {
		return errors.New("商家账号不存在")
	}
	if err := s.consumeMerchantVerificationCode(phone, "merchant_reset_password", req.SMSCode, &user.ID); err != nil {
		return err
	}
	hash, err := utils.HashPassword(req.NewPassword)
	if err != nil {
		return err
	}
	user.PasswordHash = hash
	clearUserLoginLock(user)
	return s.users.Save(user)
}

func (s *MerchantService) ChangePassword(userID uint, req dto.MerchantChangePasswordRequest) error {
	if len(req.NewPassword) < 6 {
		return errors.New("新密码至少 6 位")
	}
	if req.NewPassword != req.ConfirmPassword {
		return errors.New("两次输入的新密码不一致")
	}
	user, err := s.users.FindByID(userID)
	if err != nil || (user.Role != "merchant_admin" && user.Role != "merchant_staff") {
		return errors.New("商家账号不存在")
	}
	if !utils.CheckPassword(user.PasswordHash, req.OldPassword) {
		return errors.New("原密码错误")
	}
	hash, err := utils.HashPassword(req.NewPassword)
	if err != nil {
		return err
	}
	user.PasswordHash = hash
	clearUserLoginLock(user)
	return s.users.Save(user)
}

func (s *MerchantService) RedeemSubscriptionCard(userID, merchantID uint, req dto.MerchantRedeemCardRequest) (*model.Merchant, *model.CardCode, error) {
	code := strings.TrimSpace(req.Code)
	if code == "" {
		return nil, nil, errors.New("请输入卡密")
	}
	card, err := s.cards.FindByCode(code)
	if err != nil {
		return nil, nil, errors.New("卡密不存在")
	}
	if card.Status != "unused" {
		return nil, nil, errors.New("卡密已被使用或已失效")
	}
	if card.ExpiredAt != nil && card.ExpiredAt.Before(time.Now()) {
		return nil, nil, errors.New("卡密已过期")
	}
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, nil, errors.New("商家信息不存在")
	}
	if merchant.Status == "suspended" {
		return nil, nil, errors.New("商家已被禁用")
	}
	if merchant.Status == "pending" {
		return nil, nil, errors.New("历史待处理账号需平台处置后才能兑换卡密开通订阅")
	}
	if merchant.SubscriptionStatus == "paused" {
		return nil, nil, errors.New("订阅已被平台暂停，续费或兑换卡密不会自动解除暂停，请联系平台处理")
	}
	durationDays := card.Package.DurationDays
	if durationDays <= 0 && card.Package.IsLifetime {
		durationDays = 36500
	}
	if durationDays <= 0 {
		durationDays = 30
	}

	now := time.Now()
	base := now
	if merchant.SubscriptionExpireAt != nil && merchant.SubscriptionExpireAt.After(now) {
		base = *merchant.SubscriptionExpireAt
	}
	expire := base.AddDate(0, 0, durationDays)

	err = s.db.Transaction(func(tx *gorm.DB) error {
		merchantRepo := repository.NewMerchantRepository(tx)

		merchant.SubscriptionStatus = "active"
		merchant.SubscriptionPlan = card.Package.Code
		merchant.SubscriptionExpireAt = &expire
		merchant.SubscriptionExpiredAt = &expire
		tail := card.Code
		if len(tail) > 4 {
			tail = tail[len(tail)-4:]
		}
		merchant.SubscriptionNote = fmt.Sprintf("卡密兑换：****%s，延长 %d 天", tail, durationDays)
		if err := merchantRepo.Save(merchant); err != nil {
			return err
		}

		claim := tx.Model(&model.CardCode{}).Where("id = ? AND status = ?", card.ID, "unused").Updates(map[string]interface{}{"status": "used", "redeemed_by": userID, "redeemed_at": now})
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected != 1 {
			return errors.New("卡密已被使用或已失效")
		}
		card.Status = "used"
		card.RedeemedBy = &userID
		card.RedeemedAt = &now
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return merchant, card, nil
}

func (s *MerchantService) GetInfo(merchantID uint) (*model.Merchant, error) {
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("\u5546\u5bb6\u4fe1\u606f\u4e0d\u5b58\u5728")
	}
	return merchant, nil
}

func (s *MerchantService) SubscriptionInfo(merchantID uint) (map[string]interface{}, error) {
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("\u5546\u5bb6\u4fe1\u606f\u4e0d\u5b58\u5728")
	}
	plans, err := s.plans.List()
	if err != nil {
		return nil, err
	}
	if syncMerchantSubscriptionFields(merchant, plans) && merchant.HasActiveSubscriptionAt(time.Now()) {
		_ = s.merchants.Save(merchant)
	}
	active := merchant.HasActiveSubscriptionAt(time.Now())
	return map[string]interface{}{
		"merchant":          merchant,
		"plans":             plans,
		"active":            active,
		"basic_free":        merchant.IsBasicFree(),
		"product_line":      merchant.ProductLine(),
		"zhongcaoka_only":   merchant.IsZhongcaokaOnly(),
		"zhongcaoka_access": merchant.ZhongcaokaAccessAt(time.Now()),
		"growth_active":     active,
		"platform_payment":  s.platformSubscriptionPaymentConfig(),
	}, nil
}

func (s *MerchantService) platformSubscriptionPaymentConfig() map[string]string {
	configs, err := s.systems.List()
	if err != nil {
		return map[string]string{}
	}
	result := map[string]string{}
	for _, item := range configs {
		switch item.ConfigKey {
		case "platform_alipay_qr_code", "platform_wechat_qr_code", "platform_subscription_note":
			result[item.ConfigKey] = item.ConfigValue
		}
	}
	return result
}

func (s *MerchantService) CheckSubscription(merchantID uint) (bool, error) {
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return false, errors.New("\u5546\u5bb6\u4fe1\u606f\u4e0d\u5b58\u5728")
	}
	return merchant.IsBasicFree() || merchant.HasActiveSubscriptionAt(time.Now()), nil
}

func (s *MerchantService) SubscriptionOrderStatus(merchantID uint, orderNo string) (map[string]interface{}, error) {
	order, err := s.orders.FindByOrderNo(orderNo)
	if err != nil {
		return nil, errors.New("\u8ba2\u5355\u4e0d\u5b58\u5728")
	}
	if order.OrderType != "merchant_subscription" || order.MerchantID == nil || *order.MerchantID != merchantID {
		return nil, errors.New("\u8ba2\u5355\u4e0d\u5b58\u5728")
	}
	valid, _ := s.CheckSubscription(merchantID)
	return map[string]interface{}{
		"order_no":    order.OrderNo,
		"status":      order.Status,
		"paid":        order.Status == "paid",
		"valid":       valid,
		"marked_paid": orderHasAction(order.OperationLogs, "merchant_subscription_paid_marked"),
	}, nil
}

// SubscriptionOrderHistory is the merchant's own subscription order
// list with the platform confirmation evidence (batch L). Read-only;
// scoped strictly to the caller's merchant.
func (s *MerchantService) SubscriptionOrderHistory(merchantID uint) ([]map[string]interface{}, error) {
	var orders []model.Order
	if err := s.db.Where("merchant_id = ? AND order_type = ?", merchantID, "merchant_subscription").
		Order("id desc").Limit(50).Find(&orders).Error; err != nil {
		return nil, err
	}
	list := make([]map[string]interface{}, 0, len(orders))
	for _, order := range orders {
		item := map[string]interface{}{
			"order_no":            order.OrderNo,
			"plan_name":           "",
			"amount_cents":        order.TotalAmount,
			"status":              order.Status,
			"marked_paid":         orderHasAction(order.OperationLogs, "merchant_subscription_paid_marked"),
			"created_at":          order.CreatedAt,
			"paid_at":             order.PaidAt,
			"subscription_end_at": order.SubscriptionEndAt,
		}
		if order.PlanNameSnapshot != nil {
			item["plan_name"] = *order.PlanNameSnapshot
		}
		var payment model.PaymentRecord
		if err := s.db.Where("order_id = ? AND status = ?", order.ID, "success").
			Order("id desc").First(&payment).Error; err == nil {
			item["confirmation"] = map[string]interface{}{
				"evidence_note":       payment.EvidenceNote,
				"actual_amount_cents": payment.ActualAmountCents,
				"channel":             payment.PaymentChannel,
				"evidence_paid_at":    payment.EvidencePaidAt,
				"confirmed_at":        payment.CreatedAt,
				"operator_role":       payment.OperatorRole,
			}
		}
		list = append(list, item)
	}
	return list, nil
}

func (s *MerchantService) MarkSubscriptionOrderPaid(merchantID uint, orderNo string) (*model.Order, error) {
	order, err := s.orders.FindByOrderNo(orderNo)
	if err != nil {
		return nil, errors.New("订阅订单不存在")
	}
	if order.OrderType != "merchant_subscription" || order.MerchantID == nil || *order.MerchantID != merchantID {
		return nil, errors.New("订阅订单不存在")
	}
	if order.Status == "paid" {
		return order, nil
	}
	if order.Status != "pending" {
		return nil, errors.New("当前订阅订单不能标记付款")
	}
	if !orderHasAction(order.OperationLogs, "merchant_subscription_paid_marked") {
		order.OperationLogs = appendMerchantOrderLog(order.OperationLogs, "merchant_subscription_paid_marked", "商家已提交付款提醒，等待平台核对到账")
	}
	if strings.TrimSpace(order.PaymentChannel) == "" {
		order.PaymentChannel = "platform_qr"
	}
	if err := s.orders.Save(order); err != nil {
		return nil, err
	}
	return order, nil
}

func appendMerchantOrderLog(raw, action, text string) string {
	var logs []OrderOperationLog
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &logs)
	}
	logs = append(logs, OrderOperationLog{
		Action: action,
		Text:   text,
		Time:   time.Now().Format(time.RFC3339),
	})
	bytes, err := json.Marshal(logs)
	if err != nil {
		return raw
	}
	return string(bytes)
}

func syncMerchantSubscriptionFields(merchant *model.Merchant, plans []model.MerchantPlan) bool {
	if merchant == nil {
		return false
	}
	changed := false
	if merchant.SubscriptionExpireAt == nil && merchant.SubscriptionExpiredAt != nil {
		merchant.SubscriptionExpireAt = merchant.SubscriptionExpiredAt
		changed = true
	}
	if merchant.SubscriptionExpiredAt == nil && merchant.SubscriptionExpireAt != nil {
		merchant.SubscriptionExpiredAt = merchant.SubscriptionExpireAt
		changed = true
	}
	if merchant.SubscriptionPlanID == nil && merchant.SubscriptionPlan != "" {
		targetName := map[string]string{"month": "月付", "year": "年付"}[merchant.SubscriptionPlan]
		for _, plan := range plans {
			if plan.Name == targetName {
				merchant.SubscriptionPlanID = &plan.ID
				changed = true
				break
			}
		}
	}
	return changed
}

func (s *MerchantService) CreateSubscriptionOrder(userID, merchantID uint, req dto.CreateMerchantSubscriptionOrderRequest) (*model.Order, error) {
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("\u5546\u5bb6\u4fe1\u606f\u4e0d\u5b58\u5728")
	}
	if merchant.Status == "suspended" {
		return nil, errors.New("\u5546\u5bb6\u5df2\u88ab\u7981\u7528")
	}
	if merchant.Status == "pending" {
		return nil, errors.New("历史待处理账号需平台处置后才能开通订阅")
	}
	plan, err := s.plans.FindByID(req.PlanID)
	if err != nil {
		return nil, errors.New("\u8ba2\u9605\u5957\u9910\u4e0d\u5b58\u5728")
	}
	var fallbackPackage model.MembershipPackage
	if err := s.db.Order("id asc").First(&fallbackPackage).Error; err != nil {
		return nil, errors.New("\u7cfb\u7edf\u4f1a\u5458\u5957\u9910\u672a\u521d\u59cb\u5316")
	}
	// Batch L idempotency: a double tap (or retry after a lost
	// response) must not mint a second payable order. Reuse the
	// merchant's existing unexpired pending order for the same plan;
	// an order already marked paid never expires, so it is reused
	// regardless of age. Expired unmarked orders fall through and a
	// fresh order is created.
	var existing model.Order
	err = s.db.Where("merchant_id = ? AND order_type = ? AND merchant_plan_id = ? AND status IN ?",
		merchantID, "merchant_subscription", plan.ID, []string{"pending", "payment_confirming"}).
		Order("id desc").First(&existing).Error
	if err == nil {
		marked := orderHasAction(existing.OperationLogs, "merchant_subscription_paid_marked")
		if marked || existing.Status == "payment_confirming" || time.Since(existing.CreatedAt) < checkoutOrderExpiryDuration {
			existing.Merchant = merchant
			existing.MerchantPlan = plan
			var reusePackage model.MembershipPackage
			if existing.PackageID != nil {
				if pkgErr := s.db.First(&reusePackage, *existing.PackageID).Error; pkgErr == nil {
					existing.Package = &reusePackage
				}
			}
			return &existing, nil
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	channel := strings.TrimSpace(req.PaymentChannel)
	if channel == "" {
		channel = "alipay"
	}
	planNameSnapshot := plan.Name
	planPriceSnapshot := plan.PriceCents
	planDurationSnapshot := plan.DurationDays
	order := &model.Order{
		OrderNo:                  fmt.Sprintf("MSUB%d", time.Now().UnixNano()),
		OrderType:                "merchant_subscription",
		UserID:                   ptrUint(userID),
		MerchantID:               &merchantID,
		PackageID:                &fallbackPackage.ID,
		MerchantPlanID:           &plan.ID,
		PlanNameSnapshot:         &planNameSnapshot,
		PlanPriceCentsSnapshot:   &planPriceSnapshot,
		PlanDurationDaysSnapshot: &planDurationSnapshot,
		Amount:                   plan.PriceCents,
		TotalAmount:              plan.PriceCents,
		// Subscription orders have no product line items, but orders.items
		// is a MySQL JSON column: it rejects the empty string GORM would
		// otherwise write for the zero value (Error 3140). Store the empty
		// JSON array, the same value ConfirmMerchantSubscriptionPayment
		// already normalizes to before saving.
		Items:          "[]",
		Status:         "pending",
		PaymentChannel: channel,
	}
	if err := s.orders.Create(order); err != nil {
		return nil, err
	}
	order.Merchant = merchant
	order.MerchantPlan = plan
	order.Package = &fallbackPackage
	return order, nil
}

func (s *MerchantService) UpdateInfo(merchantID uint, req dto.UpdateMerchantInfoRequest) (*model.Merchant, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.ContactPhone = normalizePhone(req.ContactPhone)
	req.ContactEmail = strings.TrimSpace(strings.ToLower(req.ContactEmail))

	if req.Name == "" {
		return nil, errors.New("\u5546\u5bb6\u540d\u79f0\u4e0d\u80fd\u4e3a\u7a7a")
	}
	if !isValidMainlandPhone(req.ContactPhone) {
		return nil, errors.New("\u8054\u7cfb\u4eba\u624b\u673a\u53f7\u5fc5\u987b\u4e3a 11 \u4f4d\u6570\u5b57")
	}

	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("\u5546\u5bb6\u4fe1\u606f\u4e0d\u5b58\u5728")
	}

	// Batch 1-1: PUT /merchant/info sits outside the subscription
	// middleware so a pending merchant can fix name/phone/email and
	// resubmit. The service layer therefore re-checks status (and, for
	// active merchants, the same subscription entitlement the
	// middleware used to enforce) so moving the route out does not
	// widen access. Only name/contact_phone/contact_email are writable
	// (DTO whitelist); staff are rejected by the staff route whitelist
	// before reaching here.
	switch merchant.Status {
	case "pending":
		// Allowed: profile fix-up before (re)review.
	case "active":
		if merchant.SubscriptionStatus == "paused" {
			return nil, errors.New("订阅已被平台暂停")
		}
		if !merchant.HasActiveSubscriptionAt(time.Now()) && !merchant.IsBasicFree() {
			return nil, errors.New("订阅当前不可用")
		}
	case "suspended":
		return nil, errors.New("商家已被禁用")
	default:
		return nil, errors.New("商家账号当前不可用")
	}

	if merchant.Name != req.Name {
		if existing, err := s.merchants.FindByName(req.Name); err == nil && existing.ID != merchantID {
			return nil, errors.New("\u5546\u5bb6\u540d\u79f0\u5df2\u5b58\u5728\uff0c\u8bf7\u66f4\u6362\u540e\u91cd\u8bd5")
		} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	merchant.Name = req.Name
	merchant.ContactPhone = req.ContactPhone
	merchant.ContactEmail = req.ContactEmail

	if err := s.merchants.Save(merchant); err != nil {
		return nil, err
	}

	return merchant, nil
}

func (s *MerchantService) PaymentConfig(merchantID uint) (*model.MerchantPaymentConfig, error) {
	var config model.MerchantPaymentConfig
	err := s.db.Preload("Merchant").Where("merchant_id = ?", merchantID).First(&config).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		merchant, merchantErr := s.merchants.FindByID(merchantID)
		if merchantErr != nil {
			return nil, errors.New("商家信息不存在")
		}
		return &model.MerchantPaymentConfig{
			MerchantID:   merchantID,
			Merchant:     *merchant,
			Channel:      "alipay",
			Mode:         "direct",
			Status:       "disabled",
			AuditStatus:  "pending",
			ContactPhone: merchant.ContactPhone,
		}, nil
	}
	if err != nil {
		return nil, err
	}
	return &config, nil
}

func (s *MerchantService) SavePaymentConfig(merchantID uint, req dto.SaveMerchantPaymentConfigRequest, audit AuditEvent) (*model.MerchantPaymentConfig, error) {
	channel := strings.TrimSpace(req.Channel)
	mode := strings.TrimSpace(req.Mode)
	accountName := strings.TrimSpace(req.AccountName)
	accountType := strings.TrimSpace(req.AccountType)
	accountNo := strings.TrimSpace(req.AccountNo)
	alipayQRCode := strings.TrimSpace(req.AlipayQRCode)
	wechatQRCode := strings.TrimSpace(req.WechatQRCode)
	appID := strings.TrimSpace(req.AppID)
	contactPhone := normalizePhone(req.ContactPhone)
	remark := strings.TrimSpace(req.Remark)
	if mode == "" {
		mode = "direct"
	}
	if channel != "alipay" && channel != "wechat" && channel != "bank" {
		return nil, errors.New("收款渠道无效")
	}
	if mode == "platform" || mode == "service_provider" {
		return nil, errors.New("该收款模式尚未开放，请调整为商家收款码模式后保存")
	}
	if mode != "direct" {
		return nil, errors.New("收款模式无效")
	}
	if accountName == "" || accountNo == "" {
		return nil, errors.New("请填写收款账户名称和账号")
	}
	if accountType != "personal" && accountType != "merchant" {
		return nil, errors.New("请选择收款码类型：个人收款码或商户收款码")
	}
	if contactPhone != "" && !isValidMainlandPhone(contactPhone) {
		return nil, errors.New("联系电话必须为 11 位数字")
	}
	if len([]rune(remark)) > 255 {
		return nil, errors.New("备注不能超过 255 字")
	}
	if len([]rune(alipayQRCode)) > 1000 || len([]rune(wechatQRCode)) > 1000 {
		return nil, errors.New("收款码链接不能超过 1000 字")
	}
	if mode == "direct" && alipayQRCode == "" && wechatQRCode == "" {
		return nil, errors.New("商家收款码模式至少需要填写一个收款码")
	}
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("商家信息不存在")
	}

	var config model.MerchantPaymentConfig
	err = s.db.Where("merchant_id = ?", merchantID).First(&config).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		config = model.MerchantPaymentConfig{MerchantID: merchantID}
	} else if err != nil {
		return nil, err
	}

	config.Channel = channel
	config.Mode = mode
	config.AccountName = accountName
	config.AccountType = accountType
	config.AccountNo = accountNo
	config.AlipayQRCode = alipayQRCode
	config.WechatQRCode = wechatQRCode
	config.AppID = appID
	config.ContactPhone = contactPhone
	config.Remark = remark
	config.Status = "disabled"
	config.AuditStatus = "pending"
	config.AuditRemark = "商家提交或修改收款信息，等待平台审核"

	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&config).Error; err != nil {
			return err
		}
		event := audit
		event.Input.TargetType = "merchant_payment_config"
		event.Input.TargetID = config.ID
		event.Input.TargetName = ""
		merchantRef := merchantID
		event.Input.MerchantID = &merchantRef
		return AppendAuditTx(tx, event)
	})
	if err != nil {
		return nil, err
	}
	config.Merchant = *merchant
	return &config, nil
}

func (s *MerchantService) ReviewPaymentConfig(merchantID uint, req dto.ReviewMerchantPaymentConfigRequest, audit ...AuditEvent) (*model.MerchantPaymentConfig, error) {
	var config model.MerchantPaymentConfig
	if err := s.db.Where("merchant_id = ?", merchantID).First(&config).Error; err != nil {
		return nil, errors.New("商家收款配置不存在")
	}
	status := strings.TrimSpace(req.Status)
	auditStatus := strings.TrimSpace(req.AuditStatus)
	remark := strings.TrimSpace(req.AuditRemark)
	if auditStatus != "pending" && auditStatus != "approved" && auditStatus != "rejected" {
		return nil, errors.New("审核状态无效")
	}
	if status == "" {
		if auditStatus == "approved" {
			status = "enabled"
		} else {
			status = "disabled"
		}
	}
	if status != "enabled" && status != "disabled" {
		return nil, errors.New("收款状态无效")
	}
	config.Status = status
	config.AuditStatus = auditStatus
	config.AuditRemark = remark
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&config).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "merchant_payment_config"
			event.Input.TargetID = config.ID
			event.Input.TargetName = config.AccountName
			event.Input.MerchantID = &merchantID
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &config, nil
}

func (s *MerchantService) ListStores(merchantID uint, page, pageSize int) ([]model.Store, int64, error) {
	return s.stores.ListByMerchant(merchantID, (page-1)*pageSize, pageSize)
}

func (s *MerchantService) CreateStore(merchantID uint, req dto.CreateStoreRequest) (*model.Store, error) {
	name := strings.TrimSpace(req.Name)
	address := strings.TrimSpace(req.Address)
	phone := normalizePhone(req.ContactPhone)
	businessHours := strings.TrimSpace(req.BusinessHours)
	pauseReason := strings.TrimSpace(req.PauseReason)
	orderMode := normalizeStoreOrderMode(req.OrderMode)
	isOpen := true
	if req.IsOpen != nil {
		isOpen = *req.IsOpen
	}
	autoAccept := orderMode == "submit_later"
	if req.AutoAccept != nil {
		autoAccept = *req.AutoAccept
	}

	if name == "" {
		return nil, errors.New("\u95e8\u5e97\u540d\u79f0\u4e0d\u80fd\u4e3a\u7a7a")
	}
	if !isValidMainlandPhone(phone) {
		return nil, errors.New("\u8054\u7cfb\u7535\u8bdd\u5fc5\u987b\u4e3a 11 \u4f4d\u6570\u5b57")
	}

	store := &model.Store{
		MerchantID:    merchantID,
		Name:          name,
		Address:       address,
		ContactPhone:  phone,
		Status:        "active",
		IsOpen:        isOpen,
		BusinessHours: businessHours,
		PauseReason:   pauseReason,
		OrderMode:     orderMode,
		AutoAccept:    autoAccept,
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var merchant model.Merchant
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&merchant, merchantID).Error; err != nil {
			return errors.New("商家信息不存在")
		}
		if merchant.Status != "active" {
			return errors.New("商家账号当前不可用，无法创建门店")
		}
		if merchant.IsBasicFree() {
			var activeStores int64
			if err := tx.Model(&model.Store{}).Where("merchant_id = ? AND status = ?", merchantID, "active").Count(&activeStores).Error; err != nil {
				return err
			}
			if activeStores >= 1 {
				return errors.New("基础免费版仅支持 1 家门店，多门店属于增长版")
			}
		}
		var duplicate model.Store
		if err := tx.Where("merchant_id = ? AND name = ?", merchantID, name).First(&duplicate).Error; err == nil {
			return errors.New("同一商家下门店名称不能重复")
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		return tx.Create(store).Error
	})
	if err != nil {
		return nil, err
	}
	return store, nil
}

func (s *MerchantService) UpdateStore(merchantID, storeID uint, req dto.UpdateStoreRequest) (*model.Store, error) {
	name := strings.TrimSpace(req.Name)
	address := strings.TrimSpace(req.Address)
	phone := normalizePhone(req.ContactPhone)
	status := strings.TrimSpace(req.Status)
	businessHours := strings.TrimSpace(req.BusinessHours)
	pauseReason := strings.TrimSpace(req.PauseReason)

	if name == "" {
		return nil, errors.New("\u95e8\u5e97\u540d\u79f0\u4e0d\u80fd\u4e3a\u7a7a")
	}
	if !isValidMainlandPhone(phone) {
		return nil, errors.New("\u8054\u7cfb\u7535\u8bdd\u5fc5\u987b\u4e3a 11 \u4f4d\u6570\u5b57")
	}
	if status != "" && status != "active" && status != "inactive" {
		return nil, errors.New("\u95e8\u5e97\u72b6\u6001\u65e0\u6548")
	}

	store, err := s.stores.FindByMerchantAndID(merchantID, storeID)
	if err != nil {
		return nil, errors.New("\u95e8\u5e97\u4e0d\u5b58\u5728")
	}

	if store.Name != name {
		if existing, err := s.stores.FindByMerchantAndName(merchantID, name); err == nil && existing.ID != storeID {
			return nil, errors.New("\u540c\u4e00\u5546\u5bb6\u4e0b\u95e8\u5e97\u540d\u79f0\u4e0d\u80fd\u91cd\u590d")
		} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	if status == "active" && store.Status != "active" {
		var merchant model.Merchant
		if err := s.db.First(&merchant, merchantID).Error; err == nil && merchant.IsBasicFree() {
			var activeStores int64
			if err := s.db.Model(&model.Store{}).Where("merchant_id = ? AND status = ? AND id <> ?", merchantID, "active", storeID).Count(&activeStores).Error; err != nil {
				return nil, err
			}
			if activeStores >= 1 {
				return nil, errors.New("基础免费版仅支持 1 家门店，多门店属于增长版")
			}
		}
	}

	store.Name = name
	store.Address = address
	store.ContactPhone = phone
	store.BusinessHours = businessHours
	store.PauseReason = pauseReason
	if strings.TrimSpace(req.OrderMode) != "" {
		store.OrderMode = normalizeStoreOrderMode(req.OrderMode)
	} else {
		store.OrderMode = normalizeStoreOrderMode(store.OrderMode)
	}
	if req.IsOpen != nil {
		store.IsOpen = *req.IsOpen
	}
	if req.AutoAccept != nil {
		store.AutoAccept = *req.AutoAccept
	}
	if status != "" {
		store.Status = status
	}

	if err := s.stores.Save(store); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *MerchantService) DisableStore(merchantID, storeID uint, audit ...AuditEvent) error {
	store, err := s.stores.FindByMerchantAndID(merchantID, storeID)
	if err != nil {
		return errors.New("\u95e8\u5e97\u4e0d\u5b58\u5728")
	}
	store.Status = "inactive"
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&store).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "store"
			event.Input.TargetID = store.ID
			event.Input.TargetName = store.Name
			event.Input.MerchantID = &merchantID
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
}

func normalizeStoreOrderMode(value string) string {
	value = strings.TrimSpace(value)
	if value == "pay_first" {
		return "pay_first"
	}
	return "submit_later"
}

func (s *MerchantService) ListStoreProducts(merchantID, storeID uint, page, pageSize int) ([]model.StoreProduct, int64, error) {
	return s.ListStoreProductsFiltered(merchantID, storeID, page, pageSize, "", "", "")
}

func (s *MerchantService) ListStoreProductsFiltered(merchantID, storeID uint, page, pageSize int, keyword, category, status string) ([]model.StoreProduct, int64, error) {
	if _, err := s.stores.FindByMerchantAndID(merchantID, storeID); err != nil {
		return nil, 0, errors.New("门店不存在")
	}
	return s.products.ListByStoreFiltered(storeID, (page-1)*pageSize, pageSize, keyword, category, status)
}

func (s *MerchantService) ListStoreProductCategories(merchantID, storeID uint) ([]string, error) {
	if _, err := s.stores.FindByMerchantAndID(merchantID, storeID); err != nil {
		return nil, errors.New("门店不存在")
	}
	return s.products.ListCategoriesByStore(storeID)
}

func (s *MerchantService) SaveStoreProduct(merchantID, productID uint, req dto.SaveStoreProductRequest) (*model.StoreProduct, error) {
	name := strings.TrimSpace(req.Name)
	description := strings.TrimSpace(req.Description)
	imageURL := strings.TrimSpace(req.ImageURL)
	category := strings.TrimSpace(req.Category)
	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "active"
	}
	if category == "" {
		category = "默认分类"
	}
	if name == "" {
		return nil, errors.New("\u5546\u54c1\u540d\u79f0\u4e0d\u80fd\u4e3a\u7a7a")
	}
	if req.Price < 0 {
		return nil, errors.New("\u5546\u54c1\u4ef7\u683c\u4e0d\u80fd\u4e3a\u8d1f\u6570")
	}
	if status != "active" && status != "inactive" {
		return nil, errors.New("\u5546\u54c1\u72b6\u6001\u65e0\u6548")
	}
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("商家信息不存在")
	}
	if merchant.Status != "active" {
		return nil, errors.New("商家账号当前不可用，无法新建或修改商品")
	}
	if _, err := s.stores.FindByMerchantAndID(merchantID, req.StoreID); err != nil {
		return nil, errors.New("\u95e8\u5e97\u4e0d\u5b58\u5728")
	}

	var product *model.StoreProduct
	if productID == 0 {
		product = &model.StoreProduct{MinimumOrderQuantity: 1, PriceTiers: []model.ProductPriceTier{}}
	} else {
		loaded, err := s.products.FindByID(productID)
		if err != nil || loaded.Store.MerchantID != merchantID {
			return nil, errors.New("\u5546\u54c1\u4e0d\u5b58\u5728")
		}
		product = loaded
	}

	salesUnit := product.SalesUnit
	if req.SalesUnit != nil {
		salesUnit = *req.SalesUnit
	}
	specification := product.Specification
	if req.Specification != nil {
		specification = *req.Specification
	}
	minimumOrderQuantity := product.MinimumOrderQuantity
	if req.MinimumOrderQuantity != nil {
		minimumOrderQuantity = *req.MinimumOrderQuantity
	}
	if minimumOrderQuantity == 0 {
		minimumOrderQuantity = 1
	}
	priceTiers := product.PriceTiers
	if req.PriceTiers != nil {
		priceTiers = make([]model.ProductPriceTier, 0, len(*req.PriceTiers))
		for _, tier := range *req.PriceTiers {
			priceTiers = append(priceTiers, model.ProductPriceTier{MinQuantity: tier.MinQuantity, Price: tier.Price})
		}
	}
	salesUnit, specification, minimumOrderQuantity, priceTiers, err = normalizeStoreProductPricing(salesUnit, specification, minimumOrderQuantity, priceTiers, req.Price)
	if err != nil {
		return nil, err
	}

	product.StoreID = req.StoreID
	product.Name = name
	product.Price = req.Price
	product.Description = description
	product.ImageURL = imageURL
	product.Category = category
	product.Status = status
	product.Sort = req.Sort
	product.SalesUnit = salesUnit
	product.Specification = specification
	product.MinimumOrderQuantity = minimumOrderQuantity
	product.PriceTiers = priceTiers
	if product.Sort == 0 {
		product.Sort = 100
	}
	if productID == 0 {
		if err := s.products.Create(product); err != nil {
			return nil, err
		}
	} else if err := s.products.Save(product); err != nil {
		return nil, err
	}
	return product, nil
}

func (s *MerchantService) DisableStoreProduct(merchantID, productID uint, audit ...AuditEvent) error {
	product, err := s.products.FindByID(productID)
	if err != nil || product.Store.MerchantID != merchantID {
		return errors.New("\u5546\u54c1\u4e0d\u5b58\u5728")
	}
	product.Status = "inactive"
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&product).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "store_product"
			event.Input.TargetID = product.ID
			event.Input.TargetName = product.Name
			event.Input.MerchantID = &merchantID
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
}

func (s *MerchantService) ListPromotions(merchantID uint, page, pageSize int) ([]model.Promotion, int64, error) {
	return s.promotions.ListByMerchant(merchantID, (page-1)*pageSize, pageSize)
}

func (s *MerchantService) SavePromotion(merchantID, promotionID uint, req dto.SavePromotionRequest) (*model.Promotion, error) {
	title := strings.TrimSpace(req.Title)
	description := strings.TrimSpace(req.Description)
	promotionType := strings.TrimSpace(req.Type)
	status := strings.TrimSpace(req.Status)
	if promotionType == "" {
		promotionType = "amount"
	}
	if status == "" {
		status = "draft"
	}
	if title == "" {
		return nil, errors.New("\u6d3b\u52a8\u6807\u9898\u4e0d\u80fd\u4e3a\u7a7a")
	}
	if status != "draft" && status != "published" && status != "inactive" {
		return nil, errors.New("\u6d3b\u52a8\u72b6\u6001\u65e0\u6548")
	}
	if promotionType != "amount" && promotionType != "discount" {
		return nil, errors.New("\u6d3b\u52a8\u7c7b\u578b\u65e0\u6548")
	}
	if req.Threshold < 0 || req.Discount < 0 {
		return nil, errors.New("\u95e8\u69db\u548c\u4f18\u60e0\u91d1\u989d\u4e0d\u80fd\u4e3a\u8d1f\u6570")
	}
	if promotionType == "discount" && (req.DiscountRate <= 0 || req.DiscountRate >= 100) {
		return nil, errors.New("\u6298\u6263\u6d3b\u52a8\u9700\u8981\u586b\u5199 1-99 \u4e4b\u95f4\u7684\u6298\u7387")
	}
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("商家信息不存在")
	}
	if merchant.Status != "active" {
		return nil, errors.New("商家账号当前不可用，无法新建或修改活动")
	}
	if merchant.IsBasicFree() {
		return nil, errMerchantGrowthPlanRequired
	}
	if req.StoreID != nil {
		if _, err := s.stores.FindByMerchantAndID(merchantID, *req.StoreID); err != nil {
			return nil, errors.New("\u95e8\u5e97\u4e0d\u5b58\u5728")
		}
	}
	validFrom, err := parsePromotionTime(req.ValidFrom)
	if err != nil {
		return nil, err
	}
	validTo, err := parsePromotionTime(req.ValidTo)
	if err != nil {
		return nil, err
	}
	if validFrom != nil && validTo != nil && validFrom.After(*validTo) {
		return nil, errors.New("\u5f00\u59cb\u65f6\u95f4\u4e0d\u80fd\u665a\u4e8e\u7ed3\u675f\u65f6\u95f4")
	}

	if promotionID == 0 {
		promotion := &model.Promotion{
			MerchantID:   merchantID,
			StoreID:      req.StoreID,
			Title:        title,
			Description:  description,
			Type:         promotionType,
			Threshold:    req.Threshold,
			Discount:     req.Discount,
			DiscountRate: req.DiscountRate,
			Status:       status,
			ValidFrom:    validFrom,
			ValidTo:      validTo,
		}
		if err := s.promotions.Create(promotion); err != nil {
			return nil, err
		}
		return promotion, nil
	}

	promotion, err := s.promotions.FindByMerchantAndID(merchantID, promotionID)
	if err != nil {
		return nil, errors.New("\u6d3b\u52a8\u4e0d\u5b58\u5728")
	}
	promotion.StoreID = req.StoreID
	promotion.Title = title
	promotion.Description = description
	promotion.Type = promotionType
	promotion.Threshold = req.Threshold
	promotion.Discount = req.Discount
	promotion.DiscountRate = req.DiscountRate
	promotion.Status = status
	promotion.ValidFrom = validFrom
	promotion.ValidTo = validTo
	if err := s.promotions.Save(promotion); err != nil {
		return nil, err
	}
	return promotion, nil
}

func (s *MerchantService) DisablePromotion(merchantID, promotionID uint) error {
	promotion, err := s.promotions.FindByMerchantAndID(merchantID, promotionID)
	if err != nil {
		return errors.New("\u6d3b\u52a8\u4e0d\u5b58\u5728")
	}
	promotion.Status = "inactive"
	return s.promotions.Save(promotion)
}

func (s *MerchantService) DeletePromotion(merchantID, promotionID uint, audit ...AuditEvent) error {
	promotion, err := s.promotions.FindByMerchantAndID(merchantID, promotionID)
	if err != nil {
		return errors.New("\u6d3b\u52a8\u4e0d\u5b58\u5728")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&promotion).Error; err != nil {
			return err
		}
		if len(audit) > 0 {
			event := audit[0]
			event.Input.TargetType = "promotion"
			event.Input.TargetID = promotion.ID
			event.Input.TargetName = promotion.Title
			event.Input.MerchantID = &merchantID
			return appendOptionalAuditTx(tx, []AuditEvent{event})
		}
		return nil
	})
}

func (s *MerchantService) GeneratePromotionDraft(merchantID uint, req dto.GeneratePromotionDraftRequest) (*model.Promotion, error) {
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("\u5546\u5bb6\u4fe1\u606f\u4e0d\u5b58\u5728")
	}

	stats, err := s.leads.CountByStatus(merchantID)
	if err != nil {
		return nil, err
	}

	totalLeads := stats["new"] + stats["contacted"] + stats["converted"] + stats["invalid"]
	conversionRate := 0.0
	if totalLeads > 0 {
		conversionRate = float64(stats["converted"]) / float64(totalLeads)
	}

	title := "\u65b0\u5ba2\u626b\u7801\u5230\u5e97\u7acb\u51cf\u6d3b\u52a8"
	description := "\u9488\u5bf9\u9996\u6b21\u626b\u7801\u7559\u8d44\u7684\u987e\u5ba2\uff0c\u5f15\u5bfc\u5230\u5e97\u54a8\u8be2\u5e76\u4eab\u53d7\u4e13\u5c5e\u4f18\u60e0\u3002"
	threshold := int64(10000)
	discount := int64(2000)

	if stats["new"] > 0 {
		title = "\u65b0\u7ebf\u7d22 24 \u5c0f\u65f6\u5230\u5e97\u798f\u5229"
		description = "\u76ee\u524d\u5b58\u5728\u672a\u8ddf\u8fdb\u65b0\u7ebf\u7d22\uff0c\u5efa\u8bae\u7528\u77ed\u65f6\u6548\u4f18\u60e0\u63d0\u5347\u56de\u8bbf\u548c\u5230\u5e97\u7387\u3002"
		threshold = 5000
		discount = 1000
	}
	if stats["contacted"] > stats["converted"] {
		title = "\u5df2\u54a8\u8be2\u5ba2\u6237\u9650\u65f6\u8f6c\u5316\u5238"
		description = "\u5df2\u8054\u7cfb\u7ebf\u7d22\u591a\u4e8e\u6210\u4ea4\u7ebf\u7d22\uff0c\u5efa\u8bae\u4ee5\u9650\u65f6\u798f\u5229\u63a8\u52a8\u4e8c\u6b21\u5230\u5e97\u548c\u51b3\u7b56\u3002"
		threshold = 20000
		discount = 3000
	}
	if conversionRate >= 0.3 {
		title = "\u9ad8\u8f6c\u5316\u590d\u8d2d\u52a0\u7801\u6d3b\u52a8"
		description = "\u5f53\u524d\u8f6c\u5316\u8868\u73b0\u8f83\u597d\uff0c\u53ef\u4ee5\u5c06\u73b0\u6709\u8bdd\u672f\u548c\u4f18\u60e0\u590d\u7528\u5230\u66f4\u591a\u987e\u5ba2\u573a\u666f\u3002"
		threshold = 30000
		discount = 5000
	}
	switch strings.TrimSpace(req.CustomerTag) {
	case "新顾客", "新客", "new":
		title = "新客复购券"
		description = "面向首次下单或刚完成首单的顾客，鼓励 3-7 天内再次消费，尽快形成复购习惯。"
		threshold = 5000
		discount = 800
	case "复购顾客", "repeat":
		title = "复购加码券"
		description = "面向已有复购行为的顾客，适合搭配热销商品或套餐，提高客单价和购买频次。"
		threshold = 10000
		discount = 1500
	case "沉睡顾客", "流失风险", "sleeping", "risk":
		title = "沉睡召回券"
		description = "面向长期未下单或最近订单关闭的顾客，使用低门槛优惠降低回流阻力。"
		threshold = 3000
		discount = 1000
	case "高价值顾客", "high_value":
		title = "高价值专属券"
		description = "面向累计消费高或多次复购的核心顾客，建议作为专属权益进行维护。"
		threshold = 20000
		discount = 3000
	}

	validFrom := time.Now()
	validTo := validFrom.AddDate(0, 0, 14)
	promotion := &model.Promotion{
		MerchantID:  merchant.ID,
		Title:       title,
		Description: description,
		Type:        "amount",
		Threshold:   threshold,
		Discount:    discount,
		Status:      "draft",
		ValidFrom:   &validFrom,
		ValidTo:     &validTo,
	}
	if err := s.promotions.Create(promotion); err != nil {
		return nil, err
	}
	return promotion, nil
}

func (s *MerchantService) CustomerStoreURL(storeID uint) string {
	base := strings.TrimRight(s.cfg.FrontendURL, "/")
	return fmt.Sprintf("%s/customer/store/%d", base, storeID)
}

func (s *MerchantService) GetPublicStore(storeID uint) (*model.Store, error) {
	store, err := s.stores.FindByIDWithMerchant(storeID)
	if err != nil {
		return nil, errors.New("\u95e8\u5e97\u4e0d\u5b58\u5728")
	}
	return store, nil
}

func (s *MerchantService) ListPublicPromotions(storeID uint) ([]model.Promotion, error) {
	store, err := s.stores.FindByIDWithMerchant(storeID)
	if err != nil {
		return nil, errors.New("门店不存在")
	}
	if store.Merchant.IsBasicFree() {
		return []model.Promotion{}, nil
	}
	return s.promotions.ListActiveForStore(store.MerchantID, store.ID)
}

// ListPublicGroupBuyLinks lists the group-buy entries shown on the public
// store page. Group-buy is a growth feature: once the merchant's
// subscription expires (or is paused/free/inactive) the entries stop
// being shown, matching ResolveAndTrack refusing the redirect.
func (s *MerchantService) ListPublicGroupBuyLinks(storeID uint) ([]dto.PublicGroupBuyLink, error) {
	links := make([]dto.PublicGroupBuyLink, 0)
	now := time.Now()
	err := s.db.Model(&model.MerchantGroupBuyLink{}).
		Select("merchant_group_buy_links.channel, merchant_group_buy_links.code").
		Joins("JOIN stores ON stores.id = merchant_group_buy_links.store_id AND stores.merchant_id = merchant_group_buy_links.merchant_id").
		Joins("JOIN merchants ON merchants.id = stores.merchant_id").
		Where("merchant_group_buy_links.store_id = ? AND merchant_group_buy_links.enabled = ? AND merchant_group_buy_links.review_status = ? AND merchant_group_buy_links.admin_suspended = ?", storeID, true, "approved", false).
		Where("stores.status = ? AND merchants.status = ? AND "+merchantGrowthSubscriptionCondition, "active", "active", now, now).
		Order("merchant_group_buy_links.channel ASC").
		Find(&links).Error
	return links, err
}

func (s *MerchantService) CreateCustomerLead(storeID uint, req dto.CreateCustomerLeadRequest) (*model.CustomerLead, error) {
	name := strings.TrimSpace(req.CustomerName)
	phone := normalizePhone(req.CustomerPhone)
	message := strings.TrimSpace(req.Message)

	if !isValidMainlandPhone(phone) {
		return nil, errors.New("\u8bf7\u8f93\u5165 11 \u4f4d\u624b\u673a\u53f7")
	}
	if len(message) > 500 {
		return nil, errors.New("\u7559\u8a00\u5185\u5bb9\u4e0d\u80fd\u8d85\u8fc7 500 \u5b57")
	}

	store, err := s.stores.FindByIDWithMerchant(storeID)
	if err != nil {
		return nil, errors.New("\u95e8\u5e97\u4e0d\u5b58\u5728")
	}
	if store.Status != "active" || store.Merchant.Status != "active" {
		return nil, errors.New("\u5f53\u524d\u95e8\u5e97\u6682\u4e0d\u53ef\u63d0\u4ea4\u7ebf\u7d22")
	}
	// 线索属于增长版顾客经营；基础免费、过期、暂停商家均不再收新线索。
	if err := requireMerchantGrowthPlan(store.Merchant, time.Now()); err != nil {
		return nil, errors.New("\u5f53\u524d\u95e8\u5e97\u6682\u4e0d\u53ef\u63d0\u4ea4\u7ebf\u7d22")
	}

	lead := &model.CustomerLead{
		MerchantID:    store.MerchantID,
		StoreID:       store.ID,
		CustomerName:  name,
		CustomerPhone: phone,
		Message:       message,
		Source:        "store_qr",
		Status:        "new",
	}
	if err := s.leads.Create(lead); err != nil {
		return nil, err
	}
	return lead, nil
}

func invalidAIRequest(msg string) error {
	return newAICallError(AIOutcomeNotSent, "invalid_request", 400, errors.New(msg))
}
func checkAIRuneLimit(field, v string, limit int) error {
	if len([]rune(v)) > limit {
		return invalidAIRequest(field + " too long")
	}
	return nil
}

var aiScenarioLabels = map[string]string{
	"referral_poster": "裂变海报", "new_customer": "新客领券", "dormant_recall": "沉睡顾客召回",
	"short_video_script": "短视频脚本", "product_optimize": "商品优化",
}

func normalizeAIScenario(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "referral_poster", nil
	}
	aliases := map[string]string{"裂变海报": "referral_poster", "商品优化": "product_optimize"}
	if canonical, ok := aliases[v]; ok {
		return canonical, nil
	}
	if _, ok := aiScenarioLabels[v]; ok {
		return v, nil
	}
	return "", invalidAIRequest("invalid scenario")
}

var aiCustomerTagLabels = map[string]string{
	"new_customer": "新顾客", "repeat_customer": "复购顾客", "dormant_customer": "沉睡顾客",
	"high_value_customer": "高价值顾客", "nearby_customer": "周边顾客",
}

func normalizeAICustomerTag(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "新客与复购顾客", nil
	}
	if label, ok := aiCustomerTagLabels[v]; ok {
		return label, nil
	}
	for _, label := range aiCustomerTagLabels {
		if v == label {
			return label, nil
		}
	}
	if v == "新客与复购顾客" {
		return v, nil
	}
	return "", invalidAIRequest("invalid customer_tag")
}

func (s *MerchantService) GenerateAIMarketingCopy(ctx context.Context, merchantID uint, req dto.GenerateAIMarketingCopyRequest) (*AIResult, error) {
	scenario, err := normalizeAIScenario(req.Scenario)
	if err != nil {
		return nil, err
	}
	customerTagLabel, err := normalizeAICustomerTag(req.CustomerTag)
	if err != nil {
		return nil, err
	}
	if err := checkAIRuneLimit("goal", req.Goal, 500); err != nil {
		return nil, err
	}
	if err := checkAIRuneLimit("product_name", req.ProductName, 120); err != nil {
		return nil, err
	}
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("商家不存在")
	}
	decision, err := s.checkAIAccess(merchantID, scenario)
	if err != nil {
		return nil, err
	}
	_, err = s.ensureAIQuota(merchantID)
	if err != nil {
		return nil, err
	}
	stats := s.marketingStatsSummary(merchantID)
	goal := strings.TrimSpace(req.Goal)
	if goal == "" {
		goal = "提升新客到店、复购和转介绍"
	}
	customerTag := customerTagLabel
	scenarioLabel := aiScenarioLabels[scenario]
	if isProductAIScenario(scenario) {
		systemPrompt := "你是本地生活商家的 AI 商品运营顾问，擅长餐饮、零售、服务业商品菜单优化。请输出中文，内容必须克制、真实、适合小商家马上编辑落地。优先返回 JSON，格式为：{\"product_title\":\"商品标题建议\",\"product_description\":\"商品描述草稿\",\"main_reason\":\"主推理由\",\"sort_suggestion\":\"排序与上架建议\",\"bundle_suggestion\":\"套餐或组合建议\",\"steps\":[\"步骤1\",\"步骤2\",\"步骤3\"],\"risk_notes\":\"风险提醒\"}。不要输出朋友圈文案，不要把商品优化写成营销海报。"
		userPrompt := fmt.Sprintf(`商家名称：%s
使用场景：%s
顾客类型：%s
优先优化商品：%s
商品问题与优化目标：%s
经营数据摘要：%v

请生成一份可执行的商品优化建议，格式包含：
1. 商品标题建议
2. 商品描述草稿
3. 主推理由
4. 排序/上架建议
5. 套餐或组合建议
6. 执行步骤
7. 风险提醒
		要求：适合直接填入商品表单，避免夸大承诺，优先完善商品图片、描述、上下架状态和排序；不要把库存数量作为餐品可售条件。`, merchant.Name, scenarioLabel, customerTag, strings.TrimSpace(req.ProductName), goal, stats)

		callCtx, cancel := s.aiCallContextFrom(ctx)
		defer cancel()
		result, err := s.callAIAndRecord(callCtx, merchantID, scenario, AIRequest{Model: decision.DowngradeModel, SystemPrompt: systemPrompt, UserPrompt: userPrompt})
		if err != nil {
			return nil, err
		}
		result.Structured = buildAIMarketingStructuredSections(result.Content, scenario)
		return result, nil
	}

	systemPrompt := "你是本地生活商家 AI 经营顾问，擅长餐饮、零售、服务业的低成本获客、复购和裂变活动。请输出中文，内容必须克制、真实、可直接落地。优先返回 JSON，格式为：{\"title\":\"活动标题\",\"social_copy\":\"朋友圈或社群文案\",\"coupon_suggestion\":\"优惠建议\",\"steps\":[\"步骤1\",\"步骤2\",\"步骤3\"],\"risk_notes\":\"风险与成本提醒\"}。如果不能返回 JSON，也必须按活动标题、传播文案、优惠建议、执行步骤、风险提醒分段输出。"
	userPrompt := fmt.Sprintf(`商家名称：%s
使用场景：%s
目标人群：%s
目标：%s
主推商品：%s
经营数据摘要：%v

请生成一份可执行的AI营销方案，格式包含：
1. 活动标题
2. 海报主文案
3. 优惠/奖励机制
4. 顾客分享话术
5. 商家执行步骤
6. 风险提醒和成本控制
要求：短句、适合手机海报、不要夸大承诺。`, merchant.Name, scenarioLabel, customerTag, goal, strings.TrimSpace(req.ProductName), stats)

	callCtx, cancel := s.aiCallContextFrom(ctx)
	defer cancel()
	result, err := s.callAIAndRecord(callCtx, merchantID, scenario, AIRequest{Model: decision.DowngradeModel, SystemPrompt: systemPrompt, UserPrompt: userPrompt})
	if err != nil {
		return nil, err
	}
	result.Structured = buildAIMarketingStructuredSections(result.Content, scenario)
	return result, nil
}

func (s *MerchantService) GenerateAIReferralCopies(ctx context.Context, merchantID uint, req dto.GenerateAIReferralCopyRequest) (map[string]interface{}, error) {
	if err := checkAIRuneLimit("product_name", req.ProductName, 120); err != nil {
		return nil, err
	}
	if err := checkAIRuneLimit("tone", req.Tone, 60); err != nil {
		return nil, err
	}
	if err := checkAIRuneLimit("goal", req.Goal, 500); err != nil {
		return nil, err
	}
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("商家不存在")
	}
	decision, err := s.checkAIAccess(merchantID, "referral_multi_copy")
	if err != nil {
		return nil, err
	}
	_, err = s.ensureAIQuota(merchantID)
	if err != nil {
		return nil, err
	}

	shareService := NewShareService(s.db)
	config, err := shareService.GetActivityConfig(merchantID)
	if err != nil {
		return nil, err
	}
	stats, campaigns, _, err := shareService.StatsByMerchant(merchantID, ShareStatsParams{})
	if err != nil {
		return nil, err
	}
	businessStats := s.marketingStatsSummary(merchantID)
	productName := strings.TrimSpace(req.ProductName)
	if productName == "" {
		productName = s.bestProductName(merchantID)
	}
	if productName == "" {
		productName = "门店招牌商品/服务"
	}
	tone := strings.TrimSpace(req.Tone)
	if tone == "" {
		tone = "亲切、可信、适合本地生活商家"
	}
	goal := strings.TrimSpace(req.Goal)
	if goal == "" {
		goal = "提升分享扫码、好友首单和老客复购"
	}

	shareSummary := map[string]interface{}{
		"campaigns":          stats.TotalCampaigns,
		"scan_count":         stats.ScanCount,
		"coupon_count":       stats.RewardCouponCount,
		"used_coupon_count":  stats.UsedCouponCount,
		"conversion_count":   stats.ConversionCount,
		"conversion_amount":  stats.ConversionAmount,
		"friend_coupon":      config.FriendCouponAmount,
		"friend_threshold":   config.FriendCouponThreshold,
		"referrer_coupon":    config.ReferrerCouponAmount,
		"referrer_threshold": config.ReferrerCouponThreshold,
		"valid_days":         config.ValidDays,
	}
	if len(campaigns) > 0 {
		shareSummary["best_campaign_scan_count"] = campaigns[0].ScanCount
		shareSummary["best_campaign_conversion_count"] = campaigns[0].ConversionCount
	}

	systemPrompt := "你是本地生活商家 AI 增长顾问，擅长把订单、优惠券和裂变数据转化成可直接发布的营销内容。请输出中文，内容要真实克制、可落地，不要夸大承诺。"
	userPrompt := fmt.Sprintf(`商家名称：%s
主推商品/服务：%s
语气要求：%s
营销目标：%s
经营数据：%v
裂变数据和券配置：%v

请生成三套可直接使用的内容，必须按以下标题输出：
【朋友圈文案】
【社群话术】
【短视频口播脚本】

每套内容要求：
- 朋友圈文案 80-150 字，突出好友券和复购奖励。
- 社群话术 60-120 字，适合微信群/客户群。
- 短视频口播脚本 15-30 秒，包含镜头建议和口播词。
- 明确提醒商家观察扫码、领券、下单和核销数据。`, merchant.Name, productName, tone, goal, businessStats, shareSummary)

	callCtx, cancel := s.aiCallContextFrom(ctx)
	defer cancel()
	result, err := s.callAIAndRecord(callCtx, merchantID, "referral_multi_copy", AIRequest{Model: decision.DowngradeModel, SystemPrompt: systemPrompt, UserPrompt: userPrompt})
	if err != nil {
		return nil, err
	}

	variants := buildReferralCopyVariants(merchant.Name, productName, config, stats, result.Content)
	return map[string]interface{}{
		"variants": variants,
		"raw":      result,
		"quota":    mustQuota(s.AIQuota(merchantID)),
	}, nil
}

func (s *MerchantService) GenerateAIShareReview(ctx context.Context, merchantID uint, req dto.GenerateAIShareReviewRequest) (map[string]interface{}, error) {
	params, err := parseAIShareReviewRange(req.StartDate, req.EndDate)
	if err != nil {
		return nil, err
	}
	merchant, err := s.merchants.FindByID(merchantID)
	if err != nil {
		return nil, errors.New("商家不存在")
	}
	decision, err := s.checkAIAccess(merchantID, "share_campaign_review")
	if err != nil {
		return nil, err
	}
	_, err = s.ensureAIQuota(merchantID)
	if err != nil {
		return nil, err
	}

	shareService := NewShareService(s.db)
	config, err := shareService.GetActivityConfig(merchantID)
	if err != nil {
		return nil, err
	}
	stats, campaigns, coupons, err := shareService.StatsByMerchant(merchantID, params)
	if err != nil {
		return nil, err
	}

	review := buildShareReviewDecision(config, stats, campaigns, coupons)
	systemPrompt := "你是本地生活商家的 AI 活动复盘顾问。请基于裂变海报、扫码、领券、核销、下单和转化金额数据，判断活动是否应该加大优惠、继续观察、优化文案或停用。输出中文，简短、可执行。"
	userPrompt := fmt.Sprintf(`商家名称：%s
裂变配置：好友券%s，门槛%s，分享人奖励%s，有效期%d天
复盘数据：海报%d张，扫码%d次，发券%d张，已核销%d张，过期%d张，作废%d张，转化订单%d单，转化金额%s
系统初步判断：%v

请给出：
1. 总体结论
2. 哪类文案或海报值得继续推
3. 哪张券核销率高或低
4. 是否建议加大优惠、降低门槛、继续观察或停用活动
5. 下一步 3 个动作`, merchant.Name, formatFen(config.FriendCouponAmount), formatFen(config.FriendCouponThreshold), formatFen(config.ReferrerCouponAmount), config.ValidDays, stats.TotalCampaigns, stats.ScanCount, stats.RewardCouponCount, stats.UsedCouponCount, stats.ExpiredCouponCount, stats.VoidedCouponCount, stats.ConversionCount, formatFen(stats.ConversionAmount), review)

	callCtx, cancel := s.aiCallContextFrom(ctx)
	defer cancel()
	result, err := s.callAIAndRecord(callCtx, merchantID, "share_campaign_review", AIRequest{Model: decision.DowngradeModel, SystemPrompt: systemPrompt, UserPrompt: userPrompt})
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"review": review,
		"raw":    result,
		"quota":  mustQuota(s.AIQuota(merchantID)),
	}, nil
}

// aiWeeklyUsageEstimateTokensPerCall 是周用量百分比的内部估算口径：
// 现有套餐额度原本按“每日次数”配置（aiDailyLimit），换算周预算时按
// 每日次数 × 7 天 × 每次估算 token 计算；无 token 记录的历史/模板调用
// 也按每次估算 token 计入，避免用量为 0 绕过限额。这只是内部估算，
// 不是供应商真实 token 账单，商家端只展示百分比。
const aiWeeklyUsageEstimateTokensPerCall = 4000

// aiWeekWindow returns the current Beijing calendar week (Monday 00:00
// to next Monday 00:00); weekly AI usage resets at the window end.
func aiWeekWindow(now time.Time) (time.Time, time.Time) {
	nowBeijing := now.In(beijingTimeZone)
	today := time.Date(nowBeijing.Year(), nowBeijing.Month(), nowBeijing.Day(), 0, 0, 0, 0, beijingTimeZone)
	// Weekday: Sunday=0 .. Saturday=6; offset back to Monday.
	offset := (int(today.Weekday()) + 6) % 7
	start := today.AddDate(0, 0, -offset)
	return start, start.AddDate(0, 0, 7)
}

func (s *MerchantService) AIQuota(merchantID uint) (map[string]interface{}, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return nil, err
	}
	var merchant model.Merchant
	if err := s.db.Preload("MerchantPlan").First(&merchant, merchantID).Error; err != nil {
		return nil, errors.New("商家不存在")
	}
	policy := s.aiPolicy()
	// 周预算由现有套餐每日次数额度合理换算（内部估算口径，见上）。
	weeklyBudgetTokens := int64(s.aiDailyLimit(&merchant, policy)) * 7 * aiWeeklyUsageEstimateTokensPerCall
	start, end := aiWeekWindow(time.Now())
	var usedTokens int64
	if err := s.db.Model(&model.MerchantAIUsageLog{}).
		Where("merchant_id = ? AND success = ? AND used_at >= ? AND used_at < ?", merchantID, true, start, end).
		Select("COALESCE(SUM(CASE WHEN total_tokens > 0 THEN total_tokens ELSE ? END),0)", aiWeeklyUsageEstimateTokensPerCall).
		Scan(&usedTokens).Error; err != nil {
		return nil, err
	}
	usedPercent := 0
	if weeklyBudgetTokens > 0 {
		usedPercent = int(usedTokens * 100 / weeklyBudgetTokens)
		if usedTokens > 0 && usedPercent == 0 {
			usedPercent = 1
		}
		if usedPercent > 100 {
			usedPercent = 100
		}
	}
	remainingPercent := 100 - usedPercent
	if remainingPercent < 0 {
		remainingPercent = 0
	}
	return map[string]interface{}{
		"period":            "week",
		"used_percent":      usedPercent,
		"remaining_percent": remainingPercent,
		"near_limit":        usedPercent >= 80,
		"reset_at":          end,
		"plan":              merchant.SubscriptionPlan,
		"plan_id":           merchant.SubscriptionPlanID,
		"ai_enabled":        s.cfg.AIEnabled,
		"policy_enabled":    policy.Enabled,
		"estimate_note":     "按套餐周用量估算，每周一自动刷新",
	}, nil
}

// checkAIAccess 是商家 AI 调用的后端强制门禁：基础版门控 → 紧急关闭 →
// 商家预算/超额策略 → 平台当日成本硬闸。六个 AI 生成入口都在周用量配额
// 之前先调它；门禁拒绝时不产生用量记录，不消耗本周用量。
func (s *MerchantService) checkAIAccess(merchantID uint, scenario string) (AIAccessDecision, error) {
	if err := requireNotBasicFreeMerchant(s.db, merchantID); err != nil {
		return AIAccessDecision{}, err
	}
	decision, err := NewAICostGuard(s.db).CheckMerchantAIAccess(merchantID, scenario)
	if err != nil {
		return decision, err
	}
	limit := s.aiPolicy().DailyCostLimitCents
	if limit <= 0 {
		return decision, nil
	}
	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var used int64
	if err := s.db.Model(&model.MerchantAIUsageLog{}).
		Where("used_at >= ? AND used_at < ?", dayStart, dayStart.AddDate(0, 0, 1)).
		Select("COALESCE(SUM(estimated_cost_cents),0)").Scan(&used).Error; err != nil {
		return AIAccessDecision{}, err
	}
	if used >= limit {
		return AIAccessDecision{
			Allowed:      false,
			Action:       "denied_platform_daily_cost_limit",
			Reason:       ErrAIPlatformDailyCostLimitExceeded.Error(),
			BudgetStatus: decision.BudgetStatus,
		}, ErrAIPlatformDailyCostLimitExceeded
	}
	return decision, nil
}

func (s *MerchantService) ensureAIQuota(merchantID uint) (map[string]interface{}, error) {
	quota, err := s.AIQuota(merchantID)
	if err != nil {
		return nil, err
	}
	if intValue(quota["remaining_percent"]) <= 0 {
		return quota, errors.New("本周 AI 用量已用完，下周自动刷新，或升级订阅套餐")
	}
	return quota, nil
}

func (s *MerchantService) aiPolicy() AIConfigPolicy {
	policy := AIConfigPolicy{
		Provider:                firstNonEmpty(strings.TrimSpace(s.cfg.AIProvider), "deepseek"),
		BaseURL:                 strings.TrimRight(strings.TrimSpace(s.cfg.AIBaseURL), "/"),
		Model:                   firstNonEmpty(strings.TrimSpace(s.cfg.AIModel), "deepseek-chat"),
		Enabled:                 s.cfg.AIEnabled,
		DailyQuotaPerMerchant:   30,
		DailyCostLimitCents:     5000,
		FailureRateAlertPercent: 20,
		TimeoutSeconds:          s.cfg.AITimeoutSeconds,
	}
	values := map[string]string{}
	configs, err := s.systems.List()
	if err == nil {
		for _, item := range configs {
			values[item.ConfigKey] = item.ConfigValue
		}
	}
	if value := strings.TrimSpace(values["ai_policy_provider"]); value != "" {
		policy.Provider = value
	}
	if value := strings.TrimRight(strings.TrimSpace(values["ai_policy_base_url"]), "/"); value != "" {
		policy.BaseURL = value
	}
	if value := strings.TrimSpace(values["ai_policy_model"]); value != "" {
		policy.Model = value
	}
	if value := strings.TrimSpace(values["ai_policy_enabled"]); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			policy.Enabled = parsed
		}
	}
	if value := strings.TrimSpace(values["ai_policy_daily_quota_per_merchant"]); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			policy.DailyQuotaPerMerchant = parsed
		}
	}
	if value := strings.TrimSpace(values["ai_policy_daily_cost_limit_cents"]); value != "" {
		if parsed, err := strconv.ParseInt(value, 10, 64); err == nil && parsed >= 0 {
			policy.DailyCostLimitCents = parsed
		}
	}
	if value := strings.TrimSpace(values["ai_policy_failure_rate_alert_percent"]); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			policy.FailureRateAlertPercent = parsed
		}
	}
	if value := strings.TrimSpace(values["ai_policy_timeout_seconds"]); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			policy.TimeoutSeconds = parsed
		}
	}
	return policy
}

func (s *MerchantService) aiDailyLimit(merchant *model.Merchant, policy AIConfigPolicy) int {
	baseLimit := policy.DailyQuotaPerMerchant
	if baseLimit <= 0 {
		baseLimit = 30
	}
	if merchant == nil {
		return minInt(5, baseLimit)
	}
	if !merchant.HasActiveSubscriptionAt(time.Now()) {
		return minInt(5, baseLimit)
	}
	if merchant.MerchantPlan != nil {
		if merchant.MerchantPlan.DurationDays >= 365 {
			return maxInt(baseLimit*3, baseLimit)
		}
		if merchant.MerchantPlan.DurationDays >= 30 {
			return baseLimit
		}
	}
	plan := strings.ToLower(merchant.SubscriptionPlan)
	if strings.Contains(plan, "year") || strings.Contains(merchant.SubscriptionPlan, "年") {
		return maxInt(baseLimit*3, baseLimit)
	}
	if strings.Contains(plan, "month") || strings.Contains(merchant.SubscriptionPlan, "月") {
		return baseLimit
	}
	if strings.Contains(plan, "year") || strings.Contains(plan, "年") {
		return maxInt(baseLimit*3, baseLimit)
	}
	if strings.Contains(plan, "month") || strings.Contains(plan, "月") {
		return baseLimit
	}
	return maxInt(baseLimit/2, 10)
}

// defaultStoreID 解析商家 AI 调用的默认归属门店：最早创建且在用的那家
// （status = "active"，按 id 升序取首条；ListByMerchant 是 id 倒序，不能
// 直接复用取首条）。单店商家时归属精确；多店取最早店是一个约定，不是
// 调用时真实所在的门店。商家无在用门店时返回 nil，调用仍记 StoreID NULL，
// 统计时归入“未指定门店”。查询失败也不阻断用量记录（返回 nil）。
// 显式门店透传（调用方传 store_id）是后续增强，本次不做。
func (s *MerchantService) defaultStoreID(merchantID uint) *uint {
	if s == nil || s.db == nil || merchantID == 0 {
		return nil
	}
	var store model.Store
	if err := s.db.Select("id").Where("merchant_id = ? AND status = ?", merchantID, "active").Order("id ASC").First(&store).Error; err != nil {
		return nil
	}
	id := store.ID
	return &id
}

func (s *MerchantService) recordAIUsage(merchantID uint, scenario string, result *AIResult, callErr error, duration time.Duration) error {
	return s.updateReservedAIUsage(0, merchantID, scenario, result, callErr, duration)
}

func (s *MerchantService) updateReservedAIUsage(reservedID, merchantID uint, scenario string, result *AIResult, callErr error, duration time.Duration) error {
	provider := normalizeAIProviderName(s.cfg)
	modelName := strings.TrimSpace(s.cfg.AIModel)
	fallback := false
	success := callErr == nil && result != nil && strings.TrimSpace(result.Content) != ""
	errorText := ""
	if result != nil {
		provider = strings.TrimSpace(result.Provider)
		modelName = strings.TrimSpace(result.Model)
		fallback = result.Fallback
	}
	if callErr != nil {
		errorText = trimRunes(callErr.Error(), 500)
	}
	// 估算成本优先按价格表（调用时间当时生效价）计算；价格表无该模型生效价
	// 时回落到 provider 结果自带的内置费率估算。失败调用不记成本。
	estimatedCost := aiResultCost(result)
	if result != nil {
		if cost, _, priced, err := NewAICostGuard(s.db).EstimateAICostCents(provider, modelName, result.PromptTokens, result.CompletionTokens, result.CachedTokens, time.Now()); err != nil {
			log.Printf("ERROR ai price lookup failed provider=%s model=%s err=%v", provider, modelName, err)
		} else if priced {
			estimatedCost = cost
		}
	}
	if estimatedCost < 0 {
		estimatedCost = 0
	}
	// Success=false 是零值。模型已去掉 default:true 标签；这里仍用 map
	// 显式写入全部字段，避免未来标签/默认值变化把失败调用记成成功。
	now := time.Now()
	values := map[string]interface{}{
		"MerchantID":         merchantID,
		"StoreID":            s.defaultStoreID(merchantID),
		"Scenario":           strings.TrimSpace(scenario),
		"Model":              modelName,
		"Provider":           provider,
		"Fallback":           fallback,
		"Success":            success,
		"Error":              errorText,
		"DurationMS":         int(duration.Milliseconds()),
		"PromptTokens":       aiResultInt(result, "prompt"),
		"CompletionTokens":   aiResultInt(result, "completion"),
		"CachedTokens":       aiResultInt(result, "cached"),
		"TotalTokens":        aiResultInt(result, "total"),
		"EstimatedCostCents": estimatedCost,
		"UsedAt":             now,
		"CreatedAt":          now,
		"UpdatedAt":          now,
	}
	if reservedID > 0 {
		delete(values, "UsedAt")
		delete(values, "CreatedAt")
		if estimatedCost == 0 {
			// Unknown actual cost must not zero out the reserved
			// occupation; the tombstone keeps holding budget.
			delete(values, "EstimatedCostCents")
		}
		res := s.db.Model(&model.MerchantAIUsageLog{}).Where("id = ?", reservedID).Updates(values)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errors.New("ai usage record target not found")
		}
		return nil
	}
	return s.db.Model(&model.MerchantAIUsageLog{}).Create(values).Error
}

func intValue(value interface{}) int {
	switch v := value.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return 0
	}
}

func aiResultInt(result *AIResult, field string) int {
	if result == nil {
		return 0
	}
	clamp := func(v int) int {
		if v < 0 {
			return 0
		}
		if v > 200000 {
			return 200000
		}
		return v
	}
	_ = clamp
	switch field {
	case "prompt":
		return clamp(result.PromptTokens)
	case "completion":
		return clamp(result.CompletionTokens)
	case "cached":
		return clamp(result.CachedTokens)
	case "total":
		return clamp(result.TotalTokens)
	default:
		return 0
	}
}

func aiResultCost(result *AIResult) int64 {
	if result == nil {
		return 0
	}
	return result.EstimatedCostCents
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (s *MerchantService) bestProductName(merchantID uint) string {
	var product model.StoreProduct
	if err := s.db.Joins("JOIN stores ON stores.id = store_products.store_id").
		Where("stores.merchant_id = ? AND store_products.status = ?", merchantID, "active").
		Order("store_products.sort ASC, store_products.id DESC").
		First(&product).Error; err == nil {
		return strings.TrimSpace(product.Name)
	}
	return ""
}

func buildAIMarketingStructuredSections(content, scenario string) []AIOutputSection {
	if sections := parseStructuredAIJSON(content, scenario); len(sections) > 0 {
		return sections
	}
	return parseStructuredAIText(content, scenario)
}

func parseStructuredAIJSON(content, scenario string) []AIOutputSection {
	raw := strings.TrimSpace(content)
	if raw == "" {
		return nil
	}
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start >= 0 && end > start {
		raw = raw[start : end+1]
	}
	var data struct {
		Title            string   `json:"title"`
		SocialCopy       string   `json:"social_copy"`
		CouponSuggestion string   `json:"coupon_suggestion"`
		Steps            []string `json:"steps"`
		RiskNotes        string   `json:"risk_notes"`
		ProductAdvice    string   `json:"product_advice"`
		ProductTitle     string   `json:"product_title"`
		ProductDesc      string   `json:"product_description"`
		MainReason       string   `json:"main_reason"`
		SortSuggestion   string   `json:"sort_suggestion"`
		BundleSuggestion string   `json:"bundle_suggestion"`
	}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil
	}
	sections := []AIOutputSection{}
	if isProductAIScenario(scenario) {
		if text := strings.TrimSpace(data.ProductTitle); text != "" {
			sections = append(sections, aiSection("product_title", "商品标题", text, text, text, "product"))
		}
		if text := strings.TrimSpace(data.Title); text != "" && strings.TrimSpace(data.ProductTitle) == "" {
			sections = append(sections, aiSection("product_title", "商品标题", text, text, text, "product"))
		}
		if text := strings.TrimSpace(data.ProductDesc); text != "" {
			sections = append(sections, aiSection("product_description", "商品描述", "可填入商品详情", text, text, "product"))
		}
		if text := strings.TrimSpace(data.MainReason); text != "" {
			sections = append(sections, aiSection("main_reason", "主推理由", "顾客为什么应该优先看到它", text, text, "product"))
		}
		if text := strings.TrimSpace(data.SortSuggestion); text != "" {
			sections = append(sections, aiSection("sort_suggestion", "排序建议", "上架与展示顺序", text, text, "product"))
		}
		if text := strings.TrimSpace(data.BundleSuggestion); text != "" {
			sections = append(sections, aiSection("bundle_suggestion", "套餐建议", "适合组合售卖的方向", text, text, "product"))
		}
		if len(data.Steps) > 0 {
			text := strings.Join(data.Steps, "\n")
			sections = append(sections, aiSection("steps", "执行步骤", "下一步动作", text, text, "product"))
		}
		if text := strings.TrimSpace(data.ProductAdvice); text != "" {
			sections = append(sections, aiSection("product", "商品优化", "商品/菜单建议", text, text, "product"))
		}
		if text := strings.TrimSpace(data.RiskNotes); text != "" {
			sections = append(sections, aiSection("risk", "风险提醒", "发布前需要注意", text, text, "none"))
		}
		if len(sections) > 0 {
			return sections
		}
	}
	if text := strings.TrimSpace(data.Title); text != "" {
		sections = append(sections, aiSection("title", "活动标题", text, text, text, structuredActionForScenario("title", scenario)))
	}
	if text := strings.TrimSpace(data.SocialCopy); text != "" {
		sections = append(sections, aiSection("social_copy", "传播文案", "可直接发布的文案", text, text, "share"))
	}
	if text := strings.TrimSpace(data.CouponSuggestion); text != "" {
		sections = append(sections, aiSection("coupon", "优惠建议", "券与活动机制", text, text, "promotion"))
	}
	if len(data.Steps) > 0 {
		text := strings.Join(data.Steps, "\n")
		sections = append(sections, aiSection("steps", "执行步骤", "下一步动作", text, text, structuredActionForScenario("steps", scenario)))
	}
	if text := strings.TrimSpace(data.ProductAdvice); text != "" {
		sections = append(sections, aiSection("product", "商品优化", "商品/菜单建议", text, text, "product"))
	}
	if text := strings.TrimSpace(data.RiskNotes); text != "" {
		sections = append(sections, aiSection("risk", "风险提醒", "成本与执行提醒", text, text, "none"))
	}
	return sections
}

func parseStructuredAIText(content, scenario string) []AIOutputSection {
	text := strings.TrimSpace(content)
	if text == "" {
		return nil
	}
	if isProductAIScenario(scenario) {
		productRules := []struct {
			Key    string
			Label  string
			Title  string
			Action string
			Names  []string
		}{
			{"product_title", "商品标题", "商品标题建议", "product", []string{"商品标题", "标题建议", "商品名称"}},
			{"product_description", "商品描述", "可填入商品详情", "product", []string{"商品描述", "描述草稿", "详情文案"}},
			{"main_reason", "主推理由", "顾客为什么应该优先看到它", "product", []string{"主推理由", "卖点", "推荐理由"}},
			{"sort_suggestion", "排序建议", "上架与展示顺序", "product", []string{"排序", "上架", "展示顺序"}},
			{"bundle_suggestion", "套餐建议", "适合组合售卖的方向", "product", []string{"套餐", "组合", "搭配"}},
			{"steps", "执行步骤", "下一步动作", "product", []string{"执行步骤", "步骤", "下一步", "动作"}},
			{"risk", "风险提醒", "发布前需要注意", "none", []string{"风险", "成本", "提醒"}},
		}
		sections := []AIOutputSection{}
		for _, rule := range productRules {
			if value := extractAISectionText(text, rule.Names); value != "" {
				sections = append(sections, aiSection(rule.Key, rule.Label, rule.Title, value, value, rule.Action))
			}
		}
		if len(sections) > 0 {
			return sections
		}
		chunks := strings.Split(text, "\n\n")
		labels := []string{"商品标题", "商品描述", "主推理由", "排序建议", "套餐建议", "风险提醒"}
		for idx, chunk := range chunks {
			chunk = strings.TrimSpace(chunk)
			if chunk == "" {
				continue
			}
			label := labels[minInt(idx, len(labels)-1)]
			action := "product"
			if strings.Contains(label, "风险") {
				action = "none"
			}
			sections = append(sections, aiSection(fmt.Sprintf("product_fallback_%d", idx), label, label, chunk, chunk, action))
			if len(sections) >= 6 {
				break
			}
		}
		return sections
	}
	rules := []struct {
		Key    string
		Label  string
		Title  string
		Action string
		Names  []string
	}{
		{"title", "活动标题", "活动标题", structuredActionForScenario("title", scenario), []string{"活动标题", "标题"}},
		{"social_copy", "传播文案", "可直接发布的文案", "share", []string{"传播文案", "海报主文案", "朋友圈", "社群", "顾客分享话术"}},
		{"coupon", "优惠建议", "券与活动机制", "promotion", []string{"优惠", "奖励", "券", "机制"}},
		{"steps", "执行步骤", "下一步动作", structuredActionForScenario("steps", scenario), []string{"执行步骤", "步骤", "下一步", "动作"}},
		{"risk", "风险提醒", "成本与执行提醒", "none", []string{"风险", "成本", "提醒"}},
	}
	sections := []AIOutputSection{}
	for _, rule := range rules {
		if value := extractAISectionText(text, rule.Names); value != "" {
			sections = append(sections, aiSection(rule.Key, rule.Label, rule.Title, value, value, rule.Action))
		}
	}
	if len(sections) > 0 {
		return sections
	}
	chunks := strings.Split(text, "\n\n")
	for idx, chunk := range chunks {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		label := []string{"活动建议", "传播文案", "优惠建议", "执行步骤", "风险提醒"}[minInt(idx, 4)]
		action := structuredActionForScenario(label, scenario)
		sections = append(sections, aiSection(fmt.Sprintf("fallback_%d", idx), label, label, chunk, chunk, action))
		if len(sections) >= 5 {
			break
		}
	}
	return sections
}

func extractAISectionText(content string, names []string) string {
	lines := strings.Split(content, "\n")
	capturing := false
	parts := []string{}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		isHeading := false
		for _, name := range names {
			if strings.Contains(trimmed, name) && len([]rune(trimmed)) <= 28 {
				isHeading = true
				capturing = true
				if idx := strings.IndexAny(trimmed, ":："); idx >= 0 && idx+1 < len(trimmed) {
					parts = append(parts, strings.TrimSpace(trimmed[idx+1:]))
				}
				break
			}
		}
		if isHeading {
			continue
		}
		if capturing && looksLikeAIHeading(trimmed) {
			break
		}
		if capturing {
			parts = append(parts, trimmed)
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func looksLikeAIHeading(value string) bool {
	if len([]rune(value)) > 28 {
		return false
	}
	keywords := []string{"活动标题", "传播文案", "海报", "朋友圈", "社群", "优惠", "奖励", "执行步骤", "下一步", "风险", "成本", "提醒"}
	for _, keyword := range keywords {
		if strings.Contains(value, keyword) {
			return true
		}
	}
	return false
}

func aiSection(key, label, title, text, copyText, action string) AIOutputSection {
	return AIOutputSection{
		Key:    key,
		Label:  label,
		Title:  strings.TrimSpace(title),
		Text:   strings.TrimSpace(text),
		Copy:   strings.TrimSpace(copyText),
		Action: action,
	}
}

func isProductAIScenario(scenario string) bool {
	return strings.TrimSpace(scenario) == "product_optimize"
}

func structuredActionForScenario(name, scenario string) string {
	lower := strings.ToLower(strings.TrimSpace(scenario + " " + name))
	if strings.Contains(lower, "product") || strings.Contains(scenario, "商品") || strings.Contains(scenario, "菜单") {
		return "product"
	}
	if strings.Contains(lower, "social") || strings.Contains(lower, "share") || strings.Contains(lower, "poster") || strings.Contains(scenario, "裂变") {
		return "share"
	}
	if strings.Contains(name, "risk") || strings.Contains(name, "风险") {
		return "none"
	}
	return "promotion"
}

func buildReferralCopyVariants(merchantName, productName string, config *model.ShareActivityConfig, stats *ShareStats, raw string) []map[string]string {
	sections := parseReferralSections(raw)
	if len(sections) >= 3 {
		return sections
	}

	friendCoupon := int64(500)
	friendThreshold := int64(3000)
	referrerCoupon := int64(500)
	if config != nil {
		friendCoupon = config.FriendCouponAmount
		friendThreshold = config.FriendCouponThreshold
		referrerCoupon = config.ReferrerCouponAmount
	}
	if strings.TrimSpace(merchantName) == "" {
		merchantName = "本店"
	}
	if strings.TrimSpace(productName) == "" {
		productName = "招牌商品"
	}
	scanCount := int64(0)
	conversionCount := int64(0)
	if stats != nil {
		scanCount = stats.ScanCount
		conversionCount = stats.ConversionCount
	}

	friend := formatFen(friendCoupon)
	threshold := formatFen(friendThreshold)
	referrer := formatFen(referrerCoupon)
	return []map[string]string{
		{
			"type":  "朋友圈版",
			"title": "老客分享领券",
			"text":  fmt.Sprintf("%s 最近在做好友福利，推荐 %s。好友扫码可领 %s 优惠券，满 %s 可用；分享人下次复购也能得 %s 奖励券。", merchantName, productName, friend, threshold, referrer),
			"copy":  fmt.Sprintf("我刚在 %s 发现一个不错的福利：好友扫码领 %s 券，满 %s 可用。推荐先试试%s，适合想省钱又想尝鲜的朋友。", merchantName, friend, threshold, productName),
		},
		{
			"type":  "社群版",
			"title": "好友券社群话术",
			"text":  fmt.Sprintf("今天给群友准备了 %s 好友券，满 %s 可用；通过分享海报下单后，老顾客还能得复购券。", friend, threshold),
			"copy":  fmt.Sprintf("群友福利来了：%s 的 %s 好友券，满 %s 可用。扫码进店即可领取，下单后还有复购奖励，数量有限，先到先得。", merchantName, friend, threshold),
		},
		{
			"type":  "短视频口播版",
			"title": "30 秒门店种草脚本",
			"text":  fmt.Sprintf("当前海报扫码 %d 次，转化 %d 单，可围绕热卖品和领券动作拍一条短视频。", scanCount, conversionCount),
			"copy":  fmt.Sprintf("镜头1：展示%s和门店环境。口播：今天给新朋友准备了一张%s券。\n镜头2：展示扫码海报。口播：扫码进店就能领，满%s可用。\n镜头3：展示出餐或服务过程。口播：老顾客分享后也有复购奖励，想试试%s的朋友可以直接扫码。", productName, friend, threshold, merchantName),
		},
	}
}

func parseReferralSections(raw string) []map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	markers := []struct {
		Type  string
		Title string
		Keys  []string
	}{
		{Type: "朋友圈版", Title: "朋友圈裂变文案", Keys: []string{"【朋友圈文案】", "朋友圈文案", "朋友圈版"}},
		{Type: "社群版", Title: "社群转化话术", Keys: []string{"【社群话术】", "社群话术", "社群版"}},
		{Type: "短视频口播版", Title: "短视频口播脚本", Keys: []string{"【短视频口播脚本】", "短视频口播脚本", "短视频口播版"}},
	}
	var result []map[string]string
	for i, marker := range markers {
		start := -1
		usedKey := ""
		for _, key := range marker.Keys {
			if idx := strings.Index(raw, key); idx >= 0 && (start == -1 || idx < start) {
				start = idx
				usedKey = key
			}
		}
		if start < 0 {
			continue
		}
		contentStart := start + len(usedKey)
		end := len(raw)
		for _, next := range markers[i+1:] {
			for _, key := range next.Keys {
				if idx := strings.Index(raw[contentStart:], key); idx >= 0 && contentStart+idx < end {
					end = contentStart + idx
				}
			}
		}
		text := strings.TrimSpace(raw[contentStart:end])
		if text == "" {
			continue
		}
		result = append(result, map[string]string{
			"type":  marker.Type,
			"title": marker.Title,
			"text":  firstLine(text),
			"copy":  text,
		})
	}
	return result
}

func firstLine(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	first := strings.TrimSpace(lines[0])
	if len([]rune(first)) > 90 {
		runes := []rune(first)
		return string(runes[:90]) + "..."
	}
	return first
}

func trimRunes(text string, limit int) string {
	text = strings.TrimSpace(text)
	if limit <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func mustQuota(quota map[string]interface{}, err error) map[string]interface{} {
	if err != nil {
		return map[string]interface{}{}
	}
	return quota
}

func parseAIShareReviewRange(startDate, endDate string) (ShareStatsParams, error) {
	var params ShareStatsParams
	startDate = strings.TrimSpace(startDate)
	endDate = strings.TrimSpace(endDate)
	var start, end time.Time
	var err error
	if startDate != "" {
		if len(startDate) != 10 {
			return params, invalidAIRequest("invalid start_date")
		}
		start, err = time.ParseInLocation("2006-01-02", startDate, beijingTimeZone)
		if err != nil || start.Format("2006-01-02") != startDate {
			return params, invalidAIRequest("invalid start_date")
		}
		params.StartAt = &start
	}
	if endDate != "" {
		if len(endDate) != 10 {
			return params, invalidAIRequest("invalid end_date")
		}
		end, err = time.ParseInLocation("2006-01-02", endDate, beijingTimeZone)
		if err != nil || end.Format("2006-01-02") != endDate {
			return params, invalidAIRequest("invalid end_date")
		}
		tomorrow := time.Now().In(beijingTimeZone).AddDate(0, 0, 1)
		tomorrow = time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 0, 0, 0, 0, beijingTimeZone)
		if end.After(tomorrow) {
			return params, invalidAIRequest("end_date in future")
		}
		endExclusive := end.AddDate(0, 0, 1).Add(-time.Nanosecond)
		params.EndAt = &endExclusive
	}
	if params.StartAt != nil && params.EndAt != nil {
		if start.After(end) || end.Sub(start) > 366*24*time.Hour {
			return params, invalidAIRequest("invalid date range")
		}
	}
	return params, nil
}

func buildShareReviewDecision(config *model.ShareActivityConfig, stats *ShareStats, campaigns []model.ShareCampaign, coupons []model.ReferralCoupon) map[string]interface{} {
	if stats == nil {
		stats = &ShareStats{}
	}
	scanConversionRate := ratioFloat(stats.ConversionCount, stats.ScanCount)
	couponUseRate := ratioFloat(stats.UsedCouponCount, stats.RewardCouponCount)
	expiredRate := ratioFloat(stats.ExpiredCouponCount, stats.RewardCouponCount)
	avgConversionAmount := int64(0)
	if stats.ConversionCount > 0 {
		avgConversionAmount = stats.ConversionAmount / stats.ConversionCount
	}

	decision := "继续观察"
	level := "info"
	if stats.TotalCampaigns == 0 || stats.ScanCount == 0 {
		decision = "先开启活动并增加曝光"
		level = "warning"
	} else if scanConversionRate >= 0.15 && couponUseRate >= 0.2 {
		decision = "建议加大投放"
		level = "success"
	} else if stats.ScanCount >= 10 && stats.ConversionCount == 0 {
		decision = "建议优化文案和优惠门槛"
		level = "danger"
	} else if couponUseRate < 0.08 && stats.RewardCouponCount >= 10 {
		decision = "建议降低门槛或提高券吸引力"
		level = "warning"
	} else if expiredRate > 0.35 {
		decision = "建议缩短触达链路并增加到期提醒"
		level = "warning"
	}

	bestCampaign := map[string]interface{}{}
	stopCampaign := map[string]interface{}{}
	if len(campaigns) > 0 {
		best := campaigns[0]
		bestCampaign = map[string]interface{}{
			"title":             best.PosterTitle,
			"scan_count":        best.ScanCount,
			"conversion_count":  best.ConversionCount,
			"conversion_amount": best.ConversionAmount,
			"suggestion":        "优先复制这张海报的标题、话术和优惠配置，继续投放到朋友圈或社群。",
		}
		for i := len(campaigns) - 1; i >= 0; i-- {
			item := campaigns[i]
			if item.ScanCount > 0 && item.ConversionCount == 0 {
				stopCampaign = map[string]interface{}{
					"title":      item.PosterTitle,
					"scan_count": item.ScanCount,
					"suggestion": "这张海报有访问但无下单，建议暂停或重写首屏文案。",
				}
				break
			}
		}
	}

	var unused int64
	var used int64
	var expired int64
	for _, coupon := range coupons {
		switch coupon.Status {
		case "used":
			used++
		case "expired":
			expired++
		case "unused":
			unused++
		}
	}

	couponAdvice := "当前券表现正常，建议继续观察核销率和客单价。"
	if couponUseRate >= 0.25 {
		couponAdvice = "券核销率较好，可以适当扩大曝光或提高门槛，测试客单价提升。"
	} else if couponUseRate < 0.08 && stats.RewardCouponCount > 0 {
		couponAdvice = "券核销率偏低，建议降低使用门槛、增加到期提醒，或把券与热销商品绑定。"
	}
	if config != nil && config.FriendCouponAmount > 0 && config.FriendCouponThreshold > 0 {
		discountRatio := float64(config.FriendCouponAmount) / float64(config.FriendCouponThreshold)
		if discountRatio > 0.25 {
			couponAdvice += " 当前优惠力度较大，建议关注毛利，避免为了转化牺牲利润。"
		}
	}

	actions := []map[string]string{
		{"title": "复用最佳海报", "detail": "把扫码和下单最多的海报作为默认版本，继续投放到朋友圈、社群和店内桌贴。"},
		{"title": "优化低转化链路", "detail": "对有扫码无下单的海报，优先调整首屏标题、券门槛和商品卖点。"},
		{"title": "追踪券核销", "detail": "每天查看未使用、已核销和过期券，核销偏低时增加提醒或降低门槛。"},
	}

	return map[string]interface{}{
		"decision":               decision,
		"level":                  level,
		"scan_conversion_rate":   scanConversionRate,
		"coupon_use_rate":        couponUseRate,
		"expired_rate":           expiredRate,
		"avg_conversion_amount":  avgConversionAmount,
		"best_campaign":          bestCampaign,
		"stop_campaign":          stopCampaign,
		"coupon_advice":          couponAdvice,
		"coupon_status_snapshot": map[string]int64{"unused": unused, "used": used, "expired": expired},
		"actions":                actions,
	}
}

func ratioFloat(value, base int64) float64 {
	if base <= 0 {
		return 0
	}
	return float64(value) / float64(base)
}

func (s *MerchantService) marketingStatsSummary(merchantID uint) map[string]interface{} {
	var orderCount int64
	var tradeAmount int64
	var refundAmount int64
	var customerCount int64
	s.db.Model(&model.Order{}).
		Where("merchant_id = ? AND order_type = ?", merchantID, "store_order").
		Where(ValidTradeAmountCondition).
		Count(&orderCount)
	s.db.Model(&model.Order{}).
		Where("merchant_id = ? AND order_type = ?", merchantID, "store_order").
		Where(ValidTradeAmountCondition).
		Select("COALESCE(SUM(total_amount),0)").Scan(&tradeAmount)
	s.db.Model(&model.RefundRecord{}).
		Where("merchant_id = ? AND status = ?", merchantID, "success").
		Select("COALESCE(SUM(amount),0)").Scan(&refundAmount)
	s.db.Model(&model.Order{}).
		Where("merchant_id = ? AND order_type = ? AND customer_phone <> ''", merchantID, "store_order").
		Distinct("customer_phone").Count(&customerCount)
	return map[string]interface{}{
		"order_count":    orderCount,
		"trade_amount":   tradeAmount,
		"refund_amount":  refundAmount,
		"customer_count": customerCount,
	}
}

// merchantTurnoverChannelRow is one row of the MerchantTurnover
// by_channel breakdown (package level so tests can assert on it).
type merchantTurnoverChannelRow struct {
	Channel     string `json:"channel"`
	OrderCount  int64  `json:"order_count"`
	TradeAmount int64  `json:"trade_amount"`
}

// MerchantTurnover returns one merchant's own store-order turnover under the
// frozen valid-trade definition (ValidTradeAmountCondition: paid_at is set
// and total_amount > 0, i.e. real money received). Only orders of this
// merchant are counted (merchant_id comes from the JWT, never from a request
// parameter); an optional storeID narrows to one store of the same merchant
// and can never widen the scope. The date window filters on paid_at
// (Beijing calendar days), the same attribution the ops dashboard, period
// comparisons and finance reconciliation use, so list/board/export agree.
// Amounts are cents, as everywhere else in the
// codebase; net_amount is trade_amount minus successful refunds in the
// window. by_channel breaks the same valid trades down by orders.channel
// (store_qr / table / share).
func (s *MerchantService) MerchantTurnover(merchantID uint, startValue, endValue string, storeID uint) (map[string]interface{}, error) {
	start, end := dashboardRange(startValue, endValue)
	var merchant model.Merchant
	if err := s.db.First(&merchant, merchantID).Error; err == nil && merchant.IsBasicFree() {
		now := time.Now().In(beijingTimeZone)
		todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijingTimeZone)
		earliest := todayStart.AddDate(0, 0, -29)
		latest := todayStart.Add(24*time.Hour - time.Second)
		if end.Before(earliest) || start.After(latest) {
			return nil, errors.New("基础免费版仅可查询近 30 天营业额，更长历史属于增长版")
		}
		if start.Before(earliest) {
			start = earliest
		}
		if end.After(latest) {
			end = latest
		}
	}
	tradeQuery := func() *gorm.DB {
		query := s.db.Table("orders").
			Where("orders.merchant_id = ? AND orders.order_type = ?", merchantID, "store_order").
			Where(ValidTradeAmountConditionFor("orders")).
			Where("orders.paid_at BETWEEN ? AND ?", start, end)
		if storeID > 0 {
			query = query.Where("orders.store_id = ?", storeID)
		}
		return query
	}
	var orderCount int64
	if err := tradeQuery().Count(&orderCount).Error; err != nil {
		return nil, err
	}
	var tradeAmount int64
	if err := tradeQuery().Select("COALESCE(SUM(orders.total_amount),0)").Scan(&tradeAmount).Error; err != nil {
		return nil, err
	}
	refundQuery := s.db.Model(&model.RefundRecord{}).
		Where("merchant_id = ? AND status = ? AND created_at BETWEEN ? AND ?", merchantID, "success", start, end)
	if storeID > 0 {
		refundQuery = refundQuery.Where("store_id = ?", storeID)
	}
	var refundAmount int64
	if err := refundQuery.Select("COALESCE(SUM(amount),0)").Scan(&refundAmount).Error; err != nil {
		return nil, err
	}
	var byChannel []merchantTurnoverChannelRow
	if err := tradeQuery().
		Select("orders.channel AS channel, COUNT(orders.id) AS order_count, COALESCE(SUM(orders.total_amount),0) AS trade_amount").
		Group("orders.channel").
		Order("trade_amount desc").
		Scan(&byChannel).Error; err != nil {
		return nil, err
	}
	if byChannel == nil {
		byChannel = []merchantTurnoverChannelRow{}
	}
	var storeIDValue interface{}
	if storeID > 0 {
		storeIDValue = storeID
	}
	return map[string]interface{}{
		"merchant_id":   merchantID,
		"store_id":      storeIDValue,
		"range":         map[string]interface{}{"start": start.Format("2006-01-02"), "end": end.Format("2006-01-02")},
		"order_count":   orderCount,
		"trade_amount":  tradeAmount,
		"refund_amount": refundAmount,
		"net_amount":    tradeAmount - refundAmount,
		"by_channel":    byChannel,
		"source":        EvidenceSystemRecorded,
		"definitions": map[string]string{
			"trade_amount":  "窗口内 paid_at 非空且 total_amount 大于 0 的门店订单 total_amount 合计，按确认收款时间（北京时间）归属；顾客标记付款、待商家核对的订单不计，人工确认收款不等于支付渠道自动到账",
			"refund_amount": "窗口内创建的成功退款（status=success）合计，按退款记录时间归属",
			"net_amount":    "trade_amount - refund_amount，不取 0 下限",
			"by_channel":    "同一有效交易按订单来源渠道拆分（扫码/桌台/分享），渠道点击不等于成交",
		},
	}, nil
}

// MerchantBasicDiagnostics returns only aggregate, system-recorded facts for
// the basic-free diagnostic hook. It deliberately does not return customer
// identities or a customer list. Recent sales use the same valid-trade
// definition and paid_at window as MerchantTurnover; accumulated customers
// are distinct non-empty phone values already present on this merchant's own
// store orders.
func (s *MerchantService) MerchantBasicDiagnostics(merchantID uint) (map[string]interface{}, error) {
	if merchantID == 0 {
		return nil, errors.New("merchant id is required")
	}
	now := time.Now().In(beijingTimeZone)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijingTimeZone)
	start := todayStart.AddDate(0, 0, -29)
	end := todayStart.Add(24*time.Hour - time.Second)

	var pendingPaymentConfirmation int64
	if err := s.db.Model(&model.Order{}).
		Where("merchant_id = ? AND order_type = ? AND status = ?", merchantID, "store_order", "payment_confirming").
		Count(&pendingPaymentConfirmation).Error; err != nil {
		return nil, err
	}

	tradeQuery := func() *gorm.DB {
		return s.db.Table("orders").
			Where("orders.merchant_id = ? AND orders.order_type = ?", merchantID, "store_order").
			Where(ValidTradeAmountConditionFor("orders")).
			Where("orders.paid_at BETWEEN ? AND ?", start, end)
	}
	var recentOrderCount int64
	if err := tradeQuery().Count(&recentOrderCount).Error; err != nil {
		return nil, err
	}
	var recentSalesAmount int64
	if err := tradeQuery().Select("COALESCE(SUM(orders.total_amount),0)").Scan(&recentSalesAmount).Error; err != nil {
		return nil, err
	}

	var accumulatedCustomerCount int64
	if err := s.db.Table("(SELECT DISTINCT TRIM(customer_phone) AS phone FROM orders WHERE merchant_id = ? AND order_type = ? AND TRIM(customer_phone) <> '') AS accumulated_customers", merchantID, "store_order").
		Count(&accumulatedCustomerCount).Error; err != nil {
		return nil, err
	}

	var dormantCustomerCount int64
	// Same dormant definition as OpsDormantCustomers / customer list:
	// last valid trade (paid_at set, total_amount > 0) at least 31 Beijing
	// calendar days ago, i.e. paid before (today-30d) 00:00 Beijing.
	if err := s.db.Table("(SELECT TRIM(customer_phone) AS phone, MAX(paid_at) AS last_paid_at FROM orders WHERE merchant_id = ? AND order_type = ? AND TRIM(customer_phone) <> '' AND paid_at IS NOT NULL AND total_amount > 0 GROUP BY TRIM(customer_phone)) AS dormant_customers", merchantID, "store_order").
		Where("last_paid_at < ?", todayStart.AddDate(0, 0, -30)).Count(&dormantCustomerCount).Error; err != nil {
		return nil, err
	}

	var historyOrderCount int64
	if err := s.db.Table("orders").
		Where("orders.merchant_id = ? AND orders.order_type = ?", merchantID, "store_order").
		Where(ValidTradeAmountConditionFor("orders")).
		Where("orders.paid_at < ?", start).Count(&historyOrderCount).Error; err != nil {
		return nil, err
	}
	// Product-issue hook uses aggregate count only (no product names):
	// active products with zero or <=2 valid-sale quantity in recent 30d,
	// mirroring product-health slow/unsold quantity rule.
	var productIssueCount int64
	var stores []model.Store
	if err := s.db.Where("merchant_id = ?", merchantID).Find(&stores).Error; err != nil {
		return nil, err
	}
	if len(stores) > 0 {
		storeIDs := make([]uint, 0, len(stores))
		for _, st := range stores {
			storeIDs = append(storeIDs, st.ID)
		}
		var products []model.StoreProduct
		if err := s.db.Where("store_id IN ? AND status = ?", storeIDs, "active").Find(&products).Error; err != nil {
			return nil, err
		}
		type qtyRow struct {
			ProductID uint  `gorm:"column:product_id"`
			Quantity  int64 `gorm:"column:quantity"`
		}
		var qtyRows []qtyRow
		if err := s.db.Table("order_items").
			Select("order_items.product_id AS product_id, COALESCE(SUM(order_items.quantity),0) AS quantity").
			Joins("JOIN orders ON orders.id = order_items.order_id").
			Where("orders.merchant_id = ? AND orders.order_type = ? AND "+ValidTradeAmountConditionFor("orders"), merchantID, "store_order").
			Where("orders.paid_at BETWEEN ? AND ?", start, end).
			Group("order_items.product_id").Scan(&qtyRows).Error; err != nil {
			return nil, err
		}
		qtyByProduct := map[uint]int64{}
		for _, row := range qtyRows {
			qtyByProduct[row.ProductID] = row.Quantity
		}
		for _, product := range products {
			if qtyByProduct[product.ID] <= 2 {
				productIssueCount++
			}
		}
	}

	return map[string]interface{}{
		"pending_payment_confirmation_count": pendingPaymentConfirmation,
		"product_issue_count":                productIssueCount,
		"history_order_count":                historyOrderCount,
		"dormant_customer_count":             dormantCustomerCount,
		"recent_30d_order_count":             recentOrderCount,
		"recent_30d_sales_amount":            recentSalesAmount,
		"accumulated_customer_count":         accumulatedCustomerCount,
		"range": map[string]interface{}{
			"start": start.Format("2006-01-02"),
			"end":   todayStart.Format("2006-01-02"),
		},
		"source": EvidenceSystemRecorded,
		"definitions": map[string]string{
			"recent_30d_sales_amount":    "近30天（含今日，北京时间）有效交易合计：paid_at 非空且金额大于 0，按确认收款时间归属，未扣退款；人工确认不等于渠道自动到账",
			"dormant_customer_count":     "最后一次有效交易距今 31 个北京时间自然日及以上的顾客数，与经营看板沉睡分层同口径",
			"accumulated_customer_count": "本店门店订单中非空手机号去重数（含未付款订单留下的手机号），不等于已确认收款顾客名单",
			"product_issue_count":        "在售商品中近30天有效销量为0或不超过2件的数量，仅计数不展示商品名",
			"history_order_count":        "近30天窗口之前已确认收款且金额大于0的门店订单数",
		},
		"generated_at": now,
	}, nil
}

// SMSDeliveryMode reports sms / dev_fixed / unavailable for honest UI copy.
func (s *MerchantService) SMSDeliveryMode() string { return SMSDeliveryMode(s.cfg) }

// mockOTPAllowed mirrors AuthService.mockOTPAllowed: fixed development
// verification codes require explicit APP_ENV=development (H2).
func (s *MerchantService) mockOTPAllowed() bool {
	return s.cfg != nil && s.cfg.DevPasswordResetEnabled
}

func (s *MerchantService) issueMerchantVerificationCode(phone, scene string, userID *uint) error {
	return issueSMSVerificationCodeWithRuntime(s.db, smsRuntimeFromConfig(s.cfg), phone, scene, userID)
}

func (s *MerchantService) consumeMerchantVerificationCode(phone, scene, code string, userID *uint) error {
	return consumeSMSVerificationCodeWithRuntime(s.db, smsRuntimeFromConfig(s.cfg), phone, scene, code, userID)
}

func ptrUint(v uint) *uint {
	return &v
}

func parsePromotionTime(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return &parsed, nil
	}
	parsed, err := time.ParseInLocation("2006-01-02", value, time.Local)
	if err != nil {
		return nil, errors.New("\u6d3b\u52a8\u65f6\u95f4\u683c\u5f0f\u65e0\u6548")
	}
	return &parsed, nil
}
