package schema

import (
	"strings"
	"testing"
)

func TestPaymentEvidenceV33Definition(t *testing.T) {
	if err := validatePaymentEvidenceV33Definition(); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(paymentEvidenceV33Statements, "\n")
	for _, want := range []string{
		"ALTER TABLE `merchant_payment_configs` ADD COLUMN `account_type` varchar(20)",
		"ALTER TABLE `payment_records` ADD COLUMN `evidence_note` varchar(500)",
		"ADD COLUMN `actual_amount_cents` bigint",
		"ADD COLUMN `evidence_paid_at` datetime(3) DEFAULT NULL",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("v33 statements missing %q", want)
		}
	}
	if LatestVersion != ExperienceStorefrontV35Version {
		t.Fatalf("LatestVersion = %q", LatestVersion)
	}
}
