package config_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/brevo"
	"github.com/blagojsk/mail/golang/mail/config"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
	"github.com/blagojsk/mail/golang/mail/resend"
)

// selRecord is one log record: the level and the message are what the selection is judged on.
type selRecord struct {
	level   slog.Level
	message string
}

// selHandler is a slog.Handler that records everything it is given, at every level.
type selHandler struct {
	mu      sync.Mutex
	records []selRecord
}

func (h *selHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *selHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, selRecord{level: r.Level, message: r.Message})
	return nil
}

func (h *selHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *selHandler) WithGroup(string) slog.Handler      { return h }

func (h *selHandler) all() []selRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]selRecord(nil), h.records...)
}

// at returns the messages logged at level.
func (h *selHandler) at(level slog.Level) []string {
	var out []string
	for _, r := range h.all() {
		if r.level == level {
			out = append(out, r.message)
		}
	}
	return out
}

// selFakeSMTP stands in for the SMTP mailer, which lives in a package that imports config.
type selFakeSMTP struct{}

func (*selFakeSMTP) Send(context.Context, mail.Mail) error { return nil }

// selFactory is a fake SMTP factory that remembers how it was called.
type selFactory struct {
	calls    int
	gotProps config.Properties
	gotRend  *mail.TemplateRenderer
	mailer   mail.Mailer
	err      error
}

func newSelFactory() *selFactory { return &selFactory{mailer: &selFakeSMTP{}} }

func (f *selFactory) build(p config.Properties, renderer *mail.TemplateRenderer) (mail.Mailer, error) {
	f.calls++
	f.gotProps = p
	f.gotRend = renderer
	if f.err != nil {
		return nil, f.err
	}
	return f.mailer, nil
}

func selRenderer(t *testing.T) *mail.TemplateRenderer {
	t.Helper()
	return mailtest.RendererFor(t, "welcome", "mk",
		mailtest.Template(t, "Здраво {{name}}", "Добредојде."))
}

// selProps is DefaultProperties with edits applied: what an environment with those variables set
// binds to.
func selProps(edit func(*config.Properties)) config.Properties {
	p := config.DefaultProperties()
	if edit != nil {
		edit(&p)
	}
	return p
}

// selKind names the concrete type the selection produced.
func selKind(m mail.Mailer) string {
	switch m.(type) {
	case *brevo.Mailer:
		return "brevo"
	case *resend.Mailer:
		return "resend"
	case *mail.LoggingMailer:
		return "logging"
	case *selFakeSMTP:
		return "smtp"
	case nil:
		return "nil"
	default:
		return fmt.Sprintf("other(%T)", m)
	}
}

// selNew runs NewMailer with a recording logger and, when smtp is set, the fake SMTP factory.
func selNew(t *testing.T, p config.Properties, smtp bool) (mail.Mailer, *selHandler, *selFactory) {
	t.Helper()
	handler := &selHandler{}
	factory := newSelFactory()
	options := []config.Option{config.WithLogger(slog.New(handler))}
	if smtp {
		options = append(options, config.WithSMTP(factory.build))
	}
	mailer, err := config.NewMailer(p, selRenderer(t), options...)
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}
	return mailer, handler, factory
}

// The three WARN texts, told apart by what each one names.
const (
	warnFrom    = "from"
	warnNoSMTP  = "nosmtp"
	warnNothing = "nothing"
	warnNone    = ""
)

func selCheckWarning(t *testing.T, handler *selHandler, which string) {
	t.Helper()
	warnings := handler.at(slog.LevelWarn)
	if which == warnNone {
		if len(warnings) != 0 {
			t.Errorf("logged WARN %q, want none", warnings)
		}
		return
	}
	if len(warnings) != 1 {
		t.Fatalf("logged %d WARN records %q, want exactly 1", len(warnings), warnings)
	}
	message := warnings[0]
	var want, notWant []string
	switch which {
	case warnFrom:
		want = []string{"`mail.from`", "not", "logged instead", "Set MAIL_FROM"}
		notWant = []string{"mail/smtp", "Mail is not configured"}
	case warnNoSMTP:
		want = []string{"`mail.host`", "no SMTP mailer was created", "logged", "mail/smtp", "config.WithSMTP", "smtp.FromProperties"}
		notWant = []string{"`mail.from`", "Mail is not configured"}
	case warnNothing:
		want = []string{"Mail is not configured", "logged at WARN", "MAIL_HOST", "mail/smtp", "MAIL_BREVO_API_KEY", "MAIL_RESEND_API_KEY", "MAIL_FROM"}
		notWant = []string{"`mail.from`", "no SMTP mailer was created"}
	default:
		t.Fatalf("unknown warning kind %q", which)
	}
	for _, w := range want {
		if !strings.Contains(message, w) {
			t.Errorf("WARN %q does not contain %q", message, w)
		}
	}
	for _, w := range notWant {
		if strings.Contains(message, w) {
			t.Errorf("WARN %q must not contain %q", message, w)
		}
	}
}

func TestNewMailerWhichMailer(t *testing.T) {
	const key = "xkeysib-abc"

	rows := []struct {
		name string
		edit func(*config.Properties)
		smtp bool
		want string
		warn string
	}{
		// The Java "which mailer" rows.
		{"nothing configured boots, with a mailer that only logs", nil, false, "logging", warnNothing},
		{"brevoKeyAndFromSelectsBrevo", func(p *config.Properties) { p.Brevo.APIKey = key; p.From = "no@example.com" }, false, "brevo", warnNone},
		{"a Brevo key with no mail.from is a half-configuration, not a configuration",
			func(p *config.Properties) { p.Brevo.APIKey = key }, false, "logging", warnFrom},
		{"resendKeyAndFromSelectsResend", func(p *config.Properties) { p.Resend.APIKey = "re_abc"; p.From = "no@example.com" }, false, "resend", warnNone},
		{"a Resend key with no mail.from is a half-configuration, not a configuration",
			func(p *config.Properties) { p.Resend.APIKey = "re_abc" }, false, "logging", warnFrom},
		{"mail.host without the mail-smtp artifact falls back rather than failing",
			func(p *config.Properties) { p.Host = "smtp.example.com"; p.From = "no@example.com" }, false, "logging", warnNoSMTP},

		// Present-but-empty, which is what an unset environment variable actually looks like.
		{"mail.brevo.api-key= (empty) is not configured",
			func(p *config.Properties) { p.Brevo.APIKey = ""; p.From = "no@example.com" }, false, "logging", warnNothing},
		{"mail.resend.api-key= (empty) is not configured",
			func(p *config.Properties) { p.Resend.APIKey = ""; p.From = "no@example.com" }, false, "logging", warnNothing},
		{"mail.from= (empty) disqualifies an otherwise complete Brevo configuration",
			func(p *config.Properties) { p.Brevo.APIKey = key; p.From = "" }, false, "logging", warnFrom},
		{"a blank-but-present host is not a host",
			func(p *config.Properties) { p.Host = "   "; p.From = "no@example.com" }, false, "logging", warnNothing},
		{"a whitespace-only Brevo key is not a key",
			func(p *config.Properties) { p.Brevo.APIKey = " \t "; p.From = "no@example.com" }, false, "logging", warnNothing},
		{"a whitespace-only Resend key is not a key",
			func(p *config.Properties) { p.Resend.APIKey = "  "; p.From = "no@example.com" }, false, "logging", warnNothing},
		{"a whitespace-only mail.from is not an address",
			func(p *config.Properties) { p.Brevo.APIKey = key; p.From = "   " }, false, "logging", warnFrom},
		{"a lone from, naming no transport, is just an unconfigured mailer",
			func(p *config.Properties) { p.From = "no@example.com" }, false, "logging", warnNothing},

		// SMTP, with the factory wired in.
		{"SMTP with host and from and the factory selects SMTP",
			func(p *config.Properties) { p.Host = "smtp.example.com"; p.From = "no@example.com" }, true, "smtp", warnNone},
		{"SMTP without mail.from is a half-configuration even with the factory",
			func(p *config.Properties) { p.Host = "smtp.example.com" }, true, "logging", warnFrom},
		{"a blank host with the factory is not SMTP",
			func(p *config.Properties) { p.Host = "  "; p.From = "no@example.com" }, true, "logging", warnNothing},
		{"the factory alone, with nothing configured, is not SMTP", nil, true, "logging", warnNothing},
		{"SMTP outranks Brevo",
			func(p *config.Properties) {
				p.Host = "smtp.example.com"
				p.From = "no@example.com"
				p.Brevo.APIKey = key
			}, true, "smtp", warnNone},
		{"SMTP outranks Resend",
			func(p *config.Properties) {
				p.Host = "smtp.example.com"
				p.From = "no@example.com"
				p.Resend.APIKey = "re_abc"
			}, true, "smtp", warnNone},
		{"SMTP outranks the both-keys refusal: it is answered before that check runs",
			func(p *config.Properties) {
				p.Host = "smtp.example.com"
				p.From = "no@example.com"
				p.Brevo.APIKey = key
				p.Resend.APIKey = "re_abc"
			}, true, "smtp", warnNone},
		{"an SMTP host without the factory still reaches Brevo",
			func(p *config.Properties) {
				p.Host = "smtp.example.com"
				p.From = "no@example.com"
				p.Brevo.APIKey = key
			}, false, "brevo", warnNone},
		{"an SMTP host without the factory still reaches Resend",
			func(p *config.Properties) {
				p.Host = "smtp.example.com"
				p.From = "no@example.com"
				p.Resend.APIKey = "re_abc"
			}, false, "resend", warnNone},
		{"a host and a Brevo key with no from is a missing from, not a missing wiring",
			func(p *config.Properties) { p.Host = "smtp.example.com"; p.Brevo.APIKey = key }, false, "logging", warnFrom},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			mailer, handler, factory := selNew(t, selProps(row.edit), row.smtp)

			if got := selKind(mailer); got != row.want {
				t.Fatalf("selected %s, want %s", got, row.want)
			}
			selCheckWarning(t, handler, row.warn)
			wantCalls := 0
			if row.want == "smtp" {
				wantCalls = 1
			}
			if factory.calls != wantCalls {
				t.Errorf("the SMTP factory was called %d times, want %d", factory.calls, wantCalls)
			}
			if row.warn == warnNone {
				if infos := handler.at(slog.LevelInfo); len(infos) != 1 || !strings.HasPrefix(infos[0], "Mail configured: ") {
					t.Errorf("INFO records = %q, want exactly one starting %q", infos, "Mail configured: ")
				}
			}
		})
	}
}

func TestNewMailerBothHTTPProviders(t *testing.T) {
	t.Run("both keys plus mail.from fails startup naming both properties", func(t *testing.T) {
		p := selProps(func(p *config.Properties) {
			p.Brevo.APIKey = "xkeysib-abc"
			p.Resend.APIKey = "re_abc"
			p.From = "no@example.com"
		})

		selExpectBothProviders(t, p, false)
	})

	t.Run("both keys with no mail.from also fails startup — judged on the keys alone", func(t *testing.T) {
		p := selProps(func(p *config.Properties) {
			p.Brevo.APIKey = "xkeysib-abc"
			p.Resend.APIKey = "re_abc"
		})

		selExpectBothProviders(t, p, false)
	})

	t.Run("the refusal is judged on the keys alone even when Properties is entirely empty but for them", func(t *testing.T) {
		p := config.Properties{Brevo: config.Provider{APIKey: "xkeysib-abc"}, Resend: config.Provider{APIKey: "re_abc"}}

		selExpectBothProviders(t, p, false)
	})

	t.Run("both keys with a host but no from is still a refusal, not the missing-from fallback", func(t *testing.T) {
		p := selProps(func(p *config.Properties) {
			p.Host = "smtp.example.com"
			p.Brevo.APIKey = "xkeysib-abc"
			p.Resend.APIKey = "re_abc"
		})

		selExpectBothProviders(t, p, true)
	})

	t.Run("both keys and a host with from, but no SMTP wiring, is a refusal", func(t *testing.T) {
		p := selProps(func(p *config.Properties) {
			p.Host = "smtp.example.com"
			p.From = "no@example.com"
			p.Brevo.APIKey = "xkeysib-abc"
			p.Resend.APIKey = "re_abc"
		})

		selExpectBothProviders(t, p, false)
	})

	t.Run("a whitespace-only second key is not a second key", func(t *testing.T) {
		p := selProps(func(p *config.Properties) {
			p.Brevo.APIKey = "xkeysib-abc"
			p.Resend.APIKey = "   "
			p.From = "no@example.com"
		})

		mailer, _, _ := selNew(t, p, false)

		if got := selKind(mailer); got != "brevo" {
			t.Errorf("selected %s, want brevo", got)
		}
	})
}

// selExpectBothProviders asserts the both-keys refusal, and that it names both properties.
func selExpectBothProviders(t *testing.T, p config.Properties, smtp bool) {
	t.Helper()
	handler := &selHandler{}
	options := []config.Option{config.WithLogger(slog.New(handler))}
	if smtp {
		options = append(options, config.WithSMTP(newSelFactory().build))
	}

	mailer, err := config.NewMailer(p, selRenderer(t), options...)

	if err == nil {
		t.Fatalf("NewMailer selected %s, want a refusal", selKind(mailer))
	}
	if mailer != nil {
		t.Errorf("mailer = %v alongside the refusal, want nil", mailer)
	}
	if !errors.Is(err, config.ErrBothProviders) {
		t.Errorf("err = %v, want errors.Is(err, config.ErrBothProviders)", err)
	}
	if !errors.Is(err, mail.ErrInvalid) {
		t.Errorf("err = %v, want errors.Is(err, mail.ErrInvalid)", err)
	}
	if errors.Is(err, mail.ErrMail) {
		t.Errorf("err = %v must not match mail.ErrMail: a refusal is not a delivery failure", err)
	}
	for _, name := range []string{"mail.brevo.api-key", "mail.resend.api-key"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("message %q does not name %s", err.Error(), name)
		}
	}
	if records := handler.all(); len(records) != 0 {
		t.Errorf("logged %v on a refusal, want nothing", records)
	}
}

func TestNewMailerWiring(t *testing.T) {
	t.Run("no TemplateCatalog bean, no Mailer — this library ships no wording", func(t *testing.T) {
		p := selProps(func(p *config.Properties) { p.Brevo.APIKey = "xkeysib-abc"; p.From = "no@example.com" })
		handler := &selHandler{}
		factory := newSelFactory()

		mailer, err := config.NewMailer(p, nil, config.WithLogger(slog.New(handler)), config.WithSMTP(factory.build))

		if !errors.Is(err, mail.ErrInvalid) {
			t.Fatalf("err = %v, want errors.Is(err, mail.ErrInvalid)", err)
		}
		if !strings.Contains(err.Error(), "renderer") {
			t.Errorf("message %q does not name the renderer", err.Error())
		}
		var invalid *mail.InvalidError
		if !errors.As(err, &invalid) || invalid.Field != "renderer" {
			t.Errorf("err = %#v, want an InvalidError for field %q", err, "renderer")
		}
		if mailer != nil {
			t.Errorf("mailer = %v alongside the refusal, want nil", mailer)
		}
		if factory.calls != 0 || len(handler.all()) != 0 {
			t.Errorf("a refused renderer still called the factory %d times and logged %v", factory.calls, handler.all())
		}
	})

	t.Run("a nil renderer is refused whatever the properties select", func(t *testing.T) {
		for name, edit := range map[string]func(*config.Properties){
			"nothing":  nil,
			"smtp":     func(p *config.Properties) { p.Host = "smtp.example.com"; p.From = "no@example.com" },
			"resend":   func(p *config.Properties) { p.Resend.APIKey = "re_abc"; p.From = "no@example.com" },
			"both":     func(p *config.Properties) { p.Brevo.APIKey = "a"; p.Resend.APIKey = "b" },
			"zeroness": func(p *config.Properties) { *p = config.Properties{} },
		} {
			t.Run(name, func(t *testing.T) {
				_, err := config.NewMailer(selProps(edit), nil, config.WithSMTP(newSelFactory().build))

				if !errors.Is(err, mail.ErrInvalid) || errors.Is(err, config.ErrBothProviders) {
					t.Errorf("err = %v, want the nil-renderer refusal", err)
				}
			})
		}
	})

	t.Run("rendererIsRegisteredOverTheConsumersCatalog: the renderer handed in is the one the selected mailer renders through", func(t *testing.T) {
		renderer := selRenderer(t)
		required, err := renderer.RequiredVariables("welcome", "mk")
		if err != nil || len(required) != 1 || required[0] != "name" {
			t.Fatalf("RequiredVariables = (%v, %v), want [name]", required, err)
		}

		handler := &selHandler{}
		mailer, err := config.NewMailer(config.DefaultProperties(), renderer, config.WithLogger(slog.New(handler)))
		if err != nil {
			t.Fatalf("NewMailer: %v", err)
		}
		msg := mailtest.Mail(t, "welcome", "mk", map[string]string{"name": "Ана"})
		if err := mailer.Send(context.Background(), msg); err != nil {
			t.Fatalf("Send: %v", err)
		}

		var found bool
		for _, message := range handler.at(slog.LevelWarn) {
			if strings.Contains(message, "[Здраво Ана]") && strings.Contains(message, "Добредојде.") {
				found = true
			}
		}
		if !found {
			t.Errorf("WARN records %q do not carry the text rendered through the catalogue", handler.at(slog.LevelWarn))
		}
	})

	t.Run("the SMTP factory receives the properties and the renderer it was selected with", func(t *testing.T) {
		renderer := selRenderer(t)
		p := selProps(func(p *config.Properties) {
			p.Host = "smtp.example.com"
			p.Port = 2525
			p.From = "no@example.com"
			p.Password = "secret"
		})
		factory := newSelFactory()

		mailer, err := config.NewMailer(p, renderer, config.WithSMTP(factory.build), config.WithLogger(slog.New(&selHandler{})))

		if err != nil {
			t.Fatalf("NewMailer: %v", err)
		}
		if mailer != factory.mailer {
			t.Errorf("selected %v, want exactly what the factory built", mailer)
		}
		if factory.gotRend != renderer {
			t.Error("the factory got a different renderer")
		}
		if factory.gotProps != p {
			t.Errorf("the factory got %+v, want %+v", factory.gotProps, p)
		}
	})

	t.Run("a failing SMTP factory fails the selection with its error, and nothing is logged as configured", func(t *testing.T) {
		boom := mail.NewError("smtp is broken", nil)
		factory := newSelFactory()
		factory.err = boom
		handler := &selHandler{}
		p := selProps(func(p *config.Properties) { p.Host = "smtp.example.com"; p.From = "no@example.com" })

		mailer, err := config.NewMailer(p, selRenderer(t), config.WithSMTP(factory.build), config.WithLogger(slog.New(handler)))

		if err != error(boom) {
			t.Errorf("err = %v, want exactly the factory's error", err)
		}
		if mailer != nil {
			t.Errorf("mailer = %v alongside the error, want nil", mailer)
		}
		if infos := handler.at(slog.LevelInfo); len(infos) != 0 {
			t.Errorf("logged INFO %q after a failed construction", infos)
		}
	})

	t.Run("a nil logger falls back to slog.Default", func(t *testing.T) {
		for name, option := range map[string]func() []config.Option{
			"no option":        func() []config.Option { return nil },
			"WithLogger(nil)":  func() []config.Option { return []config.Option{config.WithLogger(nil)} },
			"nil logger twice": func() []config.Option { return []config.Option{config.WithLogger(nil), config.WithLogger(nil)} },
		} {
			t.Run(name, func(t *testing.T) {
				// These replace the process-wide default and so must not run in parallel.
				defaultHandler := &selHandler{}
				previous := slog.Default()
				slog.SetDefault(slog.New(defaultHandler))
				t.Cleanup(func() { slog.SetDefault(previous) })

				mailer, err := config.NewMailer(config.DefaultProperties(), selRenderer(t), option()...)
				if err != nil {
					t.Fatalf("NewMailer: %v", err)
				}

				if got := selKind(mailer); got != "logging" {
					t.Errorf("selected %s, want logging", got)
				}
				selCheckWarning(t, defaultHandler, warnNothing)
				if err := mailer.Send(context.Background(), mailtest.Mail(t, "welcome", "mk", map[string]string{"name": "Ана"})); err != nil {
					t.Fatalf("Send: %v", err)
				}
				if warnings := defaultHandler.at(slog.LevelWarn); len(warnings) != 2 {
					t.Errorf("the default logger got %d WARN records %q, want the selection warning and the sent message", len(warnings), warnings)
				}
			})
		}
	})

	t.Run("the logging fallback logs through the logger it was given", func(t *testing.T) {
		mailer, handler, _ := selNew(t, config.DefaultProperties(), false)
		if err := mailer.Send(context.Background(), mailtest.Mail(t, "welcome", "mk", map[string]string{"name": "Ана"})); err != nil {
			t.Fatalf("Send: %v", err)
		}

		if warnings := handler.at(slog.LevelWarn); len(warnings) != 2 {
			t.Errorf("WARN records %q, want the selection warning and the sent message", warnings)
		}
	})

	t.Run("what is logged as configured names the target and never the credentials", func(t *testing.T) {
		const brevoKey, resendKey, password = "xkeysib-SECRET", "re_SECRET", "smtp-SECRET"
		rows := []struct {
			name   string
			edit   func(*config.Properties)
			smtp   bool
			wanted []string
		}{
			{"smtp", func(p *config.Properties) {
				p.Host = "smtp.example.com"
				p.Port = 2525
				p.From = "no@example.com"
				p.Password = password
			}, true, []string{"Mail configured: SMTP smtp.example.com:2525 as no@example.com"}},
			{"brevo", func(p *config.Properties) {
				p.Brevo.APIKey = brevoKey
				p.From = "no@example.com"
				p.Brevo.BaseURL = "https://example.test/v3"
			}, false, []string{"Mail configured: Brevo API at https://example.test/v3, sending as no@example.com"}},
			{"resend", func(p *config.Properties) {
				p.Resend.APIKey = resendKey
				p.From = "no@example.com"
			}, false, []string{"Mail configured: Resend API at " + resend.DefaultBaseURL + ", sending as no@example.com"}},
		}
		for _, row := range rows {
			t.Run(row.name, func(t *testing.T) {
				_, handler, _ := selNew(t, selProps(row.edit), row.smtp)

				infos := handler.at(slog.LevelInfo)
				if len(infos) != 1 || infos[0] != row.wanted[0] {
					t.Errorf("INFO records = %q, want %q", infos, row.wanted)
				}
				for _, record := range handler.all() {
					for _, secret := range []string{brevoKey, resendKey, password} {
						if strings.Contains(record.message, secret) {
							t.Errorf("record %q leaks a credential", record.message)
						}
					}
				}
			})
		}
	})

	t.Run("a configured transport that cannot be built is a refusal, not a silent fallback", func(t *testing.T) {
		rows := []struct {
			name string
			edit func(*config.Properties)
		}{
			{"brevo with a relative base URL", func(p *config.Properties) { p.Brevo.APIKey = "k"; p.From = "no@example.com"; p.Brevo.BaseURL = "/v3" }},
			{"brevo with a zero timeout", func(p *config.Properties) { p.Brevo.APIKey = "k"; p.From = "no@example.com"; p.Timeout = 0 }},
			{"brevo with a negative timeout", func(p *config.Properties) { p.Brevo.APIKey = "k"; p.From = "no@example.com"; p.Timeout = -time.Second }},
			{"resend with a relative base URL", func(p *config.Properties) { p.Resend.APIKey = "k"; p.From = "no@example.com"; p.Resend.BaseURL = "/v1" }},
			{"resend with a zero timeout", func(p *config.Properties) { p.Resend.APIKey = "k"; p.From = "no@example.com"; p.Timeout = 0 }},
		}
		for _, row := range rows {
			t.Run(row.name, func(t *testing.T) {
				handler := &selHandler{}

				mailer, err := config.NewMailer(selProps(row.edit), selRenderer(t), config.WithLogger(slog.New(handler)))

				if !errors.Is(err, mail.ErrInvalid) {
					t.Errorf("err = %v, want errors.Is(err, mail.ErrInvalid)", err)
				}
				if mailer != nil {
					t.Errorf("mailer = %v alongside the error, want nil", mailer)
				}
				if records := handler.all(); len(records) != 0 {
					t.Errorf("logged %v, want nothing", records)
				}
			})
		}
	})

	t.Run("a blank base URL selects the provider's production API", func(t *testing.T) {
		for name, edit := range map[string]func(*config.Properties){
			"brevo":  func(p *config.Properties) { p.Brevo.APIKey = "k"; p.Brevo.BaseURL = "" },
			"resend": func(p *config.Properties) { p.Resend.APIKey = "k"; p.Resend.BaseURL = "  " },
		} {
			t.Run(name, func(t *testing.T) {
				p := selProps(edit)
				p.From = "no@example.com"

				mailer, handler, _ := selNew(t, p, false)

				if got := selKind(mailer); got != name {
					t.Fatalf("selected %s, want %s", got, name)
				}
				infos := handler.at(slog.LevelInfo)
				wantURL := map[string]string{"brevo": brevo.DefaultBaseURL, "resend": resend.DefaultBaseURL}[name]
				if len(infos) != 1 || !strings.Contains(infos[0], wantURL) {
					t.Errorf("INFO records = %q, want one naming %s", infos, wantURL)
				}
			})
		}
	})
}

func TestErrBothProviders(t *testing.T) {
	t.Run("it is an ErrInvalid and not an ErrMail", func(t *testing.T) {
		if !errors.Is(config.ErrBothProviders, mail.ErrInvalid) {
			t.Error("ErrBothProviders does not match mail.ErrInvalid")
		}
		if errors.Is(config.ErrBothProviders, mail.ErrMail) {
			t.Error("ErrBothProviders matches mail.ErrMail")
		}
	})

	t.Run("it names both properties and what to do", func(t *testing.T) {
		message := config.ErrBothProviders.Error()
		for _, want := range []string{"mail.brevo.api-key", "mail.resend.api-key", "exactly one"} {
			if !strings.Contains(message, want) {
				t.Errorf("message %q does not contain %q", message, want)
			}
		}
	})

	t.Run("it is the same value every time, so errors.Is works across a wrap", func(t *testing.T) {
		wrapped := fmt.Errorf("starting up: %w", config.ErrBothProviders)

		if !errors.Is(wrapped, config.ErrBothProviders) || !errors.Is(wrapped, mail.ErrInvalid) {
			t.Errorf("a wrapped refusal %v lost its identity", wrapped)
		}
	})
}
