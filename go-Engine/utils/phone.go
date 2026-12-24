package utils

import "strings"

// IsValidPhoneNumber accepts a phone number with digits and common separators
// (spaces, dashes, parentheses, leading +). The frontend sends the full number
// including its dial code, so the total digit count can be longer than a local
// number. Requires at least 6 digits and no unexpected characters.
func IsValidPhoneNumber(value string) bool {
	digits := 0
	for _, r := range strings.TrimSpace(value) {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == ' ' || r == '-' || r == '+' || r == '(' || r == ')' || r == '.':
			// allowed separators
		default:
			return false
		}
	}
	return digits >= 6 && digits <= 20
}
