package utils

import "testing"

func TestIsValidEmailAddress(t *testing.T) {
	valid := []string{
		"student@example.com",
		"first.last+tag@sub.example.co.in",
		"a@b.io",
	}
	for _, email := range valid {
		if !IsValidEmailAddress(email) {
			t.Errorf("expected valid: %q", email)
		}
	}

	invalid := []string{
		"",
		"not-an-email",
		"missing@domain",
		"@example.com",
		"a b@example.com",
		"a@@example.com",
		"a@b..com",
	}
	for _, email := range invalid {
		if IsValidEmailAddress(email) {
			t.Errorf("expected invalid: %q", email)
		}
	}
}
