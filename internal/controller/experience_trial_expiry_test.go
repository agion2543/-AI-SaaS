//go:build cgo

package controller

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
)

// Expired independent 种草卡: customer sees thanks page only, events are
// rejected, merchant config is retained but cannot be changed.
func TestZhongcaokaTrialExpiryPausesShare(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "expiry.db")), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Merchant{}, &model.Store{}, &model.ExperienceShareConfig{}, &model.ExperienceShareEvent{}); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	merchant := model.Merchant{Name: "到期商家", Status: "active", SubscriptionPlan: model.MerchantZhongcaokaPlanName, SubscriptionStatus: model.MerchantSubscriptionStatusFree, SubscriptionExpireAt: &past}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	store := model.Store{MerchantID: merchant.ID, Name: "到期店", Status: "active", IsOpen: true}
	if err := db.Create(&store).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ExperienceShareConfig{StoreID: store.ID, MerchantID: merchant.ID, Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	ctl := NewExperienceShareController(db)
	router := gin.New()
	router.GET("/public/:storeId", ctl.PublicConfig)
	router.POST("/events/:storeId", ctl.PublicEvent)
	router.PUT("/config", func(c *gin.Context) {
		c.Set("merchant_id", merchant.ID)
		c.Set("role", "merchant_admin")
		ctl.SaveConfig(c)
	})
	id := strconv.FormatUint(uint64(store.ID), 10)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/public/"+id, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("public code=%d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Data map[string]interface{} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Data["paused"] != true || resp.Data["thanks_title"] != "谢谢惠顾" {
		t.Fatalf("want thanks page, got %v", resp.Data)
	}
	if _, leaked := resp.Data["platforms"]; leaked {
		t.Fatalf("paused page must not expose platforms: %v", resp.Data)
	}
	w = httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/events/"+id, bytes.NewBufferString(`{"type":"entry_viewed"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("event code=%d want 403", w.Code)
	}
	w = httptest.NewRecorder()
	req = httptest.NewRequest("PUT", "/config", bytes.NewBufferString(`{"store_id":`+id+`,"enabled":true,"platforms":[{"key":"douyin","url":"https://example.com/shop"}]}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("save code=%d want 403 body=%s", w.Code, w.Body.String())
	}
}
