package schema

import (
	"strings"
	"testing"
)

func TestSuggestionActionV27Definition(t *testing.T) {
	if SuggestionActionV27Version != "schema-v27-suggestion-action-20261209" {
		t.Fatalf("v27 version=%q", SuggestionActionV27Version)
	}
	if LatestVersion != AIRequestIdempotencyV29Version {
		t.Fatalf("LatestVersion=%q, want %q", LatestVersion, SuggestionActionV27Version)
	}
	if err := validateSuggestionActionV27Definition(); err != nil {
		t.Fatal(err)
	}
	if len(suggestionActionV27Statements) != 2 || len(suggestionActionV27NewColumns) != 9 {
		t.Fatalf("unexpected v27 inventory: %d statements, %d columns", len(suggestionActionV27Statements), len(suggestionActionV27NewColumns))
	}
	// Historical rows keep merchant visibility by default; migration must
	// not batch-hide or batch-publish them.
	if !strings.Contains(suggestionActionV27Statements[0], "DEFAULT 'merchant_visible'") {
		t.Fatal("v27 visibility default must preserve historical merchant visibility")
	}
	for _, stmt := range suggestionActionV27Statements {
		if strings.Contains(strings.ToUpper(stmt), "UPDATE ") {
			t.Fatalf("v27 must not batch-update historical rows: %s", stmt)
		}
	}
}
