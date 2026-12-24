package utils

import "testing"

func TestIsValidPhoneNumber(t *testing.T) {
	valid := []string{
		"+91 9876543210",
		"9876543210",
		"98765-43210",
		"(044) 1234 5678",
	}
	for _, phone := range valid {
		if !IsValidPhoneNumber(phone) {
			t.Errorf("expected valid: %q", phone)
		}
	}

	invalid := []string{
		"",
		"12345",
		"abcdefgh",
		"98765abc",
		"+91 98 76 54 32 10 11 12 13 14 15",
	}
	for _, phone := range invalid {
		if IsValidPhoneNumber(phone) {
			t.Errorf("expected invalid: %q", phone)
		}
	}
}
