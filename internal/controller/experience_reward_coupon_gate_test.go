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

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"go-web-gin-health/internal/model"
)

// Independent 种草卡 merchants must not use 商擎 coupon claim/redeem;
// 商擎 merchants keep the existing coupon loop (regression).
func TestExperienceCouponGateByProductLine(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "gate.db")), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Merchant{}, &model.Store{}, &model.ExperienceShareConfig{},
		&model.ExperienceShareEvent{}, &model.ReferralCoupon{}); err != nil {
		t.Fatal(err)
	}
	mk := func(name, plan string) (model.Merchant, model.Store) {
		merchant := model.Merchant{Name: name, Status: "active", SubscriptionPlan: plan, SubscriptionStatus: "active"}
		if err := db.Create(&merchant).Error; err != nil {
			t.Fatal(err)
		}
		store := model.Store{MerchantID: merchant.ID, Name: name + "店", Status: "active", IsOpen: true}
		if err := db.Create(&store).Error; err != nil {
			t.Fatal(err)
		}
		amount, threshold, days := int64(500), int64(0), 30
		title := "门店优惠券"
		if err := db.Create(&model.ExperienceShareConfig{
			StoreID: store.ID, MerchantID: merchant.ID, Enabled: true, CouponEnabled: true,
			CouponTitle: &title, CouponAmount: &amount, CouponThreshold: &threshold, CouponValidDays: &days,
		}).Error; err != nil {
			t.Fatal(err)
		}
		return merchant, store
	}
	standalone, standaloneStore := mk("独立商家", model.MerchantZhongcaokaPlanName)
	shangqing, shangqingStore := mk("商擎商家", "增长版")
	ctl := NewExperienceShareController(db)
	router := gin.New()
	router.POST("/claim/:storeId", ctl.ClaimCoupon)
	router.PUT("/redeem", func(c *gin.Context) {
		if c.Query("merchant") == "standalone" {
			c.Set("merchant_id", standalone.ID)
		} else {
			c.Set("merchant_id", shangqing.ID)
		}
		c.Set("role", "merchant_admin")
		ctl.RedeemCoupon(c)
	})
	call := func(method, path, body string) (int, map[string]interface{}) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		var resp struct {
			Data map[string]interface{} `json:"data"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		return w.Code, resp.Data
	}
	if code, _ := call("POST", "/claim/"+strconv.FormatUint(uint64(standaloneStore.ID), 10), `{"phone":"13800138000"}`); code != http.StatusForbidden {
		t.Fatalf("standalone coupon claim code=%d want 403", code)
	}
	code, data := call("POST", "/claim/"+strconv.FormatUint(uint64(shangqingStore.ID), 10), `{"phone":"13800138000"}`)
	if code != http.StatusOK {
		t.Fatalf("shangqing coupon claim code=%d data=%v", code, data)
	}
	couponNo := data["coupon"].(map[string]interface{})["coupon_no"].(string)
	if code, _ := call("PUT", "/redeem?merchant=standalone", `{"coupon_no":"`+couponNo+`"}`); code != http.StatusForbidden {
		t.Fatalf("standalone coupon redeem code=%d want 403", code)
	}
	if code, _ := call("PUT", "/redeem?merchant=shangqing", `{"coupon_no":"`+couponNo+`"}`); code != http.StatusOK {
		t.Fatalf("shangqing coupon redeem code=%d want 200", code)
	}
}
