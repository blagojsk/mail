package smtp_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
	"github.com/blagojsk/mail/golang/mail/smtp"
)

// A mailer is what ends up in a log line, and fmt cannot call a nested value's String through an
// unexported field, so the mailer and the config both mask the credentials themselves under every
// verb.
func TestTheCredentialsAreNeverPrinted(t *testing.T) {
	cfg, err := smtp.NewConfig("smtp.example.com", 587, "from@example.com",
		smtp.WithCredentials("very-secret-user", "very-secret-password"))
	if err != nil {
		t.Fatal(err)
	}
	mailer, err := smtp.NewMailer(cfg, mailtest.RendererFor(t, "t", "en", mailtest.Template(t, "S", "B")))
	if err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"%v", "%+v", "%s", "%#v"} {
		for name, value := range map[string]any{"config": cfg, "mailer": mailer} {
			got := fmt.Sprintf(verb, value)
			if strings.Contains(got, "very-secret-password") || strings.Contains(got, "very-secret-user") {
				t.Errorf("%s with %s printed a credential: %s", name, verb, got)
			}
		}
	}
}
