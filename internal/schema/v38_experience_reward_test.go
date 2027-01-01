package schema

import (
	"strings"
	"testing"
)

func TestExperienceRewardV38Definition(t *testing.T) {
	if err := validateExperienceRewardV38Definition(); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(experienceRewardV38Statements, "\n")
	for _, want := range []string{
		"CREATE TABLE `experience_rewards`",
		"CREATE TABLE `experience_reward_claims`",
		"`active_store_id` bigint unsigned GENERATED ALWAYS AS (CASE WHEN `enabled` = 1 THEN `store_id` ELSE NULL END) STORED",
		"UNIQUE KEY `uk_reward_active_store` (`active_store_id`)",
		"UNIQUE KEY `uk_claim_idempotency` (`merchant_id`,`store_id`,`idempotency_key`)",
		"`valid_from` datetime(3) DEFAULT NULL",
		"`expires_at` datetime(3) NOT NULL",
		"`handled_at` datetime(3) DEFAULT NULL",
		"FOREIGN KEY (`reward_id`) REFERENCES `experience_rewards` (`id`) ON UPDATE RESTRICT ON DELETE RESTRICT",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("v38 statements missing %q", want)
		}
	}
	if strings.Contains(joined, "stock") || strings.Contains(joined, "inventory") {
		t.Fatal("v38 must not add inventory fields")
	}
	if LatestVersion != ExperienceRewardV38Version {
		t.Fatalf("LatestVersion = %q", LatestVersion)
	}
}
