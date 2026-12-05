package service

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// Read-only data-quality checks for the super-admin (system_admin).
// Every check only counts and samples anomalous row ids; nothing is
// repaired, deleted, or backfilled automatically. Sample ids are capped
// and no customer phone or other personal data leaves this service.

const dataQualitySampleLimit = 20

type DataQualityCheck struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Severity    string `json:"severity"` // high | medium | low
	Description string `json:"description"`
	Count       int64  `json:"count"`
	SampleIDs   []uint `json:"sample_ids"`
	Source      string `json:"source"`
}

type DataQualityReport struct {
	GeneratedAt         time.Time          `json:"generated_at"`
	ReadOnly            bool               `json:"read_only"`
	TotalChecks         int                `json:"total_checks"`
	ChecksWithAnomalies int                `json:"checks_with_anomalies"`
	TotalAnomalies      int64              `json:"total_anomalies"`
	Checks              []DataQualityCheck `json:"checks"`
	Source              string             `json:"source"`
	Note                string             `json:"note"`
}

type dataQualityCheckDef struct {
	key, title, severity, description string
	// countSQL returns one row, one integer column.
	countSQL string
	// sampleSQL returns up to dataQualitySampleLimit ids, one per row.
	sampleSQL string
}

func dataQualityCheckDefs() []dataQualityCheckDef {
	return []dataQualityCheckDef{
		{
			key: "order_items_total_mismatch", title: "订单明细合计与订单金额不一致", severity: "high",
			description: "门店订单的 order_items 金额合计应等于订单 amount（优惠前总额）；无明细的历史订单不参与。",
			countSQL:    `SELECT COUNT(*) FROM orders o JOIN (SELECT order_id, SUM(amount) AS s FROM order_items GROUP BY order_id) i ON i.order_id = o.id WHERE o.order_type = 'store_order' AND i.s <> o.amount`,
			sampleSQL:   `SELECT o.id FROM orders o JOIN (SELECT order_id, SUM(amount) AS s FROM order_items GROUP BY order_id) i ON i.order_id = o.id WHERE o.order_type = 'store_order' AND i.s <> o.amount ORDER BY o.id LIMIT 20`,
		},
		{
			key: "order_item_line_mismatch", title: "订单明细行金额不一致", severity: "high",
			description: "明细行 amount 应等于 quantity × unit_price 且 quantity 大于 0。",
			countSQL:    `SELECT COUNT(*) FROM order_items WHERE quantity <= 0 OR amount <> quantity * unit_price`,
			sampleSQL:   `SELECT id FROM order_items WHERE quantity <= 0 OR amount <> quantity * unit_price ORDER BY id LIMIT 20`,
		},
		{
			key: "order_payable_mismatch", title: "订单应付金额不一致", severity: "high",
			description: "门店订单 total_amount 应等于 max(amount - discount_amount, 0)。",
			countSQL:    `SELECT COUNT(*) FROM orders WHERE order_type = 'store_order' AND total_amount <> CASE WHEN amount - discount_amount < 0 THEN 0 ELSE amount - discount_amount END`,
			sampleSQL:   `SELECT id FROM orders WHERE order_type = 'store_order' AND total_amount <> CASE WHEN amount - discount_amount < 0 THEN 0 ELSE amount - discount_amount END ORDER BY id LIMIT 20`,
		},
		{
			key: "refund_orphan_order", title: "退款记录无对应订单", severity: "high",
			description: "refund_records.order_id 应指向存在的订单。",
			countSQL:    `SELECT COUNT(*) FROM refund_records r LEFT JOIN orders o ON o.id = r.order_id WHERE o.id IS NULL`,
			sampleSQL:   `SELECT r.id FROM refund_records r LEFT JOIN orders o ON o.id = r.order_id WHERE o.id IS NULL ORDER BY r.id LIMIT 20`,
		},
		{
			key: "refund_merchant_mismatch", title: "退款商家与订单商家不一致", severity: "high",
			description: "退款记录 merchant_id 与原订单 merchant_id 应一致（两者均非空时）。",
			countSQL:    `SELECT COUNT(*) FROM refund_records r JOIN orders o ON o.id = r.order_id WHERE r.merchant_id IS NOT NULL AND o.merchant_id IS NOT NULL AND r.merchant_id <> o.merchant_id`,
			sampleSQL:   `SELECT r.id FROM refund_records r JOIN orders o ON o.id = r.order_id WHERE r.merchant_id IS NOT NULL AND o.merchant_id IS NOT NULL AND r.merchant_id <> o.merchant_id ORDER BY r.id LIMIT 20`,
		},
		{
			key: "refund_exceeds_order", title: "成功退款合计超过订单金额", severity: "high",
			description: "同一订单 status=success 的退款合计不应超过订单 total_amount。",
			countSQL:    `SELECT COUNT(*) FROM orders o JOIN (SELECT order_id, SUM(amount) AS s FROM refund_records WHERE status = 'success' GROUP BY order_id) r ON r.order_id = o.id WHERE r.s > o.total_amount`,
			sampleSQL:   `SELECT o.id FROM orders o JOIN (SELECT order_id, SUM(amount) AS s FROM refund_records WHERE status = 'success' GROUP BY order_id) r ON r.order_id = o.id WHERE r.s > o.total_amount ORDER BY o.id LIMIT 20`,
		},
		{
			key: "refunded_amount_mismatch", title: "订单已退款金额与成功退款合计不一致", severity: "medium",
			description: "orders.refunded_amount 应等于该订单 status=success 的退款合计。",
			countSQL:    `SELECT COUNT(*) FROM orders o LEFT JOIN (SELECT order_id, SUM(amount) AS s FROM refund_records WHERE status = 'success' GROUP BY order_id) r ON r.order_id = o.id WHERE o.refunded_amount <> COALESCE(r.s, 0)`,
			sampleSQL:   `SELECT o.id FROM orders o LEFT JOIN (SELECT order_id, SUM(amount) AS s FROM refund_records WHERE status = 'success' GROUP BY order_id) r ON r.order_id = o.id WHERE o.refunded_amount <> COALESCE(r.s, 0) ORDER BY o.id LIMIT 20`,
		},
		{
			key: "payment_orphan_order", title: "支付记录无对应订单", severity: "high",
			description: "payment_records.order_id 应指向存在的订单。",
			countSQL:    `SELECT COUNT(*) FROM payment_records p LEFT JOIN orders o ON o.id = p.order_id WHERE o.id IS NULL`,
			sampleSQL:   `SELECT p.id FROM payment_records p LEFT JOIN orders o ON o.id = p.order_id WHERE o.id IS NULL ORDER BY p.id LIMIT 20`,
		},
		{
			key: "payment_success_order_unpaid", title: "支付成功但订单未标记已付", severity: "high",
			description: "存在 status=success 支付记录的订单应有 paid_at；人工确认不等于渠道到账，此项只核对系统内一致性。",
			countSQL:    `SELECT COUNT(DISTINCT o.id) FROM payment_records p JOIN orders o ON o.id = p.order_id WHERE p.status = 'success' AND o.paid_at IS NULL`,
			sampleSQL:   `SELECT DISTINCT o.id FROM payment_records p JOIN orders o ON o.id = p.order_id WHERE p.status = 'success' AND o.paid_at IS NULL ORDER BY o.id LIMIT 20`,
		},
		{
			key: "paid_order_without_payment", title: "已付订单无成功支付记录", severity: "medium",
			description: "paid_at 非空且 total_amount 大于 0 的订单应有 status=success 的支付记录。",
			countSQL:    `SELECT COUNT(*) FROM orders o LEFT JOIN (SELECT order_id FROM payment_records WHERE status = 'success' GROUP BY order_id) p ON p.order_id = o.id WHERE o.paid_at IS NOT NULL AND o.total_amount > 0 AND p.order_id IS NULL`,
			sampleSQL:   `SELECT o.id FROM orders o LEFT JOIN (SELECT order_id FROM payment_records WHERE status = 'success' GROUP BY order_id) p ON p.order_id = o.id WHERE o.paid_at IS NOT NULL AND o.total_amount > 0 AND p.order_id IS NULL ORDER BY o.id LIMIT 20`,
		},
		{
			key: "payment_amount_mismatch", title: "成功支付合计与订单金额不一致", severity: "medium",
			description: "已付订单 status=success 的支付合计应等于 total_amount。",
			countSQL:    `SELECT COUNT(*) FROM orders o JOIN (SELECT order_id, SUM(amount) AS s FROM payment_records WHERE status = 'success' GROUP BY order_id) p ON p.order_id = o.id WHERE o.paid_at IS NOT NULL AND o.total_amount > 0 AND p.s <> o.total_amount`,
			sampleSQL:   `SELECT o.id FROM orders o JOIN (SELECT order_id, SUM(amount) AS s FROM payment_records WHERE status = 'success' GROUP BY order_id) p ON p.order_id = o.id WHERE o.paid_at IS NOT NULL AND o.total_amount > 0 AND p.s <> o.total_amount ORDER BY o.id LIMIT 20`,
		},
		{
			key: "coupon_used_without_order", title: "已核销券无使用订单或核销时间", severity: "high",
			description: "status=used 的优惠券应有 order_id 与 used_at。",
			countSQL:    `SELECT COUNT(*) FROM referral_coupons WHERE status = 'used' AND (order_id IS NULL OR used_at IS NULL)`,
			sampleSQL:   `SELECT id FROM referral_coupons WHERE status = 'used' AND (order_id IS NULL OR used_at IS NULL) ORDER BY id LIMIT 20`,
		},
		{
			key: "coupon_order_link_mismatch", title: "优惠券与使用订单关联不一致", severity: "high",
			description: "券 order_id 指向的订单应存在且其 referral_coupon_id 指回该券。",
			countSQL:    `SELECT COUNT(*) FROM referral_coupons c LEFT JOIN orders o ON o.id = c.order_id WHERE c.order_id IS NOT NULL AND (o.id IS NULL OR o.referral_coupon_id IS NULL OR o.referral_coupon_id <> c.id)`,
			sampleSQL:   `SELECT c.id FROM referral_coupons c LEFT JOIN orders o ON o.id = c.order_id WHERE c.order_id IS NOT NULL AND (o.id IS NULL OR o.referral_coupon_id IS NULL OR o.referral_coupon_id <> c.id) ORDER BY c.id LIMIT 20`,
		},
		{
			key: "coupon_locked_link_mismatch", title: "锁定券与占用订单关联不一致", severity: "high",
			description: "status=locked 的券应有 locked_order_id，且占用订单存在并指回该券。",
			countSQL:    `SELECT COUNT(*) FROM referral_coupons c LEFT JOIN orders o ON o.id = c.locked_order_id WHERE c.status = 'locked' AND (c.locked_order_id IS NULL OR o.id IS NULL OR o.referral_coupon_id IS NULL OR o.referral_coupon_id <> c.id)`,
			sampleSQL:   `SELECT c.id FROM referral_coupons c LEFT JOIN orders o ON o.id = c.locked_order_id WHERE c.status = 'locked' AND (c.locked_order_id IS NULL OR o.id IS NULL OR o.referral_coupon_id IS NULL OR o.referral_coupon_id <> c.id) ORDER BY c.id LIMIT 20`,
		},
		{
			key: "order_coupon_orphan", title: "订单优惠券不存在或商家不一致", severity: "high",
			description: "订单 referral_coupon_id 应指向存在且同商家的优惠券。",
			countSQL:    `SELECT COUNT(*) FROM orders o LEFT JOIN referral_coupons c ON c.id = o.referral_coupon_id WHERE o.referral_coupon_id IS NOT NULL AND (c.id IS NULL OR (o.merchant_id IS NOT NULL AND c.merchant_id <> o.merchant_id))`,
			sampleSQL:   `SELECT o.id FROM orders o LEFT JOIN referral_coupons c ON c.id = o.referral_coupon_id WHERE o.referral_coupon_id IS NOT NULL AND (c.id IS NULL OR (o.merchant_id IS NOT NULL AND c.merchant_id <> o.merchant_id)) ORDER BY o.id LIMIT 20`,
		},
		{
			key: "customer_profile_duplicate", title: "顾客档案重复", severity: "medium",
			description: "同一商家同一手机号只应有一条顾客档案（样本为商家 id）。",
			countSQL:    `SELECT COUNT(*) FROM (SELECT merchant_id, customer_phone FROM customer_profiles GROUP BY merchant_id, customer_phone HAVING COUNT(*) > 1) d`,
			sampleSQL:   `SELECT merchant_id FROM customer_profiles GROUP BY merchant_id, customer_phone HAVING COUNT(*) > 1 ORDER BY merchant_id LIMIT 20`,
		},
		{
			key: "customer_profile_aggregate_mismatch", title: "顾客档案聚合与有效订单不一致", severity: "medium",
			description: "档案 order_count/total_amount_cents 应等于该顾客有效门店订单（paid_at 非空且金额大于 0）的计数与合计；退款不扣减，与档案口径一致。",
			countSQL:    `SELECT COUNT(*) FROM customer_profiles p LEFT JOIN (SELECT merchant_id, customer_phone, COUNT(*) AS c, SUM(total_amount) AS s FROM orders WHERE order_type = 'store_order' AND paid_at IS NOT NULL AND total_amount > 0 AND customer_phone <> '' GROUP BY merchant_id, customer_phone) a ON a.merchant_id = p.merchant_id AND a.customer_phone = p.customer_phone WHERE p.order_count <> COALESCE(a.c, 0) OR p.total_amount_cents <> COALESCE(a.s, 0)`,
			sampleSQL:   `SELECT p.id FROM customer_profiles p LEFT JOIN (SELECT merchant_id, customer_phone, COUNT(*) AS c, SUM(total_amount) AS s FROM orders WHERE order_type = 'store_order' AND paid_at IS NOT NULL AND total_amount > 0 AND customer_phone <> '' GROUP BY merchant_id, customer_phone) a ON a.merchant_id = p.merchant_id AND a.customer_phone = p.customer_phone WHERE p.order_count <> COALESCE(a.c, 0) OR p.total_amount_cents <> COALESCE(a.s, 0) ORDER BY p.id LIMIT 20`,
		},
		{
			key: "customer_profile_invalid_phone", title: "顾客档案手机号格式异常", severity: "low",
			description: "顾客档案手机号应为 11 位；仅报告数量与档案 id，不返回手机号。",
			countSQL:    `SELECT COUNT(*) FROM customer_profiles WHERE LENGTH(customer_phone) <> 11`,
			sampleSQL:   `SELECT id FROM customer_profiles WHERE LENGTH(customer_phone) <> 11 ORDER BY id LIMIT 20`,
		},
		{
			key: "order_channel_invalid", title: "订单渠道来源缺失或非法", severity: "medium",
			description: "门店订单 channel 应为 store_qr、table 或 share。",
			countSQL:    `SELECT COUNT(*) FROM orders WHERE order_type = 'store_order' AND (channel IS NULL OR channel NOT IN ('store_qr', 'table', 'share'))`,
			sampleSQL:   `SELECT id FROM orders WHERE order_type = 'store_order' AND (channel IS NULL OR channel NOT IN ('store_qr', 'table', 'share')) ORDER BY id LIMIT 20`,
		},
		{
			key: "order_share_channel_without_code", title: "分享渠道订单无分享码", severity: "low",
			description: "channel=share 的订单应带 share_code，否则无法归因。",
			countSQL:    `SELECT COUNT(*) FROM orders WHERE order_type = 'store_order' AND channel = 'share' AND (share_code IS NULL OR share_code = '')`,
			sampleSQL:   `SELECT id FROM orders WHERE order_type = 'store_order' AND channel = 'share' AND (share_code IS NULL OR share_code = '') ORDER BY id LIMIT 20`,
		},
		{
			key: "coupon_channel_invalid", title: "优惠券渠道来源缺失或非法", severity: "low",
			description: "优惠券 channel_source 应为 table_code、poster、targeted 或 manual；空值在统计时按 manual 推断，此项提示补齐。",
			countSQL:    `SELECT COUNT(*) FROM referral_coupons WHERE channel_source IS NULL OR channel_source NOT IN ('table_code', 'poster', 'targeted', 'manual')`,
			sampleSQL:   `SELECT id FROM referral_coupons WHERE channel_source IS NULL OR channel_source NOT IN ('table_code', 'poster', 'targeted', 'manual') ORDER BY id LIMIT 20`,
		},
	}
}

// DataQualityReport runs every read-only check against db. It never
// writes: anomalies are reported for a human to judge, because some are
// historical rows that predate a wiring change rather than live defects.
func RunDataQualityChecks(db *gorm.DB) (*DataQualityReport, error) {
	if db == nil {
		return nil, errors.New("database is required")
	}
	report := &DataQualityReport{
		GeneratedAt: time.Now(),
		ReadOnly:    true,
		Source:      EvidenceSystemRecorded,
		Note:        "只读检查：异常只报告不自动改数据；样本 id 最多 20 个，不返回顾客手机号等个人信息。历史数据可能因早期未接线而被报告，需人工判断。",
	}
	for _, def := range dataQualityCheckDefs() {
		check := DataQualityCheck{
			Key: def.key, Title: def.title, Severity: def.severity,
			Description: def.description, SampleIDs: []uint{}, Source: EvidenceSystemRecorded,
		}
		if err := db.Raw(def.countSQL).Scan(&check.Count).Error; err != nil {
			return nil, err
		}
		if check.Count > 0 {
			if err := db.Raw(def.sampleSQL).Scan(&check.SampleIDs).Error; err != nil {
				return nil, err
			}
			if len(check.SampleIDs) > dataQualitySampleLimit {
				check.SampleIDs = check.SampleIDs[:dataQualitySampleLimit]
			}
			report.ChecksWithAnomalies++
			report.TotalAnomalies += check.Count
		}
		report.Checks = append(report.Checks, check)
	}
	report.TotalChecks = len(report.Checks)
	return report, nil
}
