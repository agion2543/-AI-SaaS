package schema

import (
	"strings"
	"testing"
)

func TestPartnerFeedbackV30Definition(t *testing.T) {
	if err := validatePartnerFeedbackV30Definition(); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(partnerFeedbackV30Statements, "\n")
	for _, want := range []string{
		"CREATE TABLE `partner_feedback_tickets`",
		"`token_hash` varchar(64)",
		"UNIQUE KEY `uk_partner_feedback_token_hash` (`token_hash`)",
		"`merchant_id` bigint unsigned NOT NULL",
		"`expires_at` datetime(3) NOT NULL",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("v30 statements missing %q", want)
		}
	}
	if LatestVersion != ExperienceStorefrontV35Version {
		t.Fatalf("LatestVersion = %q", LatestVersion)
	}
}
