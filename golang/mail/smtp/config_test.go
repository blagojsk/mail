package smtp_test

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/smtp"
)

const fromAddress = "from@example.com"

// newConfig builds a config or fails the test.
func newConfig(t testing.TB, host string, port int, from string, options ...smtp.Option) smtp.Config {
	t.Helper()
	cfg, err := smtp.NewConfig(host, port, from, options...)
	if err != nil {
		t.Fatalf("NewConfig: %v", err)
	}
	return cfg
}

// requireInvalid fails unless err is a construction refusal naming field and mentioning it in the
// message.
func requireInvalid(t *testing.T, err error, field string) {
	t.Helper()
	if !errors.Is(err, mail.ErrInvalid) {
		t.Fatalf("error = %v, want one matching mail.ErrInvalid", err)
	}
	if errors.Is(err, mail.ErrMail) {
		t.Fatalf("a construction refusal must not be an ErrMail: %v", err)
	}
	var invalid *mail.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("error %v is not a *mail.InvalidError", err)
	}
	if invalid.Field != field {
		t.Fatalf("Field = %q, want %q", invalid.Field, field)
	}
	if !strings.Contains(err.Error(), field) {
		t.Fatalf("message %q does not mention %q", err.Error(), field)
	}
}

func TestNewConfigBuildsAnUnauthenticatedConfigOnTheDefaultTimeoutWithStartTLSOn(t *testing.T) {
	cfg := newConfig(t, "smtp.example.com", 587, "noreply@example.com")

	if cfg.Host() != "smtp.example.com" {
		t.Errorf("Host = %q", cfg.Host())
	}
	if cfg.Port() != 587 {
		t.Errorf("Port = %d", cfg.Port())
	}
	if cfg.From() != "noreply@example.com" {
		t.Errorf("From = %q", cfg.From())
	}
	if cfg.Username() != "" || cfg.Password() != "" || cfg.ReplyTo() != "" {
		t.Errorf("Username, Password, ReplyTo = %q, %q, %q, want all empty", cfg.Username(), cfg.Password(), cfg.ReplyTo())
	}
	if !cfg.StartTLS() {
		t.Error("StartTLS = false, want true by default")
	}
	if cfg.StartTLSRequired() {
		t.Error("StartTLSRequired = true, want false by default")
	}
	if cfg.Timeout() != 10*time.Second || smtp.DefaultTimeout != 10*time.Second {
		t.Errorf("Timeout = %s, DefaultTimeout = %s, want 10s", cfg.Timeout(), smtp.DefaultTimeout)
	}
	if cfg.HasCredentials() {
		t.Error("HasCredentials = true, want false")
	}
}

// The Java eight-argument constructor "still compiles and still means opportunistic": the Go
// spelling is that enabling STARTTLS on its own never requires it.
func TestEnablingStartTLSAloneLeavesItUnrequired(t *testing.T) {
	cfg := newConfig(t, "host", 25, fromAddress, smtp.WithStartTLS(true))

	if !cfg.StartTLS() || cfg.StartTLSRequired() {
		t.Errorf("StartTLS, StartTLSRequired = %v, %v, want true, false", cfg.StartTLS(), cfg.StartTLSRequired())
	}
}

func TestWithStartTLSRequiredChangesThatFlagOnly(t *testing.T) {
	base := newConfig(t, "host", 25, fromAddress)

	required := newConfig(t, "host", 25, fromAddress, smtp.WithStartTLSRequired(true))

	if !required.StartTLSRequired() {
		t.Error("StartTLSRequired = false, want true")
	}
	if !required.StartTLS() {
		t.Error("StartTLS = false, want it left on")
	}
	if required.Host() != base.Host() || required.Port() != base.Port() || required.From() != base.From() {
		t.Errorf("host, port, from changed: %v", required)
	}
}

func TestRequiringStartTLSWithoutEnablingItIsRefusedNotQuietlyIgnored(t *testing.T) {
	orders := map[string][]smtp.Option{
		"disable then require": {smtp.WithStartTLS(false), smtp.WithStartTLSRequired(true)},
		"require then disable": {smtp.WithStartTLSRequired(true), smtp.WithStartTLS(false)},
	}
	for name, options := range orders {
		t.Run(name, func(t *testing.T) {
			_, err := smtp.NewConfig("host", 25, fromAddress, options...)

			requireInvalid(t, err, "startTlsRequired")
		})
	}
}

func TestStartTLSOffWithoutRequiringItIsFine(t *testing.T) {
	cfg := newConfig(t, "host", 25, fromAddress, smtp.WithStartTLS(false))

	if cfg.StartTLS() || cfg.StartTLSRequired() {
		t.Errorf("StartTLS, StartTLSRequired = %v, %v, want false, false", cfg.StartTLS(), cfg.StartTLSRequired())
	}
}

func TestLaterOptionsWin(t *testing.T) {
	cfg := newConfig(t, "host", 25, fromAddress,
		smtp.WithStartTLS(false), smtp.WithStartTLS(true),
		smtp.WithStartTLSRequired(true), smtp.WithStartTLSRequired(false),
		smtp.WithTimeout(time.Second), smtp.WithTimeout(2*time.Second))

	if !cfg.StartTLS() || cfg.StartTLSRequired() || cfg.Timeout() != 2*time.Second {
		t.Errorf("StartTLS, StartTLSRequired, Timeout = %v, %v, %s", cfg.StartTLS(), cfg.StartTLSRequired(), cfg.Timeout())
	}
}

// Java's null timeout defaulted to ten seconds; Go has no null, so the default is what an unset
// option means.
func TestNoTimeoutOptionDefaultsToTenSeconds(t *testing.T) {
	cfg := newConfig(t, "host", 25, fromAddress, smtp.WithStartTLS(true))

	if cfg.Timeout() != 10*time.Second {
		t.Errorf("Timeout = %s, want 10s", cfg.Timeout())
	}
}

func TestBlankHostIsRefused(t *testing.T) {
	for _, host := range []string{"", "   ", "\t", " \n "} {
		t.Run(fmt.Sprintf("%q", host), func(t *testing.T) {
			_, err := smtp.NewConfig(host, 25, fromAddress)

			requireInvalid(t, err, "host")
		})
	}
}

func TestBlankFromIsRefused(t *testing.T) {
	for _, from := range []string{"", "   ", "\t", " \n "} {
		t.Run(fmt.Sprintf("%q", from), func(t *testing.T) {
			_, err := smtp.NewConfig("host", 25, from)

			requireInvalid(t, err, "from")
		})
	}
}

func TestPortOutsideTheValidRangeIsRefused(t *testing.T) {
	for _, port := range []int{0, -1, 65536, 100_000, math.MinInt, math.MaxInt} {
		t.Run(fmt.Sprint(port), func(t *testing.T) {
			_, err := smtp.NewConfig("host", port, fromAddress)

			requireInvalid(t, err, "port")
		})
	}
}

func TestPortAtTheEdgesOfTheValidRangeIsAccepted(t *testing.T) {
	for _, port := range []int{1, 25, 587, 65535} {
		t.Run(fmt.Sprint(port), func(t *testing.T) {
			cfg := newConfig(t, "host", port, fromAddress)

			if cfg.Port() != port {
				t.Errorf("Port = %d, want %d", cfg.Port(), port)
			}
		})
	}
}

func TestBlankUsernamePasswordAndReplyToNormaliseToNone(t *testing.T) {
	cfg := newConfig(t, "host", 25, fromAddress,
		smtp.WithCredentials("  ", " "), smtp.WithReplyTo("\t"))

	if cfg.Username() != "" || cfg.Password() != "" || cfg.ReplyTo() != "" {
		t.Errorf("Username, Password, ReplyTo = %q, %q, %q, want all empty", cfg.Username(), cfg.Password(), cfg.ReplyTo())
	}
	if cfg.HasCredentials() {
		t.Error("HasCredentials = true, want false")
	}
}

func TestANonBlankUsernameMakesHasCredentialsTrue(t *testing.T) {
	cfg := newConfig(t, "host", 25, fromAddress, smtp.WithCredentials("user", "secret"))

	if !cfg.HasCredentials() {
		t.Error("HasCredentials = false, want true")
	}
}

func TestAUsernameWithoutAPasswordIsStillCredentials(t *testing.T) {
	cfg := newConfig(t, "host", 25, fromAddress, smtp.WithCredentials("user", ""))

	if !cfg.HasCredentials() || cfg.Username() != "user" || cfg.Password() != "" {
		t.Errorf("HasCredentials, Username, Password = %v, %q, %q", cfg.HasCredentials(), cfg.Username(), cfg.Password())
	}
}

func TestAPasswordWithoutAUsernameIsNotAuthentication(t *testing.T) {
	cfg := newConfig(t, "host", 25, fromAddress, smtp.WithCredentials("", "secret"))

	if cfg.HasCredentials() {
		t.Error("HasCredentials = true: a blank username means no authentication")
	}
}

func TestAZeroTimeoutIsRefused(t *testing.T) {
	_, err := smtp.NewConfig("host", 25, fromAddress, smtp.WithTimeout(0))

	requireInvalid(t, err, "timeout")
}

func TestANegativeTimeoutIsRefused(t *testing.T) {
	_, err := smtp.NewConfig("host", 25, fromAddress, smtp.WithTimeout(-time.Second))

	requireInvalid(t, err, "timeout")
}

func TestWithCredentialsSetsUsernameAndPasswordOnly(t *testing.T) {
	base := newConfig(t, "host", 25, fromAddress)

	cfg := newConfig(t, "host", 25, fromAddress, smtp.WithCredentials("user", "secret"))

	if cfg.Username() != "user" || cfg.Password() != "secret" || !cfg.HasCredentials() {
		t.Errorf("Username, Password, HasCredentials = %q, %q, %v", cfg.Username(), cfg.Password(), cfg.HasCredentials())
	}
	if cfg.Host() != base.Host() || cfg.Port() != base.Port() || cfg.From() != base.From() ||
		cfg.ReplyTo() != base.ReplyTo() || cfg.StartTLS() != base.StartTLS() || cfg.Timeout() != base.Timeout() {
		t.Errorf("something other than the credentials changed: %v vs %v", cfg, base)
	}
}

func TestWithReplyToSetsReplyToOnly(t *testing.T) {
	base := newConfig(t, "host", 25, fromAddress)

	cfg := newConfig(t, "host", 25, fromAddress, smtp.WithReplyTo("support@example.com"))

	if cfg.ReplyTo() != "support@example.com" {
		t.Errorf("ReplyTo = %q", cfg.ReplyTo())
	}
	if cfg.Host() != base.Host() || cfg.HasCredentials() {
		t.Errorf("something other than the Reply-To changed: %v", cfg)
	}
}

func TestWithStartTLSSetsStartTLSOnly(t *testing.T) {
	base := newConfig(t, "host", 25, fromAddress)

	cfg := newConfig(t, "host", 25, fromAddress, smtp.WithStartTLS(false))

	if cfg.StartTLS() {
		t.Error("StartTLS = true, want false")
	}
	if cfg.Host() != base.Host() || cfg.Timeout() != base.Timeout() {
		t.Errorf("something other than StartTLS changed: %v", cfg)
	}
}

func TestWithTimeoutSetsTimeoutOnly(t *testing.T) {
	base := newConfig(t, "host", 25, fromAddress)

	cfg := newConfig(t, "host", 25, fromAddress, smtp.WithTimeout(30*time.Second))

	if cfg.Timeout() != 30*time.Second {
		t.Errorf("Timeout = %s, want 30s", cfg.Timeout())
	}
	if cfg.Host() != base.Host() || cfg.StartTLS() != base.StartTLS() {
		t.Errorf("something other than the timeout changed: %v", cfg)
	}
}

func TestStringNeverContainsTheUsernameOrPassword(t *testing.T) {
	cfg := newConfig(t, "smtp.example.com", 587, fromAddress,
		smtp.WithCredentials("very-secret-user", "very-secret-password"))

	rendered := cfg.String()

	for _, secret := range []string{"very-secret-user", "very-secret-password"} {
		if strings.Contains(rendered, secret) {
			t.Errorf("String() = %q contains %q", rendered, secret)
		}
	}
	for _, want := range []string{"smtp.example.com", "587", "****", "startTlsRequired=false"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("String() = %q does not contain %q", rendered, want)
		}
	}
	// The same value reaches a log line through the fmt verbs, and fmt.Stringer is what they use.
	for _, verb := range []string{"%v", "%+v", "%s"} {
		if got := fmt.Sprintf(verb, cfg); strings.Contains(got, "very-secret") {
			t.Errorf("Sprintf(%q, cfg) = %q leaks a credential", verb, got)
		}
	}
	if got := fmt.Sprintf("%v", &cfg); strings.Contains(got, "very-secret") {
		t.Errorf("Sprintf(%%v, &cfg) = %q leaks a credential", got)
	}
}

// %#v is a different verb from %v and must not be the way around the mask.
func TestGoSyntaxFormattingNeverContainsTheUsernameOrPassword(t *testing.T) {
	cfg := newConfig(t, "smtp.example.com", 587, fromAddress,
		smtp.WithCredentials("very-secret-user", "very-secret-password"))

	got := fmt.Sprintf("%#v", cfg)

	if strings.Contains(got, "very-secret") {
		t.Errorf("Sprintf(%%#v, cfg) = %q leaks a credential", got)
	}
}

func TestStringRendersAnAbsentUsernameAndPasswordAsNullNotAsAMask(t *testing.T) {
	cfg := newConfig(t, "smtp.example.com", 587, fromAddress)

	rendered := cfg.String()

	for _, want := range []string{"username=null", "password=null"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("String() = %q does not contain %q", rendered, want)
		}
	}
	if strings.Contains(rendered, "****") {
		t.Errorf("String() = %q masks a value that is not there", rendered)
	}
}

func TestStringShowsEveryNonSecretField(t *testing.T) {
	cfg := newConfig(t, "smtp.example.com", 2525, "Acme <from@example.com>",
		smtp.WithReplyTo("reply@example.com"), smtp.WithStartTLS(true), smtp.WithStartTLSRequired(true),
		smtp.WithTimeout(1500*time.Millisecond))

	rendered := cfg.String()

	for _, want := range []string{
		"host=smtp.example.com", "port=2525", "from=Acme <from@example.com>",
		"replyTo=reply@example.com", "startTls=true", "startTlsRequired=true", "timeout=1.5s",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("String() = %q does not contain %q", rendered, want)
		}
	}
}

// WithTLSConfig(nil) must be the same as not giving the option, not a panic and not a trust-everything
// config. What it leaves (the system roots) is shown against a server in mailer_test.go.
func TestWithTLSConfigNilLeavesTheDefault(t *testing.T) {
	cfg, err := smtp.NewConfig("host", 25, fromAddress, smtp.WithTLSConfig(nil))
	if err != nil {
		t.Fatalf("NewConfig: %v", err)
	}

	if cfg.Host() != "host" {
		t.Errorf("Host = %q", cfg.Host())
	}
	if _, err := smtp.NewMailer(cfg, rendererFor(t, template(t, "Hi", "Body"))); err != nil {
		t.Errorf("NewMailer with WithTLSConfig(nil): %v", err)
	}
}

func TestTheZeroConfigIsRefusedByNewMailer(t *testing.T) {
	_, err := smtp.NewMailer(smtp.Config{}, rendererFor(t, template(t, "Hi", "Body")))

	if !errors.Is(err, mail.ErrInvalid) {
		t.Errorf("error = %v, want mail.ErrInvalid", err)
	}
}

func TestTheZeroConfigStillFormatsWithoutPanicking(t *testing.T) {
	var cfg smtp.Config

	if got := cfg.String(); !strings.Contains(got, "username=null") {
		t.Errorf("String() = %q", got)
	}
}

func TestNewMailerRefusesANilRenderer(t *testing.T) {
	_, err := smtp.NewMailer(newConfig(t, "host", 25, fromAddress), nil)

	requireInvalid(t, err, "renderer")
}
