package service

import (
	"encoding/base64"
	"testing"
)

func TestGeneratePasswordIsStrongAndUnique(t *testing.T) {
	first, err := GeneratePassword()
	if err != nil {
		t.Fatal(err)
	}
	second, err := GeneratePassword()
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("generated passwords repeat")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil || len(decoded) != 30 {
		t.Fatalf("generated password has %d bytes, %v", len(decoded), err)
	}
}
