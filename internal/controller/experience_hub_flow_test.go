//go:build cgo

package controller

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

func TestExperienceHubCouponFlow(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "hub.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE stores (id integer primary key, merchant_id integer, name text, address text, business_hours text)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO stores (id, merchant_id, name) VALUES (3, 7, '青禾小馆')").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.ExperienceShareConfig{}, &model.ExperienceShareEvent{}, &model.ReferralCoupon{}); err != nil {
		t.Fatal(err)
	}
	ctl := NewExperienceShareController(db)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("merchant_id", uint(7)); c.Set("role", "merchant_staff") })
	router.PUT("/config", func(c *gin.Context) { c.Set("role", "merchant_admin"); ctl.SaveConfig(c) })
	router.GET("/public/:storeId", ctl.PublicConfig)
	router.POST("/events/:storeId", ctl.PublicEvent)
	router.POST("/claim/:storeId", ctl.ClaimCoupon)
	router.PUT("/redeem", ctl.RedeemCoupon)
	do := func(method, path, body string) (int, map[string]interface{}) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		var response struct {
			Data map[string]interface{} `json:"data"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &response)
		return w.Code, response.Data
	}
	code, _ := do("PUT", "/config", `{"store_id":3,"enabled":true,"platforms":[],"entries":[{"key":"group_buy","url":"团购 https://example.com/deal 复制"},{"key":"wifi","text":"WiFi SQ-Guest 密码 88888888"},{"key":"wechat","image_url":"/uploads/qr.png"}],"coupon_enabled":true,"coupon_title":"到店立减券","coupon_amount":500,"coupon_threshold":3000,"coupon_valid_days":30}`)
	if code != http.StatusOK {
		t.Fatalf("save config: %d", code)
	}
	code, public := do("GET", "/public/3", "")
	if code != http.StatusOK || len(public["entries"].([]interface{})) != 3 || public["coupon_offer"] == nil {
		t.Fatalf("public hub: %d %+v", code, public)
	}
	if code, _ := do("POST", "/events/3", `{"type":"entry_clicked","platform":"group_buy"}`); code != http.StatusOK {
		t.Fatalf("entry event: %d", code)
	}
	if code, _ := do("POST", "/events/3", `{"type":"entry_clicked","platform":"member"}`); code == http.StatusOK {
		t.Fatal("unconfigured entry event accepted")
	}
	code, claimed := do("POST", "/claim/3", `{"phone":"13900000001"}`)
	if code != http.StatusOK || claimed["already_claimed"] != false {
		t.Fatalf("claim: %d %+v", code, claimed)
	}
	couponNo := claimed["coupon"].(map[string]interface{})["coupon_no"].(string)
	code, again := do("POST", "/claim/3", `{"phone":"13900000001"}`)
	if code != http.StatusOK || again["already_claimed"] != true || again["coupon"].(map[string]interface{})["coupon_no"] != couponNo {
		t.Fatalf("reclaim not idempotent: %d %+v", code, again)
	}
	if code, _ := do("POST", "/claim/3", `{"phone":"123"}`); code == http.StatusOK {
		t.Fatal("invalid phone accepted")
	}
	// Staff role (router default) may redeem manually.
	code, redeemed := do("PUT", "/redeem", `{"coupon_no":"`+couponNo+`"}`)
	if code != http.StatusOK || redeemed["coupon"].(map[string]interface{})["status"] != "used" {
		t.Fatalf("redeem: %d %+v", code, redeemed)
	}
	if code, _ := do("PUT", "/redeem", `{"coupon_no":"`+couponNo+`"}`); code == http.StatusOK {
		t.Fatal("double redeem accepted")
	}
	var events int64
	db.Model(&model.ExperienceShareEvent{}).Where("event_type IN ?", []string{"entry_clicked", "coupon_claimed", "coupon_redeemed"}).Count(&events)
	if events != 3 {
		t.Fatalf("events = %d, want 3", events)
	}
}

func TestValidateExperienceEntriesRejectsBad(t *testing.T) {
	if _, msg := validateExperienceEntries([]model.ExperienceEntry{{Key: "group_buy", URL: "没有链接"}}); msg == "" {
		t.Fatal("bad url accepted")
	}
	if _, msg := validateExperienceEntries([]model.ExperienceEntry{{Key: "unknown", URL: "https://example.com"}}); msg == "" {
		t.Fatal("unknown key accepted")
	}
	if _, _, _, _, msg := validateExperienceCouponOffer(true, "券", 0, 0, 30); msg == "" {
		t.Fatal("zero amount accepted")
	}
}

func TestExperienceFeedbackAndFunnelFlow(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "feedback.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE stores (id integer primary key, merchant_id integer, name text, address text, business_hours text)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO stores (id, merchant_id, name) VALUES (3, 7, '青禾小馆')").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.ExperienceShareConfig{}, &model.ExperienceShareEvent{}, &model.ExperienceFeedback{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ExperienceShareConfig{StoreID: 3, MerchantID: 7, Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	ctl := NewExperienceShareController(db)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("merchant_id", uint(7)); c.Set("role", "merchant_staff") })
	router.POST("/feedback/:storeId", ctl.SubmitFeedback)
	router.GET("/feedbacks", ctl.Feedbacks)
	router.PUT("/feedbacks/:id/status", func(c *gin.Context) {
		if c.Query("owner") == "1" {
			c.Set("role", "merchant_admin")
		}
		ctl.UpdateFeedbackStatus(c)
	})
	router.GET("/stats", func(c *gin.Context) { c.Set("role", "merchant_admin"); ctl.Stats(c) })
	do := func(method, path, body string) (int, map[string]interface{}) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		var response struct {
			Data map[string]interface{} `json:"data"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &response)
		return w.Code, response.Data
	}
	code, submitted := do("POST", "/feedback/3", `{"category":"taste","content":"面有点咸","phone":"13900000001","source":"table"}`)
	if code != http.StatusOK || submitted["submitted"] != true {
		t.Fatalf("submit feedback: %d %+v", code, submitted)
	}
	if code, _ := do("POST", "/feedback/3", `{"category":"bad","content":"x"}`); code == http.StatusOK {
		t.Fatal("bad category accepted")
	}
	if code, _ := do("POST", "/feedback/3", `{"category":"other","content":""}`); code == http.StatusOK {
		t.Fatal("empty content accepted")
	}
	if code, _ := do("POST", "/feedback/3", `{"category":"other","content":"x","phone":"123"}`); code == http.StatusOK {
		t.Fatal("bad phone accepted")
	}
	// Staff may read the list (read-only whitelist) with pending reminder count.
	code, list := do("GET", "/feedbacks?store_id=3", "")
	if code != http.StatusOK || list["pending_count"] != float64(1) || len(list["items"].([]interface{})) != 1 {
		t.Fatalf("feedback list: %d %+v", code, list)
	}
	id := int(list["items"].([]interface{})[0].(map[string]interface{})["id"].(float64))
	// Staff cannot change status; owner can.
	if code, _ := do("PUT", "/feedbacks/"+itoa(id)+"/status", `{"status":"resolved"}`); code != http.StatusForbidden {
		t.Fatalf("staff status change code = %d, want 403", code)
	}
	if code, _ := do("PUT", "/feedbacks/"+itoa(id)+"/status?owner=1", `{"status":"resolved","note":"已电话沟通"}`); code != http.StatusOK {
		t.Fatalf("owner resolve: %d", code)
	}
	_, list = do("GET", "/feedbacks?store_id=3&status=resolved", "")
	if list["pending_count"] != float64(0) || len(list["items"].([]interface{})) != 1 {
		t.Fatalf("resolved list: %+v", list)
	}
	// Funnel counts recorded actions incl. feedback, with source split.
	for _, event := range []model.ExperienceShareEvent{
		{MerchantID: 7, StoreID: 3, EventType: "entry_viewed"},
		{MerchantID: 7, StoreID: 3, EventType: "entry_clicked", Platform: "group_buy"},
		{MerchantID: 7, StoreID: 3, EventType: "order_entry_viewed"},
	} {
		if err := db.Create(&event).Error; err != nil {
			t.Fatal(err)
		}
	}
	code, stats := do("GET", "/stats?store_id=3", "")
	if code != http.StatusOK {
		t.Fatalf("stats: %d", code)
	}
	funnel := stats["funnel"].([]interface{})
	if len(funnel) != 7 || funnel[0].(map[string]interface{})["count"] != float64(2) ||
		funnel[6].(map[string]interface{})["count"] != float64(1) {
		t.Fatalf("funnel: %+v", funnel)
	}
	bySource := stats["funnel_by_source"].(map[string]interface{})
	if bySource["order"].([]interface{})[0].(map[string]interface{})["count"] != float64(1) {
		t.Fatalf("funnel by source: %+v", bySource)
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	digits := ""
	for v > 0 {
		digits = string(rune('0'+v%10)) + digits
		v /= 10
	}
	return digits
}
