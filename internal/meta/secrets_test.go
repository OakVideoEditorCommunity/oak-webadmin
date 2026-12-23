package meta

import (
	"strings"
	"testing"
)

func TestPasswordHashAndVerification(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(hash, "correct horse") || !VerifyPassword(hash, "correct horse battery staple") {
		t.Fatal("password hash does not verify safely")
	}
	if VerifyPassword(hash, "wrong") || VerifyPassword("invalid", "correct horse battery staple") {
		t.Fatal("invalid password or hash was accepted")
	}
}

func TestSecretEncryptionRoundTripAndTamperDetection(t *testing.T) {
	key := make([]byte, 32)
	aead, err := newSecretCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := encryptSecret(aead, "strong-database-password")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(encrypted, "strong-database-password") {
		t.Fatal("plaintext password found in ciphertext")
	}
	decrypted, err := decryptSecret(aead, encrypted)
	if err != nil || decrypted != "strong-database-password" {
		t.Fatalf("decryptSecret() = %q, %v", decrypted, err)
	}
	encrypted = encrypted[:len(encrypted)-2] + "xx"
	if _, err := decryptSecret(aead, encrypted); err == nil {
		t.Fatal("tampered ciphertext was accepted")
	}
}
