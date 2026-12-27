# Architecture

## Purpose

Architecture covers the two published artifacts, what each one holds, why the split runs along the dependency line
rather than tidiness, and where an implementation lives.

## Requirements

### Requirement: mail-core and mail-smtp publish together from one commit at one version
The library SHALL publish `net.simonovski:mail-core` and `net.simonovski:mail-smtp`, with their parent
`net.simonovski:mail`, to Maven Central, GPG-signed through the Central Portal, all three from one commit at one number,
so a mismatched pair cannot be resolved. A merge into `master` SHALL tag and publish each language whose commits since
its last tag call for a version, once it has a first tag: `release.yml` runs `scripts/next-version.sh --prefix v --path
java --v0-breaking-minor --at <sha> --push` for the Java reactor and the `--prefix golang/v --path golang` form for the
Go module, so each language is versioned from the conventional commits under its own directory and there is never a
version-bump commit; the poms stay on `-SNAPSHOT`. A commit that should not cut a release (docs, ci, chore, test, style,
build with no accompanying fix/feat) MUST be typed accordingly, since the script trusts the commit type. A `Release-As:`
footer on a commit under the language's directory sets a chosen version. A `vX.Y.Z` or `golang/vX.Y.Z` tag pushed by
hand on `master` SHALL build the release of a merge whose run could not tag, and SHALL be each language's first release:
until a language has a tag, a merge skips it. Only the repository `blagojsk/mail` tags or publishes; a fork or a copy of
the history releases nothing. The workflow's jobs and `release-tag.sh` both check the repository's name.

#### Scenario: Both artifacts share a commit and a version
- **WHEN** `mail-core` and `mail-smtp` are published
- **THEN** they are published from the same commit at the same version number
- **AND** a mismatched pair of the two cannot be resolved

#### Scenario: A commit under one directory releases only that language
- **WHEN** the commits since the last `v*` tag touch only `golang/`
- **THEN** `--prefix v --path java` finds nothing to release for Java

#### Scenario: A merge to master
- **WHEN** a pull request is merged to `master`
- **THEN** `release.yml` tags and publishes each language whose commits call for a version
- **AND** a merge of only ci, docs, chore, test, style or build commits releases nothing

#### Scenario: A merge before a language's first tag
- **WHEN** a merge reaches `master` and the language has no `vX.Y.Z` (or `golang/vX.Y.Z`) tag yet
- **THEN** that language is skipped, and its first release is a tag pushed by hand

#### Scenario: Central already has some of the artifacts
- **WHEN** the release finds the version on Maven Central for some of `mail`, `mail-core` and `mail-smtp` but not all
- **THEN** the run fails, naming both sets, and the fix is the next version
- **AND** when all three have it, the deploy is skipped and only the GitHub release is cut

#### Scenario: A tag pushed by hand builds a merge whose run could not tag
- **WHEN** a `vX.Y.Z` or `golang/vX.Y.Z` tag is pushed by hand on `master` and has no release yet
- **THEN** `release.yml` builds that tag
- **AND** a tag off `master`, or one already released, fails the run

#### Scenario: A Release-As footer sets the version
- **WHEN** a commit body under a language's directory carries `Release-As: vX.Y.Z` (or `golang/vX.Y.Z`)
- **THEN** the merge is released at that version

### Requirement: mail-core carries the contract with zero mandatory runtime dependencies
`mail-core` SHALL hold the contract (`Mail`, `Mailer`, `MailTemplate`, `TemplateCatalog`, `RenderedMail`,
`RecordedMail`, the exceptions), `TemplateRenderer`, and the implementations that need nothing: `BrevoApiMailer`
(`java.net.http` plus `internal.Json`), `ResendApiMailer`, `LoggingMailer`, `RecordingMailer` — plus the
Spring-optional autoconfiguration. `mail-core` SHALL carry ZERO mandatory runtime dependencies.

#### Scenario: mail-core has no mandatory runtime dependency
- **WHEN** `mail-core`'s dependencies are inspected
- **THEN** Spring is declared `optional`
- **AND** `mail-core` carries zero mandatory runtime dependencies

#### Scenario: mail-core holds the contract and the provider-agnostic implementations
- **WHEN** a consumer resolves `mail-core`
- **THEN** it gets `Mail`, `Mailer`, `MailTemplate`, `TemplateCatalog`, `RenderedMail`, `RecordedMail`, the
  exceptions, `TemplateRenderer`, `BrevoApiMailer`, `ResendApiMailer`, `LoggingMailer`, `RecordingMailer`, and the
  Spring autoconfiguration

### Requirement: mail-smtp carries SmtpMailer, its own autoconfiguration, and the one dependency it needs
`mail-smtp` SHALL hold `SmtpMailer` and `SmtpConfig`, and the `jakarta.mail` dependency they need. Its own
autoconfiguration SHALL be ordered before the core one, so SMTP wins when both are configured.

#### Scenario: mail-smtp's autoconfiguration is ordered before mail-core's
- **WHEN** both `mail-smtp` and `mail-core` are on the classpath and SMTP is configured
- **THEN** `mail-smtp`'s autoconfiguration is ordered before `mail-core`'s, so SMTP wins

### Requirement: The split is about the dependency, not about tidiness
A consumer who only ever calls Brevo SHALL NOT be made to inherit an SMTP stack. `LoggingMailer` and
`RecordingMailer` SHALL sit in the root package beside the contract because they need nothing but it — no
configuration record, no transport, no dependency. Anything that talks to something SHALL get its own package
(`brevo`, `resend`, `smtp`) and bring its own config record.

#### Scenario: LoggingMailer and RecordingMailer need no package of their own
- **WHEN** `LoggingMailer` or `RecordingMailer` is located
- **THEN** it is in the root package beside the contract, needing no configuration record, transport, or dependency

#### Scenario: An implementation that talks to something gets its own package
- **WHEN** `BrevoApiMailer`, `ResendApiMailer` or `SmtpMailer` is located
- **THEN** each sits in its own package (`brevo`, `resend`, `smtp` respectively) and brings its own config record

#### Scenario: A Brevo-only consumer does not inherit the SMTP stack
- **WHEN** a consumer depends only on `mail-core` and never adds `mail-smtp`
- **THEN** no SMTP dependency reaches that consumer's classpath

### Requirement: The library is published as one Go module
The library SHALL be published as the Go module `github.com/blagojsk/mail/golang`, by a git tag `golang/vX.Y.Z` and a
GitHub Release, beside the Maven reactor, which is released on its own by a `vX.Y.Z` tag. The version SHALL be derived
from the conventional commits since the last `golang/v*` tag, the first tag pushed by hand; a commit that should not cut
a release SHALL be typed docs, ci, chore, test, style or build.

#### Scenario: A pushed golang tag releases the module
- **WHEN** `release.yml` tags a merge, or a `golang/vX.Y.Z` tag is pushed by hand on `master`
- **THEN** the workflow creates a GitHub Release
- **AND** nothing is deployed to Maven Central

#### Scenario: The core has no third-party runtime dependency
- **WHEN** the dependency graph of `mail` is inspected
- **THEN** the packages a consumer imports use only the standard library
- **AND** `go-smtp` and `go-sasl` (MIT) are required by `go.mod` for the tests alone

### Requirement: One local gate runs every check for both languages
`./gate.sh` SHALL run every quality gate for both languages and no workflow SHALL run one, apart from GitHub's own
security checks (code scanning, secret scanning and `dependency-review.yml`): the quick checks first, outside the
machine's gate lock (`gofmt -l`, `go vet`, `staticcheck`, `./mvnw spotless:check` in `java/`, `shellcheck -x -S warning`
over every tracked shell script, actionlint, the release-decision test `.github/scripts/test-release-tag.sh`, the tests
of the gate's own scripts (`scripts/test-*.sh`), then the line-length check), then, under the lock, `go test -race` with
its coverage floor, `./mvnw verify` over the whole Java reactor with the JaCoCo floors, and `govulncheck`. `./gate.sh
--quick` SHALL stop after the quick checks.

#### Scenario: An unformatted Java source
- **WHEN** a Java file is not formatted by google-java-format
- **THEN** the quick part fails at `spotless:check`, before the lock is taken

