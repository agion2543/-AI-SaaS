package service

import (
	"context"
	"testing"
)

func TestAIIdempotencyIdentityValidation(t *testing.T) {
	if _, _, err := aiIdempotencyIdentity(context.Background()); err == nil {
		t.Fatal("missing identity accepted")
	}
	ctx := context.WithValue(context.Background(), "ai_user_id", uint(7))
	ctx = context.WithValue(ctx, "ai_idempotency_key", "bad key!")
	if _, _, err := aiIdempotencyIdentity(ctx); err == nil {
		t.Fatal("invalid key accepted")
	}
	ctx = context.WithValue(ctx, "ai_idempotency_key", "123e4567-e89b-12d3-a456-426614174000")
	userID, key, err := aiIdempotencyIdentity(ctx)
	if err != nil || userID != 7 || key == "" {
		t.Fatalf("valid identity rejected: %d %q %v", userID, key, err)
	}
	if aiContentHash("s", AIRequest{UserPrompt: "a"}) == aiContentHash("s", AIRequest{UserPrompt: "b"}) {
		t.Fatal("content hash collision for different content")
	}
}
