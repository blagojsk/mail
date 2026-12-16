package smtp_test

// The test SMTP server and the MIME reading helpers shared by this package's tests.
//
// The server is github.com/emersion/go-smtp, a real RFC 5321 implementation written independently of
// the client under test (net/smtp plus this package's own message builder). It is the stand-in for
// the Java tests' GreenMail: the code under test is checked against another implementation of the
// protocol, and every assertion is on what that server actually received on the wire, never on a
// round trip through this package's own code.
//
// github.com/emersion/go-smtp and github.com/emersion/go-sasl are TEST-ONLY dependencies: they are
// imported from _test.go files and nowhere else.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	netmail "net/mail"
	"net/textproto"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gosasl "github.com/emersion/go-sasl"
	gosmtp "github.com/emersion/go-smtp"
)

// delivery is one message as the server received it.
type delivery struct {
	// MailFrom is the envelope sender (MAIL FROM), without the angle brackets.
	MailFrom string
	// Recipients are the envelope recipients (RCPT TO), in the order they were given.
	Recipients []string
	// Data is the raw DATA payload, dot-unstuffed, with CRLF line endings as they were sent.
	Data []byte
	// TLS reports whether the session the message arrived on was TLS-protected.
	TLS bool
	// AuthIdentity is the username the session authenticated as, or "" when it did not.
	AuthIdentity string
	// AuthMechanism is the SASL mechanism used, or "".
	AuthMechanism string
	// AuthOverTLS reports whether the AUTH exchange itself happened inside TLS.
	AuthOverTLS bool
}

type serverSettings struct {
	username, password string
	mechanisms         []string
	startTLS           bool
	insecureAuth       bool
	requireAuth        bool
	refuseAt           string
	stallInData        bool
}

// serverOption configures a [testServer].
type serverOption func(*serverSettings)

// withAuth makes the server accept exactly this username and password, offering AUTH PLAIN and
// AUTH LOGIN (see [withMechanisms]). A client that sends no AUTH is still accepted unless
// [withRequiredAuth] is given, which is the shape GreenMail had.
func withAuth(username, password string) serverOption {
	return func(s *serverSettings) { s.username, s.password = username, password }
}

// withMechanisms sets the AUTH mechanisms the server advertises, among PLAIN and LOGIN; any other
// name is advertised but unusable. It only matters together with [withAuth].
func withMechanisms(mechanisms ...string) serverOption {
	return func(s *serverSettings) { s.mechanisms = mechanisms }
}

// withSTARTTLS makes the server advertise STARTTLS and upgrade with a freshly generated self-signed
// certificate for 127.0.0.1 and localhost (testServer.pool trusts it). AUTH is then only advertised
// inside TLS, as every real submission server does, unless [withInsecureAuth] is also given.
func withSTARTTLS() serverOption {
	return func(s *serverSettings) { s.startTLS = true }
}

// withInsecureAuth advertises AUTH before the STARTTLS upgrade too.
func withInsecureAuth() serverOption {
	return func(s *serverSettings) { s.insecureAuth = true }
}

// withRequiredAuth refuses MAIL FROM from a session that has not authenticated.
func withRequiredAuth() serverOption {
	return func(s *serverSettings) { s.requireAuth = true }
}

// refusingAt makes the server answer 550 at the named stage: "mail", "rcpt" or "data".
func refusingAt(stage string) serverOption {
	return func(s *serverSettings) { s.refuseAt = stage }
}

// stallingInData makes the server accept the message body and then never answer, until the server
// is closed. Used to cancel and time out a send that is mid-conversation.
func stallingInData() serverOption {
	return func(s *serverSettings) { s.stallInData = true }
}

// testServer is an in-process SMTP server on 127.0.0.1, on a port the operating system chose.
type testServer struct {
	// Host is always 127.0.0.1; Port is the port to give the client.
	Host string
	Port int
	// Pool trusts the server's self-signed certificate; empty for a server without STARTTLS.
	Pool *x509.CertPool

	settings     serverSettings
	server       *gosmtp.Server
	accepted     atomic.Int32
	authAttempts atomic.Int32

	mu         sync.Mutex
	deliveries []delivery

	// inData receives one value when a session reaches DATA with stallingInData; release unblocks it.
	inData      chan struct{}
	release     chan struct{}
	releaseOnce sync.Once
}

// newServer starts a server and stops it when the test ends.
func newServer(t *testing.T, options ...serverOption) *testServer {
	t.Helper()
	s := &testServer{
		Host:    "127.0.0.1",
		Pool:    x509.NewCertPool(),
		inData:  make(chan struct{}, 8),
		release: make(chan struct{}),
	}
	for _, option := range options {
		option(&s.settings)
	}
	if s.settings.mechanisms == nil {
		s.settings.mechanisms = []string{"PLAIN", "LOGIN"}
	}

	server := gosmtp.NewServer(&backend{server: s})
	server.Domain = "localhost"
	server.ReadTimeout = 20 * time.Second
	server.WriteTimeout = 20 * time.Second
	server.AllowInsecureAuth = !s.settings.startTLS || s.settings.insecureAuth
	server.ErrorLog = discardLog{}
	if s.settings.startTLS {
		certificate, pool := newCertificate(t)
		s.Pool = pool
		server.TLSConfig = &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
	}
	s.server = server

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	s.Port = listener.Addr().(*net.TCPAddr).Port
	go func() { _ = server.Serve(&countingListener{Listener: listener, accepted: &s.accepted}) }()
	t.Cleanup(s.close)
	return s
}

func (s *testServer) close() {
	s.releaseOnce.Do(func() { close(s.release) })
	_ = s.server.Close()
}

// Connections is how many TCP connections the server has accepted.
func (s *testServer) Connections() int { return int(s.accepted.Load()) }

// AuthAttempts is how many AUTH commands reached the server, whatever their outcome.
func (s *testServer) AuthAttempts() int { return int(s.authAttempts.Load()) }

// RequireNoConnections fails if the server was connected to at all. It waits a moment first: a
// client that connected would otherwise only be counted once the accept loop had run.
func (s *testServer) RequireNoConnections(t *testing.T) {
	t.Helper()
	time.Sleep(150 * time.Millisecond)
	if n := s.Connections(); n != 0 {
		t.Fatalf("the server accepted %d connections, want none", n)
	}
}

// Deliveries is a snapshot of the messages received so far.
func (s *testServer) Deliveries() []delivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]delivery(nil), s.deliveries...)
}

// Only is the one message the server received; the test fails if there is not exactly one.
func (s *testServer) Only(t *testing.T) delivery {
	t.Helper()
	got := s.Deliveries()
	if len(got) != 1 {
		t.Fatalf("the server received %d messages, want exactly 1", len(got))
	}
	return got[0]
}

// RequireNone fails the test if the server received any message.
func (s *testServer) RequireNone(t *testing.T) {
	t.Helper()
	if got := s.Deliveries(); len(got) != 0 {
		t.Fatalf("the server received %d messages, want none", len(got))
	}
}

type discardLog struct{}

func (discardLog) Printf(string, ...any) {}
func (discardLog) Println(...any)        {}

type countingListener struct {
	net.Listener
	accepted *atomic.Int32
}

func (l *countingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err == nil {
		l.accepted.Add(1)
	}
	return conn, err
}

type backend struct{ server *testServer }

func (b *backend) NewSession(conn *gosmtp.Conn) (gosmtp.Session, error) {
	return &session{server: b.server, conn: conn}, nil
}

// session is one SMTP conversation. The server calls NewSession again after STARTTLS, so a session
// never outlives the TLS upgrade it began before.
type session struct {
	server *testServer
	conn   *gosmtp.Conn

	from       string
	recipients []string

	authIdentity  string
	authMechanism string
	authOverTLS   bool
}

func (s *session) isTLS() bool {
	_, ok := s.conn.TLSConnectionState()
	return ok
}

func (s *session) AuthMechanisms() []string {
	if s.server.settings.username == "" {
		return nil
	}
	return s.server.settings.mechanisms
}

func (s *session) Auth(mechanism string) (gosasl.Server, error) {
	s.server.authAttempts.Add(1)
	if s.server.settings.username == "" || !contains(s.server.settings.mechanisms, mechanism) {
		return nil, gosmtp.ErrAuthUnknownMechanism
	}
	check := func(username, password string) error {
		if !equal(username, s.server.settings.username) || !equal(password, s.server.settings.password) {
			return gosmtp.ErrAuthFailed
		}
		s.authIdentity, s.authMechanism, s.authOverTLS = username, mechanism, s.isTLS()
		return nil
	}
	switch mechanism {
	case "PLAIN":
		return gosasl.NewPlainServer(func(_, username, password string) error {
			return check(username, password)
		}), nil
	case "LOGIN":
		return &loginServer{check: check}, nil
	default:
		return nil, gosmtp.ErrAuthUnknownMechanism
	}
}

func (s *session) Reset() { s.from, s.recipients = "", nil }

func (s *session) Logout() error { return nil }

func (s *session) Mail(from string, _ *gosmtp.MailOptions) error {
	if s.server.settings.requireAuth && s.authIdentity == "" {
		return gosmtp.ErrAuthRequired
	}
	if s.server.settings.refuseAt == "mail" {
		return refusal()
	}
	s.from = from
	return nil
}

func (s *session) Rcpt(to string, _ *gosmtp.RcptOptions) error {
	if s.server.settings.refuseAt == "rcpt" {
		return refusal()
	}
	s.recipients = append(s.recipients, to)
	return nil
}

func (s *session) Data(r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if s.server.settings.stallInData {
		s.server.inData <- struct{}{}
		<-s.server.release
		return errors.New("server closed")
	}
	if s.server.settings.refuseAt == "data" {
		return refusal()
	}
	s.server.mu.Lock()
	defer s.server.mu.Unlock()
	s.server.deliveries = append(s.server.deliveries, delivery{
		MailFrom:      s.from,
		Recipients:    append([]string(nil), s.recipients...),
		Data:          data,
		TLS:           s.isTLS(),
		AuthIdentity:  s.authIdentity,
		AuthMechanism: s.authMechanism,
		AuthOverTLS:   s.authOverTLS,
	})
	return nil
}

func refusal() error {
	return &gosmtp.SMTPError{Code: 550, EnhancedCode: gosmtp.EnhancedCode{5, 7, 1}, Message: "refused by the test server"}
}

// loginServer is SASL LOGIN (the de-facto Microsoft draft): the server asks for the username, then
// for the password. go-sasl ships only the client half.
type loginServer struct {
	check    func(username, password string) error
	username string
	step     int
}

func (l *loginServer) Next(response []byte) (challenge []byte, done bool, err error) {
	switch l.step {
	case 0:
		if response != nil { // an initial response carries the username
			l.username = string(response)
			l.step = 2
			return []byte("Password:"), false, nil
		}
		l.step = 1
		return []byte("Username:"), false, nil
	case 1:
		l.username = string(response)
		l.step = 2
		return []byte("Password:"), false, nil
	default:
		return nil, true, l.check(l.username, string(response))
	}
}

func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// newCertificate generates a self-signed certificate for 127.0.0.1 and localhost, and a pool that
// trusts it.
func newCertificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generating a key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "mail test server"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("creating a certificate: %v", err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parsing the certificate: %v", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(parsed)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

// closedPort is a local port nothing listens on: it is grabbed by listening and closing, which gives
// a fast, deterministic "connection refused" instead of a timeout against an address that may or may
// not be routable.
func closedPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatalf("closing: %v", err)
	}
	return port
}

// --- reading what the server received ---------------------------------------------------------

// entity is one MIME entity of a received message: its headers, the body exactly as it travelled
// and, for a multipart, its children.
type entity struct {
	header    textproto.MIMEHeader
	mediaType string
	params    map[string]string
	raw       []byte
	parts     []*entity
}

// parseMessage reads the raw DATA of a delivery with net/mail, mime and mime/multipart, which are
// independent of the code that wrote it.
func parseMessage(t *testing.T, data []byte) *entity {
	t.Helper()
	message, err := netmail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the received data is not an RFC 5322 message: %v\n%s", err, data)
	}
	return parseEntity(t, textproto.MIMEHeader(message.Header), message.Body)
}

func parseEntity(t *testing.T, header textproto.MIMEHeader, body io.Reader) *entity {
	t.Helper()
	contentType := header.Get("Content-Type")
	if contentType == "" {
		contentType = "text/plain; charset=us-ascii" // RFC 2045 section 5.2
	}
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		t.Fatalf("Content-Type %q does not parse: %v", contentType, err)
	}
	e := &entity{header: header, mediaType: mediaType, params: params}
	if !strings.HasPrefix(mediaType, "multipart/") {
		if e.raw, err = io.ReadAll(body); err != nil {
			t.Fatalf("reading a body: %v", err)
		}
		return e
	}
	reader := multipart.NewReader(body, params["boundary"])
	for {
		// The raw part: NextPart would decode quoted-printable and hide the header saying so.
		part, err := reader.NextRawPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("reading a multipart body: %v", err)
		}
		e.parts = append(e.parts, parseEntity(t, part.Header, part))
	}
	return e
}

// encoding is the Content-Transfer-Encoding, lower-cased; "7bit" when absent (RFC 2045 section 6.1).
func (e *entity) encoding() string {
	if value := strings.ToLower(strings.TrimSpace(e.header.Get("Content-Transfer-Encoding"))); value != "" {
		return value
	}
	return "7bit"
}

// decoded undoes the transfer encoding.
func (e *entity) decoded(t *testing.T) []byte {
	t.Helper()
	switch e.encoding() {
	case "7bit", "8bit", "binary":
		return e.raw
	case "quoted-printable":
		out, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(e.raw)))
		if err != nil {
			t.Fatalf("decoding quoted-printable: %v", err)
		}
		return out
	case "base64":
		compact := strings.Map(func(r rune) rune {
			if r == '\r' || r == '\n' || r == ' ' {
				return -1
			}
			return r
		}, string(e.raw))
		out, err := base64.StdEncoding.DecodeString(compact)
		if err != nil {
			t.Fatalf("decoding base64: %v", err)
		}
		return out
	default:
		t.Fatalf("unknown Content-Transfer-Encoding %q", e.encoding())
		return nil
	}
}

// text is the decoded body as a string.
func (e *entity) text(t *testing.T) string {
	t.Helper()
	return string(e.decoded(t))
}

// requireParts fails unless this is a multipart of the given media type with n parts.
func (e *entity) requireParts(t *testing.T, mediaType string, n int) {
	t.Helper()
	if e.mediaType != mediaType {
		t.Fatalf("media type = %q, want %q", e.mediaType, mediaType)
	}
	if len(e.parts) != n {
		t.Fatalf("%s has %d parts, want %d", mediaType, len(e.parts), n)
	}
}

// requireText fails unless this is a single text part of that subtype in UTF-8.
func (e *entity) requireText(t *testing.T, subtype string) {
	t.Helper()
	if want := "text/" + subtype; e.mediaType != want {
		t.Fatalf("media type = %q, want %q", e.mediaType, want)
	}
	if charset := e.params["charset"]; !strings.EqualFold(charset, "UTF-8") {
		t.Fatalf("charset = %q, want UTF-8", charset)
	}
}

// decodeHeader decodes RFC 2047 encoded words in an unstructured header value.
func decodeHeader(t *testing.T, value string) string {
	t.Helper()
	decoded, err := new(mime.WordDecoder).DecodeHeader(value)
	if err != nil {
		t.Fatalf("decoding header %q: %v", value, err)
	}
	return decoded
}

// subjectOf is the decoded Subject of a received message.
func subjectOf(t *testing.T, data []byte) string {
	t.Helper()
	return decodeHeader(t, parseMessage(t, data).header.Get("Subject"))
}

// addresses reads an address-list header of the message; net/mail decodes RFC 2047 in display names.
func addresses(t *testing.T, e *entity, name string) []*netmail.Address {
	t.Helper()
	list, err := netmail.Header(e.header).AddressList(name)
	if err != nil {
		t.Fatalf("header %s does not parse as an address list: %v", name, err)
	}
	return list
}

// hasHeader reports whether the message carries the header at all.
func (e *entity) hasHeader(name string) bool {
	_, ok := e.header[textproto.CanonicalMIMEHeaderKey(name)]
	return ok
}

// rawHeaderBlock is the header section of the wire data, before the first blank line.
func rawHeaderBlock(data []byte) string {
	block, _, _ := strings.Cut(string(data), "\r\n\r\n")
	return block
}

// requireCleanWire fails unless the DATA is what SMTP can carry without surprises: only ASCII, only
// CRLF line endings, no line over the 998 characters RFC 5321 allows.
func requireCleanWire(t *testing.T, data []byte) {
	t.Helper()
	for i, b := range data {
		if b >= 0x80 {
			t.Fatalf("byte %d of the DATA is 0x%02x: not 7-bit clean", i, b)
		}
		if b == '\n' && (i == 0 || data[i-1] != '\r') {
			t.Fatalf("bare LF at byte %d of the DATA", i)
		}
		if b == '\r' && (i+1 == len(data) || data[i+1] != '\n') {
			t.Fatalf("bare CR at byte %d of the DATA", i)
		}
	}
	for _, line := range strings.Split(string(data), "\r\n") {
		if len(line) > 998 {
			t.Fatalf("a line of %d characters on the wire, over the 998 SMTP allows", len(line))
		}
	}
}

// sendResult runs send on its own goroutine so a test can wait with a deadline and a hung client
// fails the test instead of hanging it.
func sendResult(send func() error) <-chan error {
	done := make(chan error, 1)
	go func() { done <- send() }()
	return done
}

func awaitResult(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(30 * time.Second):
		t.Fatal("Send did not return")
		return nil
	}
}
