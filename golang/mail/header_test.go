package mail_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
)

func header(t *testing.T, name, value string) mail.Header {
	t.Helper()
	h, err := mail.NewHeader(name, value)
	if err != nil {
		t.Fatalf("NewHeader(%q): %v", name, err)
	}
	return h
}

func TestAHeaderThatMayNotBeSetIsRefused(t *testing.T) {
	cases := map[string][2]string{
		"blank name":                  {"", "v"},
		"space in name":               {"X Y", "v"},
		"colon in name":               {"X:", "v"},
		"control in name":             {"X\r\nBcc", "v"},
		"non-ASCII name":              {"X-é", "v"},
		"blank value":                 {"X-A", "   "},
		"empty value":                 {"X-A", ""},
		"CRLF injection":              {"X-A", "v\r\nBcc: x@evil.example"},
		"body injection":              {"X-A", "v\r\n\r\nbody"},
		"bare LF":                     {"X-A", "a\nb"},
		"bare CR":                     {"X-A", "a\rb"},
		"tab":                         {"X-A", "a\tb"},
		"NUL":                         {"X-A", "a\x00b"},
		"DEL":                         {"X-A", "a\x7fb"},
		"non-ASCII value":             {"X-A", "é"},
		"From":                        {"From", "a@b.test"},
		"To":                          {"tO", "a@b.test"},
		"Cc":                          {"CC", "a@b.test"},
		"Bcc":                         {"bcc", "a@b.test"},
		"Sender":                      {"Sender", "a@b.test"},
		"Reply-To":                    {"reply-to", "a@b.test"},
		"Subject":                     {"SUBJECT", "s"},
		"Date":                        {"Date", "d"},
		"Message-ID":                  {"message-id", "<a@b>"},
		"MIME-Version":                {"mime-version", "1.0"},
		"Content-Type":                {"Content-Type", "text/html"},
		"any Content-*":               {"content-x", "v"},
		"a word too long to fold":     {"X-A", strings.Repeat("a", 998)},
		"spaces too long to fold":     {"X-A", "a" + strings.Repeat(" ", 998) + "b"},
		"trailing spaces do not fold": {"X-A", "a" + strings.Repeat(" ", 997)},
		"name too long for a line":    {strings.Repeat("N", 998), "v"},
	}
	for label, c := range cases {
		if _, err := mail.NewHeader(c[0], c[1]); !errors.Is(err, mail.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", label, err)
		}
	}
}

func TestAHeaderAtTheLineLimitIsAccepted(t *testing.T) {
	header(t, "X-A", strings.Repeat("a", 997))
	header(t, "X-A", "word "+strings.Repeat("a", 997))
	header(t, strings.Repeat("N", 997), "v")
	header(t, "!#$%&'*+-.^_`{|}~", "v")
	header(t, "Contents", "v")
}

func TestWithHeadersRefusesAZeroHeaderAndARepeatedName(t *testing.T) {
	m := mailtest.Mail(t, "t", "en", nil)
	for label, headers := range map[string][]mail.Header{
		"zero":     {{}},
		"repeated": {header(t, "X-A", "1"), header(t, "x-a", "2")},
	} {
		if _, err := m.WithHeaders(headers); !errors.Is(err, mail.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", label, err)
		}
	}
}

func TestHeadersKeepTheirOrderAndAreCopied(t *testing.T) {
	plain := mailtest.Mail(t, "t", "en", nil)
	if plain.HasHeaders() || len(plain.Headers()) != 0 {
		t.Fatal("a new mail has headers")
	}
	given := []mail.Header{header(t, "X-B", "2"), header(t, "X-A", "1")}
	m, err := plain.WithHeaders(given)
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Clone(given)
	given[0] = header(t, "X-C", "3")
	m.Headers()[1] = header(t, "X-D", "4")
	if !m.HasHeaders() || !slices.Equal(m.Headers(), want) {
		t.Fatalf("headers = %v, want %v", m.Headers(), want)
	}
	if plain.HasHeaders() {
		t.Error("WithHeaders changed the original")
	}
	if !strings.Contains(m.String(), "headers=[X-B: 2 X-A: 1]") {
		t.Errorf("String() = %s", m.String())
	}
	renderer := mailtest.RendererFor(t, "t", "en", mailtest.Template(t, "s", "b"))
	rendered, err := renderer.Render(m)
	if err != nil {
		t.Fatal(err)
	}
	if !rendered.HasHeaders() || !slices.Equal(rendered.Headers(), want) {
		t.Errorf("rendered headers = %v", rendered.Headers())
	}
	recorded := mail.NewRecordedMail(m, rendered)
	if !slices.Equal(recorded.Headers(), want) {
		t.Errorf("recorded headers = %v", recorded.Headers())
	}
	if !strings.Contains(rendered.String(), "headers=[X-B: 2 X-A: 1]") {
		t.Errorf("String() = %s", rendered.String())
	}
	if got := rendered.WithHeaders(nil); got.HasHeaders() {
		t.Error("WithHeaders(nil) kept headers")
	}
}
