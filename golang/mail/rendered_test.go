package mail_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
)

// rdSecret is the content of an attachment that must never appear in any printed form.
const rdSecret = "SECRET-ATTACHMENT-BYTES-4711"

func rdAttachment(t *testing.T) mail.Attachment {
	t.Helper()
	return mailtest.Attachment(t, "invoice.pdf", "application/pdf", []byte(rdSecret))
}

func TestRenderedMail(t *testing.T) {
	t.Run("NewRenderedMail carries the three plain fields and nothing else", func(t *testing.T) {
		rendered := mail.NewRenderedMail("to@example.com", "Subject", "Body")

		if got := rendered.Recipient(); got != "to@example.com" {
			t.Errorf("Recipient() = %q", got)
		}
		if got := rendered.Subject(); got != "Subject" {
			t.Errorf("Subject() = %q", got)
		}
		if got := rendered.Body(); got != "Body" {
			t.Errorf("Body() = %q", got)
		}
		if html, ok := rendered.HTMLBody(); ok || html != "" || rendered.HasHTMLBody() {
			t.Errorf("HTMLBody() = (%q, %v), HasHTMLBody() = %v, want none", html, ok, rendered.HasHTMLBody())
		}
		if got := rendered.ReplyTo(); got != "" || rendered.HasReplyTo() {
			t.Errorf("ReplyTo() = %q, HasReplyTo() = %v, want none", got, rendered.HasReplyTo())
		}
		if got, ok := rendered.Sender(); ok || got != (mail.Sender{}) || rendered.HasSender() {
			t.Errorf("Sender() = (%v, %v), HasSender() = %v, want none", got, ok, rendered.HasSender())
		}
		if got := rendered.Attachments(); len(got) != 0 || rendered.HasAttachments() {
			t.Errorf("Attachments() = %v, HasAttachments() = %v, want none", got, rendered.HasAttachments())
		}
	})

	t.Run("With methods return a modified copy and leave the original alone", func(t *testing.T) {
		original := mail.NewRenderedMail("to@example.com", "Subject", "Body")
		sender := mailtest.Sender(t, "org@example.com", "Org")
		invoice := rdAttachment(t)

		withHTML := original.WithHTMLBody("<p>Body</p>")
		withReply := original.WithReplyTo("reply@example.com")
		withSender := original.WithSender(sender)
		withAttachments := original.WithAttachments([]mail.Attachment{invoice})

		if html, ok := withHTML.HTMLBody(); !ok || html != "<p>Body</p>" || !withHTML.HasHTMLBody() {
			t.Errorf("WithHTMLBody: HTMLBody() = (%q, %v)", html, ok)
		}
		if got := withReply.ReplyTo(); got != "reply@example.com" || !withReply.HasReplyTo() {
			t.Errorf("WithReplyTo: ReplyTo() = %q, HasReplyTo() = %v", got, withReply.HasReplyTo())
		}
		if got, ok := withSender.Sender(); !ok || got != sender || !withSender.HasSender() {
			t.Errorf("WithSender: Sender() = (%v, %v)", got, ok)
		}
		if got := withAttachments.Attachments(); len(got) != 1 || !got[0].Equal(invoice) || !withAttachments.HasAttachments() {
			t.Errorf("WithAttachments: Attachments() = %v", got)
		}

		if original.HasHTMLBody() || original.HasReplyTo() || original.HasSender() || original.HasAttachments() {
			t.Errorf("the original changed: %v", original)
		}
		// Each copy carries only its own change.
		if withHTML.HasReplyTo() || withHTML.HasSender() || withHTML.HasAttachments() {
			t.Errorf("WithHTMLBody changed more than the HTML body: %v", withHTML)
		}
		// And a chain accumulates.
		chained := original.WithHTMLBody("<p>Body</p>").WithReplyTo("reply@example.com").WithSender(sender).WithAttachments([]mail.Attachment{invoice})
		if !chained.HasHTMLBody() || !chained.HasReplyTo() || !chained.HasSender() || !chained.HasAttachments() {
			t.Errorf("a chain of With calls lost a field: %v", chained)
		}
	})

	t.Run("an empty HTML body is an HTML body that renders to nothing, not none", func(t *testing.T) {
		rendered := mail.NewRenderedMail("to@example.com", "Subject", "Body").WithHTMLBody("")

		html, ok := rendered.HTMLBody()
		if !ok || html != "" || !rendered.HasHTMLBody() {
			t.Errorf("HTMLBody() = (%q, %v), HasHTMLBody() = %v, want (\"\", true, true)", html, ok, rendered.HasHTMLBody())
		}
	})

	t.Run("WithReplyTo with an empty string clears it", func(t *testing.T) {
		rendered := mail.NewRenderedMail("to@example.com", "S", "B").WithReplyTo("reply@example.com").WithReplyTo("")

		if rendered.HasReplyTo() || rendered.ReplyTo() != "" {
			t.Errorf("ReplyTo() = %q, HasReplyTo() = %v, want none", rendered.ReplyTo(), rendered.HasReplyTo())
		}
	})

	t.Run("attachments are copied on the way in and on the way out", func(t *testing.T) {
		invoice := rdAttachment(t)
		other := mailtest.Attachment(t, "other.pdf", "application/pdf", []byte("other"))
		list := []mail.Attachment{invoice}
		rendered := mail.NewRenderedMail("to@example.com", "S", "B").WithAttachments(list)

		list[0] = other
		if got := rendered.Attachments(); !got[0].Equal(invoice) {
			t.Errorf("changing the list passed in changed the mail: %v", got[0])
		}
		rendered.Attachments()[0] = other
		if got := rendered.Attachments(); !got[0].Equal(invoice) {
			t.Errorf("changing the list handed out changed the mail: %v", got[0])
		}
	})

	t.Run("String shows the text and the attachments by size, never their bytes", func(t *testing.T) {
		rendered := mail.NewRenderedMail("to@example.com", "Subject line", "Body text").
			WithHTMLBody("<p>Body text</p>").
			WithReplyTo("reply@example.com").
			WithSender(mailtest.Sender(t, "org@example.com", "Org")).
			WithAttachments([]mail.Attachment{rdAttachment(t)})

		text := rendered.String()

		for _, want := range []string{
			"RenderedMail[", "recipient=to@example.com", "subject=Subject line", "body=Body text",
			"htmlBody=<p>Body text</p>", "replyTo=reply@example.com",
			"filename=invoice.pdf", "contentType=application/pdf", "size=28 bytes",
			"sender=Org <org@example.com>",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("String() = %q, want it to contain %q", text, want)
			}
		}
		rdNoSecret(t, "String()", text)
	})

	t.Run("String leaves out the HTML body and the sender when there are none", func(t *testing.T) {
		text := mail.NewRenderedMail("to@example.com", "S", "B").String()

		if strings.Contains(text, "htmlBody") || strings.Contains(text, "sender") {
			t.Errorf("String() = %q, want no htmlBody or sender part", text)
		}
	})

	t.Run("no verb that goes through the Stringer prints the attachment bytes", func(t *testing.T) {
		rendered := mail.NewRenderedMail("to@example.com", "S", "B").WithAttachments([]mail.Attachment{rdAttachment(t)})

		for _, format := range []string{"%v", "%+v", "%s"} {
			rdNoSecret(t, format, fmt.Sprintf(format, rendered))
			rdNoSecret(t, format+" of a pointer", fmt.Sprintf(format, &rendered))
		}
	})
}

func TestRecordedMail(t *testing.T) {
	template := mailtest.HTMLTemplate(t, "Order {{orderId}}", "Thanks {{name}}", "<p>{{name}}</p>")
	renderer := mailtest.RendererFor(t, "order", "mk", template)
	sender := mailtest.Sender(t, "org@example.com", "Org")

	build := func(t *testing.T) (mail.Mail, mail.RenderedMail) {
		t.Helper()
		msg := mailtest.Mail(t, "order", "mk", map[string]string{"orderId": "7", "name": "Jane & Co"}).
			WithSender(sender).
			WithAttachments([]mail.Attachment{rdAttachment(t)})
		rendered, err := renderer.Render(msg)
		if err != nil {
			t.Fatalf("Render: %v", err)
		}
		return msg, rendered
	}

	t.Run("NewRecordedMail pairs the request with the text it became", func(t *testing.T) {
		msg, rendered := build(t)

		recorded := mail.NewRecordedMail(msg, rendered)

		if got := recorded.Mail(); got.TemplateID() != "order" || got.Recipient() != mailtest.Recipient {
			t.Errorf("Mail() = %v", got)
		}
		if got := recorded.Rendered(); got.Subject() != "Order 7" {
			t.Errorf("Rendered() = %v", got)
		}
		if got := recorded.Recipient(); got != mailtest.Recipient {
			t.Errorf("Recipient() = %q", got)
		}
		if got := recorded.Locale(); got != "mk" {
			t.Errorf("Locale() = %q", got)
		}
		if got := recorded.TemplateID(); got != "order" {
			t.Errorf("TemplateID() = %q", got)
		}
		if got := recorded.Subject(); got != "Order 7" {
			t.Errorf("Subject() = %q", got)
		}
		if got := recorded.Body(); got != "Thanks Jane & Co" {
			t.Errorf("Body() = %q", got)
		}
		html, ok := recorded.HTMLBody()
		if !ok || html != "<p>Jane &amp; Co</p>" || !recorded.HasHTMLBody() {
			t.Errorf("HTMLBody() = (%q, %v), HasHTMLBody() = %v", html, ok, recorded.HasHTMLBody())
		}
		if got, ok := recorded.Sender(); !ok || got != sender {
			t.Errorf("Sender() = (%v, %v), want (%v, true)", got, ok, sender)
		}
		if got := recorded.Attachments(); len(got) != 1 || !got[0].Equal(rdAttachment(t)) {
			t.Errorf("Attachments() = %v", got)
		}
	})

	t.Run("Variables returns a copy: changing it changes nothing in the recording", func(t *testing.T) {
		msg, rendered := build(t)
		recorded := mail.NewRecordedMail(msg, rendered)

		recorded.Variables()["name"] = "changed"
		delete(recorded.Variables(), "orderId")

		if got := recorded.Variables(); got["name"] != "Jane & Co" || got["orderId"] != "7" {
			t.Errorf("Variables() = %v after changing a returned copy", got)
		}
	})

	t.Run("a text-only recording has no HTML body and no sender", func(t *testing.T) {
		textOnly := mailtest.Renderer(t, mailtest.Singleton("plain", "mk", mailtest.Template(t, "S", "B")))
		msg := mailtest.Mail(t, "plain", "mk", nil)
		rendered, err := textOnly.Render(msg)
		if err != nil {
			t.Fatalf("Render: %v", err)
		}

		recorded := mail.NewRecordedMail(msg, rendered)

		if html, ok := recorded.HTMLBody(); ok || html != "" || recorded.HasHTMLBody() {
			t.Errorf("HTMLBody() = (%q, %v), HasHTMLBody() = %v, want none", html, ok, recorded.HasHTMLBody())
		}
		if got, ok := recorded.Sender(); ok || got != (mail.Sender{}) {
			t.Errorf("Sender() = (%v, %v), want none", got, ok)
		}
		if got := recorded.Attachments(); len(got) != 0 {
			t.Errorf("Attachments() = %v, want none", got)
		}
	})

	t.Run("String shows both halves and never the attachment bytes", func(t *testing.T) {
		msg, rendered := build(t)

		text := mail.NewRecordedMail(msg, rendered).String()

		for _, want := range []string{"RecordedMail[mail=Mail[", ", rendered=RenderedMail[", "size=28 bytes", "templateId=order"} {
			if !strings.Contains(text, want) {
				t.Errorf("String() = %q, want it to contain %q", text, want)
			}
		}
		rdNoSecret(t, "String()", text)
		for _, format := range []string{"%v", "%+v", "%s"} {
			rdNoSecret(t, format, fmt.Sprintf(format, mail.NewRecordedMail(msg, rendered)))
		}
	})
}

func TestMailStringNeverPrintsAttachmentBytes(t *testing.T) {
	t.Run("Mail.String shows the request and the attachments by size", func(t *testing.T) {
		msg := mailtest.Mail(t, "order", "mk", map[string]string{"orderId": "7"})
		msg = mailtest.WithReplyTo(t, msg, "reply@example.com").
			WithSender(mailtest.Sender(t, "org@example.com", "Org")).
			WithAttachments([]mail.Attachment{rdAttachment(t)})

		text := msg.String()

		for _, want := range []string{
			"Mail[", "recipient=" + mailtest.Recipient, "locale=mk", "templateId=order",
			"variables=map[orderId:7]", "replyTo=reply@example.com",
			"filename=invoice.pdf", "contentType=application/pdf", "size=28 bytes",
			"sender=Org <org@example.com>",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("String() = %q, want it to contain %q", text, want)
			}
		}
		rdNoSecret(t, "String()", text)
	})

	t.Run("Mail.String without a sender has no sender part", func(t *testing.T) {
		text := mailtest.Mail(t, "order", "mk", nil).String()

		if strings.Contains(text, "sender=") {
			t.Errorf("String() = %q, want no sender part", text)
		}
	})

	t.Run("no verb that goes through the Stringer prints the attachment bytes", func(t *testing.T) {
		msg := mailtest.Mail(t, "order", "mk", nil).WithAttachments([]mail.Attachment{rdAttachment(t)})

		for _, format := range []string{"%v", "%+v", "%s"} {
			rdNoSecret(t, format, fmt.Sprintf(format, msg))
			rdNoSecret(t, format+" of a pointer", fmt.Sprintf(format, &msg))
		}
	})

	t.Run("an Attachment alone prints by size under every verb, %#v included", func(t *testing.T) {
		invoice := rdAttachment(t)

		for _, format := range []string{"%v", "%+v", "%s", "%#v"} {
			rdNoSecret(t, format, fmt.Sprintf(format, invoice))
		}
		for _, format := range []string{"%v", "%+v", "%s", "%#v"} {
			rdNoSecret(t, format+" of a slice", fmt.Sprintf(format, []mail.Attachment{invoice}))
		}
	})
}

func rdNoSecret(t *testing.T, what, text string) {
	t.Helper()
	if strings.Contains(text, rdSecret) {
		t.Errorf("%s printed the attachment content: %s", what, text)
	}
	// A byte-slice rendering of the content would not contain the text, only its numbers.
	if strings.Contains(text, "0x53, 0x45, 0x43") || strings.Contains(text, "83 69 67 82 69 84") {
		t.Errorf("%s printed the attachment content as bytes: %s", what, text)
	}
}
