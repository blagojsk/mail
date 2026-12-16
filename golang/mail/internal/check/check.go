// Package check holds the refusals shared by the mail packages' constructors, so that the root
// package, the transports and the config package all refuse in one voice.
package check

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ErrInvalid is the sentinel every construction refusal matches. mail.ErrInvalid is this value.
var ErrInvalid = errors.New("mail: invalid argument")

// InvalidError is the refusal behind ErrInvalid: which field, and why. mail.InvalidError is an
// alias of this type.
type InvalidError struct {
	// Field names the offending argument ("recipient", "filename", ...).
	Field string
	// Message is the complete, human-readable refusal.
	Message string
}

func (e *InvalidError) Error() string { return e.Message }

// Is makes errors.Is(err, ErrInvalid) true.
func (e *InvalidError) Is(target error) bool { return target == ErrInvalid }

// Invalid builds the refusal for field.
func Invalid(field, format string, args ...any) error {
	return &InvalidError{Field: field, Message: fmt.Sprintf(format, args...)}
}

// RequireText refuses a blank value (empty, or only white space) and returns it unchanged.
func RequireText(value, field string) (string, error) {
	if IsBlank(value) {
		return "", Invalid(field, "%s must not be blank", field)
	}
	return value, nil
}

// BlankToEmpty is the Go spelling of "a blank value normalises to none".
func BlankToEmpty(value string) string {
	if IsBlank(value) {
		return ""
	}
	return value
}

// IsBlank reports whether s is empty or only white space.
func IsBlank(s string) bool {
	return strings.TrimFunc(s, isJavaWhitespace) == ""
}

// isJavaWhitespace is Java's Character.isWhitespace, which String.isBlank uses: the Unicode space
// separators except the non-breaking ones (U+00A0, U+2007, U+202F), the line and paragraph
// separators, and the ASCII controls U+0009-U+000D and U+001C-U+001F. It is not unicode.IsSpace,
// which counts U+0085 and the non-breaking spaces and leaves out U+001C-U+001F.
func isJavaWhitespace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', 0x1c, 0x1d, 0x1e, 0x1f, 0x2028, 0x2029:
		return true
	case 0xa0, 0x2007, 0x202f:
		return false
	}
	return unicode.Is(unicode.Zs, r)
}

// JavaTrim strips every character up to U+0020, control characters included, which is what
// Java's String.trim does. Trimming is deliberately that and not unicode.IsSpace, so the two
// languages accept the same inputs.
func JavaTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}

// NoControlCharacters is the half of the address rule that also applies to anything else written
// into a header, such as a display name, which is not an address but shares the header it travels
// in. It returns the trimmed text.
func NoControlCharacters(value, field string) (string, error) {
	text, err := RequireText(value, field)
	if err != nil {
		return "", err
	}
	text = JavaTrim(text)
	for _, r := range text {
		if unicode.IsControl(r) {
			return "", Invalid(field, "%s must not contain control characters: %s would inject a mail header", field, field)
		}
	}
	return text, nil
}

// Address rejects what cannot be an address rather than what merely looks unusual.
//
// Narrow by intent: no attempt is made to decide whether an address is deliverable, which no
// regular expression has ever settled. With ONE hard exception: a control character is refused
// outright, because over SMTP a carriage return or line feed ends a header, so an address carrying
// one is an injection of arbitrary headers (a second Bcc:, a forged From:) into a message the
// recipient's server will believe.
func Address(value, field string) (string, error) {
	trimmed, err := NoControlCharacters(value, field)
	if err != nil {
		return "", err
	}
	trimmed = JavaTrim(trimmed)
	at := strings.IndexByte(trimmed, '@')
	if at <= 0 || at == len(trimmed)-1 || strings.IndexByte(trimmed[at+1:], '@') >= 0 {
		return "", Invalid(field, "%s must be an email address of the form local@domain, was: %s", field, trimmed)
	}
	return trimmed, nil
}
