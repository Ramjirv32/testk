package utils

import (
	"regexp"
	"strings"
)

// EmailPattern is the pragmatic format rule shared by request validation.
// Keep it in sync with the frontend validator (lib/validateEmail.ts).
var emailPattern = regexp.MustCompile(`^[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,24}$`)

// IsValidEmailAddress reports whether value looks like a deliverable address.
// It intentionally does not check the domain's existence.
func IsValidEmailAddress(value string) bool {
	email := strings.TrimSpace(value)
	return len(email) <= 254 && emailPattern.MatchString(email)
}
