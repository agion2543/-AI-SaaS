package service

import (
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

func TestMerchantNotificationsAggregatesAndStaffScope(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.Announcement{}, &model.SupportTicket{}); err != nil {
		t.Fatal(err)
	}
	merchant, _, _, _ := createSyntheticStoreOrder(t, db, "NOTICE-ORDER", "received", 1000, nil)
	now := time.Now()
	if err := db.Create(&model.Announcement{Type: "system_update", Title: "系统更新", Body: "内容", Status: "published", PublishedAt: &now, CreatedBy: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.SupportTicket{MerchantID: merchant.ID, Title: "问题", Content: "内容", Category: "other", Status: "resolved", Reply: "已处理"}).Error; err != nil {
		t.Fatal(err)
	}
	svc := &MerchantService{db: db}
	owner, err := svc.MerchantNotifications(merchant.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, item := range owner.Items {
		kinds[item.Kind] = true
	}
	for _, kind := range []string{"announcement", "order", "ticket", "subscription"} {
		if !kinds[kind] {
			t.Fatalf("owner missing %s: %+v", kind, owner.Items)
		}
	}
	staff, err := svc.MerchantNotifications(merchant.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range staff.Items {
		if item.Kind == "ticket" || item.Kind == "subscription" {
			t.Fatalf("staff leaked %s", item.Kind)
		}
	}
	if len(staff.Items) != 2 {
		t.Fatalf("staff items=%+v", staff.Items)
	}
}
