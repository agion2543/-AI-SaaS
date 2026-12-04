package service

import (
	"encoding/json"
	"strings"
	"testing"

	"go-web-gin-health/internal/model"
)

// TestAppendAuditTxStoresIPTruncatedUAAndWhitelistedDetail locks the audit
// completeness policy: actor IP and a truncated user-agent are stored, the
// Detail keeps only the server purpose plus numeric/boolean/status summary
// fields, and names, phone numbers, passwords, tokens and free-text
// remarks/reasons never enter the audit row.
func TestAppendAuditTxStoresIPTruncatedUAAndWhitelistedDetail(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatalf("migrate synthetic audit table: %v", err)
	}
	merchantID := uint(27)
	longUA := strings.Repeat("synthetic-agent/", 40)
	event := AuditEvent{
		Actor: AuditActor{ID: 42, Type: "merchant_admin", IP: "192.0.2.44", UserAgent: longUA},
		Input: AuditRecordInput{
			Action:     "merchant_order_refund",
			TargetType: "order",
			TargetID:   81,
			TargetName: "synthetic customer 13800138000",
			MerchantID: &merchantID,
			Detail: map[string]interface{}{
				"purpose":       "caller supplied purpose must be ignored",
				"amount_cents":  int64(1200),
				"count":         2,
				"full_refund":   true,
				"status_before": "accepted",
				"status_after":  "13800138000",
				"reason":        "synthetic customer note",
				"remark":        "synthetic remark 13800138000",
				"phone":         "13800138000",
				"password":      "synthetic-password",
				"token":         "synthetic-token",
				"amount":        "13800138000",
			},
		},
	}
	if err := AppendAuditTx(db, event); err != nil {
		t.Fatalf("append synthetic audit event: %v", err)
	}
	var log model.AuditLog
	if err := db.First(&log).Error; err != nil {
		t.Fatalf("load synthetic audit event: %v", err)
	}
	if log.ActorID != 42 || log.ActorType != "merchant_admin" || log.Action != "merchant_order_refund" || log.TargetType != "order" || log.TargetID != 81 || log.MerchantID == nil || *log.MerchantID != merchantID || log.CreatedAt.IsZero() {
		t.Fatalf("audit identifiers/time not preserved: %+v", log)
	}
	if log.ActorName != "" || log.TargetName != "" {
		t.Errorf("audit must not store actor/target names: %+v", log)
	}
	if log.IP != "192.0.2.44" {
		t.Errorf("audit must store the actor IP, got %q", log.IP)
	}
	if len([]rune(log.UserAgent)) != 255 || !strings.HasPrefix(longUA, log.UserAgent) {
		t.Errorf("audit user-agent must be truncated to 255 runes, got %d runes", len([]rune(log.UserAgent)))
	}
	var detail map[string]interface{}
	if err := json.Unmarshal([]byte(log.Detail), &detail); err != nil {
		t.Fatalf("decode audit detail %q: %v", log.Detail, err)
	}
	if detail["purpose"] != "商家退款处理" || detail["amount_cents"] != float64(1200) || detail["count"] != float64(2) || detail["full_refund"] != true || detail["status_before"] != "accepted" {
		t.Errorf("audit detail must keep purpose and whitelisted summary fields, got %s", log.Detail)
	}
	for _, forbidden := range []string{"13800138000", "customer note", "synthetic remark", "synthetic-password", "synthetic-token", "reason", "remark", "phone", "password", "token", "status_after", "caller supplied"} {
		if strings.Contains(log.Detail, forbidden) {
			t.Errorf("audit detail leaked %q: %s", forbidden, log.Detail)
		}
	}
	if _, ok := detail["amount"]; ok {
		t.Errorf("string amount must be dropped from audit detail: %s", log.Detail)
	}
}

// TestAppendAuditTxDropsNonIPActorAddress ensures arbitrary caller text
// cannot be stuffed into the IP column.
func TestAppendAuditTxDropsNonIPActorAddress(t *testing.T) {
	db := newOrderBoundaryTestDB(t)
	if err := db.AutoMigrate(&model.AuditLog{}); err != nil {
		t.Fatalf("migrate synthetic audit table: %v", err)
	}
	event := AuditEvent{
		Actor: AuditActor{ID: 42, Type: "merchant_admin", IP: "13800138000", UserAgent: "synthetic-agent"},
		Input: AuditRecordInput{Action: "merchant_order_refund", TargetType: "order", TargetID: 81},
	}
	if err := AppendAuditTx(db, event); err != nil {
		t.Fatalf("append synthetic audit event: %v", err)
	}
	var log model.AuditLog
	if err := db.First(&log).Error; err != nil {
		t.Fatalf("load synthetic audit event: %v", err)
	}
	if log.IP != "" || log.UserAgent != "synthetic-agent" {
		t.Errorf("non-IP actor address must be dropped while UA is kept: %+v", log)
	}
	if log.Detail != `{"purpose":"商家退款处理"}` {
		t.Errorf("audit without whitelisted detail must store only the purpose, got %s", log.Detail)
	}
}
