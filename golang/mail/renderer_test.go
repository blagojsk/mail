package mail_test

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
)

const (
	rtTemplateID = "welcome"
	rtLocale     = "mk"
)

func rtRendererFor(t *testing.T, template mail.MailTemplate) *mail.TemplateRenderer {
	t.Helper()
	return mailtest.RendererFor(t, rtTemplateID, rtLocale, template)
}

func rtRender(t *testing.T, renderer *mail.TemplateRenderer, variables map[string]string) mail.RenderedMail {
	t.Helper()
	rendered, err := renderer.Render(mailtest.Mail(t, rtTemplateID, rtLocale, variables))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	return rendered
}

func rtEqual(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

// rtRenderingError asserts err is a template rendering failure (and so a mail failure) and returns it.
func rtRenderingError(t *testing.T, err error) *mail.TemplateRenderingError {
	t.Helper()
	if err == nil {
		t.Fatal("Render succeeded, want a TemplateRenderingError")
	}
	if !errors.Is(err, mail.ErrTemplateRendering) || !errors.Is(err, mail.ErrMail) {
		t.Fatalf("err = %v, want it to match ErrTemplateRendering and ErrMail", err)
	}
	var rendering *mail.TemplateRenderingError
	if !errors.As(err, &rendering) {
		t.Fatalf("err = %T, want *TemplateRenderingError", err)
	}
	return rendering
}

// rtNotFound asserts err is a template-not-found failure (and so a mail failure) and returns it.
func rtNotFound(t *testing.T, err error) *mail.TemplateNotFoundError {
	t.Helper()
	if err == nil {
		t.Fatal("got no error, want a TemplateNotFoundError")
	}
	if !errors.Is(err, mail.ErrTemplateNotFound) || !errors.Is(err, mail.ErrMail) {
		t.Fatalf("err = %v, want it to match ErrTemplateNotFound and ErrMail", err)
	}
	var notFound *mail.TemplateNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("err = %T, want *TemplateNotFoundError", err)
	}
	return notFound
}

// rtSameSet compares the returned names as a set, then checks the order too: first appearance in the
// subject, the body, then the HTML body, each name once.
func rtSameSet(t *testing.T, got []string, inOrder ...string) {
	t.Helper()
	gotSorted := slices.Clone(got)
	wantSorted := slices.Clone(inOrder)
	sort.Strings(gotSorted)
	sort.Strings(wantSorted)
	if !slices.Equal(gotSorted, wantSorted) {
		t.Errorf("required variables as a set = %v, want %v", gotSorted, wantSorted)
	}
	if !slices.Equal(got, inOrder) {
		t.Errorf("required variables in order = %v, want %v", got, inOrder)
	}
}

func TestTemplateRenderer(t *testing.T) {
	t.Run("Substitution", func(t *testing.T) {
		t.Run("substitutesInSubjectAndBody", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Hello {{name}}", "Welcome, {{name}}!"))
			rendered := rtRender(t, renderer, map[string]string{"name": "Jane"})

			rtEqual(t, "subject", rendered.Subject(), "Hello Jane")
			rtEqual(t, "body", rendered.Body(), "Welcome, Jane!")
		})

		t.Run("theSamePlaceholderTwiceIsSubstitutedBothTimes", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "{{name}} and {{name}} again"))
			rendered := rtRender(t, renderer, map[string]string{"name": "Jane"})

			rtEqual(t, "body", rendered.Body(), "Jane and Jane again")
		})

		t.Run("severalPlaceholdersAreAllSubstituted", func(t *testing.T) {
			renderer := rtRendererFor(t,
				mailtest.Template(t, "{{greeting}}, {{name}}", "Your order {{orderId}} totals {{total}}"))
			rendered := rtRender(t, renderer, map[string]string{
				"greeting": "Hi",
				"name":     "Jane",
				"orderId":  "42",
				"total":    "10.00",
			})

			rtEqual(t, "subject", rendered.Subject(), "Hi, Jane")
			rtEqual(t, "body", rendered.Body(), "Your order 42 totals 10.00")
		})

		t.Run("a variable supplied but never referenced by the template is silently fine", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Hello {{name}}", "Body"))
			rendered := rtRender(t, renderer, map[string]string{"name": "Jane", "unused": "whatever"})

			rtEqual(t, "subject", rendered.Subject(), "Hello Jane")
		})

		t.Run("aTemplateWithNoPlaceholdersRendersUnchanged", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Static subject", "Static body, no variables here."))
			rendered := rtRender(t, renderer, map[string]string{})

			rtEqual(t, "subject", rendered.Subject(), "Static subject")
			rtEqual(t, "body", rendered.Body(), "Static body, no variables here.")
		})

		t.Run("Cyrillic subject, body and variable values render correctly", func(t *testing.T) {
			renderer := rtRendererFor(t,
				mailtest.Template(t, "Добредојде, {{name}}", "Здраво {{name}}, вашата нарачка е примена."))
			rendered := rtRender(t, renderer, map[string]string{"name": "Ана"})

			rtEqual(t, "subject", rendered.Subject(), "Добредојде, Ана")
			rtEqual(t, "body", rendered.Body(), "Здраво Ана, вашата нарачка е примена.")
		})
	})

	t.Run("HtmlBody", func(t *testing.T) {
		t.Run("aTemplateWithoutAnHtmlBodyRendersNone", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Body"))

			rendered := rtRender(t, renderer, map[string]string{})

			if html, ok := rendered.HTMLBody(); ok || html != "" {
				t.Errorf("HTMLBody() = (%q, %v), want (\"\", false)", html, ok)
			}
			if rendered.HasHTMLBody() {
				t.Error("HasHTMLBody() = true, want false")
			}
		})

		t.Run("bothBodiesAreSubstitutedFromTheSameVariables", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.HTMLTemplate(t, "Hi {{name}}", "Hello {{name}}", "<p>Hello {{name}}</p>"))

			rendered := rtRender(t, renderer, map[string]string{"name": "Jane"})

			rtEqual(t, "body", rendered.Body(), "Hello Jane")
			html, ok := rendered.HTMLBody()
			if !ok {
				t.Error("HTMLBody() ok = false, want true")
			}
			rtEqual(t, "htmlBody", html, "<p>Hello Jane</p>")
			if !rendered.HasHTMLBody() {
				t.Error("HasHTMLBody() = false, want true")
			}
		})

		t.Run("a substituted value is escaped in the HTML body and left verbatim in the text body", func(t *testing.T) {
			renderer := rtRendererFor(t,
				mailtest.HTMLTemplate(t, "Subject", "Order for {{name}}", "<p>Order for {{name}}</p>"))

			rendered := rtRender(t, renderer, map[string]string{"name": `<b>Jane</b> & "Co"`})

			rtEqual(t, "body", rendered.Body(), `Order for <b>Jane</b> & "Co"`)
			html, _ := rendered.HTMLBody()
			rtEqual(t, "htmlBody", html, "<p>Order for &lt;b&gt;Jane&lt;/b&gt; &amp; &quot;Co&quot;</p>")
		})

		t.Run("the template author's own markup is untouched — only the values are escaped", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.HTMLTemplate(t,
				"Subject",
				"Body",
				`<html><body><a href="https://example.com">{{label}}</a></body></html>`))

			rendered := rtRender(t, renderer, map[string]string{"label": "Click <here>"})

			html, _ := rendered.HTMLBody()
			rtEqual(t, "htmlBody", html,
				`<html><body><a href="https://example.com">Click &lt;here&gt;</a></body></html>`)
		})

		t.Run("a value cannot close an attribute and add one of its own", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.HTMLTemplate(t, "Subject", "Body", `<img alt="{{alt}}">`))

			rendered := rtRender(t, renderer, map[string]string{"alt": `" onerror="steal()`})

			html, _ := rendered.HTMLBody()
			rtEqual(t, "htmlBody", html, `<img alt="&quot; onerror=&quot;steal()">`)
		})

		t.Run("aMissingVariableInTheHtmlBodyThrowsNamingIt", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.HTMLTemplate(t, "Subject", "Body", "<p>{{amount}}</p>"))

			_, err := renderer.Render(mailtest.Mail(t, rtTemplateID, rtLocale, map[string]string{}))

			rendering := rtRenderingError(t, err)
			if !strings.Contains(err.Error(), "HTML body") {
				t.Errorf("message %q does not contain %q", err.Error(), "HTML body")
			}
			if name, ok := rendering.Variable(); !ok || name != "amount" {
				t.Errorf("Variable() = (%q, %v), want (\"amount\", true)", name, ok)
			}
		})

		t.Run("requiredVariablesIncludesTheHtmlBodysOwnPlaceholders", func(t *testing.T) {
			template := mailtest.HTMLTemplate(t, "Hi {{name}}", "Body {{orderId}}", "<p>{{trackingUrl}}</p>")

			rtSameSet(t, mail.RequiredVariables(template), "name", "orderId", "trackingUrl")
		})
	})

	t.Run("SinglePass", func(t *testing.T) {
		t.Run(`a value that is itself "{{other}}" is inserted literally and never re-substituted, even when "other" is also supplied`, func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "{{a}}"))
			rendered := rtRender(t, renderer, map[string]string{"a": "{{other}}", "other": "should not appear"})

			rtEqual(t, "body", rendered.Body(), "{{other}}")
		})

		t.Run("a value containing $1 and a backslash survives verbatim, pinning the Matcher.quoteReplacement call", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "{{a}}"))
			tricky := `price: $1\total, path C:\temp\$2`
			rendered := rtRender(t, renderer, map[string]string{"a": tricky})

			rtEqual(t, "body", rendered.Body(), tricky)
		})
	})

	t.Run("MissingVariable", func(t *testing.T) {
		t.Run("an unresolved variable must never reach a recipient as a blank — it throws instead", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Total: {{amount}}"))

			_, err := renderer.Render(mailtest.Mail(t, rtTemplateID, rtLocale, map[string]string{}))

			rendering := rtRenderingError(t, err)
			if !strings.Contains(err.Error(), rtTemplateID) {
				t.Errorf("message %q does not contain %q", err.Error(), rtTemplateID)
			}
			if !strings.Contains(err.Error(), "amount") {
				t.Errorf("message %q does not contain %q", err.Error(), "amount")
			}
			rtEqual(t, "TemplateID", rendering.TemplateID, rtTemplateID)
			if name, ok := rendering.Variable(); !ok || name != "amount" {
				t.Errorf("Variable() = (%q, %v), want (\"amount\", true)", name, ok)
			}
		})

		t.Run("aMissingVariableInTheSubjectAlsoThrows", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Hello {{name}}", "Body"))

			_, err := renderer.Render(mailtest.Mail(t, rtTemplateID, rtLocale, map[string]string{}))

			rendering := rtRenderingError(t, err)
			if name, ok := rendering.Variable(); !ok || name != "name" {
				t.Errorf("Variable() = (%q, %v), want (\"name\", true)", name, ok)
			}
		})
	})

	t.Run("SubjectLineBreak", func(t *testing.T) {
		t.Run("a substituted value that puts a line break in the SUBJECT throws, with no single variable to blame", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject: {{a}}", "Body"))

			_, err := renderer.Render(mailtest.Mail(t, rtTemplateID, rtLocale, map[string]string{"a": "line1\nline2"}))

			rendering := rtRenderingError(t, err)
			if name, ok := rendering.Variable(); ok || name != "" {
				t.Errorf("Variable() = (%q, %v), want (\"\", false)", name, ok)
			}
		})

		t.Run("theSameValueInTheBodyIsFine", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Body: {{a}}"))
			rendered := rtRender(t, renderer, map[string]string{"a": "line1\nline2"})

			rtEqual(t, "body", rendered.Body(), "Body: line1\nline2")
		})
	})

	t.Run("TemplateResolution", func(t *testing.T) {
		t.Run("unknownTemplateIdThrowsNamingIdAndLocale", func(t *testing.T) {
			renderer := mailtest.Renderer(t, mailtest.Empty())

			_, err := renderer.Render(mailtest.Mail(t, "unknown-template", rtLocale, map[string]string{}))

			notFound := rtNotFound(t, err)
			rtEqual(t, "TemplateID", notFound.TemplateID, "unknown-template")
			rtEqual(t, "Locale", notFound.Locale, rtLocale)
		})

		t.Run("knownIdWithUnknownLocaleThrowsNamingIdAndLocale", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Body"))

			_, err := renderer.Render(mailtest.Mail(t, rtTemplateID, "en-US", map[string]string{}))

			notFound := rtNotFound(t, err)
			rtEqual(t, "TemplateID", notFound.TemplateID, rtTemplateID)
			rtEqual(t, "Locale", notFound.Locale, "en-US")
		})

		t.Run(`no fallback: a catalogue holding only "en" asked for "mk" throws rather than returning the English text`, func(t *testing.T) {
			englishOnly := mailtest.Singleton(rtTemplateID, "en", mailtest.Template(t, "Hello", "Body"))
			renderer := mailtest.Renderer(t, englishOnly)

			_, err := renderer.Render(mailtest.Mail(t, rtTemplateID, "mk", map[string]string{}))

			notFound := rtNotFound(t, err)
			rtEqual(t, "Locale", notFound.Locale, "mk")
		})
	})

	t.Run("RequiredVariablesStatic", func(t *testing.T) {
		t.Run("returnsTheUnionOfSubjectAndBodyPlaceholders", func(t *testing.T) {
			template := mailtest.Template(t, "Hi {{name}}", "Order {{orderId}} for {{name}}")

			rtSameSet(t, mail.RequiredVariables(template), "name", "orderId")
		})

		t.Run("emptyForATemplateWithNoPlaceholders", func(t *testing.T) {
			template := mailtest.Template(t, "Subject", "Body")

			if got := mail.RequiredVariables(template); len(got) != 0 {
				t.Errorf("RequiredVariables = %v, want none", got)
			}
		})

		t.Run("deduplicatesRepeatedPlaceholders", func(t *testing.T) {
			template := mailtest.Template(t, "{{name}}", "{{name}} {{name}} {{name}}")

			rtSameSet(t, mail.RequiredVariables(template), "name")
		})

		// nullTemplateThrows is not ported: a MailTemplate is a value, it cannot be nil. What a Go
		// caller can pass is the zero value, which has no placeholders at all.
		t.Run("the zero template, the nearest thing to nullTemplateThrows, has no placeholders", func(t *testing.T) {
			if got := mail.RequiredVariables(mail.MailTemplate{}); len(got) != 0 {
				t.Errorf("RequiredVariables(zero) = %v, want none", got)
			}
		})
	})

	t.Run("RequiredVariablesResolved", func(t *testing.T) {
		t.Run("resolvesThroughTheCatalog", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Hi {{name}}", "Body {{orderId}}"))

			required, err := renderer.RequiredVariables(rtTemplateID, rtLocale)
			if err != nil {
				t.Fatalf("RequiredVariables: %v", err)
			}

			rtSameSet(t, required, "name", "orderId")
		})

		t.Run("throwsTemplateNotFoundForAnUnknownTemplate", func(t *testing.T) {
			renderer := mailtest.Renderer(t, mailtest.Empty())

			required, err := renderer.RequiredVariables("unknown", rtLocale)

			rtNotFound(t, err)
			if required != nil {
				t.Errorf("RequiredVariables = %v alongside the error, want nil", required)
			}
		})
	})

	t.Run("Construction", func(t *testing.T) {
		t.Run("nullCatalogThrows", func(t *testing.T) {
			renderer, err := mail.NewTemplateRenderer(nil)

			if !errors.Is(err, mail.ErrInvalid) {
				t.Fatalf("err = %v, want it to match ErrInvalid", err)
			}
			if errors.Is(err, mail.ErrMail) {
				t.Error("a refusal at construction must not match ErrMail")
			}
			if !strings.Contains(err.Error(), "catalog") {
				t.Errorf("message %q does not contain %q", err.Error(), "catalog")
			}
			var invalid *mail.InvalidError
			if !errors.As(err, &invalid) || invalid.Field != "catalog" {
				t.Errorf("err = %#v, want an InvalidError for field %q", err, "catalog")
			}
			if renderer != nil {
				t.Errorf("renderer = %v alongside the error, want nil", renderer)
			}
		})

		// renderingNullThrows is not ported: Render takes a Mail by value, which cannot be nil. The
		// zero Mail is not a mail anyone can build (NewMail refuses it), and rendering it finds no
		// template rather than panicking.
		t.Run("rendering the zero Mail finds no template rather than panicking", func(t *testing.T) {
			renderer := mailtest.Renderer(t, mailtest.Empty())

			_, err := renderer.Render(mail.Mail{})

			rtNotFound(t, err)
		})
	})

	t.Run("PlaceholderSyntax", func(t *testing.T) {
		t.Run(`"{{ name }}" with internal spaces is not a placeholder and is left literally in the output`, func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Hello {{ name }}"))
			rendered := rtRender(t, renderer, map[string]string{"name": "Jane"})

			rtEqual(t, "body", rendered.Body(), "Hello {{ name }}")
		})

		t.Run(`single-brace "{name}" is not a placeholder and is left literally in the output`, func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Hello {name}"))
			rendered := rtRender(t, renderer, map[string]string{"name": "Jane"})

			rtEqual(t, "body", rendered.Body(), "Hello {name}")
		})

		t.Run("aNameWithDotDashAndUnderscoreIsMatched", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "{{first.name}} {{last-name}} {{full_name}}"))
			rendered := rtRender(t, renderer, map[string]string{
				"first.name": "Jane",
				"last-name":  "Doe",
				"full_name":  "Jane Doe",
			})

			rtEqual(t, "body", rendered.Body(), "Jane Doe Jane Doe")
		})
	})

	t.Run("RenderedMailFields", func(t *testing.T) {
		t.Run("carriesTheMailsRecipientAndReplyTo", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Body"))
			msg := mailtest.WithReplyTo(t, mailtest.Mail(t, rtTemplateID, rtLocale, map[string]string{}), "reply@example.com")

			rendered, err := renderer.Render(msg)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}

			rtEqual(t, "recipient", rendered.Recipient(), msg.Recipient())
			rtEqual(t, "replyTo", rendered.ReplyTo(), "reply@example.com")
			if !rendered.HasReplyTo() {
				t.Error("HasReplyTo() = false, want true")
			}
		})

		t.Run("attachments travel through unchanged — nothing about them is rendered", func(t *testing.T) {
			invoice := mailtest.Attachment(t, "invoice.pdf", "application/pdf", []byte("bytes"))
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Body"))
			msg := mailtest.Mail(t, rtTemplateID, rtLocale, map[string]string{}).WithAttachments([]mail.Attachment{invoice})

			rendered, err := renderer.Render(msg)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}

			attachments := rendered.Attachments()
			if len(attachments) != 1 || !attachments[0].Equal(invoice) {
				t.Errorf("Attachments() = %v, want exactly %v", attachments, invoice)
			}
			if !rendered.HasAttachments() {
				t.Error("HasAttachments() = false, want true")
			}
		})

		t.Run("carriesNoAttachmentsWhenTheMailHasNone", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Body"))

			rendered := rtRender(t, renderer, map[string]string{})

			if got := rendered.Attachments(); len(got) != 0 {
				t.Errorf("Attachments() = %v, want none", got)
			}
			if rendered.HasAttachments() {
				t.Error("HasAttachments() = true, want false")
			}
		})

		// nullAttachmentsAreRejectedAtConstruction is not ported: NewRenderedMail takes no
		// attachments, and a nil slice passed to WithAttachments is simply "none", as for any Go
		// slice. The nearest guarantee follows.
		t.Run("a nil attachment list means none", func(t *testing.T) {
			rendered := mail.NewRenderedMail("to@example.com", "S", "B").WithAttachments(nil)

			if rendered.HasAttachments() || len(rendered.Attachments()) != 0 {
				t.Errorf("Attachments() = %v, want none", rendered.Attachments())
			}
		})

		t.Run("carriesTheMailsSender", func(t *testing.T) {
			sender := mailtest.Sender(t, "org@example.com", "Org")
			renderer := mailtest.RendererFor(t, rtTemplateID, rtLocale, mailtest.Template(t, "Subject", "Body"))
			msg := mailtest.Mail(t, rtTemplateID, rtLocale, map[string]string{}).WithSender(sender)

			rendered, err := renderer.Render(msg)
			if err != nil {
				t.Fatalf("Render: %v", err)
			}

			if got, ok := rendered.Sender(); !ok || got != sender {
				t.Errorf("Sender() = (%v, %v), want (%v, true)", got, ok, sender)
			}
			if !rendered.HasSender() {
				t.Error("HasSender() = false, want true")
			}
		})

		t.Run("carriesNoSenderWhenTheMailHasNone", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Body"))

			rendered := rtRender(t, renderer, map[string]string{})

			if got, ok := rendered.Sender(); ok || got != (mail.Sender{}) {
				t.Errorf("Sender() = (%v, %v), want (zero, false)", got, ok)
			}
			if rendered.HasSender() {
				t.Error("HasSender() = true, want false")
			}
		})

		t.Run("carriesANullReplyToWhenTheMailHasNone", func(t *testing.T) {
			renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Body"))

			rendered := rtRender(t, renderer, map[string]string{})

			rtEqual(t, "replyTo", rendered.ReplyTo(), "")
			if rendered.HasReplyTo() {
				t.Error("HasReplyTo() = true, want false")
			}
		})
	})

	// Extras the Java suite did not need: a Go renderer renders from a value Mail and hands back
	// copies, so what it returns must not alias what it was given.
	t.Run("rendered attachments do not alias the mail's list", func(t *testing.T) {
		invoice := mailtest.Attachment(t, "invoice.pdf", "application/pdf", []byte("bytes"))
		other := mailtest.Attachment(t, "other.pdf", "application/pdf", []byte("more"))
		renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Body"))
		msg := mailtest.Mail(t, rtTemplateID, rtLocale, nil).WithAttachments([]mail.Attachment{invoice})

		rendered, err := renderer.Render(msg)
		if err != nil {
			t.Fatalf("Render: %v", err)
		}
		rendered.Attachments()[0] = other

		if got := rendered.Attachments(); !got[0].Equal(invoice) {
			t.Errorf("Attachments()[0] = %v after mutating a returned copy, want %v", got[0], invoice)
		}
		if got := msg.Attachments(); !got[0].Equal(invoice) {
			t.Errorf("the mail's Attachments()[0] = %v after rendering, want %v", got[0], invoice)
		}
	})

	t.Run("a nil variables map renders a template with no placeholders", func(t *testing.T) {
		renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "Body"))

		rendered := rtRender(t, renderer, nil)

		rtEqual(t, "body", rendered.Body(), "Body")
	})

	t.Run("a missing variable names what was supplied, sorted", func(t *testing.T) {
		renderer := rtRendererFor(t, mailtest.Template(t, "Subject", "{{missing}}"))

		_, err := renderer.Render(mailtest.Mail(t, rtTemplateID, rtLocale, map[string]string{"b": "2", "a": "1"}))

		rtRenderingError(t, err)
		if !strings.Contains(err.Error(), "supplied: [a, b]") {
			t.Errorf("message %q does not list what was supplied as %q", err.Error(), "supplied: [a, b]")
		}
	})
}
