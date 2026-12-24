package utils

import (
	"os"
	"strings"
)

// PublicBaseURL is the canonical public site origin used in emails, PDFs and
// certificate verification links. Deployment must set PUBLIC_SITE_URL (or the
// legacy FRONTEND_URL); the production default avoids leaking localhost links
// into customer emails.
func PublicBaseURL() string {
	for _, key := range []string{"PUBLIC_SITE_URL", "FRONTEND_URL"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return strings.TrimRight(v, "/")
		}
	}
	return "https://toprankinguniversity.com"
}
