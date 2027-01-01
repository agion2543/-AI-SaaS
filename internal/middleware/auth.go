package middleware

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/utils"
)

// Basic-free merchants may operate one store. Anything not listed here is a
// growth feature (customers, promotions/coupons, AI/ops, share, group-buy,
// deep finance/settlements and campaign tooling) and is denied by default.
var basicFreeMerchantRoutes = map[string]struct{}{
	"GET /store-tables/:storeId":                   {},
	"PUT /store-tables/:storeId":                   {},
	"GET /store-tables/:storeId/board":             {},
	"POST /store-tables/:storeId/:tableNo/actions": {},
	"PUT /info":                                {},
	"GET /payment-config":                      {},
	"PUT /payment-config":                      {},
	"GET /payment-channels/:channel":           {},
	"PUT /payment-channels/:channel":           {},
	"POST /payment-intents":                    {},
	"POST /payment-intents/:paymentNo/query":   {},
	"POST /payment-intents/:paymentNo/refund":  {},
	"GET /payment-reconciliation/:channel":     {},
	"POST /payment-qrcode/upload":              {},
	"GET /stores":                              {},
	"POST /stores":                             {},
	"PUT /stores/:id":                          {},
	"DELETE /stores/:id":                       {},
	"GET /stores/:storeId/products":            {},
	"POST /stores/:storeId/products/import":    {},
	"POST /products/upload-image":              {},
	"POST /products":                           {},
	"PUT /products/:id":                        {},
	"DELETE /products/:id":                     {},
	"GET /orders":                              {},
	"GET /counter-orders/options":              {},
	"POST /counter-orders":                     {},
	"GET /order-alerts/summary":                {},
	"GET /quick-onboarding":                    {},
	"GET /basic-diagnostics":                   {},
	"GET /overview":                            {},
	"POST /analytics/events":                   {},
	"GET /turnover":                            {},
	"GET /refunds":                             {},
	"GET /orders/:id":                          {},
	"PUT /orders/:id/accept":                   {},
	"PUT /orders/:id/confirm-payment":          {},
	"PUT /orders/:id/confirm-payment-complete": {},
	"PUT /orders/:id/reject-payment-mark":      {},
	"PUT /orders/:id/complete":                 {},
	"PUT /orders/:id/close":                    {},
	"PUT /orders/:id/note":                     {},
	"POST /orders/:id/refund":                  {},
	"POST /orders/:id/refund/manual-record":    {},
	"GET /staff":                               {},
	"POST /staff":                              {},
	"PUT /staff/:id/status":                    {},
	"PUT /staff/:id/password":                  {},
}

// Independent 种草卡 merchants: only 种草卡/餐品/门店/账号 routes.
// Ordering, AI and operations stay closed until upgrading to 商擎 growth,
// which keeps the same account and data (conversion hook).
var zhongcaokaMerchantRoutePrefixes = []string{"/experience-share", "/stores", "/products", "/info", "/subscription", "/staff", "/notifications", "/tickets", "/legal", "/support", "/authorizations", "/maintenance-notice", "/analytics/events", "/upload"}

func isZhongcaokaMerchantRoute(c *gin.Context) bool {
	p := merchantRoutePath(c)
	for _, pre := range zhongcaokaMerchantRoutePrefixes {
		if p == pre || strings.HasPrefix(p, pre+"/") {
			return true
		}
	}
	return false
}

var expiredMerchantReadOnlyRoutes = map[string]struct{}{
	"/leads":                       {},
	"/leads/stats":                 {},
	"/payment-config":              {},
	"/stores":                      {},
	"/stores/:storeId/products":    {},
	"/store-tables/:storeId/board": {},
	"/orders":                      {},
	"/order-alerts/summary":        {},
	"/quick-onboarding":            {},
	"/basic-diagnostics":           {},
	"/overview":                    {},
	"/orders/:id":                  {},
	"/customers":                   {},
	"/coupons":                     {},
	"/turnover":                    {},
	"/finance/summary":             {},
	"/finance/orders":              {},
	"/finance/monthly":             {},
	"/finance/reconciliation":      {},
	"/promotions/effects":          {},
	"/refunds":                     {},
	"/settlements":                 {},
	"/promotions":                  {},
	"/group-buy-links":             {},
}

// Batch L: an expired subscription degrades to read-only plus
// in-flight order handling. Orders already placed must still be
// confirmable/rejectable/acceptable/completable and refunds
// recordable; everything else (new config, products, AI, coupons)
// stays blocked until renewal.
var expiredMerchantInFlightWriteRoutes = map[string]struct{}{
	"PUT /orders/:id/accept":                   {},
	"PUT /orders/:id/confirm-payment":          {},
	"PUT /orders/:id/confirm-payment-complete": {},
	"PUT /orders/:id/reject-payment-mark":      {},
	"PUT /orders/:id/complete":                 {},
	"POST /orders/:id/refund":                  {},
	"POST /orders/:id/refund/manual-record":    {},
}

var merchantStaffRoutes = map[string]struct{}{
	"GET /info": {}, "GET /maintenance-notice": {}, "GET /announcements": {}, "GET /notifications": {}, "GET /maintenance-status": {},
	"PUT /password": {}, "GET /stores": {}, "GET /store-tables/:storeId": {},
	"GET /store-tables/:storeId/board": {}, "POST /store-tables/:storeId/:tableNo/actions": {},
	"GET /orders": {}, "GET /order-alerts/summary": {}, "GET /orders/:id": {},
	"PUT /orders/:id/accept": {}, "PUT /orders/:id/confirm-payment": {}, "PUT /orders/:id/confirm-payment-complete": {}, "PUT /orders/:id/reject-payment-mark": {}, "PUT /orders/:id/complete": {},
	"GET /counter-orders/options": {}, "POST /counter-orders": {},
	"GET /coupons": {}, "PUT /coupons/:id/redeem": {}, "PUT /experience-share/coupons/redeem": {}, "GET /experience-share/feedbacks": {}, "GET /experience-share/summary": {}, "GET /experience-share/reward-claims": {}, "GET /experience-share/reward-claims/:id": {}, "POST /experience-share/reward-claims/:id/confirm": {}, "POST /experience-share/reward-claims/:id/reject": {},
	"GET /group-buy-manual-redemptions": {}, "POST /group-buy-manual-redemptions": {},
}

func MerchantStaffMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetString("role") != "merchant_staff" {
			c.Next()
			return
		}
		if _, ok := merchantStaffRoutes[c.Request.Method+" "+merchantRoutePath(c)]; !ok {
			utils.Error(c, http.StatusForbidden, "店员账号无权访问该功能")
			c.Abort()
			return
		}
		c.Next()
	}
}

func Auth(cfg *config.Config, requiredRole string, db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" || !strings.HasPrefix(header, "Bearer ") {
			utils.Error(c, http.StatusUnauthorized, "missing token")
			c.Abort()
			return
		}

		tokenString := strings.TrimPrefix(header, "Bearer ")
		claims, err := utils.ParseToken(cfg.JWTSecret, tokenString)
		if err != nil {
			utils.Error(c, http.StatusUnauthorized, "invalid token")
			c.Abort()
			return
		}

		effectiveRole := claims.Role
		if requiredRole == "user" && claims.Role != "customer" {
			utils.Error(c, http.StatusForbidden, "permission denied")
			c.Abort()
			return
		}
		if requiredRole == "merchant" && claims.Role != "merchant_admin" && claims.Role != "merchant_staff" {
			utils.Error(c, http.StatusForbidden, "permission denied")
			c.Abort()
			return
		}
		if requiredRole == "admin" && claims.Role != "super_admin" && claims.Role != "admin" {
			utils.Error(c, http.StatusForbidden, "permission denied")
			c.Abort()
			return
		}
		if requiredRole == "admin" {
			if db == nil {
				utils.Error(c, http.StatusUnauthorized, "invalid token")
				c.Abort()
				return
			}
			var admin model.AdminUser
			if err := db.Preload("Role").First(&admin, claims.UserID).Error; err != nil {
				utils.Error(c, http.StatusUnauthorized, "invalid token")
				c.Abort()
				return
			}
			if admin.Status != "active" {
				utils.Error(c, http.StatusForbidden, "account disabled")
				c.Abort()
				return
			}
			if admin.Role.Code == "" {
				utils.Error(c, http.StatusForbidden, "permission denied")
				c.Abort()
				return
			}
			expectedRole := "admin"
			if admin.Role.Code == "super_admin" {
				expectedRole = "super_admin"
			}
			currentCredentialVersion := utils.AdminCredentialVersion(cfg.JWTSecret, admin.AuthVersion, admin.PasswordHash, admin.Status, admin.RoleID, admin.Role.Code, admin.Role.Permissions)
			if claims.Role != expectedRole || claims.AdminCredentialVersion == "" || subtle.ConstantTimeCompare([]byte(claims.AdminCredentialVersion), []byte(currentCredentialVersion)) != 1 {
				utils.Error(c, http.StatusUnauthorized, "invalid token")
				c.Abort()
				return
			}
			c.Set("admin_user", &admin)
			c.Set("admin_permissions", admin.Role.Permissions)
			effectiveRole = "admin"
			if admin.Role.Code == "super_admin" {
				effectiveRole = "super_admin"
			}
			c.Set("user_id", admin.ID)
		}
		if requiredRole == "user" || requiredRole == "merchant" {
			var user model.User
			if db == nil || db.First(&user, claims.UserID).Error != nil {
				utils.Error(c, http.StatusUnauthorized, "invalid token")
				c.Abort()
				return
			}
			if user.Status != "active" {
				utils.Error(c, http.StatusForbidden, "account disabled")
				c.Abort()
				return
			}
			currentCredentialVersion := utils.UserCredentialVersion(cfg.JWTSecret, user)
			currentRole := user.Role
			if currentRole == "" {
				currentRole = "customer"
			}
			if claims.Role != currentRole || claims.UserCredentialVersion == "" || subtle.ConstantTimeCompare([]byte(claims.UserCredentialVersion), []byte(currentCredentialVersion)) != 1 {
				utils.Error(c, http.StatusUnauthorized, "invalid token")
				c.Abort()
				return
			}
			effectiveRole = currentRole
		}

		c.Set("user_id", claims.UserID)
		c.Set("role", effectiveRole)
		c.Set("merchant_id", claims.MerchantID)
		c.Set("identity", claims.Identity)
		ctx := context.WithValue(c.Request.Context(), "ai_user_id", claims.UserID)
		ctx = context.WithValue(ctx, "ai_merchant_id", claims.MerchantID)
		ctx = context.WithValue(ctx, "ai_idempotency_key", c.GetHeader("Idempotency-Key"))
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func MerchantSubscriptionMiddleware(db *gorm.DB) gin.HandlerFunc {
	return merchantSubscriptionMiddlewareAt(db, time.Now)
}

func merchantSubscriptionMiddlewareAt(db *gorm.DB, now func() time.Time) gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get("role")
		if role != "merchant_admin" && role != "merchant_staff" {
			c.Next()
			return
		}

		value, exists := c.Get("merchant_id")
		if !exists || value == nil {
			utils.Error(c, http.StatusForbidden, "merchant context missing")
			c.Abort()
			return
		}

		merchantID, ok := value.(*uint)
		if !ok || merchantID == nil {
			utils.Error(c, http.StatusForbidden, "merchant context missing")
			c.Abort()
			return
		}

		var merchant model.Merchant
		if err := db.First(&merchant, *merchantID).Error; err != nil {
			utils.Error(c, http.StatusForbidden, "merchant not found")
			c.Abort()
			return
		}

		if merchant.Status == "suspended" {
			utils.Error(c, http.StatusForbidden, "商家已被禁用")
			c.Abort()
			return
		}
		if merchant.Status != "active" {
			utils.Error(c, http.StatusForbidden, "商家账号当前不可用")
			c.Abort()
			return
		}
		if merchant.SubscriptionStatus == "paused" {
			utils.Error(c, http.StatusForbidden, "订阅已被平台暂停")
			c.Abort()
			return
		}
		currentTime := now()
		if merchant.IsZhongcaokaOnly() {
			if isZhongcaokaMerchantRoute(c) {
				c.Set("merchant_zhongcaoka_only", true)
				c.Next()
				return
			}
			utils.Error(c, http.StatusForbidden, "种草卡独立版不含点单与AI经营，升级商擎后数据保留开通")
			c.Abort()
			return
		}
		if merchant.HasActiveSubscriptionAt(currentTime) {
			c.Next()
			return
		}
		if merchant.IsBasicFree() {
			if isBasicFreeMerchantRoute(c) {
				c.Set("merchant_basic_free", true)
				c.Next()
				return
			}
			utils.Error(c, http.StatusForbidden, "该功能属于增长版，请升级后使用")
			c.Abort()
			return
		}
		if !isExpiredMerchantSubscription(merchant, currentTime) || !isExpiredMerchantReadOnlyRoute(c) {
			utils.Error(c, http.StatusForbidden, "订阅当前不可用")
			c.Abort()
			return
		}

		c.Set("merchant_read_only", true)
		c.Next()
	}
}

func isExpiredMerchantSubscription(merchant model.Merchant, currentTime time.Time) bool {
	if merchant.SubscriptionStatus != "active" {
		return false
	}
	expiresAt := merchant.SubscriptionExpireAt
	if expiresAt == nil {
		expiresAt = merchant.SubscriptionExpiredAt
	}
	return expiresAt != nil && !expiresAt.After(currentTime)
}

func merchantRoutePath(c *gin.Context) string {
	route := c.FullPath()
	for _, prefix := range []string{"/api/v1/merchant", "/api/merchant"} {
		if strings.HasPrefix(route, prefix+"/") {
			return strings.TrimPrefix(route, prefix)
		}
	}
	return route
}

func isBasicFreeMerchantRoute(c *gin.Context) bool {
	_, allowed := basicFreeMerchantRoutes[c.Request.Method+" "+merchantRoutePath(c)]
	return allowed
}

func isExpiredMerchantReadOnlyRoute(c *gin.Context) bool {
	if _, allowed := expiredMerchantInFlightWriteRoutes[c.Request.Method+" "+merchantRoutePath(c)]; allowed {
		return true
	}
	if c.Request.Method != http.MethodGet {
		return false
	}
	_, allowed := expiredMerchantReadOnlyRoutes[merchantRoutePath(c)]
	return allowed
}
