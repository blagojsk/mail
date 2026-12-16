package mail_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
)

func TestMailTemplate(t *testing.T) {
	refused := func(t *testing.T, err error, field, want string) {
		t.Helper()
		if !errors.Is(err, mail.ErrInvalid) {
			t.Fatalf("expected ErrInvalid, got %v", err)
		}
		var invalid *mail.InvalidError
		if !errors.As(err, &invalid) || invalid.Field != field {
			t.Errorf("expected a refusal of field %q, got %v", field, err)
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message %q does not contain %q", err.Error(), want)
		}
	}

	// nullSubjectThrows and nullBodyThrows: not ported, Go strings have no null.

	t.Run("blankSubjectThrows", func(t *testing.T) {
		_, err := mail.NewMailTemplate("   ", "body")
		refused(t, err, "subject", "subject")
	})

	t.Run("blankBodyThrows", func(t *testing.T) {
		_, err := mail.NewMailTemplate("subject", "   ")
		refused(t, err, "body", "body")
	})

	t.Run("a subject is one header line, so a line break in it is refused even before rendering", func(t *testing.T) {
		_, err := mail.NewMailTemplate("Hello\nthere", "body")
		refused(t, err, "subject", "line break")
	})

	t.Run("a subject is one header line, so a carriage return in it is refused even before rendering", func(t *testing.T) {
		_, err := mail.NewMailTemplate("Hello\rthere", "body")
		refused(t, err, "subject", "line break")
	})

	t.Run("the two-argument constructor is a text-only template, exactly as before", func(t *testing.T) {
		template, err := mail.NewMailTemplate("Subject", "Body")
		if err != nil {
			t.Fatal(err)
		}

		if html, ok := template.HTMLBody(); ok || html != "" {
			t.Errorf("HTMLBody() = %q, %v; want empty, false", html, ok)
		}
		if template.HasHTMLBody() {
			t.Error("HasHTMLBody() must be false")
		}
		if template.Subject() != "Subject" || template.Body() != "Body" {
			t.Errorf("Subject/Body = %q / %q", template.Subject(), template.Body())
		}
	})

	t.Run("anHtmlBodyIsKeptAsGiven", func(t *testing.T) {
		text, err := mail.NewMailTemplate("Subject", "Body")
		if err != nil {
			t.Fatal(err)
		}
		template, err := text.WithHTMLBody("<p>Body</p>")
		if err != nil {
			t.Fatal(err)
		}

		if html, ok := template.HTMLBody(); !ok || html != "<p>Body</p>" {
			t.Errorf("HTMLBody() = %q, %v", html, ok)
		}
		if !template.HasHTMLBody() {
			t.Error("HasHTMLBody() must be true")
		}
		if text.HasHTMLBody() {
			t.Error("WithHTMLBody must leave the original untouched")
		}
	})

	t.Run("a blank HTML body is refused rather than treated as no HTML body", func(t *testing.T) {
		text, err := mail.NewMailTemplate("Subject", "Body")
		if err != nil {
			t.Fatal(err)
		}
		for _, blank := range []string{"   ", ""} {
			_, err = text.WithHTMLBody(blank)
			refused(t, err, "htmlBody", "htmlBody")
		}
	})

	t.Run("an HTML body cannot stand in for the text body — text stays mandatory", func(t *testing.T) {
		// The text body is a constructor argument, so there is no way to reach an HTML body first.
		_, err := mail.NewMailTemplate("Subject", "   ")
		refused(t, err, "body", "body")
	})

	t.Run("bodyWithNewlinesIsFine", func(t *testing.T) {
		template, err := mail.NewMailTemplate("Subject", "line one\nline two\r\nline three")
		if err != nil {
			t.Fatal(err)
		}
		if template.Body() != "line one\nline two\r\nline three" {
			t.Errorf("Body() = %q", template.Body())
		}
	})
}

func TestCatalogFunc(t *testing.T) {
	template, err := mail.NewMailTemplate("Subject", "Body")
	if err != nil {
		t.Fatal(err)
	}
	var catalog mail.TemplateCatalog = mail.CatalogFunc(func(id, locale string) (mail.MailTemplate, bool) {
		return template, id == "welcome" && locale == "mk"
	})

	t.Run("a catalogue function resolves what it holds", func(t *testing.T) {
		got, ok := catalog.Resolve("welcome", "mk")
		if !ok || got.Subject() != "Subject" {
			t.Errorf("Resolve = %v, %v", got, ok)
		}
	})

	t.Run("a catalogue function resolves nothing else", func(t *testing.T) {
		if _, ok := catalog.Resolve("welcome", "en"); ok {
			t.Error("must not resolve an unknown locale")
		}
	})
}
