package config_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/brevo"
	"github.com/blagojsk/mail/golang/mail/config"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
	"github.com/blagojsk/mail/golang/mail/resend"
)

// propLookup is a lookup over a fixed environment.
func propLookup(env map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := env[name]
		return value, ok
	}
}

func propBind(t *testing.T, env map[string]string) config.Properties {
	t.Helper()
	p, err := config.FromLookup(propLookup(env))
	if err != nil {
		t.Fatalf("FromLookup(%v): %v", env, err)
	}
	return p
}

// propAllVariables is every environment variable the package reads.
var propAllVariables = []string{
	config.EnvFrom, config.EnvReplyTo, config.EnvHost, config.EnvPort, config.EnvUsername,
	config.EnvPassword, config.EnvStartTLS, config.EnvStartTLSRequired, config.EnvTimeout,
	config.EnvBrevoAPIKey, config.EnvBrevoSenderName, config.EnvBrevoBaseURL,
	config.EnvResendAPIKey, config.EnvResendSenderName, config.EnvResendBaseURL,
}

func TestEnvironmentVariableNames(t *testing.T) {
	for constant, want := range map[string]string{
		config.EnvFrom:             "MAIL_FROM",
		config.EnvReplyTo:          "MAIL_REPLY_TO",
		config.EnvHost:             "MAIL_HOST",
		config.EnvPort:             "MAIL_PORT",
		config.EnvUsername:         "MAIL_USERNAME",
		config.EnvPassword:         "MAIL_PASSWORD",
		config.EnvStartTLS:         "MAIL_START_TLS",
		config.EnvStartTLSRequired: "MAIL_START_TLS_REQUIRED",
		config.EnvTimeout:          "MAIL_TIMEOUT",
		config.EnvBrevoAPIKey:      "MAIL_BREVO_API_KEY",
		config.EnvBrevoSenderName:  "MAIL_BREVO_SENDER_NAME",
		config.EnvBrevoBaseURL:     "MAIL_BREVO_BASE_URL",
		config.EnvResendAPIKey:     "MAIL_RESEND_API_KEY",
		config.EnvResendSenderName: "MAIL_RESEND_SENDER_NAME",
		config.EnvResendBaseURL:    "MAIL_RESEND_BASE_URL",
	} {
		if constant != want {
			t.Errorf("variable name = %q, want %q", constant, want)
		}
	}
}

func TestDefaultProperties(t *testing.T) {
	t.Run("port 587, STARTTLS attempted but not required, ten seconds, the production base URLs", func(t *testing.T) {
		p := config.DefaultProperties()

		if p.Port != 587 {
			t.Errorf("Port = %d, want 587", p.Port)
		}
		if !p.StartTLS {
			t.Error("StartTLS = false, want true")
		}
		if p.StartTLSRequired {
			t.Error("StartTLSRequired = true, want false")
		}
		if p.Timeout != 10*time.Second {
			t.Errorf("Timeout = %v, want 10s", p.Timeout)
		}
		if p.Brevo.BaseURL != "https://api.brevo.com/v3" || brevo.DefaultBaseURL != "https://api.brevo.com/v3" {
			t.Errorf("Brevo.BaseURL = %q, want https://api.brevo.com/v3", p.Brevo.BaseURL)
		}
		if p.Resend.BaseURL != "https://api.resend.com" || resend.DefaultBaseURL != "https://api.resend.com" {
			t.Errorf("Resend.BaseURL = %q, want https://api.resend.com", p.Resend.BaseURL)
		}
	})

	t.Run("everything else is blank, so an application with no mail configuration boots", func(t *testing.T) {
		p := config.DefaultProperties()

		for name, value := range map[string]string{
			"From": p.From, "ReplyTo": p.ReplyTo, "Host": p.Host, "Username": p.Username, "Password": p.Password,
			"Brevo.APIKey": p.Brevo.APIKey, "Brevo.SenderName": p.Brevo.SenderName,
			"Resend.APIKey": p.Resend.APIKey, "Resend.SenderName": p.Resend.SenderName,
		} {
			if value != "" {
				t.Errorf("%s = %q, want blank", name, value)
			}
		}
		if p.SMTPConfigured() || p.BrevoConfigured() || p.ResendConfigured() || p.BothHTTPAPIKeysConfigured() || p.FromMissing() {
			t.Errorf("an empty configuration reports something configured or missing: %+v", p)
		}
	})

	t.Run("each call returns its own value", func(t *testing.T) {
		first := config.DefaultProperties()
		first.Port = 1
		first.Brevo.BaseURL = "changed"

		second := config.DefaultProperties()

		if second.Port != 587 || second.Brevo.BaseURL != brevo.DefaultBaseURL {
			t.Errorf("changing one result changed the next: %+v", second)
		}
	})
}

func TestFromLookup(t *testing.T) {
	t.Run("an empty environment binds the defaults", func(t *testing.T) {
		got := propBind(t, map[string]string{})

		if got != config.DefaultProperties() {
			t.Errorf("FromLookup(empty) = %+v, want %+v", got, config.DefaultProperties())
		}
	})

	t.Run("propertiesBindTheDocumentedNames: every variable lands in its field", func(t *testing.T) {
		got := propBind(t, map[string]string{
			"MAIL_FROM":                "no@example.com",
			"MAIL_REPLY_TO":            "hi@example.com",
			"MAIL_HOST":                "smtp.example.com",
			"MAIL_PORT":                "2525",
			"MAIL_USERNAME":            "user",
			"MAIL_PASSWORD":            "secret",
			"MAIL_START_TLS":           "false",
			"MAIL_START_TLS_REQUIRED":  "true",
			"MAIL_TIMEOUT":             "30s",
			"MAIL_BREVO_API_KEY":       "xkeysib-abc",
			"MAIL_BREVO_SENDER_NAME":   "Example",
			"MAIL_BREVO_BASE_URL":      "https://example.test/v3",
			"MAIL_RESEND_API_KEY":      "re_abc",
			"MAIL_RESEND_SENDER_NAME":  "Example Resend",
			"MAIL_RESEND_BASE_URL":     "https://example.test",
			"UNRELATED_MAIL_VARIABLE":  "ignored",
			"MAIL_BREVO_API_KEY_OTHER": "ignored",
		})

		want := config.Properties{
			From:             "no@example.com",
			ReplyTo:          "hi@example.com",
			Host:             "smtp.example.com",
			Port:             2525,
			Username:         "user",
			Password:         "secret",
			StartTLS:         false,
			StartTLSRequired: true,
			Timeout:          30 * time.Second,
			Brevo:            config.Provider{APIKey: "xkeysib-abc", SenderName: "Example", BaseURL: "https://example.test/v3"},
			Resend:           config.Provider{APIKey: "re_abc", SenderName: "Example Resend", BaseURL: "https://example.test"},
		}
		if got != want {
			t.Errorf("FromLookup = %+v, want %+v", got, want)
		}
		if !got.SMTPConfigured() || !got.BrevoConfigured() || !got.ResendConfigured() || got.FromMissing() {
			t.Errorf("predicates disagree with the bound values: %+v", got)
		}
	})

	t.Run("set-but-empty counts as unset, whatever the variable", func(t *testing.T) {
		for _, name := range propAllVariables {
			for label, value := range map[string]string{"empty": "", "spaces": "   ", "tab": "\t"} {
				t.Run(name+" "+label, func(t *testing.T) {
					got := propBind(t, map[string]string{name: value})

					if got != config.DefaultProperties() {
						t.Errorf("%s=%q bound %+v, want the defaults", name, value, got)
					}
				})
			}
		}
	})

	t.Run("set-but-empty does not override a value from another variable", func(t *testing.T) {
		got := propBind(t, map[string]string{"MAIL_HOST": "", "MAIL_FROM": "no@example.com"})

		if got.Host != "" || got.From != "no@example.com" {
			t.Errorf("Host = %q, From = %q", got.Host, got.From)
		}
	})

	t.Run("text values are trimmed", func(t *testing.T) {
		got := propBind(t, map[string]string{
			"MAIL_FROM":          "  no@example.com\t",
			"MAIL_HOST":          " smtp.example.com ",
			"MAIL_BREVO_API_KEY": "\nxkeysib-abc ",
		})

		if got.From != "no@example.com" || got.Host != "smtp.example.com" || got.Brevo.APIKey != "xkeysib-abc" {
			t.Errorf("trimmed values = %q, %q, %q", got.From, got.Host, got.Brevo.APIKey)
		}
	})

	t.Run("a set-but-empty MAIL_BREVO_BASE_URL keeps the production URL", func(t *testing.T) {
		got := propBind(t, map[string]string{"MAIL_BREVO_BASE_URL": "", "MAIL_RESEND_BASE_URL": " "})

		if got.Brevo.BaseURL != brevo.DefaultBaseURL || got.Resend.BaseURL != resend.DefaultBaseURL {
			t.Errorf("base URLs = %q, %q, want the production ones", got.Brevo.BaseURL, got.Resend.BaseURL)
		}
	})

	t.Run("the port", func(t *testing.T) {
		for value, want := range map[string]int{"25": 25, " 465 ": 465, "2525": 2525, "587": 587, "0": 0} {
			if got := propBind(t, map[string]string{"MAIL_PORT": value}).Port; got != want {
				t.Errorf("MAIL_PORT=%q bound %d, want %d", value, got, want)
			}
		}
	})

	t.Run("booleans", func(t *testing.T) {
		for value, want := range map[string]bool{
			"true": true, "TRUE": true, "True": true, "1": true, "t": true, " true ": true,
			"false": false, "FALSE": false, "0": false, "f": false,
		} {
			if got := propBind(t, map[string]string{"MAIL_START_TLS": value}).StartTLS; got != want {
				t.Errorf("MAIL_START_TLS=%q bound %v, want %v", value, got, want)
			}
			if got := propBind(t, map[string]string{"MAIL_START_TLS_REQUIRED": value}).StartTLSRequired; got != want {
				t.Errorf("MAIL_START_TLS_REQUIRED=%q bound %v, want %v", value, got, want)
			}
		}
	})

	t.Run("the timeout", func(t *testing.T) {
		for value, want := range map[string]time.Duration{
			"30s":    30 * time.Second,
			"500ms":  500 * time.Millisecond,
			"2m":     2 * time.Minute,
			"1m30s":  90 * time.Second,
			" 10s ":  10 * time.Second,
			"1500":   1500 * time.Millisecond, // a bare integer is milliseconds
			"250":    250 * time.Millisecond,
			" 2000 ": 2 * time.Second,
		} {
			if got := propBind(t, map[string]string{"MAIL_TIMEOUT": value}).Timeout; got != want {
				t.Errorf("MAIL_TIMEOUT=%q bound %v, want %v", value, got, want)
			}
		}
	})

	t.Run("a value that cannot be read is refused, matching ErrInvalid, and names the variable", func(t *testing.T) {
		for _, c := range []struct{ name, value string }{
			{"MAIL_PORT", "abc"},
			{"MAIL_PORT", "25.5"},
			{"MAIL_PORT", "99999999999999999999999"},
			{"MAIL_PORT", "smtp"},
			{"MAIL_START_TLS", "maybe"},
			{"MAIL_START_TLS", "yes"},
			{"MAIL_START_TLS_REQUIRED", "nope"},
			{"MAIL_START_TLS_REQUIRED", "2"},
			{"MAIL_TIMEOUT", "soon"},
			{"MAIL_TIMEOUT", "10 seconds"},
			{"MAIL_TIMEOUT", "10x"},
			{"MAIL_TIMEOUT", "1.5"},
		} {
			t.Run(c.name+"="+c.value, func(t *testing.T) {
				got, err := config.FromLookup(propLookup(map[string]string{c.name: c.value}))

				if !errors.Is(err, mail.ErrInvalid) {
					t.Fatalf("err = %v, want errors.Is(err, mail.ErrInvalid)", err)
				}
				if errors.Is(err, mail.ErrMail) {
					t.Errorf("err = %v must not match mail.ErrMail", err)
				}
				if !strings.Contains(err.Error(), c.name) || !strings.Contains(err.Error(), c.value) {
					t.Errorf("message %q should name %s and the offending value %q", err.Error(), c.name, c.value)
				}
				var invalid *mail.InvalidError
				if !errors.As(err, &invalid) || invalid.Field != c.name {
					t.Errorf("err = %#v, want an InvalidError for field %s", err, c.name)
				}
				if got != (config.Properties{}) {
					t.Errorf("Properties = %+v alongside the error, want the zero value", got)
				}
			})
		}
	})

	t.Run("a bad value in an unrelated variable does not matter, and a set-but-empty bad one is just unset", func(t *testing.T) {
		got := propBind(t, map[string]string{"MAIL_PORT": "", "MAIL_START_TLS": " ", "MAIL_TIMEOUT": ""})

		if got != config.DefaultProperties() {
			t.Errorf("FromLookup = %+v, want the defaults", got)
		}
	})

	t.Run("the lookup is asked for every variable it knows", func(t *testing.T) {
		asked := map[string]bool{}
		_, err := config.FromLookup(func(name string) (string, bool) {
			asked[name] = true
			return "", false
		})
		if err != nil {
			t.Fatalf("FromLookup: %v", err)
		}

		for _, name := range propAllVariables {
			if !asked[name] {
				t.Errorf("%s was never looked up", name)
			}
		}
	})
}

func TestFromEnvironment(t *testing.T) {
	// Every variable is set, to empty (which counts as unset), so the process's own environment
	// cannot leak into the test. These tests change the environment and so must not run in parallel.
	isolate := func(t *testing.T) {
		t.Helper()
		for _, name := range propAllVariables {
			t.Setenv(name, "")
		}
	}

	t.Run("nothing set binds the defaults", func(t *testing.T) {
		isolate(t)

		got, err := config.FromEnvironment()

		if err != nil {
			t.Fatalf("FromEnvironment: %v", err)
		}
		if got != config.DefaultProperties() {
			t.Errorf("FromEnvironment = %+v, want the defaults", got)
		}
	})

	t.Run("reads the MAIL_* variables of the process environment", func(t *testing.T) {
		isolate(t)
		t.Setenv("MAIL_FROM", "no@example.com")
		t.Setenv("MAIL_REPLY_TO", "hi@example.com")
		t.Setenv("MAIL_BREVO_API_KEY", "xkeysib-abc")
		t.Setenv("MAIL_BREVO_SENDER_NAME", "Example")
		t.Setenv("MAIL_HOST", "smtp.example.com")
		t.Setenv("MAIL_PORT", "2525")
		t.Setenv("MAIL_START_TLS", "false")
		t.Setenv("MAIL_START_TLS_REQUIRED", "true")
		t.Setenv("MAIL_TIMEOUT", "500ms")

		got, err := config.FromEnvironment()

		if err != nil {
			t.Fatalf("FromEnvironment: %v", err)
		}
		want := config.DefaultProperties()
		want.From, want.ReplyTo = "no@example.com", "hi@example.com"
		want.Host, want.Port = "smtp.example.com", 2525
		want.StartTLS, want.StartTLSRequired = false, true
		want.Timeout = 500 * time.Millisecond
		want.Brevo.APIKey, want.Brevo.SenderName = "xkeysib-abc", "Example"
		if got != want {
			t.Errorf("FromEnvironment = %+v, want %+v", got, want)
		}
	})

	t.Run("a bad value is refused", func(t *testing.T) {
		isolate(t)
		t.Setenv("MAIL_PORT", "not-a-port")

		_, err := config.FromEnvironment()

		if !errors.Is(err, mail.ErrInvalid) {
			t.Errorf("err = %v, want errors.Is(err, mail.ErrInvalid)", err)
		}
	})
}

func TestPropertiesPredicates(t *testing.T) {
	const from = "no@example.com"
	rows := []struct {
		name                             string
		p                                config.Properties
		smtp, brevo, resend, both, fMiss bool
	}{
		{"nothing", config.Properties{}, false, false, false, false, false},
		{"host and from", config.Properties{Host: "h", From: from}, true, false, false, false, false},
		{"host only", config.Properties{Host: "h"}, false, false, false, false, true},
		{"blank host and from", config.Properties{Host: "  ", From: from}, false, false, false, false, false},
		{"brevo key and from", config.Properties{Brevo: config.Provider{APIKey: "k"}, From: from}, false, true, false, false, false},
		{"brevo key only", config.Properties{Brevo: config.Provider{APIKey: "k"}}, false, false, false, false, true},
		{"blank brevo key and from", config.Properties{Brevo: config.Provider{APIKey: " "}, From: from}, false, false, false, false, false},
		{"resend key and from", config.Properties{Resend: config.Provider{APIKey: "k"}, From: from}, false, false, true, false, false},
		{"resend key only", config.Properties{Resend: config.Provider{APIKey: "k"}}, false, false, false, false, true},
		{"blank resend key and from", config.Properties{Resend: config.Provider{APIKey: ""}, From: from}, false, false, false, false, false},
		{"both keys and from", config.Properties{Brevo: config.Provider{APIKey: "a"}, Resend: config.Provider{APIKey: "b"}, From: from}, false, true, true, true, false},
		{"both keys, judged on the keys alone: no from", config.Properties{Brevo: config.Provider{APIKey: "a"}, Resend: config.Provider{APIKey: "b"}}, false, false, false, true, true},
		{"one blank key of two", config.Properties{Brevo: config.Provider{APIKey: "a"}, Resend: config.Provider{APIKey: "  "}}, false, false, false, false, true},
		{"from only", config.Properties{From: from}, false, false, false, false, false},
		{"blank from with a host", config.Properties{Host: "h", From: "  "}, false, false, false, false, true},
		{"everything", config.Properties{Host: "h", From: from, Brevo: config.Provider{APIKey: "a"}, Resend: config.Provider{APIKey: "b"}}, true, true, true, true, false},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			if got := row.p.SMTPConfigured(); got != row.smtp {
				t.Errorf("SMTPConfigured() = %v, want %v", got, row.smtp)
			}
			if got := row.p.BrevoConfigured(); got != row.brevo {
				t.Errorf("BrevoConfigured() = %v, want %v", got, row.brevo)
			}
			if got := row.p.ResendConfigured(); got != row.resend {
				t.Errorf("ResendConfigured() = %v, want %v", got, row.resend)
			}
			if got := row.p.BothHTTPAPIKeysConfigured(); got != row.both {
				t.Errorf("BothHTTPAPIKeysConfigured() = %v, want %v", got, row.both)
			}
			if got := row.p.FromMissing(); got != row.fMiss {
				t.Errorf("FromMissing() = %v, want %v", got, row.fMiss)
			}
		})
	}

	t.Run("fromMissingIsOnlyTrueWhenATransportWasNamed", func(t *testing.T) {
		p := config.Properties{}
		if p.FromMissing() {
			t.Error("FromMissing() = true for empty properties")
		}
		p.Host = "smtp.example.com"
		if !p.FromMissing() {
			t.Error("FromMissing() = false with a host and no from")
		}
		p.From = "no@example.com"
		if p.FromMissing() {
			t.Error("FromMissing() = true once from is set")
		}
	})
}

func TestBrevoConfig(t *testing.T) {
	full := func() config.Properties {
		return config.Properties{
			From:    "no@example.com",
			ReplyTo: "hi@example.com",
			Timeout: 30 * time.Second,
			Brevo: config.Provider{
				APIKey:     "xkeysib-abc",
				SenderName: "Example",
				BaseURL:    "https://example.test/v3",
			},
		}
	}

	t.Run("the provider's values and the shared ReplyTo and Timeout apply", func(t *testing.T) {
		cfg, err := full().BrevoConfig()
		if err != nil {
			t.Fatalf("BrevoConfig: %v", err)
		}

		if cfg.APIKey() != "xkeysib-abc" || cfg.SenderEmail() != "no@example.com" || cfg.SenderName() != "Example" {
			t.Errorf("config = %v", cfg)
		}
		if cfg.ReplyTo() != "hi@example.com" {
			t.Errorf("ReplyTo() = %q, want the shared mail.reply-to", cfg.ReplyTo())
		}
		if cfg.Timeout() != 30*time.Second {
			t.Errorf("Timeout() = %v, want the shared mail.timeout", cfg.Timeout())
		}
		if cfg.BaseURL() != "https://example.test/v3" {
			t.Errorf("BaseURL() = %q", cfg.BaseURL())
		}
	})

	t.Run("a blank base URL becomes the default", func(t *testing.T) {
		for _, blank := range []string{"", "   "} {
			p := full()
			p.Brevo.BaseURL = blank

			cfg, err := p.BrevoConfig()
			if err != nil {
				t.Fatalf("BrevoConfig with base URL %q: %v", blank, err)
			}

			if cfg.BaseURL() != brevo.DefaultBaseURL {
				t.Errorf("BaseURL() = %q for %q, want %q", cfg.BaseURL(), blank, brevo.DefaultBaseURL)
			}
		}
	})

	t.Run("blank optional values mean none", func(t *testing.T) {
		p := full()
		p.ReplyTo, p.Brevo.SenderName = "  ", ""

		cfg, err := p.BrevoConfig()
		if err != nil {
			t.Fatalf("BrevoConfig: %v", err)
		}

		if cfg.ReplyTo() != "" || cfg.SenderName() != "" {
			t.Errorf("ReplyTo() = %q, SenderName() = %q, want none", cfg.ReplyTo(), cfg.SenderName())
		}
	})

	t.Run("the defaults give a usable config", func(t *testing.T) {
		p := config.DefaultProperties()
		p.Brevo.APIKey, p.From = "xkeysib-abc", "no@example.com"

		cfg, err := p.BrevoConfig()
		if err != nil {
			t.Fatalf("BrevoConfig: %v", err)
		}

		if cfg.BaseURL() != brevo.DefaultBaseURL || cfg.Timeout() != 10*time.Second {
			t.Errorf("config = %v", cfg)
		}
	})

	t.Run("an unusable configuration is refused, matching ErrInvalid", func(t *testing.T) {
		for name, edit := range map[string]func(*config.Properties){
			"no key":           func(p *config.Properties) { p.Brevo.APIKey = "" },
			"no from":          func(p *config.Properties) { p.From = " " },
			"relative URL":     func(p *config.Properties) { p.Brevo.BaseURL = "/v3" },
			"zero timeout":     func(p *config.Properties) { p.Timeout = 0 },
			"negative timeout": func(p *config.Properties) { p.Timeout = -time.Second },
		} {
			t.Run(name, func(t *testing.T) {
				p := full()
				edit(&p)

				_, err := p.BrevoConfig()

				if !errors.Is(err, mail.ErrInvalid) {
					t.Errorf("err = %v, want errors.Is(err, mail.ErrInvalid)", err)
				}
			})
		}
	})
}

func TestResendConfig(t *testing.T) {
	full := func() config.Properties {
		return config.Properties{
			From:    "no@example.com",
			ReplyTo: "hi@example.com",
			Timeout: 30 * time.Second,
			Resend: config.Provider{
				APIKey:     "re_abc",
				SenderName: "Example",
				BaseURL:    "https://example.test",
			},
		}
	}

	t.Run("the provider's values and the shared ReplyTo and Timeout apply", func(t *testing.T) {
		cfg, err := full().ResendConfig()
		if err != nil {
			t.Fatalf("ResendConfig: %v", err)
		}

		if cfg.APIKey() != "re_abc" || cfg.SenderEmail() != "no@example.com" || cfg.SenderName() != "Example" {
			t.Errorf("config = %v", cfg)
		}
		if cfg.ReplyTo() != "hi@example.com" {
			t.Errorf("ReplyTo() = %q, want the shared mail.reply-to", cfg.ReplyTo())
		}
		if cfg.Timeout() != 30*time.Second {
			t.Errorf("Timeout() = %v, want the shared mail.timeout", cfg.Timeout())
		}
		if cfg.BaseURL() != "https://example.test" {
			t.Errorf("BaseURL() = %q", cfg.BaseURL())
		}
	})

	t.Run("a blank base URL becomes the default", func(t *testing.T) {
		for _, blank := range []string{"", "   "} {
			p := full()
			p.Resend.BaseURL = blank

			cfg, err := p.ResendConfig()
			if err != nil {
				t.Fatalf("ResendConfig with base URL %q: %v", blank, err)
			}

			if cfg.BaseURL() != resend.DefaultBaseURL {
				t.Errorf("BaseURL() = %q for %q, want %q", cfg.BaseURL(), blank, resend.DefaultBaseURL)
			}
		}
	})

	t.Run("blank optional values mean none", func(t *testing.T) {
		p := full()
		p.ReplyTo, p.Resend.SenderName = "  ", ""

		cfg, err := p.ResendConfig()
		if err != nil {
			t.Fatalf("ResendConfig: %v", err)
		}

		if cfg.ReplyTo() != "" || cfg.SenderName() != "" {
			t.Errorf("ReplyTo() = %q, SenderName() = %q, want none", cfg.ReplyTo(), cfg.SenderName())
		}
	})

	t.Run("the defaults give a usable config", func(t *testing.T) {
		p := config.DefaultProperties()
		p.Resend.APIKey, p.From = "re_abc", "no@example.com"

		cfg, err := p.ResendConfig()
		if err != nil {
			t.Fatalf("ResendConfig: %v", err)
		}

		if cfg.BaseURL() != resend.DefaultBaseURL || cfg.Timeout() != 10*time.Second {
			t.Errorf("config = %v", cfg)
		}
	})

	t.Run("an unusable configuration is refused, matching ErrInvalid", func(t *testing.T) {
		for name, edit := range map[string]func(*config.Properties){
			"no key":           func(p *config.Properties) { p.Resend.APIKey = "" },
			"no from":          func(p *config.Properties) { p.From = " " },
			"relative URL":     func(p *config.Properties) { p.Resend.BaseURL = "/v1" },
			"zero timeout":     func(p *config.Properties) { p.Timeout = 0 },
			"negative timeout": func(p *config.Properties) { p.Timeout = -time.Second },
		} {
			t.Run(name, func(t *testing.T) {
				p := full()
				edit(&p)

				_, err := p.ResendConfig()

				if !errors.Is(err, mail.ErrInvalid) {
					t.Errorf("err = %v, want errors.Is(err, mail.ErrInvalid)", err)
				}
			})
		}
	})

	t.Run("the other provider's keys play no part", func(t *testing.T) {
		p := full()
		p.Brevo = config.Provider{APIKey: "xkeysib-abc", SenderName: "Brevo Name", BaseURL: "https://brevo.test/v3"}

		cfg, err := p.ResendConfig()
		if err != nil {
			t.Fatalf("ResendConfig: %v", err)
		}

		if cfg.APIKey() != "re_abc" || cfg.SenderName() != "Example" || cfg.BaseURL() != "https://example.test" {
			t.Errorf("config = %v", cfg)
		}
	})
}

func TestMAILTIMEOUTAnswersTheSharedVectors(t *testing.T) {
	cases := mailtest.LoadConformance(t).Timeout
	if len(cases) == 0 {
		t.Fatal("the conformance fixture has no timeout vectors")
	}
	for _, c := range cases {
		t.Run(c.Input, func(t *testing.T) {
			p, err := config.FromLookup(propLookup(map[string]string{config.EnvTimeout: c.Input}))
			if c.Refused {
				if !errors.Is(err, mail.ErrInvalid) {
					t.Fatalf("FromLookup(%q) = %v, %v; want mail.ErrInvalid", c.Input, p.Timeout, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("FromLookup(%q): %v", c.Input, err)
			}
			if got := p.Timeout.Nanoseconds(); got != c.ExpectedNanos {
				t.Errorf("Timeout(%q) = %dns, want %dns", c.Input, got, c.ExpectedNanos)
			}
		})
	}
}
