# Go

## Purpose
The Go module in `golang/`: its packages, its dependency and error rules, where it differs from the Java library, and
its gates.

## Requirements

### Requirement: One Go module mirrors the contract package for package
The repository SHALL hold one Go module, `github.com/blagojsk/mail/golang`, in `golang/`, whose packages mirror
the Maven modules: `mail`, `mail/brevo`, `mail/resend`, `mail/smtp` and `mail/config`. `mail` and `mail/config` SHALL
NOT import the SMTP package, so a consumer of an HTTP provider links no SMTP client. Its tags are `golang/vX.Y.Z`,
because the module lives in a sub-directory.

#### Scenario: A consumer of an HTTP provider does not link an SMTP client
- **WHEN** a program imports `mail`, `mail/brevo` and `mail/config`
- **THEN** `net/smtp` is not in its dependency graph

#### Scenario: Every Java public type has a Go counterpart
- **WHEN** the Go packages are compared with the public types of `mail-core` and `mail-smtp`
- **THEN** each public type and each behaviour has a counterpart, except the Spring-only beans (the autoconfigurations
  and `MailProperties`)

### Requirement: The runtime has no third-party dependency
No non-test file SHALL import a third-party module. A third-party module SHALL be named on this page with its reason
before it enters `go.mod`; today the only ones are `github.com/emersion/go-smtp` and `github.com/emersion/go-sasl`,
imported from `_test.go` files only, as the in-process SMTP server of the SMTP tests. Both are MIT-licensed. A
consumer's module graph lists them, but no consumer binary links them.

#### Scenario: go.mod lists only the SMTP test server's modules
- **WHEN** `go.mod` is read
- **THEN** the only requirements are `go-smtp` and `go-sasl`
- **AND** no file outside `_test.go` imports them

### Requirement: Construction refusals match ErrInvalid and send failures match ErrMail
A constructor that refuses its input SHALL return an error matching `mail.ErrInvalid` and not `mail.ErrMail`. Everything
`Mailer.Send` returns on purpose SHALL match `mail.ErrMail`, be a `*TemplateNotFoundError`, `*TemplateRenderingError` or
`*TransportError`, and match its own sentinel too. Nothing SHALL be swallowed.

#### Scenario: A refused address is ErrInvalid, not ErrMail
- **WHEN** `NewMail` is given a recipient that is not `local@domain`
- **THEN** the error matches `ErrInvalid` and does not match `ErrMail`

#### Scenario: A missing template is ErrMail and ErrTemplateNotFound
- **WHEN** the catalogue resolves nothing
- **THEN** `Send` returns an error matching `ErrMail` and `ErrTemplateNotFound`, and `errors.As` reads the id and locale

#### Scenario: A cancelled context is a transport error
- **WHEN** the context is cancelled while an HTTP provider is being waited on
- **THEN** the error is a `*TransportError` and `errors.Is(err, context.Canceled)` holds

### Requirement: The Go module behaves as the Java library does, except where recorded
The Go module SHALL answer identically to the Java library for the vectors in `testdata/conformance.json` (language
tags, HTML and JSON escaping, rendering, extra-header refusals, the exact Brevo and Resend request bodies) and carry over the `contract`,
`rendering` and `transports` requirements, except where the scenarios below record a difference. `Send` SHALL take a
`context.Context`, and a cancelled one SHALL surface as a `*TransportError` wrapping the context error.

#### Scenario: The shared vectors are answered the same
- **WHEN** the conformance vectors are run
- **THEN** every language tag, escape, rendering, header refusal and request body equals the vector's expected value

#### Scenario: A malformed tail on a language tag is refused
- **WHEN** `NewMail` is given `en-US-` followed by a malformed subtag
- **THEN** it is refused with `ErrInvalid`

#### Scenario: A nil map or list means none
- **WHEN** a mail is built with a nil variables map or a nil attachment list
- **THEN** it has none, and there is no null-argument refusal

#### Scenario: Blank is the Java isBlank
- **WHEN** a value holds only U+00A0, or only U+001F
- **THEN** it is not blank in the first case and blank in the second, as in Java

#### Scenario: Secrets are masked under every verb
- **WHEN** a config or a mailer is formatted with %v, %+v, %s or %#v
- **THEN** no API key, username or password appears, and an attachment prints by size

#### Scenario: Required variables come in first-appearance order
- **WHEN** `RequiredVariables` is called for a template
- **THEN** the names are returned once each in the order they first appear

#### Scenario: SMTP differences are the recorded ones
- **WHEN** an SMTP mailer verifies a server certificate, or the server offers DIGEST-MD5, NTLM or XOAUTH2 only
- **THEN** the host name is verified, `smtp.WithTLSConfig` supplies a private CA, and authentication is refused for
  those three mechanisms

#### Scenario: Extra headers are a slice
- **WHEN** a mail is given extra headers
- **THEN** they are `[]Header`, built by `NewHeader`, where Java takes a `Map<String, String>`, since a Go map has no
  order; `WithHeaders`, on `Mail` and on `RenderedMail`, refuses a zero `Header` and a repeated name

### Requirement: SMTP keeps the wire facts of the Java mailer
`smtp.Mailer` SHALL write `From` as the mail's `Sender` else the config's From, keep the envelope sender as the config's
From always, and shape the MIME as the `transports` spec says. A non-ASCII subject or display name SHALL travel as an
RFC 2047 encoded word, a non-ASCII filename as RFC 2231. With `StartTLSRequired` a server that does not offer STARTTLS
SHALL be refused, with nothing sent.

#### Scenario: The envelope sender stays the config's From
- **WHEN** a mail carries its own `Sender`
- **THEN** the server receives that address in `From` and the config's From in `MAIL FROM`

#### Scenario: STARTTLS required against a plain server sends nothing
- **WHEN** `StartTLSRequired` is set and the server advertises no STARTTLS
- **THEN** `Send` returns a `*TransportError` whose cause names STARTTLS
- **AND** the server received no message

#### Scenario: A long Cyrillic subject is folded and decodes back
- **WHEN** the subject is longer than a line
- **THEN** every header line is at most 78 characters and the decoded subject equals the original

### Requirement: The selection precedence lives in mail/config
`config.NewMailer` SHALL choose exactly one mailer: SMTP when `Host`, `From` and an SMTP factory are present; else a
refusal, `config.ErrBothProviders`, when both API keys are set; else Brevo, else Resend, each with `From`; else the
`LoggingMailer` with a `WARN` naming what is missing. A variable set but empty SHALL count as unset.

#### Scenario: SMTP outranks both API keys
- **WHEN** host, from, and an API key are set and the SMTP factory was supplied
- **THEN** the SMTP mailer is built

#### Scenario: Both API keys fail even without a From
- **WHEN** both API keys are set and `From` is empty
- **THEN** `NewMailer` returns `ErrBothProviders`

#### Scenario: A host without the SMTP factory logs instead
- **WHEN** `Host` and `From` are set, no API key is set and no SMTP factory was supplied
- **THEN** a `LoggingMailer` is returned and a `WARN` names the missing SMTP wiring

#### Scenario: A present but empty variable is unset
- **WHEN** `MAIL_HOST` is set to the empty string
- **THEN** `Properties.Host` is empty

### Requirement: The Go gates
Every change SHALL pass `gofmt -l` (empty), `go vet`, the pinned `staticcheck`, `go test -race` with at least 90%
statement coverage in every package, measured per package by `golang/scripts/coverage-floor.sh`, and the pinned
`govulncheck`. The floor SHALL NOT be lowered; a change that cannot clear it needs tests. No test SHALL reach a live
provider or a real relay: the HTTP mailers are tested against `httptest` and the SMTP mailer against an in-process
server.

#### Scenario: A package below the floor fails the script
- **WHEN** a package's coverage is below 90%
- **THEN** `coverage-floor.sh` exits non-zero and names the package
