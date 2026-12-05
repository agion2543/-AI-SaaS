package service

import (
	"strings"
	"testing"
	"time"

	"go-web-gin-health/internal/model"
)

// Phase3 数据口径：营业额/诊断按确认收款时间（paid_at，北京时间）归属，
// 与经营看板/同环比/对账导出一致；按下单时间归属的旧口径不得回来。
func TestTurnoverAndDiagnosticsAttributeByPaidAt(t *testing.T) {
	db := newTradeAmountTestDB(t)
	merchant := model.Merchant{Name: "口径商家", Status: "active", SubscriptionStatus: "active"}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(beijingTimeZone)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijingTimeZone)
	paidToday := todayStart.Add(10 * time.Hour)
	createdLongAgo := todayStart.AddDate(0, 0, -60)
	paidLongAgo := todayStart.AddDate(0, 0, -60).Add(10 * time.Hour)
	orders := []model.Order{
		// 下单很久以前、今天确认收款：计入今日/近30天。
		{OrderNo: "METRIC-PAID-TODAY", OrderType: "store_order", MerchantID: &merchant.ID, CustomerPhone: "13800000011", TotalAmount: 1000, PaidAt: &paidToday, Status: "completed", Channel: "store_qr", BaseModel: model.BaseModel{CreatedAt: createdLongAgo}},
		// 今天下单、收款时间在60天前（异常回填）：不计入今日/近30天。
		{OrderNo: "METRIC-PAID-OLD", OrderType: "store_order", MerchantID: &merchant.ID, CustomerPhone: "13800000012", TotalAmount: 2000, PaidAt: &paidLongAgo, Status: "completed", Channel: "store_qr", BaseModel: model.BaseModel{CreatedAt: now}},
		// 顾客已标记付款待核对：PaidAt 为空，永不计入交易额。
		{OrderNo: "METRIC-CONFIRMING", OrderType: "store_order", MerchantID: &merchant.ID, CustomerPhone: "13800000013", TotalAmount: 3000, Status: "payment_confirming", Channel: "store_qr", BaseModel: model.BaseModel{CreatedAt: now}},
	}
	for i := range orders {
		if err := db.Create(&orders[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	service := NewMerchantService(nil, db)
	turnover, err := service.MerchantTurnover(merchant.ID, todayStart.Format("2006-01-02"), todayStart.Format("2006-01-02"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if turnover["order_count"] != int64(1) || turnover["trade_amount"] != int64(1000) {
		t.Fatalf("turnover=%#v, want only paid-today order", turnover)
	}
	if turnover["source"] != EvidenceSystemRecorded {
		t.Fatalf("turnover source=%v", turnover["source"])
	}
	defs, ok := turnover["definitions"].(map[string]string)
	if !ok || !strings.Contains(defs["trade_amount"], "人工确认收款不等于支付渠道自动到账") || !strings.Contains(defs["by_channel"], "点击不等于成交") {
		t.Fatalf("turnover definitions=%#v", turnover["definitions"])
	}
	diagnostics, err := service.MerchantBasicDiagnostics(merchant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics["recent_30d_order_count"] != int64(1) || diagnostics["recent_30d_sales_amount"] != int64(1000) {
		t.Fatalf("diagnostics=%#v, want recent30 by paid_at", diagnostics)
	}
	if diagnostics["source"] != EvidenceSystemRecorded {
		t.Fatalf("diagnostics source=%v", diagnostics["source"])
	}
}

// 沉睡口径：基础诊断与经营看板分层一致——最后有效交易距今>=31个
// 北京时间自然日；0元已付不算有效交易，30天整不算沉睡。
func TestBasicDiagnosticsDormantMatchesTierDefinition(t *testing.T) {
	db := newTradeAmountTestDB(t)
	merchant := model.Merchant{Name: "沉睡口径商家", Status: "active", SubscriptionStatus: model.MerchantSubscriptionStatusFree}
	if err := db.Create(&merchant).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(beijingTimeZone)
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, beijingTimeZone)
	paid31 := todayStart.AddDate(0, 0, -31).Add(23 * time.Hour) // 31个自然日前晚间：沉睡
	paid30 := todayStart.AddDate(0, 0, -30).Add(time.Hour)      // 30个自然日前：不沉睡
	paidZero := todayStart.AddDate(0, 0, -90)                    // 0元已付：非有效交易
	orders := []model.Order{
		{OrderNo: "DORM-31", OrderType: "store_order", MerchantID: &merchant.ID, CustomerPhone: "13800000021", TotalAmount: 100, PaidAt: &paid31, Status: "completed"},
		{OrderNo: "DORM-30", OrderType: "store_order", MerchantID: &merchant.ID, CustomerPhone: "13800000022", TotalAmount: 100, PaidAt: &paid30, Status: "completed"},
		{OrderNo: "DORM-ZERO", OrderType: "store_order", MerchantID: &merchant.ID, CustomerPhone: "13800000023", TotalAmount: 0, PaidAt: &paidZero, Status: "completed"},
	}
	for i := range orders {
		if err := db.Create(&orders[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	diagnostics, err := NewMerchantService(nil, db).MerchantBasicDiagnostics(merchant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics["dormant_customer_count"] != int64(1) {
		t.Fatalf("dormant=%v, want 1 (only 31-day valid trade)", diagnostics["dormant_customer_count"])
	}
}
