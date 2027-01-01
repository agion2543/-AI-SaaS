//go:build cgo

package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

func TestExperienceSummaryClosedLoop(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "summary.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.ExperienceShareConfig{}, &model.ExperienceShareEvent{}, &model.ExperienceFeedback{}, &model.ReferralCoupon{}); err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Asia/Shanghai")
	now := time.Now().In(loc)
	yesterday := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, loc).AddDate(0, 0, -1)
	db.Create(&model.ExperienceShareConfig{StoreID: 3, MerchantID: 7, Enabled: true})
	for _, e := range []model.ExperienceShareEvent{
		{MerchantID: 7, StoreID: 3, EventType: "entry_viewed"},
		{MerchantID: 7, StoreID: 3, EventType: "order_platform_clicked"},
		{MerchantID: 7, StoreID: 3, EventType: "coupon_claimed"},
		{MerchantID: 8, StoreID: 3, EventType: "entry_viewed"},
	} {
		e.CreatedAt = yesterday
		db.Create(&e)
	}
	db.Create(&model.ExperienceFeedback{MerchantID: 7, StoreID: 3, Category: "taste", Content: "x", Status: "pending"})
	validTo := now.AddDate(0, 0, 7)
	db.Create(&model.ReferralCoupon{MerchantID: 7, StoreID: 3, CouponNo: "C1", ChannelSource: "experience_share", Status: "unused", ValidTo: &validTo})

	ctl := NewExperienceShareController(db)
	router := gin.New()
	// Staff may read the summary (read-only feedback / redeem scope).
	router.Use(func(c *gin.Context) { c.Set("merchant_id", uint(7)); c.Set("role", "merchant_staff") })
	router.GET("/summary", ctl.Summary)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/summary", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("summary: %d %s", w.Code, w.Body.String())
	}
	var resp struct {
		Data struct {
			Enabled         bool             `json:"enabled"`
			Yesterday       map[string]int64 `json:"yesterday"`
			PendingFeedback int64            `json:"pending_feedback"`
			PendingCoupons  int64            `json:"pending_coupons"`
			Caliber         string           `json:"caliber"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	d := resp.Data
	if !d.Enabled || d.Yesterday["entry_viewed"] != 1 || d.Yesterday["platform_clicked"] != 1 || d.Yesterday["coupon_claimed"] != 1 {
		t.Fatalf("yesterday counts: %+v", d)
	}
	if d.PendingFeedback != 1 || d.PendingCoupons != 1 {
		t.Fatalf("pending: %+v", d)
	}
}
