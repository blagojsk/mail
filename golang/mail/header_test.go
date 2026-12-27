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

func TestWithHeadersRefusesAZeroHeaderAndARepeatedName(t *testing.T) {
	m := mailtest.Mail(t, "t", "en", nil)
	rendered := mail.NewRenderedMail("to@example.com", "s", "b")
	for label, headers := range map[string][]mail.Header{
		"zero":     {{}},
		"repeated": {header(t, "X-A", "1"), header(t, "x-a", "2")},
	} {
		if _, err := m.WithHeaders(headers); !errors.Is(err, mail.ErrInvalid) {
			t.Errorf("Mail, %s: err = %v, want ErrInvalid", label, err)
		}
		if _, err := rendered.WithHeaders(headers); !errors.Is(err, mail.ErrInvalid) {
			t.Errorf("RenderedMail, %s: err = %v, want ErrInvalid", label, err)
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
	if got, err := rendered.WithHeaders(nil); err != nil || got.HasHeaders() {
		t.Errorf("WithHeaders(nil) = %v, %v; want none", got.Headers(), err)
	}
}
