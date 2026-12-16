# Spring integration

## Purpose

Spring integration covers the optional autoconfiguration's mailer-selection precedence, the `mail.*` properties it
binds, and the two conditions that read as non-blank checks rather than `@ConditionalOnProperty`.

## Requirements

### Requirement: No TemplateCatalog bean means no Mailer bean and no TemplateRenderer bean
No `TemplateCatalog` bean SHALL mean no `Mailer` bean and no `TemplateRenderer` bean.

#### Scenario: No TemplateCatalog bean defined
- **WHEN** a consuming application defines no `TemplateCatalog` bean
- **THEN** no `Mailer` bean is created
- **AND** no `TemplateRenderer` bean is created

### Requirement: Mailer selection follows a fixed precedence
With a `TemplateCatalog` bean present, the mailer selected SHALL follow this precedence, highest first:

| Condition | Result |
|---|---|
| a `Mailer` bean the consumer defined | theirs |
| `mail.host` and `mail.from` set, `mail-smtp` on the classpath | `SmtpMailer` |
| `mail.brevo.api-key` and `mail.resend.api-key` both set | startup fails, naming both properties |
| `mail.brevo.api-key` and `mail.from` set | `BrevoApiMailer` |
| `mail.resend.api-key` and `mail.from` set | `ResendApiMailer` |
| `mail.host` set without `mail-smtp` on the classpath | `LoggingMailer`, `WARNING` naming the missing artifact |
| a transport set without `mail.from` | `LoggingMailer`, `WARNING` naming `mail.from` |
| nothing | `LoggingMailer`, `WARNING` naming what to set |

The two API providers are equal in precedence with no rule between them, which is why two keys is a refusal rather
than a pick. SMTP outranks both, so a deployment that also set `mail.host` is answered before the check runs.

#### Scenario: A consumer-defined Mailer bean wins over every property
- **WHEN** the consumer defines their own `Mailer` bean
- **THEN** that bean is used regardless of any `mail.*` property

#### Scenario: SMTP wins when host and from are set and mail-smtp is on the classpath
- **WHEN** `mail.host` and `mail.from` are set and `mail-smtp` is on the classpath
- **THEN** `SmtpMailer` is selected

#### Scenario: Both API keys set fails startup naming both properties
- **WHEN** `mail.brevo.api-key` and `mail.resend.api-key` are both set
- **THEN** startup fails, naming both properties

#### Scenario: Brevo is selected when only its key and mail.from are set
- **WHEN** `mail.brevo.api-key` and `mail.from` are set, with no SMTP configuration and no Resend key
- **THEN** `BrevoApiMailer` is selected

#### Scenario: Resend is selected when only its key and mail.from are set
- **WHEN** `mail.resend.api-key` and `mail.from` are set, with no SMTP configuration and no Brevo key
- **THEN** `ResendApiMailer` is selected

#### Scenario: mail.host set without mail-smtp on the classpath falls back to LoggingMailer
- **WHEN** `mail.host` is set but `mail-smtp` is not on the classpath
- **THEN** `LoggingMailer` is selected, with a `WARNING` naming the missing artifact

#### Scenario: A transport set without mail.from falls back to LoggingMailer
- **WHEN** any transport is configured but `mail.from` is not set
- **THEN** `LoggingMailer` is selected, with a `WARNING` naming `mail.from`

#### Scenario: Nothing configured falls back to LoggingMailer
- **WHEN** no `mail.*` transport property is set
- **THEN** `LoggingMailer` is selected, with a `WARNING` naming what to set

### Requirement: Every property binds through MailProperties, including the SMTP keys
All properties SHALL bind through `MailProperties`, including the SMTP keys the other artifact reads: an operator
setting environment variables should not have to know which jar owns which key. `MailProperties.from(Environment)` SHALL
bind `mail.*` from every property source except the system environment and then overlay the exact `MAIL_*` names below,
because Spring's relaxed binding does not map `MAIL_START_TLS` to `mail.start-tls`; the system environment SHALL be read
only through those names, so a blank variable never reaches the binder. A value SHALL be read literally (a `${...}` in
it is never resolved as a placeholder), trimmed, a blank value SHALL count as unset, a boolean SHALL accept Go's
spellings (`1`, `t`, `T`, `TRUE`, `true`, `True`, `0`, `f`, `F`, `FALSE`, `false`, `False`), and `MAIL_TIMEOUT` SHALL be
a Go `time.ParseDuration` duration (so `PT10S` and `10d` are refused) or a bare integer of milliseconds that fits int64
nanoseconds (at most 9223372036854 in magnitude). A malformed value SHALL fail startup naming the variable.

| Property | Environment variable | Default |
|---|---|---|
| `mail.from` | `MAIL_FROM` | — |
| `mail.reply-to` | `MAIL_REPLY_TO` | none |
| `mail.host` | `MAIL_HOST` | none |
| `mail.port` | `MAIL_PORT` | `587` |
| `mail.username` | `MAIL_USERNAME` | none |
| `mail.password` | `MAIL_PASSWORD` | none |
| `mail.start-tls` | `MAIL_START_TLS` | `true` |
| `mail.start-tls-required` | `MAIL_START_TLS_REQUIRED` | `false` |
| `mail.timeout` | `MAIL_TIMEOUT` | `10s` |
| `mail.brevo.api-key` | `MAIL_BREVO_API_KEY` | none |
| `mail.brevo.sender-name` | `MAIL_BREVO_SENDER_NAME` | none |
| `mail.brevo.base-url` | `MAIL_BREVO_BASE_URL` | `https://api.brevo.com/v3` |
| `mail.resend.api-key` | `MAIL_RESEND_API_KEY` | none |
| `mail.resend.sender-name` | `MAIL_RESEND_SENDER_NAME` | none |
| `mail.resend.base-url` | `MAIL_RESEND_BASE_URL` | `https://api.resend.com` |

#### Scenario: SMTP keys bind through MailProperties despite living in a different module
- **WHEN** `mail.host`, `mail.port`, `mail.username`, `mail.password`, `mail.start-tls`,
  `mail.start-tls-required` and `mail.timeout` are configured
- **THEN** they are bound by `MailProperties`, defined in `mail-core`, even though `mail-smtp` reads them

#### Scenario: Each exact environment name binds
- **WHEN** one of the `MAIL_*` variables above is set in the environment
- **THEN** the matching property carries its value, including `MAIL_START_TLS` and `MAIL_START_TLS_REQUIRED`

#### Scenario: A blank environment variable is unset
- **WHEN** a `MAIL_*` variable is set to an empty or whitespace-only value
- **THEN** the property keeps its default, as if the variable were absent

#### Scenario: A malformed value names its variable
- **WHEN** `MAIL_START_TLS` is `maybe`
- **THEN** startup fails and the message names `MAIL_START_TLS`

### Requirement: Conditions ask a non-blank question of bound properties, never @ConditionalOnProperty
The Spring autoconfiguration SHALL NOT use `@ConditionalOnProperty`. A property that is present and empty satisfies
it, and `host: ${MAIL_HOST:}` is exactly what a deployment writes. Binding the properties and asking a non-blank
question is the only reading that matches what an operator means.

#### Scenario: A present-but-empty property does not satisfy the condition
- **WHEN** a deployment sets `host: ${MAIL_HOST:}` and the environment variable `MAIL_HOST` is unset
- **THEN** the resulting bound property is blank
- **AND** the condition treats it as not configured, rather than as present

### Requirement: SmtpMailAutoConfiguration uses a Condition rather than a null-returning bean method
`SmtpMailAutoConfiguration` SHALL use a `Condition` rather than returning `null` from its bean method.
`@ConditionalOnMissingBean` matches bean *definitions*, so a null-returning method would still advertise a `Mailer`
and starve the fallback.

#### Scenario: SMTP not configured — no Mailer bean definition is advertised
- **WHEN** SMTP is not configured
- **THEN** `SmtpMailAutoConfiguration`'s `Condition` prevents the bean definition from being registered at all
- **AND** the fallback mailer is not starved by an advertised-but-null `Mailer` bean

### Requirement: Nothing configured means the logging mailer, and the application starts
When no transport is configured, or `MAIL_HOST` is blank, the autoconfiguration SHALL provide a `LoggingMailer` that
logs the rendered text body, and the application SHALL start. This mirrors `config.NewMailer` in the Go module: SMTP,
then the refusal of both HTTP keys, then Brevo, then Resend, then logging.

#### Scenario: MAIL_HOST is unset
- **WHEN** a `TemplateCatalog` bean exists and no `MAIL_*` variable is set
- **THEN** the `Mailer` is a `LoggingMailer`, sending a mail logs its text body, and the context starts

#### Scenario: MAIL_HOST is blank
- **WHEN** `MAIL_HOST` is set to an empty value
- **THEN** it counts as unset and the `Mailer` is a `LoggingMailer`
