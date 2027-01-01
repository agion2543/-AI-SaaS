package schema

import (
	"strings"
	"testing"
)

func TestExperienceHubV36Definition(t *testing.T) {
	if err := validateExperienceHubV36Definition(); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(experienceHubV36Statements, "\n")
	for _, want := range []string{
		"ALTER TABLE `experience_share_configs`",
		"ADD COLUMN `entries` text",
		"ADD COLUMN `coupon_enabled` tinyint(1) NOT NULL DEFAULT 0",
		"ADD COLUMN `coupon_title` varchar(120)",
		"ADD COLUMN `coupon_amount` bigint",
		"ADD COLUMN `coupon_threshold` bigint",
		"ADD COLUMN `coupon_valid_days` int",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("v36 statements missing %q", want)
		}
	}
	if LatestVersion != ExperienceFeedbackV37Version {
		t.Fatalf("LatestVersion = %q", LatestVersion)
	}
}
