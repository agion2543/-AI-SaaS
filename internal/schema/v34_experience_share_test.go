package schema

import (
	"strings"
	"testing"
)

func TestExperienceShareV34Definition(t *testing.T) {
	if err := validateExperienceShareV34Definition(); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(experienceShareV34Statements, "\n")
	for _, want := range []string{
		"CREATE TABLE `experience_share_configs`",
		"CREATE TABLE `experience_share_events`",
		"CREATE TABLE `experience_order_connections`",
		"CREATE TABLE `experience_external_orders`",
		"UNIQUE KEY `idx_experience_external_ref` (`merchant_id`,`store_id`,`provider`,`external_ref`)",
		"UNIQUE KEY `idx_experience_external_code` (`share_code`)",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("v34 statements missing %q", want)
		}
	}
	if LatestVersion != ExperienceStorefrontV35Version {
		t.Fatalf("LatestVersion = %q", LatestVersion)
	}
}
