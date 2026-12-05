package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"go-web-gin-health/internal/model"
)

func couponLockChannelFixture(t *testing.T) (*ShareService, model.Merchant, model.Store) {
	t.Helper()
	db := shareReportScopeTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatalf("migrate audit logs: %v", err)
	}
	expiry := time.Now().Add(30 * 24 * time.Hour)
	merchant := model.Merchant{Name: "合成券锁定商家", Status: "active", SubscriptionStatus: "active", SubscriptionExpireAt: &expiry}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "合成券锁定门店", Status: "active", IsOpen: true}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	return NewShareService(db), merchant, store
}

func reloadCoupon(t *testing.T, svc *ShareService, id uint) model.ReferralCoupon {
	t.Helper()
	var coupon model.ReferralCoupon
	if err := svc.db.First(&coupon, id).Error; err != nil {
		t.Fatal(err)
	}
	return coupon
}

func TestCouponLockReleaseAndConsumeLifecycle(t *testing.T) {
	svc, merchant, store := couponLockChannelFixture(t)
	issued, err := svc.IssueMerchantCoupon(merchant.ID, IssueMerchantCouponRequest{
		StoreID: store.ID, OwnerPhone: "13800000111", Title: "桌码券", AmountCents: 500,
		ThresholdCents: 2000, ValidDays: 7, ChannelSource: CouponChannelTableCode,
	})
	if err != nil {
		t.Fatalf("issue table-code coupon: %v", err)
	}
	if issued.ChannelSource != CouponChannelTableCode || issued.Status != "unused" {
		t.Fatalf("issued coupon = %+v", issued)
	}
	orderA := &model.Order{BaseModel: model.BaseModel{ID: 101}, CouponID: &issued.ID}
	orderB := &model.Order{BaseModel: model.BaseModel{ID: 102}, CouponID: &issued.ID}
	if err := svc.LockCouponForOrder(issued.ID, orderA.ID); err != nil {
		t.Fatalf("lock coupon: %v", err)
	}
	if err := svc.LockCouponForOrder(issued.ID, orderA.ID); err != nil {
		t.Fatalf("same-order relock must be idempotent: %v", err)
	}
	if err := svc.LockCouponForOrder(issued.ID, orderB.ID); err == nil || !strings.Contains(err.Error(), "未付款订单占用") {
		t.Fatalf("second unpaid order lock err = %v, want occupied message", err)
	}
	if _, _, err := svc.ValidateCouponForOrder(store.ID, issued.OwnerPhone, issued.CouponNo, 3000); err == nil || !strings.Contains(err.Error(), "未付款订单占用") {
		t.Fatalf("validate locked coupon err = %v", err)
	}
	if _, err := svc.RedeemMerchantCoupon(merchant.ID, issued.ID, ""); err == nil || !strings.Contains(err.Error(), "未付款订单占用") {
		t.Fatalf("redeem locked coupon err = %v", err)
	}
	if _, err := svc.VoidMerchantCoupon(merchant.ID, issued.ID, ""); err == nil || !strings.Contains(err.Error(), "未付款订单占用") {
		t.Fatalf("void locked coupon err = %v", err)
	}
	if err := svc.ConsumeCouponForOrder(orderB); err == nil || !strings.Contains(err.Error(), "另一笔未付款订单占用") {
		t.Fatalf("consume by other order err = %v", err)
	}
	// Cancellation/expiry release: only the holding order can release.
	if err := svc.ReleaseCouponForOrder(orderB); err != nil {
		t.Fatal(err)
	}
	if got := reloadCoupon(t, svc, issued.ID); got.Status != "locked" {
		t.Fatalf("non-holder release changed coupon: %+v", got)
	}
	if err := svc.ReleaseCouponForOrder(orderA); err != nil {
		t.Fatal(err)
	}
	if got := reloadCoupon(t, svc, issued.ID); got.Status != "unused" || got.LockedOrderID != nil || got.LockedAt != nil {
		t.Fatalf("released coupon = %+v", got)
	}
	if err := svc.LockCouponForOrder(issued.ID, orderB.ID); err != nil {
		t.Fatalf("relock after release: %v", err)
	}
	if err := svc.ConsumeCouponForOrder(orderB); err != nil {
		t.Fatalf("consume matching locked coupon: %v", err)
	}
	if got := reloadCoupon(t, svc, issued.ID); got.Status != "used" || got.UsedAt == nil || got.LockedOrderID != nil {
		t.Fatalf("consumed coupon = %+v", got)
	}
	if err := svc.LockCouponForOrder(issued.ID, orderA.ID); err == nil || !strings.Contains(err.Error(), "已被核销") {
		t.Fatalf("lock used coupon err = %v", err)
	}
}

func TestCouponReleaseAfterValidityEndsExpires(t *testing.T) {
	svc, merchant, store := couponLockChannelFixture(t)
	past := time.Now().Add(-time.Hour)
	coupon := model.ReferralCoupon{
		MerchantID: merchant.ID, StoreID: store.ID, CouponNo: "SYNTHETIC-LOCK-EXPIRED",
		OwnerPhone: "13800000222", Amount: 300, Status: "unused", ChannelSource: CouponChannelManual, ValidTo: &past,
	}
	if err := svc.db.Create(&coupon).Error; err != nil {
		t.Fatal(err)
	}
	order := &model.Order{BaseModel: model.BaseModel{ID: 201}, CouponID: &coupon.ID}
	if err := svc.LockCouponForOrder(coupon.ID, order.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.ReleaseCouponForOrder(order); err != nil {
		t.Fatal(err)
	}
	if got := reloadCoupon(t, svc, coupon.ID); got.Status != "expired" || got.LockedOrderID != nil {
		t.Fatalf("coupon expired while locked = %+v", got)
	}
}

func TestCouponChannelStatsReviewByChannel(t *testing.T) {
	svc, merchant, store := couponLockChannelFixture(t)
	campaign := model.ShareCampaign{MerchantID: merchant.ID, StoreID: store.ID, ShareCode: "SYNTHETIC-POSTER", Status: "active"}
	if err := svc.db.Create(&campaign).Error; err != nil {
		t.Fatal(err)
	}
	paidAt := time.Now()
	coupons := []model.ReferralCoupon{
		// Legacy poster row: column still carries the manual default.
		{MerchantID: merchant.ID, StoreID: store.ID, ShareCampaignID: &campaign.ID, CouponNo: "SYNTHETIC-CH-POSTER", OwnerPhone: "13800000301", Amount: 500, Status: "used", ChannelSource: CouponChannelManual},
		// Legacy targeted row identified by segment owner type.
		{MerchantID: merchant.ID, StoreID: store.ID, CouponNo: "SYNTHETIC-CH-TARGETED", OwnerPhone: "13800000302", OwnerType: "segment_dormant_31_60", Amount: 800, Status: "used", ChannelSource: CouponChannelManual},
		{MerchantID: merchant.ID, StoreID: store.ID, CouponNo: "SYNTHETIC-CH-TABLE", OwnerPhone: "13800000303", Amount: 300, Status: "locked", ChannelSource: CouponChannelTableCode},
		{MerchantID: merchant.ID, StoreID: store.ID, CouponNo: "SYNTHETIC-CH-MANUAL", OwnerPhone: "13800000304", Amount: 200, Status: "unused", ChannelSource: CouponChannelManual},
	}
	for i := range coupons {
		if err := svc.db.Create(&coupons[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	orders := []model.Order{
		{OrderNo: "SYNTHETIC-CH-ORDER-POSTER", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID, CouponID: &coupons[0].ID, Amount: 4000, TotalAmount: 3500, DiscountAmount: 500, Status: "completed", PaidAt: &paidAt},
		{OrderNo: "SYNTHETIC-CH-ORDER-TARGETED", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID, CouponID: &coupons[1].ID, Amount: 6000, TotalAmount: 5200, DiscountAmount: 800, Status: "completed", PaidAt: &paidAt},
		// Unpaid table-code order must not count as received.
		{OrderNo: "SYNTHETIC-CH-ORDER-TABLE", OrderType: "store_order", MerchantID: &merchant.ID, StoreID: &store.ID, CouponID: &coupons[2].ID, Amount: 3000, TotalAmount: 2700, DiscountAmount: 300, Status: "pending"},
	}
	for i := range orders {
		if err := svc.db.Create(&orders[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	stats, _, _, err := svc.StatsByMerchant(merchant.ID, ShareStatsParams{})
	if err != nil {
		t.Fatal(err)
	}
	if stats.LockedCouponCount != 1 || !strings.Contains(stats.ChannelSourceNote, "系统记录") {
		t.Fatalf("share stats = %+v", stats)
	}
	byChannel := map[string]CouponChannelStats{}
	for _, row := range stats.Channels {
		byChannel[row.Channel] = row
		if row.Source != EvidenceSystemRecorded {
			t.Fatalf("channel %s source = %q, want system-recorded", row.Channel, row.Source)
		}
	}
	if got := byChannel[CouponChannelPoster]; got.IssuedCount != 1 || got.RedeemedCount != 1 || got.OrderCount != 1 || got.OrderAmountCents != 3500 || got.DiscountCents != 500 || got.Label != "海报" {
		t.Fatalf("poster channel stats = %+v", got)
	}
	if got := byChannel[CouponChannelTargeted]; got.IssuedCount != 1 || got.RedeemedCount != 1 || got.OrderAmountCents != 5200 || got.Label != "定向" {
		t.Fatalf("targeted channel stats = %+v", got)
	}
	if got := byChannel[CouponChannelTableCode]; got.IssuedCount != 1 || got.LockedCount != 1 || got.OrderCount != 0 || got.OrderAmountCents != 0 || got.Label != "桌码" {
		t.Fatalf("table-code channel stats = %+v", got)
	}
	if got := byChannel[CouponChannelManual]; got.IssuedCount != 1 || got.UnusedCount != 1 || got.Label != "手工" {
		t.Fatalf("manual channel stats = %+v", got)
	}
	manageStats, _, _, err := svc.ListMerchantCoupons(merchant.ID, CouponListParams{Status: "locked"})
	if err != nil {
		t.Fatal(err)
	}
	if manageStats.Locked != 1 || len(manageStats.Channels) != 4 {
		t.Fatalf("coupon manage stats = %+v", manageStats)
	}
	if _, err := svc.IssueMerchantCoupon(merchant.ID, IssueMerchantCouponRequest{
		StoreID: store.ID, OwnerPhone: "13800000309", AmountCents: 100, ValidDays: 1, ChannelSource: "douyin",
	}); err == nil || !strings.Contains(err.Error(), "桌码、海报、定向或手工") {
		t.Fatalf("invalid channel err = %v", err)
	}
}

func TestSensitiveReadAuditStoresSanitizedIPAndUserAgent(t *testing.T) {
	svc, merchant, _ := couponLockChannelFixture(t)
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/merchant/orders/1", nil)
	req.RemoteAddr = "192.0.2.9:54321"
	req.Header["User-Agent"] = []string{"synthetic-agent\r\nX-Injected: no"}
	ctx.Request = req
	ctx.Set("user_id", uint(7))
	ctx.Set("role", "merchant_admin")
	if err := NewAuditService(svc.db).RecordSensitiveRead(ctx, "merchant_order_detail_view", "order", 1, merchant.ID, "履约与售后查询"); err != nil {
		t.Fatal(err)
	}
	var log model.AuditLog
	if err := svc.db.First(&log).Error; err != nil {
		t.Fatal(err)
	}
	if log.IP != "192.0.2.9" || strings.ContainsAny(log.UserAgent, "\r\n") || log.ActorName != "" || log.TargetName != "" {
		t.Fatalf("sensitive-read audit not sanitized: %+v", log)
	}
	if sanitizeAuditIP("not-an-ip") != "" || sanitizeAuditIP(" 2001:db8::1 ") != "2001:db8::1" {
		t.Fatal("audit IP sanitizer must keep only real IP addresses")
	}
}
