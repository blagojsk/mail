package mail

import (
	"regexp"
	"strings"

	"github.com/blagojsk/mail/golang/mail/internal/check"
)

// maxHeaderLine is RFC 5322 section 2.1.1's limit, without the CRLF.
const maxHeaderLine = 998

// headerSegment is what the SMTP writer can put on a line of its own: a run of spaces and the word
// after it, trailing spaces staying with the last word, since a line of only spaces is not allowed.
var headerSegment = regexp.MustCompile(` +[^ ]+(?: +$)?`)

var writtenByTheLibrary = map[string]bool{
	"from": true, "to": true, "cc": true, "bcc": true, "sender": true, "reply-to": true,
	"subject": true, "date": true, "message-id": true, "mime-version": true,
}

// Header is one extra header field of a message, such as List-Unsubscribe.
//
// A Header is immutable and, built by [NewHeader], always one a transport may write.
type Header struct {
	name  string
	value string
}

// NewHeader builds an extra header field. It refuses, matching [ErrInvalid]:
//
//   - a name that is not printable US-ASCII without a colon or a space (RFC 5322 section 2.2);
//   - a name the library writes itself: From, To, Cc, Bcc, Sender, Reply-To, Subject, Date,
//     Message-ID, MIME-Version or any Content-*;
//   - a value that is blank or not printable US-ASCII, so no CR, LF or other control character;
//   - a header that cannot be folded at its own spaces into lines of 998 characters.
func NewHeader(name, value string) (Header, error) {
	if name == "" || strings.ContainsFunc(name, func(r rune) bool { return r <= ' ' || r > '~' || r == ':' }) {
		return Header{}, check.Invalid("headers", "a header name must be printable US-ASCII without a colon or a space")
	}
	if len(name) >= maxHeaderLine {
		return Header{}, check.Invalid("headers", "a header name must fit on one line")
	}
	if lower := strings.ToLower(name); writtenByTheLibrary[lower] || strings.HasPrefix(lower, "content-") {
		return Header{}, check.Invalid("headers", "header %s is written by the library", name)
	}
	// The value is never quoted back: an unsubscribe URL usually carries a token.
	if check.IsBlank(value) {
		return Header{}, check.Invalid("headers", "header %s must not be blank", name)
	}
	if strings.ContainsFunc(value, func(r rune) bool { return r < ' ' || r > '~' }) {
		return Header{}, check.Invalid("headers",
			"header %s must be printable US-ASCII, with no line break or control character", name)
	}
	for _, segment := range headerSegment.FindAllString(" "+value, -1) {
		if len(segment) > maxHeaderLine {
			return Header{}, check.Invalid("headers",
				"header %s cannot be folded into lines of %d characters", name, maxHeaderLine)
		}
	}
	return Header{name: name, value: value}, nil
}

// Name is the field name as given.
func (h Header) Name() string { return h.name }

// Value is the field value as given.
func (h Header) Value() string { return h.value }

// String is the unfolded header line.
func (h Header) String() string { return h.name + ": " + h.value }

// checkHeaders refuses what a list of headers may not hold, whoever built the list.
func checkHeaders(headers []Header) error {
	seen := map[string]bool{}
	for _, h := range headers {
		if h.name == "" {
			return check.Invalid("headers", "a header must not be the zero value; use NewHeader")
		}
		// NewHeader admits only ASCII names, so this is exactly ignoring case.
		lower := strings.ToLower(h.name)
		if seen[lower] {
			return check.Invalid("headers", "header %s is repeated", h.name)
		}
		seen[lower] = true
	}
	return nil
}
