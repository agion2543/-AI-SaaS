package service

import (
	"fmt"
	"testing"
	"time"

	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/repository"
)

func TestAdminUsersKeywordPhoneOracleAndLikeEscape(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	users := []model.User{
		{UUID: "synthetic-user-1", DisplayName: "百分%用户", Phone: "13800138000", Email: "percent@example.invalid", Status: "active"},
		{UUID: "synthetic-user-2", DisplayName: "普通用户", Phone: "13900139000", Email: "plain@example.invalid", Status: "active"},
		{UUID: "synthetic-user-3", DisplayName: "下划_线用户", Phone: "13700137000", Email: "under@example.invalid", Status: "active"},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatal(err)
	}
	admin := NewAdminService(nil, db)

	// Phone substring must not match without contact authorization.
	rows, total, err := admin.ListUsersFiltered(1, 10, repository.UserListFilter{Keyword: "00138"})
	if err != nil || total != 0 || len(rows) != 0 {
		t.Fatalf("phone keyword without contact view: total=%d rows=%v err=%v", total, rows, err)
	}
	rows, total, err = admin.ListUsersFiltered(1, 10, repository.UserListFilter{Keyword: "00138", IncludeContact: true})
	if err != nil || total != 1 || rows[0].Phone != "13800138000" {
		t.Fatalf("phone keyword with contact view: total=%d rows=%+v err=%v", total, rows, err)
	}
	// LIKE wildcards are literal.
	rows, total, err = admin.ListUsersFiltered(1, 10, repository.UserListFilter{Keyword: "%"})
	if err != nil || total != 1 || rows[0].DisplayName != "百分%用户" {
		t.Fatalf("%% keyword should match literally: total=%d rows=%+v err=%v", total, rows, err)
	}
	rows, total, err = admin.ListUsersFiltered(1, 10, repository.UserListFilter{Keyword: "_"})
	if err != nil || total != 1 || rows[0].DisplayName != "下划_线用户" {
		t.Fatalf("_ keyword should match literally: total=%d rows=%+v err=%v", total, rows, err)
	}
	// Sort by phone is not whitelisted: falls back to id desc.
	rows, _, err = admin.ListUsersFiltered(1, 10, repository.UserListFilter{SortBy: "phone", SortOrder: "asc"})
	if err != nil || len(rows) != 3 || rows[0].ID != users[2].ID {
		t.Fatalf("sort_by=phone must fall back to id desc: rows=%+v err=%v", rows, err)
	}
}

func TestAdminCustomersKeywordPhoneOracleSortAndLikeEscape(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	merchant := model.Merchant{Name: "百分%商家", Status: "active"}
	other := model.Merchant{Name: "普通商家", Status: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	earlier := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	later := earlier.Add(24 * time.Hour)
	profiles := []model.CustomerProfile{
		{MerchantID: merchant.ID, CustomerPhone: "13100131000", LastStoreName: "门店_甲", OrderCount: 1, TotalAmountCents: 100, LastOrderAt: &earlier, LastStatus: "completed"},
		{MerchantID: other.ID, CustomerPhone: "13900139000", LastStoreName: "门店乙", OrderCount: 1, TotalAmountCents: 100, LastOrderAt: &later, LastStatus: "completed"},
	}
	if err := db.Create(&profiles).Error; err != nil {
		t.Fatal(err)
	}
	admin := NewAdminService(nil, db)

	rows, total, err := admin.ListCustomerProfiles(1, 10, CustomerProfileFilter{Keyword: "00131"})
	if err != nil || total != 0 || len(rows) != 0 {
		t.Fatalf("customer phone keyword without contact view: total=%d rows=%+v err=%v", total, rows, err)
	}
	rows, total, err = admin.ListCustomerProfiles(1, 10, CustomerProfileFilter{Keyword: "00131", IncludeContact: true})
	if err != nil || total != 1 || rows[0].CustomerPhone != "13100131000" {
		t.Fatalf("customer phone keyword with contact view: total=%d rows=%+v err=%v", total, rows, err)
	}
	// Merchant/store name search still works, wildcards literal.
	rows, total, err = admin.ListCustomerProfiles(1, 10, CustomerProfileFilter{Keyword: "%"})
	if err != nil || total != 1 || rows[0].MerchantID != merchant.ID {
		t.Fatalf("%% keyword should match merchant literally: total=%d rows=%+v err=%v", total, rows, err)
	}
	rows, total, err = admin.ListCustomerProfiles(1, 10, CustomerProfileFilter{Keyword: "_"})
	if err != nil || total != 1 || rows[0].MerchantID != merchant.ID {
		t.Fatalf("_ keyword should match store literally: total=%d rows=%+v err=%v", total, rows, err)
	}
	// Sort by phone without contact view falls back to last_order_at desc
	// (later profile first), not phone asc (131... first).
	rows, _, err = admin.ListCustomerProfiles(1, 10, CustomerProfileFilter{SortBy: "customer_phone", SortOrder: "asc"})
	if err != nil || len(rows) != 2 || rows[0].CustomerPhone != "13900139000" {
		t.Fatalf("phone sort without contact view must not order by phone: rows=%+v err=%v", rows, err)
	}
	rows, _, err = admin.ListCustomerProfiles(1, 10, CustomerProfileFilter{SortBy: "customer_phone", SortOrder: "asc", IncludeContact: true})
	if err != nil || len(rows) != 2 || rows[0].CustomerPhone != "13100131000" {
		t.Fatalf("phone sort with contact view should order by phone: rows=%+v err=%v", rows, err)
	}
}

func TestManualRefundSplitCumulativeTriggersReview(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	paidAt := time.Now().UTC()
	merchant, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-SPLIT-MANUAL-001", "accepted", 200000, &paidAt)
	order.PaymentChannel = "merchant_qr"
	order.TransactionNo = fmt.Sprintf("manual-%s-%d", order.OrderNo, paidAt.Unix())
	if err := db.Save(&order).Error; err != nil {
		t.Fatal(err)
	}
	orderService := NewOrderService(db)
	// Each piece is below the 100000 default threshold; cumulative crosses it.
	_, record, pending, err := orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID,
		dto.RefundOrderRequest{Amount: 60000, Reason: "拆分第一笔"}, 42, "merchant")
	if err != nil || pending || record.Status != "success" {
		t.Fatalf("first split piece: pending=%v record=%+v err=%v", pending, record, err)
	}
	_, record, pending, err = orderService.RecordManualRefundMerchantOrder(merchant.ID, order.ID,
		dto.RefundOrderRequest{Amount: 60000, Reason: "拆分第二笔"}, 42, "merchant")
	if err != nil || !pending || record.Status != "pending_review" {
		t.Fatalf("second split piece must trigger cumulative review: pending=%v record=%+v err=%v", pending, record, err)
	}
}

func TestGatewayRefundSplitCumulativeTriggersReview(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	paidAt := time.Now().UTC()
	merchant, _, _, order := createSyntheticStoreOrder(t, db, "SYNTHETIC-SPLIT-GATEWAY-001", "accepted", 200000, &paidAt)
	order.TransactionNo = "synthetic-paid-transaction"
	if err := db.Save(&order).Error; err != nil {
		t.Fatal(err)
	}
	providerCalls := 0
	orderService := NewOrderService(db, newLocalAlipayRefundService(t, &providerCalls))
	if _, pending, err := orderService.RefundMerchantOrder(merchant.ID, order.ID,
		dto.RefundOrderRequest{Amount: 60000, Reason: "拆分第一笔"}, 42, "merchant"); err != nil || pending {
		t.Fatalf("first split piece: pending=%v err=%v", pending, err)
	}
	if providerCalls != 1 {
		t.Fatalf("first piece should dispatch once, calls=%d", providerCalls)
	}
	if _, pending, err := orderService.RefundMerchantOrder(merchant.ID, order.ID,
		dto.RefundOrderRequest{Amount: 60000, Reason: "拆分第二笔"}, 42, "merchant"); err != nil || !pending {
		t.Fatalf("second split piece must trigger cumulative review: pending=%v err=%v", pending, err)
	}
	if providerCalls != 1 {
		t.Fatalf("cumulative-review piece must not dispatch, calls=%d", providerCalls)
	}
}

func TestAuditMarkReviewedProhibitsSelfReview(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	logs := []model.AuditLog{
		{ActorID: 41, ActorType: "admin", Action: "synthetic_a", ReviewStatus: "pending"},
		{ActorID: 52, ActorType: "super_admin", Action: "synthetic_b", ReviewStatus: "pending"},
		{ActorID: 41, ActorType: "merchant", Action: "synthetic_c", ReviewStatus: "pending"},
	}
	if err := db.Create(&logs).Error; err != nil {
		t.Fatal(err)
	}
	service := NewAuditService(db)
	if _, err := service.MarkReviewed(logs[0].ID, 41, ""); err == nil {
		t.Fatal("admin self-review must be prohibited")
	}
	if _, err := service.MarkReviewed(logs[1].ID, 52, ""); err == nil {
		t.Fatal("super-admin self-review must be prohibited")
	}
	var stored model.AuditLog
	if err := db.First(&stored, logs[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.ReviewStatus != "pending" || stored.ReviewedBy != nil {
		t.Fatalf("self-review attempt changed log: %+v", stored)
	}
	// Another admin can review; a merchant actor id does not collide with
	// the admin id space.
	if _, err := service.MarkReviewed(logs[0].ID, 42, ""); err != nil {
		t.Fatalf("other admin review: %v", err)
	}
	if _, err := service.MarkReviewed(logs[2].ID, 41, ""); err != nil {
		t.Fatalf("merchant-actor log reviewed by admin with same numeric id: %v", err)
	}
}
