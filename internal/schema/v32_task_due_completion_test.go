package schema

import (
	"strings"
	"testing"
)

func TestTaskDueCompletionV32Definition(t *testing.T) {
	if err := validateTaskDueCompletionV32Definition(); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(taskDueCompletionV32Statements, "\n")
	for _, want := range []string{
		"ALTER TABLE `ai_suggestion_executions`",
		"ADD COLUMN `due_at` datetime(3) DEFAULT NULL",
		"ADD COLUMN `completion_note` varchar(1000)",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("v32 statements missing %q", want)
		}
	}
	if LatestVersion != ExperienceStorefrontV35Version {
		t.Fatalf("LatestVersion = %q", LatestVersion)
	}
}
