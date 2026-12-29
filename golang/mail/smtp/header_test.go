package smtp_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
	"github.com/blagojsk/mail/golang/mail/smtp"
)

// deliver sends a plain mail carrying headers and returns the normalised DATA lines.
func deliver(t *testing.T, headers []mail.Header) []string {
	t.Helper()
	server := newServer(t)
	cfg := newConfig(t, server.Host, server.Port, "from@example.com", smtp.WithStartTLS(false))
	renderer := mailtest.RendererFor(t, "t", "en", mailtest.Template(t, "Hi", "Body"))
	mailer, err := smtp.NewMailer(cfg, renderer)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mailtest.Mail(t, "t", "en", nil).WithHeaders(headers)
	if err != nil {
		t.Fatal(err)
	}
	send(t, mailer, msg)
	return mailtest.NormaliseData(string(server.Deliveries()[0].Data))
}

// extra is the header lines between MIME-Version and Content-Type.
func extra(t *testing.T, lines []string) []string {
	t.Helper()
	from := slices.Index(lines, "MIME-Version: 1.0")
	to := slices.Index(lines, "Content-Type: text/plain; charset=UTF-8")
	if from < 0 || to < from {
		t.Fatalf("unexpected message: %q", lines)
	}
	return lines[from+1 : to]
}

func newHeader(t *testing.T, name, value string) mail.Header {
	t.Helper()
	h, err := mail.NewHeader(name, value)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestNoHeadersLeavesTheMessageUnchanged(t *testing.T) {
	want := []string{"From: from@example.com", "To: recipient@example.com", "Subject: Hi",
		"Message-ID: <MESSAGE-ID@example.com>", "Date: DATE", "MIME-Version: 1.0",
		"Content-Type: text/plain; charset=UTF-8", "Content-Transfer-Encoding: 7bit", "", "Body", ""}
	for _, headers := range [][]mail.Header{nil, {}} {
		if got := deliver(t, headers); !slices.Equal(got, want) {
			t.Errorf("DATA = %q, want %q", got, want)
		}
	}
}

func TestALongHeaderIsFoldedOnlyAtWhitespace(t *testing.T) {
	url := "<https://example.com/unsubscribe?token=" + strings.Repeat("a1B2", 60) + ">"
	words := strings.TrimSpace(strings.Repeat("word ", 30))
	spaced := strings.Repeat("x", 70) + "     " + strings.Repeat("y", 70) + "  "
	longest := strings.Repeat("z", 997)
	for label, c := range map[string]struct {
		value string
		want  []string
	}{
		"one URL":  {url, []string{"X-A:", " " + url}},
		"words":    {words, []string{"X-A:" + strings.Repeat(" word", 14), strings.Repeat(" word", 15), " word"}},
		"spaces":   {spaced, []string{"X-A: " + strings.Repeat("x", 70), "     " + strings.Repeat("y", 70) + "  "}},
		"998 wide": {longest, []string{"X-A:", " " + longest}},
	} {
		got := extra(t, deliver(t, []mail.Header{newHeader(t, "X-A", c.value)}))
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: lines = %q, want %q", label, got, c.want)
		}
		if unfolded := strings.Join(got, ""); unfolded != "X-A: "+c.value {
			t.Errorf("%s: unfolded = %q", label, unfolded)
		}
	}
}
