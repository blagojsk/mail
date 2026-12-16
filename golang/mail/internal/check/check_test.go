package check_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail/internal/check"
)

func refusedField(t *testing.T, err error, field string) {
	t.Helper()
	if !errors.Is(err, check.ErrInvalid) {
		t.Fatalf("expected ErrInvalid, got %T: %v", err, err)
	}
	var invalid *check.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected *InvalidError, got %T", err)
	}
	if invalid.Field != field {
		t.Errorf("Field = %q, want %q", invalid.Field, field)
	}
	if !strings.Contains(err.Error(), field) {
		t.Errorf("message %q should name the field %q", err.Error(), field)
	}
}

func TestInvalid(t *testing.T) {
	err := check.Invalid("field", "%s is %d", "x", 3)

	if !errors.Is(err, check.ErrInvalid) {
		t.Error("must match ErrInvalid")
	}
	var invalid *check.InvalidError
	if !errors.As(err, &invalid) || invalid.Field != "field" || invalid.Message != "x is 3" {
		t.Errorf("got %#v", invalid)
	}
	if err.Error() != "x is 3" {
		t.Errorf("Error() = %q", err.Error())
	}
	if errors.Is(err, errors.New("mail: invalid argument")) {
		t.Error("only the sentinel itself may match")
	}
}

func TestAddress(t *testing.T) {
	accepted := []struct{ name, input, want string }{
		{"a normal address", "jane.doe@example.com", "jane.doe@example.com"},
		{"a plus-tagged subdomain address", "jane.doe+newsletter@mail.example.co.uk", "jane.doe+newsletter@mail.example.co.uk"},
		{"the shortest legal shape", "a@b", "a@b"},
		{"spaces are trimmed", "  user@example.com  ", "user@example.com"},
		{"every character up to U+0020 is trimmed at the edges", "\t\r\n user@example.com\x01\x1f \n", "user@example.com"},
		{"a non-ASCII local part and domain", "ана@пример.мк", "ана@пример.мк"},
	}
	for _, tc := range accepted {
		t.Run("accepts "+tc.name, func(t *testing.T) {
			got, err := check.Address(tc.input, "recipient")
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("Address(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}

	refused := []struct{ name, input string }{
		{"empty", ""},
		{"blank", "   "},
		{"only characters up to U+0020", "\t\n\r"},
		{"no at sign", "no-at-sign"},
		{"a leading at sign", "@leading"},
		{"a trailing at sign", "trailing@"},
		{"a trailing at sign after trimming", "trailing@  "},
		{"an at sign alone", "@"},
		{"two at signs together", "a@@b"},
		{"two at signs", "two@at@signs"},
		{"a trailing at sign after the first", "a@b@"},
		{"a leading at sign after trimming", "  @leading"},
		{"a header injection", "user@example.com\r\nBcc: attacker@evil.com"},
		{"an embedded line feed", "user@exa\nmple.com"},
		{"an embedded carriage return", "user@exa\rmple.com"},
		{"an embedded tab", "user@exa\tmple.com"},
		{"an embedded bell", "user@exa\u0007mple.com"},
		{"an embedded NUL", "user@exa\x00mple.com"},
		{"an embedded DEL", "user@exa\x7fmple.com"},
		{"an embedded C1 control", "user@exa\u0085mple.com"},
	}
	for _, tc := range refused {
		t.Run("refuses "+tc.name, func(t *testing.T) {
			got, err := check.Address(tc.input, "recipient")
			refusedField(t, err, "recipient")
			if got != "" {
				t.Errorf("a refusal must return the empty string, got %q", got)
			}
		})
	}

	t.Run("the field name travels into the refusal", func(t *testing.T) {
		_, err := check.Address("nope", "sender email")
		refusedField(t, err, "sender email")
	})

	t.Run("a refused address is quoted trimmed in the message", func(t *testing.T) {
		_, err := check.Address("  nope  ", "recipient")
		if !strings.Contains(err.Error(), "was: nope") {
			t.Errorf("message %q should quote the trimmed value", err.Error())
		}
	})

	t.Run("a control character is named as header injection", func(t *testing.T) {
		_, err := check.Address("a\nb@c", "recipient")
		if !strings.Contains(err.Error(), "control characters") {
			t.Errorf("message %q should name the control characters", err.Error())
		}
	})
}

func TestNoControlCharacters(t *testing.T) {
	accepted := []struct{ name, input, want string }{
		{"plain text", "Example Ltd", "Example Ltd"},
		{"non-ASCII text", "Акме", "Акме"},
		{"trimmed at the edges", " \t Example Ltd \r\n", "Example Ltd"},
		{"a non-breaking space inside is not a control character", "a b", "a b"},
	}
	for _, tc := range accepted {
		t.Run("accepts "+tc.name, func(t *testing.T) {
			got, err := check.NoControlCharacters(tc.input, "sender name")
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}

	for name, input := range map[string]string{
		"empty":                 "",
		"blank":                 " \t ",
		"an embedded line feed": "Exa\nmple",
		"a header injection":    "Example\r\nBcc: attacker@evil.com",
		"an embedded bell":      "Exa\u0007mple",
		"an embedded DEL":       "Exa\x7fmple",
		"an embedded C1":        "Exa\u009fmple",
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			got, err := check.NoControlCharacters(input, "sender name")
			refusedField(t, err, "sender name")
			if got != "" {
				t.Errorf("a refusal must return the empty string, got %q", got)
			}
		})
	}

	t.Run("a blank value says blank, a controlled one says control characters", func(t *testing.T) {
		_, blank := check.NoControlCharacters(" ", "x")
		_, control := check.NoControlCharacters("a\nb", "x")
		if !strings.Contains(blank.Error(), "blank") {
			t.Errorf("blank refusal: %q", blank.Error())
		}
		if !strings.Contains(control.Error(), "control characters") {
			t.Errorf("control refusal: %q", control.Error())
		}
	})
}

func TestRequireText(t *testing.T) {
	t.Run("returns the value unchanged, untrimmed", func(t *testing.T) {
		got, err := check.RequireText("  welcome ", "templateId")
		if err != nil {
			t.Fatal(err)
		}
		if got != "  welcome " {
			t.Errorf("got %q", got)
		}
	})

	for _, blank := range []string{"", " ", "   ", "\t\n\r ", " "} {
		t.Run(fmt.Sprintf("refuses %q", blank), func(t *testing.T) {
			got, err := check.RequireText(blank, "templateId")
			refusedField(t, err, "templateId")
			if got != "" {
				t.Errorf("got %q", got)
			}
			if !strings.Contains(err.Error(), "must not be blank") {
				t.Errorf("message %q", err.Error())
			}
		})
	}

	t.Run("a control character is not blank, so RequireText lets it through", func(t *testing.T) {
		if _, err := check.RequireText("a\nb", "x"); err != nil {
			t.Errorf("RequireText is only the blank check: %v", err)
		}
	})
}

func TestBlankToEmpty(t *testing.T) {
	cases := []struct{ name, input, want string }{
		{"empty stays empty", "", ""},
		{"spaces become empty", "   ", ""},
		{"white space of every kind becomes empty", " \t\r\n\v\f", ""},
		{"text is returned unchanged", "x", "x"},
		{"text is not trimmed", "  x ", "  x "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := check.BlankToEmpty(tc.input); got != tc.want {
				t.Errorf("BlankToEmpty(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestJavaTrim(t *testing.T) {
	cases := []struct{ name, input, want string }{
		{"empty", "", ""},
		{"nothing to trim", "abc", "abc"},
		{"spaces", "  abc  ", "abc"},
		{"every character up to U+0020, control characters included", "\x00\x01\t\n\r\x1f abc \x01\x00", "abc"},
		{"only characters up to U+0020", "\x00 \t\n", ""},
		{"inner white space is kept", " a \t b ", "a \t b"},
		{"an inner control character is kept", "a\x01b", "a\x01b"},
		{"U+0021 is not trimmed", "!abc!", "!abc!"},
		{"DEL (U+007F) is not trimmed", "\x7fabc\x7f", "\x7fabc\x7f"},
		{"a non-breaking space is not trimmed, unlike unicode.IsSpace", " abc ", " abc "},
		{"an em space is not trimmed", " abc", " abc"},
		{"non-ASCII text", " Ана ", "Ана"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := check.JavaTrim(tc.input); got != tc.want {
				t.Errorf("JavaTrim(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestIsBlank(t *testing.T) {
	blank := []struct{ name, input string }{
		{"empty", ""},
		{"spaces", "   "},
		{"tab, line feed, vertical tab, form feed, carriage return", "\t\n\v\f\r"},
		{"an em space", " "},
		{"a line separator", " "},
		{"a paragraph separator", " "},
	}
	for _, tc := range blank {
		t.Run("blank: "+tc.name, func(t *testing.T) {
			if !check.IsBlank(tc.input) {
				t.Errorf("IsBlank(%q) = false", tc.input)
			}
		})
	}

	notBlank := []struct{ name, input string }{
		{"a letter", "x"},
		{"a letter among spaces", "  x  "},
		{"a NUL", "\x00"},
		{"a control character among spaces", " \x07 "},
		{"punctuation", "."},
	}
	for _, tc := range notBlank {
		t.Run("not blank: "+tc.name, func(t *testing.T) {
			if check.IsBlank(tc.input) {
				t.Errorf("IsBlank(%q) = true", tc.input)
			}
		})
	}

	// Java's String.isBlank is "only Character.isWhitespace code points", and that is NOT the same
	// set as Go's unicode.IsSpace: Java excludes the non-breaking spaces (U+00A0, U+2007, U+202F)
	// and U+0085, and includes the information separators U+001C to U+001F. A template whose
	// subject is a lone no-break space is accepted by the Java library.
	t.Run("agrees with Java's Character.isWhitespace on the code points where it differs from unicode.IsSpace", func(t *testing.T) {
		differing := []struct {
			input string
			want  bool
		}{
			{" ", false},      // NO-BREAK SPACE: Java not whitespace
			{" ", false},      // FIGURE SPACE
			{" ", false},      // NARROW NO-BREAK SPACE
			{"\u0085", false}, // NEXT LINE
			{"\u001c", true},  // FILE SEPARATOR
			{"\u001d", true},  // GROUP SEPARATOR
			{"\u001e", true},  // RECORD SEPARATOR
			{"\u001f", true},  // UNIT SEPARATOR
		}
		for _, tc := range differing {
			t.Run(fmt.Sprintf("%U", []rune(tc.input)[0]), func(t *testing.T) {
				if got := check.IsBlank(tc.input); got != tc.want {
					t.Errorf("IsBlank(%q) = %v, want %v (Java: String.isBlank)", tc.input, got, tc.want)
				}
			})
		}
	})
}
