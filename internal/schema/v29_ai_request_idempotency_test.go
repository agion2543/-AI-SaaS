package schema

import (
	"strings"
	"testing"
)

func TestAIRequestIdempotencyV29Definition(t *testing.T) {
	if err := validateAIRequestIdempotencyV29Definition(); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(aiRequestIdempotencyV29Statements, "\n")
	for _, want := range []string{
		"`request_key` varchar(64)",
		"`content_hash` char(64)",
		"`status` varchar(16)",
		"`result_text` text",
		"UNIQUE KEY `uk_ai_usage_idempotency` (`merchant_id`,`user_id`,`scenario`,`request_key`)",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("v29 statements missing %q", want)
		}
	}
}
