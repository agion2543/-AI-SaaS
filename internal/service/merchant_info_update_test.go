package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"go-web-gin-health/internal/dto"
	"go-web-gin-health/internal/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Batch 1-1 B (service layer): status/subscription guard for UpdateInfo.
func TestUpdateInfoStatusGuard(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+uuid.NewString()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.Merchant{}); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(24 * time.Hour)
	past := time.Now().Add(-time.Hour)
	cases := []struct {
		name    string
		seed    model.Merchant
		wantErr bool
	}{
		{"pending", model.Merchant{Name: "待审一", ContactPhone: "13900002001", Status: "pending"}, false},
		{"active paid", model.Merchant{Name: "付费一", ContactPhone: "13900002002", Status: "active", SubscriptionStatus: "active", SubscriptionExpireAt: &future}, false},
		{"active basic free", model.Merchant{Name: "基础一", ContactPhone: "13900002003", Status: "active", SubscriptionStatus: model.MerchantSubscriptionStatusFree}, false},
		{"active expired", model.Merchant{Name: "到期一", ContactPhone: "13900002004", Status: "active", SubscriptionStatus: "active", SubscriptionExpireAt: &past}, true},
		{"active paused", model.Merchant{Name: "暂停一", ContactPhone: "13900002005", Status: "active", SubscriptionStatus: "paused"}, true},
		{"suspended", model.Merchant{Name: "禁用一", ContactPhone: "13900002006", Status: "suspended"}, true},
		{"unknown status", model.Merchant{Name: "未知一", ContactPhone: "13900002007", Status: "archived"}, true},
	}
	svc := NewMerchantService(nil, db)
	for _, tc := range cases {
		seed := tc.seed
		if err := db.Create(&seed).Error; err != nil {
			t.Fatal(err)
		}
		_, err := svc.UpdateInfo(seed.ID, dto.UpdateMerchantInfoRequest{
			Name: seed.Name + "改", ContactPhone: "13900002111", ContactEmail: "a@example.com",
		})
		if tc.wantErr && err == nil {
			t.Errorf("%s: UpdateInfo unexpectedly succeeded", tc.name)
		}
		if !tc.wantErr && err != nil {
			t.Errorf("%s: UpdateInfo err=%v", tc.name, err)
		}
		var got model.Merchant
		if err := db.First(&got, seed.ID).Error; err != nil {
			t.Fatal(err)
		}
		if tc.wantErr && got.Name != seed.Name {
			t.Errorf("%s: rejected update mutated row to %q", tc.name, got.Name)
		}
		if !tc.wantErr && (got.Name != seed.Name+"改" || got.Status != seed.Status) {
			t.Errorf("%s: update not saved or status changed: %+v", tc.name, got)
		}
	}
}
