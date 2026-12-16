package httpapi_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/blagojsk/mail/golang/mail"
	"github.com/blagojsk/mail/golang/mail/internal/httpapi"
)

type recordedRequest struct {
	Method string
	Path   string
	Header http.Header
	Body   string
}

// stub records every request and answers with a configurable status, body, Location and delay.
type stub struct {
	server *httptest.Server
	done   chan struct{}

	mu       sync.Mutex
	requests []recordedRequest
	status   int
	body     []byte
	location string
	delay    time.Duration

	arrived chan struct{}
}

func newStub(t *testing.T) *stub {
	t.Helper()
	s := &stub{status: 200, done: make(chan struct{}), arrived: make(chan struct{}, 64)}
	s.server = httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(s.server.Close)
	t.Cleanup(func() { close(s.done) }) // runs first: releases any handler still sleeping
	return s
}

func (s *stub) handle(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.requests = append(s.requests, recordedRequest{r.Method, r.URL.Path, r.Header.Clone(), string(body)})
	status, answer, location, delay := s.status, s.body, s.location, s.delay
	s.mu.Unlock()
	s.arrived <- struct{}{}

	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		}
	}
	if location != "" {
		w.Header().Set("Location", location)
	}
	w.WriteHeader(status)
	_, _ = w.Write(answer)
}

func (s *stub) answer(status int, body string) *stub {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.body = status, []byte(body)
	return s
}

func (s *stub) answerBytes(status int, body []byte) *stub {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.body = status, body
	return s
}

func (s *stub) redirect(status int, location string) *stub {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.location = status, location
	return s
}

func (s *stub) after(delay time.Duration) *stub {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.delay = delay
	return s
}

func (s *stub) all() []recordedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]recordedRequest(nil), s.requests...)
}

func (s *stub) url() string { return s.server.URL + "/path" }

func client(t *testing.T) *http.Client {
	t.Helper()
	return httpapi.NewClient(5 * time.Second)
}

func post(ctx context.Context, c *http.Client, url string) error {
	return httpapi.Post(ctx, c, "Acme", url, [][2]string{{"x-key", "k"}}, `{"a":1}`, 5*time.Second)
}

// transportError asserts err is a mail.TransportError and returns it.
func transportError(t *testing.T, err error) *mail.TransportError {
	t.Helper()
	var transport *mail.TransportError
	if !errors.As(err, &transport) {
		t.Fatalf("got %T (%v), want *mail.TransportError", err, err)
	}
	if !errors.Is(err, mail.ErrTransport) || !errors.Is(err, mail.ErrMail) {
		t.Errorf("a TransportError must match ErrTransport and ErrMail: %v", err)
	}
	return transport
}

func TestPostSuccess(t *testing.T) {
	for _, status := range []int{200, 201, 202, 204, 299} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			s := newStub(t).answer(status, "")

			err := post(context.Background(), client(t), s.url())

			if err != nil {
				t.Fatalf("Post: %v", err)
			}
			if got := len(s.all()); got != 1 {
				t.Errorf("the stub saw %d requests, want 1", got)
			}
		})
	}

	t.Run("a success answer is not read for anything", func(t *testing.T) {
		s := newStub(t).answerBytes(200, []byte("\xff\xfe not json at all"))

		if err := post(context.Background(), client(t), s.url()); err != nil {
			t.Fatalf("Post: %v", err)
		}
	})

	t.Run("the request is a POST of the exact body with the headers as given", func(t *testing.T) {
		s := newStub(t)

		err := httpapi.Post(context.Background(), client(t), "Acme", s.url(), [][2]string{
			{"x-key", "k"}, {"content-type", "application/json"}, {"accept", "application/json"},
		}, `{"a":"Здраво"}`, 5*time.Second)

		if err != nil {
			t.Fatalf("Post: %v", err)
		}
		requests := s.all()
		if len(requests) != 1 {
			t.Fatalf("the stub saw %d requests, want 1", len(requests))
		}
		request := requests[0]
		if request.Method != http.MethodPost || request.Path != "/path" {
			t.Errorf("request = %s %s, want POST /path", request.Method, request.Path)
		}
		if request.Body != `{"a":"Здраво"}` {
			t.Errorf("body = %q", request.Body)
		}
		for name, want := range map[string]string{
			"x-key": "k", "content-type": "application/json", "accept": "application/json",
		} {
			if got := request.Header.Get(name); got != want {
				t.Errorf("%s = %q, want %q", name, got, want)
			}
		}
	})

	t.Run("no headers is fine", func(t *testing.T) {
		s := newStub(t)

		if err := httpapi.Post(context.Background(), client(t), "Acme", s.url(), nil, "{}", 5*time.Second); err != nil {
			t.Fatalf("Post: %v", err)
		}
		if got := len(s.all()); got != 1 {
			t.Errorf("the stub saw %d requests, want 1", got)
		}
	})

	t.Run("header names are written exactly as spelled, lower case included", func(t *testing.T) {
		baseURL, head := rawServer(t)

		err := httpapi.Post(context.Background(), client(t), "Acme", baseURL+"/path", [][2]string{
			{"api-key", "k"}, {"authorization", "Bearer k"}, {"content-type", "application/json"},
		}, "{}", 5*time.Second)

		if err != nil {
			t.Fatalf("Post: %v", err)
		}
		raw := <-head
		for _, want := range []string{
			"POST /path HTTP/1.1\r\n",
			"\r\napi-key: k\r\n",
			"\r\nauthorization: Bearer k\r\n",
			"\r\ncontent-type: application/json\r\n",
		} {
			if !strings.Contains(raw, want) {
				t.Errorf("the request on the wire lacks %q:\n%s", want, raw)
			}
		}
		for _, canonical := range []string{"\r\nApi-Key:", "\r\nAuthorization:", "\r\nContent-Type:"} {
			if strings.Contains(raw, canonical) {
				t.Errorf("the request on the wire carries the canonicalised %q:\n%s", canonical, raw)
			}
		}
	})
}

func TestPostStatusError(t *testing.T) {
	t.Run("anything outside 2xx is a TransportError carrying the status and the answer", func(t *testing.T) {
		for _, status := range []int{300, 301, 400, 401, 404, 422, 429, 500, 503} {
			t.Run(strconv.Itoa(status), func(t *testing.T) {
				s := newStub(t).answer(status, `{"message":"no"}`)

				err := post(context.Background(), client(t), s.url())

				transport := transportError(t, err)
				if code, ok := transport.StatusCode(); !ok || code != status {
					t.Errorf("StatusCode() = %d, %v; want %d, true", code, ok, status)
				}
				if want := "Acme answered " + strconv.Itoa(status) + `: {"message":"no"}`; err.Error() != want {
					t.Errorf("message = %q, want %q", err.Error(), want)
				}
				if errors.Unwrap(err) != nil {
					t.Errorf("a status refusal has no cause, got %v", errors.Unwrap(err))
				}
			})
		}
	})

	t.Run("an empty answer", func(t *testing.T) {
		s := newStub(t).answer(500, "")

		err := post(context.Background(), client(t), s.url())

		transportError(t, err)
		if want := "Acme answered 500: "; err.Error() != want {
			t.Errorf("message = %q, want %q", err.Error(), want)
		}
	})

	t.Run("the provider's name only words the message", func(t *testing.T) {
		s := newStub(t).answer(400, "no")

		err := httpapi.Post(context.Background(), client(t), "Resend", s.url(), nil, "{}", 5*time.Second)

		if want := "Resend answered 400: no"; err == nil || err.Error() != want {
			t.Errorf("err = %v, want %q", err, want)
		}
	})
}

func TestPostTruncation(t *testing.T) {
	prefix := "Acme answered 400: "

	t.Run("an answer of exactly 500 characters is kept whole", func(t *testing.T) {
		s := newStub(t).answer(400, strings.Repeat("x", 500))

		err := post(context.Background(), client(t), s.url())

		if want := prefix + strings.Repeat("x", 500); err == nil || err.Error() != want {
			t.Errorf("message = %q, want %q", err, want)
		}
	})

	t.Run("501 characters are cut to 500", func(t *testing.T) {
		s := newStub(t).answer(400, strings.Repeat("x", 501))

		err := post(context.Background(), client(t), s.url())

		if want := prefix + strings.Repeat("x", 500); err == nil || err.Error() != want {
			t.Errorf("message = %q, want %q", err, want)
		}
	})

	t.Run("an enormous answer is cut to 500 characters", func(t *testing.T) {
		s := newStub(t).answer(500, strings.Repeat("x", 5<<20))

		err := post(context.Background(), client(t), s.url())

		want := "Acme answered 500: " + strings.Repeat("x", 500)
		if err == nil || err.Error() != want {
			t.Errorf("err = %v, want a message of %d bytes", err, len(want))
		}
	})

	// The limit counts characters, not bytes: 500 two-, three- and four-byte characters are each
	// kept whole, and a 501st is dropped, never a half of one.
	t.Run("multi-byte text is counted in runes and never cut inside a character", func(t *testing.T) {
		for name, character := range map[string]string{
			"two bytes (Cyrillic)":       "ж",
			"three bytes (euro sign)":    "€",
			"four bytes (emoji)":         "😀",
			"two bytes (Latin-1 é)":      "é",
			"three bytes (CJK):":         "日",
			"four bytes (Gothic 𐍈, SMP)": "𐍈",
		} {
			t.Run(name, func(t *testing.T) {
				for _, count := range []int{499, 500, 501, 600} {
					s := newStub(t).answer(400, strings.Repeat(character, count))

					err := post(context.Background(), client(t), s.url())

					kept := min(count, 500)
					want := prefix + strings.Repeat(character, kept)
					if err == nil {
						t.Fatalf("%d characters: Post succeeded", count)
					}
					if err.Error() != want {
						t.Fatalf("%d characters: message has %d runes, want %d runes of %q",
							count, utf8.RuneCountInString(err.Error())-utf8.RuneCountInString(prefix), kept, character)
					}
					if !utf8.ValidString(err.Error()) {
						t.Errorf("%d characters: the message is not valid UTF-8", count)
					}
				}
			})
		}
	})

	t.Run("the read limit falling inside a character leaves no broken one", func(t *testing.T) {
		// 1 + 600*4 bytes: the 2004-byte read limit ends three bytes into the 501st emoji.
		s := newStub(t).answer(400, "a"+strings.Repeat("😀", 600))

		err := post(context.Background(), client(t), s.url())

		if err == nil {
			t.Fatal("Post succeeded")
		}
		text := strings.TrimPrefix(err.Error(), prefix)
		if !utf8.ValidString(text) {
			t.Errorf("the message is not valid UTF-8: %q", text)
		}
		if got := utf8.RuneCountInString(text); got != 500 {
			t.Errorf("the message has %d characters, want 500", got)
		}
		if want := "a" + strings.Repeat("😀", 499); text != want {
			t.Errorf("text = %q, want 'a' and 499 emoji", text)
		}
	})

	t.Run("invalid UTF-8 in an answer becomes the replacement character", func(t *testing.T) {
		s := newStub(t).answerBytes(500, []byte("bad \xff\xfe bytes \xc3"))

		err := post(context.Background(), client(t), s.url())

		if err == nil {
			t.Fatal("Post succeeded")
		}
		if !utf8.ValidString(err.Error()) {
			t.Errorf("the message is not valid UTF-8: %q", err.Error())
		}
		if want := "Acme answered 500: bad \uFFFD bytes \uFFFD"; err.Error() != want {
			t.Errorf("message = %q, want %q", err.Error(), want)
		}
	})

	t.Run("a long answer of invalid UTF-8 is still cut to 500 characters", func(t *testing.T) {
		s := newStub(t).answerBytes(500, []byte(strings.Repeat("a\xff", 400)))

		err := post(context.Background(), client(t), s.url())

		if err == nil {
			t.Fatal("Post succeeded")
		}
		text := strings.TrimPrefix(err.Error(), "Acme answered 500: ")
		if !utf8.ValidString(text) {
			t.Errorf("the message is not valid UTF-8")
		}
		if want := strings.Repeat("a\uFFFD", 250); text != want {
			t.Errorf("text has %d characters, want 500 (250 x a + replacement)", utf8.RuneCountInString(text))
		}
	})
}

func TestPostCancellationAndTimeout(t *testing.T) {
	t.Run("a context cancelled before Post is an interruption, not a refusal", func(t *testing.T) {
		s := newStub(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := post(ctx, client(t), s.url())

		transport := transportError(t, err)
		if want := "interrupted while waiting for Acme to respond"; err.Error() != want {
			t.Errorf("message = %q, want %q", err.Error(), want)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("errors.Is(err, context.Canceled) = false for %v", err)
		}
		if code, ok := transport.StatusCode(); ok {
			t.Errorf("StatusCode() = %d, true; an interruption has no status", code)
		}
		if got := len(s.all()); got != 0 {
			t.Errorf("the stub saw %d requests, want none", got)
		}
	})

	t.Run("a context cancelled while waiting for the answer", func(t *testing.T) {
		s := newStub(t).after(30 * time.Second)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			<-s.arrived
			cancel()
		}()

		err := post(ctx, client(t), s.url())

		transportError(t, err)
		if want := "interrupted while waiting for Acme to respond"; err.Error() != want {
			t.Errorf("message = %q, want %q", err.Error(), want)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("errors.Is(err, context.Canceled) = false for %v", err)
		}
	})

	t.Run("the interruption names the provider it was waiting for", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := httpapi.Post(ctx, client(t), "Resend", "http://127.0.0.1:1/x", nil, "{}", 5*time.Second)

		if want := "interrupted while waiting for Resend to respond"; err == nil || err.Error() != want {
			t.Errorf("err = %v, want %q", err, want)
		}
	})

	t.Run("the timeout bounds the whole exchange", func(t *testing.T) {
		s := newStub(t).after(30 * time.Second)
		started := time.Now()

		err := httpapi.Post(context.Background(), client(t), "Acme", s.url(), nil, "{}", 200*time.Millisecond)

		transportError(t, err)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("errors.Is(err, context.DeadlineExceeded) = false for %v", err)
		}
		if errors.Is(err, context.Canceled) {
			t.Errorf("a timeout is not a cancellation: %v", err)
		}
		if !strings.HasPrefix(err.Error(), "Acme request to "+s.url()+" failed: ") {
			t.Errorf("message = %q", err.Error())
		}
		if strings.Contains(err.Error(), "interrupted") {
			t.Errorf("a timeout is not an interruption: %q", err.Error())
		}
		if elapsed := time.Since(started); elapsed > 10*time.Second {
			t.Errorf("Post took %v with a 200ms timeout", elapsed)
		}
	})

	t.Run("a caller's own deadline is a failure with the cause, not an interruption", func(t *testing.T) {
		s := newStub(t).after(30 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()

		err := post(ctx, client(t), s.url())

		transportError(t, err)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("errors.Is(err, context.DeadlineExceeded) = false for %v", err)
		}
		if strings.Contains(err.Error(), "interrupted") {
			t.Errorf("a deadline is not an interruption: %q", err.Error())
		}
	})

	t.Run("a shorter caller deadline wins over a longer timeout", func(t *testing.T) {
		s := newStub(t).after(30 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		started := time.Now()

		err := httpapi.Post(ctx, client(t), "Acme", s.url(), nil, "{}", time.Minute)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v, want DeadlineExceeded", err)
		}
		if elapsed := time.Since(started); elapsed > 10*time.Second {
			t.Errorf("Post took %v", elapsed)
		}
	})
}

func TestPostConnectionFailure(t *testing.T) {
	t.Run("an unreachable server is a TransportError with a network cause", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		address := listener.Addr().String()
		if err := listener.Close(); err != nil {
			t.Fatalf("close: %v", err)
		}

		err = post(context.Background(), client(t), "http://"+address+"/path")

		transport := transportError(t, err)
		var network net.Error
		if cause := errors.Unwrap(transport); cause == nil || !errors.As(cause, &network) {
			t.Errorf("cause = %T (%v), want a net.Error", cause, cause)
		}
		if _, ok := transport.StatusCode(); ok {
			t.Error("an unreachable server has no status")
		}
		if want := "Acme request to http://" + address + "/path failed: "; !strings.HasPrefix(err.Error(), want) {
			t.Errorf("message = %q, want prefix %q", err.Error(), want)
		}
	})

	t.Run("a server that hangs up without answering", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		t.Cleanup(func() { _ = listener.Close() })
		go func() {
			for {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				_ = conn.Close()
			}
		}()

		err = post(context.Background(), client(t), "http://"+listener.Addr().String()+"/path")

		transport := transportError(t, err)
		if errors.Unwrap(transport) == nil {
			t.Error("the TransportError has no cause")
		}
	})
}

func TestPostBadURL(t *testing.T) {
	for name, url := range map[string]string{
		"no scheme":             "://missing",
		"a space in the host":   "http://bad host/x",
		"a control character":   "http://example.com/\x7f",
		"an unsupported scheme": "ftp://example.com/x",
		"an empty URL":          "",
		"no host":               "http:///x",
	} {
		t.Run(name, func(t *testing.T) {
			err := post(context.Background(), client(t), url)

			transport := transportError(t, err)
			if errors.Unwrap(transport) == nil {
				t.Error("the TransportError has no cause")
			}
			if _, ok := transport.StatusCode(); ok {
				t.Error("a bad URL has no status")
			}
			if want := "Acme request to " + url + " failed: "; !strings.HasPrefix(err.Error(), want) {
				t.Errorf("message = %q, want prefix %q", err.Error(), want)
			}
		})
	}
}

func TestNewClient(t *testing.T) {
	t.Run("a 3xx is reported as a refusal and never followed", func(t *testing.T) {
		for _, status := range []int{301, 302, 303, 307, 308} {
			t.Run(strconv.Itoa(status), func(t *testing.T) {
				target := newStub(t)
				s := newStub(t).redirect(status, target.server.URL+"/elsewhere")

				err := httpapi.Post(context.Background(), client(t), "Acme", s.url(),
					[][2]string{{"api-key", "secret"}}, "{}", 5*time.Second)

				transport := transportError(t, err)
				if code, ok := transport.StatusCode(); !ok || code != status {
					t.Errorf("StatusCode() = %d, %v; want %d, true", code, ok, status)
				}
				if want := "Acme answered " + strconv.Itoa(status) + ": "; err.Error() != want {
					t.Errorf("message = %q, want %q", err.Error(), want)
				}
				if requests := target.all(); len(requests) != 0 {
					t.Errorf("the redirect target received %d requests, want none: %+v", len(requests), requests)
				}
				if got := len(s.all()); got != 1 {
					t.Errorf("the origin saw %d requests, want 1", got)
				}
			})
		}
	})

	t.Run("the client itself returns the 3xx response", func(t *testing.T) {
		target := newStub(t)
		s := newStub(t).redirect(302, target.server.URL+"/elsewhere")

		response, err := client(t).Post(s.url(), "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatalf("Post: %v", err)
		}
		defer func() { _ = response.Body.Close() }()

		if response.StatusCode != 302 {
			t.Errorf("status = %d, want 302", response.StatusCode)
		}
		if got := len(target.all()); got != 0 {
			t.Errorf("the redirect target received %d requests", got)
		}
	})

	t.Run("CheckRedirect stops at the last response", func(t *testing.T) {
		c := client(t)

		if c.CheckRedirect == nil {
			t.Fatal("CheckRedirect is not set, so redirects would be followed")
		}
		if err := c.CheckRedirect(&http.Request{}, nil); !errors.Is(err, http.ErrUseLastResponse) {
			t.Errorf("CheckRedirect = %v, want http.ErrUseLastResponse", err)
		}
	})

	t.Run("its transport is its own, not the process-wide default", func(t *testing.T) {
		c := client(t)

		transport, ok := c.Transport.(*http.Transport)
		if !ok {
			t.Fatalf("Transport is %T, want *http.Transport", c.Transport)
		}
		if c.Transport == http.DefaultTransport {
			t.Error("the client shares http.DefaultTransport, so setting its dialer would change every client")
		}
		if transport.DialContext == nil {
			t.Error("DialContext is not set, so the timeout is not a dial timeout")
		}
	})

	t.Run("each call builds a separate client", func(t *testing.T) {
		first, second := httpapi.NewClient(time.Second), httpapi.NewClient(time.Second)
		if first == second {
			t.Error("NewClient returned the same client twice")
		}
	})

	t.Run("the timeout is the dial timeout", func(t *testing.T) {
		// 192.0.2.0/24 is TEST-NET-1: nothing answers, so a dial either times out or is refused
		// at once by a sandbox with no route; both are a failed exchange, and a hang would not be.
		c := httpapi.NewClient(200 * time.Millisecond)
		started := time.Now()

		err := httpapi.Post(context.Background(), c, "Acme", "http://192.0.2.1:81/x", nil, "{}", 30*time.Second)

		transportError(t, err)
		if elapsed := time.Since(started); elapsed > 20*time.Second {
			t.Errorf("Post took %v with a 200ms dial timeout", elapsed)
		}
	})
}

// rawServer accepts exactly one connection and records the request exactly as it came off the
// socket, which net/http on the server side would hide by canonicalising header names.
func rawServer(t *testing.T) (baseURL string, head <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	received := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		reader := bufio.NewReader(conn)
		var raw strings.Builder
		length := 0
		for {
			line, err := reader.ReadString('\n')
			raw.WriteString(line)
			if err != nil || line == "\r\n" {
				break
			}
			if name, value, ok := strings.Cut(line, ":"); ok && strings.EqualFold(name, "content-length") {
				length, _ = strconv.Atoi(strings.TrimSpace(value))
			}
		}
		body := make([]byte, length)
		_, _ = io.ReadFull(reader, body)
		raw.Write(body)
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		received <- raw.String()
	}()
	return "http://" + listener.Addr().String(), received
}
