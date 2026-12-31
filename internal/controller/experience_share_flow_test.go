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

func TestExperienceShareOrderFlow(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "experience.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE stores (id integer primary key, merchant_id integer, name text, address text, business_hours text)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO stores (id, merchant_id, name) VALUES (3, 7, '青禾小馆')").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.ExperienceShareConfig{}, &model.ExperienceShareEvent{},
		&model.ExperienceOrderConnection{}, &model.ExperienceExternalOrder{}); err != nil {
		t.Fatal(err)
	}
	ctl := NewExperienceShareController(db)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("merchant_id", uint(7)); c.Set("role", "merchant_admin") })
	router.PUT("/config", ctl.SaveConfig)
	router.PUT("/mapping", ctl.SaveOrderMapping)
	router.POST("/import", ctl.ImportOrder)
	router.GET("/order/:code", ctl.PublicOrder)
	router.GET("/public/:storeId", ctl.PublicConfig)
	router.POST("/events/:storeId", ctl.PublicEvent)
	router.GET("/stats", ctl.Stats)
	request := func(method, path, body string) map[string]interface{} {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		var response struct {
			Data map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response.Data
	}
	saved := request("PUT", "/config", `{"store_id":3,"enabled":true,"platforms":[{"key":"douyin","url":"https://example.com/store","link_type":"store"}],"logo_url":"https://example.com/logo.png","intro":"现磨咖啡","brand_color":"#7C2D12","order_entry_url":"点单链接 https://example.com/order 复制打开"}`)
	savedConfig := saved["config"].(map[string]interface{})
	if savedConfig["brand_color"] != "#7c2d12" || savedConfig["order_entry_url"] != "https://example.com/order" || savedConfig["intro"] != "现磨咖啡" {
		t.Fatalf("unexpected storefront fields: %+v", savedConfig)
	}
	publicConfig := request("GET", "/public/3", "")
	if publicConfig["logo_url"] != "https://example.com/logo.png" || publicConfig["brand_color"] != "#7c2d12" {
		t.Fatalf("unexpected public storefront: %+v", publicConfig)
	}
	request("PUT", "/mapping", `{"store_id":3,"mapping":{"provider":"POS","money_unit":"yuan","order_ref":"no","ordered_at":"time","total":"total","items":"items","item_name":"name","item_quantity":"qty","item_price":"price","item_amount":"amount"}}`)
	payload := `{"store_id":3,"order":{"no":"A1","time":"2026-12-29T12:30:00+08:00","total":38,"items":[{"name":"牛肉面","qty":2,"price":19,"amount":38}]}}`
	imported := request("POST", "/import", payload)
	order := imported["order"].(map[string]interface{})
	code := order["share_code"].(string)
	if imported["created"] != true || order["total_cents"] != float64(3800) {
		t.Fatalf("unexpected import: %+v", imported)
	}
	duplicate := request("POST", "/import", payload)
	if duplicate["created"] != false {
		t.Fatalf("duplicate not preserved: %+v", duplicate)
	}
	public := request("GET", "/order/"+code, "")
	if public["total_cents"] != float64(3800) || public["store_name"] != "青禾小馆" {
		t.Fatalf("unexpected share: %+v", public)
	}
	request("POST", "/events/3", `{"type":"platform_clicked","platform":"douyin"}`)
	stats := request("GET", "/stats?store_id=3", "")
	rows := stats["rows"].([]interface{})
	if len(rows) != 1 || rows[0].(map[string]interface{})["count"] != float64(1) {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}
