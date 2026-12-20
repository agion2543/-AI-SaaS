package schema

import "testing"

func TestPlatformMatrixV26Definition(t *testing.T) {
	if PlatformMatrixV26Version != "schema-v26-platform-matrix-20261209" {
		t.Fatalf("v26 version=%q", PlatformMatrixV26Version)
	}
	if LatestVersion != AIRequestIdempotencyV29Version {
		t.Fatalf("LatestVersion=%q, want %q", LatestVersion, PlatformMatrixV26Version)
	}
	if err := validatePlatformMatrixV26Definition(); err != nil {
		t.Fatal(err)
	}
	if len(platformMatrixV26Statements) != 2 || len(platformMatrixV26NewTables) != 2 {
		t.Fatalf("unexpected v26 inventory: %d statements, %d tables", len(platformMatrixV26Statements), len(platformMatrixV26NewTables))
	}
}
