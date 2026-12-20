package schema

import "testing"

func TestDynamicPaymentV25Definition(t *testing.T) {
	if DynamicPaymentV25Version != "schema-v25-dynamic-payment-20261207" {
		t.Fatalf("v25 version=%q", DynamicPaymentV25Version)
	}
	if LatestVersion != AIRequestIdempotencyV29Version {
		t.Fatalf("LatestVersion=%q, want %q", LatestVersion, DynamicPaymentV25Version)
	}
	if err := validateDynamicPaymentV25Definition(); err != nil {
		t.Fatal(err)
	}
	if len(dynamicPaymentV25Statements) != 2 || len(dynamicPaymentV25NewTables) != 2 {
		t.Fatalf("unexpected v25 inventory: %d statements, %d tables", len(dynamicPaymentV25Statements), len(dynamicPaymentV25NewTables))
	}
}
