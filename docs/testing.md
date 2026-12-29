# Testing

## Purpose

Testing covers the per-module coverage gates, their bundles, and which fake transport each tier runs against.

## Requirements

### Requirement: Each tier runs against a fake transport, never a live provider
The two API mailers SHALL be tested against WireMock, the SMTP mailer SHALL be tested against an in-process
GreenMail server, and the autoconfiguration SHALL be tested against `ApplicationContextRunner`. No test SHALL reach
a live provider. Every fake server, and every port a test needs closed, SHALL be bound to a loopback address.

#### Scenario: Another program holds a port on 127.0.0.1
- **WHEN** a test starts a fake server while another program listens on `127.0.0.1`
- **THEN** the server gets a port of its own, since one bound to every address may share that program's port
- **AND** no other program answers the test's request

#### Scenario: API mailers are tested against WireMock
- **WHEN** `BrevoApiMailer` or `ResendApiMailer` is tested
- **THEN** it runs against WireMock, not a live provider

#### Scenario: SMTP mailer is tested against GreenMail
- **WHEN** `SmtpMailer` is tested
- **THEN** it runs against an in-process GreenMail server

#### Scenario: Autoconfiguration is tested against ApplicationContextRunner
- **WHEN** the Spring autoconfiguration's mailer-selection precedence is tested
- **THEN** it runs against `ApplicationContextRunner`

#### Scenario: No test reaches a live provider
- **WHEN** the full test suite runs
- **THEN** no test reaches `api.brevo.com`, `api.resend.com`, or a real SMTP relay

### Requirement: Coverage is gated per Go package at 90% statements
Coverage of the Go module SHALL be gated at 90% statement coverage in every Go package, measured on that package's
own tests by
`go test -race` and enforced by `golang/scripts/coverage-floor.sh`. Branch coverage has no Go counterpart. The
test-support package `internal/mailtest` holds no product code and is outside the gate; `mail/config`, the
counterpart of the Java Spring autoconfiguration, is inside it.

#### Scenario: Every package is gated on its own number
- **WHEN** the coverage script runs
- **THEN** each package's coverage is compared with 90% separately
- **AND** a well-covered package does not hide an untested one

#### Scenario: The floor is never lowered
- **WHEN** a change cannot clear the floor
- **THEN** the change gains tests, not a lower floor

### Requirement: Each Go tier runs against a fake transport, never a live provider
The two API mailers SHALL be tested against `net/http/httptest`, the SMTP mailer against an in-process `go-smtp` server
on a loopback port, and the transport selection against a fake SMTP factory. No test SHALL reach a live provider.

#### Scenario: API mailers are tested against httptest
- **WHEN** the Brevo or Resend mailer is tested
- **THEN** it runs against an `httptest` server recording the exact request

#### Scenario: SMTP mailer is tested against an in-process server
- **WHEN** the SMTP mailer is tested
- **THEN** the assertions are on what an in-process go-smtp server received

#### Scenario: No test reaches a live provider
- **WHEN** the full test suite runs
- **THEN** no test reaches `api.brevo.com`, `api.resend.com`, or a real SMTP relay

### Requirement: Coverage is gated per module over every package
Coverage SHALL be gated at 90% line and 80% branch, per module, measured on its own execution data, over every package
of the module: the `spring` packages are inside the gate, since unreachable code is deleted rather than excluded.

| Module | Bundle |
|---|---|
| `mail-core` | every package under `net/simonovski/mail`, `spring` included |
| `mail-smtp` | every package under `net/simonovski/mail/smtp`, `spring` included |

#### Scenario: Both modules are gated on every package
- **WHEN** either module's coverage is measured
- **THEN** every package of the module is in the bundle
- **AND** the gate is 90% line and 80% branch

### Requirement: Both suites read the same fixtures, and the SMTP wire is asserted
`testdata/conformance.json` at the repository root SHALL be read by the Go and the Java suites, and SHALL hold the
language-tag, escape, rendering, extra-header refusal, Brevo body, Resend body and SMTP DATA vectors. The SMTP DATA
SHALL be compared after normalising only the Message-ID, the Date and the multipart boundaries; every other byte SHALL
be identical. The SMTP mailer SHALL be tested against an in-process server that records the exchange, never a live
relay.

#### Scenario: A shared SMTP case
- **WHEN** a case of the `smtp` section is sent by the Go mailer and by the Java mailer to an in-process server
- **THEN** both servers received the DATA lines the case expects, after the three normalisations
