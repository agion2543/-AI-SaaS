package bootstrap

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/service"
)

// DemoReanchorResult reports how many known demo-seed rows were moved.
// It deliberately contains counts only, never customer identifiers.
type DemoReanchorResult struct {
	Orders      int
	OrderItems  int64
	Coupons     int
	Leads       int
	Suggestions int
}

// ReanchorDemoMerchantDataset moves the fixed demo dataset to the current
// Asia/Shanghai demo day. It is the explicit maintenance operation behind
// `cmd/seed-demo -reanchor`: normal reseeding remains create-only and does
// not rewrite dates.
//
// Safety boundary: every update is scoped to the exact demo merchant/store
// plus a fixed demo natural key (order/coupon/refund number, share code,
// promotion/suggestion title, lead name+phone, or demo group-buy code).
// Rows outside that set are never updated. Missing seed rows are filled by
// the ordinary idempotent seed first, then the complete known set is moved
// in one transaction and customer profiles are rebuilt from the moved
// orders. Re-running with the same anchor time is idempotent; running on a
// later demo day intentionally shifts the same relative timeline again.
func ReanchorDemoMerchantDataset(db *gorm.DB) (DemoReanchorResult, error) {
	return reanchorDemoMerchantDatasetAt(db, time.Now().In(demoBeijingLocation))
}

func reanchorDemoMerchantDatasetAt(db *gorm.DB, now time.Time) (DemoReanchorResult, error) {
	var result DemoReanchorResult
	if db == nil {
		return result, errors.New("demo reanchor requires a database handle")
	}
	if !demoDatasetTablesReady(db) {
		return result, errors.New("demo reanchor requires the full migrated schema (run cmd/schema-migrate first)")
	}
	now = now.In(demoBeijingLocation)
	err := db.Transaction(func(tx *gorm.DB) error {
		// Fill any missing rows without changing existing dates, then move
		// the complete fixed dataset. This also makes -reanchor usable on
		// a fresh development database.
		if err := seedDemoMerchantDataset(tx); err != nil {
			return err
		}
		moved, err := moveDemoMerchantDataset(tx, now)
		result = moved
		return err
	})
	return result, err
}

func moveDemoMerchantDataset(db *gorm.DB, now time.Time) (DemoReanchorResult, error) {
	var result DemoReanchorResult
	var merchant model.Merchant
	if err := db.Where("name =?", demoCafeMerchantName).First(&merchant).Error; err != nil {
		return result, fmt.Errorf("load demo merchant for reanchor: %w", err)
	}
	var store model.Store
	if err := db.Where("merchant_id =? AND name =?", merchant.ID, demoCafeStoreName).First(&store).Error; err != nil {
		return result, fmt.Errorf("load demo store for reanchor: %w", err)
	}

	// Keep the demo merchant order-ready on the new demo day. Only the
	// exact demo merchant is touched, and only while it is already active;
	// reanchor never activates a pending merchant.
	merchantUpdates := map[string]interface{}{"updated_at": now}
	if merchant.Status == "active" {
		expire := now.AddDate(0, 0, 30)
		merchantUpdates["subscription_status"] = "active"
		merchantUpdates["subscription_plan"] = "month"
		merchantUpdates["subscription_expire_at"] = expire
		merchantUpdates["subscription_expired_at"] = expire
	}
	if merchant.ReviewedAt != nil && strings.Contains(merchant.ReviewReason, "演示数据") {
		merchantUpdates["reviewed_at"] = now
	}
	if err := db.Model(&model.Merchant{}).Where("id =? AND name =?", merchant.ID, demoCafeMerchantName).
		Updates(merchantUpdates).Error; err != nil {
		return result, err
	}
	if err := db.Model(&model.Store{}).Where("id =? AND merchant_id =? AND name =?", store.ID, merchant.ID, demoCafeStoreName).
		Updates(map[string]interface{}{"updated_at": now}).Error; err != nil {
		return result, err
	}
	for _, product := range demoCafeProducts {
		if err := db.Model(&model.StoreProduct{}).
			Where("store_id =? AND name =?", store.ID, product.name).
			Updates(map[string]interface{}{"updated_at": now}).Error; err != nil {
			return result, err
		}
	}

	ordersBySeq := make(map[int]model.Order, len(demoOrders))
	for _, spec := range demoOrders {
		orderNo := fmt.Sprintf("DEMO-SF-%03d", spec.seq)
		var order model.Order
		if err := db.Where("order_no =? AND merchant_id =? AND store_id =?", orderNo, merchant.ID, store.ID).
			First(&order).Error; err != nil {
			return result, fmt.Errorf("load demo order %s for reanchor: %w", orderNo, err)
		}
		created := demoDayTime(now, spec.daysAgo, spec.hour, spec.minute)
		updates := map[string]interface{}{
			"created_at": created,
			"updated_at": created,
		}
		if order.PaidAt != nil {
			paidAt := created.Add(2 * time.Minute)
			updates["paid_at"] = paidAt
			order.PaidAt = &paidAt
		}
		if err := db.Model(&model.Order{}).
			Where("id =? AND order_no =? AND merchant_id =? AND store_id =?", order.ID, orderNo, merchant.ID, store.ID).
			Updates(updates).Error; err != nil {
			return result, err
		}
		order.CreatedAt = created
		order.UpdatedAt = created
		if order.PaidAt != nil && order.TransactionNo != "" {
			if err := db.Model(&model.PaymentRecord{}).
				Where("transaction_no = ? AND order_id = ?", order.TransactionNo, order.ID).
				Updates(map[string]interface{}{"created_at": *order.PaidAt, "updated_at": *order.PaidAt}).Error; err != nil {
				return result, err
			}
		}
		ordersBySeq[spec.seq] = order
		result.Orders++

		itemResult := db.Model(&model.OrderItem{}).Where("order_id =?", order.ID).
			Updates(map[string]interface{}{"created_at": created, "updated_at": created})
		if itemResult.Error != nil {
			return result, itemResult.Error
		}
		result.OrderItems += itemResult.RowsAffected
	}

	refundOrder := ordersBySeq[13]
	refundAt := refundOrder.CreatedAt.Add(30 * time.Minute)
	if err := db.Model(&model.RefundRecord{}).
		Where("refund_no =? AND order_id =? AND merchant_id =? AND store_id =?",
			"DEMO-REFUND-001", refundOrder.ID, merchant.ID, store.ID).
		Updates(map[string]interface{}{"created_at": refundAt, "updated_at": refundAt}).Error; err != nil {
		return result, err
	}

	referrerOrder := ordersBySeq[7]
	convertedOrder := ordersBySeq[8]
	var campaign model.ShareCampaign
	if err := db.Where("share_code =? AND merchant_id =? AND store_id =?", demoShareCode, merchant.ID, store.ID).
		First(&campaign).Error; err != nil {
		return result, fmt.Errorf("load demo share campaign for reanchor: %w", err)
	}
	campaignUpdates := map[string]interface{}{
		"created_at": referrerOrder.CreatedAt,
		"updated_at": convertedOrder.CreatedAt,
	}
	if convertedOrder.PaidAt != nil {
		campaignUpdates["last_scanned_at"] = *convertedOrder.PaidAt
	}
	if err := db.Model(&model.ShareCampaign{}).
		Where("id =? AND share_code =? AND merchant_id =? AND store_id =?", campaign.ID, demoShareCode, merchant.ID, store.ID).
		Updates(campaignUpdates).Error; err != nil {
		return result, err
	}

	validFrom := demoDayTime(now, 2, 0, 0)
	validTo := demoDayTime(now, -365, 23, 59)
	expiredFrom := demoDayTime(now, 40, 0, 0)
	expiredTo := demoDayTime(now, 1, 23, 59)
	type couponWindow struct {
		no   string
		from time.Time
		to   time.Time
	}
	for _, window := range []couponWindow{
		{"DEMO-CPN-001", validFrom, validTo},
		{"DEMO-CPN-002", validFrom, validTo},
		{"DEMO-CPN-003", validFrom, validTo},
		{"DEMO-CPN-004", expiredFrom, expiredTo},
	} {
		updates := map[string]interface{}{
			"valid_from": window.from,
			"valid_to":   window.to,
			"created_at": window.from,
			"updated_at": window.from,
		}
		if window.no == "DEMO-CPN-003" && convertedOrder.PaidAt != nil {
			updates["used_at"] = *convertedOrder.PaidAt
			updates["updated_at"] = *convertedOrder.PaidAt
		}
		update := db.Model(&model.ReferralCoupon{}).
			Where("coupon_no =? AND merchant_id =? AND store_id =?", window.no, merchant.ID, store.ID).
			Updates(updates)
		if update.Error != nil {
			return result, update.Error
		}
		if update.RowsAffected != 1 {
			return result, fmt.Errorf("demo coupon %s missing during reanchor", window.no)
		}
		result.Coupons++
	}

	promoFrom := demoDayTime(now, 30, 0, 0)
	promoTo := demoDayTime(now, -30, 23, 59)
	if err := db.Model(&model.Promotion{}).
		Where("merchant_id =? AND store_id =? AND title =?", merchant.ID, store.ID, "演示：满 50 减 5").
		Updates(map[string]interface{}{
			"valid_from": promoFrom,
			"valid_to":   promoTo,
			"created_at": promoFrom,
			"updated_at": promoFrom,
		}).Error; err != nil {
		return result, err
	}

	for _, spec := range demoLeads {
		created := demoDayTime(now, spec.daysAgo, 12, 0)
		update := db.Model(&model.CustomerLead{}).
			Where("merchant_id =? AND store_id =? AND customer_name =? AND customer_phone =?",
				merchant.ID, store.ID, spec.name, spec.phone).
			Updates(map[string]interface{}{"created_at": created, "updated_at": created})
		if update.Error != nil {
			return result, update.Error
		}
		if update.RowsAffected != 1 {
			return result, fmt.Errorf("demo lead %s missing during reanchor", spec.name)
		}
		result.Leads++
	}

	periodStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, demoBeijingLocation).AddDate(0, 0, -6)
	periodEnd := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, demoBeijingLocation)
	periodStartDate := model.PlatformExpenseDate(periodStart.Format("2006-01-02"))
	periodEndDate := model.PlatformExpenseDate(periodEnd.Format("2006-01-02"))

	var targets []model.CampaignTarget
	if err := db.Where("merchant_id =? AND campaign_type =? AND campaign_id =?",
		merchant.ID, model.CampaignTypeShareCampaign, campaign.ID).Find(&targets).Error; err != nil {
		return result, err
	}
	if len(targets) != 1 {
		return result, fmt.Errorf("demo campaign target count=%d, want exactly 1 before reanchor", len(targets))
	}
	var targetConflict int64
	if err := db.Model(&model.CampaignTarget{}).
		Where("merchant_id =? AND campaign_type =? AND campaign_id =? AND period_start =? AND id <>?",
			merchant.ID, model.CampaignTypeShareCampaign, campaign.ID, periodStartDate, targets[0].ID).
		Count(&targetConflict).Error; err != nil {
		return result, err
	}
	if targetConflict != 0 {
		return result, errors.New("demo campaign target reanchor would collide with another target period")
	}
	if err := db.Model(&model.CampaignTarget{}).Where("id =? AND merchant_id =?", targets[0].ID, merchant.ID).
		Updates(map[string]interface{}{
			"period_start": periodStartDate,
			"period_end":   periodEndDate,
			"created_at":   periodStart,
			"updated_at":   periodStart,
		}).Error; err != nil {
		return result, err
	}

	var postmortems []model.CampaignPostmortem
	if err := db.Where("merchant_id =? AND campaign_type =? AND campaign_id =?",
		merchant.ID, model.CampaignTypeShareCampaign, campaign.ID).Find(&postmortems).Error; err != nil {
		return result, err
	}
	if len(postmortems) != 1 || !strings.HasPrefix(postmortems[0].Conclusion, "演示数据") {
		return result, fmt.Errorf("demo campaign postmortem count=%d, want exactly 1 labeled demo row before reanchor", len(postmortems))
	}
	actualOrders, actualAmount, actualNewCustomers, err := demoCampaignActuals(db, merchant.ID, campaign, periodStart, periodEnd)
	if err != nil {
		return result, err
	}
	if err := db.Model(&model.CampaignPostmortem{}).Where("id =? AND merchant_id =?", postmortems[0].ID, merchant.ID).
		Updates(map[string]interface{}{
			"period_start":         periodStartDate,
			"period_end":           periodEndDate,
			"actual_orders":        actualOrders,
			"actual_amount_cents":  actualAmount,
			"actual_new_customers": actualNewCustomers,
			"generated_at":         now,
			"created_at":           now,
			"updated_at":           now,
		}).Error; err != nil {
		return result, err
	}

	if err := reanchorDemoManualRedemption(db, merchant, store, ordersBySeq[12], now); err != nil {
		return result, err
	}

	for _, title := range []string{"处理滞销商品：桂花拿铁", "唤醒轻度沉睡顾客（演示）"} {
		updates := map[string]interface{}{"created_at": now, "updated_at": now}
		if title == "唤醒轻度沉睡顾客（演示）" {
			updates["executed_at"] = now
		}
		update := db.Model(&model.AISuggestionExecution{}).
			Where("merchant_id =? AND store_id =? AND title =?", merchant.ID, store.ID, title).
			Updates(updates)
		if update.Error != nil {
			return result, update.Error
		}
		if update.RowsAffected != 1 {
			return result, fmt.Errorf("demo suggestion %q missing during reanchor", title)
		}
		result.Suggestions++
	}

	if err := reanchorDemoGroupBuyLinks(db, now); err != nil {
		return result, err
	}

	if _, err := service.NewAdminService(nil, db).RebuildCustomerProfiles(merchant.ID); err != nil {
		return result, err
	}
	if err := moveDemoRiversideDataset(db, now, &result); err != nil {
		return result, err
	}
	return result, nil
}

func moveDemoRiversideDataset(db *gorm.DB, now time.Time, result *DemoReanchorResult) error {
	var merchant model.Merchant
	if err := db.Where("name =?", demoRiversideMerchantName).First(&merchant).Error; err != nil {
		return fmt.Errorf("load demo riverside merchant for reanchor: %w", err)
	}
	var store model.Store
	if err := db.Where("merchant_id =? AND name =?", merchant.ID, demoRiversideStoreName).First(&store).Error; err != nil {
		return fmt.Errorf("load demo riverside store for reanchor: %w", err)
	}
	merchantUpdates := map[string]interface{}{"updated_at": now}
	if merchant.Status == "active" {
		expire := now.AddDate(0, 0, 30)
		merchantUpdates["subscription_status"] = "active"
		merchantUpdates["subscription_plan"] = "month"
		merchantUpdates["subscription_expire_at"] = expire
		merchantUpdates["subscription_expired_at"] = expire
	}
	if err := db.Model(&model.Merchant{}).Where("id =? AND name =?", merchant.ID, demoRiversideMerchantName).Updates(merchantUpdates).Error; err != nil {
		return err
	}
	if err := db.Model(&model.Store{}).Where("id =? AND merchant_id =? AND name =?", store.ID, merchant.ID, demoRiversideStoreName).
		Updates(map[string]interface{}{"updated_at": now}).Error; err != nil {
		return err
	}
	for _, product := range demoRiversideProducts {
		if err := db.Model(&model.StoreProduct{}).Where("store_id =? AND name =?", store.ID, product.name).
			Updates(map[string]interface{}{"updated_at": now}).Error; err != nil {
			return err
		}
	}
	for _, spec := range demoRiversideOrders {
		orderNo := fmt.Sprintf("DEMO-HA-%03d", spec.seq)
		var order model.Order
		if err := db.Where("order_no =? AND merchant_id =? AND store_id =?", orderNo, merchant.ID, store.ID).First(&order).Error; err != nil {
			return fmt.Errorf("load demo riverside order %s for reanchor: %w", orderNo, err)
		}
		created := demoDayTime(now, spec.daysAgo, spec.hour, spec.minute)
		updates := map[string]interface{}{"created_at": created, "updated_at": created}
		if order.PaidAt != nil {
			updates["paid_at"] = created.Add(2 * time.Minute)
		}
		if err := db.Model(&model.Order{}).Where("id =? AND order_no =? AND merchant_id =? AND store_id =?", order.ID, orderNo, merchant.ID, store.ID).
			Updates(updates).Error; err != nil {
			return err
		}
		if order.PaidAt != nil && order.TransactionNo != "" {
			paidAt := created.Add(2 * time.Minute)
			if err := db.Model(&model.PaymentRecord{}).
				Where("transaction_no = ? AND order_id = ?", order.TransactionNo, order.ID).
				Updates(map[string]interface{}{"created_at": paidAt, "updated_at": paidAt}).Error; err != nil {
				return err
			}
		}
		result.Orders++
		itemResult := db.Model(&model.OrderItem{}).Where("order_id =?", order.ID).
			Updates(map[string]interface{}{"created_at": created, "updated_at": created})
		if itemResult.Error != nil {
			return itemResult.Error
		}
		result.OrderItems += itemResult.RowsAffected
	}
	_, err := service.NewAdminService(nil, db).RebuildCustomerProfiles(merchant.ID)
	return err
}

func reanchorDemoManualRedemption(db *gorm.DB, merchant model.Merchant, store model.Store, todayOrder model.Order, now time.Time) error {
	var link model.MerchantGroupBuyLink
	if err := db.Where("merchant_id =? AND store_id =? AND channel =? AND code =?",
		merchant.ID, store.ID, "douyin", fmt.Sprintf("%032x", 1)).First(&link).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}
	var redemptions []model.GroupBuyManualRedemption
	if err := db.Where("merchant_id =? AND store_id =? AND link_id =? AND note =?",
		merchant.ID, store.ID, link.ID, "演示数据：抖音来客核销后商家手工录入，非平台验证核销").
		Find(&redemptions).Error; err != nil {
		return err
	}
	if len(redemptions) == 0 {
		return nil
	}
	if len(redemptions) != 1 {
		return fmt.Errorf("demo manual redemption count=%d, want exactly 1 before reanchor", len(redemptions))
	}
	if todayOrder.PaidAt == nil {
		return errors.New("demo manual redemption anchor order has no paid_at")
	}
	date := model.PlatformExpenseDate(todayOrder.PaidAt.In(demoBeijingLocation).Format("2006-01-02"))
	var conflict int64
	if err := db.Model(&model.GroupBuyManualRedemption{}).
		Where("merchant_id =? AND link_id =? AND redemption_date =? AND id <>?",
			merchant.ID, link.ID, date, redemptions[0].ID).
		Count(&conflict).Error; err != nil {
		return err
	}
	if conflict != 0 {
		return errors.New("demo manual redemption reanchor would collide with another redemption date")
	}
	return db.Model(&model.GroupBuyManualRedemption{}).
		Where("id =? AND merchant_id =? AND store_id =? AND link_id =?", redemptions[0].ID, merchant.ID, store.ID, link.ID).
		Updates(map[string]interface{}{
			"redemption_date": date,
			"created_at":      now,
			"updated_at":      now,
		}).Error
}

func reanchorDemoGroupBuyLinks(db *gorm.DB, now time.Time) error {
	base := now.Add(-3 * time.Hour)
	reviewedAt := base.Add(45 * time.Minute)
	lastClickedAt := base.Add(-90 * time.Minute)
	for codeNumber := 1; codeNumber <= 4; codeNumber++ {
		code := fmt.Sprintf("%032x", codeNumber)
		var link model.MerchantGroupBuyLink
		if err := db.Where("code =?", code).First(&link).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return err
		}
		var merchant model.Merchant
		if err := db.Where("id =?", link.MerchantID).First(&merchant).Error; err != nil {
			return err
		}
		if merchant.Name != demoCafeMerchantName && merchant.Name != "【演示数据】河岸生活馆" {
			return fmt.Errorf("demo group-buy code %s belongs to a non-demo merchant; refusing reanchor", code)
		}
		updates := map[string]interface{}{
			"created_at": base,
			"updated_at": base,
		}
		if link.ReviewedAt != nil {
			updates["reviewed_at"] = reviewedAt
			updates["updated_at"] = reviewedAt
		}
		if link.SuspendedAt != nil {
			updates["suspended_at"] = reviewedAt
		}
		if link.LastClickedAt != nil {
			updates["last_clicked_at"] = lastClickedAt
		}
		if err := db.Model(&model.MerchantGroupBuyLink{}).Where("id =? AND code =?", link.ID, code).
			Updates(updates).Error; err != nil {
			return err
		}
		var audits []model.MerchantGroupBuyLinkAudit
		if err := db.Where("link_id =? AND merchant_id =? AND actor_type =?", link.ID, merchant.ID, "system_demo").
			Find(&audits).Error; err != nil {
			return err
		}
		for _, audit := range audits {
			at := base
			if audit.Action != "demo_seeded" {
				at = reviewedAt
			}
			if err := db.Model(&model.MerchantGroupBuyLinkAudit{}).
				Where("id =? AND link_id =? AND merchant_id =? AND actor_type =?", audit.ID, link.ID, merchant.ID, "system_demo").
				Updates(map[string]interface{}{"created_at": at, "updated_at": at}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
