// Package jsonw is NOT API: an internal detail of the Brevo and Resend body writers, in a package of
// its own because a JSON encoder is not what a fixed, handful-of-fields document calls for.
//
// The Brevo and Resend mailers each send a request body of a shape this library defines, controls
// end to end, and never parses back, with its keys in a fixed, documented order. encoding/json
// would also escape <, > and & as < and friends, and U+2028/2029, so the wire would differ from
// the Java library's byte for byte; writing the handful of strings here keeps both libraries'
// bodies identical, which a shared conformance fixture pins.
//
// Escaping follows RFC 8259 section 7: the five short escapes, a lower-case four-hex-digit Unicode
// escape for any other character below 0x20, and everything else passed through literally,
// including Cyrillic and any other non-ASCII text, which is legal inside a JSON string and reaches
// the provider correctly because the request body is UTF-8. Invalid UTF-8 in a Go string, which
// has no counterpart in a Java one, is written as U+FFFD so the document stays valid JSON.
package jsonw

import (
	"strings"
	"unicode/utf8"
)

const hex = "0123456789abcdef"

// String returns the quoted, escaped literal for value: "like this", with the quotes.
func String(value string) string {
	var out strings.Builder
	AppendString(&out, value)
	return out.String()
}

// AppendString is the same, appended to a builder already building a larger document.
func AppendString(out *strings.Builder, value string) {
	if !utf8.ValidString(value) {
		value = strings.ToValidUTF8(value, string(utf8.RuneError))
	}
	out.WriteByte('"')
	for i := 0; i < len(value); i++ {
		switch c := value[i]; c {
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		case '\b':
			out.WriteString(`\b`)
		case '\f':
			out.WriteString(`\f`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		default:
			if c < 0x20 {
				out.WriteString(`\u00`)
				out.WriteByte(hex[c>>4])
				out.WriteByte(hex[c&0xf])
			} else {
				out.WriteByte(c)
			}
		}
	}
	out.WriteByte('"')
}
