package smtp_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	netmail "net/mail"
	"net/textproto"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
	"github.com/blagojsk/mail/golang/mail/smtp"
)

const (
	templateID   = "welcome"
	locale       = "en"
	authUser     = "smtpuser"
	authPassword = "smtppass"
)

func template(t testing.TB, subject, body string) mail.MailTemplate {
	t.Helper()
	return mailtest.Template(t, subject, body)
}

func rendererFor(t testing.TB, tmpl mail.MailTemplate) *mail.TemplateRenderer {
	t.Helper()
	return mailtest.RendererFor(t, templateID, locale, tmpl)
}

func mailTo(t testing.TB, recipient string) mail.Mail {
	t.Helper()
	return mailtest.MailTo(t, recipient, templateID, locale, nil)
}

// serverConfig is a config for server, from fromAddress, with the options on top.
func serverConfig(t testing.TB, server *testServer, options ...smtp.Option) smtp.Config {
	t.Helper()
	return newConfig(t, server.Host, server.Port, fromAddress, options...)
}

// trusting makes the client trust the server's self-signed certificate.
func trusting(server *testServer) smtp.Option {
	return smtp.WithTLSConfig(&tls.Config{RootCAs: server.Pool})
}

func newMailer(t testing.TB, cfg smtp.Config, tmpl mail.MailTemplate) *smtp.Mailer {
	t.Helper()
	mailer, err := smtp.NewMailer(cfg, rendererFor(t, tmpl))
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}
	return mailer
}

// send sends and fails the test on an error.
func send(t *testing.T, mailer *smtp.Mailer, m mail.Mail) {
	t.Helper()
	if err := mailer.Send(context.Background(), m); err != nil {
		t.Fatalf("Send: %v", err)
	}
}

// requireTransportError fails unless err is the kind Send returns for an SMTP failure, and returns it.
func requireTransportError(t *testing.T, err error) *mail.TransportError {
	t.Helper()
	if !errors.Is(err, mail.ErrTransport) || !errors.Is(err, mail.ErrMail) {
		t.Fatalf("error = %v (%T), want a transport error", err, err)
	}
	if errors.Is(err, mail.ErrTemplateNotFound) || errors.Is(err, mail.ErrTemplateRendering) || errors.Is(err, mail.ErrInvalid) {
		t.Fatalf("error = %v matches more than ErrTransport", err)
	}
	var transport *mail.TransportError
	if !errors.As(err, &transport) {
		t.Fatalf("error %v is not a *mail.TransportError", err)
	}
	if code, ok := transport.StatusCode(); ok {
		t.Fatalf("an SMTP failure carries no HTTP status, got %d", code)
	}
	if errors.Unwrap(err) == nil {
		t.Fatalf("a transport error from SMTP must carry its cause: %v", err)
	}
	return transport
}

// canonical is text as it travels: every line break CRLF.
func canonical(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.ReplaceAll(text, "\n", "\r\n")
}

// requireBody fails unless the decoded body of e is want. For the body of a whole (not multipart)
// message sent as 7bit or quoted-printable, SMTP's own framing ends the last line, so a body that did
// not end with a line break arrives with exactly one: topLevel says so.
func requireBody(t *testing.T, e *entity, want string, topLevel bool) {
	t.Helper()
	want = canonical(want)
	if topLevel && (e.encoding() == "7bit" || e.encoding() == "quoted-printable") && !strings.HasSuffix(want, "\r\n") {
		want += "\r\n"
	}
	if got := e.text(t); got != want {
		t.Fatalf("body = %q, want %q (encoding %s)", got, want, e.encoding())
	}
}

func TestSendsAPlainMessageWithFromToSubjectAndBody(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hello", "Welcome aboard."))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	got := server.Only(t)
	if got.MailFrom != "from@example.com" {
		t.Errorf("envelope sender = %q, want from@example.com", got.MailFrom)
	}
	if len(got.Recipients) != 1 || got.Recipients[0] != "recipient@example.com" {
		t.Errorf("envelope recipients = %q", got.Recipients)
	}
	if got.TLS || got.AuthIdentity != "" {
		t.Errorf("TLS, AuthIdentity = %v, %q, want a clear, unauthenticated session", got.TLS, got.AuthIdentity)
	}
	requireCleanWire(t, got.Data)
	message := parseMessage(t, got.Data)
	if from := addresses(t, message, "From"); len(from) != 1 || from[0].Address != "from@example.com" {
		t.Errorf("From = %v", from)
	}
	if to := addresses(t, message, "To"); len(to) != 1 || to[0].Address != "recipient@example.com" {
		t.Errorf("To = %v", to)
	}
	if subject := decodeHeader(t, message.header.Get("Subject")); subject != "Hello" {
		t.Errorf("Subject = %q", subject)
	}
	if message.header.Get("MIME-Version") != "1.0" {
		t.Errorf("MIME-Version = %q", message.header.Get("MIME-Version"))
	}
	message.requireText(t, "plain")
	requireBody(t, message, "Welcome aboard.", true)
}

func TestTheMessageCarriesADateAndAUniqueMessageIDInTheDomainOfFrom(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))
	send(t, mailer, mailTo(t, "recipient@example.com"))

	deliveries := server.Deliveries()
	if len(deliveries) != 2 {
		t.Fatalf("received %d messages, want 2", len(deliveries))
	}
	ids := map[string]bool{}
	for _, d := range deliveries {
		message := parseMessage(t, d.Data)
		id := message.header.Get("Message-ID")
		if !strings.HasPrefix(id, "<") || !strings.HasSuffix(id, "@example.com>") {
			t.Errorf("Message-ID = %q, want <unique@example.com>", id)
		}
		ids[id] = true
		date, err := netmail.ParseDate(message.header.Get("Date"))
		if err != nil {
			t.Fatalf("Date %q does not parse: %v", message.header.Get("Date"), err)
		}
		if delta := time.Since(date); delta < -time.Minute || delta > time.Minute {
			t.Errorf("Date = %s, not within a minute of now", date)
		}
	}
	if len(ids) != 2 {
		t.Errorf("the two messages share a Message-ID: %v", ids)
	}
}

func TestACyrillicSubjectAndBodyRoundTripCorrectly(t *testing.T) {
	subject := "Добредојде во Acme"
	body := "Ви благодариме што се регистриравте. Ова е порака на кирилица."
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, subject, body))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	got := server.Only(t)
	requireCleanWire(t, got.Data) // the Cyrillic travelled as encoded words and base64, never as raw bytes
	message := parseMessage(t, got.Data)
	rawSubject := message.header.Get("Subject")
	if !strings.HasPrefix(rawSubject, "=?UTF-8?") {
		t.Errorf("raw Subject = %q, want an RFC 2047 encoded word", rawSubject)
	}
	if decodeHeader(t, rawSubject) != subject {
		t.Errorf("decoded Subject = %q, want %q", decodeHeader(t, rawSubject), subject)
	}
	message.requireText(t, "plain")
	if message.encoding() != "base64" {
		t.Errorf("Content-Transfer-Encoding = %q, want base64 for Cyrillic text", message.encoding())
	}
	requireBody(t, message, body, true)
}

func TestATextOnlyTemplateIsStillASingleTextPlainPartNotAMultipartOfOne(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	message := parseMessage(t, server.Only(t).Data)
	if len(message.parts) != 0 {
		t.Fatalf("the message has %d parts, want none", len(message.parts))
	}
	message.requireText(t, "plain")
	if message.encoding() != "7bit" {
		t.Errorf("Content-Transfer-Encoding = %q, want 7bit", message.encoding())
	}
}

func TestAnHTMLAlternativeIsSentAsMultipartAlternativeWithTheTextPartFirst(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server),
		mailtest.HTMLTemplate(t, "Hi", "Plain body", "<p>Rich {{who}}</p>"))

	send(t, mailer, mailtest.Mail(t, templateID, locale, map[string]string{"who": "<b>body</b>"}))

	message := parseMessage(t, server.Only(t).Data)
	message.requireParts(t, "multipart/alternative", 2)
	text, html := message.parts[0], message.parts[1]
	text.requireText(t, "plain")
	requireBody(t, text, "Plain body", false)
	html.requireText(t, "html")
	// The value is escaped; the template's own markup is not.
	requireBody(t, html, "<p>Rich &lt;b&gt;body&lt;/b&gt;</p>", false)
}

func TestAnAttachmentWrapsTheTextBodyInMultipartMixedBodyFirstThenTheFile(t *testing.T) {
	pdf := []byte("%PDF-1.7 body")
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Plain body"))

	send(t, mailer, mailTo(t, "recipient@example.com").
		WithAttachments([]mail.Attachment{mailtest.Attachment(t, "invoice.pdf", "application/pdf", pdf)}))

	message := parseMessage(t, server.Only(t).Data)
	message.requireParts(t, "multipart/mixed", 2)
	body := message.parts[0]
	body.requireText(t, "plain")
	requireBody(t, body, "Plain body", false)

	attached := message.parts[1]
	if attached.mediaType != "application/pdf" {
		t.Errorf("attachment media type = %q", attached.mediaType)
	}
	disposition, params, err := mime.ParseMediaType(attached.header.Get("Content-Disposition"))
	if err != nil || disposition != "attachment" || params["filename"] != "invoice.pdf" {
		t.Errorf("Content-Disposition = %q (%v), want attachment with filename invoice.pdf", attached.header.Get("Content-Disposition"), err)
	}
	if attached.params["name"] != "invoice.pdf" {
		t.Errorf("Content-Type name = %q, want invoice.pdf", attached.params["name"])
	}
	if got := attached.header.Get("Content-Transfer-Encoding"); got != "base64" {
		t.Errorf("Content-Transfer-Encoding = %q, want base64", got)
	}
	// Decoded, not as it travelled: the proof that the bytes arrive identical to the ones attached.
	if got := attached.decoded(t); !bytes.Equal(got, pdf) {
		t.Errorf("attachment bytes = %q, want %q", got, pdf)
	}
}

func TestWithAnHTMLBodyTooTheAlternativeIsNestedInsideTheMixedPartRatherThanFlattenedBesideTheFile(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server),
		mailtest.HTMLTemplate(t, "Hi", "Plain body", "<p>Rich body</p>"))

	send(t, mailer, mailTo(t, "recipient@example.com").WithAttachments([]mail.Attachment{
		mailtest.Attachment(t, "invoice.pdf", "application/pdf", []byte{1, 2, 3}),
	}))

	message := parseMessage(t, server.Only(t).Data)
	message.requireParts(t, "multipart/mixed", 2)
	alternative := message.parts[0]
	alternative.requireParts(t, "multipart/alternative", 2)
	alternative.parts[0].requireText(t, "plain")
	alternative.parts[1].requireText(t, "html")
	requireBody(t, alternative.parts[0], "Plain body", false)
	requireBody(t, alternative.parts[1], "<p>Rich body</p>", false)
	if _, params, _ := mime.ParseMediaType(message.parts[1].header.Get("Content-Disposition")); params["filename"] != "invoice.pdf" {
		t.Errorf("second part is not invoice.pdf: %q", message.parts[1].header.Get("Content-Disposition"))
	}
	if got := message.parts[1].decoded(t); !bytes.Equal(got, []byte{1, 2, 3}) {
		t.Errorf("attachment bytes = %v", got)
	}
}

func TestTwoAttachmentsArriveInOrderAfterTheBody(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com").WithAttachments([]mail.Attachment{
		mailtest.Attachment(t, "one.pdf", "application/pdf", []byte{1}),
		mailtest.Attachment(t, "two.csv", "text/csv", []byte{2}),
	}))

	message := parseMessage(t, server.Only(t).Data)
	message.requireParts(t, "multipart/mixed", 3)
	message.parts[0].requireText(t, "plain")
	for i, want := range []struct {
		name, mediaType string
		content         byte
	}{{"one.pdf", "application/pdf", 1}, {"two.csv", "text/csv", 2}} {
		part := message.parts[i+1]
		_, params, err := mime.ParseMediaType(part.header.Get("Content-Disposition"))
		if err != nil || params["filename"] != want.name {
			t.Errorf("part %d filename = %q (%v), want %q", i+1, params["filename"], err, want.name)
		}
		if part.mediaType != want.mediaType {
			t.Errorf("part %d media type = %q, want %q", i+1, part.mediaType, want.mediaType)
		}
		if got := part.decoded(t); !bytes.Equal(got, []byte{want.content}) {
			t.Errorf("part %d bytes = %v", i+1, got)
		}
	}
}

func TestAMailsOwnSenderBecomesTheFromHeaderNameAndAddressBoth(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com").
		WithSender(mailtest.Sender(t, "org@example.com", "Org d.o.o.")))

	got := server.Only(t)
	from := addresses(t, parseMessage(t, got.Data), "From")
	if len(from) != 1 || from[0].Address != "org@example.com" || from[0].Name != "Org d.o.o." {
		t.Errorf("From = %v, want Org d.o.o. <org@example.com>", from)
	}
	// Who the mail says it is from is the header; where a failure goes is the envelope, and that
	// stays the relay's own address.
	if got.MailFrom != "from@example.com" {
		t.Errorf("envelope sender = %q, want the config's from@example.com", got.MailFrom)
	}
}

func TestASenderWithoutANameIsTheAddressAlone(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com").WithSender(mailtest.Sender(t, "org@example.com", "")))

	data := server.Only(t).Data
	if !strings.Contains(rawHeaderBlock(data), "\r\nFrom: org@example.com\r\n") && !strings.HasPrefix(string(data), "From: org@example.com\r\n") {
		t.Errorf("the From line is not the bare address:\n%s", rawHeaderBlock(data))
	}
	from := addresses(t, parseMessage(t, data), "From")
	if len(from) != 1 || from[0].Address != "org@example.com" || from[0].Name != "" {
		t.Errorf("From = %v", from)
	}
}

func TestANonASCIIDisplayNameTravelsAsAnRFC2047EncodedWordAndDecodesBack(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com").
		WithSender(mailtest.Sender(t, "org@example.com", "Акме ДОО")))

	data := server.Only(t).Data
	requireCleanWire(t, data)
	message := parseMessage(t, data)
	if !strings.Contains(message.header.Get("From"), "=?UTF-8?") {
		t.Errorf("raw From = %q, want an RFC 2047 encoded word", message.header.Get("From"))
	}
	from := addresses(t, message, "From")
	if len(from) != 1 || from[0].Name != "Акме ДОО" || from[0].Address != "org@example.com" {
		t.Errorf("From = %v, want Акме ДОО <org@example.com>", from)
	}
}

func TestWithoutASenderTheConfigsFromStands(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	got := server.Only(t)
	from := addresses(t, parseMessage(t, got.Data), "From")
	if len(from) != 1 || from[0].Address != "from@example.com" {
		t.Errorf("From = %v", from)
	}
	if got.MailFrom != "from@example.com" {
		t.Errorf("envelope sender = %q", got.MailFrom)
	}
}

func TestAConfiguredFromWithADisplayNameKeepsTheNameInTheHeaderAndTheBareAddressInTheEnvelope(t *testing.T) {
	server := newServer(t)
	cfg := newConfig(t, server.Host, server.Port, "Акме <noreply@acme.example>")
	mailer := newMailer(t, cfg, template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	got := server.Only(t)
	if got.MailFrom != "noreply@acme.example" {
		t.Errorf("envelope sender = %q, want the bare address", got.MailFrom)
	}
	message := parseMessage(t, got.Data)
	from := addresses(t, message, "From")
	if len(from) != 1 || from[0].Name != "Акме" || from[0].Address != "noreply@acme.example" {
		t.Errorf("From = %v", from)
	}
	if id := message.header.Get("Message-ID"); !strings.HasSuffix(id, "@acme.example>") {
		t.Errorf("Message-ID = %q, want the domain of the configured From", id)
	}
}

func TestASenderDoesNotBecomeTheReplyToAndTheConfigsOwnStillApplies(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server, smtp.WithReplyTo("configreply@example.com")), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com").WithSender(mailtest.Sender(t, "org@example.com", "")))

	replyTo := addresses(t, parseMessage(t, server.Only(t).Data), "Reply-To")
	if len(replyTo) != 1 || replyTo[0].Address != "configreply@example.com" {
		t.Errorf("Reply-To = %v, want configreply@example.com", replyTo)
	}
}

func TestTheConfigsReplyToAppearsAsAReplyToHeader(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server, smtp.WithReplyTo("configreply@example.com")), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	replyTo := addresses(t, parseMessage(t, server.Only(t).Data), "Reply-To")
	if len(replyTo) != 1 || replyTo[0].Address != "configreply@example.com" {
		t.Errorf("Reply-To = %v, want configreply@example.com", replyTo)
	}
}

func TestAMailsReplyToOverridesTheConfigsReplyTo(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server, smtp.WithReplyTo("configreply@example.com")), template(t, "Hi", "Body"))

	send(t, mailer, mailtest.WithReplyTo(t, mailTo(t, "recipient@example.com"), "mailreply@example.com"))

	message := parseMessage(t, server.Only(t).Data)
	replyTo := addresses(t, message, "Reply-To")
	if len(replyTo) != 1 || replyTo[0].Address != "mailreply@example.com" {
		t.Errorf("Reply-To = %v, want mailreply@example.com", replyTo)
	}
	if got := message.header["Reply-To"]; len(got) != 1 {
		t.Errorf("%d Reply-To headers, want exactly one", len(got))
	}
}

func TestWithNoReplyToAnywhereThereIsNoReplyToHeader(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	data := server.Only(t).Data
	if parseMessage(t, data).hasHeader("Reply-To") {
		t.Errorf("a Reply-To header was written although none was configured:\n%s", rawHeaderBlock(data))
	}
	if strings.Contains(strings.ToLower(string(data)), "reply-to") {
		t.Errorf("the string reply-to appears in the message:\n%s", rawHeaderBlock(data))
	}
}

func TestAuthenticationSucceedsWithMatchingCredentials(t *testing.T) {
	server := newServer(t, withAuth(authUser, authPassword))
	mailer := newMailer(t, serverConfig(t, server, smtp.WithCredentials(authUser, authPassword)), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	got := server.Only(t)
	if got.AuthIdentity != authUser {
		t.Errorf("AuthIdentity = %q, want %q", got.AuthIdentity, authUser)
	}
	if subject := subjectOf(t, got.Data); subject != "Hi" {
		t.Errorf("Subject = %q", subject)
	}
}

func TestAuthenticationFailsWithWrongCredentials(t *testing.T) {
	server := newServer(t, withAuth(authUser, authPassword))
	mailer := newMailer(t, serverConfig(t, server, smtp.WithCredentials(authUser, "not-the-password")), template(t, "Hi", "Body"))

	err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	requireTransportError(t, err)
	var protocol *textproto.Error
	if !errors.As(err, &protocol) || protocol.Code != 535 {
		t.Errorf("cause = %v, want the server's 535 authentication failure", errors.Unwrap(err))
	}
	if strings.Contains(err.Error(), "not-the-password") || strings.Contains(errors.Unwrap(err).Error(), "not-the-password") {
		t.Errorf("the error leaks the password: %v / %v", err, errors.Unwrap(err))
	}
	server.RequireNone(t)
}

func TestTheMechanismIsChosenFromWhatTheServerAdvertisesLoginPreferredThenPlain(t *testing.T) {
	cases := []struct {
		name       string
		mechanisms []string
		want       string
	}{
		{"both offered", []string{"PLAIN", "LOGIN"}, "LOGIN"},
		{"both offered in the other order", []string{"LOGIN", "PLAIN"}, "LOGIN"},
		{"only LOGIN", []string{"LOGIN"}, "LOGIN"},
		{"only PLAIN", []string{"PLAIN"}, "PLAIN"},
		{"others are ignored", []string{"CRAM-MD5", "PLAIN"}, "PLAIN"},
	}
	// A password that is not plain ASCII and has the characters each mechanism has to carry.
	const password = "пасвòрд:with colon and space"
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			server := newServer(t, withAuth("user@example.com", password), withMechanisms(c.mechanisms...))
			mailer := newMailer(t, serverConfig(t, server, smtp.WithCredentials("user@example.com", password)), template(t, "Hi", "Body"))

			send(t, mailer, mailTo(t, "recipient@example.com"))

			got := server.Only(t)
			if got.AuthMechanism != c.want || got.AuthIdentity != "user@example.com" {
				t.Errorf("AuthMechanism, AuthIdentity = %q, %q, want %q, user@example.com", got.AuthMechanism, got.AuthIdentity, c.want)
			}
		})
	}
}

func TestAServerOfferingNoMechanismWeSpeakIsRefusedWithoutSendingAnything(t *testing.T) {
	server := newServer(t, withAuth(authUser, authPassword), withMechanisms("CRAM-MD5"))
	mailer := newMailer(t, serverConfig(t, server, smtp.WithCredentials(authUser, authPassword)), template(t, "Hi", "Body"))

	err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	requireTransportError(t, err)
	if cause := errors.Unwrap(err).Error(); !strings.Contains(cause, "CRAM-MD5") || !strings.Contains(cause, "LOGIN and PLAIN") {
		t.Errorf("cause = %q, want it to name what the server offers and what is supported", cause)
	}
	if server.AuthAttempts() != 0 {
		t.Errorf("%d AUTH commands were sent, want none", server.AuthAttempts())
	}
	server.RequireNone(t)
}

func TestCredentialsAgainstAServerThatOffersNoAuthFailTheSendOutright(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server, smtp.WithCredentials(authUser, authPassword)), template(t, "Hi", "Body"))

	err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	requireTransportError(t, err)
	if cause := errors.Unwrap(err).Error(); !strings.Contains(cause, "AUTH") {
		t.Errorf("cause = %q, want it to say AUTH is not offered", cause)
	}
	if strings.Contains(err.Error(), authPassword) || strings.Contains(errors.Unwrap(err).Error(), authPassword) {
		t.Errorf("the error leaks the password")
	}
	server.RequireNone(t)
}

func TestAServerThatRequiresAuthenticationRefusesAMailerWithoutCredentials(t *testing.T) {
	server := newServer(t, withAuth(authUser, authPassword), withRequiredAuth())
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	requireTransportError(t, err)
	var protocol *textproto.Error
	if !errors.As(err, &protocol) || protocol.Code != 502 {
		t.Errorf("cause = %v, want the server's 502 'authenticate first'", errors.Unwrap(err))
	}
	server.RequireNone(t)
}

func TestSendingToAnUnreachableServerIsATransportErrorWithACauseAndNeverTheOutput(t *testing.T) {
	cfg := newConfig(t, "127.0.0.1", closedPort(t), fromAddress,
		smtp.WithCredentials("someuser", "very-secret-password"), smtp.WithTimeout(500*time.Millisecond))
	mailer := newMailer(t, cfg, template(t, "Hi", "Body"))

	err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	transport := requireTransportError(t, err)
	if strings.Contains(transport.Error(), "very-secret-password") || strings.Contains(errors.Unwrap(err).Error(), "very-secret-password") {
		t.Errorf("the error leaks the password: %v / %v", transport, errors.Unwrap(err))
	}
	if !strings.Contains(transport.Error(), "recipient@example.com") || !strings.Contains(transport.Error(), fmt.Sprint(cfg.Port())) {
		t.Errorf("message %q should say who it was for and where it was going", transport.Error())
	}
}

func TestATemplateFailurePreventsAnyConnectionAttempt(t *testing.T) {
	server := newServer(t)
	mailer, err := smtp.NewMailer(serverConfig(t, server), mailtest.Renderer(t, mailtest.Empty()))
	if err != nil {
		t.Fatalf("NewMailer: %v", err)
	}

	err = mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	var notFound *mail.TemplateNotFoundError
	if !errors.As(err, &notFound) || !errors.Is(err, mail.ErrTemplateNotFound) {
		t.Fatalf("error = %v, want a TemplateNotFoundError", err)
	}
	if errors.Is(err, mail.ErrTransport) {
		t.Errorf("a template failure must not look like a transport failure: %v", err)
	}
	server.RequireNoConnections(t)
	server.RequireNone(t)
}

func TestAMissingVariableOrALineBreakInTheRenderedSubjectNeverOpensAConnection(t *testing.T) {
	cases := map[string]struct {
		template mail.MailTemplate
		vars     map[string]string
	}{
		"no variable":               {template(t, "Hello {{name}}", "Body"), nil},
		"line break in the subject": {template(t, "Hello {{name}}", "Body"), map[string]string{"name": "x\r\nBcc: victim@example.com"}},
		"bare LF in the subject":    {template(t, "Hello {{name}}", "Body"), map[string]string{"name": "x\nBcc: victim@example.com"}},
		"bare CR in the subject":    {template(t, "Hello {{name}}", "Body"), map[string]string{"name": "x\rBcc: victim@example.com"}},
		"no variable in the body":   {template(t, "Hello", "Body {{name}}"), nil},
		"no variable in the html":   {mailtest.HTMLTemplate(t, "Hello", "Body", "<p>{{name}}</p>"), nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			server := newServer(t)
			mailer := newMailer(t, serverConfig(t, server), c.template)

			err := mailer.Send(context.Background(), mailtest.Mail(t, templateID, locale, c.vars))

			if !errors.Is(err, mail.ErrTemplateRendering) {
				t.Fatalf("error = %v, want a TemplateRenderingError", err)
			}
			if errors.Is(err, mail.ErrTransport) {
				t.Errorf("a rendering failure must not look like a transport failure: %v", err)
			}
			server.RequireNoConnections(t)
		})
	}
}

func TestStartTLSWithoutStartTLSRequiredIsOpportunisticAServerOfferingNoSTARTTLSIsStillSpokenTo(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server, smtp.WithStartTLS(true)), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	got := server.Only(t)
	if got.TLS {
		t.Error("the message arrived over TLS from a server that offers none")
	}
	if subjectOf(t, got.Data) != "Hi" {
		t.Errorf("Subject = %q", subjectOf(t, got.Data))
	}
}

func TestStartTLSRequiredAgainstThatSameServerRefusesToSendRatherThanFallBackToPlaintext(t *testing.T) {
	server := newServer(t, withAuth(authUser, authPassword))
	mailer := newMailer(t, serverConfig(t, server,
		smtp.WithStartTLSRequired(true), smtp.WithCredentials(authUser, authPassword)), template(t, "Hi", "Body"))

	err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	requireTransportError(t, err)
	// The reason, not just the refusal: without this the test would also pass if the send had failed
	// for some unrelated reason and proved nothing about the flag.
	if cause := errors.Unwrap(err).Error(); !strings.Contains(cause, "STARTTLS") {
		t.Errorf("cause = %q, want it to name STARTTLS", cause)
	}
	// And the password, which this very server would have accepted in the clear, was never offered.
	if server.AuthAttempts() != 0 {
		t.Errorf("%d AUTH commands were sent over the clear connection, want none", server.AuthAttempts())
	}
	server.RequireNone(t)
}

// --- STARTTLS against a server that offers it (Go-only: GreenMail's plain server could not) -----

func TestSTARTTLSUpgradesTheConnectionBeforeAuthenticatingAndDelivers(t *testing.T) {
	server := newServer(t, withSTARTTLS(), withAuth(authUser, authPassword))
	mailer := newMailer(t, serverConfig(t, server, trusting(server),
		smtp.WithCredentials(authUser, authPassword), smtp.WithStartTLSRequired(true)), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	got := server.Only(t)
	if !got.TLS {
		t.Error("the message did not arrive over TLS")
	}
	// The server only advertises AUTH inside TLS, so authenticating at all proves the order; this
	// records it from the server's side.
	if got.AuthIdentity != authUser || !got.AuthOverTLS {
		t.Errorf("AuthIdentity, AuthOverTLS = %q, %v, want %q over TLS", got.AuthIdentity, got.AuthOverTLS, authUser)
	}
	if got.MailFrom != "from@example.com" || len(got.Recipients) != 1 {
		t.Errorf("envelope = %q -> %q", got.MailFrom, got.Recipients)
	}
}

func TestSTARTTLSIsUsedByDefaultWhenOfferedEvenWithoutRequiringIt(t *testing.T) {
	server := newServer(t, withSTARTTLS())
	mailer := newMailer(t, serverConfig(t, server, trusting(server)), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	if !server.Only(t).TLS {
		t.Error("the message did not arrive over TLS although STARTTLS was offered and enabled")
	}
}

func TestStartTLSRequiredSucceedsAgainstAServerThatOffersIt(t *testing.T) {
	server := newServer(t, withSTARTTLS())
	mailer := newMailer(t, serverConfig(t, server, trusting(server), smtp.WithStartTLSRequired(true)), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	if !server.Only(t).TLS {
		t.Error("the message did not arrive over TLS")
	}
}

func TestWithStartTLSDisabledTheConnectionIsNeverUpgradedEvenWhenTheServerOffersIt(t *testing.T) {
	server := newServer(t, withSTARTTLS())
	mailer := newMailer(t, serverConfig(t, server, trusting(server), smtp.WithStartTLS(false)), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	if server.Only(t).TLS {
		t.Error("the connection was upgraded although STARTTLS is disabled")
	}
}

func TestWithStartTLSDisabledCredentialsAreNotSentToAServerThatOnlyOffersAuthInsideTLS(t *testing.T) {
	server := newServer(t, withSTARTTLS(), withAuth(authUser, authPassword))
	mailer := newMailer(t, serverConfig(t, server, trusting(server),
		smtp.WithStartTLS(false), smtp.WithCredentials(authUser, authPassword)), template(t, "Hi", "Body"))

	err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	requireTransportError(t, err)
	if server.AuthAttempts() != 0 {
		t.Errorf("%d AUTH commands reached the server", server.AuthAttempts())
	}
	server.RequireNone(t)
}

func TestWithoutATLSConfigTheSystemRootsApplyAndASelfSignedServerIsRefusedBeforeAnyCredentials(t *testing.T) {
	server := newServer(t, withSTARTTLS(), withInsecureAuth(), withAuth(authUser, authPassword))
	mailer := newMailer(t, serverConfig(t, server, smtp.WithCredentials(authUser, authPassword)), template(t, "Hi", "Body"))

	err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	requireTransportError(t, err)
	var verification *tls.CertificateVerificationError
	if !errors.As(err, &verification) {
		t.Errorf("cause = %v, want a certificate verification failure", errors.Unwrap(err))
	}
	if server.AuthAttempts() != 0 {
		t.Errorf("%d AUTH commands were sent although the certificate was not trusted", server.AuthAttempts())
	}
	server.RequireNone(t)
}

func TestWithTLSConfigNilBehavesLikeNoTLSConfigAtAll(t *testing.T) {
	server := newServer(t, withSTARTTLS())
	mailer := newMailer(t, serverConfig(t, server, smtp.WithTLSConfig(nil)), template(t, "Hi", "Body"))

	err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	var verification *tls.CertificateVerificationError
	if !errors.As(err, &verification) {
		t.Errorf("error = %v, want a certificate verification failure from the system roots", err)
	}
	server.RequireNone(t)
}

func TestTheCertificateIsCheckedAgainstTheHostNotJustTheChain(t *testing.T) {
	server := newServer(t, withSTARTTLS())
	pinned := smtp.WithTLSConfig(&tls.Config{RootCAs: server.Pool, ServerName: "not-this-host.example.com"})
	mailer := newMailer(t, serverConfig(t, server, pinned), template(t, "Hi", "Body"))

	err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

	var verification *tls.CertificateVerificationError
	if !errors.As(err, &verification) {
		t.Errorf("error = %v, want a certificate verification failure for the name", err)
	}
	server.RequireNone(t)
}

func TestAMutatedTLSConfigDoesNotReachTheMailer(t *testing.T) {
	server := newServer(t, withSTARTTLS())
	shared := &tls.Config{RootCAs: server.Pool}
	mailer := newMailer(t, serverConfig(t, server, smtp.WithTLSConfig(shared)), template(t, "Hi", "Body"))

	shared.RootCAs = nil // the caller reuses its config afterwards; the mailer took its own copy
	shared.ServerName = "other.example.com"
	send(t, mailer, mailTo(t, "recipient@example.com"))

	if !server.Only(t).TLS {
		t.Error("the message did not arrive over TLS")
	}
}

func TestTheTLSConfigGivenKeepsItsOwnServerNameAndMinimumVersion(t *testing.T) {
	server := newServer(t, withSTARTTLS())
	// The host is an address and the certificate names it; an explicit ServerName that matches
	// (localhost is in the certificate) is honoured over the default of the host.
	custom := smtp.WithTLSConfig(&tls.Config{RootCAs: server.Pool, ServerName: "localhost", MinVersion: tls.VersionTLS13})
	mailer := newMailer(t, serverConfig(t, server, custom), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	if !server.Only(t).TLS {
		t.Error("the message did not arrive over TLS")
	}
}

// --- refusals by the server ---------------------------------------------------------------------

func TestAServerRefusalAtAnyStageIsATransportErrorCarryingTheServersAnswer(t *testing.T) {
	for _, stage := range []string{"mail", "rcpt", "data"} {
		t.Run(stage, func(t *testing.T) {
			server := newServer(t, refusingAt(stage))
			mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

			err := mailer.Send(context.Background(), mailTo(t, "recipient@example.com"))

			requireTransportError(t, err)
			var protocol *textproto.Error
			if !errors.As(err, &protocol) || protocol.Code != 550 {
				t.Errorf("cause = %v, want the server's 550", errors.Unwrap(err))
			}
			server.RequireNone(t)
		})
	}
}

// --- addresses the server never sees ------------------------------------------------------------

func TestAnAddressThatCannotBeWrittenIntoAHeaderFailsBeforeAnyConnection(t *testing.T) {
	cases := map[string]func(t *testing.T, server *testServer) (*smtp.Mailer, mail.Mail){
		"recipient": func(t *testing.T, server *testServer) (*smtp.Mailer, mail.Mail) {
			return newMailer(t, serverConfig(t, server), template(t, "Hi", "Body")), mailTo(t, "not an address@example.com")
		},
		"configured from": func(t *testing.T, server *testServer) (*smtp.Mailer, mail.Mail) {
			cfg := newConfig(t, server.Host, server.Port, "not-an-address")
			return newMailer(t, cfg, template(t, "Hi", "Body")), mailTo(t, "recipient@example.com")
		},
		"configured reply-to": func(t *testing.T, server *testServer) (*smtp.Mailer, mail.Mail) {
			return newMailer(t, serverConfig(t, server, smtp.WithReplyTo("two words@example.com")), template(t, "Hi", "Body")),
				mailTo(t, "recipient@example.com")
		},
		"mail reply-to": func(t *testing.T, server *testServer) (*smtp.Mailer, mail.Mail) {
			return newMailer(t, serverConfig(t, server), template(t, "Hi", "Body")),
				mailtest.WithReplyTo(t, mailTo(t, "recipient@example.com"), "two words@example.com")
		},
	}
	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			server := newServer(t)
			mailer, m := build(t, server)

			err := mailer.Send(context.Background(), m)

			requireTransportError(t, err)
			server.RequireNoConnections(t)
		})
	}
}

func TestAReplyToListInTheConfigIsWrittenAsAList(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server, smtp.WithReplyTo("Support <support@example.com>, help@example.com")), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	replyTo := addresses(t, parseMessage(t, server.Only(t).Data), "Reply-To")
	if len(replyTo) != 2 || replyTo[0].Name != "Support" || replyTo[0].Address != "support@example.com" || replyTo[1].Address != "help@example.com" {
		t.Errorf("Reply-To = %v", replyTo)
	}
}

// --- how the body is encoded ---------------------------------------------------------------------

func TestTheBodyIsEncodedAsMessageGoDocumentsAndNeverPutsAnythingUnsafeOnTheWire(t *testing.T) {
	cases := []struct {
		name         string
		body         string
		wantEncoding string
	}{
		{"short ASCII is 7bit", "Welcome aboard.", "7bit"},
		{"several short lines are 7bit", "one\ntwo\r\nthree\rfour", "7bit"},
		{"a trailing line break is kept", "one\n", "7bit"},
		{"a leading dot and a lone dot survive SMTP transparency", ".\n.hidden\n..two", "7bit"},
		{"mostly ASCII with a few non-ASCII characters is quoted-printable", "Café, naïve façade — all in one sentence.", "quoted-printable"},
		{"a control character makes it quoted-printable", "bell\x07 and more plain text around it", "quoted-printable"},
		{"Cyrillic is base64", "Ви благодариме што се регистриравте.", "base64"},
		{"Cyrillic over several lines is base64", "Здраво,\nОва е порака.\nПоздрав", "base64"},
		{"a 1500-character ASCII line is quoted-printable, soft-wrapped", strings.Repeat("a", 1500), "quoted-printable"},
		{"a 1500-character line with spaces is quoted-printable", strings.Repeat("word ", 300), "quoted-printable"},
		{"a long Cyrillic line is base64", strings.Repeat("ж", 1200), "base64"},
		{"a line of exactly 998 characters is still 7bit", strings.Repeat("b", 998), "7bit"},
		{"a line of 999 characters is not", strings.Repeat("b", 999), "quoted-printable"},
		{"emoji (outside the BMP) is base64", "😀😀😀😀😀", "base64"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			server := newServer(t)
			mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", c.body))

			send(t, mailer, mailTo(t, "recipient@example.com"))

			data := server.Only(t).Data
			requireCleanWire(t, data)
			message := parseMessage(t, data)
			message.requireText(t, "plain")
			if message.encoding() != c.wantEncoding {
				t.Errorf("Content-Transfer-Encoding = %q, want %q", message.encoding(), c.wantEncoding)
			}
			requireBody(t, message, c.body, true)
		})
	}
}

func TestAnHTMLBodyIsEncodedTheSameWayAsTheTextOne(t *testing.T) {
	html := "<p>" + strings.Repeat("x", 1200) + " Здраво</p>"
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), mailtest.HTMLTemplate(t, "Hi", "Здраво", html))

	send(t, mailer, mailTo(t, "recipient@example.com"))

	data := server.Only(t).Data
	requireCleanWire(t, data)
	message := parseMessage(t, data)
	message.requireParts(t, "multipart/alternative", 2)
	if message.parts[0].encoding() != "base64" || message.parts[1].encoding() != "quoted-printable" {
		t.Errorf("encodings = %s, %s, want base64, quoted-printable", message.parts[0].encoding(), message.parts[1].encoding())
	}
	requireBody(t, message.parts[0], "Здраво", false)
	requireBody(t, message.parts[1], html, false)
}

func TestABodyCannotSmuggleASecondMessageThroughTheDataTerminator(t *testing.T) {
	body := "Hello {{who}}"
	hostile := "x\r\n.\r\nMAIL FROM:<evil@example.com>\r\nRCPT TO:<victim@example.com>\r\nDATA\r\nSubject: smuggled\r\n\r\nowned\r\n.\r\n"
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", body))

	send(t, mailer, mailtest.Mail(t, templateID, locale, map[string]string{"who": hostile}))

	got := server.Only(t) // one message, not two
	if got.MailFrom != "from@example.com" || len(got.Recipients) != 1 || got.Recipients[0] != "recipient@example.com" {
		t.Errorf("envelope = %q -> %q", got.MailFrom, got.Recipients)
	}
	message := parseMessage(t, got.Data)
	requireBody(t, message, "Hello "+hostile, true)
	if message.hasHeader("Bcc") {
		t.Error("the message grew a Bcc header")
	}
}

// --- headers -------------------------------------------------------------------------------------

func TestSubjectsAreEncodedAndFoldedWithinTheLineLengthAndDecodeBack(t *testing.T) {
	words := func(n int, word string) string { return strings.TrimSpace(strings.Repeat(word+" ", n)) }
	cases := []struct {
		name, subject string
		wantPrefix    string // of the raw Subject value; "" when it travels as it is
	}{
		{"short ASCII travels as it is", "Hello there", ""},
		{"ASCII with punctuation travels as it is", `Re: "your order" (#42) - a, b; c`, ""},
		{"one accented word in English is Q", "Café opening hours", "=?UTF-8?q?"},
		{"Cyrillic is B", "Добредојде во Acme", "=?UTF-8?b?"},
		{"long ASCII is folded", words(40, "wordy"), ""},
		{"long ASCII with long words is folded", words(20, "extraordinarily"), ""},
		{"long Cyrillic is split into several encoded words", words(25, "Добредојде"), "=?UTF-8?b?"},
		{"long mixed text", words(12, "Order №42 потврда") + " " + words(12, "confirmation"), "=?UTF-8?"},
		{"long mostly-ASCII with accents", words(30, "naïve"), "=?UTF-8?q?"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			server := newServer(t)
			mailer := newMailer(t, serverConfig(t, server), template(t, c.subject, "Body"))

			send(t, mailer, mailTo(t, "recipient@example.com"))

			data := server.Only(t).Data
			requireCleanWire(t, data)
			for _, line := range strings.Split(rawHeaderBlock(data), "\r\n") {
				if len(line) > 78 {
					t.Errorf("header line of %d characters, over RFC 5322's 78: %q", len(line), line)
				}
			}
			message := parseMessage(t, data)
			raw := message.header.Get("Subject")
			if c.wantPrefix != "" && !strings.HasPrefix(strings.ToLower(raw), strings.ToLower(c.wantPrefix)) {
				t.Errorf("raw Subject = %q, want it to start with %q", raw, c.wantPrefix)
			}
			if c.wantPrefix == "" && strings.Contains(raw, "=?") {
				t.Errorf("raw Subject = %q, want it unencoded", raw)
			}
			if got := decodeHeader(t, raw); got != c.subject {
				t.Errorf("decoded Subject = %q, want %q", got, c.subject)
			}
		})
	}
}

func TestALongNonASCIISenderNameIsFoldedAndDecodesBack(t *testing.T) {
	name := strings.TrimSpace(strings.Repeat("Здружение за ", 8))
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com").WithSender(mailtest.Sender(t, "org@example.com", name)))

	data := server.Only(t).Data
	requireCleanWire(t, data)
	for _, line := range strings.Split(rawHeaderBlock(data), "\r\n") {
		if len(line) > 78 {
			t.Errorf("header line of %d characters, over RFC 5322's 78: %q", len(line), line)
		}
	}
	from := addresses(t, parseMessage(t, data), "From")
	if len(from) != 1 || from[0].Name != name || from[0].Address != "org@example.com" {
		t.Errorf("From = %v, want %q <org@example.com>", from, name)
	}
}

func TestASenderNameWithSpecialCharactersIsQuotedAndStaysOneAddress(t *testing.T) {
	name := `Evil" <evil@example.com>, "Other`
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com").WithSender(mailtest.Sender(t, "org@example.com", name)))

	message := parseMessage(t, server.Only(t).Data)
	from := addresses(t, message, "From")
	if len(from) != 1 || from[0].Address != "org@example.com" || from[0].Name != name {
		t.Errorf("From = %v, want exactly one address, org@example.com, named %q", from, name)
	}
}

func TestAHeaderCannotBeInjectedThroughAnythingTheCallerSuppliesToTheMailTypes(t *testing.T) {
	hostile := "x\r\nBcc: victim@example.com"
	for _, name := range []string{"CRLF", "LF", "CR", "NUL", "DEL"} {
		value := map[string]string{
			"CRLF": hostile,
			"LF":   "x\nBcc: victim@example.com",
			"CR":   "x\rBcc: victim@example.com",
			"NUL":  "x\x00y",
			"DEL":  "x\x7fy",
		}[name]
		t.Run(name, func(t *testing.T) {
			if _, err := mail.NewSender("org@example.com", value); !errors.Is(err, mail.ErrInvalid) {
				t.Errorf("NewSender name: error = %v, want mail.ErrInvalid", err)
			}
			if _, err := mail.NewSender(value+"@example.com", ""); !errors.Is(err, mail.ErrInvalid) {
				t.Errorf("NewSender email: error = %v, want mail.ErrInvalid", err)
			}
			if _, err := mail.NewMail(value+"@example.com", locale, templateID, nil); !errors.Is(err, mail.ErrInvalid) {
				t.Errorf("NewMail recipient: error = %v, want mail.ErrInvalid", err)
			}
			base := mailTo(t, "recipient@example.com")
			if _, err := base.WithReplyTo(value + "@example.com"); !errors.Is(err, mail.ErrInvalid) {
				t.Errorf("WithReplyTo: error = %v, want mail.ErrInvalid", err)
			}
			if strings.ContainsAny(value, "\r\n") {
				if _, err := mail.NewAttachment(value, "application/pdf", []byte{1}); !errors.Is(err, mail.ErrInvalid) {
					t.Errorf("NewAttachment filename: error = %v, want mail.ErrInvalid", err)
				}
				if _, err := mail.NewAttachment("a.pdf", value, []byte{1}); !errors.Is(err, mail.ErrInvalid) {
					t.Errorf("NewAttachment content type: error = %v, want mail.ErrInvalid", err)
				}
				if _, err := mail.NewMailTemplate(value, "Body"); !errors.Is(err, mail.ErrInvalid) {
					t.Errorf("NewMailTemplate subject: error = %v, want mail.ErrInvalid", err)
				}
			}
		})
	}
}

// --- attachments ----------------------------------------------------------------------------------

func TestAttachmentNamesAndTypesTravelAsStandardParametersAndDecodeBack(t *testing.T) {
	cases := []struct {
		name, filename, contentType string
		wantFilename                string
		raw2231                     bool
	}{
		{"plain ASCII", "invoice.pdf", "application/pdf", "invoice.pdf", false},
		{"spaces and quotes", `my "report" (1).pdf`, "application/pdf", `my "report" (1).pdf`, false},
		{"a semicolon and an equals sign", "a;b=c.pdf", "application/pdf", "a;b=c.pdf", false},
		{"a backslash-free long ASCII name", strings.Repeat("long-name-", 20) + ".pdf", "application/pdf", strings.Repeat("long-name-", 20) + ".pdf", false},
		{"Cyrillic is RFC 2231", "фактура.pdf", "application/pdf", "фактура.pdf", true},
		{"Cyrillic with spaces is RFC 2231", "Фактура број 42.pdf", "application/pdf", "Фактура број 42.pdf", true},
		{"a long Cyrillic name", strings.Repeat("ж", 120) + ".pdf", "application/pdf", strings.Repeat("ж", 120) + ".pdf", true},
		{"content type with parameters", "data.csv", "text/csv; charset=utf-8", "data.csv", false},
		{"upper-case content type", "data.bin", "Application/Octet-Stream", "data.bin", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			content := []byte("a,b\nc,d\n")
			server := newServer(t)
			mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

			send(t, mailer, mailTo(t, "recipient@example.com").
				WithAttachments([]mail.Attachment{mailtest.Attachment(t, c.filename, c.contentType, content)}))

			data := server.Only(t).Data
			requireCleanWire(t, data)
			message := parseMessage(t, data)
			message.requireParts(t, "multipart/mixed", 2)
			attached := message.parts[1]
			_, params, err := mime.ParseMediaType(attached.header.Get("Content-Disposition"))
			if err != nil || params["filename"] != c.wantFilename {
				t.Errorf("filename = %q (%v), want %q; header %q", params["filename"], err, c.wantFilename, attached.header.Get("Content-Disposition"))
			}
			if attached.params["name"] != c.wantFilename {
				t.Errorf("Content-Type name = %q, want %q", attached.params["name"], c.wantFilename)
			}
			if c.raw2231 && !strings.Contains(attached.header.Get("Content-Disposition"), "filename*") {
				t.Errorf("Content-Disposition = %q, want an RFC 2231 extended parameter", attached.header.Get("Content-Disposition"))
			}
			wantType, _, _ := mime.ParseMediaType(c.contentType)
			if attached.mediaType != wantType {
				t.Errorf("media type = %q, want %q", attached.mediaType, wantType)
			}
			if strings.Contains(c.contentType, "charset=utf-8") && attached.params["charset"] != "utf-8" {
				t.Errorf("the content type's own parameter was lost: %v", attached.params)
			}
			// A text attachment is byte-identical on arrival: base64, so line endings are not rewritten.
			if got := attached.decoded(t); !bytes.Equal(got, content) {
				t.Errorf("bytes = %q, want %q", got, content)
			}
		})
	}
}

func TestALargeBinaryAttachmentArrivesByteIdenticalInShortBase64Lines(t *testing.T) {
	content := make([]byte, 50_000)
	for i := range content {
		content[i] = byte(i*31 + i/251) // every byte value, including CR, LF and the boundary's own characters
	}
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com").
		WithAttachments([]mail.Attachment{mailtest.Attachment(t, "blob.bin", "application/octet-stream", content)}))

	data := server.Only(t).Data
	requireCleanWire(t, data)
	message := parseMessage(t, data)
	message.requireParts(t, "multipart/mixed", 2)
	for _, line := range strings.Split(strings.TrimSpace(string(message.parts[1].raw)), "\r\n") {
		if len(line) > 76 {
			t.Fatalf("a base64 line of %d characters, over the 76 RFC 2045 allows", len(line))
		}
	}
	if got := message.parts[1].decoded(t); !bytes.Equal(got, content) {
		t.Errorf("the attachment did not arrive byte-identical (%d bytes, want %d)", len(got), len(content))
	}
}

func TestATextAttachmentKeepsItsLineEndingsExactly(t *testing.T) {
	for name, content := range map[string][]byte{
		"LF":                    []byte("one\ntwo\n"),
		"CRLF":                  []byte("one\r\ntwo\r\n"),
		"CR":                    []byte("one\rtwo\r"),
		"mixed":                 []byte("one\ntwo\r\nthree\r"),
		"no EOL":                []byte("no end of line"),
		"a dot":                 []byte(".\n..\n"),
		"UTF-8":                 []byte("Здраво\n"),
		"1 byte":                {'x'},
		"a boundary look-alike": []byte("\r\n--boundary\r\n--\r\n"),
	} {
		t.Run(name, func(t *testing.T) {
			server := newServer(t)
			mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

			send(t, mailer, mailTo(t, "recipient@example.com").
				WithAttachments([]mail.Attachment{mailtest.Attachment(t, "note.txt", "text/plain; charset=utf-8", content)}))

			message := parseMessage(t, server.Only(t).Data)
			message.requireParts(t, "multipart/mixed", 2)
			if got := message.parts[1].decoded(t); !bytes.Equal(got, content) {
				t.Errorf("bytes = %q, want %q", got, content)
			}
		})
	}
}

func TestAContentTypeThatDoesNotParseIsWrittenAsGivenRatherThanLost(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))

	send(t, mailer, mailTo(t, "recipient@example.com").WithAttachments([]mail.Attachment{
		mailtest.Attachment(t, "odd.dat", "text/plain; charset", []byte{1, 2, 3}),
	}))

	data := server.Only(t).Data
	requireCleanWire(t, data)
	if !strings.Contains(string(data), "\r\nContent-Type: text/plain; charset\r\n") {
		t.Errorf("the attachment's content type was altered or dropped:\n%s", data)
	}
	if !strings.Contains(string(data), "filename=odd.dat") {
		t.Errorf("the attachment's filename is missing:\n%s", data)
	}
}

// --- the connection ---------------------------------------------------------------------------------

func TestAContextCancelledBeforeSendingNeverConnects(t *testing.T) {
	server := newServer(t)
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := mailer.Send(ctx, mailTo(t, "recipient@example.com"))

	requireTransportError(t, err)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want it to wrap context.Canceled", err)
	}
	server.RequireNoConnections(t)
}

func TestAContextCancelledMidSendAbandonsTheConversationWithATransportErrorWrappingCanceled(t *testing.T) {
	server := newServer(t, stallingInData())
	mailer := newMailer(t, serverConfig(t, server), template(t, "Hi", "Body"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := sendResult(func() error { return mailer.Send(ctx, mailTo(t, "recipient@example.com")) })

	select {
	case <-server.inData:
	case <-time.After(10 * time.Second):
		t.Fatal("the server never reached DATA")
	}
	started := time.Now()
	cancel()
	err := awaitResult(t, done)

	requireTransportError(t, err)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want it to wrap context.Canceled", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("Send took %s to notice the cancellation", elapsed)
	}
	server.RequireNone(t)
}

func TestAContextDeadlineEndsASendThatTheSocketTimeoutWouldHaveLetRun(t *testing.T) {
	server := newServer(t, stallingInData())
	mailer := newMailer(t, serverConfig(t, server, smtp.WithTimeout(time.Minute)), template(t, "Hi", "Body"))
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	err := awaitResult(t, sendResult(func() error { return mailer.Send(ctx, mailTo(t, "recipient@example.com")) }))

	requireTransportError(t, err)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want it to wrap context.DeadlineExceeded", err)
	}
}

func TestAServerThatStopsAnsweringTripsTheConfiguredTimeout(t *testing.T) {
	server := newServer(t, stallingInData())
	mailer := newMailer(t, serverConfig(t, server, smtp.WithTimeout(300*time.Millisecond)), template(t, "Hi", "Body"))
	started := time.Now()

	err := awaitResult(t, sendResult(func() error { return mailer.Send(context.Background(), mailTo(t, "recipient@example.com")) }))

	requireTransportError(t, err)
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("error = %v, want it to wrap a deadline-exceeded read", err)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v blames the context although none was involved", err)
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Errorf("Send took %s with a 300ms timeout", elapsed)
	}
}

func TestOneMailerSharedByManyGoroutinesDeliversEveryMessageToItsOwnRecipient(t *testing.T) {
	const senders = 12
	server := newServer(t, withAuth(authUser, authPassword))
	mailer := newMailer(t, serverConfig(t, server, smtp.WithCredentials(authUser, authPassword)), template(t, "Hello {{n}}", "Body {{n}}"))
	var wg sync.WaitGroup
	errs := make(chan error, senders)
	for i := 0; i < senders; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m := mailtest.MailTo(t, fmt.Sprintf("recipient%d@example.com", i), templateID, locale, map[string]string{"n": fmt.Sprint(i)})
			errs <- mailer.Send(context.Background(), m)
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Errorf("Send: %v", err)
		}
	}
	deliveries := server.Deliveries()
	if len(deliveries) != senders {
		t.Fatalf("received %d messages, want %d", len(deliveries), senders)
	}
	seen := map[int]bool{}
	for _, d := range deliveries {
		var n int
		if _, err := fmt.Sscanf(d.Recipients[0], "recipient%d@example.com", &n); err != nil {
			t.Fatalf("unexpected recipient %q", d.Recipients[0])
		}
		message := parseMessage(t, d.Data)
		if subject := decodeHeader(t, message.header.Get("Subject")); subject != fmt.Sprintf("Hello %d", n) {
			t.Errorf("message for recipient%d has Subject %q", n, subject)
		}
		requireBody(t, message, fmt.Sprintf("Body %d", n), true)
		seen[n] = true
	}
	if len(seen) != senders {
		t.Errorf("recipients seen: %v", seen)
	}
}
