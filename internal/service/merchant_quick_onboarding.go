package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"go-web-gin-health/internal/model"

	"gorm.io/gorm"
)

// MerchantQuickOnboardingItem is one factual setup check. Completed is only
// true when the underlying merchant-owned configuration is usable by a
// customer today; a draft, a pending payment review, or another tenant's
// data never counts.
type MerchantQuickOnboardingItem struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Required    bool   `json:"required"`
	Completed   bool   `json:"completed"`
	StatusText  string `json:"status_text"`
	Reason      string `json:"reason"`
	ActionLabel string `json:"action_label"`
	PCPath      string `json:"pc_path"`
	MobilePath  string `json:"mobile_path"`
	StoreID     *uint  `json:"store_id,omitempty"`
	Count       int64  `json:"count,omitempty"`
}

type MerchantQuickOnboardingSummary struct {
	Items             []MerchantQuickOnboardingItem `json:"items"`
	RequiredTotal     int                           `json:"required_total"`
	RequiredCompleted int                           `json:"required_completed"`
	OptionalTotal     int                           `json:"optional_total"`
	OptionalCompleted int                           `json:"optional_completed"`
	ReadyToOpen       bool                          `json:"ready_to_open"`
	GeneratedAt       time.Time                     `json:"generated_at"`
}

func quickOnboardingItem(key, title string, required bool, action, pcPath, mobilePath string) MerchantQuickOnboardingItem {
	return MerchantQuickOnboardingItem{
		Key: key, Title: title, Required: required, ActionLabel: action,
		PCPath: pcPath, MobilePath: mobilePath,
	}
}

func finishQuickOnboardingItem(item *MerchantQuickOnboardingItem, completed bool, status, reason string) {
	item.Completed = completed
	item.StatusText = status
	item.Reason = reason
}

// MerchantQuickOnboarding aggregates only rows owned by merchantID. The
// order-alert sound preference lives on the merchant's current device, so the
// clients append that optional item locally instead of pretending the server
// can know it.
func (s *MerchantService) MerchantQuickOnboarding(merchantID uint) (*MerchantQuickOnboardingSummary, error) {
	return s.merchantQuickOnboardingAt(merchantID, time.Now())
}

func (s *MerchantService) merchantQuickOnboardingAt(merchantID uint, now time.Time) (*MerchantQuickOnboardingSummary, error) {
	if merchantID == 0 {
		return nil, errors.New("merchant id is required")
	}
	var merchant model.Merchant
	if err := s.db.Select("id").First(&merchant, merchantID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("商家信息不存在")
		}
		return nil, err
	}

	var stores []model.Store
	if err := s.db.Where("merchant_id = ?", merchantID).Order("id ASC").Find(&stores).Error; err != nil {
		return nil, err
	}
	activeStores := make([]model.Store, 0, len(stores))
	activeStoreIDs := make([]uint, 0, len(stores))
	for _, store := range stores {
		if store.Status == "active" {
			activeStores = append(activeStores, store)
			activeStoreIDs = append(activeStoreIDs, store.ID)
		}
	}

	storeItem := quickOnboardingItem("store_info", "门店信息", true, "去完善门店", "/merchant/stores", "/m/merchant/stores")
	if len(stores) == 0 {
		finishQuickOnboardingItem(&storeItem, false, "未创建", "还没有门店，顾客无法扫码进入点单页。")
	} else if len(activeStores) == 0 {
		finishQuickOnboardingItem(&storeItem, false, "未启用", "已有门店但都未启用，请先恢复一家门店。")
	} else {
		bestMissing := []string{"门店名称", "门店地址", "联系电话", "营业时间", "营业状态"}
		var bestStore *model.Store
		for i := range activeStores {
			store := &activeStores[i]
			missing := make([]string, 0, 5)
			if strings.TrimSpace(store.Name) == "" {
				missing = append(missing, "门店名称")
			}
			if strings.TrimSpace(store.Address) == "" {
				missing = append(missing, "门店地址")
			}
			if strings.TrimSpace(store.ContactPhone) == "" {
				missing = append(missing, "联系电话")
			}
			if strings.TrimSpace(store.BusinessHours) == "" {
				missing = append(missing, "营业时间")
			}
			if !store.IsOpen {
				missing = append(missing, "营业状态")
			}
			if len(missing) < len(bestMissing) {
				bestMissing = missing
				bestStore = store
			}
			if len(missing) == 0 {
				break
			}
		}
		storeItem.StoreID = &bestStore.ID
		storeItem.Count = int64(len(activeStores))
		if len(bestMissing) == 0 {
			finishQuickOnboardingItem(&storeItem, true, "已完成", fmt.Sprintf("“%s”信息完整且正在营业。", bestStore.Name))
		} else {
			finishQuickOnboardingItem(&storeItem, false, "待完善", fmt.Sprintf("“%s”还缺：%s。", bestStore.Name, strings.Join(bestMissing, "、")))
		}
	}

	productItem := quickOnboardingItem("products", "上架商品", true, "去管理商品", "/merchant/stores", "/m/merchant/products")
	if storeItem.StoreID != nil {
		productItem.StoreID = storeItem.StoreID
	} else if len(activeStoreIDs) > 0 {
		productItem.StoreID = &activeStoreIDs[0]
	}
	if len(activeStoreIDs) > 0 {
		var count int64
		err := s.db.Model(&model.StoreProduct{}).
			Where("store_id IN ? AND status = ? AND price > 0 AND (stock IS NULL OR stock > 0)", activeStoreIDs, "active").
			Count(&count).Error
		if err != nil {
			return nil, err
		}
		productItem.Count = count
		if count > 0 {
			finishQuickOnboardingItem(&productItem, true, "已完成", fmt.Sprintf("已有 %d 个可点商品。", count))
		} else {
			finishQuickOnboardingItem(&productItem, false, "未上架", "还没有价格有效且可点的上架商品。")
		}
	} else {
		finishQuickOnboardingItem(&productItem, false, "未上架", "先创建并启用门店，再添加上架商品。")
	}

	tableItem := quickOnboardingItem("tables", "桌台与桌码", true, "去设置桌台", "/merchant/stores", "/m/merchant/quick-onboarding#tables")
	if storeItem.StoreID != nil {
		tableItem.StoreID = storeItem.StoreID
	} else if len(activeStoreIDs) > 0 {
		tableItem.StoreID = &activeStoreIDs[0]
	}
	if len(activeStoreIDs) > 0 {
		var configs []model.StoreTableConfig
		if err := s.db.Where("store_id IN ? AND table_count > 0", activeStoreIDs).Order("store_id ASC").Find(&configs).Error; err != nil {
			return nil, err
		}
		configuredStoreID := uint(0)
		configuredCount := 0
		for _, config := range configs {
			var generated int64
			if err := s.db.Model(&model.StoreTable{}).
				Where("store_id = ? AND table_no BETWEEN 1 AND ?", config.StoreID, config.TableCount).
				Count(&generated).Error; err != nil {
				return nil, err
			}
			if generated >= int64(config.TableCount) {
				configuredStoreID = config.StoreID
				configuredCount = config.TableCount
				break
			}
		}
		if configuredCount > 0 {
			tableItem.StoreID = &configuredStoreID
			tableItem.Count = int64(configuredCount)
			finishQuickOnboardingItem(&tableItem, true, "已完成", fmt.Sprintf("已生成 %d 张桌码，可打印贴到对应桌台。", configuredCount))
		} else {
			finishQuickOnboardingItem(&tableItem, false, "未设置", "还没有生成可用的桌码，顾客无法按桌扫码点单。")
		}
	} else {
		finishQuickOnboardingItem(&tableItem, false, "未设置", "先创建并启用门店，再设置桌台数量并生成桌码。")
	}

	paymentItem := quickOnboardingItem("payment", "收款方式", true, "去设置收款", "/merchant/payment-settings", "/m/merchant/quick-onboarding#payment")
	var payment model.MerchantPaymentConfig
	err := s.db.Where("merchant_id = ?", merchantID).First(&payment).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		finishQuickOnboardingItem(&paymentItem, false, "未配置", "还没有提交商家收款码，顾客付款页不会展示收款入口。")
	case err != nil:
		return nil, err
	case payment.Mode != "direct":
		finishQuickOnboardingItem(&paymentItem, false, "未启用", "当前不是商家收款码模式；试点请改用商家自己的收款码。")
	case strings.TrimSpace(payment.AlipayQRCode) == "" && strings.TrimSpace(payment.WechatQRCode) == "":
		finishQuickOnboardingItem(&paymentItem, false, "未配置", "还没有支付宝或微信收款码。")
	case payment.AuditStatus == "pending":
		finishQuickOnboardingItem(&paymentItem, false, "待审核", "收款码已提交，平台审核通过并启用后顾客才能看到。")
	case payment.AuditStatus == "rejected":
		reason := "收款配置审核未通过，请修改后重新提交。"
		if strings.TrimSpace(payment.AuditRemark) != "" {
			reason = "收款配置审核未通过：" + strings.TrimSpace(payment.AuditRemark)
		}
		finishQuickOnboardingItem(&paymentItem, false, "审核未通过", reason)
	case payment.AuditStatus != "approved" || payment.Status != "enabled":
		finishQuickOnboardingItem(&paymentItem, false, "未启用", "收款码尚未审核通过并启用，顾客付款页不会展示。")
	default:
		finishQuickOnboardingItem(&paymentItem, true, "已完成", "顾客会看到商家收款码；顾客标记付款后，商家仍须核对实际到账再确认收款。")
	}

	couponItem := quickOnboardingItem("coupons", "优惠券 / 活动", false, "去设置活动", "/merchant/promotions", "/m/merchant/coupons")
	var promotionCount int64
	if err := s.db.Model(&model.Promotion{}).
		Where("merchant_id = ? AND status = ? AND (valid_from IS NULL OR valid_from <= ?) AND (valid_to IS NULL OR valid_to >= ?)", merchantID, "published", now, now).
		Count(&promotionCount).Error; err != nil {
		return nil, err
	}
	var shareConfigCount int64
	if err := s.db.Model(&model.ShareActivityConfig{}).
		Where("merchant_id = ? AND enabled = ? AND status = ?", merchantID, true, "active").
		Count(&shareConfigCount).Error; err != nil {
		return nil, err
	}
	var couponCount int64
	if err := s.db.Model(&model.ReferralCoupon{}).
		Where("merchant_id = ? AND status = ? AND (valid_from IS NULL OR valid_from <= ?) AND (valid_to IS NULL OR valid_to >= ?)", merchantID, "unused", now, now).
		Count(&couponCount).Error; err != nil {
		return nil, err
	}
	couponItem.Count = promotionCount + shareConfigCount + couponCount
	if couponItem.Count > 0 {
		finishQuickOnboardingItem(&couponItem, true, "已配置", "已有当前有效的优惠活动或优惠券；没有也不影响正常点单。")
	} else {
		finishQuickOnboardingItem(&couponItem, false, "未配置", "可选：开业活动或老客优惠时再设置，不影响正常点单。")
	}

	items := []MerchantQuickOnboardingItem{storeItem, productItem, tableItem, paymentItem, couponItem}
	summary := &MerchantQuickOnboardingSummary{Items: items, GeneratedAt: now}
	for _, item := range items {
		if item.Required {
			summary.RequiredTotal++
			if item.Completed {
				summary.RequiredCompleted++
			}
		} else {
			summary.OptionalTotal++
			if item.Completed {
				summary.OptionalCompleted++
			}
		}
	}
	summary.ReadyToOpen = summary.RequiredTotal > 0 && summary.RequiredCompleted == summary.RequiredTotal
	return summary, nil
}
