package schema

import (
	"strings"
	"testing"
)

func TestExperienceStorefrontV35Definition(t *testing.T) {
	if err := validateExperienceStorefrontV35Definition(); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(experienceStorefrontV35Statements, "\n")
	for _, want := range []string{
		"ALTER TABLE `experience_share_configs`",
		"ADD COLUMN `logo_url` varchar(1000)",
		"ADD COLUMN `intro` varchar(500)",
		"ADD COLUMN `brand_color` varchar(16)",
		"ADD COLUMN `order_entry_url` varchar(1000)",
		"DEFAULT NULL",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("v35 statements missing %q", want)
		}
	}
	if LatestVersion != ExperienceStorefrontV35Version {
		t.Fatalf("LatestVersion = %q", LatestVersion)
	}
}
