package schema

import (
	"strings"
	"testing"
)

func TestMerchantMonthlyGoalV31Definition(t *testing.T) {
	if err := validateMerchantMonthlyGoalV31Definition(); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(merchantMonthlyGoalV31Statements, "\n")
	for _, want := range []string{
		"CREATE TABLE `merchant_monthly_goals`",
		"`merchant_id` bigint unsigned NOT NULL",
		"`goal_month` varchar(7)",
		"`target_amount_cents` bigint NOT NULL",
		"UNIQUE KEY `uk_merchant_monthly_goals_scope` (`merchant_id`,`goal_month`)",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("v31 statements missing %q", want)
		}
	}
	if LatestVersion != ExperienceStorefrontV35Version {
		t.Fatalf("LatestVersion = %q", LatestVersion)
	}
}
