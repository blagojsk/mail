package mail

import (
	"context"
	"slices"
	"sync"

	"github.com/blagojsk/mail/golang/mail/internal/check"
)

// RecordingMailer is a [Mailer] that keeps every message in memory instead of sending it. The test
// double, shipped rather than re-written in each consumer.
//
// It renders. A double that recorded the [Mail] alone would be the one place a template's
// disagreement with its call site could hide: the suite passes, the placeholder is never
// substituted, and the mail that goes out in production is the first one anybody renders.
// Everything captured here went through the same [TemplateRenderer] a real transport uses, so
// asserting on [RecordedMail.Subject] and [RecordedMail.Body] asserts on what a recipient would
// actually read.
//
// Safe for concurrent use: an application under test may send from a request goroutine, a
// scheduler and a test goroutine at once, and a double that lost a mail to a race would be debugged
// as a product bug.
type RecordingMailer struct {
	renderer *TemplateRenderer

	mu      sync.Mutex
	sent    []RecordedMail
	failure error
}

// NewRecordingMailer builds a recording mailer over the renderer a real transport would use.
func NewRecordingMailer(renderer *TemplateRenderer) (*RecordingMailer, error) {
	if renderer == nil {
		return nil, invalidNil("renderer")
	}
	return &RecordingMailer{renderer: renderer}, nil
}

// Send records the mail, or returns the failure set with [RecordingMailer.FailWith] without
// recording it.
func (m *RecordingMailer) Send(_ context.Context, mail Mail) error {
	m.mu.Lock()
	failure := m.failure
	m.mu.Unlock()
	if failure != nil {
		return failure
	}
	rendered, err := m.renderer.Render(mail)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.sent = append(m.sent, RecordedMail{mail: mail, rendered: rendered})
	m.mu.Unlock()
	return nil
}

// FailWith makes every subsequent Send return this error.
//
// [Mailer] returns errors and leaves the handling to the caller, which means a consumer's decision,
// swallow this one, let that one travel, is real logic that deserves a test. Without this there is
// no way to write it. A nil failure is ignored; use [RecordingMailer.StopFailing].
func (m *RecordingMailer) FailWith(failure error) {
	if failure == nil {
		return
	}
	m.mu.Lock()
	m.failure = failure
	m.mu.Unlock()
}

// StopFailing undoes [RecordingMailer.FailWith]; sends are recorded again.
func (m *RecordingMailer) StopFailing() {
	m.mu.Lock()
	m.failure = nil
	m.mu.Unlock()
}

// Sent returns everything recorded, oldest first. The list is a copy.
func (m *RecordingMailer) Sent() []RecordedMail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.sent)
}

// To returns what was recorded for this recipient, oldest first.
func (m *RecordingMailer) To(recipient string) []RecordedMail {
	return m.filter(func(r RecordedMail) bool { return r.Recipient() == recipient })
}

// OfTemplate returns what was recorded for this template id, oldest first.
func (m *RecordingMailer) OfTemplate(templateID string) []RecordedMail {
	return m.filter(func(r RecordedMail) bool { return r.TemplateID() == templateID })
}

// Last returns the most recent recording; ok is false when there is none.
func (m *RecordingMailer) Last() (last RecordedMail, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sent) == 0 {
		return RecordedMail{}, false
	}
	return m.sent[len(m.sent)-1], true
}

// LastTo returns the most recent recording for this recipient; ok is false when there is none.
func (m *RecordingMailer) LastTo(recipient string) (last RecordedMail, ok bool) {
	matching := m.To(recipient)
	if len(matching) == 0 {
		return RecordedMail{}, false
	}
	return matching[len(matching)-1], true
}

// Count is the number of recordings.
func (m *RecordingMailer) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

// IsEmpty reports whether nothing has been recorded.
func (m *RecordingMailer) IsEmpty() bool { return m.Count() == 0 }

// Clear forgets the recordings, between tests sharing one instance. It does not clear a
// [RecordingMailer.FailWith] setting.
func (m *RecordingMailer) Clear() {
	m.mu.Lock()
	m.sent = nil
	m.mu.Unlock()
}

func (m *RecordingMailer) filter(keep func(RecordedMail) bool) []RecordedMail {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []RecordedMail{}
	for _, r := range m.sent {
		if keep(r) {
			out = append(out, r)
		}
	}
	return out
}

func invalidNil(field string) error {
	return check.Invalid(field, "%s must not be nil", field)
}
