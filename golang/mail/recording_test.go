package mail_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
)

const (
	rmTemplateID = "order-confirmation"
	rmLocale     = "mk"
)

func rmTemplate(t *testing.T) mail.MailTemplate {
	t.Helper()
	return mailtest.Template(t, "Order {{orderId}} confirmed", "Thanks {{name}}, your order is on the way.")
}

func rmRenderer(t *testing.T) *mail.TemplateRenderer {
	t.Helper()
	return mailtest.RendererFor(t, rmTemplateID, rmLocale, rmTemplate(t))
}

func rmMailWith(t *testing.T, recipient string) mail.Mail {
	t.Helper()
	return mailtest.MailTo(t, recipient, rmTemplateID, rmLocale, map[string]string{"orderId": "123", "name": "Jane"})
}

func rmNewMailer(t *testing.T) *mail.RecordingMailer {
	t.Helper()
	mailer, err := mail.NewRecordingMailer(rmRenderer(t))
	if err != nil {
		t.Fatalf("NewRecordingMailer: %v", err)
	}
	return mailer
}

func rmSend(t *testing.T, mailer *mail.RecordingMailer, msg mail.Mail) {
	t.Helper()
	if err := mailer.Send(context.Background(), msg); err != nil {
		t.Fatalf("Send: %v", err)
	}
}

func rmLast(t *testing.T, mailer *mail.RecordingMailer) mail.RecordedMail {
	t.Helper()
	last, ok := mailer.Last()
	if !ok {
		t.Fatal("Last() found nothing recorded")
	}
	return last
}

func TestRecordingMailer(t *testing.T) {
	t.Run("nullRendererThrows", func(t *testing.T) {
		mailer, err := mail.NewRecordingMailer(nil)

		if !errors.Is(err, mail.ErrInvalid) {
			t.Fatalf("err = %v, want it to match ErrInvalid", err)
		}
		if !strings.Contains(err.Error(), "renderer") {
			t.Errorf("message %q does not contain %q", err.Error(), "renderer")
		}
		if mailer != nil {
			t.Errorf("mailer = %v alongside the error, want nil", mailer)
		}
	})

	t.Run("Recording", func(t *testing.T) {
		t.Run("recorded mail carries the rendered subject and body, not just the template id — wording drift must be catchable", func(t *testing.T) {
			mailer := rmNewMailer(t)
			msg := rmMailWith(t, "jane@example.com")

			rmSend(t, mailer, msg)

			recorded := rmLast(t, mailer)
			if got := recorded.Recipient(); got != "jane@example.com" {
				t.Errorf("Recipient() = %q, want %q", got, "jane@example.com")
			}
			if got := recorded.Locale(); got != rmLocale {
				t.Errorf("Locale() = %q, want %q", got, rmLocale)
			}
			if got := recorded.TemplateID(); got != rmTemplateID {
				t.Errorf("TemplateID() = %q, want %q", got, rmTemplateID)
			}
			if got, want := recorded.Variables(), msg.Variables(); !maps.Equal(got, want) {
				t.Errorf("Variables() = %v, want %v", got, want)
			}
			if got := recorded.Subject(); got != "Order 123 confirmed" {
				t.Errorf("Subject() = %q, want %q", got, "Order 123 confirmed")
			}
			if got := recorded.Body(); got != "Thanks Jane, your order is on the way." {
				t.Errorf("Body() = %q, want %q", got, "Thanks Jane, your order is on the way.")
			}
		})

		t.Run("both bodies are recorded, so a suite can assert on the HTML a recipient would see", func(t *testing.T) {
			withHTML := mailtest.HTMLTemplate(t,
				"Order {{orderId}} confirmed",
				"Thanks {{name}}, your order is on the way.",
				"<p>Thanks {{name}}, your order is on the way.</p>")
			mailer, err := mail.NewRecordingMailer(mailtest.RendererFor(t, rmTemplateID, rmLocale, withHTML))
			if err != nil {
				t.Fatalf("NewRecordingMailer: %v", err)
			}

			rmSend(t, mailer, rmMailWith(t, "jane@example.com"))

			recorded := rmLast(t, mailer)
			if got := recorded.Body(); got != "Thanks Jane, your order is on the way." {
				t.Errorf("Body() = %q", got)
			}
			html, ok := recorded.HTMLBody()
			if !ok || html != "<p>Thanks Jane, your order is on the way.</p>" {
				t.Errorf("HTMLBody() = (%q, %v), want the rendered HTML and true", html, ok)
			}
			if !recorded.HasHTMLBody() {
				t.Error("HasHTMLBody() = false, want true")
			}
		})

		t.Run("aTextOnlyTemplateRecordsNoHtmlBody", func(t *testing.T) {
			mailer := rmNewMailer(t)

			rmSend(t, mailer, rmMailWith(t, "jane@example.com"))

			recorded := rmLast(t, mailer)
			if html, ok := recorded.HTMLBody(); ok || html != "" {
				t.Errorf("HTMLBody() = (%q, %v), want (\"\", false)", html, ok)
			}
			if recorded.HasHTMLBody() {
				t.Error("HasHTMLBody() = true, want false")
			}
		})

		// The Java list is unmodifiable and throws on add; a Go slice has no such thing. What the
		// Java test protects is the snapshot, and that is what is asserted: the copy neither sees
		// later mail nor can reach back into the mailer.
		t.Run("sent() is a snapshot — mail recorded after it was taken does not appear in it", func(t *testing.T) {
			mailer := rmNewMailer(t)
			rmSend(t, mailer, rmMailWith(t, "first@example.com"))

			snapshot := mailer.Sent()
			// The Java "add throws UnsupportedOperationException" half becomes: changing the copy
			// changes nothing in the mailer.
			snapshot[0] = mail.RecordedMail{}
			_ = append(snapshot, snapshot[0])
			if got := rmLast(t, mailer).Recipient(); got != "first@example.com" {
				t.Fatalf("mailer's last recipient = %q after mutating a returned copy, want %q", got, "first@example.com")
			}

			snapshot = mailer.Sent()
			rmSend(t, mailer, rmMailWith(t, "second@example.com"))

			if len(snapshot) != 1 {
				t.Errorf("snapshot has %d entries, want 1", len(snapshot))
			}
			if got := len(mailer.Sent()); got != 2 {
				t.Errorf("Sent() has %d entries, want 2", got)
			}
		})

		t.Run("recordsTheAttachmentsTheMailCarried", func(t *testing.T) {
			invoice := mailtest.Attachment(t, "invoice.pdf", "application/pdf", []byte("bytes"))
			mailer := rmNewMailer(t)

			rmSend(t, mailer, rmMailWith(t, "jane@example.com").WithAttachments([]mail.Attachment{invoice}))

			attachments := rmLast(t, mailer).Attachments()
			if len(attachments) != 1 || !attachments[0].Equal(invoice) {
				t.Errorf("Attachments() = %v, want exactly %v", attachments, invoice)
			}
		})

		t.Run("recordsAnEmptyAttachmentListForAMailWithNone", func(t *testing.T) {
			mailer := rmNewMailer(t)

			rmSend(t, mailer, rmMailWith(t, "jane@example.com"))

			if got := rmLast(t, mailer).Attachments(); len(got) != 0 {
				t.Errorf("Attachments() = %v, want none", got)
			}
		})

		t.Run("the sender is recorded, so a suite serving many organisations can assert which one sent", func(t *testing.T) {
			sender := mailtest.Sender(t, "org@example.com", "Org d.o.o.")
			mailer := rmNewMailer(t)

			rmSend(t, mailer, rmMailWith(t, "jane@example.com").WithSender(sender))

			if got, ok := rmLast(t, mailer).Sender(); !ok || got != sender {
				t.Errorf("Sender() = (%v, %v), want (%v, true)", got, ok, sender)
			}
		})

		t.Run("recordsNoSenderForAMailSendingAsTheTransportsFrom", func(t *testing.T) {
			mailer := rmNewMailer(t)

			rmSend(t, mailer, rmMailWith(t, "jane@example.com"))

			if got, ok := rmLast(t, mailer).Sender(); ok || got != (mail.Sender{}) {
				t.Errorf("Sender() = (%v, %v), want (zero, false)", got, ok)
			}
		})

		t.Run("aRenderingFailurePropagatesAndRecordsNothing", func(t *testing.T) {
			mailer := rmNewMailer(t)
			incomplete := mailtest.MailTo(t, "jane@example.com", rmTemplateID, rmLocale, map[string]string{})

			err := mailer.Send(context.Background(), incomplete)

			if !errors.Is(err, mail.ErrTemplateRendering) || !errors.Is(err, mail.ErrMail) {
				t.Fatalf("err = %v, want it to match ErrTemplateRendering and ErrMail", err)
			}
			var rendering *mail.TemplateRenderingError
			if !errors.As(err, &rendering) {
				t.Errorf("err = %T, want *TemplateRenderingError", err)
			}
			if !mailer.IsEmpty() {
				t.Error("IsEmpty() = false, want true")
			}
		})
	})

	t.Run("Queries", func(t *testing.T) {
		t.Run("toFiltersByRecipient", func(t *testing.T) {
			mailer := rmNewMailer(t)
			rmSend(t, mailer, rmMailWith(t, "jane@example.com"))
			rmSend(t, mailer, rmMailWith(t, "john@example.com"))
			rmSend(t, mailer, rmMailWith(t, "jane@example.com"))

			if got := len(mailer.To("jane@example.com")); got != 2 {
				t.Errorf("len(To(jane)) = %d, want 2", got)
			}
			if got := len(mailer.To("john@example.com")); got != 1 {
				t.Errorf("len(To(john)) = %d, want 1", got)
			}
			if got := mailer.To("nobody@example.com"); len(got) != 0 {
				t.Errorf("To(nobody) = %v, want none", got)
			}
		})

		t.Run("ofTemplateFiltersByTemplateId", func(t *testing.T) {
			mailer := rmNewMailer(t)
			rmSend(t, mailer, rmMailWith(t, "jane@example.com"))

			if got := len(mailer.OfTemplate(rmTemplateID)); got != 1 {
				t.Errorf("len(OfTemplate(%q)) = %d, want 1", rmTemplateID, got)
			}
			if got := mailer.OfTemplate("some-other-template"); len(got) != 0 {
				t.Errorf("OfTemplate(other) = %v, want none", got)
			}
		})

		t.Run("lastReturnsTheMostRecentlySentMail", func(t *testing.T) {
			mailer := rmNewMailer(t)
			if got, ok := mailer.Last(); ok {
				t.Fatalf("Last() on an empty mailer = (%v, true), want ok false", got)
			}

			rmSend(t, mailer, rmMailWith(t, "jane@example.com"))
			rmSend(t, mailer, rmMailWith(t, "john@example.com"))

			last, ok := mailer.Last()
			if !ok {
				t.Fatal("Last() ok = false, want true")
			}
			if got := last.Recipient(); got != "john@example.com" {
				t.Errorf("Last().Recipient() = %q, want %q", got, "john@example.com")
			}
		})

		t.Run("lastToReturnsTheMostRecentMailToThatRecipient", func(t *testing.T) {
			mailer := rmNewMailer(t)
			if _, ok := mailer.LastTo("jane@example.com"); ok {
				t.Fatal("LastTo(jane) on an empty mailer: ok = true, want false")
			}

			numbered := func(recipient, orderID string) mail.Mail {
				return mailtest.MailTo(t, recipient, rmTemplateID, rmLocale,
					map[string]string{"orderId": orderID, "name": "Jane"})
			}
			rmSend(t, mailer, numbered("jane@example.com", "1"))
			rmSend(t, mailer, numbered("john@example.com", "2"))
			rmSend(t, mailer, numbered("jane@example.com", "3"))

			if _, ok := mailer.LastTo("john@example.com"); !ok {
				t.Error("LastTo(john) ok = false, want true")
			}
			lastJane, ok := mailer.LastTo("jane@example.com")
			if !ok {
				t.Fatal("LastTo(jane) ok = false, want true")
			}
			if got := mailer.Count(); got != 3 {
				t.Errorf("Count() = %d, want 3", got)
			}
			// Jane's most recent is the third send, not her first.
			if got := lastJane.Subject(); got != "Order 3 confirmed" {
				t.Errorf("LastTo(jane).Subject() = %q, want %q", got, "Order 3 confirmed")
			}
			if _, ok := mailer.LastTo("nobody@example.com"); ok {
				t.Error("LastTo(nobody) ok = true, want false")
			}
		})

		t.Run("countAndIsEmptyReflectWhatWasRecorded", func(t *testing.T) {
			mailer := rmNewMailer(t)
			if !mailer.IsEmpty() {
				t.Error("IsEmpty() = false before any send, want true")
			}
			if got := mailer.Count(); got != 0 {
				t.Errorf("Count() = %d before any send, want 0", got)
			}

			rmSend(t, mailer, rmMailWith(t, "jane@example.com"))

			if mailer.IsEmpty() {
				t.Error("IsEmpty() = true after a send, want false")
			}
			if got := mailer.Count(); got != 1 {
				t.Errorf("Count() = %d after a send, want 1", got)
			}
		})

		t.Run("clearEmptiesTheRecordedMail", func(t *testing.T) {
			mailer := rmNewMailer(t)
			rmSend(t, mailer, rmMailWith(t, "jane@example.com"))

			mailer.Clear()

			if !mailer.IsEmpty() {
				t.Error("IsEmpty() = false after Clear, want true")
			}
			if got := mailer.Count(); got != 0 {
				t.Errorf("Count() = %d after Clear, want 0", got)
			}
		})
	})

	t.Run("Failure", func(t *testing.T) {
		t.Run("failWithMakesSendThrowThatExactExceptionAndRecordsNothing", func(t *testing.T) {
			mailer := rmNewMailer(t)
			failure := mail.NewTransportStatusError("SMTP refused", 550)

			mailer.FailWith(failure)

			err := mailer.Send(context.Background(), rmMailWith(t, "jane@example.com"))
			if err != error(failure) {
				t.Errorf("Send returned %v (%T), want that exact error %v", err, err, failure)
			}
			if !errors.Is(err, mail.ErrTransport) {
				t.Errorf("err = %v, want it to match ErrTransport", err)
			}
			if !mailer.IsEmpty() {
				t.Error("IsEmpty() = false, want true")
			}
		})

		// FailWith takes any non-nil error, not only the library's own kinds.
		t.Run("failWith takes any non-nil error", func(t *testing.T) {
			mailer := rmNewMailer(t)
			failure := errors.New("some plain error")

			mailer.FailWith(failure)

			err := mailer.Send(context.Background(), rmMailWith(t, "jane@example.com"))
			if err != failure {
				t.Errorf("Send returned %v, want that exact error %v", err, failure)
			}
			if errors.Is(err, mail.ErrMail) {
				t.Error("a plain error must not come back matching ErrMail")
			}
			if !mailer.IsEmpty() {
				t.Error("IsEmpty() = false, want true")
			}
		})

		t.Run("stopFailingRestoresRecording", func(t *testing.T) {
			mailer := rmNewMailer(t)
			mailer.FailWith(mail.NewTransportStatusError("SMTP refused", 550))

			mailer.StopFailing()
			rmSend(t, mailer, rmMailWith(t, "jane@example.com"))

			if got := mailer.Count(); got != 1 {
				t.Errorf("Count() = %d, want 1", got)
			}
		})

		t.Run("clear() does not undo failWith() — that is documented behaviour, not an oversight", func(t *testing.T) {
			mailer := rmNewMailer(t)
			failure := mail.NewTransportStatusError("SMTP refused", 550)
			mailer.FailWith(failure)

			mailer.Clear()

			err := mailer.Send(context.Background(), rmMailWith(t, "jane@example.com"))
			if err != error(failure) {
				t.Errorf("Send returned %v, want that exact error %v", err, failure)
			}
		})

		// failWithNullThrows is not ported as a refusal: Go's FailWith documents that a nil failure
		// is ignored (StopFailing is the way to stop failing). That documented behaviour is pinned.
		t.Run("failWithNullThrows is replaced: a nil failure is ignored", func(t *testing.T) {
			mailer := rmNewMailer(t)

			mailer.FailWith(nil)

			rmSend(t, mailer, rmMailWith(t, "jane@example.com"))
			if got := mailer.Count(); got != 1 {
				t.Errorf("Count() = %d after FailWith(nil), want 1", got)
			}
		})

		t.Run("a nil failure does not undo an earlier one", func(t *testing.T) {
			mailer := rmNewMailer(t)
			failure := mail.NewTransportStatusError("SMTP refused", 550)
			mailer.FailWith(failure)

			mailer.FailWith(nil)

			if err := mailer.Send(context.Background(), rmMailWith(t, "jane@example.com")); err != error(failure) {
				t.Errorf("Send returned %v, want the earlier failure %v", err, failure)
			}
		})

		t.Run("a failure is returned before rendering is attempted", func(t *testing.T) {
			mailer := rmNewMailer(t)
			failure := mail.NewTransportStatusError("SMTP refused", 550)
			mailer.FailWith(failure)
			incomplete := mailtest.MailTo(t, "jane@example.com", rmTemplateID, rmLocale, map[string]string{})

			if err := mailer.Send(context.Background(), incomplete); err != error(failure) {
				t.Errorf("Send returned %v, want the configured failure %v", err, failure)
			}
		})
	})

	t.Run("ThreadSafety", func(t *testing.T) {
		t.Run("sends from many threads at once are all recorded — no mail lost to a race", func(t *testing.T) {
			mailer := rmNewMailer(t)
			const threadCount = 8
			const sendsPerThread = 50

			var ready, done sync.WaitGroup
			start := make(chan struct{})
			ready.Add(threadCount)
			done.Add(threadCount)
			for index := 0; index < threadCount; index++ {
				msg := rmMailWith(t, fmt.Sprintf("thread-%d@example.com", index))
				go func() {
					defer done.Done()
					ready.Done()
					<-start
					for i := 0; i < sendsPerThread; i++ {
						if err := mailer.Send(context.Background(), msg); err != nil {
							t.Errorf("Send from thread %d: %v", index, err)
							return
						}
					}
				}()
			}
			ready.Wait()
			close(start)

			finished := make(chan struct{})
			go func() { done.Wait(); close(finished) }()
			select {
			case <-finished:
			case <-time.After(30 * time.Second):
				t.Fatal("the sending goroutines did not finish within 30 seconds")
			}

			if got := mailer.Count(); got != threadCount*sendsPerThread {
				t.Errorf("Count() = %d, want %d", got, threadCount*sendsPerThread)
			}
			if got := len(mailer.Sent()); got != threadCount*sendsPerThread {
				t.Errorf("len(Sent()) = %d, want %d", got, threadCount*sendsPerThread)
			}
			for index := 0; index < threadCount; index++ {
				if got := len(mailer.To(fmt.Sprintf("thread-%d@example.com", index))); got != sendsPerThread {
					t.Errorf("thread %d recorded %d mails, want %d", index, got, sendsPerThread)
				}
			}
		})

		// Not in the Java suite: readers and failure toggles running with the writers, which is what
		// -race is for.
		t.Run("queries, Clear and FailWith alongside sends are race free", func(t *testing.T) {
			mailer := rmNewMailer(t)
			failure := errors.New("down")
			msg := rmMailWith(t, "jane@example.com")
			var wg sync.WaitGroup
			for g := 0; g < 4; g++ {
				wg.Add(3)
				go func() {
					defer wg.Done()
					for i := 0; i < 50; i++ {
						_ = mailer.Send(context.Background(), msg)
					}
				}()
				go func() {
					defer wg.Done()
					for i := 0; i < 50; i++ {
						mailer.Sent()
						mailer.To("jane@example.com")
						mailer.OfTemplate(rmTemplateID)
						mailer.Last()
						mailer.LastTo("jane@example.com")
						mailer.Count()
						mailer.IsEmpty()
					}
				}()
				go func() {
					defer wg.Done()
					for i := 0; i < 50; i++ {
						mailer.FailWith(failure)
						mailer.StopFailing()
						mailer.Clear()
					}
				}()
			}
			wg.Wait()
		})
	})

	t.Run("a RecordingMailer is a Mailer", func(t *testing.T) {
		var _ mail.Mailer = (*mail.RecordingMailer)(nil)
	})
}
