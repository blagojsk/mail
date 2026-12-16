package mail_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
)

func TestSender(t *testing.T) {
	t.Run("anAddressAloneHasNoName", func(t *testing.T) {
		sender, err := mail.NewSender("noreply@example.com", "")
		if err != nil {
			t.Fatal(err)
		}

		if sender.Email() != "noreply@example.com" {
			t.Errorf("Email() = %q", sender.Email())
		}
		if sender.Name() != "" || sender.HasName() {
			t.Errorf("Name() = %q, HasName() = %v", sender.Name(), sender.HasName())
		}
	})

	t.Run("anAddressAndANameKeepBoth", func(t *testing.T) {
		sender, err := mail.NewSender("noreply@example.com", "Example Ltd")
		if err != nil {
			t.Fatal(err)
		}

		if sender.Email() != "noreply@example.com" {
			t.Errorf("Email() = %q", sender.Email())
		}
		if sender.Name() != "Example Ltd" || !sender.HasName() {
			t.Errorf("Name() = %q, HasName() = %v", sender.Name(), sender.HasName())
		}
	})

	t.Run("aBlankNameNormalisesToNone", func(t *testing.T) {
		sender, err := mail.NewSender("noreply@example.com", "   ")
		if err != nil {
			t.Fatal(err)
		}
		if sender.Name() != "" || sender.HasName() {
			t.Errorf("Name() = %q, HasName() = %v", sender.Name(), sender.HasName())
		}
	})

	t.Run("theAddressIsTrimmed", func(t *testing.T) {
		sender, err := mail.NewSender("  noreply@example.com  ", "")
		if err != nil {
			t.Fatal(err)
		}
		if sender.Email() != "noreply@example.com" {
			t.Errorf("Email() = %q", sender.Email())
		}
	})

	t.Run("theNameIsTrimmed", func(t *testing.T) {
		sender, err := mail.NewSender("noreply@example.com", "  Example Ltd ")
		if err != nil {
			t.Fatal(err)
		}
		if sender.Name() != "Example Ltd" {
			t.Errorf("Name() = %q", sender.Name())
		}
	})

	// nullEmailIsRejected: not ported, Go strings have no null. The empty string, which is the
	// nearest thing, is covered by anAddressThatCannotBeOneIsRejected.

	t.Run("anAddressThatCannotBeOneIsRejected", func(t *testing.T) {
		for _, email := range []string{"", "   ", "no-at-sign", "@leading", "trailing@", "two@at@signs"} {
			t.Run(fmt.Sprintf("%q", email), func(t *testing.T) {
				_, err := mail.NewSender(email, "")
				if !errors.Is(err, mail.ErrInvalid) {
					t.Fatalf("expected ErrInvalid, got %v", err)
				}
				var invalid *mail.InvalidError
				if !errors.As(err, &invalid) || invalid.Field != "sender email" {
					t.Errorf("expected a refusal of the sender email, got %v", err)
				}
			})
		}
	})

	t.Run("the same CR/LF refusal a recipient gets — a From header is a header too", func(t *testing.T) {
		for _, email := range []string{
			"noreply@example.com\r\nBcc: attacker@evil.com",
			"nore\nply@example.com",
			// Embedded, not at an edge, so trimming cannot strip it before the check runs.
			"nore\u0007ply@example.com",
		} {
			t.Run(fmt.Sprintf("%q", email), func(t *testing.T) {
				_, err := mail.NewSender(email, "")
				if !errors.Is(err, mail.ErrInvalid) {
					t.Fatalf("expected ErrInvalid, got %v", err)
				}
				if !strings.Contains(err.Error(), "sender email") {
					t.Errorf("message %q does not contain %q", err.Error(), "sender email")
				}
			})
		}
	})

	t.Run("and in the display name, which travels in the same header", func(t *testing.T) {
		for _, name := range []string{"Example\r\nBcc: attacker@evil.com", "Exa\nmple", "Exa\u0007mple"} {
			t.Run(fmt.Sprintf("%q", name), func(t *testing.T) {
				_, err := mail.NewSender("noreply@example.com", name)
				if !errors.Is(err, mail.ErrInvalid) {
					t.Fatalf("expected ErrInvalid, got %v", err)
				}
				if !strings.Contains(err.Error(), "sender name") {
					t.Errorf("message %q does not contain %q", err.Error(), "sender name")
				}
				var invalid *mail.InvalidError
				if !errors.As(err, &invalid) || invalid.Field != "sender name" {
					t.Errorf("expected a refusal of the sender name, got %v", err)
				}
			})
		}
	})

	t.Run("aNonAsciiDisplayNameIsAccepted", func(t *testing.T) {
		sender, err := mail.NewSender("noreply@example.com", "Акме")
		if err != nil {
			t.Fatal(err)
		}
		if sender.Name() != "Акме" {
			t.Errorf("Name() = %q", sender.Name())
		}
	})

	t.Run("two senders with the same address and name are equal", func(t *testing.T) {
		one, _ := mail.NewSender("noreply@example.com", "Example Ltd")
		same, _ := mail.NewSender(" noreply@example.com ", "Example Ltd ")
		other, _ := mail.NewSender("noreply@example.com", "")
		if one != same {
			t.Error("equal senders must compare ==")
		}
		if one == other {
			t.Error("a sender with a different name must not compare ==")
		}
	})
}
