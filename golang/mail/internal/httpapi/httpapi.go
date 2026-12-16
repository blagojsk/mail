// Package httpapi is NOT API: the one HTTP exchange both API mailers (Brevo and Resend) make, so
// that the status mapping, the truncation of a provider's answer and the handling of a cancelled
// request exist once.
package httpapi

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/blagojsk/mail/golang/mail"
)

// maxErrorBodyLength is long enough to show the useful part of a provider's error payload (their
// errors are short JSON objects), short enough that a misbehaving stub or proxy returning something
// enormous cannot turn a refusal message into a memory problem. Counted in characters.
const maxErrorBodyLength = 500

// readLimit bounds what is read of an answer: 500 characters are at most 4 bytes each.
const readLimit = 4*maxErrorBodyLength + utf8.UTFMax

// NewClient builds the client a mailer uses when the consumer supplies none, with a dial timeout of
// timeout. It never follows a redirect: a 3xx from a provider is a refusal to be reported, not a
// reason to replay a request carrying an API key at whatever host it names.
func NewClient(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}).DialContext
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// Post sends body as JSON to url and maps the answer: anything outside 2xx becomes a
// [mail.TransportError] carrying the status and up to 500 characters of the provider's body, and a
// failure to complete the exchange becomes one carrying the cause.
//
// provider ("Brevo", "Resend") only words the messages. headers are written exactly as spelled,
// lower case included.
func Post(ctx context.Context, client *http.Client, provider, url string, headers [][2]string, body string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return mail.NewTransportError(provider+" request to "+url+" failed: "+err.Error(), err)
	}
	for _, header := range headers {
		// Assigned to the map, not Set: Set would capitalise "api-key" into "Api-Key". HTTP header
		// names are case-insensitive, but the wire should say what the provider documents.
		request.Header[header[0]] = []string{header[1]}
	}

	response, err := client.Do(request)
	if err != nil {
		// A cancelled caller is the closest thing Go has to the Java interrupt: the exchange was
		// abandoned, not refused, and the cause stays reachable with errors.Is(err, context.Canceled).
		if errors.Is(err, context.Canceled) {
			return mail.NewTransportError("interrupted while waiting for "+provider+" to respond", err)
		}
		return mail.NewTransportError(provider+" request to "+url+" failed: "+err.Error(), err)
	}
	defer func() { _ = response.Body.Close() }()

	// A truncated or failed read still shows the useful part of the answer.
	answer, _ := io.ReadAll(io.LimitReader(response.Body, readLimit))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return mail.NewTransportStatusError(
			provider+" answered "+strconv.Itoa(response.StatusCode)+": "+truncate(answer), response.StatusCode)
	}
	return nil
}

func truncate(body []byte) string {
	text := strings.ToValidUTF8(string(body), string(utf8.RuneError))
	if utf8.RuneCountInString(text) <= maxErrorBodyLength {
		return text
	}
	runes := []rune(text)
	return string(runes[:maxErrorBodyLength])
}
