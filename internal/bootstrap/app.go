package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/router"
	"go-web-gin-health/internal/service"
	"go-web-gin-health/internal/utils"
)

type Application struct {
	Config *config.Config
	DB     *gorm.DB
	Engine *gin.Engine
}

func NewApplication() (*Application, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	db, err := gorm.Open(mysql.Open(cfg.MySQLDSN), SafeGORMConfig())
	if err != nil {
		return nil, err
	}

	// AutoMigrate is off by default (see config): the versioned schema
	// migrator is the single schema path. This branch runs only when
	// DB_AUTO_MIGRATE is explicitly set to true for a throwaway local DB.
	if cfg.DBAutoMigrate {
		if err := autoMigrate(db); err != nil {
			return nil, err
		}
	}
	if err := activateHistoricalCleanPendingMerchants(db); err != nil {
		return nil, err
	}
	if err := seedConfiguredInitialData(db, cfg); err != nil {
		return nil, err
	}

	if gin.Mode() == gin.DebugMode {
		gin.SetMode(gin.ReleaseMode)
	}
	engine := gin.New()
	app := &Application{
		Config: cfg,
		DB:     db,
		Engine: engine,
	}

	router.Register(engine, db, cfg)
	return app, nil
}

func (a *Application) Run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go service.NewOrderService(a.DB).RunCheckoutOrderExpiryWorker(ctx, time.Minute)
	server := &http.Server{
		Addr:              fmt.Sprintf("%s:%s", a.Config.AppHost, a.Config.AppPort),
		Handler:           a.Engine,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	return server.ListenAndServe()
}

func autoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&model.Merchant{},
		&model.MerchantPlan{},
		&model.MerchantPaymentConfig{},
		&model.MerchantSettlement{},
		&model.MerchantFollowUp{},
		&model.MerchantAIUsageLog{},
		&model.AIModelPrice{},
		&model.AIVendorBill{},
		&model.MerchantAIBudget{},
		&model.MerchantAIBudgetAlert{},
		&model.AIEmergencySwitch{},
		&model.Announcement{},
		&model.MaintenancePlan{},
		&model.CampaignTarget{},
		&model.CampaignPostmortem{},
		&model.AISuggestionExecution{},
		&model.GroupBuyManualRedemption{},
		&model.PlatformTimeLog{},
		&model.PlatformIncomeRecord{},
		&model.CustomerProfile{},
		&model.AuditLog{},
		&model.MerchantAnalyticsDedupe{},
		&model.MerchantPaymentChannel{},
		&model.PaymentIntent{},
		&model.PlatformMatrixEntry{},
		&model.ContentScheduleItem{},
		&model.Store{},
		&model.StoreProduct{},
		&model.StoreTableConfig{},
		&model.StoreTable{},
		&model.TableSession{},
		&model.TableCartItem{},
		&model.TableOrderDetail{},
		&model.CustomerLead{},
		&model.ShareActivityConfig{},
		&model.ShareCampaign{},
		&model.ReferralCoupon{},
		&model.Promotion{},
		&model.MerchantGroupBuyLink{},
		&model.MerchantGroupBuyLinkAudit{},
		&model.User{},
		&model.VerificationCode{},
		&model.EmailVerificationCode{},
		&model.AdminRole{},
		&model.AdminUser{},
		&model.MembershipPackage{},
		&model.Order{},
		&model.OrderPaymentMarkEvent{},
		&model.PartnerFeedbackTicket{},
		&model.MerchantMonthlyGoal{},
		&model.ExperienceShareConfig{},
		&model.ExperienceShareEvent{},
		&model.ExperienceReward{},
		&model.ExperienceRewardClaim{},
		&model.ExperienceFeedback{},
		&model.ExperienceOrderConnection{},
		&model.ExperienceExternalOrder{},
		&model.OrderItem{},
		&model.PaymentRecord{},
		&model.RefundRecord{},
		&model.RefundReconciliationAudit{},
		&model.CardCode{},
		&model.SystemConfig{},
		&model.UsageRecord{},
	)
}

func seedConfiguredInitialData(db *gorm.DB, cfg *config.Config) error {
	if !cfg.InitialDataSeedEnabled {
		return nil
	}
	return seedInitialData(db, cfg)
}

func seedInitialData(db *gorm.DB, cfg *config.Config) error {
	role := model.AdminRole{
		Name:        "Super Admin",
		Code:        "super_admin",
		Permissions: "read_only,operations,finance,system_admin",
	}
	if err := db.Where(model.AdminRole{Code: role.Code}).Assign(role).FirstOrCreate(&role).Error; err != nil {
		return err
	}

	if err := seedAdminUser(db, cfg, role.ID); err != nil {
		return err
	}

	packages := []model.MembershipPackage{
		{Name: "日卡", Code: "day", DurationDays: 1, Price: 990, OriginalPrice: 1290, Quota: 10, Sort: 1, Status: "published", Description: "1 天会员权益"},
		{Name: "周卡", Code: "week", DurationDays: 7, Price: 4990, OriginalPrice: 6990, Quota: 100, Sort: 2, Status: "published", Description: "7 天会员权益"},
		{Name: "月卡", Code: "month", DurationDays: 30, Price: 12900, OriginalPrice: 15900, Quota: 500, Sort: 3, Status: "published", Description: "30 天会员权益"},
		{Name: "年卡", Code: "year", DurationDays: 365, Price: 99900, OriginalPrice: 129900, Quota: 6000, Sort: 4, Status: "published", Description: "365 天会员权益"},
		{Name: "终身套餐", Code: "lifetime", DurationDays: 0, Price: 299900, OriginalPrice: 399900, Quota: 999999, Sort: 5, Status: "published", IsLifetime: true, Description: "永久会员权益"},
	}

	for _, pkg := range packages {
		item := pkg
		if err := db.Where(model.MembershipPackage{Code: item.Code}).FirstOrCreate(&item).Error; err != nil {
			return err
		}
	}

	merchantPlans := []model.MerchantPlan{
		{Name: "月付", PriceCents: 19900, DurationDays: 30, Sort: 1},
		{Name: "年付", PriceCents: 199900, DurationDays: 365, Sort: 2},
	}
	var merchantPlanCount int64
	if err := db.Model(&model.MerchantPlan{}).Count(&merchantPlanCount).Error; err != nil {
		return err
	}
	if merchantPlanCount == 0 {
		for _, plan := range merchantPlans {
			item := plan
			if err := db.Where(model.MerchantPlan{Name: item.Name}).FirstOrCreate(&item).Error; err != nil {
				return err
			}
		}
	}

	// Explicit-development only (H2): a deployment that forgets
	// APP_ENV=production must not seed demo data. DevPasswordResetEnabled
	// is true only when APP_ENV was explicitly set to development.
	// Historical clean pending merchants are activated as basic-free by
	// activateHistoricalCleanPendingMerchants before seeding. Rejected
	// pending records remain pending for risk handling.
	if cfg.DevPasswordResetEnabled {
		if err := seedDemoGroupBuyLinks(db); err != nil {
			return err
		}
		// Demo merchant dataset (P3): same explicit-development guard;
		// never runs in production. Skips quietly when the database is
		// only partially migrated (see demoDatasetTablesReady).
		if err := seedDemoMerchantDataset(db); err != nil {
			return err
		}
	}

	return nil
}

func seedAdminUser(db *gorm.DB, cfg *config.Config, roleID uint) error {
	username := strings.TrimSpace(cfg.InitialAdminUser)
	if username == "" {
		username = "admin"
	}
	password := strings.TrimSpace(cfg.InitialAdminPass)

	var admin model.AdminUser
	err := db.Where("username = ?", username).First(&admin).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if password == "" {
		var adminCount int64
		if err := db.Model(&model.AdminUser{}).Count(&adminCount).Error; err != nil {
			return err
		}
		if adminCount > 0 {
			return nil
		}
		return errors.New("INITIAL_ADMIN_PASSWORD must be explicitly configured to create the initial admin account")
	}

	passwordHash, err := utils.HashPassword(password)
	if err != nil {
		return err
	}
	admin = model.AdminUser{
		Username:     username,
		PasswordHash: passwordHash,
		DisplayName:  "System Admin",
		Status:       "active",
		RoleID:       roleID,
	}
	return db.Create(&admin).Error
}

// activateHistoricalCleanPendingMerchants is the compatibility path for
// merchants registered before self-service basic-free activation existed.
// Only a clean pending record (never reviewed and no rejection reason) is
// converted. Rejected pending, suspended and paused merchants are untouched.
// A merchant that somehow already has an unexpired paid subscription keeps
// that paid state; everyone else becomes basic-free with no expiry.
func activateHistoricalCleanPendingMerchants(db *gorm.DB) error {
	if db == nil || !db.Migrator().HasTable(&model.Merchant{}) || !db.Migrator().HasTable(&model.AuditLog{}) {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var merchants []model.Merchant
		if err := tx.Where("status = ? AND reviewed_at IS NULL AND COALESCE(review_reason, '') = ''", "pending").
			Order("id ASC").Find(&merchants).Error; err != nil {
			return err
		}
		now := time.Now()
		for _, merchant := range merchants {
			updates := map[string]interface{}{"status": "active"}
			if !merchant.HasActiveSubscriptionAt(now) {
				updates["subscription_status"] = model.MerchantSubscriptionStatusFree
				updates["subscription_plan"] = model.MerchantBasicFreePlanName
				updates["subscription_plan_id"] = nil
				updates["subscription_expire_at"] = nil
				updates["subscription_expired_at"] = nil
			}
			result := tx.Model(&model.Merchant{}).
				Where("id = ? AND status = ? AND reviewed_at IS NULL AND COALESCE(review_reason, '') = ''", merchant.ID, "pending").
				Updates(updates)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				continue
			}
			merchantID := merchant.ID
			if err := service.AppendAuditTx(tx, service.AuditEvent{
				Actor: service.AuditActor{Type: "system"},
				Input: service.AuditRecordInput{
					Action:     "merchant_historical_pending_free_activated",
					TargetType: "merchant",
					TargetID:   merchant.ID,
					MerchantID: &merchantID,
				},
			}); err != nil {
				return err
			}
		}
		return nil
	})
}
