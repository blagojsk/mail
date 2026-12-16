package resend_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
	"github.com/blagojsk/mail/golang/mail/resend"
)

// A mailer is what ends up in a log line, and fmt cannot call a nested value's String through an
// unexported field, so the mailer and the config both mask the API key themselves under every verb.
func TestTheAPIKeyIsNeverPrinted(t *testing.T) {
	cfg, err := resend.NewConfig("very-secret-key", "from@example.com")
	if err != nil {
		t.Fatal(err)
	}
	mailer, err := resend.NewMailer(cfg, mailtest.RendererFor(t, "t", "en", mailtest.Template(t, "S", "B")))
	if err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"%v", "%+v", "%s", "%#v"} {
		for name, value := range map[string]any{"config": cfg, "mailer": mailer} {
			if got := fmt.Sprintf(verb, value); strings.Contains(got, "very-secret-key") {
				t.Errorf("%s with %s printed the key: %s", name, verb, got)
			}
		}
	}
}
