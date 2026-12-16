package resend_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/resend"
)

func mustConfig(t *testing.T, apiKey, senderEmail string, options ...resend.Option) resend.Config {
	t.Helper()
	config, err := resend.NewConfig(apiKey, senderEmail, options...)
	if err != nil {
		t.Fatalf("NewConfig(%q, %q): %v", apiKey, senderEmail, err)
	}
	return config
}

// requireInvalid asserts a construction refusal: it matches mail.ErrInvalid, and names the field in
// its message and in InvalidError.Field.
func requireInvalid(t *testing.T, err error, field string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want a refusal naming %q, got none", field)
	}
	if !errors.Is(err, mail.ErrInvalid) {
		t.Errorf("errors.Is(err, mail.ErrInvalid) = false for %v", err)
	}
	if errors.Is(err, mail.ErrMail) {
		t.Errorf("a construction refusal must not match mail.ErrMail: %v", err)
	}
	if !strings.Contains(err.Error(), field) {
		t.Errorf("message %q does not contain %q", err.Error(), field)
	}
	var invalid *mail.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("errors.As(err, *mail.InvalidError) = false for %T", err)
	}
	if invalid.Field != field {
		t.Errorf("InvalidError.Field = %q, want %q", invalid.Field, field)
	}
}

func TestConfig(t *testing.T) {
	t.Run("ofTakesOnlyTheRequiredFields", func(t *testing.T) {
		config := mustConfig(t, "key", "sender@example.com")

		if got := config.APIKey(); got != "key" {
			t.Errorf("APIKey() = %q, want %q", got, "key")
		}
		if got := config.SenderEmail(); got != "sender@example.com" {
			t.Errorf("SenderEmail() = %q, want %q", got, "sender@example.com")
		}
		if got := config.SenderName(); got != "" {
			t.Errorf("SenderName() = %q, want none", got)
		}
		if got := config.ReplyTo(); got != "" {
			t.Errorf("ReplyTo() = %q, want none", got)
		}
		if got := config.BaseURL(); got != resend.DefaultBaseURL {
			t.Errorf("BaseURL() = %q, want %q", got, resend.DefaultBaseURL)
		}
		if got := config.Timeout(); got != 10*time.Second {
			t.Errorf("Timeout() = %v, want 10s", got)
		}
		if resend.DefaultTimeout != 10*time.Second {
			t.Errorf("DefaultTimeout = %v, want 10s", resend.DefaultTimeout)
		}
		if resend.DefaultBaseURL != "https://api.resend.com" {
			t.Errorf("DefaultBaseURL = %q", resend.DefaultBaseURL)
		}
	})

	// Java: apiKeyMustNotBeNull (NullPointerException) and apiKeyMustNotBeBlank. A Go string has no
	// null; the empty string is its closest counterpart and is refused the same way.
	t.Run("apiKeyMustNotBeBlank", func(t *testing.T) {
		for name, key := range map[string]string{
			"empty (Go's counterpart of null)": "",
			"spaces":                           "  ",
			"tab and newline":                  "\t\n",
		} {
			t.Run(name, func(t *testing.T) {
				config, err := resend.NewConfig(key, "sender@example.com")

				requireInvalid(t, err, "apiKey")
				if config != (resend.Config{}) {
					t.Errorf("a refusal returned a non-zero config: %v", config)
				}
			})
		}
	})

	// Java: senderEmailMustNotBeNull and senderEmailMustNotBeBlank.
	t.Run("senderEmailMustNotBeBlank", func(t *testing.T) {
		for name, email := range map[string]string{
			"empty (Go's counterpart of null)": "",
			"space":                            " ",
		} {
			t.Run(name, func(t *testing.T) {
				config, err := resend.NewConfig("key", email)

				requireInvalid(t, err, "senderEmail")
				if config != (resend.Config{}) {
					t.Errorf("a refusal returned a non-zero config: %v", config)
				}
			})
		}
	})

	t.Run("aBlankSenderNameNormalisesToNone", func(t *testing.T) {
		for _, name := range []string{"   ", "", "\t"} {
			config := mustConfig(t, "key", "sender@example.com", resend.WithSenderName(name))

			if got := config.SenderName(); got != "" {
				t.Errorf("SenderName() after WithSenderName(%q) = %q, want none", name, got)
			}
		}
	})

	t.Run("aBlankReplyToNormalisesToNone", func(t *testing.T) {
		for _, replyTo := range []string{"", "   ", "\n"} {
			config := mustConfig(t, "key", "sender@example.com", resend.WithReplyTo(replyTo))

			if got := config.ReplyTo(); got != "" {
				t.Errorf("ReplyTo() after WithReplyTo(%q) = %q, want none", replyTo, got)
			}
		}
	})

	// Java: aNullBaseUriFallsBackToTheDefault.
	t.Run("aBlankBaseURLFallsBackToTheDefault", func(t *testing.T) {
		for _, baseURL := range []string{"", "   "} {
			config := mustConfig(t, "key", "sender@example.com", resend.WithBaseURL(baseURL))

			if got := config.BaseURL(); got != resend.DefaultBaseURL {
				t.Errorf("BaseURL() after WithBaseURL(%q) = %q, want %q", baseURL, got, resend.DefaultBaseURL)
			}
		}
	})

	t.Run("aRelativeOrUnparseableBaseURLIsRefused", func(t *testing.T) {
		for _, baseURL := range []string{
			"/v3",
			"v3",
			"api.resend.com",
			"//api.resend.com",
			"https://",
			"not a url",
			"://missing-scheme",
			"http://bad host/v3",
			"%zz",
		} {
			t.Run(baseURL, func(t *testing.T) {
				config, err := resend.NewConfig("key", "sender@example.com", resend.WithBaseURL(baseURL))

				requireInvalid(t, err, "baseUrl")
				if !strings.Contains(err.Error(), baseURL) {
					t.Errorf("message %q does not quote the offending value %q", err.Error(), baseURL)
				}
				if config != (resend.Config{}) {
					t.Errorf("a refusal returned a non-zero config: %v", config)
				}
			})
		}
	})

	t.Run("anAbsoluteBaseURLIsKeptVerbatim", func(t *testing.T) {
		for _, baseURL := range []string{
			"https://proxy.example.com",
			"http://localhost:8080/v3",
			"http://127.0.0.1:9/v3/",
		} {
			config := mustConfig(t, "key", "sender@example.com", resend.WithBaseURL(baseURL))

			if got := config.BaseURL(); got != baseURL {
				t.Errorf("BaseURL() = %q, want %q", got, baseURL)
			}
		}
	})

	// Java: aNullTimeoutFallsBackToTenSeconds has no Go counterpart (a time.Duration has no null);
	// the unset case is "ofTakesOnlyTheRequiredFields".
	t.Run("aZeroTimeoutIsRejected", func(t *testing.T) {
		_, err := resend.NewConfig("key", "sender@example.com", resend.WithTimeout(0))

		requireInvalid(t, err, "timeout")
	})

	t.Run("aNegativeTimeoutIsRejected", func(t *testing.T) {
		_, err := resend.NewConfig("key", "sender@example.com", resend.WithTimeout(-time.Second))

		requireInvalid(t, err, "timeout")
	})

	t.Run("aPositiveTimeoutIsKept", func(t *testing.T) {
		for _, timeout := range []time.Duration{time.Nanosecond, 500 * time.Millisecond, time.Minute} {
			config := mustConfig(t, "key", "sender@example.com", resend.WithTimeout(timeout))

			if got := config.Timeout(); got != timeout {
				t.Errorf("Timeout() = %v, want %v", got, timeout)
			}
		}
	})

	// Java: withersLeaveTheRestUnchanged.
	t.Run("optionsLeaveTheRestUnchanged", func(t *testing.T) {
		base := mustConfig(t, "key", "sender@example.com")

		withSenderName := mustConfig(t, "key", "sender@example.com", resend.WithSenderName("Sender"))
		if got := withSenderName.SenderName(); got != "Sender" {
			t.Errorf("SenderName() = %q, want Sender", got)
		}
		if withSenderName.APIKey() != base.APIKey() {
			t.Errorf("APIKey() changed: %q", withSenderName.APIKey())
		}
		if withSenderName.SenderEmail() != base.SenderEmail() {
			t.Errorf("SenderEmail() changed: %q", withSenderName.SenderEmail())
		}

		withReplyTo := mustConfig(t, "key", "sender@example.com", resend.WithReplyTo("reply@example.com"))
		if got := withReplyTo.ReplyTo(); got != "reply@example.com" {
			t.Errorf("ReplyTo() = %q, want reply@example.com", got)
		}
		if withReplyTo.SenderName() != base.SenderName() {
			t.Errorf("SenderName() changed: %q", withReplyTo.SenderName())
		}

		withBaseURL := mustConfig(t, "key", "sender@example.com", resend.WithBaseURL("https://proxy.example.com"))
		if got := withBaseURL.BaseURL(); got != "https://proxy.example.com" {
			t.Errorf("BaseURL() = %q", got)
		}
		if withBaseURL.Timeout() != base.Timeout() {
			t.Errorf("Timeout() changed: %v", withBaseURL.Timeout())
		}

		withTimeout := mustConfig(t, "key", "sender@example.com", resend.WithTimeout(30*time.Second))
		if got := withTimeout.Timeout(); got != 30*time.Second {
			t.Errorf("Timeout() = %v, want 30s", got)
		}
		if withTimeout.BaseURL() != base.BaseURL() {
			t.Errorf("BaseURL() changed: %q", withTimeout.BaseURL())
		}
	})

	t.Run("optionsAreAppliedInAnyOrder", func(t *testing.T) {
		options := []resend.Option{
			resend.WithSenderName("Acme Team"),
			resend.WithReplyTo("support@example.com"),
			resend.WithBaseURL("https://proxy.example.com"),
			resend.WithTimeout(30 * time.Second),
		}
		want := mustConfig(t, "key", "sender@example.com", options...)
		if want.SenderName() != "Acme Team" || want.ReplyTo() != "support@example.com" ||
			want.BaseURL() != "https://proxy.example.com" || want.Timeout() != 30*time.Second {
			t.Fatalf("not every option was applied: %v", want)
		}

		permutations := 0
		var permute func(prefix, rest []resend.Option)
		permute = func(prefix, rest []resend.Option) {
			if len(rest) == 0 {
				permutations++
				if got := mustConfig(t, "key", "sender@example.com", prefix...); got != want {
					t.Errorf("permutation %d gave %v, want %v", permutations, got, want)
				}
				return
			}
			for i := range rest {
				next := append(append([]resend.Option{}, prefix...), rest[i])
				others := append(append([]resend.Option{}, rest[:i]...), rest[i+1:]...)
				permute(next, others)
			}
		}
		permute(nil, options)
		if permutations != 24 {
			t.Errorf("tried %d permutations, want 24", permutations)
		}
	})

	t.Run("theLastOfTwoOptionsForOneFieldWins", func(t *testing.T) {
		config := mustConfig(t, "key", "sender@example.com",
			resend.WithSenderName("First"), resend.WithSenderName("Second"),
			resend.WithTimeout(time.Second), resend.WithTimeout(2*time.Second))

		if got := config.SenderName(); got != "Second" {
			t.Errorf("SenderName() = %q, want Second", got)
		}
		if got := config.Timeout(); got != 2*time.Second {
			t.Errorf("Timeout() = %v, want 2s", got)
		}
	})

	t.Run("stringMasksTheAPIKey", func(t *testing.T) {
		config := mustConfig(t, "super-secret-key", "sender@example.com",
			resend.WithSenderName("Acme Team"), resend.WithReplyTo("support@example.com"),
			resend.WithBaseURL("https://proxy.example.com"), resend.WithTimeout(30*time.Second))

		got := config.String()

		if strings.Contains(got, "super-secret-key") {
			t.Errorf("String() leaks the API key: %s", got)
		}
		want := "resend.Config[apiKey=****, senderEmail=sender@example.com, senderName=Acme Team," +
			" replyTo=support@example.com, baseUrl=https://proxy.example.com, timeout=30s]"
		if got != want {
			t.Errorf("String() = %q, want %q", got, want)
		}
	})

	t.Run("noFormattingVerbLeaksTheAPIKey", func(t *testing.T) {
		config := mustConfig(t, "super-secret-key", "sender@example.com")

		for _, formatted := range []string{
			config.String(),
			fmt.Sprint(config),
			fmt.Sprintf("%v", config),
		} {
			if strings.Contains(formatted, "super-secret-key") {
				t.Errorf("formatting leaks the API key: %s", formatted)
			}
		}
	})
}
