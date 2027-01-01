package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ParseRewardTokenKeys parses "version:base64key,version:base64key".
// Errors name only the version and category, never key material.
func ParseRewardTokenKeys(raw string, currentVersion int) (map[int][]byte, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, errors.New("reward token keys: mapping is required")
	}
	if currentVersion <= 0 {
		return nil, errors.New("reward token keys: current version must be positive")
	}
	keys := map[int][]byte{}
	for _, entry := range strings.Split(raw, ",") {
		if entry == "" || strings.ContainsAny(entry, " \t\r\n") || strings.Count(entry, ":") != 1 {
			return nil, errors.New("reward token keys: malformed entry")
		}
		versionText, encoded, _ := strings.Cut(entry, ":")
		version, err := strconv.Atoi(versionText)
		if err != nil || version <= 0 || strconv.Itoa(version) != versionText {
			return nil, errors.New("reward token keys: invalid version")
		}
		if _, exists := keys[version]; exists {
			return nil, fmt.Errorf("reward token key version %d: duplicate version", version)
		}
		decoded, err := base64.StdEncoding.Strict().DecodeString(encoded)
		if err != nil {
			return nil, fmt.Errorf("reward token key version %d: invalid base64", version)
		}
		if len(decoded) != 32 {
			return nil, fmt.Errorf("reward token key version %d: key must decode to 32 bytes", version)
		}
		if base64.StdEncoding.EncodeToString(decoded) != encoded {
			return nil, fmt.Errorf("reward token key version %d: non-canonical base64", version)
		}
		allZero := true
		for _, b := range decoded {
			if b != 0 {
				allZero = false
				break
			}
		}
		if allZero {
			return nil, fmt.Errorf("reward token key version %d: placeholder key rejected", version)
		}
		keys[version] = decoded
	}
	if _, ok := keys[currentVersion]; !ok {
		return nil, fmt.Errorf("reward token key version %d: current version missing from mapping", currentVersion)
	}
	return keys, nil
}

func EncryptStringWithAAD(key []byte, plaintext string, aad []byte) (string, error) {
	if len(key) != 32 {
		return "", errInvalidAESSecret
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	payload := append(nonce, gcm.Seal(nil, nonce, []byte(plaintext), aad)...)
	return encryptedStringV1Prefix + base64.StdEncoding.EncodeToString(payload), nil
}

func DecryptStringWithAAD(key []byte, encoded string, aad []byte) (string, error) {
	if len(key) != 32 {
		return "", errInvalidAESSecret
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	version, payload, hasVersion := strings.Cut(encoded, ":")
	if !hasVersion || version != "v1" {
		return "", errUnsupportedCiphertext
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(data) < gcm.NonceSize()+gcm.Overhead() {
		return "", errMalformedCiphertext
	}
	plaintext, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], aad)
	if err != nil {
		return "", errCannotDecryptCiphertext
	}
	return string(plaintext), nil
}
