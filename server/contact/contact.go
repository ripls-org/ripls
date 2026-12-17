package contact

import (
	"fmt"
	"regexp"
	"strings"
)

// e164Pattern matches a normalized E.164 number: a leading '+', a non-zero
// country-code digit, then 7–14 more digits (8–15 digits total).
var e164Pattern = regexp.MustCompile(`^\+[1-9]\d{7,14}$`)

// nonDigit matches any non-digit character.
var nonDigit = regexp.MustCompile(`\D`)

// NormalizePhoneE164 normalizes a loosely-formatted phone number to E.164
// (e.g. "(555) 123-4567" -> "+15551234567"). It mirrors the client's
// normalization (see docs/registration_and_login.md): a leading '+' is kept
// as-is (international); a bare 10-digit number is assumed US/Canada (+1); an
// 11-digit number starting with 1 is treated as US/Canada; formatting
// characters are stripped. It returns an error when the result is not a valid
// E.164 number, so callers never persist a malformed handle.
func NormalizePhoneE164(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("phone number is empty")
	}

	hasPlus := strings.HasPrefix(trimmed, "+")
	digits := nonDigit.ReplaceAllString(trimmed, "")
	if digits == "" {
		return "", fmt.Errorf("phone number has no digits")
	}

	var e164 string
	switch {
	case hasPlus:
		e164 = "+" + digits
	case len(digits) == 10:
		e164 = "+1" + digits
	case len(digits) == 11 && strings.HasPrefix(digits, "1"):
		e164 = "+" + digits
	default:
		return "", fmt.Errorf("ambiguous phone number %q: prefix with '+' and a country code", raw)
	}

	if !e164Pattern.MatchString(e164) {
		return "", fmt.Errorf("invalid phone number %q", raw)
	}
	return e164, nil
}
