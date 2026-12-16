package jsonw_test

import (
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail/internal/jsonw"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
)

// The escaping matrix RFC 8259 section 7 requires, checked one rule at a time.
func TestString(t *testing.T) {
	const cyrillic = "\u0417\u0434\u0440\u0430\u0432\u043e" // "Zdravo" (hello), Macedonian

	cases := []struct{ name, input, want string }{
		{"quotesAreEscaped", "say \"hi\"", "\"say \\\"hi\\\"\""},
		{"backslashesAreEscaped", "a\\b", "\"a\\\\b\""},
		{"backspaceUsesTheShortEscape", "a\bb", "\"a\\bb\""},
		{"formFeedUsesTheShortEscape", "a\fb", "\"a\\fb\""},
		{"newlineUsesTheShortEscape", "a\nb", "\"a\\nb\""},
		{"carriageReturnUsesTheShortEscape", "a\rb", "\"a\\rb\""},
		{"tabUsesTheShortEscape", "a\tb", "\"a\\tb\""},
		// 0x01 (SOH) has no short escape of its own, so it falls to the four-hex-digit Unicode
		// escape form -- lower-case, exactly as RFC 8259 section 7 spells it.
		{"otherControlCharactersUseUnicodeEscapes", "a\u0001b", "\"a\\u0001b\""},
		// 0x1f is the highest code point the "< 0x20" rule still catches; 0x20 (space) must NOT be.
		{"theLastControlCharacterBelowSpaceIsAlsoEscaped", "\u001f", "\"\\u001f\""},
		{"a lower-case hex digit above 9 is written in lower case", "\u000b\u001a", "\"\\u000b\\u001a\""},
		{"NUL is escaped", "\x00", "\"\\u0000\""},
		{"spaceIsNotEscaped", "a b", "\"a b\""},
		{"nonAsciiPassesThroughLiterally", cyrillic, "\"" + cyrillic + "\""},
		{"emptyStringRoundTrips", "", "\"\""},
		{"DEL and the solidus are passed through", "a\x7f/b", "\"a\x7f/b\""},
		{"U+2028 and U+2029 are passed through (legal in JSON)", "a\u2028b\u2029", "\"a\u2028b\u2029\""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := jsonw.String(tc.input); got != tc.want {
				t.Errorf("String(%q) = %s, want %s", tc.input, got, tc.want)
			}
		})
	}
}

func TestAppendString(t *testing.T) {
	t.Run("appendStringWritesToAnExistingBuffer", func(t *testing.T) {
		var out strings.Builder
		out.WriteString("prefix:")
		jsonw.AppendString(&out, "value")
		if got := out.String(); got != "prefix:\"value\"" {
			t.Errorf("got %s", got)
		}
	})

	t.Run("several strings can be appended to one document", func(t *testing.T) {
		var out strings.Builder
		jsonw.AppendString(&out, "a")
		out.WriteByte(':')
		jsonw.AppendString(&out, "b\n")
		if got := out.String(); got != "\"a\":\"b\\n\"" {
			t.Errorf("got %s", got)
		}
	})
}

func TestStringInvalidUTF8(t *testing.T) {
	cases := []struct{ name, input, want string }{
		{"a lone continuation byte", "a\x80b", "\"a\ufffdb\""},
		{"a truncated multi-byte sequence", "a\xd0", "\"a\ufffd\""},
		{"0xff", "\xff", "\"\ufffd\""},
		{"valid text around an invalid byte is kept", "Ана\xffПетар", "\"Ана\ufffdПетар\""},
	}
	for _, tc := range cases {
		t.Run("invalid UTF-8 is written as U+FFFD: "+tc.name, func(t *testing.T) {
			got := jsonw.String(tc.input)
			if got != tc.want {
				t.Errorf("String(%q) = %q, want %q", tc.input, got, tc.want)
			}
			if !strings.Contains(got, "\ufffd") {
				t.Errorf("String(%q) = %q has no U+FFFD", tc.input, got)
			}
		})
	}
}

func TestStringConformance(t *testing.T) {
	for _, tc := range mailtest.LoadConformance(t).JSONString {
		t.Run(tc.Input, func(t *testing.T) {
			if got := jsonw.String(tc.Input); got != tc.Expected {
				t.Errorf("String(%q) = %s, want %s", tc.Input, got, tc.Expected)
			}
		})
	}
}
