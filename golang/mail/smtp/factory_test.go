package smtp_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/brevo"
	"github.com/blagojsk/mail/golang/mail/config"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
	"github.com/blagojsk/mail/golang/mail/resend"
	"github.com/blagojsk/mail/golang/mail/smtp"
)

// This file is the Go counterpart of SmtpMailAutoConfigurationTest: the half of the selection matrix
// that needs the SMTP transport AND the config package, which is only true here, in the package that
// provides the factory. The Spring property names (mail.host, mail.start-tls-required, ...) are the
// MAIL_* variables here, bound by config.FromLookup, so the binding is part of what is proven.

// catalogue answers every (id, locale) with one fixed template, the way the Java test's catalogue did.
func catalogue(t testing.TB) *mail.TemplateRenderer {
	t.Helper()
	return mailtest.Renderer(t, mail.CatalogFunc(func(string, string) (mail.MailTemplate, bool) {
		return mailtest.Template(t, "Subject", "Body"), true
	}))
}

// environment binds MAIL_* variables the way a process environment would. A variable given as ""
// is present but empty, which counts as unset.
func environment(t testing.TB, variables map[string]string) config.Properties {
	t.Helper()
	p, err := config.FromLookup(func(name string) (string, bool) {
		value, ok := variables[name]
		return value, ok
	})
	if err != nil {
		t.Fatalf("FromLookup: %v", err)
	}
	return p
}

// logOutput is a logger whose output the test can read.
func logOutput() (*slog.Logger, *bytes.Buffer) {
	var out bytes.Buffer
	return slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})), &out
}

func selectMailer(t testing.TB, p config.Properties, renderer *mail.TemplateRenderer, logger *slog.Logger) (mail.Mailer, error) {
	t.Helper()
	return config.NewMailer(p, renderer, config.WithSMTP(smtp.FromProperties), config.WithLogger(logger))
}

func requireSMTPMailer(t *testing.T, mailer mail.Mailer) *smtp.Mailer {
	t.Helper()
	smtpMailer, ok := mailer.(*smtp.Mailer)
	if !ok {
		t.Fatalf("mailer is a %T, want *smtp.Mailer", mailer)
	}
	return smtpMailer
}

func TestHostAndFromSelectSMTP(t *testing.T) {
	p := environment(t, map[string]string{"MAIL_HOST": "smtp.example.com", "MAIL_FROM": "no@example.com"})
	logger, out := logOutput()

	mailer, err := selectMailer(t, p, catalogue(t), logger)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	requireSMTPMailer(t, mailer)
	if !strings.Contains(out.String(), "SMTP smtp.example.com:587 as no@example.com") {
		t.Errorf("the selection did not say what it chose:\n%s", out)
	}
}

func TestSMTPBeatsBrevoAndResend(t *testing.T) {
	cases := map[string]map[string]string{
		"Brevo":             {"MAIL_BREVO_API_KEY": "xkeysib-abc"},
		"Resend":            {"MAIL_RESEND_API_KEY": "re_abc"},
		"both HTTP keys":    {"MAIL_BREVO_API_KEY": "xkeysib-abc", "MAIL_RESEND_API_KEY": "re_abc"},
		"Brevo with a name": {"MAIL_BREVO_API_KEY": "xkeysib-abc", "MAIL_BREVO_SENDER_NAME": "Acme"},
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			variables := map[string]string{"MAIL_HOST": "smtp.example.com", "MAIL_FROM": "no@example.com"}
			for k, v := range extra {
				variables[k] = v
			}

			mailer, err := selectMailer(t, environment(t, variables), catalogue(t), nil)
			if err != nil {
				t.Fatalf("NewMailer: %v", err)
			}

			requireSMTPMailer(t, mailer)
		})
	}
}

func TestNoHostLeavesBrevoToIt(t *testing.T) {
	p := environment(t, map[string]string{"MAIL_BREVO_API_KEY": "xkeysib-abc", "MAIL_FROM": "no@example.com"})

	mailer, err := selectMailer(t, p, catalogue(t), nil)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	if _, ok := mailer.(*brevo.Mailer); !ok {
		t.Errorf("mailer is a %T, want *brevo.Mailer", mailer)
	}
}

func TestNoHostLeavesResendToIt(t *testing.T) {
	p := environment(t, map[string]string{"MAIL_RESEND_API_KEY": "re_abc", "MAIL_FROM": "no@example.com"})

	mailer, err := selectMailer(t, p, catalogue(t), nil)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	if _, ok := mailer.(*resend.Mailer); !ok {
		t.Errorf("mailer is a %T, want *resend.Mailer", mailer)
	}
}

func TestAPresentButEmptyHostIsNotConfiguredAsAnUnsetEnvironmentVariableProduces(t *testing.T) {
	p := environment(t, map[string]string{"MAIL_HOST": "", "MAIL_FROM": "no@example.com"})

	mailer, err := selectMailer(t, p, catalogue(t), nil)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	if _, ok := mailer.(*mail.LoggingMailer); !ok {
		t.Errorf("mailer is a %T, want *mail.LoggingMailer", mailer)
	}
}

func TestAHostWithNoFromIsAHalfConfigurationAndFallsBackLoudly(t *testing.T) {
	p := environment(t, map[string]string{"MAIL_HOST": "smtp.example.com"})
	logger, out := logOutput()

	mailer, err := selectMailer(t, p, catalogue(t), logger)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	if _, ok := mailer.(*mail.LoggingMailer); !ok {
		t.Errorf("mailer is a %T, want *mail.LoggingMailer", mailer)
	}
	log := out.String()
	if !strings.Contains(log, "level=WARN") || !strings.Contains(log, "`mail.from` is not") {
		t.Errorf("the half-configuration was not reported at WARN naming mail.from:\n%s", log)
	}
}

func TestNothingConfiguredStillBoots(t *testing.T) {
	logger, out := logOutput()

	mailer, err := selectMailer(t, environment(t, nil), catalogue(t), logger)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	if _, ok := mailer.(*mail.LoggingMailer); !ok {
		t.Errorf("mailer is a %T, want *mail.LoggingMailer", mailer)
	}
	if !strings.Contains(out.String(), "level=WARN") {
		t.Errorf("an unconfigured mailer must say so at WARN:\n%s", out)
	}
}

func TestWithoutTheSMTPFactoryAHostIsNotReachableAndFallsBackLoudly(t *testing.T) {
	// The Go spelling of a Java application without the mail-smtp jar on its classpath.
	p := environment(t, map[string]string{"MAIL_HOST": "smtp.example.com", "MAIL_FROM": "no@example.com"})
	logger, out := logOutput()

	mailer, err := config.NewMailer(p, catalogue(t), config.WithLogger(logger))
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	if _, ok := mailer.(*mail.LoggingMailer); !ok {
		t.Errorf("mailer is a %T, want *mail.LoggingMailer", mailer)
	}
	if !strings.Contains(out.String(), "level=WARN") || !strings.Contains(out.String(), "smtp.FromProperties") {
		t.Errorf("the missing factory was not reported at WARN:\n%s", out)
	}
}

func TestCredentialsAndReplyToReachTheMailer(t *testing.T) {
	server := newServer(t, withAuth("user", "secret"))
	p := environment(t, map[string]string{
		"MAIL_HOST":      server.Host,
		"MAIL_PORT":      strconv.Itoa(server.Port),
		"MAIL_FROM":      "no@example.com",
		"MAIL_REPLY_TO":  "hi@example.com",
		"MAIL_USERNAME":  "user",
		"MAIL_PASSWORD":  "secret",
		"MAIL_START_TLS": "false",
	})
	mailer, err := selectMailer(t, p, catalogue(t), nil)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}
	requireSMTPMailer(t, mailer)

	if err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com")); err != nil {
		t.Fatalf("Send: %v", err)
	}

	// Port (it reached this server), username and password (it authenticated), from and reply-to.
	got := server.Only(t)
	if got.AuthIdentity != "user" {
		t.Errorf("AuthIdentity = %q, want user", got.AuthIdentity)
	}
	if got.MailFrom != "no@example.com" {
		t.Errorf("envelope sender = %q", got.MailFrom)
	}
	replyTo := addresses(t, parseMessage(t, got.Data), "Reply-To")
	if len(replyTo) != 1 || replyTo[0].Address != "hi@example.com" {
		t.Errorf("Reply-To = %v, want hi@example.com", replyTo)
	}
}

// The password must not be reachable from a log line that prints the mailer. Config masks it in
// String, for exactly this reason; this checks that the mailer built from the properties does not
// carry the password out through any of the verbs a log line uses.
func TestThePasswordIsNotReachableFromALogLineThatPrintsTheMailer(t *testing.T) {
	p := environment(t, map[string]string{
		"MAIL_HOST": "smtp.example.com", "MAIL_FROM": "no@example.com",
		"MAIL_USERNAME": "very-secret-user", "MAIL_PASSWORD": "very-secret-password",
	})
	mailer, err := selectMailer(t, p, catalogue(t), nil)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		if got := fmt.Sprintf(verb, mailer); strings.Contains(got, "very-secret-password") {
			t.Errorf("Sprintf(%q, mailer) contains the password: %s", verb, got)
		}
	}
}

func TestStartTLSReachesTheMailer(t *testing.T) {
	server := newServer(t, withSTARTTLS())
	base := map[string]string{"MAIL_HOST": server.Host, "MAIL_PORT": strconv.Itoa(server.Port), "MAIL_FROM": "no@example.com"}

	t.Run("off: the offer is declined and the message travels in the clear", func(t *testing.T) {
		variables := map[string]string{"MAIL_START_TLS": "false"}
		for k, v := range base {
			variables[k] = v
		}
		mailer, err := selectMailer(t, environment(t, variables), catalogue(t), nil)
		if err != nil {
			t.Fatalf("NewMailer: %v", err)
		}

		if err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com")); err != nil {
			t.Fatalf("Send: %v", err)
		}

		if server.Only(t).TLS {
			t.Error("the connection was upgraded although MAIL_START_TLS=false")
		}
	})

	t.Run("on (the default): the offer is taken, and a certificate the system does not trust is refused", func(t *testing.T) {
		other := newServer(t, withSTARTTLS())
		variables := map[string]string{"MAIL_HOST": other.Host, "MAIL_PORT": strconv.Itoa(other.Port), "MAIL_FROM": "no@example.com"}
		mailer, err := selectMailer(t, environment(t, variables), catalogue(t), nil)
		if err != nil {
			t.Fatalf("NewMailer: %v", err)
		}

		err = mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

		var verification *tls.CertificateVerificationError
		if !errors.As(err, &verification) {
			t.Errorf("error = %v, want the upgrade attempted and its certificate refused", err)
		}
		other.RequireNone(t)
	})
}

func TestStartTLSRequiredReachesTheMailerAndRefusesAPlainServer(t *testing.T) {
	server := newServer(t)
	variables := map[string]string{
		"MAIL_HOST": server.Host, "MAIL_PORT": strconv.Itoa(server.Port), "MAIL_FROM": "no@example.com",
		"MAIL_START_TLS_REQUIRED": "true",
	}
	mailer, err := selectMailer(t, environment(t, variables), catalogue(t), nil)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	err = mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	requireTransportError(t, err)
	if cause := errors.Unwrap(err).Error(); !strings.Contains(cause, "STARTTLS") {
		t.Errorf("cause = %q, want it to name STARTTLS", cause)
	}
	server.RequireNone(t)
}

func TestStartTLSRequiredWithoutStartTLSIsRefusedAndTheMessageNamesIt(t *testing.T) {
	p := environment(t, map[string]string{
		"MAIL_HOST": "smtp.example.com", "MAIL_FROM": "no@example.com",
		"MAIL_START_TLS": "false", "MAIL_START_TLS_REQUIRED": "true",
	})

	t.Run("through the selection", func(t *testing.T) {
		_, err := selectMailer(t, p, catalogue(t), nil)

		requireInvalid(t, err, "startTlsRequired")
	})
	t.Run("through the factory directly", func(t *testing.T) {
		_, err := smtp.FromProperties(p, catalogue(t))

		requireInvalid(t, err, "startTlsRequired")
	})
}

func TestStartTLSRequiredOnItsOwnStillBuildsTheMailer(t *testing.T) {
	p := environment(t, map[string]string{
		"MAIL_HOST": "smtp.example.com", "MAIL_FROM": "no@example.com", "MAIL_START_TLS_REQUIRED": "true",
	})

	mailer, err := selectMailer(t, p, catalogue(t), nil)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	requireSMTPMailer(t, mailer)
}

func TestNoCatalogueNoMailer(t *testing.T) {
	p := environment(t, map[string]string{"MAIL_HOST": "smtp.example.com", "MAIL_FROM": "no@example.com"})

	mailer, err := selectMailer(t, p, nil, nil)

	if mailer != nil {
		t.Errorf("mailer = %T, want none", mailer)
	}
	requireInvalid(t, err, "renderer")
	if _, err := smtp.FromProperties(p, nil); !errors.Is(err, mail.ErrInvalid) {
		t.Errorf("FromProperties with a nil renderer: error = %v, want mail.ErrInvalid", err)
	}
}

// --- Go-only: what the factory does with each property -------------------------------------------

func TestABlankUsernameMeansNoAuthenticationEvenWithAPassword(t *testing.T) {
	server := newServer(t) // offers no AUTH: enabling it would fail the send outright
	p := environment(t, map[string]string{
		"MAIL_HOST": server.Host, "MAIL_PORT": strconv.Itoa(server.Port), "MAIL_FROM": "no@example.com",
		"MAIL_USERNAME": "   ", "MAIL_PASSWORD": "secret",
	})
	mailer, err := selectMailer(t, p, catalogue(t), nil)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	if err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com")); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if got := server.Only(t); got.AuthIdentity != "" || server.AuthAttempts() != 0 {
		t.Errorf("AuthIdentity = %q, attempts = %d, want no authentication", got.AuthIdentity, server.AuthAttempts())
	}
}

func TestAUsernameTurnsAuthenticationOn(t *testing.T) {
	server := newServer(t) // offers no AUTH
	p := environment(t, map[string]string{
		"MAIL_HOST": server.Host, "MAIL_PORT": strconv.Itoa(server.Port), "MAIL_FROM": "no@example.com",
		"MAIL_USERNAME": "user",
	})
	mailer, err := selectMailer(t, p, catalogue(t), nil)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	err = mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	requireTransportError(t, err)
	if cause := errors.Unwrap(err).Error(); !strings.Contains(cause, "AUTH") {
		t.Errorf("cause = %q, want it to say AUTH is not offered", cause)
	}
}

func TestTheTimeoutPropertyReachesTheMailer(t *testing.T) {
	server := newServer(t, stallingInData())
	p := environment(t, map[string]string{
		"MAIL_HOST": server.Host, "MAIL_PORT": strconv.Itoa(server.Port), "MAIL_FROM": "no@example.com",
		"MAIL_TIMEOUT": "300ms",
	})
	mailer, err := selectMailer(t, p, catalogue(t), nil)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}
	started := time.Now()

	err = awaitResult(t, sendResult(func() error { return mailer.Send(context.Background(), mailTo(t, "recipient@example.com")) }))

	requireTransportError(t, err)
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Errorf("Send took %s with MAIL_TIMEOUT=300ms", elapsed)
	}
}

func TestPropertiesTheConfigRefusesAreRefusedByTheFactory(t *testing.T) {
	cases := map[string]func(*config.Properties){
		"port zero":        func(p *config.Properties) { p.Port = 0 },
		"port above 65535": func(p *config.Properties) { p.Port = 70000 },
		"negative port":    func(p *config.Properties) { p.Port = -25 },
		"zero timeout":     func(p *config.Properties) { p.Timeout = 0 },
		"negative timeout": func(p *config.Properties) { p.Timeout = -time.Second },
		"blank host":       func(p *config.Properties) { p.Host = "  " },
		"blank from":       func(p *config.Properties) { p.From = "" },
		"required, no tls": func(p *config.Properties) { p.StartTLS, p.StartTLSRequired = false, true },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			p := config.DefaultProperties()
			p.Host, p.From = "smtp.example.com", "no@example.com"
			mutate(&p)

			_, err := smtp.FromProperties(p, catalogue(t))

			if !errors.Is(err, mail.ErrInvalid) {
				t.Errorf("error = %v, want mail.ErrInvalid", err)
			}
		})
	}
}

func TestTheDefaultPropertiesBuildAnSMTPMailerOnPort587WithStartTLSOn(t *testing.T) {
	p := config.DefaultProperties()
	p.Host, p.From = "smtp.example.com", "no@example.com"

	mailer, err := smtp.FromProperties(p, catalogue(t))
	if err != nil {
		t.Fatalf("FromProperties: %v", err)
	}

	requireSMTPMailer(t, mailer)
	if p.Port != 587 || !p.StartTLS || p.StartTLSRequired || p.Timeout != 10*time.Second {
		t.Errorf("defaults = port %d, startTLS %v, required %v, timeout %s", p.Port, p.StartTLS, p.StartTLSRequired, p.Timeout)
	}
}
