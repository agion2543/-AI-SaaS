package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
)

func newAnnouncementsTestService(t *testing.T) *AdminService {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:announcements-p2-test-"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open synthetic announcements database: %v", err)
	}
	if err := db.AutoMigrate(
		&model.AuditLog{}, &model.Announcement{}, &model.MaintenancePlan{},
		&model.CampaignTarget{}, &model.CampaignPostmortem{},
		&model.AISuggestionExecution{}, &model.GroupBuyManualRedemption{},
		&model.Merchant{}, &model.Promotion{}, &model.MerchantGroupBuyLink{},
		&model.Store{}, &model.Order{}, &model.ShareCampaign{}, &model.ReferralCoupon{},
	); err != nil {
		t.Fatalf("migrate synthetic announcements tables: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get synthetic announcements database: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return &AdminService{db: db}
}

func beijingNow() time.Time { return time.Now().In(beijingTimeZone) }

func TestAnnouncementLifecycleDraftPublishArchive(t *testing.T) {
	s := newAnnouncementsTestService(t)
	actor := AuditActor{ID: 7, Type: "admin"}

	created, err := s.CreateAnnouncement(dto.CreateAnnouncementRequest{
		Type: "system_update", Title: "系统更新", Body: "本周日晚间更新。",
	}, actor)
	if err != nil {
		t.Fatalf("create announcement: %v", err)
	}
	if created.Status != model.AnnouncementStatusDraft {
		t.Fatalf("new announcement status=%q, want draft", created.Status)
	}
	visible, err := s.ListVisibleAnnouncements(10)
	if err != nil {
		t.Fatalf("list visible announcements: %v", err)
	}
	if len(visible) != 0 {
		t.Fatalf("draft announcement must not be visible, got %d", len(visible))
	}

	updated, err := s.UpdateAnnouncement(created.ID, dto.UpdateAnnouncementRequest{Title: "系统更新（改）"}, actor)
	if err != nil {
		t.Fatalf("update draft announcement: %v", err)
	}
	if updated.Title != "系统更新（改）" {
		t.Fatalf("updated title=%q", updated.Title)
	}

	published, err := s.PublishAnnouncement(created.ID, actor)
	if err != nil {
		t.Fatalf("publish announcement: %v", err)
	}
	if published.Status != model.AnnouncementStatusPublished || published.PublishedAt == nil {
		t.Fatalf("published announcement=%+v", published)
	}
	if _, err := s.UpdateAnnouncement(created.ID, dto.UpdateAnnouncementRequest{Title: "再改"}, actor); err == nil {
		t.Fatal("published announcement must be immutable")
	}
	visible, err = s.ListVisibleAnnouncements(10)
	if err != nil {
		t.Fatalf("list visible announcements: %v", err)
	}
	if len(visible) != 1 || visible[0].ID != created.ID {
		t.Fatalf("published announcement should be visible, got %d", len(visible))
	}

	archived, err := s.ArchiveAnnouncement(created.ID, actor)
	if err != nil {
		t.Fatalf("archive announcement: %v", err)
	}
	if archived.Status != model.AnnouncementStatusArchived {
		t.Fatalf("archived status=%q", archived.Status)
	}
	visible, err = s.ListVisibleAnnouncements(10)
	if err != nil {
		t.Fatalf("list visible announcements: %v", err)
	}
	if len(visible) != 0 {
		t.Fatalf("archived announcement must not be visible, got %d", len(visible))
	}
}

func TestAnnouncementScheduledPublishAndEffectiveWindow(t *testing.T) {
	s := newAnnouncementsTestService(t)
	actor := AuditActor{ID: 7, Type: "admin"}
	now := beijingNow()

	future, err := s.CreateAnnouncement(dto.CreateAnnouncementRequest{
		Type: "promo", Title: "未来促销", Body: "下周开始。",
		PublishAt: now.Add(2 * time.Hour).Format(beijingDateTimeLayout),
	}, actor)
	if err != nil {
		t.Fatalf("create future announcement: %v", err)
	}
	if _, err := s.PublishAnnouncement(future.ID, actor); err != nil {
		t.Fatalf("publish future announcement: %v", err)
	}
	visible, err := s.ListVisibleAnnouncements(10)
	if err != nil {
		t.Fatalf("list visible announcements: %v", err)
	}
	if len(visible) != 0 {
		t.Fatalf("future publish_at announcement must not be visible yet, got %d", len(visible))
	}

	expired, err := s.CreateAnnouncement(dto.CreateAnnouncementRequest{
		Type: "price_change", Title: "过期价格", Body: "已过期。",
		EffectiveFrom: now.Add(-3 * time.Hour).Format(beijingDateTimeLayout),
		EffectiveTo:   now.Add(-1 * time.Hour).Format(beijingDateTimeLayout),
	}, actor)
	if err != nil {
		t.Fatalf("create expired announcement: %v", err)
	}
	if _, err := s.PublishAnnouncement(expired.ID, actor); err != nil {
		t.Fatalf("publish expired announcement: %v", err)
	}
	visible, err = s.ListVisibleAnnouncements(10)
	if err != nil {
		t.Fatalf("list visible announcements: %v", err)
	}
	if len(visible) != 0 {
		t.Fatalf("expired announcement must not be visible, got %d", len(visible))
	}
}

func TestMaintenancePlanLifecycleAndOrderGate(t *testing.T) {
	s := newAnnouncementsTestService(t)
	actor := AuditActor{ID: 7, Type: "admin"}
	now := beijingNow()

	plan, err := s.CreateMaintenancePlan(dto.CreateMaintenancePlanRequest{
		Title:       "夜间维护",
		WindowStart: now.Add(1 * time.Hour).Format(beijingDateTimeLayout),
		WindowEnd:   now.Add(2 * time.Hour).Format(beijingDateTimeLayout),
	}, actor)
	if err != nil {
		t.Fatalf("create maintenance plan: %v", err)
	}
	if plan.Status != model.MaintenanceStatusDraft || plan.AffectedModules != "all" {
		t.Fatalf("new plan=%+v", plan)
	}
	if _, err := s.SetMaintenancePlanStatus(plan.ID, dto.SetMaintenancePlanStatusRequest{Status: "active"}, actor); err == nil {
		t.Fatal("draft plan must not jump straight to active")
	}
	if _, err := s.SetMaintenancePlanStatus(plan.ID, dto.SetMaintenancePlanStatusRequest{Status: "scheduled"}, actor); err != nil {
		t.Fatalf("schedule plan: %v", err)
	}
	active, err := s.SetMaintenancePlanStatus(plan.ID, dto.SetMaintenancePlanStatusRequest{Status: "active"}, actor)
	if err != nil {
		t.Fatalf("activate plan: %v", err)
	}
	if active.Status != model.MaintenanceStatusActive {
		t.Fatalf("plan status=%q", active.Status)
	}

	blocked, blocking, err := MaintenanceBlocksModule(s.db, "ordering")
	if err != nil {
		t.Fatalf("check ordering block: %v", err)
	}
	if !blocked || blocking == nil || blocking.ID != plan.ID {
		t.Fatalf("active all-modules plan should block ordering, blocked=%v", blocked)
	}
	if _, err := s.SetMaintenancePlanStatus(plan.ID, dto.SetMaintenancePlanStatusRequest{Status: "scheduled"}, actor); err == nil {
		t.Fatal("active plan must not go back to scheduled")
	}

	second, err := s.CreateMaintenancePlan(dto.CreateMaintenancePlanRequest{
		Title:       "另一维护",
		WindowStart: now.Add(3 * time.Hour).Format(beijingDateTimeLayout),
		WindowEnd:   now.Add(4 * time.Hour).Format(beijingDateTimeLayout),
	}, actor)
	if err != nil {
		t.Fatalf("create second plan: %v", err)
	}
	if _, err := s.SetMaintenancePlanStatus(second.ID, dto.SetMaintenancePlanStatusRequest{Status: "scheduled"}, actor); err != nil {
		t.Fatalf("schedule second plan: %v", err)
	}
	if _, err := s.SetMaintenancePlanStatus(second.ID, dto.SetMaintenancePlanStatusRequest{Status: "active"}, actor); err == nil {
		t.Fatal("second plan must not activate while another is active")
	}

	if _, err := s.SetMaintenancePlanStatus(plan.ID, dto.SetMaintenancePlanStatusRequest{Status: "completed"}, actor); err != nil {
		t.Fatalf("complete plan: %v", err)
	}
	blocked, _, err = MaintenanceBlocksModule(s.db, "ordering")
	if err != nil {
		t.Fatalf("check ordering block after completion: %v", err)
	}
	if blocked {
		t.Fatal("completed plan must not block ordering")
	}

	narrow, err := s.CreateMaintenancePlan(dto.CreateMaintenancePlanRequest{
		Title:           "仅支付维护",
		WindowStart:     now.Add(1 * time.Hour).Format(beijingDateTimeLayout),
		WindowEnd:       now.Add(2 * time.Hour).Format(beijingDateTimeLayout),
		AffectedModules: "payment",
	}, actor)
	if err != nil {
		t.Fatalf("create narrow plan: %v", err)
	}
	if _, err := s.SetMaintenancePlanStatus(narrow.ID, dto.SetMaintenancePlanStatusRequest{Status: "scheduled"}, actor); err != nil {
		t.Fatalf("schedule narrow plan: %v", err)
	}
	if _, err := s.SetMaintenancePlanStatus(narrow.ID, dto.SetMaintenancePlanStatusRequest{Status: "active"}, actor); err != nil {
		t.Fatalf("activate narrow plan: %v", err)
	}
	blocked, _, err = MaintenanceBlocksModule(s.db, "ordering")
	if err != nil {
		t.Fatalf("check ordering block for payment-only plan: %v", err)
	}
	if blocked {
		t.Fatal("payment-only plan must not block ordering")
	}
	blocked, _, err = MaintenanceBlocksModule(s.db, "payment")
	if err != nil {
		t.Fatalf("check payment block for payment-only plan: %v", err)
	}
	if !blocked {
		t.Fatal("payment-only plan should block payment")
	}
}

func TestMaintenancePlanExpiredWindowStopsBlocking(t *testing.T) {
	s := newAnnouncementsTestService(t)
	actor := AuditActor{ID: 7, Type: "admin"}
	now := beijingNow()
	plan, err := s.CreateMaintenancePlan(dto.CreateMaintenancePlanRequest{
		Title:       "已过窗口",
		WindowStart: now.Add(-2 * time.Hour).Format(beijingDateTimeLayout),
		WindowEnd:   now.Add(-1 * time.Hour).Format(beijingDateTimeLayout),
	}, actor)
	if err != nil {
		t.Fatalf("create plan: %v", err)
	}
	// Force the plan to active directly: the service refuses activating a
	// plan whose window already ended only through the gate, not the status.
	if err := s.db.Model(&model.MaintenancePlan{}).Where("id = ?", plan.ID).Update("status", model.MaintenanceStatusActive).Error; err != nil {
		t.Fatalf("force plan active: %v", err)
	}
	blocked, _, err := MaintenanceBlocksModule(s.db, "ordering")
	if err != nil {
		t.Fatalf("check ordering block: %v", err)
	}
	if blocked {
		t.Fatal("plan whose window already ended must not block ordering")
	}
	active, err := s.ActiveMaintenancePlan()
	if err != nil {
		t.Fatalf("active maintenance plan: %v", err)
	}
	if active != nil {
		t.Fatal("expired plan must not count as active")
	}
}

func seedP2Merchant(t *testing.T, s *AdminService) (uint, uint) {
	t.Helper()
	merchant := model.Merchant{Name: "P2 测试商家", Status: "active"}
	if err := s.db.Create(&merchant).Error; err != nil {
		t.Fatalf("create synthetic merchant: %v", err)
	}
	promo := model.Promotion{MerchantID: merchant.ID, Title: "P2 测试活动"}
	if err := s.db.Create(&promo).Error; err != nil {
		t.Fatalf("create synthetic promotion: %v", err)
	}
	return merchant.ID, promo.ID
}

func TestCampaignTargetAndPostmortemActuals(t *testing.T) {
	s := newAnnouncementsTestService(t)
	actor := AuditActor{ID: 7, Type: "admin"}
	merchantID, promoID := seedP2Merchant(t, s)
	now := beijingNow()
	start := now.AddDate(0, 0, -7).Format(beijingDateLayout)
	end := now.Format(beijingDateLayout)

	target, err := s.CreateCampaignTarget(merchantID, dto.CreateCampaignTargetRequest{
		CampaignType: "promotion", CampaignID: promoID,
		TargetOrders: 10, TargetAmountCents: 100000, TargetNewCustomers: 5,
		PeriodStart: start, PeriodEnd: end,
	}, actor)
	if err != nil {
		t.Fatalf("create campaign target: %v", err)
	}
	if _, err := s.CreateCampaignTarget(merchantID, dto.CreateCampaignTargetRequest{
		CampaignType: "promotion", CampaignID: promoID,
		TargetOrders: 1, TargetAmountCents: 1, TargetNewCustomers: 1,
		PeriodStart: start, PeriodEnd: end,
	}, actor); err == nil {
		t.Fatal("duplicate target scope must be refused")
	}
	updated, err := s.UpdateCampaignTarget(target.ID, dto.CreateCampaignTargetRequest{
		TargetOrders: 12, TargetAmountCents: 120000, TargetNewCustomers: 6,
	}, actor)
	if err != nil {
		t.Fatalf("update campaign target: %v", err)
	}
	if updated.TargetOrders != 12 {
		t.Fatalf("updated target orders=%d", updated.TargetOrders)
	}

	// Seed orders: two promotion-attributed valid trades in period (one new
	// customer, one repeat customer who also paid before the period), one
	// unpaid attributed order, one zero-amount attributed order, plus two
	// paid orders that must NOT count: one with no promotion attribution
	// and one attributed to a different promotion. Only the two attributed
	// valid trades count.
	paidAt := func(daysAgo int) *time.Time {
		when := now.AddDate(0, 0, -daysAgo)
		return &when
	}
	otherPromoID := promoID + 999
	orders := []model.Order{
		{OrderNo: "P2-1", OrderType: "store_order", MerchantID: &merchantID, CustomerPhone: "13800000001", TotalAmount: 5000, PaidAt: paidAt(3), PromotionID: &promoID},
		{OrderNo: "P2-2", OrderType: "store_order", MerchantID: &merchantID, CustomerPhone: "13800000002", TotalAmount: 8000, PaidAt: paidAt(2), PromotionID: &promoID},
		{OrderNo: "P2-0", OrderType: "store_order", MerchantID: &merchantID, CustomerPhone: "13800000002", TotalAmount: 9000, PaidAt: paidAt(30)},
		{OrderNo: "P2-3", OrderType: "store_order", MerchantID: &merchantID, CustomerPhone: "13800000003", TotalAmount: 7000, PromotionID: &promoID},
		{OrderNo: "P2-4", OrderType: "store_order", MerchantID: &merchantID, CustomerPhone: "13800000004", TotalAmount: 0, PaidAt: paidAt(1), PromotionID: &promoID},
		{OrderNo: "P2-5", OrderType: "store_order", MerchantID: &merchantID, CustomerPhone: "13800000005", TotalAmount: 6000, PaidAt: paidAt(1)},
		{OrderNo: "P2-6", OrderType: "store_order", MerchantID: &merchantID, CustomerPhone: "13800000006", TotalAmount: 6500, PaidAt: paidAt(1), PromotionID: &otherPromoID},
	}
	for i := range orders {
		if err := s.db.Create(&orders[i]).Error; err != nil {
			t.Fatalf("seed order %s: %v", orders[i].OrderNo, err)
		}
	}
	postmortem, err := s.CreateCampaignPostmortem(merchantID, dto.CreateCampaignPostmortemRequest{
		CampaignType: "promotion", CampaignID: promoID,
		PeriodStart: start, PeriodEnd: end, Conclusion: "达标一半。",
	}, actor)
	if err != nil {
		t.Fatalf("create campaign postmortem: %v", err)
	}
	if postmortem.TargetOrders != 12 || postmortem.TargetAmountCents != 120000 {
		t.Fatalf("postmortem should snapshot the updated target, got %+v", postmortem)
	}
	if postmortem.ActualOrders != 2 || postmortem.ActualAmountCents != 13000 {
		t.Fatalf("postmortem actuals orders=%d amount=%d, want 2/13000", postmortem.ActualOrders, postmortem.ActualAmountCents)
	}
	if postmortem.ActualNewCustomers != 1 {
		t.Fatalf("postmortem new customers=%d, want 1 (only 13800000001 is new)", postmortem.ActualNewCustomers)
	}
}

func TestCampaignPostmortemShareAttribution(t *testing.T) {
	s := newAnnouncementsTestService(t)
	actor := AuditActor{ID: 7, Type: "admin"}
	merchantID, _ := seedP2Merchant(t, s)
	now := beijingNow()
	start := now.AddDate(0, 0, -7).Format(beijingDateLayout)
	end := now.Format(beijingDateLayout)
	paidAt := func(daysAgo int) *time.Time {
		when := now.AddDate(0, 0, -daysAgo)
		return &when
	}
	createOrder := func(order model.Order) model.Order {
		t.Helper()
		if err := s.db.Create(&order).Error; err != nil {
			t.Fatalf("seed order %s: %v", order.OrderNo, err)
		}
		return order
	}
	// Source order the campaign was created from: carries the share code in
	// this fixture but must not count as its own conversion.
	source := createOrder(model.Order{
		OrderNo: "P2-SHARE-SOURCE", OrderType: "store_order", MerchantID: &merchantID,
		CustomerPhone: "13800000001", TotalAmount: 4000, PaidAt: paidAt(3), ShareCode: "P2-SHARE-CODE",
	})
	campaign := model.ShareCampaign{
		MerchantID: merchantID, StoreID: 1, OrderID: &source.ID,
		ShareCode: "P2-SHARE-CODE", CustomerPhone: source.CustomerPhone, Status: "active",
	}
	if err := s.db.Create(&campaign).Error; err != nil {
		t.Fatalf("create share campaign: %v", err)
	}
	coupons := []model.ReferralCoupon{
		{MerchantID: merchantID, StoreID: 1, ShareCampaignID: &campaign.ID, CouponNo: "P2-SHARE-CPN-1", OwnerPhone: "13800000003", Amount: 500, Status: "used"},
		{MerchantID: merchantID, StoreID: 1, ShareCampaignID: &campaign.ID, CouponNo: "P2-SHARE-CPN-2", OwnerPhone: "13800000002", Amount: 500, Status: "used"},
	}
	for i := range coupons {
		if err := s.db.Create(&coupons[i]).Error; err != nil {
			t.Fatalf("seed coupon %s: %v", coupons[i].CouponNo, err)
		}
	}
	createOrder(model.Order{ // conversion through the share link, new customer
		OrderNo: "P2-SHARE-1", OrderType: "store_order", MerchantID: &merchantID,
		CustomerPhone: "13800000002", TotalAmount: 5000, PaidAt: paidAt(2), ShareCode: "P2-SHARE-CODE",
	})
	createOrder(model.Order{ // spent a coupon issued by the campaign; traded before the period
		OrderNo: "P2-SHARE-2", OrderType: "store_order", MerchantID: &merchantID,
		CustomerPhone: "13800000003", TotalAmount: 6000, PaidAt: paidAt(1), CouponID: &coupons[0].ID,
	})
	createOrder(model.Order{ // both share code and campaign coupon: count once
		OrderNo: "P2-SHARE-3", OrderType: "store_order", MerchantID: &merchantID,
		CustomerPhone: "13800000002", TotalAmount: 7000, PaidAt: paidAt(1),
		ShareCode: "P2-SHARE-CODE", CouponID: &coupons[1].ID,
	})
	createOrder(model.Order{ // unattributable paid order: excluded
		OrderNo: "P2-SHARE-4", OrderType: "store_order", MerchantID: &merchantID,
		CustomerPhone: "13800000004", TotalAmount: 9000, PaidAt: paidAt(1),
	})
	createOrder(model.Order{ // prior trade makes 13800000003 not new
		OrderNo: "P2-SHARE-0", OrderType: "store_order", MerchantID: &merchantID,
		CustomerPhone: "13800000003", TotalAmount: 1000, PaidAt: paidAt(30),
	})

	postmortem, err := s.CreateCampaignPostmortem(merchantID, dto.CreateCampaignPostmortemRequest{
		CampaignType: "share_campaign", CampaignID: campaign.ID,
		PeriodStart: start, PeriodEnd: end, Conclusion: "分享归因口径验证。",
	}, actor)
	if err != nil {
		t.Fatalf("create share postmortem: %v", err)
	}
	if postmortem.ActualOrders != 3 || postmortem.ActualAmountCents != 18000 {
		t.Fatalf("share actuals orders=%d amount=%d, want 3/18000 (source and unattributable excluded, both-path order counted once)",
			postmortem.ActualOrders, postmortem.ActualAmountCents)
	}
	if postmortem.ActualNewCustomers != 1 {
		t.Fatalf("share new customers=%d, want 1 (only 13800000002)", postmortem.ActualNewCustomers)
	}
}

func TestSuggestionExecutionTracking(t *testing.T) {
	s := newAnnouncementsTestService(t)
	actor := AuditActor{ID: 7, Type: "admin"}
	merchantID, _ := seedP2Merchant(t, s)

	recorded, err := s.RecordAISuggestionExecution(merchantID, dto.RecordAISuggestionExecutionRequest{
		Source: "daily_summary", Title: "上架新品", ContentSnapshot: "建议上架一款低价引流菜。",
	}, actor)
	if err != nil {
		t.Fatalf("record suggestion: %v", err)
	}
	if recorded.Status != model.SuggestionExecutionPending {
		t.Fatalf("new suggestion status=%q", recorded.Status)
	}
	if _, err := s.UpdateAISuggestionExecution(recorded.ID, dto.UpdateAISuggestionExecutionRequest{Status: "executed"}, actor); err == nil {
		t.Fatal("pending suggestion must not jump straight to executed")
	}
	adopted, err := s.UpdateAISuggestionExecution(recorded.ID, dto.UpdateAISuggestionExecutionRequest{Status: "adopted"}, actor)
	if err != nil {
		t.Fatalf("adopt suggestion: %v", err)
	}
	if adopted.Status != model.SuggestionExecutionAdopted {
		t.Fatalf("adopted status=%q", adopted.Status)
	}
	executed, err := s.UpdateAISuggestionExecution(recorded.ID, dto.UpdateAISuggestionExecutionRequest{
		Status: "executed", EffectNote: "上架后三天多卖 20 单。",
	}, actor)
	if err != nil {
		t.Fatalf("execute suggestion: %v", err)
	}
	if executed.Status != model.SuggestionExecutionExecuted || executed.ExecutedAt == nil || executed.EffectNote == "" {
		t.Fatalf("executed suggestion=%+v", executed)
	}
	if _, err := s.UpdateAISuggestionExecution(recorded.ID, dto.UpdateAISuggestionExecutionRequest{Status: "ignored"}, actor); err == nil {
		t.Fatal("executed suggestion is terminal")
	}
}

func TestSuggestionVisibilityReviewAndStates(t *testing.T) {
	s := newAnnouncementsTestService(t)
	actor := AuditActor{ID: 7, Type: "admin"}
	merchantID, _ := seedP2Merchant(t, s)
	rec, err := s.RecordAISuggestionExecution(merchantID, dto.RecordAISuggestionExecutionRequest{
		Source: "ai_diagnosis", Title: "诊断建议", ContentSnapshot: "内容",
		EvidenceSnapshot: "系统记录：近30天订单 3 单", EvidencePeriod: "近30天", InternalNote: "内部备注",
	}, actor)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Visibility != model.SuggestionVisibilityInternalPendingReview {
		t.Fatalf("platform diagnosis must default internal pending review: %q", rec.Visibility)
	}
	rows, err := s.ListMerchantSuggestionExecutions(merchantID, "", 20, 0)
	if err != nil || len(rows) != 0 {
		t.Fatalf("pending review must not reach merchant: %v %d", err, len(rows))
	}
	pub, err := s.UpdateAISuggestionExecution(rec.ID, dto.UpdateAISuggestionExecutionRequest{Status: "pending", Visibility: "merchant_visible"}, actor)
	if err != nil || pub.PublishedAt == nil || pub.PublishedBy != 7 {
		t.Fatalf("publish: %+v %v", pub, err)
	}
	rows, _ = s.ListMerchantSuggestionExecutions(merchantID, "", 20, 0)
	if len(rows) != 1 || rows[0].InternalNote != "" || rows[0].EvidenceSnapshot == "" {
		t.Fatalf("merchant rows must strip internal note keep evidence: %+v", rows)
	}
	for _, st := range []string{"adopted", "in_progress", "completed"} {
		rec, err = s.UpdateAISuggestionExecution(rec.ID, dto.UpdateAISuggestionExecutionRequest{Status: st, MerchantFeedback: "已跟进"}, actor)
		if err != nil {
			t.Fatalf("%s: %v", st, err)
		}
	}
	if rec.CompletedAt == nil || rec.AdoptedAt == nil || rec.ExecutedAt == nil || rec.MerchantFeedback == "" {
		t.Fatalf("timestamps/feedback: %+v", rec)
	}
	rec2, _ := s.RecordAISuggestionExecution(merchantID, dto.RecordAISuggestionExecutionRequest{Source: "ai_diagnosis", Title: "另一条", Visibility: "merchant_visible"}, actor)
	if _, err := s.UpdateAISuggestionExecution(rec2.ID, dto.UpdateAISuggestionExecutionRequest{Status: "rejected"}, actor); err != nil {
		t.Fatalf("reject: %v", err)
	}
}

func TestGroupBuyManualRedemption(t *testing.T) {
	s := newAnnouncementsTestService(t)
	actor := AuditActor{ID: 7, Type: "admin"}
	merchantID, _ := seedP2Merchant(t, s)
	now := beijingNow()
	link := model.MerchantGroupBuyLink{MerchantID: merchantID, Channel: "douyin", DestinationURL: "https://example.invalid/douyin", Code: "P2-LINK-1"}
	if err := s.db.Create(&link).Error; err != nil {
		t.Fatalf("create synthetic group buy link: %v", err)
	}

	if _, err := s.CreateGroupBuyManualRedemption(merchantID, dto.CreateGroupBuyManualRedemptionRequest{
		LinkID: link.ID, RedemptionDate: now.AddDate(0, 0, 1).Format(beijingDateLayout),
		RedemptionCount: 3, RedemptionAmountCents: 15000,
	}, actor); err == nil {
		t.Fatal("future redemption date must be refused")
	}
	if _, err := s.CreateGroupBuyManualRedemption(merchantID, dto.CreateGroupBuyManualRedemptionRequest{
		LinkID: link.ID + 999, RedemptionDate: now.Format(beijingDateLayout),
		RedemptionCount: 3, RedemptionAmountCents: 15000,
	}, actor); err == nil {
		t.Fatal("redemption for another merchant's link must be refused")
	}
	first, err := s.CreateGroupBuyManualRedemption(merchantID, dto.CreateGroupBuyManualRedemptionRequest{
		LinkID: link.ID, RedemptionDate: now.Format(beijingDateLayout),
		RedemptionCount: 3, RedemptionAmountCents: 15000, Note: "来客核销",
	}, actor)
	if err != nil {
		t.Fatalf("create manual redemption: %v", err)
	}
	if first.RedemptionCount != 3 {
		t.Fatalf("redemption count=%d", first.RedemptionCount)
	}
	if _, err := s.CreateGroupBuyManualRedemption(merchantID, dto.CreateGroupBuyManualRedemptionRequest{
		LinkID: link.ID, RedemptionDate: now.AddDate(0, 0, -1).Format(beijingDateLayout),
		RedemptionCount: 2, RedemptionAmountCents: 9000,
	}, actor); err != nil {
		t.Fatalf("create second manual redemption: %v", err)
	}
	list, err := s.ListGroupBuyManualRedemptions(merchantID, link.ID, 10, 0)
	if err != nil {
		t.Fatalf("list manual redemptions: %v", err)
	}
	if len(list.Rows) != 2 || list.TotalCount != 5 || list.TotalAmountCents != 24000 {
		t.Fatalf("redemption list rows=%d total=%d amount=%d, want 2/5/24000", len(list.Rows), list.TotalCount, list.TotalAmountCents)
	}
	if list.SourceNote == "" {
		t.Fatal("redemption list must carry the manual-source note")
	}
}
