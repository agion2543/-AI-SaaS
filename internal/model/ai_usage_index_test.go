package model

import (
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

func TestMerchantAIUsageLogIdempotencyCompositeIndex(t *testing.T) {
	s, err := schema.Parse(&MerchantAIUsageLog{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	var idx *schema.Index
	for _, candidate := range s.ParseIndexes() {
		if candidate.Name == "uk_ai_usage_idempotency" {
			idx = candidate
		}
	}
	if idx == nil {
		t.Fatal("uk_ai_usage_idempotency index missing")
	}
	if idx.Class != "UNIQUE" {
		t.Fatalf("index class=%q, want UNIQUE", idx.Class)
	}
	want := []string{"merchant_id", "user_id", "scenario", "request_key"}
	if len(idx.Fields) != len(want) {
		t.Fatalf("index fields=%d, want %d", len(idx.Fields), len(want))
	}
	for i, f := range idx.Fields {
		if f.DBName != want[i] {
			t.Fatalf("index field %d=%q, want %q", i, f.DBName, want[i])
		}
	}
}
