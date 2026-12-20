package schema

import (
	"strings"
	"testing"
)

func TestPaymentMarkEventsV28Definition(t *testing.T) {
	if PaymentMarkEventsV28Version != "schema-v28-payment-mark-events-20261218" {
		t.Fatalf("v28 version=%q", PaymentMarkEventsV28Version)
	}
	if LatestVersion != AIRequestIdempotencyV29Version {
		t.Fatalf("LatestVersion=%q, want %q", LatestVersion, AIRequestIdempotencyV29Version)
	}
	if err := validatePaymentMarkEventsV28Definition(); err != nil {
		t.Fatal(err)
	}
	if len(paymentMarkEventsV28Statements) != 2 || len(paymentMarkEventsV28NewTables) != 1 ||
		len(paymentMarkEventsV28NewColumns) != 3 {
		t.Fatalf("unexpected v28 inventory: %d statements, %d tables, %d columns",
			len(paymentMarkEventsV28Statements), len(paymentMarkEventsV28NewTables), len(paymentMarkEventsV28NewColumns))
	}
	joined := strings.Join(paymentMarkEventsV28Statements, "\n")
	for _, want := range []string{
		"CREATE TABLE `order_payment_mark_events`",
		"UNIQUE KEY `uk_payment_mark_event_cycle_type` (`order_id`,`cycle`,`event_type`)",
		"ON UPDATE RESTRICT ON DELETE RESTRICT",
		"`payment_mark_previous_status` varchar(20)",
		"`payment_mark_deadline_at` datetime(3) DEFAULT NULL",
		"`payment_mark_cycle` bigint unsigned NOT NULL DEFAULT '0'",
		"idx_orders_payment_mark_expiry",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("v28 definition missing %q", want)
		}
	}
	// No backfill and no guessed historical source status.
	for _, stmt := range paymentMarkEventsV28Statements {
		upper := strings.ToUpper(stmt)
		if strings.HasPrefix(upper, "UPDATE ") || strings.Contains(upper, "INSERT INTO") {
			t.Fatalf("v28 must not backfill historical rows: %s", stmt)
		}
	}
	if strings.Contains(joined, "`updated_at`") {
		t.Fatal("append-only event table must not carry updated_at")
	}
}
