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
	if len(first) != 22 {
		t.Fatalf("generated password length = %d, want 22", len(first))
	}
	decoded, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil || len(decoded) != 16 {
		t.Fatalf("generated password has %d bytes, %v", len(decoded), err)
	}
}
