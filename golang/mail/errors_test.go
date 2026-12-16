package mail_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
)

func TestErrorsTemplateNotFound(t *testing.T) {
	t.Run("exposesTemplateIdLocaleAndAMessageNamingBoth", func(t *testing.T) {
		err := &mail.TemplateNotFoundError{TemplateID: "welcome", Locale: "mk"}

		if err.TemplateID != "welcome" || err.Locale != "mk" {
			t.Errorf("got %q / %q", err.TemplateID, err.Locale)
		}
		if !strings.Contains(err.Error(), "welcome") || !strings.Contains(err.Error(), "mk") {
			t.Errorf("message %q must name the template and the locale", err.Error())
		}
	})

	t.Run("isAMailExceptionAndAnError", func(t *testing.T) {
		var err error = &mail.TemplateNotFoundError{TemplateID: "welcome", Locale: "mk"}

		if !errors.Is(err, mail.ErrMail) {
			t.Error("must match ErrMail")
		}
		if !errors.Is(err, mail.ErrTemplateNotFound) {
			t.Error("must match ErrTemplateNotFound")
		}
		var as *mail.TemplateNotFoundError
		if !errors.As(fmt.Errorf("sending: %w", err), &as) || as.TemplateID != "welcome" {
			t.Error("errors.As must find it through a wrap")
		}
	})
}

func TestErrorsTemplateRendering(t *testing.T) {
	t.Run("exposesTemplateIdAndThePresentVariableName", func(t *testing.T) {
		err := mail.NewTemplateRenderingError("welcome", "name", "template 'welcome' references {{name}}")

		if err.TemplateID != "welcome" {
			t.Errorf("TemplateID = %q", err.TemplateID)
		}
		if name, ok := err.Variable(); !ok || name != "name" {
			t.Errorf("Variable() = %q, %v; want name, true", name, ok)
		}
		if err.Error() != "template 'welcome' references {{name}}" {
			t.Errorf("Error() = %q", err.Error())
		}
	})

	t.Run("variableNameIsEmptyWhenTheFailureIsNotAboutOneVariable", func(t *testing.T) {
		err := mail.NewTemplateRenderingError("welcome", "", "a substituted value put a line break in the subject")

		if err.TemplateID != "welcome" {
			t.Errorf("TemplateID = %q", err.TemplateID)
		}
		if name, ok := err.Variable(); ok || name != "" {
			t.Errorf("Variable() = %q, %v; want empty, false", name, ok)
		}
	})

	t.Run("isAMailExceptionAndAnError", func(t *testing.T) {
		var err error = mail.NewTemplateRenderingError("welcome", "name", "message")

		if !errors.Is(err, mail.ErrMail) {
			t.Error("must match ErrMail")
		}
		if !errors.Is(err, mail.ErrTemplateRendering) {
			t.Error("must match ErrTemplateRendering")
		}
		var as *mail.TemplateRenderingError
		if !errors.As(fmt.Errorf("sending: %w", err), &as) || as.TemplateID != "welcome" {
			t.Error("errors.As must find it through a wrap")
		}
	})
}

func TestErrorsTransport(t *testing.T) {
	t.Run("theCauseFormHasAnEmptyStatusCodeAndKeepsTheCause", func(t *testing.T) {
		cause := errors.New("connection reset")
		err := mail.NewTransportError("could not reach the SMTP host", cause)

		if code, ok := err.StatusCode(); ok || code != 0 {
			t.Errorf("StatusCode() = %d, %v; want 0, false", code, ok)
		}
		if err.Unwrap() != cause {
			t.Errorf("Unwrap() = %v, want the cause itself", err.Unwrap())
		}
		if !errors.Is(err, cause) {
			t.Error("errors.Is must reach the cause")
		}
		if err.Error() != "could not reach the SMTP host" {
			t.Errorf("Error() = %q", err.Error())
		}
	})

	t.Run("theStatusCodeFormHasAPresentStatusCode", func(t *testing.T) {
		err := mail.NewTransportStatusError("the API refused the request", 401)

		if code, ok := err.StatusCode(); !ok || code != 401 {
			t.Errorf("StatusCode() = %d, %v; want 401, true", code, ok)
		}
		if err.Unwrap() != nil {
			t.Errorf("Unwrap() = %v, want nil", err.Unwrap())
		}
	})

	t.Run("isAMailExceptionAndAnError", func(t *testing.T) {
		var err error = mail.NewTransportStatusError("message", 500)

		if !errors.Is(err, mail.ErrMail) {
			t.Error("must match ErrMail")
		}
		if !errors.Is(err, mail.ErrTransport) {
			t.Error("must match ErrTransport")
		}
		var as *mail.TransportError
		if !errors.As(fmt.Errorf("sending: %w", err), &as) {
			t.Error("errors.As must find it through a wrap")
		}
	})
}

func TestErrorsGeneric(t *testing.T) {
	t.Run("a generic Error matches ErrMail and keeps its cause", func(t *testing.T) {
		cause := errors.New("boom")
		err := mail.NewError("could not send", cause)

		if !errors.Is(err, mail.ErrMail) {
			t.Error("must match ErrMail")
		}
		if !errors.Is(err, cause) || err.Unwrap() != cause {
			t.Error("must keep the cause")
		}
		if err.Error() != "could not send" {
			t.Errorf("Error() = %q", err.Error())
		}
	})

	t.Run("a generic Error without a cause", func(t *testing.T) {
		err := mail.NewError("could not send", nil)
		if err.Unwrap() != nil || !errors.Is(err, mail.ErrMail) {
			t.Error("must match ErrMail with no cause")
		}
	})

	t.Run("a generic Error matches none of the three specific kinds", func(t *testing.T) {
		err := mail.NewError("could not send", nil)
		for name, target := range map[string]error{
			"ErrTemplateNotFound": mail.ErrTemplateNotFound, "ErrTemplateRendering": mail.ErrTemplateRendering,
			"ErrTransport": mail.ErrTransport, "ErrInvalid": mail.ErrInvalid,
		} {
			if errors.Is(err, target) {
				t.Errorf("must not match %s", name)
			}
		}
	})
}

func TestErrorsKinds(t *testing.T) {
	kinds := map[string]error{
		"generic":            mail.NewError("generic", nil),
		"template not found": &mail.TemplateNotFoundError{TemplateID: "welcome", Locale: "mk"},
		"rendering":          mail.NewTemplateRenderingError("welcome", "name", "message"),
		"transport":          mail.NewTransportError("transport", nil),
		"transport status":   mail.NewTransportStatusError("transport", 503),
	}

	t.Run("every kind matches ErrMail, bare and wrapped", func(t *testing.T) {
		for name, err := range kinds {
			if !errors.Is(err, mail.ErrMail) {
				t.Errorf("%s: must match ErrMail", name)
			}
			if !errors.Is(fmt.Errorf("outer: %w", err), mail.ErrMail) {
				t.Errorf("%s: must match ErrMail when wrapped", name)
			}
			if errors.Is(err, mail.ErrInvalid) {
				t.Errorf("%s: must not match ErrInvalid", name)
			}
		}
	})

	t.Run("each specific kind matches only its own sentinel", func(t *testing.T) {
		sentinels := map[string]error{
			"template not found": mail.ErrTemplateNotFound,
			"rendering":          mail.ErrTemplateRendering,
			"transport":          mail.ErrTransport,
		}
		for kind, err := range kinds {
			for sentinelKind, sentinel := range sentinels {
				want := kind == sentinelKind || (kind == "transport status" && sentinelKind == "transport")
				if got := errors.Is(err, sentinel); got != want {
					t.Errorf("errors.Is(%s error, %s sentinel) = %v, want %v", kind, sentinelKind, got, want)
				}
			}
		}
	})

	t.Run("ErrInvalid is not ErrMail", func(t *testing.T) {
		if errors.Is(mail.ErrInvalid, mail.ErrMail) || errors.Is(mail.ErrMail, mail.ErrInvalid) {
			t.Error("ErrInvalid and ErrMail must be unrelated")
		}
		_, err := mail.NewMail("not-an-address", "mk", "welcome", nil)
		if !errors.Is(err, mail.ErrInvalid) {
			t.Fatalf("expected ErrInvalid, got %v", err)
		}
		if errors.Is(err, mail.ErrMail) {
			t.Error("a construction refusal must not be an ErrMail")
		}
	})
}

func TestErrorsInvalidField(t *testing.T) {
	cases := map[string]struct {
		build func() error
		field string
	}{
		"recipient":    {func() error { _, err := mail.NewMail("nope", "mk", "welcome", nil); return err }, "recipient"},
		"locale":       {func() error { _, err := mail.NewMail("a@b.mk", "mk_MK", "welcome", nil); return err }, "locale"},
		"templateId":   {func() error { _, err := mail.NewMail("a@b.mk", "mk", " ", nil); return err }, "templateId"},
		"replyTo":      {func() error { _, err := mail.Mail{}.WithReplyTo("nope"); return err }, "replyTo"},
		"sender email": {func() error { _, err := mail.NewSender("nope", ""); return err }, "sender email"},
		"sender name":  {func() error { _, err := mail.NewSender("a@b.mk", "A\nB"); return err }, "sender name"},
		"subject":      {func() error { _, err := mail.NewMailTemplate(" ", "body"); return err }, "subject"},
		"body":         {func() error { _, err := mail.NewMailTemplate("subject", " "); return err }, "body"},
		"filename":     {func() error { _, err := mail.NewAttachment("a/b", "text/plain", []byte{1}); return err }, "filename"},
		"contentType":  {func() error { _, err := mail.NewAttachment("a", " ", []byte{1}); return err }, "contentType"},
		"content":      {func() error { _, err := mail.NewAttachment("a", "text/plain", nil); return err }, "content"},
		"catalog":      {func() error { _, err := mail.NewTemplateRenderer(nil); return err }, "catalog"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := tc.build()
			if !errors.Is(err, mail.ErrInvalid) {
				t.Fatalf("expected ErrInvalid, got %v", err)
			}
			var invalid *mail.InvalidError
			if !errors.As(err, &invalid) {
				t.Fatalf("expected *InvalidError, got %T", err)
			}
			if invalid.Field != tc.field {
				t.Errorf("Field = %q, want %q", invalid.Field, tc.field)
			}
			if invalid.Message == "" || invalid.Error() != invalid.Message {
				t.Errorf("Message %q must be the error text %q", invalid.Message, invalid.Error())
			}
			if !strings.Contains(invalid.Message, tc.field) {
				t.Errorf("message %q should name the field %q", invalid.Message, tc.field)
			}
			if !errors.Is(fmt.Errorf("wrapped: %w", err), mail.ErrInvalid) {
				t.Error("must still match ErrInvalid when wrapped")
			}
		})
	}
}
