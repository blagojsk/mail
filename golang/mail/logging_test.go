package mail_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/mailtest"
)

const (
	lmTemplateID = "order-confirmation"
	lmLocale     = "mk"
)

func lmRenderer(t *testing.T) *mail.TemplateRenderer {
	t.Helper()
	return mailtest.RendererFor(t, lmTemplateID, lmLocale,
		mailtest.Template(t, "Order {{orderId}} confirmed", "Thanks {{name}}, your order is on the way."))
}

func lmMail(t *testing.T) mail.Mail {
	t.Helper()
	return mailtest.Mail(t, lmTemplateID, lmLocale, map[string]string{"orderId": "123", "name": "Jane"})
}

// lmRecord is what the Java test's CapturingLogger kept: the level and the message.
type lmRecord struct {
	level   slog.Level
	message string
	ctx     context.Context
}

// lmHandler is a slog.Handler that records every record it is asked to handle. Enabled always
// answers true so that Send is never skipped.
type lmHandler struct {
	mu      sync.Mutex
	records []lmRecord
}

func (h *lmHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *lmHandler) Handle(ctx context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, lmRecord{level: r.Level, message: r.Message, ctx: ctx})
	return nil
}

func (h *lmHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *lmHandler) WithGroup(string) slog.Handler      { return h }

func (h *lmHandler) all() []lmRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]lmRecord(nil), h.records...)
}

// only asserts exactly one record was logged and returns it.
func (h *lmHandler) only(t *testing.T) lmRecord {
	t.Helper()
	records := h.all()
	if len(records) != 1 {
		t.Fatalf("logged %d records, want exactly 1: %v", len(records), records)
	}
	return records[0]
}

func lmLoggingMailer(t *testing.T) (*mail.LoggingMailer, *lmHandler) {
	t.Helper()
	handler := &lmHandler{}
	mailer, err := mail.NewLoggingMailer(lmRenderer(t), slog.New(handler))
	if err != nil {
		t.Fatalf("NewLoggingMailer: %v", err)
	}
	return mailer, handler
}

func TestLoggingMailer(t *testing.T) {
	t.Run("WARNING, because this mailer sends nothing — the log level is the only thing telling an operator mail is unconfigured", func(t *testing.T) {
		mailer, handler := lmLoggingMailer(t)

		if err := mailer.Send(context.Background(), lmMail(t)); err != nil {
			t.Fatalf("Send: %v", err)
		}

		record := handler.only(t)
		if record.level != slog.LevelWarn {
			t.Errorf("level = %v, want %v", record.level, slog.LevelWarn)
		}
	})

	t.Run("the rendered, post-substitution subject and body reach the log — not the template id", func(t *testing.T) {
		mailer, handler := lmLoggingMailer(t)

		if err := mailer.Send(context.Background(), lmMail(t)); err != nil {
			t.Fatalf("Send: %v", err)
		}

		message := handler.only(t).message
		for _, want := range []string{"Order 123 confirmed", "Thanks Jane, your order is on the way."} {
			if !strings.Contains(message, want) {
				t.Errorf("message %q does not contain %q", message, want)
			}
		}
		if strings.Contains(message, lmTemplateID) {
			t.Errorf("message %q contains the template id %q", message, lmTemplateID)
		}
	})

	t.Run("includesTheReplyToFragmentWhenThereIsOne", func(t *testing.T) {
		mailer, handler := lmLoggingMailer(t)

		if err := mailer.Send(context.Background(), mailtest.WithReplyTo(t, lmMail(t), "reply@example.com")); err != nil {
			t.Fatalf("Send: %v", err)
		}

		message := handler.only(t).message
		for _, want := range []string{"reply-to", "reply@example.com"} {
			if !strings.Contains(message, want) {
				t.Errorf("message %q does not contain %q", message, want)
			}
		}
	})

	t.Run("omitsTheReplyToFragmentWhenThereIsNone", func(t *testing.T) {
		mailer, handler := lmLoggingMailer(t)

		if err := mailer.Send(context.Background(), lmMail(t)); err != nil {
			t.Fatalf("Send: %v", err)
		}

		message := handler.only(t).message
		if strings.Contains(message, "reply-to") {
			t.Errorf("message %q contains a reply-to fragment", message)
		}
		const want = "Mail is not configured — would have sent to " + mailtest.Recipient +
			": [Order 123 confirmed]\nThanks Jane, your order is on the way."
		if message != want {
			t.Errorf("message = %q, want %q", message, want)
		}
	})

	t.Run("a rendering failure propagates — LoggingMailer renders before logging on purpose, so a broken template is never hidden behind a WARNING", func(t *testing.T) {
		mailer, handler := lmLoggingMailer(t)

		err := mailer.Send(context.Background(), mailtest.Mail(t, lmTemplateID, lmLocale, map[string]string{}))

		if !errors.Is(err, mail.ErrTemplateRendering) || !errors.Is(err, mail.ErrMail) {
			t.Fatalf("err = %v, want it to match ErrTemplateRendering and ErrMail", err)
		}
		if records := handler.all(); len(records) != 0 {
			t.Errorf("logged %v, want nothing", records)
		}
	})

	t.Run("nullRendererThrows", func(t *testing.T) {
		mailer, err := mail.NewLoggingMailer(nil, slog.New(&lmHandler{}))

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

	// nullLoggerThrows differs on purpose: a nil *slog.Logger is not refused in Go, it selects
	// slog.Default() (the Java single-argument constructor's behaviour). The two Java cases about the
	// logger therefore meet here. These subtests replace the process-wide default, so they must not
	// run in parallel.
	t.Run("nullLoggerThrows is replaced: a nil logger falls back to slog.Default rather than being refused", func(t *testing.T) {
		defaultHandler := &lmHandler{}
		previous := slog.Default()
		slog.SetDefault(slog.New(defaultHandler))
		t.Cleanup(func() { slog.SetDefault(previous) })

		mailer, err := mail.NewLoggingMailer(lmRenderer(t), nil)
		if err != nil {
			t.Fatalf("NewLoggingMailer with a nil logger: %v", err)
		}
		if mailer == nil {
			t.Fatal("NewLoggingMailer returned a nil mailer")
		}
		if err := mailer.Send(context.Background(), lmMail(t)); err != nil {
			t.Fatalf("Send: %v", err)
		}

		record := defaultHandler.only(t)
		if record.level != slog.LevelWarn || !strings.Contains(record.message, "Order 123 confirmed") {
			t.Errorf("default logger got %v %q, want a WARN with the rendered subject", record.level, record.message)
		}
	})

	t.Run("the single-argument constructor delegates to the JDK's own named logger rather than requiring one", func(t *testing.T) {
		// Go has no single-argument constructor; passing a nil logger is its spelling. As in Java,
		// the point is that sending through the default logger works and does not throw.
		mailer, err := mail.NewLoggingMailer(lmRenderer(t), nil)
		if err != nil {
			t.Fatalf("NewLoggingMailer: %v", err)
		}

		if err := mailer.Send(context.Background(), lmMail(t)); err != nil {
			t.Errorf("Send through the default logger: %v", err)
		}
	})

	// Not in the Java suite: Send takes a context, and the logger is handed it.
	t.Run("the context given to Send reaches the logger", func(t *testing.T) {
		type key struct{}
		mailer, handler := lmLoggingMailer(t)
		ctx := context.WithValue(context.Background(), key{}, "marker")

		if err := mailer.Send(ctx, lmMail(t)); err != nil {
			t.Fatalf("Send: %v", err)
		}

		if got := handler.only(t).ctx.Value(key{}); got != "marker" {
			t.Errorf("context value = %v, want %q", got, "marker")
		}
	})

	t.Run("a LoggingMailer is a Mailer", func(t *testing.T) {
		var _ mail.Mailer = (*mail.LoggingMailer)(nil)
	})
}
