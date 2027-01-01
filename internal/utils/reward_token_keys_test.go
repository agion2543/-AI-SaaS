package utils

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestParseRewardTokenKeys(t *testing.T) {
	key1 := make([]byte, 32)
	key2 := make([]byte, 32)
	for i := range key1 {
		key1[i] = byte(i + 1)
		key2[i] = byte(50 + i)
	}
	raw := "1:" + base64.StdEncoding.EncodeToString(key1) + ",2:" + base64.StdEncoding.EncodeToString(key2)
	keys, err := ParseRewardTokenKeys(raw, 2)
	if err != nil || len(keys) != 2 {
		t.Fatalf("parse keys=%d err=%v", len(keys), err)
	}
	bad := []string{
		"",
		"1:short",
		"1:" + base64.RawStdEncoding.EncodeToString(key1),
		"1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)),
		"1:" + base64.StdEncoding.EncodeToString(key1) + ",1:" + base64.StdEncoding.EncodeToString(key2),
		" 1:" + base64.StdEncoding.EncodeToString(key1),
	}
	for _, raw := range bad {
		if _, err := ParseRewardTokenKeys(raw, 1); err == nil {
			t.Fatalf("bad mapping accepted: %q", raw)
		} else if strings.Contains(err.Error(), base64.StdEncoding.EncodeToString(key1)) {
			t.Fatalf("error leaks key material: %v", err)
		}
	}
	if _, err := ParseRewardTokenKeys(raw, 3); err == nil {
		t.Fatal("missing current version accepted")
	}
}

func TestEncryptStringWithAAD(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 7)
	}
	aad := []byte("experience-reward-claim:v1:1:2:3:key")
	encoded, err := EncryptStringWithAAD(key, "sqr_secret", aad)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := DecryptStringWithAAD(key, encoded, aad)
	if err != nil || plain != "sqr_secret" {
		t.Fatalf("plain=%q err=%v", plain, err)
	}
	if _, err := DecryptStringWithAAD(key, encoded, []byte("other")); err == nil {
		t.Fatal("AAD mismatch accepted")
	}
}
