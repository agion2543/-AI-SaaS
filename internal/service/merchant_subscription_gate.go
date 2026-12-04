package service

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
)

// errMerchantSubscriptionBlocksNewOrders is the customer-facing refusal for
// new store intake (orders, table checkouts, appended items, leads) when the
// merchant's subscription is not currently active. It deliberately says
// nothing about the merchant's internal status: the customer only needs to
// know the store cannot take new orders right now.
var errMerchantSubscriptionBlocksNewOrders = errors.New("商家服务当前不可用，暂不接受新订单，请联系门店")

// merchantAcceptsNewStoreOrders reports whether a merchant may take NEW store
// intake right now. Paid merchants need an unexpired subscription; basic-free
// merchants may also trade. Expired, paused, inactive, pending and suspended
// merchants do not. In-flight orders are not affected.
func merchantAcceptsNewStoreOrders(merchant model.Merchant, now time.Time) bool {
	if merchant.Status != "active" {
		return false
	}
	return merchant.IsBasicFree() || merchant.HasActiveSubscriptionAt(now)
}

var errMerchantGrowthPlanRequired = errors.New("该功能属于增长版，请升级后使用")

func merchantHasGrowthPlanAt(merchant model.Merchant, now time.Time) bool {
	return merchant.Status == "active" && merchant.HasActiveSubscriptionAt(now)
}

// merchantGrowthSubscriptionCondition is the SQL twin of
// merchantHasGrowthPlanAt's subscription half, for queries that join the
// merchants table (named "merchants"): subscription_status must be
// 'active' and the expiry (subscription_expire_at, falling back to the
// legacy subscription_expired_at exactly like HasActiveSubscriptionAt)
// must still be in the future. It takes the same "now" argument twice.
// Expired, paused, free, inactive and no-expiry merchants do not match,
// so public growth entries (group-buy links) stop showing/redirecting
// once the subscription lapses.
const merchantGrowthSubscriptionCondition = `(merchants.subscription_status = 'active' AND ((merchants.subscription_expire_at IS NOT NULL AND merchants.subscription_expire_at > ?) OR (merchants.subscription_expire_at IS NULL AND merchants.subscription_expired_at IS NOT NULL AND merchants.subscription_expired_at > ?)))`

func requireMerchantGrowthPlan(merchant model.Merchant, now time.Time) error {
	if merchantHasGrowthPlanAt(merchant, now) {
		return nil
	}
	return errMerchantGrowthPlanRequired
}

// requireMerchantAcceptsNewStoreOrders returns
// errMerchantSubscriptionBlocksNewOrders unless the merchant may take new
// store intake.
func requireMerchantAcceptsNewStoreOrders(merchant model.Merchant, now time.Time) error {
	if merchantAcceptsNewStoreOrders(merchant, now) {
		return nil
	}
	return errMerchantSubscriptionBlocksNewOrders
}

// requireNotBasicFreeMerchant is service-layer defense for growth features.
// Middleware is the primary route gate; this stops direct service callers for
// a known basic-free merchant without changing expired-readonly behavior.
func requireNotBasicFreeMerchant(db *gorm.DB, merchantID uint) error {
	if db == nil || merchantID == 0 {
		return nil
	}
	var merchant model.Merchant
	if err := db.First(&merchant, merchantID).Error; err != nil {
		return nil
	}
	if merchant.IsBasicFree() {
		return errMerchantGrowthPlanRequired
	}
	return nil
}
