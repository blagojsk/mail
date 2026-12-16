package mail_test

import (
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
)

const (
	mailTestRecipient  = "user@example.com"
	mailTestLocale     = "mk"
	mailTestTemplateID = "welcome"
)

func mailTestVariables() map[string]string { return map[string]string{"name": "Ана"} }

// mailTestNew is the five-argument Java constructor with no Reply-To: the Go constructor.
func mailTestNew(recipient, locale, templateID string, variables map[string]string) (mail.Mail, error) {
	return mail.NewMail(recipient, locale, templateID, variables)
}

func mailTestMust(t *testing.T) mail.Mail {
	t.Helper()
	m, err := mailTestNew(mailTestRecipient, mailTestLocale, mailTestTemplateID, mailTestVariables())
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func mailTestMustReply(t *testing.T, m mail.Mail, replyTo string) mail.Mail {
	t.Helper()
	out, err := m.WithReplyTo(replyTo)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// mailTestRefused fails unless err is an ErrInvalid refusal of the named field; contains, if not
// empty, must be in the message.
func mailTestRefused(t *testing.T, err error, field, contains string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected a refusal of %q, got none", field)
	}
	if !errors.Is(err, mail.ErrInvalid) {
		t.Fatalf("expected ErrInvalid, got %T: %v", err, err)
	}
	if errors.Is(err, mail.ErrMail) {
		t.Errorf("a construction refusal must not be an ErrMail: %v", err)
	}
	var invalid *mail.InvalidError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected *InvalidError, got %T", err)
	}
	if invalid.Field != field {
		t.Errorf("Field = %q, want %q", invalid.Field, field)
	}
	if !strings.Contains(err.Error(), contains) {
		t.Errorf("message %q does not contain %q", err.Error(), contains)
	}
}

func mailTestSameAttachments(t *testing.T, got, want []mail.Attachment) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d attachments, want %d: %v vs %v", len(got), len(want), got, want)
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Errorf("attachment %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestMailRequiredFields(t *testing.T) {
	// nullRecipientThrowsNamingTheField, nullLocaleThrowsNamingTheField and
	// nullTemplateIdThrowsNamingTheField: not ported, Go strings have no null.

	t.Run("blankRecipientThrows", func(t *testing.T) {
		_, err := mailTestNew("   ", mailTestLocale, mailTestTemplateID, mailTestVariables())
		mailTestRefused(t, err, "recipient", "recipient")
	})

	t.Run("blankLocaleThrows", func(t *testing.T) {
		_, err := mailTestNew(mailTestRecipient, "   ", mailTestTemplateID, mailTestVariables())
		mailTestRefused(t, err, "locale", "locale")
	})

	t.Run("blankTemplateIdThrows", func(t *testing.T) {
		_, err := mailTestNew(mailTestRecipient, mailTestLocale, "   ", mailTestVariables())
		mailTestRefused(t, err, "templateId", "templateId")
	})

	t.Run("emptyStringsAreBlankToo", func(t *testing.T) {
		_, err := mailTestNew("", mailTestLocale, mailTestTemplateID, nil)
		mailTestRefused(t, err, "recipient", "")
		_, err = mailTestNew(mailTestRecipient, "", mailTestTemplateID, nil)
		mailTestRefused(t, err, "locale", "")
		_, err = mailTestNew(mailTestRecipient, mailTestLocale, "", nil)
		mailTestRefused(t, err, "templateId", "")
	})

	t.Run("accessorsReturnWhatWasGiven", func(t *testing.T) {
		m := mailTestMust(t)
		if m.Recipient() != mailTestRecipient || m.Locale() != mailTestLocale || m.TemplateID() != mailTestTemplateID {
			t.Errorf("got %q / %q / %q", m.Recipient(), m.Locale(), m.TemplateID())
		}
		if !maps.Equal(m.Variables(), mailTestVariables()) {
			t.Errorf("Variables() = %v", m.Variables())
		}
	})
}

func TestMailVariables(t *testing.T) {
	// nullVariablesThrows, nullKeyInVariablesIsRejected and nullValueInVariablesIsRejected: not
	// ported, a Go map has no null key or value.

	t.Run("a nil map means no variables (Go's null, which Java rejected)", func(t *testing.T) {
		m, err := mailTestNew(mailTestRecipient, mailTestLocale, mailTestTemplateID, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := m.Variables()
		if got == nil || len(got) != 0 {
			t.Errorf("Variables() = %#v, want an empty non-nil map", got)
		}
		got["x"] = "y" // must be writable and harmless
		if len(m.Variables()) != 0 {
			t.Error("writing to the returned map changed the Mail")
		}
	})

	t.Run("the variables map is copied at construction, so mutating the source afterwards does not reach the Mail", func(t *testing.T) {
		source := map[string]string{"name": "Ана"}
		m, err := mailTestNew(mailTestRecipient, mailTestLocale, mailTestTemplateID, source)
		if err != nil {
			t.Fatal(err)
		}

		source["name"] = "Someone else"
		source["extra"] = "added later"

		if got := m.Variables(); !maps.Equal(got, map[string]string{"name": "Ана"}) {
			t.Errorf("Variables() = %v, want only name=Ана", got)
		}
	})

	t.Run("variablesAreImmutable: mutating the returned map does not change the Mail", func(t *testing.T) {
		m := mailTestMust(t)

		got := m.Variables()
		got["more"] = "value"
		got["name"] = "changed"
		delete(got, "name")

		if again := m.Variables(); !maps.Equal(again, map[string]string{"name": "Ана"}) {
			t.Errorf("Variables() = %v, want only name=Ана", again)
		}
	})
}

func TestMailLocale(t *testing.T) {
	locale := func(t *testing.T, tag string) string {
		t.Helper()
		m, err := mailTestNew(mailTestRecipient, tag, mailTestTemplateID, mailTestVariables())
		if err != nil {
			t.Fatalf("%q: %v", tag, err)
		}
		return m.Locale()
	}

	t.Run("upperCaseLanguageNormalisesToLowerCase", func(t *testing.T) {
		if got := locale(t, "MK"); got != "mk" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("languageRegionNormalisesToCanonicalCasing", func(t *testing.T) {
		if got := locale(t, "en-us"); got != "en-US" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("alreadyNormalisedTagStaysAsIs", func(t *testing.T) {
		if got := locale(t, "mk"); got != "mk" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("surroundingWhitespaceIsTrimmed", func(t *testing.T) {
		if got := locale(t, " mk "); got != "mk" {
			t.Errorf("got %q", got)
		}
	})

	t.Run("underscoreSeparatedTagIsRefused", func(t *testing.T) {
		_, err := mailTestNew(mailTestRecipient, "mk_MK", mailTestTemplateID, mailTestVariables())
		mailTestRefused(t, err, "locale", "mk_MK")
	})

	t.Run("fullLanguageNameIsRefused", func(t *testing.T) {
		_, err := mailTestNew(mailTestRecipient, "macedonian", mailTestTemplateID, mailTestVariables())
		mailTestRefused(t, err, "locale", "macedonian")
	})

	t.Run("arbitraryTextIsRefused", func(t *testing.T) {
		_, err := mailTestNew(mailTestRecipient, "not a tag", mailTestTemplateID, mailTestVariables())
		mailTestRefused(t, err, "locale", "not a tag")
	})

	t.Run(`"und" is a well-formed IETF tag (the undetermined language) and is accepted, unlike the other ill-formed inputs that also normalise to it`, func(t *testing.T) {
		if got := locale(t, "und"); got != "und" {
			t.Errorf("got %q", got)
		}
	})
}

func TestMailAddress(t *testing.T) {
	t.Run("a recipient carrying a line feed or carriage return is refused, because it would inject arbitrary headers into the SMTP conversation", func(t *testing.T) {
		for _, recipient := range []string{
			"user@example.com\r\nBcc: attacker@evil.com",
			"user@exa\nmple.com",
		} {
			_, err := mailTestNew(recipient, mailTestLocale, mailTestTemplateID, mailTestVariables())
			mailTestRefused(t, err, "recipient", "control characters")
		}
	})

	t.Run("otherIsoControlCharactersAreRefusedToo", func(t *testing.T) {
		for _, recipient := range []string{
			"user@exa\tmple.com",
			// Embedded, not at an edge, so trimming (which also strips chars <= U+0020) cannot
			// strip it away before the control-character check runs.
			"user@exa\u0007mple.com",
		} {
			_, err := mailTestNew(recipient, mailTestLocale, mailTestTemplateID, mailTestVariables())
			mailTestRefused(t, err, "recipient", "control characters")
		}
	})

	for name, recipient := range map[string]string{
		"missingAtSignIsRefused":  "no-at-sign",
		"leadingAtSignIsRefused":  "@leading",
		"trailingAtSignIsRefused": "trailing@",
		"twoAtSignsAreRefused":    "two@at@signs",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := mailTestNew(recipient, mailTestLocale, mailTestTemplateID, mailTestVariables())
			mailTestRefused(t, err, "recipient", recipient)
		})
	}

	t.Run("aNormalAddressIsAccepted", func(t *testing.T) {
		m, err := mailTestNew("jane.doe@example.com", mailTestLocale, mailTestTemplateID, mailTestVariables())
		if err != nil {
			t.Fatal(err)
		}
		if m.Recipient() != "jane.doe@example.com" {
			t.Errorf("Recipient() = %q", m.Recipient())
		}
	})

	t.Run("aPlusTaggedSubdomainAddressIsAccepted", func(t *testing.T) {
		const address = "jane.doe+newsletter@mail.example.co.uk"
		m, err := mailTestNew(address, mailTestLocale, mailTestTemplateID, mailTestVariables())
		if err != nil {
			t.Fatal(err)
		}
		if m.Recipient() != address {
			t.Errorf("Recipient() = %q", m.Recipient())
		}
	})

	t.Run("theAddressIsTrimmed", func(t *testing.T) {
		m, err := mailTestNew("  user@example.com  ", mailTestLocale, mailTestTemplateID, mailTestVariables())
		if err != nil {
			t.Fatal(err)
		}
		if m.Recipient() != "user@example.com" {
			t.Errorf("Recipient() = %q", m.Recipient())
		}
	})
}

func TestMailReplyTo(t *testing.T) {
	t.Run("nullStaysNullAndHasNoReplyTo (a mail starts with none)", func(t *testing.T) {
		m := mailTestMust(t)

		if m.ReplyTo() != "" || m.HasReplyTo() {
			t.Errorf("ReplyTo() = %q, HasReplyTo() = %v", m.ReplyTo(), m.HasReplyTo())
		}
	})

	t.Run("blankNormalisesToNull", func(t *testing.T) {
		for _, blank := range []string{"   ", ""} {
			m := mailTestMustReply(t, mailTestMust(t), blank)

			if m.ReplyTo() != "" || m.HasReplyTo() {
				t.Errorf("%q: ReplyTo() = %q, HasReplyTo() = %v", blank, m.ReplyTo(), m.HasReplyTo())
			}
		}
	})

	t.Run("a blank Reply-To clears one that was set", func(t *testing.T) {
		m := mailTestMustReply(t, mailTestMust(t), "reply@example.com")
		m = mailTestMustReply(t, m, "  ")

		if m.HasReplyTo() {
			t.Errorf("ReplyTo() = %q, want none", m.ReplyTo())
		}
	})

	t.Run("aValidReplyToIsKept", func(t *testing.T) {
		m := mailTestMustReply(t, mailTestMust(t), "reply@example.com")

		if m.ReplyTo() != "reply@example.com" || !m.HasReplyTo() {
			t.Errorf("ReplyTo() = %q, HasReplyTo() = %v", m.ReplyTo(), m.HasReplyTo())
		}
	})

	t.Run("a Reply-To is trimmed like any address", func(t *testing.T) {
		m := mailTestMustReply(t, mailTestMust(t), "  reply@example.com ")
		if m.ReplyTo() != "reply@example.com" {
			t.Errorf("ReplyTo() = %q", m.ReplyTo())
		}
	})

	t.Run("anInvalidReplyToIsRefused", func(t *testing.T) {
		_, err := mailTestMust(t).WithReplyTo("not-an-address")
		mailTestRefused(t, err, "replyTo", "not-an-address")
	})

	t.Run("a Reply-To carrying a line break is refused", func(t *testing.T) {
		_, err := mailTestMust(t).WithReplyTo("reply@example.com\r\nBcc: attacker@evil.com")
		mailTestRefused(t, err, "replyTo", "control characters")
	})

	t.Run("withReplyToReturnsACopyLeavingTheOriginalUntouched", func(t *testing.T) {
		original := mailTestMust(t)
		withReply := mailTestMustReply(t, original, "reply@example.com")

		if original.HasReplyTo() || original.ReplyTo() != "" {
			t.Errorf("the original now has Reply-To %q", original.ReplyTo())
		}
		if withReply.ReplyTo() != "reply@example.com" {
			t.Errorf("ReplyTo() = %q", withReply.ReplyTo())
		}
		if withReply.Recipient() != original.Recipient() {
			t.Error("recipient changed")
		}
		if withReply.Locale() != original.Locale() {
			t.Error("locale changed")
		}
		if withReply.TemplateID() != original.TemplateID() {
			t.Error("template id changed")
		}
		if !maps.Equal(withReply.Variables(), original.Variables()) {
			t.Error("variables changed")
		}
	})

	t.Run("a refused Reply-To leaves nothing half-built", func(t *testing.T) {
		original := mailTestMustReply(t, mailTestMust(t), "keep@example.com")
		if _, err := original.WithReplyTo("nope"); err == nil {
			t.Fatal("expected a refusal")
		}
		if original.ReplyTo() != "keep@example.com" {
			t.Errorf("the original lost its Reply-To: %q", original.ReplyTo())
		}
	})

	t.Run("ofYieldsANullReplyTo", func(t *testing.T) {
		m := mailTestMust(t)

		if m.ReplyTo() != "" || m.HasReplyTo() {
			t.Errorf("ReplyTo() = %q, HasReplyTo() = %v", m.ReplyTo(), m.HasReplyTo())
		}
	})
}

func TestMailAttachments(t *testing.T) {
	invoice := func(t *testing.T) mail.Attachment {
		t.Helper()
		a, err := mail.NewAttachment("invoice.pdf", "application/pdf", []byte("bytes"))
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	other := func(t *testing.T) mail.Attachment {
		t.Helper()
		a, err := mail.NewAttachment("other.pdf", "application/pdf", []byte("other"))
		if err != nil {
			t.Fatal(err)
		}
		return a
	}

	t.Run("the pre-attachment constructor still compiles and still sends none", func(t *testing.T) {
		m := mailTestMust(t)

		if len(m.Attachments()) != 0 || m.HasAttachments() {
			t.Errorf("Attachments() = %v, HasAttachments() = %v", m.Attachments(), m.HasAttachments())
		}
	})

	t.Run("ofCarriesNoAttachments", func(t *testing.T) {
		m, err := mail.NewMail(mailTestRecipient, mailTestLocale, mailTestTemplateID, mailTestVariables())
		if err != nil {
			t.Fatal(err)
		}
		if m.HasAttachments() {
			t.Error("HasAttachments() must be false")
		}
	})

	t.Run("withAttachmentsReturnsACopyLeavingTheOriginalUntouched", func(t *testing.T) {
		original := mailTestMust(t)

		withInvoice := original.WithAttachments([]mail.Attachment{invoice(t)})

		if original.HasAttachments() {
			t.Error("the original now has attachments")
		}
		mailTestSameAttachments(t, withInvoice.Attachments(), []mail.Attachment{invoice(t)})
		if !withInvoice.HasAttachments() {
			t.Error("HasAttachments() must be true")
		}
		if withInvoice.Recipient() != original.Recipient() {
			t.Error("recipient changed")
		}
		if withInvoice.ReplyTo() != original.ReplyTo() {
			t.Error("reply-to changed")
		}
	})

	t.Run("theListIsDefensivelyCopiedAndImmutable", func(t *testing.T) {
		source := []mail.Attachment{invoice(t)}
		m := mailTestMust(t).WithAttachments(source)

		source[0] = other(t)
		source = source[:0]
		_ = source

		mailTestSameAttachments(t, m.Attachments(), []mail.Attachment{invoice(t)})

		// Immutable: mutating the returned slice does not change the Mail.
		got := m.Attachments()
		got[0] = other(t)
		_ = append(got[:0], other(t), other(t))
		mailTestSameAttachments(t, m.Attachments(), []mail.Attachment{invoice(t)})
	})

	t.Run("nullAttachmentsIsRejected (a nil list is the Go null: it means none)", func(t *testing.T) {
		m := mailTestMust(t).WithAttachments([]mail.Attachment{invoice(t)}).WithAttachments(nil)

		if m.HasAttachments() || len(m.Attachments()) != 0 {
			t.Errorf("Attachments() = %v, want none", m.Attachments())
		}
	})

	t.Run("withAttachments replaces what the mail already carried", func(t *testing.T) {
		m := mailTestMust(t).
			WithAttachments([]mail.Attachment{invoice(t)}).
			WithAttachments([]mail.Attachment{other(t), invoice(t)})

		mailTestSameAttachments(t, m.Attachments(), []mail.Attachment{other(t), invoice(t)})
	})

	t.Run("withReplyToKeepsTheAttachments", func(t *testing.T) {
		m := mailTestMustReply(t,
			mailTestMust(t).WithAttachments([]mail.Attachment{invoice(t)}),
			"reply@example.com")

		mailTestSameAttachments(t, m.Attachments(), []mail.Attachment{invoice(t)})
	})
}

func TestMailSenderIdentity(t *testing.T) {
	sender := func(t *testing.T, email, name string) mail.Sender {
		t.Helper()
		s, err := mail.NewSender(email, name)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	t.Run("no sender means the transport's configured From applies, as every mail did before", func(t *testing.T) {
		m := mailTestMust(t)

		if s, ok := m.Sender(); ok || s != (mail.Sender{}) {
			t.Errorf("Sender() = %v, %v; want none", s, ok)
		}
		if m.HasSender() {
			t.Error("HasSender() must be false")
		}
	})

	t.Run("withSenderReturnsACopyLeavingTheOriginalUntouched", func(t *testing.T) {
		original := mailTestMust(t)
		s := sender(t, "org@example.com", "Org")

		sent := original.WithSender(s)

		if original.HasSender() {
			t.Error("the original now has a sender")
		}
		if got, ok := sent.Sender(); !ok || got != s {
			t.Errorf("Sender() = %v, %v; want %v", got, ok, s)
		}
		if !sent.HasSender() {
			t.Error("HasSender() must be true")
		}
		if sent.Recipient() != original.Recipient() {
			t.Error("recipient changed")
		}
	})

	t.Run("a sender does not change Reply-To — who a mail is from and where a reply goes are separate", func(t *testing.T) {
		m := mailTestMustReply(t, mailTestMust(t), "support@example.com").
			WithSender(sender(t, "org@example.com", ""))

		if m.ReplyTo() != "support@example.com" {
			t.Errorf("ReplyTo() = %q", m.ReplyTo())
		}
		if got, ok := m.Sender(); !ok || got.Email() != "org@example.com" {
			t.Errorf("Sender() = %v, %v", got, ok)
		}
	})

	t.Run("withReplyTo keeps the sender", func(t *testing.T) {
		s := sender(t, "org@example.com", "Org")
		m := mailTestMustReply(t, mailTestMust(t).WithSender(s), "support@example.com")

		if got, ok := m.Sender(); !ok || got != s {
			t.Errorf("Sender() = %v, %v; want %v", got, ok, s)
		}
	})

	t.Run("withAttachmentsKeepsTheSender", func(t *testing.T) {
		s := sender(t, "org@example.com", "")
		attachment, err := mail.NewAttachment("f.pdf", "application/pdf", []byte("x"))
		if err != nil {
			t.Fatal(err)
		}

		m := mailTestMust(t).WithSender(s).WithAttachments([]mail.Attachment{attachment})

		if got, ok := m.Sender(); !ok || got != s {
			t.Errorf("Sender() = %v, %v; want %v", got, ok, s)
		}
	})
}

func TestMailString(t *testing.T) {
	t.Run("the log line names the request and shows attachments by size, never by content", func(t *testing.T) {
		attachment, err := mail.NewAttachment("invoice.pdf", "application/pdf", []byte("SECRET"))
		if err != nil {
			t.Fatal(err)
		}
		s, err := mail.NewSender("org@example.com", "Org")
		if err != nil {
			t.Fatal(err)
		}
		m := mailTestMustReply(t, mailTestMust(t), "reply@example.com").
			WithAttachments([]mail.Attachment{attachment}).
			WithSender(s)

		got := m.String()

		for _, want := range []string{
			mailTestRecipient, mailTestLocale, mailTestTemplateID, "reply@example.com",
			"invoice.pdf", "6 bytes", "Org", "org@example.com",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("String() = %q, missing %q", got, want)
			}
		}
		if strings.Contains(got, "SECRET") {
			t.Errorf("String() = %q leaks the attachment", got)
		}
	})

	t.Run("a plain mail has no sender in its log line", func(t *testing.T) {
		if got := mailTestMust(t).String(); strings.Contains(got, "sender=") {
			t.Errorf("String() = %q", got)
		}
	})
}

// TestMailLanguageTag exercises the BCP 47 grammar behind Mail.Locale: the cases that the Java
// tests do not spell out and that the shared fixture only touches.
func TestMailLanguageTag(t *testing.T) {
	accepted := []struct{ name, input, want string }{
		{"language only, lower-cased", "FR", "fr"},
		{"a three-letter language", "FIL", "fil"},
		{"a four-letter language", "abcd", "abcd"},
		{"an eight-letter language", "ABCDEFGH", "abcdefgh"},
		{"script in title case", "sr-LATN", "sr-Latn"},
		{"script and region case", "zh-hant-tw", "zh-Hant-TW"},
		{"script and region case, upper-case input", "ZH-HANS-CN", "zh-Hans-CN"},
		{"region in upper case", "pt-br", "pt-BR"},
		{"numeric region", "en-001", "en-001"},
		{"one extlang", "zh-yue", "zh-yue"},
		{"extlang then script and region", "ZH-CMN-HANS-CN", "zh-cmn-Hans-CN"},
		{"two extlangs", "zh-cmn-yue", "zh-cmn-yue"},
		{"three extlangs", "zh-aaa-bbb-ccc", "zh-aaa-bbb-ccc"},
		{"a variant", "sl-ROZAJ", "sl-rozaj"},
		{"two variants", "sl-rozaj-biske", "sl-rozaj-biske"},
		{"a digit-led four-character variant", "de-1996", "de-1996"},
		{"region then variant", "DE-de-1996", "de-DE-1996"},
		{"an extension", "en-US-u-ca-gregory", "en-US-u-ca-gregory"},
		{"extension case", "EN-us-U-CA-Gregory", "en-US-u-ca-gregory"},
		{"extensions are written in singleton order", "en-u-ca-buddhist-t-fr", "en-t-fr-u-ca-buddhist"},
		{"an extension with a digit singleton", "en-9-abc", "en-9-abc"},
		{"private use", "en-x-private", "en-x-private"},
		{"private use case", "EN-X-PRIVATE", "en-x-private"},
		{"private use subtags may be a single character", "en-US-x-a-b", "en-US-x-a-b"},
		{"private use after an extension", "en-US-a-bbb-x-priv", "en-US-a-bbb-x-priv"},
		{"private use after the language", "en-x-1", "en-x-1"},
		{"a long extension", "en-a-bb-cccc-dddddddd", "en-a-bb-cccc-dddddddd"},
	}
	for _, tc := range accepted {
		t.Run("accepts "+tc.name, func(t *testing.T) {
			m, err := mail.NewMail(mailTestRecipient, tc.input, mailTestTemplateID, nil)
			if err != nil {
				t.Fatalf("%q: %v", tc.input, err)
			}
			if m.Locale() != tc.want {
				t.Errorf("Locale() = %q, want %q", m.Locale(), tc.want)
			}
		})
	}

	refused := []struct{ name, input string }{
		{"a one-letter language", "m"},
		{"a nine-letter language", "abcdefghi"},
		{"a digit in the language", "e1"},
		{"a leading private use", "x-private"},
		{"a leading hyphen", "-en"},
		{"a trailing hyphen", "en-"},
		{"an empty subtag", "en--US"},
		{"a four-extlang run", "zh-aaa-bbb-ccc-ddd"},
		{"an extlang after a long language", "abcde-fgh"},
		{"a script twice", "en-Latn-Latn"},
		{"a region twice", "en-US-GB"},
		{"a one-letter region", "en-U"},
		{"a region with a digit", "en-U1"},
		{"a four-character non-variant", "en-Lat1"},
		{"a duplicate singleton", "en-a-bbb-a-ccc"},
		{"a duplicate singleton in another case", "en-a-bbb-A-ccc"},
		{"a duplicate u extension", "en-u-ca-gregory-u-nu-latn"},
		{"a singleton with nothing after it", "en-a"},
		{"a singleton with a one-character subtag", "en-a-b"},
		{"a singleton with an empty subtag", "en-u-"},
		{"an extension subtag that is too long", "en-a-123456789"},
		{"private use with nothing after it", "en-x"},
		{"private use with an empty subtag", "en-x-"},
		{"private use subtag that is too long", "en-x-123456789"},
		{"a subtag after private use that is not alphanumeric", "en-x-a_b"},
		{"a non-ASCII letter", "mk-Ж"},
		{"a non-ASCII language", "жж"},
		{"a space inside", "en US"},
		{"an underscore", "mk_MK"},
	}
	for _, tc := range refused {
		t.Run("refuses "+tc.name, func(t *testing.T) {
			_, err := mail.NewMail(mailTestRecipient, tc.input, mailTestTemplateID, nil)
			mailTestRefused(t, err, "locale", "")
		})
	}
}
