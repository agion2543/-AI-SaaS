package service

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"go-web-gin-health/internal/model"
)

type MerchantNotificationItem struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
	PCPath     string    `json:"pc_path"`
	MobilePath string    `json:"mobile_path"`
}

type MerchantNotificationCenter struct {
	Items       []MerchantNotificationItem `json:"items"`
	Total       int                        `json:"total"`
	GeneratedAt time.Time                  `json:"generated_at"`
}

// MerchantNotifications aggregates existing records only. It does not create
// a second announcement system or send SMS/WeChat messages. Staff receive
// announcements and actionable order reminders, never tickets or subscription
// management notices.
func (s *MerchantService) MerchantNotifications(merchantID uint, isStaff bool) (*MerchantNotificationCenter, error) {
	if merchantID == 0 || s == nil || s.db == nil {
		return nil, errors.New("商家信息不存在")
	}
	var merchant model.Merchant
	if err := s.db.First(&merchant, merchantID).Error; err != nil {
		return nil, errors.New("商家信息不存在")
	}
	now := time.Now()
	items := []MerchantNotificationItem{}

	var announcements []model.Announcement
	if err := s.db.Model(&model.Announcement{}).
		Where("status = ?", model.AnnouncementStatusPublished).
		Where("COALESCE(publish_at, published_at) <= ?", now).
		Where("effective_from IS NULL OR effective_from <= ?", now).
		Where("effective_to IS NULL OR effective_to >= ?", now).
		Order("COALESCE(publish_at, published_at) DESC, id DESC").Limit(20).
		Find(&announcements).Error; err != nil {
		return nil, err
	}
	for _, row := range announcements {
		created := row.CreatedAt
		if row.PublishAt != nil {
			created = *row.PublishAt
		} else if row.PublishedAt != nil {
			created = *row.PublishedAt
		}
		items = append(items, MerchantNotificationItem{
			ID: fmt.Sprintf("announcement:%d", row.ID), Kind: "announcement",
			Title: row.Title, Body: row.Body, CreatedAt: created,
			PCPath: "/merchant/announcements", MobilePath: "/m/merchant/notifications",
		})
	}

	// Paused/pending/suspended merchants cannot access operating data; keep
	// order counts out for them just as the protected order routes do.
	canSeeOrders := merchant.Status == "active" && merchant.SubscriptionStatus != "paused"
	if canSeeOrders {
		summary, err := NewOrderService(s.db).MerchantOrderAlertSummary(merchantID)
		if err != nil {
			return nil, err
		}
		if summary.Total > 0 {
			created := summary.GeneratedAt
			if summary.Latest != nil {
				created = summary.Latest.UpdatedAt
			}
			items = append(items, MerchantNotificationItem{
				ID:   fmt.Sprintf("orders:%d:%d:%d", summary.PaymentConfirmation, summary.Acceptance, summary.Fulfillment),
				Kind: "order", Title: fmt.Sprintf("待处理订单 %d 单", summary.Total),
				Body:      fmt.Sprintf("待核对收款 %d 单，待接单 %d 单，制作中/待出餐 %d 单。", summary.PaymentConfirmation, summary.Acceptance, summary.Fulfillment),
				CreatedAt: created, PCPath: "/merchant/orders", MobilePath: "/m/merchant/orders",
			})
		}
	}

	if !isStaff {
		var tickets []model.SupportTicket
		if err := s.db.Where("merchant_id = ? AND (reply <> '' OR status IN ?)", merchantID, []string{"in_progress", "resolved", "closed"}).
			Order("updated_at DESC, id DESC").Limit(20).Find(&tickets).Error; err != nil {
			return nil, err
		}
		for _, row := range tickets {
			body := row.Reply
			if body == "" {
				body = "工单状态已更新，请查看详情。"
			}
			items = append(items, MerchantNotificationItem{
				ID:   fmt.Sprintf("ticket:%d:%s:%d", row.ID, row.Status, row.UpdatedAt.Unix()),
				Kind: "ticket", Title: "工单有新进展：" + row.Title, Body: body,
				CreatedAt: row.UpdatedAt, PCPath: "/merchant/tickets", MobilePath: "/m/merchant/tickets",
			})
		}

		expiry := merchant.SubscriptionExpireAt
		if expiry == nil {
			expiry = merchant.SubscriptionExpiredAt
		}
		if merchant.SubscriptionStatus == "active" && expiry != nil && !expiry.After(now.AddDate(0, 0, 7)) {
			title := "订阅即将到期"
			body := "订阅将在 7 天内到期，请提前续费，避免影响使用。"
			if !expiry.After(now) {
				title = "订阅已到期"
				body = "当前为只读模式，续费后可恢复经营处理。"
			}
			items = append(items, MerchantNotificationItem{
				ID: fmt.Sprintf("subscription:%d", expiry.Unix()), Kind: "subscription",
				Title: title, Body: body, CreatedAt: *expiry,
				PCPath: "/merchant/subscription", MobilePath: "/m/merchant/subscription",
			})
		}
	}

	sort.SliceStable(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
	if len(items) > 50 {
		items = items[:50]
	}
	return &MerchantNotificationCenter{Items: items, Total: len(items), GeneratedAt: now}, nil
}
