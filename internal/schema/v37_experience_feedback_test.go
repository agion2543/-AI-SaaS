package schema

import (
	"strings"
	"testing"
)

func TestExperienceFeedbackV37Definition(t *testing.T) {
	if err := validateExperienceFeedbackV37Definition(); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(experienceFeedbackV37Statements, "\n")
	for _, want := range []string{
		"CREATE TABLE `experience_feedbacks`",
		"`category` varchar(32)",
		"`status` varchar(16) COLLATE utf8mb4_unicode_ci NOT NULL DEFAULT 'pending'",
		"KEY `idx_experience_feedback_scope` (`merchant_id`,`store_id`,`status`,`created_at`)",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("v37 statements missing %q", want)
		}
	}
	if LatestVersion != ExperienceFeedbackV37Version {
		t.Fatalf("LatestVersion = %q", LatestVersion)
	}
}
